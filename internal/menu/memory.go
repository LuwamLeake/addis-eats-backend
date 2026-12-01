package menu

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
)

type memoryStore struct {
	mu     sync.RWMutex
	dishes []Dish
}

// NewMemoryStore seeds the eight initial Addis Eats dishes.
func NewMemoryStore() DishReader {
	return &memoryStore{
		dishes: []Dish{
			{ID: "d1", Name: "Shiro Wot", PriceSantim: 12000, IsFasting: true, Note: "Classic chickpea stew"},
			{ID: "d2", Name: "Beef Tibs", PriceSantim: 25000, IsFasting: false, Note: "Sautéed beef with onions and peppers"},
			{ID: "d3", Name: "Beyaynetu", PriceSantim: 18000, IsFasting: true, Note: "Combination vegetarian platter"},
			{ID: "d4", Name: "Special Kitfo", PriceSantim: 32000, IsFasting: false, Note: "Minced beef with mitmita and niter kibbeh"},
			{ID: "d5", Name: "Doro Wot", PriceSantim: 35000, IsFasting: false, Note: "Traditional chicken stew with boiled egg"},
			{ID: "d6", Name: "Asa Tibs", PriceSantim: 22000, IsFasting: true, Note: "Fried fish cutlets"},
			{ID: "d7", Name: "Firfir", PriceSantim: 15000, IsFasting: true, Note: "Shredded injera in spiced sauce"},
			{ID: "d8", Name: "Gomen besiga", PriceSantim: 20000, IsFasting: false, Note: "Collard greens cooked with beef"},
		},
	}
}

func (s *memoryStore) All() ([]Dish, error) {
    dishes, _, err := s.Page(Query{Sort: "name"}, 1, 100)
    return dishes, err
}

func (s *memoryStore) ByID(id string) (Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, d := range s.dishes {
		if d.ID == id {
			return d, nil
		}
	}
	return Dish{}, ErrNotFound
}

func (s *memoryStore) Page(q Query, page, limit int) ([]Dish, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if page < 1 || limit < 1 {
		return []Dish{}, 0, nil
	}

	var filtered []Dish

	for _, d := range s.dishes {
		if q.Fasting != nil && d.IsFasting != *q.Fasting {
			continue
		}
		filtered = append(filtered, d)
	}

	total := len(filtered)

	sort.Slice(filtered, func(i, j int) bool {
		switch q.Sort {
		case "-name":
			return strings.Compare(filtered[i].Name, filtered[j].Name) > 0
		case "price":
			return filtered[i].PriceSantim < filtered[j].PriceSantim
		case "-price":
			return filtered[i].PriceSantim > filtered[j].PriceSantim
		default:
			return strings.Compare(filtered[i].Name, filtered[j].Name) < 0
		}
	})

	offset := (page - 1) * limit
	if offset >= total {
		return []Dish{}, total, nil
	}

	end := min(offset+limit, total)

	result := make([]Dish, end-offset)
	copy(result, filtered[offset:end])

	return result, total, nil
}

func (s *memoryStore) ETag(q Query) string {
	dishes, total, _ := s.Page(q, 1, 1000)

	data, _ := json.Marshal(dishes)
	hash := sha256.Sum256(data)

	return fmt.Sprintf(`W/"%x-%d"`, hash[:8], total)
}
