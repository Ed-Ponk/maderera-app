package logging

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

type RedactingHandler struct {
	slog.Handler
}

var sensitiveKeys = map[string]bool{
	"password":              true,
	"token":                 true,
	"refresh_token":         true,
	"authorization":         true,
	"jwt_secret":            true,
	"db_root_password":      true,
	"db_migrator_password":  true,
	"db_app_password":       true,
	"initial_owner_password": true,
}

func NewRedactingHandler(h slog.Handler) *RedactingHandler {
	return &RedactingHandler{Handler: h}
}

func (h *RedactingHandler) Handle(ctx context.Context, r slog.Record) error {
	redactedRecord := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		redactedRecord.AddAttrs(redactAttr(a))
		return true
	})
	return h.Handler.Handle(ctx, redactedRecord)
}

func redactAttr(a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	if sensitiveKeys[key] {
		return slog.String(a.Key, "[REDACTED]")
	}
	if a.Value.Kind() == slog.KindGroup {
		attrs := a.Value.Group()
		redactedGroup := make([]slog.Attr, len(attrs))
		for i, subAttr := range attrs {
			redactedGroup[i] = redactAttr(subAttr)
		}
		return slog.Group(a.Key, anySlice(redactedGroup)...)
	}
	return a
}

func anySlice(attrs []slog.Attr) []any {
	result := make([]any, len(attrs))
	for i, a := range attrs {
		result[i] = a
	}
	return result
}

func Setup(env string) *slog.Logger {
	var baseHandler slog.Handler
	if env == "production" {
		baseHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	} else {
		baseHandler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	}
	handler := NewRedactingHandler(baseHandler)
	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger
}
