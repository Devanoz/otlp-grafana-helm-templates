package logger

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"payment-grafana/payment-service/internal/domain"
	"time"

	"github.com/rs/zerolog"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/log/global"
	"go.opentelemetry.io/otel/trace"
)

type otelBridgedLogger struct {
	stdout zerolog.Logger
	otel   log.Logger
}

func NewOTelBridgedLogger() domain.Logger {
	provider := global.GetLoggerProvider()
	zLogger := zerolog.New(os.Stdout).With().Timestamp().Logger()

	return &otelBridgedLogger{
		stdout: zLogger,
		otel:   provider.Logger("payment-grafana/payment-service"),
	}
}

func (l *otelBridgedLogger) Debug(ctx context.Context, msg string, attrs map[string]any) {
	event := l.stdout.Debug().Ctx(ctx)
	event.Str("event", msg)
	addAttrs(ctx, event, attrs)
	event.Msg(msg)
	l.emitOTel(ctx, log.SeverityDebug, "debug", msg, nil, attrs)
}

func (l *otelBridgedLogger) Info(ctx context.Context, msg string, attrs map[string]any) {
	event := l.stdout.Info().Ctx(ctx)
	event.Str("event", msg)
	addAttrs(ctx, event, attrs)
	event.Msg(msg)
	l.emitOTel(ctx, log.SeverityInfo, "info", msg, nil, attrs)
}

func (l *otelBridgedLogger) Error(ctx context.Context, msg string, err error, attrs map[string]any) {
	event := l.stdout.Error().Ctx(ctx).Err(err)
	event.Str("event", msg)
	addAttrs(ctx, event, attrs)
	event.Msg(msg)
	l.emitOTel(ctx, log.SeverityError, "error", msg, err, attrs)
}

func (l *otelBridgedLogger) emitOTel(ctx context.Context, severity log.Severity, severityText string, msg string, err error, attrs map[string]any) {
	record := log.Record{}
	record.SetTimestamp(time.Now())
	record.SetObservedTimestamp(time.Now())
	record.SetSeverity(severity)
	record.SetSeverityText(severityText)
	record.SetBody(log.StringValue(msg))
	record.SetEventName(msg)
	record.AddAttributes(log.String("event", msg))

	for k, v := range attrs {
		record.AddAttributes(logAttr(k, v))
	}
	if err != nil {
		record.SetErr(err)
		record.AddAttributes(log.String("error", err.Error()))
	}

	l.otel.Emit(ctx, record)
}

func logAttr(key string, value any) log.KeyValue {
	switch v := value.(type) {
	case nil:
		return log.Empty(key)
	case string:
		return log.String(key, v)
	case bool:
		return log.Bool(key, v)
	case int:
		return log.Int(key, v)
	case int8:
		return log.Int64(key, int64(v))
	case int16:
		return log.Int64(key, int64(v))
	case int32:
		return log.Int64(key, int64(v))
	case int64:
		return log.Int64(key, v)
	case uint:
		return log.Int64(key, int64(v))
	case uint8:
		return log.Int64(key, int64(v))
	case uint16:
		return log.Int64(key, int64(v))
	case uint32:
		return log.Int64(key, int64(v))
	case uint64:
		return log.Int64(key, int64(v))
	case float32:
		return log.Float64(key, float64(v))
	case float64:
		return log.Float64(key, v)
	default:
		payload, err := json.Marshal(v)
		if err == nil {
			return log.String(key, string(payload))
		}
		return log.String(key, fmt.Sprint(v))
	}
}

func addAttrs(ctx context.Context, event *zerolog.Event, attrs map[string]any) {
	spanContext := trace.SpanContextFromContext(ctx)
	if spanContext.IsValid() {
		event.
			Str("trace_id", spanContext.TraceID().String()).
			Str("span_id", spanContext.SpanID().String())
	}
	for k, v := range attrs {
		event.Interface(k, v)
	}
}
