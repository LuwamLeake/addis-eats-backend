package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/seed"
)

// Test 5: End-to-End Handler Lifecycle using net/http/httptest with a fresh store per test.
func TestEndToEndOrderLifecycle(t *testing.T) {
	newFreshHandler := func() http.Handler {
		dishes := seed.Dishes()
		app := &application{
			logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
			dishes:   menu.NewMemoryStore(dishes...),
			orders:   order.NewMemoryStore(),
			verifier: auth.NewStaticVerifier(seed.DevTokens()),
		}
		return app.routes()
	}

	t.Run("create_persist_transition_and_preserve_price_snapshot", func(t *testing.T) {
		h := newFreshHandler()

		// 1. Restaurant creates a new dish.
		createDishReq := httptest.NewRequest(http.MethodPost, "/v1/dishes", bytes.NewBufferString(`{"name":"Key Wat","price_santim":20000,"is_fasting":false}`))
		createDishReq.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		createDishRR := httptest.NewRecorder()
		h.ServeHTTP(createDishRR, createDishReq)
		if createDishRR.Code != http.StatusCreated {
			t.Fatalf("create dish status = %d; body=%s", createDishRR.Code, createDishRR.Body.String())
		}
		var dishResp itemEnvelope[menu.Dish]
		if err := json.NewDecoder(createDishRR.Body).Decode(&dishResp); err != nil {
			t.Fatalf("decode dish: %v", err)
		}

		// 2. Customer creates an order for 2 of that dish in Megenagna (40000 subtotal + 4500 delivery + 2000 service = 46500).
		orderBody := `{"area":"Megenagna","phone":"0922334455","items":[{"dish_id":"` + dishResp.Data.ID + `","quantity":2}]}`
		createOrderReq := httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(orderBody))
		createOrderReq.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		createOrderRR := httptest.NewRecorder()
		h.ServeHTTP(createOrderRR, createOrderReq)
		if createOrderRR.Code != http.StatusCreated {
			t.Fatalf("create order status = %d; body=%s", createOrderRR.Code, createOrderRR.Body.String())
		}
		var orderResp itemEnvelope[order.Order]
		if err := json.NewDecoder(createOrderRR.Body).Decode(&orderResp); err != nil {
			t.Fatalf("decode order: %v", err)
		}
		if orderResp.Data.SubtotalSantim != 40000 || orderResp.Data.DeliverySantim != 4500 || orderResp.Data.ServiceSantim != 2000 || orderResp.Data.TotalSantim != 46500 {
			t.Fatalf("unexpected totals: %+v", orderResp.Data)
		}

		// 3. Restaurant raises dish price; historical order item unit_santim must stay 20000.
		patchDishReq := httptest.NewRequest(http.MethodPatch, "/v1/dishes/"+dishResp.Data.ID, bytes.NewBufferString(`{"price_santim":30000}`))
		patchDishReq.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		patchDishRR := httptest.NewRecorder()
		h.ServeHTTP(patchDishRR, patchDishReq)
		if patchDishRR.Code != http.StatusOK {
			t.Fatalf("patch dish status = %d", patchDishRR.Code)
		}

		getOrderReq := httptest.NewRequest(http.MethodGet, "/v1/orders/"+orderResp.Data.ID, nil)
		getOrderReq.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		getOrderRR := httptest.NewRecorder()
		h.ServeHTTP(getOrderRR, getOrderReq)
		if getOrderRR.Code != http.StatusOK {
			t.Fatalf("get order status = %d", getOrderRR.Code)
		}
		var fetched itemEnvelope[order.Order]
		_ = json.NewDecoder(getOrderRR.Body).Decode(&fetched)
		if fetched.Data.Items[0].UnitSantim != 20000 || fetched.Data.TotalSantim != 46500 {
			t.Fatalf("historical price mutated: %+v", fetched.Data)
		}

		// 4. Restaurant moves pending -> accepted -> preparing.
		for _, next := range []string{"accepted", "preparing"} {
			req := httptest.NewRequest(http.MethodPatch, "/v1/orders/"+orderResp.Data.ID, bytes.NewBufferString(`{"status":"`+next+`"}`))
			req.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("transition to %s failed: status=%d body=%s", next, rr.Code, rr.Body.String())
			}
		}

		// 5. Invalid business transition preparing -> cancelled returns 422 naming both states.
		badReq := httptest.NewRequest(http.MethodPatch, "/v1/orders/"+orderResp.Data.ID, bytes.NewBufferString(`{"status":"cancelled"}`))
		badReq.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		badRR := httptest.NewRecorder()
		h.ServeHTTP(badRR, badReq)
		if badRR.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422; body=%s", badRR.Code, badRR.Body.String())
		}
		var errResp errorEnvelope
		_ = json.NewDecoder(badRR.Body).Decode(&errResp)
		if !strings.Contains(errResp.Error.Fields["status"], "preparing") || !strings.Contains(errResp.Error.Fields["status"], "cancelled") {
			t.Fatalf("expected error naming both states, got %+v", errResp)
		}
	})

	t.Run("strict_json_decoding_rejects_unknown_fields", func(t *testing.T) {
		h := newFreshHandler()
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", bytes.NewBufferString(`{"area":"Bole","phone":"0911223344","items":[{"dish_id":"dish-01","quantity":1}],"total_santim":1}`))
		req.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body=%s", rr.Code, rr.Body.String())
		}
	})
}