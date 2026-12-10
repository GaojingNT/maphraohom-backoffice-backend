package agreement_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Routes registers the agreement endpoints. The agent's own ones use
// CanOnboarding: they are what an agent who hasn't signed yet may call.
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	v1 := route.Group("v1")

	me := v1.Group("me/agreement", middleware.JwtAuthProtected(), middleware.CanOnboarding())
	me.Get("", func(c *fiber.Ctx) error { return m.Controller().GetMyAgreement(c) })
	me.Post("", func(c *fiber.Ctx) error { return m.Controller().SubmitAgreement(c) })
	me.Post("files", func(c *fiber.Ctx) error { return m.Controller().UploadFile(c) })

	// Owner or admin, checked in the handler.
	v1.Get("agreement-files/*", middleware.JwtAuthProtected(), middleware.CanOnboarding(), func(c *fiber.Ctx) error { return m.Controller().GetFile(c) })

	agents := v1.Group("agents/:id/agreement", middleware.JwtAuthProtected())
	agents.Get("", middleware.Can(models.PermUserView), func(c *fiber.Ctx) error { return m.Controller().GetAgentAgreement(c) })
	agents.Post("verify", middleware.Can(models.PermUserUpdate), func(c *fiber.Ctx) error { return m.Controller().VerifyAgentAgreement(c) })
	agents.Post("reopen", middleware.Can(models.PermUserUpdate), func(c *fiber.Ctx) error { return m.Controller().ReopenAgentAgreement(c) })
}
