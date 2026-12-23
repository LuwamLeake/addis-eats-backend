package main

import (
	"github.com/binyam-ta/capstone-go/internal/auth"
	"github.com/binyam-ta/capstone-go/internal/order"
	"github.com/binyam-ta/capstone-go/internal/user"
)

func (app *application) canView(c auth.Claims, o order.Order) bool {
	switch c.Role {
	case user.RoleCustomer:
		return c.Subject != "" && o.UserID == c.Subject
	case user.RoleCourier:
		return c.Subject != "" && o.CourierID == c.Subject
	case user.RoleRestaurant:
		return c.Subject != "" && o.RestaurantID == c.Subject
	default:
		return false
	}
}

func (app *application) canModify(c auth.Claims, o order.Order) bool {
	switch c.Role {
	case user.RoleCustomer:
		return c.Subject != "" && o.UserID == c.Subject
	case user.RoleCourier:
		return c.Subject != "" && o.CourierID == c.Subject
	case user.RoleRestaurant:
		return c.Subject != "" && o.RestaurantID == c.Subject
	default:
		return false
	}
}