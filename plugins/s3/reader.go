// SPDX-License-Identifier: MIT

// Package s3stream implements a Filestash S3 storage backend with a
// seekable range reader.
package s3stream

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

var (
	// ErrClosed shows that the caller used a closed reader.
	ErrClosed = errors.New("s3stream: the reader is closed")
	// ErrNegativeOffset shows that the caller used a negative offset.
	ErrNegativeOffset = errors.New("s3stream: the offset is negative")
	// ErrOffsetPastEnd shows that the caller used an offset past the size.
	ErrOffsetPastEnd = errors.New("s3stream: the offset is past the object size")
)

// maxResumeAttempts limits the retries after a body error with no progress.
const maxResumeAttempts = 5

// ObjectSource opens one object at a byte offset.
// Open returns a body and the total object size.
// A total size below 0 shows that the size is not known.
type ObjectSource interface {
	Open(ctx context.Context, offset int64) (io.ReadCloser, int64, error)
	Size(ctx context.Context) (int64, error)
}

// RangeReader reads one object from a series of HTTP bodies.
// It implements io.ReadSeeker and io.ReadCloser.
// The caller must not use a RangeReader from many goroutines at the same time.
type RangeReader struct {
	mu        sync.Mutex
	ctx       context.Context
	src       ObjectSource
	pos       int64
	size      int64
	sizeKnown bool
	body      io.ReadCloser
	closed    bool
}

var (
	_ io.ReadSeeker = (*RangeReader)(nil)
	_ io.ReadCloser = (*RangeReader)(nil)
)

// NewRangeReader makes a reader for one object.
// A size below 0 shows that the size is not known.
func NewRangeReader(ctx context.Context, src ObjectSource, size int64) *RangeReader {
	if ctx == nil {
		ctx = context.Background()
	}
	r := &RangeReader{
		ctx:  ctx,
		src:  src,
		size: -1,
	}
	if size >= 0 {
		r.size = size
		r.sizeKnown = true
	}
	return r
}

// Read reads object bytes at the current offset.
// Read opens the first body on the first call.
// Read resumes at the current offset after a short body or an error.
func (r *RangeReader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return 0, ErrClosed
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.sizeKnown && r.pos >= r.size {
		r.closeBody()
		return 0, io.EOF
	}

	failures := 0
	for {
		if r.body == nil {
			body, total, err := r.src.Open(r.ctx, r.pos)
			if err != nil {
				return 0, err
			}
			if body == nil {
				return 0, errors.New("s3stream: the source returned a nil body")
			}
			r.body = body
			if total >= 0 {
				r.size = total
				r.sizeKnown = true
			}
			if r.sizeKnown && r.pos >= r.size {
				r.closeBody()
				return 0, io.EOF
			}
		}

		n, err := r.body.Read(p)
		if n > 0 {
			r.pos += int64(n)
			if err != nil {
				r.closeBody()
			}
			return n, nil
		}
		if err == nil {
			failures++
			if failures >= maxResumeAttempts {
				return 0, io.ErrNoProgress
			}
			continue
		}

		r.closeBody()
		if r.sizeKnown && r.pos >= r.size {
			return 0, io.EOF
		}
		if errors.Is(err, io.EOF) && !r.sizeKnown {
			total, sizeErr := r.src.Size(r.ctx)
			if sizeErr != nil {
				return 0, sizeErr
			}
			if total >= 0 {
				r.size = total
				r.sizeKnown = true
			}
			if !r.sizeKnown || r.pos >= r.size {
				return 0, io.EOF
			}
		}

		failures++
		if failures >= maxResumeAttempts {
			return 0, err
		}
	}
}

// Seek moves the read offset and closes the current body when the offset
// changes.
func (r *RangeReader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return 0, ErrClosed
	}

	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		sum, ok := addOffset(r.pos, offset)
		if !ok {
			return 0, ErrOffsetPastEnd
		}
		next = sum
	case io.SeekEnd:
		if !r.sizeKnown {
			size, err := r.src.Size(r.ctx)
			if err != nil {
				return 0, err
			}
			if size < 0 {
				return 0, errors.New("s3stream: the source did not return the object size")
			}
			r.size = size
			r.sizeKnown = true
		}
		sum, ok := addOffset(r.size, offset)
		if !ok {
			return 0, ErrOffsetPastEnd
		}
		next = sum
	default:
		return 0, fmt.Errorf("s3stream: the whence value is not valid: %d", whence)
	}

	if next < 0 {
		return 0, ErrNegativeOffset
	}
	if r.sizeKnown && next > r.size {
		return 0, ErrOffsetPastEnd
	}
	if next != r.pos {
		r.closeBody()
		r.pos = next
	}
	return next, nil
}

// Close closes the current body. Close is idempotent.
func (r *RangeReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil
	}
	r.closed = true
	return r.closeBody()
}

func (r *RangeReader) closeBody() error {
	if r.body == nil {
		return nil
	}
	err := r.body.Close()
	r.body = nil
	return err
}

const (
	maxInt64 = int64(^uint64(0) >> 1)
	minInt64 = -maxInt64 - 1
)

func addOffset(base int64, delta int64) (int64, bool) {
	if delta > 0 && base > maxInt64-delta {
		return 0, false
	}
	if delta < 0 && base < minInt64-delta {
		return 0, false
	}
	return base + delta, true
}
