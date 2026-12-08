package user_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	user := v1.Group("users")
	user.Get("", middleware.JwtAuthProtected(), middleware.Can(models.PermUserView), func(c *fiber.Ctx) error { return m.Controller().GetUsers(c) })
	user.Get(":id", middleware.JwtAuthProtected(), middleware.Can(models.PermUserView), func(c *fiber.Ctx) error { return m.Controller().GetUser(c) })
	user.Post("", middleware.JwtAuthProtected(), middleware.Can(models.PermUserCreate), func(c *fiber.Ctx) error { return m.Controller().CreateUser(c) })
	user.Put(":id", middleware.JwtAuthProtected(), middleware.Can(models.PermUserUpdate), func(c *fiber.Ctx) error { return m.Controller().UpdateUser(c) })
	user.Delete(":id", middleware.JwtAuthProtected(), middleware.Can(models.PermUserDelete), func(c *fiber.Ctx) error { return m.Controller().DeleteUser(c) })
}
