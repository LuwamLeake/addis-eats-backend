package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/menu"
	"github.com/IBT-MERN-STACK/addis-eats-backend/internal/order"
)

type config struct {
	addr    string
	env     string
	origins []string
}

type application struct {
	config config
	logger *slog.Logger // Replaced *log.Logger with *slog.Logger [3, 26]
	dishes menu.DishReader
	orders order.Store
}

func main() {
	env := os.Getenv("ENV")
	if env == "" {
		env = "development"
	}

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	rawOrigins := os.Getenv("CORS_ORIGINS")
	if rawOrigins == "" {
		rawOrigins = "http://localhost:3000"
	}

	// Configure slog Handler based on environment [6, 8]
	var handler slog.Handler
	if env == "development" {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	logger := slog.New(handler)

	app := &application{
		config: config{
			addr:    addr,
			env:     env,
			origins: strings.Split(rawOrigins, ","),
		},
		logger: logger,
		dishes: menu.NewMemoryStore(),
		orders: order.NewMemoryStore(),
	}

	srv := &http.Server{
		Addr:         addr,
		Handler:      app.routes(),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  time.Minute,
	}

	// Startup log with structured attributes [28]
	logger.Info(
		"starting server",
		"addr", addr,
		"env", env,
		"version", "1.0.0",
	)

	if err := srv.ListenAndServe(); err != nil {
		logger.Error("server startup failed", "err", err)
		os.Exit(1)
	}
}