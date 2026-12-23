package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/pagination"
)

const maxRequestBodyBytes = 1 << 20 // 1 MiB

type application struct {
	logger   *slog.Logger
	dishes   menu.Store
	orders   order.Store
	verifier auth.TokenVerifier
	seq      atomic.Uint64
}

type apiError struct {
	Status  int               `json:"status"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

type errorEnvelope struct {
	Error apiError `json:"error"`
}

type listEnvelope[T any] struct {
	Data []T             `json:"data"`
	Meta pagination.Meta `json:"meta"`
}

type itemEnvelope[T any] struct {
	Data T `json:"data"`
}

func (app *application) nextID(prefix string) string {
	n := app.seq.Add(1)
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s-%d-%s", prefix, n, hex.EncodeToString(b))
}

func (app *application) writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		app.logger.Error("failed to encode json response", "error", err)
	}
}

func (app *application) writeError(w http.ResponseWriter, status int, message string, fields map[string]string) {
	app.writeJSON(w, status, errorEnvelope{
		Error: apiError{
			Status:  status,
			Message: message,
			Fields:  fields,
		},
	})
}

func (app *application) writeValidationError(w http.ResponseWriter, fields map[string]string) {
	app.writeError(w, http.StatusUnprocessableEntity, "validation failed", fields)
}

func (app *application) decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var syntaxErr *json.SyntaxError
		var unmarshalTypeErr *json.UnmarshalTypeError
		var maxBytesErr *http.MaxBytesError

		switch {
		case errors.As(err, &syntaxErr):
			return fmt.Errorf("body contains badly-formed JSON (at character %d)", syntaxErr.Offset)
		case errors.Is(err, io.ErrUnexpectedEOF):
			return errors.New("body contains badly-formed JSON")
		case errors.As(err, &unmarshalTypeErr):
			if unmarshalTypeErr.Field != "" {
				return fmt.Errorf("body contains incorrect JSON type for field %q", unmarshalTypeErr.Field)
			}
			return fmt.Errorf("body contains incorrect JSON type (at character %d)", unmarshalTypeErr.Offset)
		case errors.Is(err, io.EOF):
			return errors.New("body must not be empty")
		case strings.HasPrefix(err.Error(), "json: unknown field "):
			fieldName := strings.TrimPrefix(err.Error(), "json: unknown field ")
			return fmt.Errorf("body contains unknown key %s", fieldName)
		case errors.As(err, &maxBytesErr):
			return fmt.Errorf("body must not be larger than %d bytes", maxBytesErr.Limit)
		default:
			return errors.New("invalid JSON payload")
		}
	}

	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body must contain a single JSON value")
	}
	return nil
}

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /v1/healthcheck", app.handleHealthcheck)

	// Dishes
	mux.HandleFunc("GET /v1/dishes", app.handleListDishes)
	mux.HandleFunc("GET /v1/dishes/{id}", app.handleGetDish)
	mux.Handle("POST /v1/dishes", app.requireAuth(http.HandlerFunc(app.handleCreateDish)))
	mux.Handle("PATCH /v1/dishes/{id}", app.requireAuth(http.HandlerFunc(app.handleUpdateDish)))

	// Orders
	mux.Handle("GET /v1/orders", app.requireAuth(http.HandlerFunc(app.handleListOrders)))
	mux.Handle("POST /v1/orders", app.requireAuth(http.HandlerFunc(app.handleCreateOrder)))
	mux.Handle("GET /v1/orders/{id}", app.requireAuth(http.HandlerFunc(app.handleGetOrder)))
	mux.Handle("PATCH /v1/orders/{id}", app.requireAuth(http.HandlerFunc(app.handleUpdateOrderStatus)))

	return app.recoverPanic(app.requestID(app.logRequest(mux)))
}
