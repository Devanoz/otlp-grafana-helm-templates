package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"testing"
)

type testLogger struct{}

func (testLogger) Debug(context.Context, string, map[string]any)        {}
func (testLogger) Info(context.Context, string, map[string]any)         {}
func (testLogger) Error(context.Context, string, error, map[string]any) {}

type stubPaymentCreator struct {
	response paymentResponse
	err      error
	request  paymentRequest
}

func (s *stubPaymentCreator) CreatePayment(ctx context.Context, req paymentRequest) (paymentResponse, error) {
	s.request = req
	return s.response, s.err
}

func TestCreateOrderCallsPayment(t *testing.T) {
	payments := &stubPaymentCreator{
		response: paymentResponse{
			PaymentID: "pay_1",
			OrderID:   "ord_1",
			Status:    "paid",
			CreatedAt: "2026-06-14T00:00:00Z",
		},
	}
	app := newApp(testLogger{}, payments)

	req, err := http.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(`{"customer_id":"cust_1","product_id":"prod_1","quantity":2}`))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		payload, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d, body=%s", resp.StatusCode, http.StatusCreated, string(payload))
	}

	if payments.request.OrderID == "" {
		t.Fatal("payment request order_id is empty")
	}
	if payments.request.CustomerID != "cust_1" || payments.request.ProductID != "prod_1" || payments.request.Quantity != 2 {
		t.Fatalf("payment request = %+v", payments.request)
	}

	var order orderResponse
	if err := json.NewDecoder(resp.Body).Decode(&order); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if order.Payment.PaymentID != "pay_1" {
		t.Fatalf("payment_id = %q, want pay_1", order.Payment.PaymentID)
	}
	if order.Payment.Status != "paid" {
		t.Fatalf("payment status = %q, want paid", order.Payment.Status)
	}
}

func TestCreateOrderPaymentFailure(t *testing.T) {
	payments := &stubPaymentCreator{err: errors.New("payment unavailable")}
	app := newApp(testLogger{}, payments)

	req, err := http.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(`{"customer_id":"cust_1","product_id":"prod_1","quantity":2}`))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadGateway {
		payload, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d, body=%s", resp.StatusCode, http.StatusBadGateway, string(payload))
	}
}

func TestCreateOrderValidationBeforePayment(t *testing.T) {
	payments := &stubPaymentCreator{}
	app := newApp(testLogger{}, payments)

	req, err := http.NewRequest(http.MethodPost, "/orders", bytes.NewBufferString(`{"customer_id":"","product_id":"prod_1","quantity":2}`))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
	if payments.request != (paymentRequest{}) {
		t.Fatalf("payment was called with %+v", payments.request)
	}
}
