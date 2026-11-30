package main

import (
	"errors"
	"net/http"
	"runtime/debug"

	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/menu"
	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/order"
	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/validator"
)

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	// Log full detail to stdout at Error level with stack trace [16, 17]
	loggerFrom(r).Error(
		"server error",
		"err", err.Error(),
		"method", r.Method,
		"path", r.URL.Path,
		"trace", string(debug.Stack()), // Stack trace attached ONLY at Error level [16, 17]
	)
	writeJSON(w, http.StatusInternalServerError, envelope{
		"error": map[string]any{
			"message":    "internal error",
			"request_id": requestIDFrom(r),
		},
	})
}

func (app *application) failedValidation(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	// Client 4xx validation failures are logged at Info/Debug level, NOT Error [7, 18]
	loggerFrom(r).Info("validation failed", "fields", fields)
	writeJSON(w, http.StatusUnprocessableEntity, envelope{
		"error": map[string]any{
			"message":    "the request was not valid",
			"fields":     fields,
			"request_id": requestIDFrom(r),
		},
	})
}

func (app *application) handleError(w http.ResponseWriter, r *http.Request, err error) {
	var vErr *validator.Error
	switch {
	case errors.As(err, &vErr):
		app.failedValidation(w, r, vErr.Fields)
	case errors.Is(err, menu.ErrNotFound), errors.Is(err, order.ErrNotFound):
		loggerFrom(r).Info("resource not found", "path", r.URL.Path)
		writeJSON(w, http.StatusNotFound, envelope{
			"error": map[string]any{
				"message":    "resource not found",
				"request_id": requestIDFrom(r),
			},
		})
	case errors.Is(err, order.ErrIllegalTransition):
		loggerFrom(r).Info("illegal state transition", "err", err.Error())
		writeJSON(w, http.StatusConflict, envelope{
			"error": map[string]any{
				"message":    err.Error(),
				"request_id": requestIDFrom(r),
			},
		})
	default:
		app.serverError(w, r, err)
	}
}