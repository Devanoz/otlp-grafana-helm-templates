package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"payment-grafana/order-service/internal/infra/logger"
	"payment-grafana/order-service/internal/infra/logging"
	"payment-grafana/order-service/internal/infra/tracing"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const serviceName = "order-service"
const defaultPaymentServiceURL = "http://localhost:8081"

type createOrderRequest struct {
	CustomerID string `json:"customer_id"`
	ProductID  string `json:"product_id"`
	Quantity   int    `json:"quantity"`
}

type paymentRequest struct {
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

type orderResponse struct {
	ID         string          `json:"id"`
	CustomerID string          `json:"customer_id"`
	ProductID  string          `json:"product_id"`
	Quantity   int             `json:"quantity"`
	Status     string          `json:"status"`
	CreatedAt  string          `json:"created_at"`
	Payment    paymentResponse `json:"payment"`
}

type paymentClient struct {
	baseURL    string
	httpClient *http.Client
}

func newPaymentClient(baseURL string) paymentClient {
	if baseURL == "" {
		baseURL = defaultPaymentServiceURL
	}

	return paymentClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 3 * time.Second,
		},
	}
}

func (c paymentClient) CreatePayment(ctx context.Context, req paymentRequest) (paymentResponse, error) {
	var payment paymentResponse

	payload, err := json.Marshal(req)
	if err != nil {
		return payment, fmt.Errorf("marshal payment request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/payments", bytes.NewReader(payload))
	if err != nil {
		return payment, fmt.Errorf("create payment request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	otel.GetTextMapPropagator().Inject(ctx, propagationHeaderCarrier(httpReq.Header))

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return payment, fmt.Errorf("call payment service: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return payment, fmt.Errorf("read payment response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return payment, fmt.Errorf("payment service returned %d: %s", resp.StatusCode, string(body))
	}

	if err := json.Unmarshal(body, &payment); err != nil {
		return payment, fmt.Errorf("decode payment response: %w", err)
	}
	if payment.PaymentID == "" || payment.OrderID == "" || payment.Status == "" {
		return payment, fmt.Errorf("payment response missing required fields")
	}

	return payment, nil
}

type propagationHeaderCarrier http.Header

func (c propagationHeaderCarrier) Get(key string) string {
	return http.Header(c).Get(key)
}

func (c propagationHeaderCarrier) Set(key, value string) {
	http.Header(c).Set(key, value)
}

func (c propagationHeaderCarrier) Keys() []string {
	keys := make([]string, 0, len(c))
	for key := range c {
		keys = append(keys, key)
	}
	return keys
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
	payments := newPaymentClient(os.Getenv("PAYMENT_SERVICE_URL"))
	app := newApp(log, payments)

	log.Info(context.Background(), "order_service_listening", map[string]any{
		"addr":                ":8080",
		"payment_service_url": payments.baseURL,
	})
	if err := app.Listen(":8080"); err != nil {
		log.Error(context.Background(), "order_service_stopped", err, nil)
	}
}

type paymentCreator interface {
	CreatePayment(ctx context.Context, req paymentRequest) (paymentResponse, error)
}

func newApp(log interface {
	Debug(context.Context, string, map[string]any)
	Info(context.Context, string, map[string]any)
	Error(context.Context, string, error, map[string]any)
}, payments paymentCreator) *fiber.App {
	app := fiber.New()
	app.Use(tracing.Middleware(serviceName))

	app.Get("/health", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"status": "ok"})
	})

	app.Post("/orders", func(c fiber.Ctx) error {
		ctx := c.Context()

		tracer := otel.Tracer(serviceName)
		ctx, span := tracer.Start(ctx, "create_order")
		defer span.End()

		var req createOrderRequest
		if err := c.Bind().Body(&req); err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "order_create_invalid_body", err, map[string]any{
				"path": c.Path(),
			})
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
		}

		payload, _ := json.Marshal(req)

		span.AddEvent("order.request", trace.WithAttributes(
			attribute.String("json", string(payload)),
		))

		if req.CustomerID == "" || req.ProductID == "" || req.Quantity <= 0 {
			span.SetStatus(codes.Error, "validation failed")

			log.Debug(ctx, "order_create_validation_failed", map[string]any{
				"customer_id": req.CustomerID,
				"product_id":  req.ProductID,
				"quantity":    req.Quantity,
			})
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "customer_id, product_id, and positive quantity are required"})
		}

		now := time.Now().UTC()
		order := orderResponse{
			ID:         fmt.Sprintf("ord_%d", now.UnixNano()),
			CustomerID: req.CustomerID,
			ProductID:  req.ProductID,
			Quantity:   req.Quantity,
			Status:     "created",
			CreatedAt:  now.Format(time.RFC3339),
		}

		log.Info(ctx, fmt.Sprintf("order created for user [%s]", order.CustomerID), map[string]any{
			"order_id":    order.ID,
			"customer_id": order.CustomerID,
			"product_id":  order.ProductID,
			"quantity":    order.Quantity,
		})

		payment, err := payments.CreatePayment(ctx, paymentRequest{
			OrderID:    order.ID,
			CustomerID: order.CustomerID,
			ProductID:  order.ProductID,
			Quantity:   order.Quantity,
		})
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
			log.Error(ctx, "order_payment_failed", err, map[string]any{
				"order_id":    order.ID,
				"customer_id": order.CustomerID,
				"product_id":  order.ProductID,
				"quantity":    order.Quantity,
			})
			return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "payment service failed"})
		}

		order.Payment = payment

		span.SetAttributes(attribute.String("order.status", "created"))
		span.SetAttributes(attribute.String("payment.status", payment.Status))
		span.SetStatus(codes.Ok, "order created")

		return c.Status(fiber.StatusCreated).JSON(order)
	})

	return app
}
