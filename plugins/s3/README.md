# S3 drop-in backend for Filestash

This Go package is a compiled Filestash storage backend. It registers the
backend type `s3`. It replaces the upstream `plg_backend_s3` plugin.
Existing S3 connections keep their type, admin fields, config keys, paths,
and credentials. The only intended behavior change is no object-byte cache
on range requests.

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

- Copy the `plugins/s3/` directory to the Filestash plugin tree.

  ```sh
  cp -R plugins/s3 server/plugin/plg_backend_s3_stream
  ```

- Remove the upstream S3 blank import from `server/plugin/index.go`.

  ```go
  _ "github.com/mickael-kerjean/filestash/server/plugin/plg_backend_s3"
  ```

- Add the blank import for this plugin.

  ```go
  _ "github.com/mickael-kerjean/filestash/server/plugin/plg_backend_s3_stream"
  ```

- Build Filestash with the `fts5` build tag.

  ```sh
  go build --tags fts5 -o dist/filestash cmd/main.go
  ```

The blank import runs the `init` function. The function registers the
backend type `s3`. A build without the import has no S3 backend.

Existing connections need no migration. A connection that uses
`"type": "s3"` loads this backend after the rebuild.

## Admin form

The form keeps the upstream field contract:

- `type`: hidden value `s3`.
- `access_key_id`: static access key.
- `secret_access_key`: static secret key.
- `advanced`: switch that shows the advanced fields.
- `region`: AWS region.
- `endpoint`: S3 endpoint URL.
- `role_arn`: role to assume.
- `session_token`: session token for temporary static keys.
- `path`: ignored. The upstream backend also ignores it.
- `encryption_key`: SSE-C key.
- `number_thread`: copy worker count for `Mv`.
- `metadata`: comma-separated `key=value` object metadata.
- `timeout`: list timeout in seconds.

The advanced switch targets these field IDs: `s3_region`, `s3_endpoint`,
`s3_role_arn`, `s3_session_token`, `s3_path`, `s3_encryption_key`,
`s3_number_thread`, `s3_timeout`, and `s3_metadata`.

The form does not show `path_style`, `profile`, `external_id`,
`role_session_name`, or `list_timeout`. The code still reads these keys
when an existing config contains them.

## Credentials

- Set `access_key_id` and `secret_access_key` to use static keys.
- Add `session_token` for temporary static keys.
- Leave the static fields empty to use the AWS default chain.
- Set `role_arn` to assume a role.
- A legacy `profile` key selects a shared credentials profile.
- Legacy `external_id` and `role_session_name` keys configure the role.

The backend uses static keys, a profile, or the default chain as the base
credentials for the assumed role.

## Region and addressing

An empty `region` makes the backend call `GetBucketLocation` for each
bucket. It caches the result for 5 minutes. An empty location result means
`us-east-1`. The legacy `EU` result means `eu-west-1`. A failed lookup
falls back to `us-east-1`.

An endpoint that ends with `.cloudflarestorage.com` keeps `auto` when the
region is empty. The backend always sets the AWS config region.

`Mkdir` on a new bucket does not fail when the location lookup fails. It
uses the configured region or `us-east-1`. It does not send a
`CreateBucketConfiguration` for `us-east-1` or `auto`.

Path-style addressing is on by default. A legacy `path_style` key can turn
it off. The new form has no `path_style` field.

`encryption_key` accepts the upstream raw 32-character value. It also
accepts a base64 value that decodes to 32 bytes.

## Metadata and object writes

`metadata` holds comma-separated `key=value` pairs. The backend applies the
metadata to `Save`, `Touch`, and directory-marker `Mkdir` calls. It skips an
empty key and a pair without `=`.

`number_thread` sets the number of concurrent copies in `Mv`. The default
is 50. A value from 1 to 5000 is valid. A value outside that range gives 2.
`Rm` does not use the worker count. It uses batched `DeleteObjects` calls.

`timeout` sets a soft deadline for one bucket listing. The backend returns
the files that it collected when the deadline passes. It does not fail the
request. An empty value gives no deadline. The timeout does not apply to
`ListBuckets`, `Stat`, `Rm`, `Mv`, or prefix deletion. A legacy
`list_timeout` key is the fallback for configs written by an earlier version
of this plugin.

## Metadata cache

The backend caches only metadata. A `HeadObject` result, or the result of a
short list that finds a directory marker, lives in the backend instance for
5 seconds. `Stat` and `Cat` share that entry. A range request thus sends one
HEAD request, not two.

The backend clears the metadata cache after `Mkdir`, `Rm`, `Mv`, `Save`, and
`Touch`. The region cache uses a separate 5-minute entry per bucket. Neither
cache holds object bytes.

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

The config helpers use only the Go standard library. The root module runs
their tests without the plugin build tag.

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
public interface signatures, the admin field contract, and the `FileCat`
range behavior.
