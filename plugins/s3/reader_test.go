// SPDX-License-Identifier: MIT

package s3stream

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
)

type fakeBody struct {
	mu         sync.Mutex
	reader     *bytes.Reader
	limit      int
	err        error
	read       int
	closeCount int
}

func (b *fakeBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.limit >= 0 {
		left := b.limit - b.read
		if left <= 0 {
			return 0, b.err
		}
		if len(p) > left {
			p = p[:left]
		}
	}
	n, err := b.reader.Read(p)
	b.read += n
	if n > 0 && b.limit >= 0 && b.read >= b.limit {
		return n, b.err
	}
	return n, err
}

func (b *fakeBody) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closeCount++
	return nil
}

func (b *fakeBody) closes() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closeCount
}

type fakeSource struct {
	mu         sync.Mutex
	data       []byte
	total      int64
	opens      []int64
	sizeCalls  int
	bodies     []*fakeBody
	interrupts map[int64]int
	openErr    error
	sizeErr    error
}

func newFakeSource(data []byte, total int64) *fakeSource {
	return &fakeSource{
		data:       data,
		total:      total,
		interrupts: make(map[int64]int),
	}
}

func (s *fakeSource) Open(ctx context.Context, offset int64) (io.ReadCloser, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.opens = append(s.opens, offset)
	if s.openErr != nil {
		return nil, -1, s.openErr
	}
	start := offset
	if start < 0 {
		start = 0
	}
	if start > int64(len(s.data)) {
		start = int64(len(s.data))
	}
	body := &fakeBody{
		reader: bytes.NewReader(s.data[start:]),
		limit:  -1,
	}
	if limit, ok := s.interrupts[offset]; ok {
		body.limit = limit
		body.err = io.ErrUnexpectedEOF
		delete(s.interrupts, offset)
	}
	s.bodies = append(s.bodies, body)
	return body, s.total, nil
}

func (s *fakeSource) Size(ctx context.Context) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.sizeCalls++
	if s.sizeErr != nil {
		return 0, s.sizeErr
	}
	return s.total, nil
}

func (s *fakeSource) openOffsets() []int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]int64, len(s.opens))
	copy(out, s.opens)
	return out
}

func (s *fakeSource) sizeCallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sizeCalls
}

func (s *fakeSource) lastBody(t *testing.T) *fakeBody {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.bodies) == 0 {
		t.Fatal("the source did not open a body")
	}
	return s.bodies[len(s.bodies)-1]
}

func readAll(t *testing.T, r *RangeReader) []byte {
	t.Helper()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("ReadAll returned an error: %v", err)
	}
	return out
}

func TestRangeReaderSeekEndUsesKnownSizeWithoutOpen(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 10)
	r := NewRangeReader(context.Background(), src, 10)

	got, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatalf("Seek returned an error: %v", err)
	}
	if got != 10 {
		t.Fatalf("Seek returned %d, want 10", got)
	}
	if len(src.openOffsets()) != 0 {
		t.Fatalf("Seek opened %d bodies, want 0", len(src.openOffsets()))
	}
	if src.sizeCallCount() != 0 {
		t.Fatalf("Seek called Size %d times, want 0", src.sizeCallCount())
	}
}

func TestRangeReaderSeekEndAsksSourceForUnknownSize(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 42)
	r := NewRangeReader(context.Background(), src, -1)

	got, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatalf("Seek returned an error: %v", err)
	}
	if got != 42 {
		t.Fatalf("Seek returned %d, want 42", got)
	}
	if len(src.openOffsets()) != 0 {
		t.Fatalf("Seek opened %d bodies, want 0", len(src.openOffsets()))
	}
	if src.sizeCallCount() != 1 {
		t.Fatalf("Seek called Size %d times, want 1", src.sizeCallCount())
	}
}

func TestRangeReaderSeeksFromStartCurrentAndEnd(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 10)
	r := NewRangeReader(context.Background(), src, 10)

	tests := []struct {
		name   string
		offset int64
		whence int
		want   int64
	}{
		{name: "start", offset: 3, whence: io.SeekStart, want: 3},
		{name: "current forward", offset: 2, whence: io.SeekCurrent, want: 5},
		{name: "current back", offset: -1, whence: io.SeekCurrent, want: 4},
		{name: "end", offset: -5, whence: io.SeekEnd, want: 5},
		{name: "end of object", offset: 0, whence: io.SeekEnd, want: 10},
		{name: "start of object", offset: 0, whence: io.SeekStart, want: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := r.Seek(test.offset, test.whence)
			if err != nil {
				t.Fatalf("Seek returned an error: %v", err)
			}
			if got != test.want {
				t.Fatalf("Seek returned %d, want %d", got, test.want)
			}
		})
	}
}

func TestRangeReaderRejectsBadOffsets(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 10)
	r := NewRangeReader(context.Background(), src, 10)

	tests := []struct {
		name   string
		offset int64
		whence int
		want   error
	}{
		{name: "negative start", offset: -1, whence: io.SeekStart, want: ErrNegativeOffset},
		{name: "negative current", offset: -1, whence: io.SeekCurrent, want: ErrNegativeOffset},
		{name: "past end", offset: 11, whence: io.SeekStart, want: ErrOffsetPastEnd},
		{name: "past end from end", offset: 1, whence: io.SeekEnd, want: ErrOffsetPastEnd},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := r.Seek(test.offset, test.whence)
			if !errors.Is(err, test.want) {
				t.Fatalf("Seek returned %v, want %v", err, test.want)
			}
		})
	}

	if _, err := r.Seek(0, 99); err == nil {
		t.Fatal("Seek accepted an invalid whence value")
	}
}

