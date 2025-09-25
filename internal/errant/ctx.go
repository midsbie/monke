package errant

import "context"

func Cause(ctx context.Context) error {
	if err := context.Cause(ctx); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return context.Canceled
}
