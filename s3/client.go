//go:build fts5 || filestash

// SPDX-License-Identifier: MIT

package s3stream

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	pathpkg "path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/awserr"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/credentials/stscreds"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/aws/aws-sdk-go/service/s3/s3manager"
	"github.com/mickael-kerjean/filestash/server/common"
)

const (
	backendType        = "s3_stream"
	metadataTTL        = 5 * time.Second
	defaultListTimeout = 30 * time.Second
	deleteBatchSize    = 1000
)

// S3Stream is the Filestash backend for the s3_stream type.
type S3Stream struct {
	state *backendState
}

type backendState struct {
	client      *s3.S3
	uploader    *s3manager.Uploader
	ctx         context.Context
	region      string
	listTimeout time.Duration
	sse         *sseConfig
	metaMu      sync.Mutex
	meta        map[string]metaEntry
}

type metaEntry struct {
	file    common.File
	expires time.Time
}

type sseConfig struct {
	key    string
	keyMD5 string
}

type s3ObjectSource struct {
	state  *backendState
	bucket string
	key    string
}

var (
	_ common.IBackend = S3Stream{}
	_ ObjectSource    = (*s3ObjectSource)(nil)
)

func newBackendState(params map[string]string, app *common.App) (*backendState, error) {
	ctx := context.Background()
	if app != nil && app.Context != nil {
		ctx = app.Context
	}

	accessKey := strings.TrimSpace(params["access_key_id"])
	secretKey := strings.TrimSpace(params["secret_access_key"])
	sessionToken := strings.TrimSpace(params["session_token"])
	profile := strings.TrimSpace(params["profile"])
	roleARN := strings.TrimSpace(params["role_arn"])
	externalID := strings.TrimSpace(params["external_id"])
	roleSessionName := strings.TrimSpace(params["role_session_name"])
	region := strings.TrimSpace(params["region"])
	endpoint := strings.TrimSpace(params["endpoint"])
	pathStyle := parseBool(params["path_style"])

	if region == "" {
		region = "us-east-1"
		endpointBase := strings.TrimSuffix(endpoint, "/")
		if strings.HasSuffix(strings.ToLower(endpointBase), ".cloudflarestorage.com") {
			region = "auto"
		}
	}

	if (accessKey == "") != (secretKey == "") {
		return nil, common.ErrNotValid
	}
	if sessionToken != "" && accessKey == "" {
		return nil, common.ErrNotValid
	}
	if externalID != "" && roleARN == "" {
		return nil, common.ErrNotValid
	}
	if roleSessionName == "" {
		roleSessionName = "filestash-s3-stream"
	}

	listTimeout, err := parseListTimeout(params["list_timeout"])
	if err != nil {
		return nil, err
	}
	sse, err := parseSSEConfig(params["encryption_key"])
	if err != nil {
		return nil, err
	}

	cfg := aws.NewConfig().WithRegion(region)
	if endpoint != "" {
		cfg = cfg.WithEndpoint(endpoint)
	}
	cfg = cfg.WithS3ForcePathStyle(pathStyle)

	options := session.Options{
		Config:            *cfg,
		SharedConfigState: session.SharedConfigEnable,
	}
	if profile != "" {
		options.Profile = profile
	}
	if accessKey != "" {
		options.Config.Credentials = credentials.NewStaticCredentials(
			accessKey,
			secretKey,
			sessionToken,
		)
	}

	baseSession, err := session.NewSessionWithOptions(options)
	if err != nil {
		return nil, common.ErrNotValid
	}

	s3Session := baseSession
	if roleARN != "" {
		roleCredentials := stscreds.NewCredentials(
			baseSession,
			roleARN,
			func(p *stscreds.AssumeRoleProvider) {
				p.RoleSessionName = roleSessionName
				p.Duration = 15 * time.Minute
				if externalID != "" {
					p.ExternalID = aws.String(externalID)
				}
			},
		)
		roleOptions := options
		roleOptions.Config.Credentials = roleCredentials
		s3Session, err = session.NewSessionWithOptions(roleOptions)
		if err != nil {
			return nil, common.ErrNotValid
		}
	}

	client := s3.New(s3Session)
	return &backendState{
		client:      client,
		uploader:    s3manager.NewUploaderWithClient(client),
		ctx:         ctx,
		region:      region,
		listTimeout: listTimeout,
		sse:         sse,
		meta:        make(map[string]metaEntry),
	}, nil
}

func parseBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "on", "true", "yes":
		return true
	default:
		return false
	}
}

func parseListTimeout(value string) (time.Duration, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultListTimeout, nil
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return 0, common.ErrNotValid
	}
	return time.Duration(seconds) * time.Second, nil
}

func parseSSEConfig(value string) (*sseConfig, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(key) != 32 {
		if len(value) == 32 {
			key = []byte(value)
		} else {
			return nil, common.ErrNotValid
		}
	}
	sum := md5.Sum(key)
	return &sseConfig{
		key:    string(key),
		keyMD5: base64.StdEncoding.EncodeToString(sum[:]),
	}, nil
}

func (s *backendState) listContext() (context.Context, context.CancelFunc) {
	if s.listTimeout <= 0 {
		return context.WithCancel(s.ctx)
	}
	return context.WithTimeout(s.ctx, s.listTimeout)
}

func (s *backendState) cachedFile(path string) (common.File, bool) {
	s.metaMu.Lock()
	defer s.metaMu.Unlock()

	entry, ok := s.meta[path]
	if !ok {
		return common.File{}, false
	}
	if time.Now().After(entry.expires) {
		delete(s.meta, path)
		return common.File{}, false
	}
	return entry.file, true
}

func (s *backendState) storeFile(path string, file common.File) {
	s.metaMu.Lock()
	defer s.metaMu.Unlock()
	s.meta[path] = metaEntry{
		file:    file,
		expires: time.Now().Add(metadataTTL),
	}
}

func (s *backendState) clearMeta() {
	s.metaMu.Lock()
	defer s.metaMu.Unlock()
	s.meta = make(map[string]metaEntry)
}

func splitPath(path string) (string, string) {
	value := strings.TrimPrefix(path, "/")
	if value == "" {
		return "", ""
	}
	parts := strings.SplitN(value, "/", 2)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], parts[1]
}

func objectPath(bucket string, key string) string {
	if key == "" {
		return "/" + bucket
	}
	return "/" + bucket + "/" + strings.TrimPrefix(key, "/")
}

func rootFile() common.File {
	return common.File{
		FName: "/",
		FType: "directory",
		FPath: "/",
	}
}

func (s *backendState) headFile(path string) (common.File, error) {
	if path == "" || path == "/" {
		return rootFile(), nil
	}
	if file, ok := s.cachedFile(path); ok {
		return file, nil
	}

	bucket, key := splitPath(path)
	if bucket == "" {
		return common.File{}, common.ErrNotFound
	}
	if key == "" {
		_, err := s.client.HeadBucketWithContext(s.ctx, &s3.HeadBucketInput{
			Bucket: aws.String(bucket),
		})
		if err != nil {
			return common.File{}, mapError(err)
		}
		file := common.File{
			FName: bucket,
			FType: "directory",
			FPath: objectPath(bucket, ""),
		}
		s.storeFile(path, file)
		return file, nil
	}

	out, err := s.client.HeadObjectWithContext(s.ctx, s.headInput(bucket, key))
	if err == nil {
		isDir := strings.HasSuffix(key, "/") ||
			aws.StringValue(out.ContentType) == "application/x-directory"
		size := aws.Int64Value(out.ContentLength)
		if isDir {
			size = 0
		}
		file := common.File{
			FName: pathpkg.Base(strings.TrimSuffix(key, "/")),
			FType: "file",
			FSize: size,
			FTime: aws.TimeValue(out.LastModified).Unix(),
			FPath: objectPath(bucket, strings.TrimSuffix(key, "/")),
		}
		if isDir {
			file.FType = "directory"
			file.FTime = 0
		}
		s.storeFile(path, file)
		return file, nil
	}
	mapped := mapError(err)
	if mapped != common.ErrNotFound {
		return common.File{}, mapped
	}

	marker := strings.TrimSuffix(key, "/") + "/"
	listCtx, cancel := s.listContext()
	found, listErr := s.hasObjectWithPrefix(listCtx, bucket, marker)
	cancel()
	if listErr != nil {
		return common.File{}, listErr
	}
	if !found {
		return common.File{}, common.ErrNotFound
	}
	file := common.File{
		FName: pathpkg.Base(strings.TrimSuffix(key, "/")),
		FType: "directory",
		FPath: objectPath(bucket, strings.TrimSuffix(key, "/")),
	}
	s.storeFile(path, file)
	return file, nil
}

