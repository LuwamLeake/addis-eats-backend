package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/projectinternal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/seed"


func newTestApp() *application {
	dishes := seed.Dishes()
	return &application{
		logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		dishes:   menu.NewMemoryStore(dishes...),
		orders:   order.NewMemoryStore(seed.Orders(dishes)...),
		verifier: auth.NewStaticVerifier(seed.DevTokens()),
	}
}

func TestOrderCreateAndGet(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	t.Run("customer creates order with calculated totals", func(t *testing.T) {
		body := bytes.NewBufferString(`{"area":"Bole","phone":"0911223344","items":[{"dish_id":"dish-01","quantity":2},{"dish_id":"dish-02","quantity":1}]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", body)
		req.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body=%s", rr.Code, rr.Body.String())
		}
		var resp itemEnvelope[order.Order]
		if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		// 2*18000 + 1*9000 = 45000; service = 2250; Bole = 3000; total = 50250
		if resp.Data.SubtotalSantim != 45000 || resp.Data.ServiceSantim != 2250 || resp.Data.DeliverySantim != 3000 || resp.Data.TotalSantim != 50250 {
			t.Fatalf("unexpected totals: %+v", resp.Data)
		}
		if resp.Data.Status != order.StatusPending || resp.Data.RestaurantID != seed.RestaurantYodID {
			t.Fatalf("unexpected order metadata: %+v", resp.Data)
		}
	})

	t.Run("non-customer cannot create order", func(t *testing.T) {
		body := bytes.NewBufferString(`{"area":"Bole","phone":"0911223344","items":[{"dish_id":"dish-01","quantity":1}]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", body)
		req.Header.Set("Authorization", "Bearer "+seed.CourierToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rr.Code)
		}
	})

	t.Run("unknown dish returns 422", func(t *testing.T) {
		body := bytes.NewBufferString(`{"area":"Bole","phone":"0911223344","items":[{"dish_id":"dish-999","quantity":1}]}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/orders", body)
		req.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status = %d, want 422; body=%s", rr.Code, rr.Body.String())
		}
	})

	t.Run("get order enforces ownership with 404", func(t *testing.T) {
		// Restaurant Yod owns order-01 -> 200
		req := httptest.NewRequest(http.MethodGet, "/v1/orders/order-01", nil)
		req.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("restaurant get order-01 status = %d, want 200", rr.Code)
		}

		// Restaurant Yod does NOT own order-03 (Kategna) -> 404
		req2 := httptest.NewRequest(http.MethodGet, "/v1/orders/order-03", nil)
		req2.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		rr2 := httptest.NewRecorder()
		handler.ServeHTTP(rr2, req2)
		if rr2.Code != http.StatusNotFound {
			t.Fatalf("restaurant get order-03 status = %d, want 404", rr2.Code)
		}

		// Courier is NOT assigned order-01 -> 404
		req3 := httptest.NewRequest(http.MethodGet, "/v1/orders/order-01", nil)
		req3.Header.Set("Authorization", "Bearer "+seed.CourierToken)
		rr3 := httptest.NewRecorder()
		handler.ServeHTTP(rr3, req3)
		if rr3.Code != http.StatusNotFound {
			t.Fatalf("courier get order-01 status = %d, want 404", rr3.Code)
		}

		// Missing order -> 404
		req4 := httptest.NewRequest(http.MethodGet, "/v1/orders/order-missing", nil)
		req4.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		rr4 := httptest.NewRecorder()
		handler.ServeHTTP(rr4, req4)
		if rr4.Code != http.StatusNotFound {
			t.Fatalf("missing order status = %d, want 404", rr4.Code)
		}
	})
}

func TestUpdateOrderStatus(t *testing.T) {
	tests := []struct {
		name        string
		orderID     string
		token       string
		body        string
		wantCode    int
		wantStatus  order.Status
		wantField   string
		wantContain string
	}{
		{
			name:       "restaurant accepts pending order",
			orderID:    "order-01",
			token:      seed.RestaurantToken,
			body:       `{"status":"accepted"}`,
			wantCode:   http.StatusOK,
			wantStatus: order.StatusAccepted,
		},
		{
			name:       "restaurant rejects pending order via cancelled",
			orderID:    "order-01",
			token:      seed.RestaurantToken,
			body:       `{"status":"cancelled"}`,
			wantCode:   http.StatusOK,
			wantStatus: order.StatusCancelled,
		},
		{
			name:       "customer cancels own pending order",
			orderID:    "order-01",
			token:      seed.CustomerToken,
			body:       `{"status":"cancelled"}`,
			wantCode:   http.StatusOK,
			wantStatus: order.StatusCancelled,
		},
		{
			name:       "assigned courier moves preparing order to on_the_way",
			orderID:    "order-02",
			token:      seed.CourierToken,
			body:       `{"status":"on_the_way"}`,
			wantCode:   http.StatusOK,
			wantStatus: order.StatusOnTheWay,
		},
		{
			name:     "customer cannot accept pending order (403 per design.md)",
			orderID:  "order-01",
			token:    seed.CustomerToken,
			body:     `{"status":"accepted"}`,
			wantCode: http.StatusForbidden,
		},
		{
			name:     "unassigned courier cannot modify order (404 hidden)",
			orderID:  "order-01",
			token:    seed.CourierToken,
			body:     `{"status":"on_the_way"}`,
			wantCode: http.StatusNotFound,
		},
		{
			name:        "invalid business transition returns 422 naming both states",
			orderID:     "order-01",
			token:       seed.RestaurantToken,
			body:        `{"status":"delivered"}`,
			wantCode:    http.StatusUnprocessableEntity,
			wantField:   "status",
			wantContain: "cannot move from pending to delivered",
		},
		{
			name:        "invalid status value returns 422",
			orderID:     "order-01",
			token:       seed.RestaurantToken,
			body:        `{"status":"rejected"}`,
			wantCode:    http.StatusUnprocessableEntity,
			wantField:   "status",
			wantContain: "invalid status",
		},
		{
			name:     "missing order returns 404",
			orderID:  "order-missing",
			token:    seed.CustomerToken,
			body:     `{"status":"cancelled"}`,
			wantCode: http.StatusNotFound,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := newTestApp()
			handler := app.routes()

			req := httptest.NewRequest(http.MethodPatch, "/v1/orders/"+tc.orderID, bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d; body=%s", rr.Code, tc.wantCode, rr.Body.String())
			}
			if tc.wantCode == http.StatusOK {
				var resp itemEnvelope[order.Order]
				if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
					t.Fatalf("decode error: %v", err)
				}
				if resp.Data.Status != tc.wantStatus {
					t.Fatalf("updated status = %s, want %s", resp.Data.Status, tc.wantStatus)
				}
			}
			if tc.wantField != "" {
				var errResp errorEnvelope
				if err := json.NewDecoder(rr.Body).Decode(&errResp); err != nil {
					t.Fatalf("decode error envelope: %v", err)
				}
				msg := errResp.Error.Fields[tc.wantField]
				if !bytes.Contains([]byte(msg), []byte(tc.wantContain)) {
					t.Fatalf("field %q = %q, want substring %q", tc.wantField, msg, tc.wantContain)
				}
			}
		})
	}
}

func TestListOrdersRoleScoped(t *testing.T) {
	app := newTestApp()
	handler := app.routes()

	tests := []struct {
		name      string
		query     string
		token     string
		wantTotal int
		wantLen   int
	}{
		{
			name:      "customer sees all 3 own orders",
			token:     seed.CustomerToken,
			wantTotal: 3,
			wantLen:   3,
		},
		{
			name:      "restaurant sees 2 own restaurant orders",
			token:     seed.RestaurantToken,
			wantTotal: 2,
			wantLen:   2,
		},
		{
			name:      "courier sees 1 assigned order",
			token:     seed.CourierToken,
			wantTotal: 1,
			wantLen:   1,
		},
		{
			name:      "query params cannot spoof ownership for courier",
			query:     "?user_id=" + seed.CustomerID + "&restaurant_id=" + seed.RestaurantYodID,
			token:     seed.CourierToken,
			wantTotal: 1,
			wantLen:   1,
		},
		{
			name:      "pagination metadata reflects scoped total",
			query:     "?page=1&limit=2",
			token:     seed.CustomerToken,
			wantTotal: 3,
			wantLen:   2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/v1/orders"+tc.query, nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)

			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
			}
			var resp listEnvelope[order.Order]
			if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
				t.Fatalf("decode error: %v", err)
			}
			if resp.Meta.Total != tc.wantTotal || len(resp.Data) != tc.wantLen {
				t.Fatalf("got len=%d total=%d, want len=%d total=%d", len(resp.Data), resp.Meta.Total, tc.wantLen, tc.wantTotal)
			}
		})
	}
}
