package services

import (
	"context"
	"errors"
	"io"
)

// errNilStreamReader reports a reader factory that returned neither a reader
// nor an error.
var errNilStreamReader = errors.New("failed to initialise reader")

// runStreamAttempt opens the body reader and copies the requested range inside
// run.
//
// The reader borrows the Telegram client and the context that run provides, so
// it is created and consumed while run keeps the client open. A caller can
// retry the attempt only when nothing has been written yet, which the returned
// opened reports.
func runStreamAttempt(
	ctx context.Context,
	w io.Writer,
	contentLength int64,
	writeHeader func(),
	run func(ctx context.Context, f func(context.Context) error) error,
	openReader func(ctx context.Context) (io.ReadCloser, error),
) (opened bool, err error) {
	err = run(ctx, func(runCtx context.Context) error {
		lr, err := openReader(runCtx)
		if err != nil {
			return err
		}
		if lr == nil {
			return errNilStreamReader
		}
		defer lr.Close()

		writeHeader()
		opened = true

		_, err = io.CopyN(w, lr, contentLength)
		return err
	})
	return opened, err
}
