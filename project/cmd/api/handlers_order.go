package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/menu"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/pagination"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/user"
)

type createOrderRequest struct {
	Area  string            `json:"area"`
	Phone string            `json:"phone"`
	Items []order.ItemInput `json:"items"`
}

func (app *application) handleCreateOrder(w http.ResponseWriter, r *http.Request) {
	// 1. Decode request.
	var req createOrderRequest
	if err := app.decodeJSON(w, r, &req); err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// 2. Validate request shape.
	fields := make(map[string]string)
	if _, err := order.ValidateArea(req.Area); err != nil {
		fields["area"] = err.Error()
	}
	if _, err := order.ValidatePhone(req.Phone); err != nil {
		fields["phone"] = err.Error()
	}
	if len(req.Items) == 0 {
		fields["items"] = "must contain at least one item"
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
	if claims.Role != user.RoleCustomer {
		app.writeError(w, http.StatusForbidden, "only customers can create orders", nil)
		return
	}

	// Load referenced dishes from the store as snapshots.
	dishesByID := make(map[string]menu.Dish, len(req.Items))
	for i, item := range req.Items {
		dishID := strings.TrimSpace(item.DishID)
		if dishID == "" {
			continue
		}
		if _, seen := dishesByID[dishID]; seen {
			continue
		}
		d, err := app.dishes.GetByID(r.Context(), dishID)
		if err != nil {
			if errors.Is(err, menu.ErrNotFound) {
				fields[fmt.Sprintf("items[%d].dish_id", i)] = fmt.Sprintf("unknown dish %q", dishID)
				continue
			}
			app.logger.Error("failed to lookup dish for order", "dish_id", dishID, "error", err)
			app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
			return
		}
		dishesByID[dishID] = d
	}
	if len(fields) > 0 {
		app.writeValidationError(w, fields)
		return
	}

	// 4. Construct domain object.
	createdOrder, err := order.NewOrder(app.nextID("order"), claims.Subject, req.Area, req.Phone, req.Items, dishesByID, time.Now().UTC())
	if err != nil {
		var valErr *order.ValidationError
		if errors.As(err, &valErr) {
			app.writeValidationError(w, valErr.Fields)
			return
		}
		app.writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}

	// 5. Persist through store interface.
	saved, err := app.orders.Create(r.Context(), createdOrder)
	if err != nil {
		if errors.Is(err, order.ErrDuplicateID) {
			app.writeError(w, http.StatusConflict, "order already exists", nil)
			return
		}
		app.logger.Error("failed to create order", "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// 6. Return JSON response.
	app.writeJSON(w, http.StatusCreated, itemEnvelope[order.Order]{Data: saved})
}

func (app *application) handleGetOrder(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		app.writeError(w, http.StatusUnauthorized, "authentication required", nil)
		return
	}

	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		app.writeError(w, http.StatusBadRequest, "invalid order id", nil)
		return
	}

	// 1. Retrieve order.
	o, err := app.orders.GetByID(r.Context(), id)
	if err != nil {
		// 2. Return 404 if missing.
		if errors.Is(err, order.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "order not found", nil)
			return
		}
		app.logger.Error("failed to get order", "order_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// 3-4. Check ownership policy; return 404 when not allowed.
	if !app.canView(claims, o) {
		app.writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}

	// 5. Return order.
	app.writeJSON(w, http.StatusOK, itemEnvelope[order.Order]{Data: o})
}

type updateOrderStatusRequest struct {
	Status string `json:"status"`
}

func (app *application) handleUpdateOrderStatus(w http.ResponseWriter, r *http.Request) {
	// 1. Decode request.
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		app.writeError(w, http.StatusBadRequest, "invalid order id", nil)
		return
	}
	var req updateOrderStatusRequest
	if err := app.decodeJSON(w, r, &req); err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// 2. Validate requested status value.
	target := order.Status(strings.TrimSpace(req.Status))
	if !target.Valid() {
		app.writeValidationError(w, map[string]string{
			"status": fmt.Sprintf("invalid status %q", req.Status),
		})
		return
	}

	// 3. Identify authenticated user and claims.
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		app.writeError(w, http.StatusUnauthorized, "authentication required", nil)
		return
	}

	// Retrieve order (404 if missing).
	existing, err := app.orders.GetByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, order.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "order not found", nil)
			return
		}
		app.logger.Error("failed to get order for update", "order_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// Check ownership / responsibility (404 hides non-owned orders).
	if !app.canModify(claims, existing) {
		app.writeError(w, http.StatusNotFound, "order not found", nil)
		return
	}

	// 4. Separate business transition errors (422) from role authorization failures (403),
	// per docs/design.md and confirmed contract decision.
	if !order.IsTransitionAllowed(existing.Status, target) {
		app.writeValidationError(w, map[string]string{
			"status": fmt.Sprintf("cannot move from %s to %s", existing.Status, target),
		})
		return
	}
	if !order.CanTransition(existing.Status, target, claims.Role) {
		app.writeError(w, http.StatusForbidden,
			fmt.Sprintf("role %s cannot move order from %s to %s", claims.Role, existing.Status, target),
			nil,
		)
		return
	}

	// 5. Persist status atomically through store interface.
	updated, err := app.orders.UpdateStatus(r.Context(), existing.ID, existing.Status, target)
	if err != nil {
		if errors.Is(err, order.ErrNotFound) {
			app.writeError(w, http.StatusNotFound, "order not found", nil)
			return
		}
		if errors.Is(err, order.ErrStatusConflict) {
			app.writeValidationError(w, map[string]string{
				"status": fmt.Sprintf("cannot move from %s to %s", existing.Status, target),
			})
			return
		}
		app.logger.Error("failed to update order status", "order_id", id, "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	// 6. Return updated order JSON response.
	app.writeJSON(w, http.StatusOK, itemEnvelope[order.Order]{Data: updated})
}

func (app *application) handleListOrders(w http.ResponseWriter, r *http.Request) {
	claims, ok := auth.ClaimsFromContext(r.Context())
	if !ok {
		app.writeError(w, http.StatusUnauthorized, "authentication required", nil)
		return
	}

	pageParams, err := pagination.Parse(r.URL.Query().Get("page"), r.URL.Query().Get("limit"))
	if err != nil {
		app.writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// Derive ownership scope strictly from authenticated claims, never query parameters.
	var filter order.Filter
	switch claims.Role {
	case user.RoleCustomer:
		filter.UserID = claims.Subject
	case user.RoleCourier:
		filter.CourierID = claims.Subject
	case user.RoleRestaurant:
		filter.RestaurantID = claims.Subject
	default:
		app.writeError(w, http.StatusForbidden, "role is not permitted to list orders", nil)
		return
	}

	items, total, err := app.orders.Page(r.Context(), filter, pageParams.Page, pageParams.Limit)
	if err != nil {
		app.logger.Error("failed to list orders", "error", err)
		app.writeError(w, http.StatusInternalServerError, "internal server error", nil)
		return
	}

	app.writeJSON(w, http.StatusOK, listEnvelope[order.Order]{
		Data: items,
		Meta: pagination.NewMeta(pageParams.Page, pageParams.Limit, total),
	})
}