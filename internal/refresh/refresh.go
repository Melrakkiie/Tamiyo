// Package refresh runs the background refreshes of data fetched from outside.
package refresh

import (
	"context"
	"time"

	"go.uber.org/zap"
)

// Run calls fn now, then every interval, or after retry when it failed, until
// ctx is done.
func Run(ctx context.Context, fn func(context.Context) error, interval, retry time.Duration, logger *zap.Logger, failure string) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		delay := interval
		if err := fn(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Warn(failure, zap.Error(err), zap.Duration("retry_in", retry))
			delay = retry
		}
		timer.Reset(delay)
	}
}
