package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/pagination"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/user"
)

type createDishRequest struct {
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	Available   *bool  `json:"available"`
}

func (app *application) handleHealthcheck(w http.ResponseWriter, _ *http.Request) {
	app.writeJSON(w, http.StatusOK, itemEnvelope[map[string]string]{
		Data: map[string]string{
			"status":  "available",
			"service": "addis-eats",
		},
	})
}

func parseOptionalBool(raw string) (*bool, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, nil
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (app *application) handleListDishes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	fasting, err := parseOptionalBool(q.Get("fasting"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, "invalid fasting query parameter", nil)
		return
	}
	available, err := parseOptionalBool(q.Get("available"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, "invalid available query parameter", nil)
		return
	}

	pageParams, err := pagination.Parse(q.Get("page"), q.Get("limit"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	filter := menu.Filter{
		RestaurantID: strings.TrimSpace(q.Get("restaurant_id")),
		IsFasting:    fasting,
		Available:    available,
	}

	items, total, err := app.dishes.Page(r.Context(), filter, pageParams.Page, pageParams.Limit)
	if err != nil {
		app.logger.Error("failed to list dishes", "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	app.writeJSON(w, http.StatusOK, listEnvelope[menu.Dish]{
		Data: items,
		Meta: pagination.NewMeta(pageParams.Page, pageParams.Limit, total),
	})
}

func (app *application) handleGetDish(w http.ResponseWriter, r *http.Request) {
	id, err := menu.ValidateID(r.PathValue("id"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, "invalid dish id", nil)
		return
	}

	dish, err := app.dishes.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "dish not found", nil)
			return
		}
		app.logger.Error("failed to get dish", "dish_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	app.writeJSON(w, http.StatusOK, itemEnvelope[menu.Dish]{Data: dish})
}

func (app *application) handleCreateDish(w http.ResponseWriter, r *http.Request) {
	// 1. Decode request.
	var req createDishRequest
	if err := app.decodeJSON(w, r, &req); err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// 2. Validate request syntax/required fields.
	fields := make(map[string]string)
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = "must not be empty"
	}
	if req.PriceSantim <= 0 {
		fields["price_santim"] = "must be a positive integer"
	}
	if len(fields) > 0 {
		app.writeValidationError(w, fields)
		return
	}

	// 3. Identify authenticated user and claims.
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		app.writeError(w, http.StatusUnauthorized, "authentication required", nil)
		return
	}
	if claims.Role != user.RoleRestaurant {
		app.writeError(w, http.StatusForbidden, "only restaurants can create dishes", nil)
		return
	}

	// 4. Construct domain object.
	available := true
	if req.Available != nil {
		available = *req.Available
	}
	dish, err := menu.NewDish(app.nextID("dish"), claims.Subject, req.Name, req.PriceSantim, req.IsFasting, available)
	if err != nil {
		var valErr *menu.ValidationError
		if errors.As(err, &valErr) {
			app.writeValidationError(w, valErr.Fields)
			return
		}
		app.writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}

	// 5. Persist through store interface.
	created, err := app.dishes.Create(r.Context(), dish)
	if err != nil {
		if errors.Is(err, menu.ErrDuplicateID) {
			app.writeError(w, http.StatusConflict, "dish already exists", nil)
			return
		}
		app.logger.Error("failed to create dish", "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// 6. Return JSON response.
	app.writeJSON(w, http.StatusCreated, itemEnvelope[menu.Dish]{Data: created})
}

func (app *application) handleUpdateDish(w http.ResponseWriter, r *http.Request) {
	// 1. Decode request.
	id, err := menu.ValidateID(r.PathValue("id"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, "invalid dish id", nil)
		return
	}
	var req menu.UpdateInput
	if err := app.decodeJSON(w, r, &req); err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// 2. Validate request.
	fields := make(map[string]string)
	if req.Name != nil && strings.TrimSpace(*req.Name) == "" {
		fields["name"] = "must not be empty"
	}
	if req.PriceSantim != nil && *req.PriceSantim <= 0 {
		fields["price_santim"] = "must be a positive integer"
	}
	if len(fields) > 0 {
		app.writeValidationError(w, fields)
		return
	}

	// 3. Identify authenticated user and claims.
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		app.writeError(w, http.StatusUnauthorized, "authentication required", nil)
		return
	}
	if claims.Role != user.RoleRestaurant {
		app.writeError(w, http.StatusForbidden, "only restaurants can update dishes", nil)
		return
	}

	// 4. Construct updated domain object.
	existing, err := app.dishes.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "dish not found", nil)
			return
		}
		app.logger.Error("failed to lookup dish for update", "dish_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}
	if existing.RestaurantID != claims.Subject {
		app.writeError(w, http.StatusNotFound, "dish not found", nil)
		return
	}

	updated, err := existing.ApplyUpdate(req)
	if err != nil {
		var valErr *menu.ValidationError
		if errors.As(err, &valErr) {
			app.writeValidationError(w, valErr.Fields)
			return
		}
		app.writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}

	// 5. Persist through store interface.
	saved, err := app.dishes.Update(r.Context(), updated)
	if err != nil {
		if errors.Is(err, menu.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "dish not found", nil)
			return
		}
		app.logger.Error("failed to update dish", "dish_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// 6. Return JSON response.
	app.writeJSON(w, http.StatusOK, itemEnvelope[menu.Dish]{Data: saved})
}