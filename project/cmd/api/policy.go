package main

import (
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/user"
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