package main

import (
	"context"
	"fmt"
	"os"
	"payment-grafana/payment-service/internal/infra/logger"
	"payment-grafana/payment-service/internal/infra/logging"
	"payment-grafana/payment-service/internal/infra/tracing"
	"time"

	"github.com/gofiber/fiber/v3"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

const serviceName = "payment-service"

type createPaymentRequest struct {
	OrderID    string `json:"order_id"`
	CustomerID string `json:"customer_id"`
	ProductID  string `json:"product_id"`
	Quantity   int    `json:"quantity"`
}

type paymentResponse struct {
	PaymentID string `json:"payment_id"`
	OrderID   string `json:"order_id"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

func main() {
	shutdownTracing, err := tracing.Configure(context.Background(), serviceName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure tracing: %v\n", err)
	} else {
		defer func() {
			if err := shutdownTracing(context.Background()); err != nil {
				fmt.Fprintf(os.Stderr, "shutdown tracing: %v\n", err)
			}
		}()
	}

	shutdownLogging, err := logging.Configure(context.Background(), serviceName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "configure logging: %v\n", err)
	} else {
		defer func() {
			if err := shutdownLogging(context.Background()); err != nil {
				fmt.Fprintf(os.Stderr, "shutdown logging: %v\n", err)
			}
		}()
	}

	log := logger.NewOTelBridgedLogger()
	app := newApp(log)

	log.Info(context.Background(), "payment_service_listening", map[string]any{
		"addr": ":8080",
	})
	if err := app.Listen(":8080"); err != nil {
		log.Error(context.Background(), "payment_service_stopped", err, nil)
	}
}

func newApp(log interface {
	Debug(context.Context, string, map[string]any)
	Info(context.Context, string, map[string]any)
	Error(context.Context, string, error, map[string]any)
}) *fiber.App {
	app := fiber.New()
	app.Use(tracing.Middleware(serviceName))

	app.Get("/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	app.Post("/payments", func(c fiber.Ctx) error {
		ctx := c.Context()

		tracer := otel.Tracer(serviceName)
		ctx, span := tracer.Start(ctx, "create_payment")
		defer span.End()

		var req createPaymentRequest
		if err := c.Bind().Body(&req); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "payment_create_invalid_body", err, map[string]any{
				"path": c.Path(),
			})
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}

		if req.OrderID == "" || req.CustomerID == "" || req.ProductID == "" || req.Quantity <= 0 {
			span.SetStatus(codes.Error, "validation failed")
			log.Debug(ctx, "payment_create_validation_failed", map[string]any{
				"order_id":    req.OrderID,
				"customer_id": req.CustomerID,
				"product_id":  req.ProductID,
				"quantity":    req.Quantity,
			})
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "order_id, customer_id, product_id, and positive quantity are required"})
		}

		now := time.Now().UTC()
		payment := paymentResponse{
			PaymentID: fmt.Sprintf("pay_%d", now.UnixNano()),
			OrderID:   req.OrderID,
			Status:    "paid",
			CreatedAt: now.Format(time.RFC3339),
		}

		log.Info(ctx, "payment_created", map[string]any{
			"payment_id":  payment.PaymentID,
			"order_id":    payment.OrderID,
			"customer_id": req.CustomerID,
			"product_id":  req.ProductID,
			"quantity":    req.Quantity,
		})

		span.SetAttributes(
			attribute.String("payment.status", payment.Status),
			attribute.String("payment.id", payment.PaymentID),
			attribute.String("order.id", payment.OrderID),
		)
		span.SetStatus(codes.Ok, "payment created")

		return c.Status(fiber.StatusCreated).JSON(payment)
	})

	return app
}
