package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

type testLogger struct{}

func (testLogger) Debug(context.Context, string, map[string]any)        {}
func (testLogger) Info(context.Context, string, map[string]any)         {}
func (testLogger) Error(context.Context, string, error, map[string]any) {}

func TestCreatePayment(t *testing.T) {
	app := newApp(testLogger{})

	body := bytes.NewBufferString(`{"order_id":"ord_1","customer_id":"cust_1","product_id":"prod_1","quantity":2}`)
	req, err := http.NewRequest(http.MethodPost, "/payments", body)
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
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusCreated)
	}

	var payment paymentResponse
	if err := json.NewDecoder(resp.Body).Decode(&payment); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payment.PaymentID == "" {
		t.Fatal("payment_id is empty")
	}
	if payment.OrderID != "ord_1" {
		t.Fatalf("order_id = %q, want ord_1", payment.OrderID)
	}
	if payment.Status != "paid" {
		t.Fatalf("status = %q, want paid", payment.Status)
	}
}

func TestCreatePaymentValidation(t *testing.T) {
	app := newApp(testLogger{})

	req, err := http.NewRequest(http.MethodPost, "/payments", bytes.NewBufferString(`{"order_id":"","quantity":0}`))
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
		payload, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, want %d, body=%s", resp.StatusCode, http.StatusBadRequest, string(payload))
	}
}