func TestRangeReaderOpensNormalBodyAtZero(t *testing.T) {
	src := newFakeSource([]byte("abcdef"), 6)
	r := NewRangeReader(context.Background(), src, 6)
	defer r.Close()

	got := readAll(t, r)
	if string(got) != "abcdef" {
		t.Fatalf("ReadAll returned %q, want %q", got, "abcdef")
	}
	offsets := src.openOffsets()
	if len(offsets) != 1 || offsets[0] != 0 {
		t.Fatalf("the source opened at %v, want [0]", offsets)
	}
}

func TestRangeReaderOpensRangedBodyAfterSeek(t *testing.T) {
	src := newFakeSource([]byte("abcdef"), 6)
	r := NewRangeReader(context.Background(), src, 6)
	defer r.Close()

	if _, err := r.Seek(3, io.SeekStart); err != nil {
		t.Fatalf("Seek returned an error: %v", err)
	}
	got := readAll(t, r)
	if string(got) != "def" {
		t.Fatalf("ReadAll returned %q, want %q", got, "def")
	}
	offsets := src.openOffsets()
	if len(offsets) != 1 || offsets[0] != 3 {
		t.Fatalf("the source opened at %v, want [3]", offsets)
	}
}

func TestRangeReaderSeekClosesCurrentBody(t *testing.T) {
	src := newFakeSource([]byte("abcdef"), 6)
	r := NewRangeReader(context.Background(), src, 6)
	defer r.Close()

	buf := make([]byte, 2)
	if _, err := r.Read(buf); err != nil {
		t.Fatalf("Read returned an error: %v", err)
	}
	body := src.lastBody(t)
	if body.closes() != 0 {
		t.Fatalf("the body closed %d times before Seek, want 0", body.closes())
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek returned an error: %v", err)
	}
	if body.closes() != 1 {
		t.Fatalf("the body closed %d times after Seek, want 1", body.closes())
	}
}

func TestRangeReaderEmptyObjectReturnsEOFWithoutOpen(t *testing.T) {
	src := newFakeSource(nil, 0)
	r := NewRangeReader(context.Background(), src, 0)
	defer r.Close()

	buf := make([]byte, 1)
	n, err := r.Read(buf)
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("Read returned (%d, %v), want (0, EOF)", n, err)
	}
	if len(src.openOffsets()) != 0 {
		t.Fatalf("Read opened %d bodies, want 0", len(src.openOffsets()))
	}
}

func TestRangeReaderResumesAfterInterruptedStream(t *testing.T) {
	data := []byte("0123456789")
	src := newFakeSource(data, int64(len(data)))
	src.interrupts[0] = 4
	r := NewRangeReader(context.Background(), src, int64(len(data)))
	defer r.Close()

	got := readAll(t, r)
	if !bytes.Equal(got, data) {
		t.Fatalf("ReadAll returned %q, want %q", got, data)
	}
	offsets := src.openOffsets()
	if len(offsets) != 2 || offsets[0] != 0 || offsets[1] != 4 {
		t.Fatalf("the source opened at %v, want [0 4]", offsets)
	}
}

func TestRangeReaderResumesAfterErrorWithoutProgress(t *testing.T) {
	data := []byte("abcdef")
	src := newFakeSource(data, int64(len(data)))
	src.interrupts[0] = 0
	r := NewRangeReader(context.Background(), src, int64(len(data)))
	defer r.Close()

	got := readAll(t, r)
	if !bytes.Equal(got, data) {
		t.Fatalf("ReadAll returned %q, want %q", got, data)
	}
	offsets := src.openOffsets()
	if len(offsets) != 2 || offsets[0] != 0 || offsets[1] != 0 {
		t.Fatalf("the source opened at %v, want [0 0]", offsets)
	}
}

func TestRangeReaderLearnsSizeFromOpen(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 10)
	r := NewRangeReader(context.Background(), src, -1)
	defer r.Close()

	buf := make([]byte, 1)
	if _, err := r.Read(buf); err != nil {
		t.Fatalf("Read returned an error: %v", err)
	}
	got, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatalf("Seek returned an error: %v", err)
	}
	if got != 10 {
		t.Fatalf("Seek returned %d, want 10", got)
	}
	if src.sizeCallCount() != 0 {
		t.Fatalf("Seek called Size %d times, want 0", src.sizeCallCount())
	}
}

func TestRangeReaderCloseIsIdempotent(t *testing.T) {
	src := newFakeSource([]byte("abcdef"), 6)
	r := NewRangeReader(context.Background(), src, 6)

	buf := make([]byte, 1)
	if _, err := r.Read(buf); err != nil {
		t.Fatalf("Read returned an error: %v", err)
	}
	body := src.lastBody(t)
	if err := r.Close(); err != nil {
		t.Fatalf("Close returned an error: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("the second Close returned an error: %v", err)
	}
	if body.closes() != 1 {
		t.Fatalf("the body closed %d times, want 1", body.closes())
	}
	if _, err := r.Read(buf); !errors.Is(err, ErrClosed) {
		t.Fatalf("Read returned %v, want ErrClosed", err)
	}
	if _, err := r.Seek(0, io.SeekStart); !errors.Is(err, ErrClosed) {
		t.Fatalf("Seek returned %v, want ErrClosed", err)
	}
}

func TestRangeReaderConcurrentAccess(t *testing.T) {
	src := newFakeSource([]byte("0123456789"), 10)
	r := NewRangeReader(context.Background(), src, 10)
	defer r.Close()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, 1)
			for j := 0; j < 100; j++ {
				r.Seek(int64(j%10), io.SeekStart)
				r.Read(buf)
			}
		}()
	}
	wg.Wait()
}
