package store_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	store := v1.Group("stores", middleware.JwtAuthProtected(), middleware.Can())
	// Listing stores is for picking one on a bill (bill.store:update) or
	// managing them; agents never see stores.
	view := middleware.Can(models.PermStoreManage, models.PermBillStoreUpdate)
	manage := middleware.Can(models.PermStoreManage)
	store.Get("", view, func(c *fiber.Ctx) error { return m.Controller().GetStores(c) })
	store.Get(":id", view, func(c *fiber.Ctx) error { return m.Controller().GetStore(c) })
	store.Put(":id", manage, func(c *fiber.Ctx) error { return m.Controller().UpdateStore(c) })
	store.Put(":id/logo", manage, func(c *fiber.Ctx) error { return m.Controller().UploadLogo(c) })
	store.Delete(":id/logo", manage, func(c *fiber.Ctx) error { return m.Controller().DeleteLogo(c) })
	// Prices last used at a store, to prefill a new bill — agents only get
	// their own store's (checked in the controller).
	store.Get(":storeId/last-prices", middleware.Can(models.PermBillCreate), func(c *fiber.Ctx) error { return m.Controller().GetLastPrices(c) })
}
