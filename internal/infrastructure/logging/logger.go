package logging

import (
	"io"
	"log/slog"
)

func New(w io.Writer, level slog.Level) *slog.Logger {
	handler := slog.NewJSONHandler(
		w,
		&slog.HandlerOptions{
			Level: level,
		},
	)

	return slog.New(handler)
}
