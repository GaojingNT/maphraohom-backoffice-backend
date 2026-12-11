// Package delivery_module runs the delivery rounds (รอบจัดส่ง): the bills to
// ship each day, marking them shipped, moving a ship date or recording a
// failed delivery, and the cutoff settings. Admin-only (permission
// delivery:manage). Agents read their own bills' status and ship date from
// GET /bills — never the channel, which every response here carries.
package delivery_module

import (
	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/pkg/database"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

type (
	module struct {
		db *gorm.DB
	}
	Controller struct {
		m *module
	}
)

func NewModule() module {
	return module{db: database.CurrentDatabase()}
}

func (m *module) Controller() Controller { return Controller{m: m} }

func (c Controller) repo() Repository { return Repository{db: c.m.db} }

// Routes registers the delivery endpoints.
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	v1 := route.Group("v1")
	manage := middleware.Can(models.PermDeliveryManage)

	d := v1.Group("deliveries", middleware.JwtAuthProtected(), middleware.Can())
	d.Get("", manage, func(c *fiber.Ctx) error { return m.Controller().GetRound(c) })
	d.Get("count", manage, func(c *fiber.Ctx) error { return m.Controller().GetCount(c) })
	d.Get("proposal", manage, func(c *fiber.Ctx) error { return m.Controller().GetProposal(c) })
	d.Get("settings", manage, func(c *fiber.Ctx) error { return m.Controller().GetSettings(c) })
	d.Put("settings", manage, func(c *fiber.Ctx) error { return m.Controller().PutSettings(c) })
	d.Post("ship-today", manage, func(c *fiber.Ctx) error { return m.Controller().ShipToday(c) })
	d.Post("reopen", manage, func(c *fiber.Ctx) error { return m.Controller().Reopen(c) })
	d.Post(":id/ship", manage, func(c *fiber.Ctx) error { return m.Controller().Ship(c) })
	d.Post(":id/fail", manage, func(c *fiber.Ctx) error { return m.Controller().Fail(c) })
	d.Post(":id/reschedule", manage, func(c *fiber.Ctx) error { return m.Controller().Reschedule(c) })
}
