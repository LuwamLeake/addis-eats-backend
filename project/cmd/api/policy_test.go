package main

import (
	"testing"

	"https://github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/auth"
	"https://github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/order"
	"https://github.com/LuwamLeake/addis-eats-backend/tree/master/project/internal/user"
)

// Test 3: Policy Functions — 3 roles × 3 ownership scenarios (9 matrix cases) for both canView and canModify.
func TestPolicyMatrix(t *testing.T) {
	app := &application{}

	baseOrder := order.Order{
		ID:           "order-1",
		UserID:       "cust-owner",
		CourierID:    "courier-assigned",
		RestaurantID: "rest-owner",
	}

	tests := []struct {
		name   string
		claims auth.Claims
		want   bool
	}{
		// Customer role across 3 ownership scenarios
		{name: "customer_matching_user_id", claims: auth.Claims{Subject: "cust-owner", Role: user.RoleCustomer}, want: true},
		{name: "customer_matching_courier_id_only", claims: auth.Claims{Subject: "courier-assigned", Role: user.RoleCustomer}, want: false},
		{name: "customer_matching_restaurant_id_only", claims: auth.Claims{Subject: "rest-owner", Role: user.RoleCustomer}, want: false},

		// Courier role across 3 ownership scenarios
		{name: "courier_matching_user_id_only", claims: auth.Claims{Subject: "cust-owner", Role: user.RoleCourier}, want: false},
		{name: "courier_matching_courier_id", claims: auth.Claims{Subject: "courier-assigned", Role: user.RoleCourier}, want: true},
		{name: "courier_matching_restaurant_id_only", claims: auth.Claims{Subject: "rest-owner", Role: user.RoleCourier}, want: false},

		// Restaurant role across 3 ownership scenarios
		{name: "restaurant_matching_user_id_only", claims: auth.Claims{Subject: "cust-owner", Role: user.RoleRestaurant}, want: false},
		{name: "restaurant_matching_courier_id_only", claims: auth.Claims{Subject: "courier-assigned", Role: user.RoleRestaurant}, want: false},
		{name: "restaurant_matching_restaurant_id", claims: auth.Claims{Subject: "rest-owner", Role: user.RoleRestaurant}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := app.canView(tc.claims, baseOrder); got != tc.want {
				t.Errorf("canView() = %v, want %v", got, tc.want)
			}
			if got := app.canModify(tc.claims, baseOrder); got != tc.want {
				t.Errorf("canModify() = %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("unknown_role_denied_by_default", func(t *testing.T) {
		c := auth.Claims{Subject: "cust-owner", Role: user.Role("admin")}
		if app.canView(c, baseOrder) || app.canModify(c, baseOrder) {
			t.Fatal("unknown role must be denied by default")
		}
	})
}