func (s *backendState) hasObjectWithPrefix(ctx context.Context, bucket string, prefix string) (bool, error) {
	out, err := s.client.ListObjectsV2WithContext(ctx, &s3.ListObjectsV2Input{
		Bucket:  aws.String(bucket),
		Prefix:  aws.String(prefix),
		MaxKeys: aws.Int64(1),
	})
	if err != nil {
		return false, mapError(err)
	}
	return len(out.Contents) > 0, nil
}

func (s *backendState) objectExists(ctx context.Context, bucket string, key string) (bool, error) {
	_, err := s.client.HeadObjectWithContext(ctx, s.headInput(bucket, key))
	if err == nil {
		return true, nil
	}
	mapped := mapError(err)
	if mapped == common.ErrNotFound {
		return false, nil
	}
	return false, mapped
}

func (s *backendState) headInput(bucket string, key string) *s3.HeadObjectInput {
	input := &s3.HeadObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}
	if s.sse != nil {
		input.SSECustomerAlgorithm = aws.String("AES256")
		input.SSECustomerKey = aws.String(s.sse.key)
		input.SSECustomerKeyMD5 = aws.String(s.sse.keyMD5)
	}
	return input
}

func (s *backendState) getInput(bucket string, key string, offset int64) *s3.GetObjectInput {
	input := &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	}
	if offset > 0 {
		input.Range = aws.String(fmt.Sprintf("bytes=%d-", offset))
	}
	if s.sse != nil {
		input.SSECustomerAlgorithm = aws.String("AES256")
		input.SSECustomerKey = aws.String(s.sse.key)
		input.SSECustomerKeyMD5 = aws.String(s.sse.keyMD5)
	}
	return input
}

func (s *backendState) putInput(bucket string, key string, body io.ReadSeeker, contentType string) *s3.PutObjectInput {
	input := &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   body,
	}
	if contentType != "" {
		input.ContentType = aws.String(contentType)
	}
	if s.sse != nil {
		input.SSECustomerAlgorithm = aws.String("AES256")
		input.SSECustomerKey = aws.String(s.sse.key)
		input.SSECustomerKeyMD5 = aws.String(s.sse.keyMD5)
	}
	return input
}

func (o *s3ObjectSource) Size(ctx context.Context) (int64, error) {
	out, err := o.state.client.HeadObjectWithContext(ctx, o.state.headInput(o.bucket, o.key))
	if err != nil {
		return -1, mapError(err)
	}
	if out.ContentLength == nil {
		return -1, nil
	}
	return aws.Int64Value(out.ContentLength), nil
}

func (o *s3ObjectSource) Open(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
	out, err := o.state.client.GetObjectWithContext(ctx, o.state.getInput(o.bucket, o.key, offset))
	if err != nil {
		return nil, -1, mapError(err)
	}
	if out.Body == nil {
		return nil, -1, errors.New("s3stream: the server returned an empty body")
	}

	if offset == 0 {
		total := int64(-1)
		if out.ContentLength != nil {
			total = aws.Int64Value(out.ContentLength)
		}
		return out.Body, total, nil
	}

	start, ok := contentRangeStart(aws.StringValue(out.ContentRange), offset)
	if !ok || start != offset {
		out.Body.Close()
		return nil, -1, fmt.Errorf("s3stream: the server did not honor the range request at offset %d", offset)
	}
	return out.Body, contentRangeSize(aws.StringValue(out.ContentRange)), nil
}

