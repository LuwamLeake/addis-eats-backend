
package menu

import "errors"

// ErrNotFound is returned when a dish cannot be found.
var ErrNotFound = errors.New("dish not found")

// SortFields defines the allowed sorting options.
var SortFields = []string{
	"name",
	"-name",
	"price",
	"-price",
}

// Dish represents a menu item.
type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	CostSantim  int    `json:"-"`
}

// Query contains filtering and sorting parameters.
type Query struct {
	Fasting *bool
	Sort    string
}

// DishReader defines the storage operations for dishes.
type DishReader interface {
	All() ([]Dish, error)
	ByID(id string) (Dish, error)
	Page(q Query, page, limit int) ([]Dish, int, error)
	ETag(q Query) string
}
