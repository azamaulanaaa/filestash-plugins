<!-- SPDX-License-Identifier: MIT -->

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

## Source baseline

The plugin targets Filestash commit
`283d75bad7b799ab6233a32a0d5d038c5d2ed3cd`. Check the `/about` page of a
running Filestash server to see the deployed commit.

## License

The plugin source in this directory uses the MIT license. A binary that
contains this plugin and Filestash is subject to the Filestash AGPLv3
license, because Filestash is AGPLv3.

No code from the upstream Filestash S3 backend is copied in this package.
The implementation is original. The upstream source was read only for the
public interface signatures and the `FileCat` range behavior.
