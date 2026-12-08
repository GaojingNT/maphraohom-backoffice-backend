package platform_type_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	platformType := v1.Group("platform-types", middleware.JwtAuthProtected(), middleware.Can())
	manage := middleware.Can(models.PermPlatformManage)
	platformType.Get("", func(c *fiber.Ctx) error { return m.Controller().GetPlatformTypes(c) })
	platformType.Post("", manage, func(c *fiber.Ctx) error { return m.Controller().CreatePlatformType(c) })
	platformType.Get(":id", func(c *fiber.Ctx) error { return m.Controller().GetPlatformType(c) })
	platformType.Put(":id", manage, func(c *fiber.Ctx) error { return m.Controller().UpdatePlatformType(c) })
	platformType.Delete(":id", manage, func(c *fiber.Ctx) error { return m.Controller().DeletePlatformType(c) })
	platformType.Put(":id/logo", manage, func(c *fiber.Ctx) error { return m.Controller().UploadLogo(c) })
	platformType.Delete(":id/logo", manage, func(c *fiber.Ctx) error { return m.Controller().DeleteLogo(c) })
}
