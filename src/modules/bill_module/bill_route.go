package bill_module

import (
	"github.com/gofiber/fiber/v2"
	"maphraohom.app/maphraohom-backoffice/src/middlewares"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Register controller routes
func (m module) Routes(route fiber.Router, middleware *middlewares.Middleware) {
	// Version 1
	v1 := route.Group("v1")
	bill := v1.Group("bills", middleware.JwtAuthProtected(), middleware.Can())
	bill.Get("", middleware.Can(models.PermBillViewAny, models.PermBillViewOwn), func(c *fiber.Ctx) error { return m.Controller().GetBills(c) })
	bill.Get("pending-count", middleware.Can(models.PermBillApprove), func(c *fiber.Ctx) error { return m.Controller().PendingApprovalCount(c) })
	bill.Get(":id", middleware.Can(models.PermBillViewAny, models.PermBillViewOwn), func(c *fiber.Ctx) error { return m.Controller().GetBill(c) })
	bill.Post("", middleware.Can(models.PermBillCreate), func(c *fiber.Ctx) error { return m.Controller().CreateBill(c) })
	bill.Put(":id", middleware.Can(models.PermBillUpdateAny, models.PermBillUpdateOwn), func(c *fiber.Ctx) error { return m.Controller().UpdateBill(c) })
	bill.Delete(":id", middleware.Can(models.PermBillDeleteAny, models.PermBillDeleteOwn), func(c *fiber.Ctx) error { return m.Controller().DeleteBill(c) })
	bill.Post(":id/approve", middleware.Can(models.PermBillApprove), func(c *fiber.Ctx) error { return m.Controller().DecideBill(c, DecisionApprove) })
	bill.Post(":id/return", middleware.Can(models.PermBillApprove), func(c *fiber.Ctx) error { return m.Controller().DecideBill(c, DecisionReturn) })
	bill.Post(":id/reject", middleware.Can(models.PermBillApprove), func(c *fiber.Ctx) error { return m.Controller().DecideBill(c, DecisionReject) })
	bill.Post(":id/slips", middleware.Can(models.PermBillUpdateAny, models.PermBillUpdateOwn), func(c *fiber.Ctx) error { return m.Controller().AddSlip(c) })
	bill.Delete(":id/slips/:slipId", middleware.Can(models.PermBillUpdateAny, models.PermBillUpdateOwn), func(c *fiber.Ctx) error { return m.Controller().DeleteSlip(c) })
}
