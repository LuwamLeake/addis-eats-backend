package menu

import "errors"

var ErrNotFound = errors.New("dish not found")

var SortFields = []string{
	"name",
	"-name",
	"price",
	"-price",
}

type Dish struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSantim int    `json:"price_santim"`
	IsFasting   bool   `json:"is_fasting"`
	Note        string `json:"note,omitempty"`
}

type Query struct {
	Fasting *bool
	Sort    string
}

type DishReader interface {
	All() ([]Dish, error)
	ByID(id string) (Dish, error)
	Page(q Query, page, limit int) ([]Dish, int, error)
	ETag(q Query) string
}