func contentRangeStart(value string, offset int64) (int64, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "bytes ") {
		return 0, false
	}
	value = strings.TrimPrefix(value, "bytes ")
	rangePart, _, ok := strings.Cut(value, "/")
	if !ok {
		return 0, false
	}
	startPart, _, ok := strings.Cut(rangePart, "-")
	if !ok {
		return 0, false
	}
	start, err := strconv.ParseInt(startPart, 10, 64)
	if err != nil {
		return 0, false
	}
	return start, true
}

func contentRangeSize(value string) int64 {
	value = strings.TrimSpace(value)
	_, totalPart, ok := strings.Cut(value, "/")
	if !ok {
		return -1
	}
	if totalPart == "*" {
		return -1
	}
	total, err := strconv.ParseInt(totalPart, 10, 64)
	if err != nil {
		return -1
	}
	return total
}

func (b S3Stream) Init(params map[string]string, app *common.App) (common.IBackend, error) {
	state, err := newBackendState(params, app)
	if err != nil {
		return nil, err
	}
	return S3Stream{state: state}, nil
}

func (b S3Stream) Ls(path string) ([]os.FileInfo, error) {
	if b.state == nil {
		return nil, common.ErrNotImplemented
	}
	if path == "" || path == "/" {
		return b.state.listBuckets()
	}

	bucket, key := splitPath(path)
	if bucket == "" {
		return nil, common.ErrNotFound
	}
	prefix := key
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}

	ctx, cancel := b.state.listContext()
	defer cancel()

	files := make([]os.FileInfo, 0)
	seen := make(map[string]bool)
	err := b.state.client.ListObjectsV2PagesWithContext(ctx, &s3.ListObjectsV2Input{
		Bucket:    aws.String(bucket),
		Prefix:    aws.String(prefix),
		Delimiter: aws.String("/"),
	}, func(page *s3.ListObjectsV2Output, last bool) bool {
		for _, commonPrefix := range page.CommonPrefixes {
			fullKey := strings.TrimSuffix(aws.StringValue(commonPrefix.Prefix), "/")
			fullPath := objectPath(bucket, fullKey)
			if fullKey == "" || seen[fullPath] {
				continue
			}
			seen[fullPath] = true
			files = append(files, &common.File{
				FName: pathpkg.Base(fullKey),
				FType: "directory",
				FPath: fullPath,
			})
		}
		for _, object := range page.Contents {
			fullKey := aws.StringValue(object.Key)
			if fullKey == "" || fullKey == prefix {
				continue
			}
			relative := strings.TrimPrefix(fullKey, prefix)
			if relative == "" || strings.Contains(relative, "/") {
				continue
			}
			isDir := strings.HasSuffix(relative, "/")
			name := strings.TrimSuffix(relative, "/")
			fullPath := objectPath(bucket, strings.TrimSuffix(fullKey, "/"))
			if name == "" || seen[fullPath] {
				continue
			}
			seen[fullPath] = true
			fileType := "file"
			size := aws.Int64Value(object.Size)
			modTime := aws.TimeValue(object.LastModified).Unix()
			if isDir {
				fileType = "directory"
				size = 0
				modTime = 0
			}
			files = append(files, &common.File{
				FName: name,
				FType: fileType,
				FSize: size,
				FTime: modTime,
				FPath: fullPath,
			})
		}
		return true
	})
	if err != nil {
		return nil, mapError(err)
	}

	sort.Slice(files, func(i int, j int) bool {
		return files[i].Name() < files[j].Name()
	})
	return files, nil
}

