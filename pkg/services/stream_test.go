package services

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// guardedReader fails once the client it reads through has been closed.
type guardedReader struct {
	data   []byte
	pos    int
	closed *bool
}

func (r *guardedReader) Read(p []byte) (int, error) {
	if r.closed != nil && *r.closed {
		return 0, errors.New("client closed")
	}
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.pos:])
	r.pos += n
	return n, nil
}

func (r *guardedReader) Close() error { return nil }

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func (r failingReader) Close() error { return nil }

// TestRunStreamAttemptCopiesInsideRunner is the regression guard for a stream
// body copied after the client runner returned. RunWithAuth closes the client
// and cancels its context at that point, so the copy would read through a dead
// client and truncate the response.
func TestRunStreamAttemptCopiesInsideRunner(t *testing.T) {
	data := []byte("payload")
	clientClosed := false
	var body bytes.Buffer
	headers := 0

	opened, err := runStreamAttempt(context.Background(), &body, int64(len(data)),
		func() { headers++ },
		func(ctx context.Context, f func(context.Context) error) error {
			defer func() { clientClosed = true }()
			return f(ctx)
		},
		func(ctx context.Context) (io.ReadCloser, error) {
			return &guardedReader{data: data, closed: &clientClosed}, nil
		},
	)

	require.NoError(t, err)
	assert.True(t, opened)
	assert.Equal(t, 1, headers)
	assert.Equal(t, data, body.Bytes(), "the body is copied before the runner returns")
}

func TestRunStreamAttemptWritesHeaderOnlyWithReader(t *testing.T) {
	openErr := errors.New("getParts: CHANNEL_INVALID")
	headerWritten := false

	opened, err := runStreamAttempt(context.Background(), io.Discard, 10,
		func() { headerWritten = true },
		func(ctx context.Context, f func(context.Context) error) error { return f(ctx) },
		func(ctx context.Context) (io.ReadCloser, error) { return nil, openErr },
	)

	require.ErrorIs(t, err, openErr)
	assert.False(t, opened)
	assert.False(t, headerWritten, "a failed attempt leaves the response open for a retry")
}

func TestRunStreamAttemptRejectsNilReader(t *testing.T) {
	headerWritten := false

	opened, err := runStreamAttempt(context.Background(), io.Discard, 10,
		func() { headerWritten = true },
		func(ctx context.Context, f func(context.Context) error) error { return f(ctx) },
		func(ctx context.Context) (io.ReadCloser, error) { return nil, nil },
	)

	require.ErrorIs(t, err, errNilStreamReader)
	assert.False(t, opened)
	assert.False(t, headerWritten)
}

func TestRunStreamAttemptReportsOpenedOnCopyFailure(t *testing.T) {
	copyErr := errors.New("connection reset")

	opened, err := runStreamAttempt(context.Background(), io.Discard, 10,
		func() {},
		func(ctx context.Context, f func(context.Context) error) error { return f(ctx) },
		func(ctx context.Context) (io.ReadCloser, error) { return failingReader{err: copyErr}, nil },
	)

	require.ErrorIs(t, err, copyErr)
	assert.True(t, opened, "a failure after the header cannot be retried")
}
