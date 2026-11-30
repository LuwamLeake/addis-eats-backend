package main

import (
	"net/http"

	_ "github.com/IBT-MERN-STACK/addis-eats-backend/docs" // Blank import registers generated docs
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title Addis Eats API
// @version 1.0
// @description Food delivery API for Addis Ababa.
// @host localhost:8080
// @BasePath /
type middleware func(http.Handler) http.Handler

func chain(h http.Handler, m ...middleware) http.Handler {
	for i := len(m) - 1; i >= 0; i-- {
		h = m[i](h)
	}
	return h
}

func (app *application) routes() http.Handler {
	mux := http.NewServeMux()

	// Swagger UI Route [8, 23, 24]
	mux.Handle("GET /swagger/", httpSwagger.WrapHandler)

	mux.HandleFunc("GET /v1/health", app.health)
	mux.HandleFunc("GET /v1/dishes", app.listDishes)
	mux.HandleFunc("GET /v1/dishes/{id}", app.showDish)
	mux.HandleFunc("POST /v1/orders", app.createOrder)
	mux.HandleFunc("GET /v1/orders/{id}", app.showOrder)
	mux.HandleFunc("PATCH /v1/orders/{id}", app.patchOrder)
	mux.HandleFunc("/", app.notFoundRoute)

	return chain(
		mux,
		app.recoverPanic,
		app.requestID,
		app.logRequest,
		app.secureHeaders,
		app.enableCORS,
	)
}

func (app *application) notFoundRoute(w http.ResponseWriter, r *http.Request) {
	app.notFound(w, "the requested resource was not found")
}

func (app *application) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, envelope{
		"data": map[string]string{
			"status":      "available",
			"environment": "development",
			"version":     "v1",
		},
	})
}