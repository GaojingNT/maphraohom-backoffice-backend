package product_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	product := v1.Group("products", middleware.JwtAuthProtected(), middleware.Can())
	// Listing is for picking a product on a bill — every role.
	product.Get("", func(c *fiber.Ctx) error { return m.Controller().GetProducts(c) })
	manage := middleware.Can(models.PermProductManage)
	product.Post("", manage, func(c *fiber.Ctx) error { return m.Controller().CreateProduct(c) })
	product.Get(":id", manage, func(c *fiber.Ctx) error { return m.Controller().GetProduct(c) })
	product.Put(":id", manage, func(c *fiber.Ctx) error { return m.Controller().UpdateProduct(c) })
}
