// Package stock_module is the warehouse (คลัง) and the suppliers (ฝากส่ง):
// coconut-meat stock in kilograms — received goods and adjustments entered
// by hand, sales read from receipt bills whose channel is "stock" — and the
// customers who ship for us, with their monthly statements. Admin-only
// (permission stock:manage); agents never see any of it.
package stock_module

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

// Routes registers the stock and supplier endpoints.
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	v1 := route.Group("v1")
	manage := middleware.Can(models.PermStockManage)

	stock := v1.Group("stock", middleware.JwtAuthProtected(), middleware.Can())
	stock.Get("", manage, func(c *fiber.Ctx) error { return m.Controller().GetBalances(c) })
	stock.Get("movements", manage, func(c *fiber.Ctx) error { return m.Controller().GetMovements(c) })
	stock.Post("movements", manage, func(c *fiber.Ctx) error { return m.Controller().CreateMovement(c) })
	stock.Delete("movements/:id", manage, func(c *fiber.Ctx) error { return m.Controller().DeleteMovement(c) })

	// Listing suppliers is also what the bill form's channel picker uses —
	// it needs bill.fulfillment:update, which admins have.
	suppliers := v1.Group("suppliers", middleware.JwtAuthProtected(), middleware.Can())
	suppliers.Get("", middleware.Can(models.PermStockManage, models.PermBillFulfillment), func(c *fiber.Ctx) error { return m.Controller().GetSuppliers(c) })
	suppliers.Put(":id", manage, func(c *fiber.Ctx) error { return m.Controller().SetSupplier(c) })
	suppliers.Get(":id/statement", manage, func(c *fiber.Ctx) error { return m.Controller().GetStatement(c) })
}
