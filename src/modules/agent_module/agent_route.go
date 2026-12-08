package agent_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	v1 := route.Group("v1")

	agents := v1.Group("agents", middleware.JwtAuthProtected(), middleware.Can())
	agents.Get("", middleware.Can(models.PermUserView), func(c *fiber.Ctx) error { return m.Controller().GetAgents(c) })
	agents.Post("", middleware.Can(models.PermUserCreate), func(c *fiber.Ctx) error { return m.Controller().CreateAgent(c) })
	agents.Get("targets", middleware.Can(models.PermTargetManage), func(c *fiber.Ctx) error { return m.Controller().GetTargets(c) })
	agents.Post("targets/copy-previous", middleware.Can(models.PermTargetManage), func(c *fiber.Ctx) error { return m.Controller().CopyPreviousTargets(c) })
	agents.Get(":id", middleware.Can(models.PermUserView), func(c *fiber.Ctx) error { return m.Controller().GetAgent(c) })
	agents.Put(":id", middleware.Can(models.PermUserUpdate), func(c *fiber.Ctx) error { return m.Controller().UpdateAgent(c) })
	agents.Put(":id/password", middleware.Can(models.PermUserUpdate), func(c *fiber.Ctx) error { return m.Controller().ResetAgentPassword(c) })
	agents.Put(":id/targets/:period", middleware.Can(models.PermTargetManage), func(c *fiber.Ctx) error { return m.Controller().SetTarget(c) })

	dashboard := v1.Group("dashboard", middleware.JwtAuthProtected(), middleware.Can())
	dashboard.Get("agents", middleware.Can(models.PermDashboardViewAny, models.PermDashboardViewOwn), func(c *fiber.Ctx) error { return m.Controller().GetAgentDashboard(c) })
}
