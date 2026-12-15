package jumpway

import (
	"context"
	"time"
)

// sleepCtx waits for d to pass, or for ctx to be done, when it returns ctx.Err().
func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