func (s *backendState) listBuckets() ([]os.FileInfo, error) {
	ctx, cancel := s.listContext()
	defer cancel()

	out, err := s.client.ListBucketsWithContext(ctx, &s3.ListBucketsInput{})
	if err != nil {
		return nil, mapError(err)
	}
	files := make([]os.FileInfo, 0, len(out.Buckets))
	for _, bucket := range out.Buckets {
		name := aws.StringValue(bucket.Name)
		if name == "" {
			continue
		}
		files = append(files, &common.File{
			FName: name,
			FType: "directory",
			FTime: aws.TimeValue(bucket.CreationDate).Unix(),
			FPath: objectPath(name, ""),
		})
	}
	sort.Slice(files, func(i int, j int) bool {
		return files[i].Name() < files[j].Name()
	})
	return files, nil
}

func (b S3Stream) Stat(path string) (os.FileInfo, error) {
	if b.state == nil {
		return nil, common.ErrNotImplemented
	}
	file, err := b.state.headFile(path)
	if err != nil {
		return nil, err
	}
	return &file, nil
}

func (b S3Stream) Cat(path string) (io.ReadCloser, error) {
	if b.state == nil {
		return nil, common.ErrNotImplemented
	}
	file, err := b.state.headFile(path)
	if err != nil {
		return nil, err
	}
	if file.IsDir() {
		return nil, common.ErrNotFound
	}

	bucket, key := splitPath(path)
	if bucket == "" || key == "" {
		return nil, common.ErrNotFound
	}
	source := &s3ObjectSource{
		state:  b.state,
		bucket: bucket,
		key:    key,
	}
	return NewRangeReader(b.state.ctx, source, file.Size()), nil
}

func (b S3Stream) Mkdir(path string) error {
	if b.state == nil {
		return common.ErrNotImplemented
	}
	bucket, key := splitPath(path)
	if bucket == "" {
		return common.ErrNotValid
	}

	if key == "" {
		input := &s3.CreateBucketInput{Bucket: aws.String(bucket)}
		if b.state.region != "" && b.state.region != "us-east-1" && b.state.region != "auto" {
			input.CreateBucketConfiguration = &s3.CreateBucketConfiguration{
				LocationConstraint: aws.String(b.state.region),
			}
		}
		_, err := b.state.client.CreateBucketWithContext(b.state.ctx, input)
		if err != nil {
			if isBucketAlreadyOwned(err) {
				b.state.clearMeta()
				return nil
			}
			return mapError(err)
		}
		b.state.clearMeta()
		return nil
	}

	marker := strings.TrimSuffix(key, "/") + "/"
	_, err := b.state.client.PutObjectWithContext(
		b.state.ctx,
		b.state.putInput(bucket, marker, bytes.NewReader(nil), "application/x-directory"),
	)
	if err != nil {
		return mapError(err)
	}
	b.state.clearMeta()
	return nil
}

func (b S3Stream) Rm(path string) error {
	if b.state == nil {
		return common.ErrNotImplemented
	}
	bucket, key := splitPath(path)
	if bucket == "" {
		return common.ErrNotValid
	}

	if key == "" {
		ctx, cancel := b.state.listContext()
		out, err := b.state.client.ListObjectsV2WithContext(ctx, &s3.ListObjectsV2Input{
			Bucket:  aws.String(bucket),
			MaxKeys: aws.Int64(1),
		})
		cancel()
		if err != nil {
			return mapError(err)
		}
		if len(out.Contents) > 0 {
			return common.ErrNotValid
		}
		if _, err := b.state.client.DeleteBucketWithContext(b.state.ctx, &s3.DeleteBucketInput{
			Bucket: aws.String(bucket),
		}); err != nil {
			return mapError(err)
		}
		b.state.clearMeta()
		return nil
	}

	file, headErr := b.state.headFile(path)
	if headErr != nil && headErr != common.ErrNotFound {
		return headErr
	}
	fileExists := headErr == nil
	if fileExists && file.IsDir() == false {
		if _, err := b.state.client.DeleteObjectWithContext(b.state.ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		}); err != nil {
			return mapError(err)
		}
		b.state.clearMeta()
		return nil
	}

	if !fileExists {
		return common.ErrNotFound
	}

	prefix := key
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	ctx, cancel := b.state.listContext()
	count, err := b.state.deletePrefix(ctx, bucket, prefix)
	cancel()
	if err != nil {
		return err
	}
	if file.IsDir() && !strings.HasSuffix(key, "/") {
		if _, err := b.state.client.DeleteObjectWithContext(b.state.ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
		}); err != nil {
			return mapError(err)
		}
		count++
	}
	if count == 0 {
		return common.ErrNotFound
	}
	b.state.clearMeta()
	return nil
}

