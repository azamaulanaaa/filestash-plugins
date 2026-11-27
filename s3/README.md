# S3 stream backend for Filestash

This Go package is a compiled Filestash storage backend. It registers the
backend type `s3_stream`. The backend reads object bytes through a seekable
range reader. It does not cache object bytes on the Filestash server.

## Design

Filestash sends a range request through `FileCat`. `FileCat` looks at the
value that `Cat` returns. When the value implements `io.Seeker`, `FileCat`
calls `Seek` to learn the size and to move to the requested offset. It then
skips `cache.Create`. The skip is the reason that object bytes stay on S3.

The range reader in this package implements `io.ReadSeeker` and
`io.ReadCloser`. It opens the first S3 body only when a caller calls `Read`.
It sends a normal GET for offset 0. It sends a ranged GET for an offset
greater than 0. A short body or a transient error resumes at the exact
current offset. The reader never replays bytes that it already returned.

The backend may send an S3 `HeadObject` request to validate a path and to
learn the object size. It caches that metadata for a short time. It never
stores object bytes.

## Install

- Copy the `s3/` directory to the Filestash plugin tree.

  ```sh
  cp -R s3 server/plugin/plg_backend_s3_stream
  ```

- Add the blank import to `server/plugin/index.go`.

  ```go
  _ "github.com/mickael-kerjean/filestash/server/plugin/plg_backend_s3_stream"
  ```

- Build Filestash with the `fts5` build tag.

  ```sh
  go build --tags fts5 -o dist/filestash cmd/main.go
  ```

The blank import runs the `init` function. The function registers the
backend type `s3_stream`. A build without the import has no such backend.

The package name is `s3stream`. The directory name is
`plg_backend_s3_stream`, because the Filestash plugin loader uses directory
names. The two names can differ.

## Admin configuration

Open the Filestash admin console and add a connection of type
`s3_stream`. The form has these fields:

- `endpoint`: S3 endpoint URL. Leave empty for AWS.
- `region`: AWS region. Example: `us-east-1`.
- `access_key_id`: static access key.
- `secret_access_key`: static secret key.
- `session_token`: session token for temporary static keys.
- `profile`: shared credentials profile name.
- `role_arn`: assume this role before S3 calls.
- `external_id`: external ID for the assumed role.
- `role_session_name`: session name for the assumed role.
- `path_style`: use path-style bucket addresses.
- `encryption_key`: base64 32-byte key for SSE-C.
- `list_timeout`: list timeout in seconds. The default is 30.

The credential rules are:

- Set `access_key_id` and `secret_access_key` to use static keys.
- Add `session_token` for temporary static keys.
- Leave the static fields empty to use the AWS default chain. The chain
  reads environment variables, shared credentials, and instance roles.
- Set `profile` to select one shared credentials profile.
- Set `role_arn` to assume a role. The backend uses the static keys, the
  profile, or the default chain as the base credentials.
- Set `external_id` only with `role_arn`.

Set `endpoint` and `path_style` for S3-compatible stores such as MinIO.
An empty `region` defaults to `us-east-1`. If `endpoint` ends with
`.cloudflarestorage.com`, an empty `region` defaults to `auto`.

The `encryption_key` value must decode from base64 to 32 bytes. The backend
computes the MD5 value and sends both values to the AWS SDK. The SDK encodes
the key for the SSE-C headers.

The root path `/` lists buckets. There is no bucket field. The backend uses
the first path segment as the bucket name. The backend turns off rename and
move for a bucket root. It keeps delete for an empty bucket.

## Metadata cache

The backend caches only metadata. A `HeadObject` result, or the result of a
short list that finds a directory marker, lives in the backend instance for
5 seconds. `Stat` and `Cat` share that entry. A range request thus sends one
HEAD request, not two.

The backend clears the cache after `Mkdir`, `Rm`, `Mv`, `Save`, and `Touch`.
The cache is not shared between backend instances and it never holds object
bytes.

## Limitations

- WebDAV and HLS code paths still cache whole files. They do not use the
  seekable `FileCat` range branch.
- The upstream range parser uses only the first range of a multi-range
  request. It does not support suffix ranges such as `bytes=-500`.
- The upstream range parser does not reject an end offset past the object
  size. It also reports the requested end in `Content-Range`.
- A server that ignores a ranged GET makes `Cat` return an error. The
  reader does not fall back to a full download from offset 0.
- The reader resumes a short body. It cannot resume a body that the caller
  closes.
- SSE-C applies to GET, HEAD, PUT, and copy calls. Test large multipart
  uploads with your S3-compatible server.
- The backend does not support bucket rename, object versioning, object
  lock, or bucket policy management.
- Repeated range views fetch bytes from S3 again. This behavior is by
  design, because the plugin does not cache object bytes.

## Source baseline

The plugin targets Filestash commit
`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`. Check the `/about` page of a
running Filestash server to see the deployed commit.

## Tests

The range reader uses only the Go standard library. The root module runs its
tests without the plugin build tag.

```sh
go test ./...
go vet ./...
gofmt -l .
```

The plugin files carry the `fts5 || filestash` build tag. A plain
`go test ./...` skips them. A build with the `fts5` tag needs the Filestash
module and the AWS SDK for Go v1.

## License

The plugin source in this directory uses the MIT license. A binary that
contains this plugin and Filestash is subject to the Filestash AGPLv3
license, because Filestash is AGPLv3.

No code from the upstream Filestash S3 backend is copied in this package.
The package does not copy, paste, or import `plg_backend_s3`. The
implementation is original. The upstream source was read only for the
public interface signatures and the `FileCat` range behavior.
