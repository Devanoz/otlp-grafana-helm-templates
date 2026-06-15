package domain

import "context"

type Logger interface {
	Debug(ctx context.Context, msg string, attrs map[string]any)
	Info(ctx context.Context, msg string, attrs map[string]any)
	Error(ctx context.Context, msg string, err error, attrs map[string]any)
}