func (b S3Stream) Mv(from string, to string) error {
	if b.state == nil {
		return common.ErrNotImplemented
	}
	fromBucket, fromKey := splitPath(from)
	toBucket, toKey := splitPath(to)
	if fromBucket == "" || toBucket == "" {
		return common.ErrNotValid
	}
	if fromKey == "" {
		return common.ErrNotImplemented
	}

	file, err := b.state.headFile(from)
	if err != nil {
		return err
	}

	if file.IsDir() == false {
		targetKey := toKey
		if targetKey == "" {
			targetKey = pathpkg.Base(fromKey)
		} else if strings.HasSuffix(targetKey, "/") {
			targetKey += pathpkg.Base(fromKey)
		} else {
			targetFile, targetErr := b.state.headFile(to)
			if targetErr == nil && targetFile.IsDir() {
				targetKey = strings.TrimSuffix(targetKey, "/") + "/" + pathpkg.Base(fromKey)
			} else if targetErr != nil && targetErr != common.ErrNotFound {
				return targetErr
			}
		}
		if fromBucket == toBucket && fromKey == targetKey {
			return common.ErrNotValid
		}
		if err := b.state.copyObject(b.state.ctx, fromBucket, fromKey, toBucket, targetKey); err != nil {
			return err
		}
		if _, err := b.state.client.DeleteObjectWithContext(b.state.ctx, &s3.DeleteObjectInput{
			Bucket: aws.String(fromBucket),
			Key:    aws.String(fromKey),
		}); err != nil {
			return mapError(err)
		}
		b.state.clearMeta()
		return nil
	}

	fromPrefix := strings.TrimSuffix(fromKey, "/") + "/"
	targetPrefix := toKey
	if targetPrefix != "" && !strings.HasSuffix(targetPrefix, "/") {
		targetPrefix += "/"
	}
	if fromBucket == toBucket &&
		(targetPrefix == fromPrefix || strings.HasPrefix(targetPrefix, fromPrefix)) {
		return common.ErrNotValid
	}

	ctx, cancel := b.state.listContext()
	keys, err := b.state.listKeys(ctx, fromBucket, fromPrefix)
	cancel()
	if err != nil {
		return err
	}
	if !strings.HasSuffix(fromKey, "/") {
		exists, existsErr := b.state.objectExists(b.state.ctx, fromBucket, fromKey)
		if existsErr != nil {
			return existsErr
		}
		if exists {
			keys = append(keys, fromKey)
		}
	}
	if len(keys) == 0 {
		return common.ErrNotFound
	}

	for _, sourceKey := range keys {
		relative := strings.TrimPrefix(sourceKey, fromPrefix)
		if sourceKey == fromKey {
			relative = ""
		}
		targetKey := targetPrefix + relative
		if targetKey == "" {
			continue
		}
		if err := b.state.copyObject(b.state.ctx, fromBucket, sourceKey, toBucket, targetKey); err != nil {
			return err
		}
	}
	if err := b.state.deleteKeys(b.state.ctx, fromBucket, keys); err != nil {
		return err
	}
	b.state.clearMeta()
	return nil
}

