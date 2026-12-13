// Package utils provides shared tracking, caching, and cleanup helpers.
package utils

import (
	"errors"
	"log/slog"
)

// CloseAndLog reports both errors returned when closing a message queue.
func CloseAndLog(closeQueue func() (error, error), service string) {
	if err := errors.Join(closeQueue()); err != nil {
		slog.Warn("Failed to close message queue", "service", service, "error", err)
	}
}
