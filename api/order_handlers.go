package main

import (
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/menu"
	"github.com/IBT-MERN-STACK/addis-eats-backend/order"
)

var phonePattern = regexp.MustCompile(`^0[79][0-9]{8}$`)

type createOrderRequest struct {
	Area  string   `json:"area"`
	Phone string   `json:"phone"`
	Items []string `json:"items"`
}

func (app *application) createOrder(w http.ResponseWriter, r *http.Request) {
	var input createOrderRequest

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if input.Area == "" || !phonePattern.MatchString(input.Phone) || len(input.Items) == 0 {
		http.Error(w, "Area, valid phone number, and at least one item are required", http.StatusBadRequest)
		return
	}

	dishes := make([]menu.Dish, 0, len(input.Items))

	for _, id := range input.Items {
		dish, err := app.dishes.ByID(id)
		if err != nil {
			app.handleError(w, r, err)
			return
		}
		dishes = append(dishes, dish)
	}

	newOrder := order.New(input.Area, input.Phone, dishes)

	total, err := newOrder.ComputeTotal()
	if err != nil {
		http.Error(w, "Delivery area is not served", http.StatusBadRequest)
		return
	}
	newOrder.TotalSantim = total

	if err := app.orders.Create(&newOrder); err != nil {
		app.serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, envelope{"data": newOrder})
}

func (app *application) showOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	o, err := app.orders.ByID(id)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, envelope{"data": o})
}

func (app *application) patchOrder(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")

	var input struct {
		Status string `json:"status"`
	}

	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	newStatus, err := order.ParseStatus(input.Status)
	if err != nil {
		http.Error(w, "Invalid order status", http.StatusBadRequest)
		return
	}

	updatedOrder, err := app.orders.UpdateStatus(id, newStatus)
	if err != nil {
		app.handleError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, envelope{"data": updatedOrder})
}
