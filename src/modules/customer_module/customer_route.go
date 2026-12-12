package customer_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	customer := v1.Group("customers", middleware.JwtAuthProtected(), middleware.Can())
	view := middleware.Can(models.PermCustomerViewAny, models.PermCustomerViewOwn)
	customer.Get("", view, func(c *fiber.Ctx) error { return m.Controller().GetCustomers(c) })
	customer.Get(":id", view, func(c *fiber.Ctx) error { return m.Controller().GetCustomer(c) })
	customer.Get(":id/addresses", view, func(c *fiber.Ctx) error { return m.Controller().GetCustomerAddresses(c) })
	customer.Get(":id/ship-addresses", view, func(c *fiber.Ctx) error { return m.Controller().GetCustomerShipAddresses(c) })
	customer.Get(":id/phones", view, func(c *fiber.Ctx) error { return m.Controller().GetCustomerPhones(c) })
	customer.Post("", middleware.Can(models.PermCustomerCreate), func(c *fiber.Ctx) error { return m.Controller().CreateCustomer(c) })
	customer.Post(":id/addresses", middleware.Can(models.PermCustomerCreate), view, func(c *fiber.Ctx) error { return m.Controller().CreateCustomerAddress(c) })
	customer.Post(":id/ship-addresses", middleware.Can(models.PermCustomerCreate), view, func(c *fiber.Ctx) error { return m.Controller().CreateCustomerShipAddress(c) })
	customer.Delete(":id/ship-addresses/:addressId", middleware.Can(models.PermCustomerCreate), view, func(c *fiber.Ctx) error { return m.Controller().DeleteCustomerShipAddress(c) })
	customer.Post(":id/phones", middleware.Can(models.PermCustomerCreate), view, func(c *fiber.Ctx) error { return m.Controller().CreateCustomerPhone(c) })
	update := middleware.Can(models.PermCustomerUpdate)
	customer.Put(":id/image", update, func(c *fiber.Ctx) error { return m.Controller().UploadCustomerImage(c) })
	customer.Delete(":id/image", update, func(c *fiber.Ctx) error { return m.Controller().DeleteCustomerImage(c) })
}