func (b S3Stream) Save(path string, file io.Reader) error {
	if b.state == nil {
		return common.ErrNotImplemented
	}
	bucket, key := splitPath(path)
	if bucket == "" || key == "" {
		return common.ErrNotValid
	}
	input := &s3manager.UploadInput{
		Bucket:      aws.String(bucket),
		Key:         aws.String(key),
		Body:        file,
		ContentType: aws.String(common.GetMimeType(key)),
	}
	if b.state.sse != nil {
		input.SSECustomerAlgorithm = aws.String("AES256")
		input.SSECustomerKey = aws.String(b.state.sse.key)
		input.SSECustomerKeyMD5 = aws.String(b.state.sse.keyMD5)
	}
	if _, err := b.state.uploader.UploadWithContext(b.state.ctx, input); err != nil {
		return mapError(err)
	}
	b.state.clearMeta()
	return nil
}

func (b S3Stream) Touch(path string) error {
	if b.state == nil {
		return common.ErrNotImplemented
	}
	bucket, key := splitPath(path)
	if bucket == "" || key == "" {
		return common.ErrNotValid
	}
	_, err := b.state.client.PutObjectWithContext(
		b.state.ctx,
		b.state.putInput(bucket, key, bytes.NewReader(nil), common.GetMimeType(key)),
	)
	if err != nil {
		return mapError(err)
	}
	b.state.clearMeta()
	return nil
}

func (b S3Stream) Home() (string, error) {
	return "/", nil
}

func (b S3Stream) Close() error {
	return nil
}

func (b S3Stream) Meta(path string) common.Metadata {
	yes := true
	no := false
	metadata := common.Metadata{
		CanSee:             &yes,
		CanCreateFile:      &yes,
		CanCreateDirectory: &yes,
		CanRename:          &yes,
		CanMove:            &yes,
		CanUpload:          &yes,
		CanDelete:          &yes,
		HideExtension:      &no,
		RefreshOnCreate:    &yes,
	}
	if path == "" || path == "/" {
		metadata.CanCreateFile = &no
		metadata.CanUpload = &no
		metadata.CanRename = &no
		metadata.CanMove = &no
		metadata.CanDelete = &no
	}
	bucket, key := splitPath(path)
	if bucket != "" && key == "" {
		metadata.CanRename = &no
		metadata.CanMove = &no
	}
	return metadata
}

