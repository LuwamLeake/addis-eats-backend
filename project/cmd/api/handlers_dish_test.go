package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/seed"
)

func newDishTestApp() *application {
	return &application{
		logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		dishes:   menu.NewMemoryStore(seed.Dishes()...),
		verifier: auth.NewStaticVerifier(seed.DevTokens()),
	}
}

func TestDishEndpoints(t *testing.T) {
	app := newDishTestApp()
	handler := app.routes()

	t.Run("list all seeded dishes with default pagination", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rr.Code, rr.Body.String())
		}
		var resp listEnvelope[menu.Dish]
		if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
			t.Fatalf("decode error: %v", err)
		}
		if resp.Meta.Total != 12 || len(resp.Data) != 12 || resp.Meta.Page != 1 || resp.Meta.Limit != 20 || resp.Meta.TotalPages != 1 {
			t.Fatalf("unexpected response: len=%d meta=%+v", len(resp.Data), resp.Meta)
		}
	})

	t.Run("filter fasting=false and available=false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes?fasting=false&available=false", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		var resp listEnvelope[menu.Dish]
		_ = json.NewDecoder(rr.Body).Decode(&resp)
		if resp.Meta.Total != 1 || resp.Data[0].ID != "dish-06" {
			t.Fatalf("got total=%d items=%+v, want dish-06", resp.Meta.Total, resp.Data)
		}
	})

	t.Run("pagination clamps excessive limit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes?page=1&limit=500", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		var resp listEnvelope[menu.Dish]
		_ = json.NewDecoder(rr.Body).Decode(&resp)
		if resp.Meta.Limit != 100 || resp.Meta.Total != 12 {
			t.Fatalf("unexpected meta: %+v", resp.Meta)
		}
	})

	t.Run("get existing and missing dish", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/dishes/dish-01", nil)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("get dish-01 status = %d, want 200", rr.Code)
		}

		req2 := httptest.NewRequest(http.MethodGet, "/v1/dishes/does-not-exist", nil)
		rr2 := httptest.NewRecorder()
		handler.ServeHTTP(rr2, req2)
		if rr2.Code != http.StatusNotFound {
			t.Fatalf("get missing status = %d, want 404", rr2.Code)
		}
	})

	t.Run("create dish requires restaurant role", func(t *testing.T) {
		body := bytes.NewBufferString(`{"name":"Tibs","price_santim":15000,"is_fasting":false}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/dishes", body)
		req.Header.Set("Authorization", "Bearer "+seed.CustomerToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rr.Code)
		}
	})

	t.Run("create and update own dish", func(t *testing.T) {
		body := bytes.NewBufferString(`{"name":"Awaze Tibs","price_santim":19000,"is_fasting":false}`)
		req := httptest.NewRequest(http.MethodPost, "/v1/dishes", body)
		req.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusCreated {
			t.Fatalf("create status = %d, want 201; body=%s", rr.Code, rr.Body.String())
		}

		var created itemEnvelope[menu.Dish]
		_ = json.NewDecoder(rr.Body).Decode(&created)
		if created.Data.RestaurantID != seed.RestaurantYodID || created.Data.PriceSantim != 19000 {
			t.Fatalf("unexpected created dish: %+v", created.Data)
		}

		patchBody := bytes.NewBufferString(`{"price_santim":21000,"available":false}`)
		patchReq := httptest.NewRequest(http.MethodPatch, "/v1/dishes/"+created.Data.ID, patchBody)
		patchReq.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		patchRR := httptest.NewRecorder()
		handler.ServeHTTP(patchRR, patchReq)
		if patchRR.Code != http.StatusOK {
			t.Fatalf("patch status = %d, want 200; body=%s", patchRR.Code, patchRR.Body.String())
		}
		var updated itemEnvelope[menu.Dish]
		_ = json.NewDecoder(patchRR.Body).Decode(&updated)
		if updated.Data.PriceSantim != 21000 || updated.Data.Available {
			t.Fatalf("unexpected updated dish: %+v", updated.Data)
		}
	})

	t.Run("update another restaurant dish returns 404", func(t *testing.T) {
		patchBody := bytes.NewBufferString(`{"price_santim":10000}`)
		req := httptest.NewRequest(http.MethodPatch, "/v1/dishes/dish-07", patchBody)
		req.Header.Set("Authorization", "Bearer "+seed.RestaurantToken)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})
}