func (s *backendState) listKeys(ctx context.Context, bucket string, prefix string) ([]string, error) {
	keys := make([]string, 0)
	err := s.forEachKey(ctx, bucket, prefix, func(key string) error {
		keys = append(keys, key)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return keys, nil
}

func (s *backendState) forEachKey(ctx context.Context, bucket string, prefix string, fn func(string) error) error {
	var callbackErr error
	err := s.client.ListObjectsV2PagesWithContext(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	}, func(page *s3.ListObjectsV2Output, last bool) bool {
		for _, object := range page.Contents {
			key := aws.StringValue(object.Key)
			if key == "" {
				continue
			}
			if err := fn(key); err != nil {
				callbackErr = err
				return false
			}
		}
		return true
	})
	if callbackErr != nil {
		return callbackErr
	}
	if err != nil {
		return mapError(err)
	}
	return nil
}

func (s *backendState) deletePrefix(ctx context.Context, bucket string, prefix string) (int, error) {
	count := 0
	batch := make([]string, 0, deleteBatchSize)
	err := s.forEachKey(ctx, bucket, prefix, func(key string) error {
		batch = append(batch, key)
		count++
		if len(batch) >= deleteBatchSize {
			if err := s.deleteKeys(s.ctx, bucket, batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
		return nil
	})
	if err != nil {
		return count, err
	}
	if len(batch) > 0 {
		if err := s.deleteKeys(s.ctx, bucket, batch); err != nil {
			return count, err
		}
	}
	return count, nil
}

func (s *backendState) deleteKeys(ctx context.Context, bucket string, keys []string) error {
	for start := 0; start < len(keys); start += deleteBatchSize {
		end := start + deleteBatchSize
		if end > len(keys) {
			end = len(keys)
		}
		objects := make([]*s3.ObjectIdentifier, 0, end-start)
		for _, key := range keys[start:end] {
			objects = append(objects, &s3.ObjectIdentifier{Key: aws.String(key)})
		}
		out, err := s.client.DeleteObjectsWithContext(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &s3.Delete{
				Objects: objects,
				Quiet:   aws.Bool(true),
			},
		})
		if err != nil {
			return mapError(err)
		}
		if len(out.Errors) > 0 {
			return mapCode(aws.StringValue(out.Errors[0].Code))
		}
	}
	return nil
}

func (s *backendState) copyObject(ctx context.Context, fromBucket string, fromKey string, toBucket string, toKey string) error {
	input := &s3.CopyObjectInput{
		Bucket:     aws.String(toBucket),
		Key:        aws.String(toKey),
		CopySource: aws.String(escapeCopySource(fromBucket, fromKey)),
	}
	if s.sse != nil {
		input.CopySourceSSECustomerAlgorithm = aws.String("AES256")
		input.CopySourceSSECustomerKey = aws.String(s.sse.key)
		input.CopySourceSSECustomerKeyMD5 = aws.String(s.sse.keyMD5)
		input.SSECustomerAlgorithm = aws.String("AES256")
		input.SSECustomerKey = aws.String(s.sse.key)
		input.SSECustomerKeyMD5 = aws.String(s.sse.keyMD5)
	}
	if _, err := s.client.CopyObjectWithContext(ctx, input); err != nil {
		return mapError(err)
	}
	return nil
}

func escapeCopySource(bucket string, key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return bucket + "/" + strings.Join(parts, "/")
}

func isBucketAlreadyOwned(err error) bool {
	var awsErr awserr.Error
	if errors.As(err, &awsErr) {
		return awsErr.Code() == "BucketAlreadyOwnedByYou"
	}
	return false
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return common.ErrNotReachable
	}
	var requestFailure awserr.RequestFailure
	if errors.As(err, &requestFailure) {
		return mapStatus(requestFailure.StatusCode(), requestFailure.Code())
	}
	var awsErr awserr.Error
	if errors.As(err, &awsErr) {
		return mapCode(awsErr.Code())
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return common.ErrNotReachable
	}
	return common.ErrNotReachable
}

func mapStatus(status int, code string) error {
	switch status {
	case 404:
		return common.ErrNotFound
	case 401, 403:
		return common.ErrNotAllowed
	case 501:
		return common.ErrNotImplemented
	case 400, 405, 409, 412, 416, 422:
		return common.ErrNotValid
	case 408, 429, 500, 502, 503, 504:
		return common.ErrNotReachable
	}
	if code != "" {
		return mapCode(code)
	}
	if status >= 500 {
		return common.ErrNotReachable
	}
	if status >= 400 {
		return common.ErrNotValid
	}
	return common.ErrNotReachable
}

func mapCode(code string) error {
	switch code {
	case "NoSuchKey", "NoSuchBucket", "NoSuchUpload", "NotFound":
		return common.ErrNotFound
	case "AccessDenied", "AllAccessDisabled", "AccountProblem",
		"InvalidAccessKeyId", "SignatureDoesNotMatch", "ExpiredToken",
		"TokenRefreshRequired", "InvalidToken", "AuthorizationHeaderMalformed":
		return common.ErrNotAllowed
	case "NotImplemented":
		return common.ErrNotImplemented
	case "InvalidArgument", "InvalidBucketName", "InvalidRequest", "InvalidRange",
		"InvalidPart", "InvalidPartOrder", "EntityTooLarge", "KeyTooLongError",
		"MalformedXML", "MissingContentLength", "RequestTimeTooSkewed",
		"BucketAlreadyExists", "BucketNotEmpty", "InvalidObjectState":
		return common.ErrNotValid
	case "SlowDown", "RequestTimeout", "RequestTimeoutException", "InternalError",
		"ServiceUnavailable", "BadDigest", "IncompleteBody":
		return common.ErrNotReachable
	default:
		return common.ErrNotReachable
	}
}
