package stock_module

import (
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func dbError(f *fiber.Ctx, err error) error {
	exception.SqlErrorMessage = err.Error()
	return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, exception.ErrDbQueryStatement)
}

func badParams(f *fiber.Ctx, errs ...exception.ParameterError) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
}

func notFound(f *fiber.Ctx) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, exception.ErrRecordNotFound)
}

// GetBalances is the warehouse: each coconut-meat product's kg received,
// adjusted, sold from stock, and the balance.
//
//	@Summary	Stock balances (kg)
//	@Tags		Stock Module (Version 1)
//	@Produce	json
//	@Success	200	{array}	BalanceRow
//	@Security	BearerAuth
//	@Router		/api/v1/stock [get]
func (c Controller) GetBalances(f *fiber.Ctx) error {
	totals, err := c.repo().Balances()
	if err != nil {
		return dbError(f, err)
	}
	meat, err := c.repo().MeatProducts()
	if err != nil {
		return dbError(f, err)
	}
	ids := make([]int, 0, len(totals))
	for id := range totals {
		ids = append(ids, id)
	}
	products, err := c.repo().ProductsByID(ids)
	if err != nil {
		return dbError(f, err)
	}
	names := make(map[int]string, len(products))
	for id, p := range products {
		names[id] = p.Name
	}
	return f.JSON(buildBalances(meat, totals, names))
}

// GetMovements is the stock history for a month: goods received,
// adjustments, and sales from stock (negative kg, with the bill).
//
//	@Summary	Stock history
//	@Tags		Stock Module (Version 1)
//	@Produce	json
//	@Param		period		query	string	false	"YYYY-MM (default: this month)"
//	@Param		productId	query	int		false	"only this product"
//	@Success	200	{array}	MovementResponse
//	@Security	BearerAuth
//	@Router		/api/v1/stock/movements [get]
func (c Controller) GetMovements(f *fiber.Ctx) error {
	_, from, to, err := parsePeriod(f.Query("period"), time.Now())
	if err != nil {
		return badParams(f, exception.ParameterError{FailedField: "period", Tag: "YYYY-MM", Value: f.Query("period")})
	}
	rows, err := c.repo().Movements(from, to, f.QueryInt("productId", 0))
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(makeMovements(rows))
}

// CreateMovement records goods received into the warehouse ("in", kg > 0)
// or an adjustment ("adjust", ± kg). Coconut-meat products only.
//
//	@Summary	Add a stock movement
//	@Tags		Stock Module (Version 1)
//	@Accept		json
//	@Produce	json
//	@Param		body	body	CreateMovement	true	"movement"
//	@Success	201
//	@Security	BearerAuth
//	@Router		/api/v1/stock/movements [post]
func (c Controller) CreateMovement(f *fiber.Ctx) error {
	dto := new(CreateMovement)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	day, errs := validateMovement(*dto)
	if len(errs) > 0 {
		return badParams(f, errs...)
	}
	var product models.Product
	if err := c.m.db.First(&product, dto.ProductID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return badParams(f, exception.ParameterError{FailedField: "productId", Tag: "exists", Value: ""})
		}
		return dbError(f, err)
	}
	if product.ReportGroup != models.ReportGroupCoconutMeat {
		return badParams(f, exception.ParameterError{FailedField: "productId", Tag: "coconut_meat", Value: product.Name})
	}
	by := access.FromCtx(f).UserID
	move := models.StockMovement{
		ProductID:  dto.ProductID,
		Kind:       dto.Kind,
		QuantityKg: dto.QuantityKg,
		MovedOn:    day,
		Note:       strings.TrimSpace(dto.Note),
		CreatedBy:  &by,
	}
	if err := c.m.db.Omit("Product", "Creator").Create(&move).Error; err != nil {
		return dbError(f, err)
	}
	return f.Status(fiber.StatusCreated).JSON(fiber.Map{"id": move.ID})
}

// DeleteMovement removes a mistaken movement (soft delete).
//
//	@Summary	Delete a stock movement
//	@Tags		Stock Module (Version 1)
//	@Param		id	path	int	true	"movement id"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/api/v1/stock/movements/{id} [delete]
func (c Controller) DeleteMovement(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	if _, err := c.repo().MovementByID(id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return notFound(f)
		}
		return dbError(f, err)
	}
	if err := c.m.db.Delete(&models.StockMovement{}, id).Error; err != nil {
		return dbError(f, err)
	}
	return f.SendStatus(fiber.StatusNoContent)
}

// GetSuppliers lists the customers who ship for us (the bill form's
// channel choices besides คลัง).
//
//	@Summary	List suppliers
//	@Tags		Stock Module (Version 1)
//	@Produce	json
//	@Success	200	{array}	SupplierResponse
//	@Security	BearerAuth
//	@Router		/api/v1/suppliers [get]
func (c Controller) GetSuppliers(f *fiber.Ctx) error {
	list, err := c.repo().Suppliers()
	if err != nil {
		return dbError(f, err)
	}
	out := make([]SupplierResponse, 0, len(list))
	for _, s := range list {
		out = append(out, makeSupplier(s))
	}
	return f.JSON(out)
}

// SetSupplier flags a customer as a supplier, or unflags them, and/or sets
// their shipping rate (baht per shipment, ≥ 0). Bills already shipped by
// them keep showing them.
//
//	@Summary	Mark a customer as supplier / set shipping rate
//	@Tags		Stock Module (Version 1)
//	@Accept		json
//	@Param		id		path	int										true	"customer id"
//	@Param		body	body	object{isSupplier=bool,shippingRate=string}	true	"either or both"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/api/v1/suppliers/{id} [put]
func (c Controller) SetSupplier(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	var body struct {
		IsSupplier   *bool            `json:"isSupplier"`
		ShippingRate *decimal.Decimal `json:"shippingRate"`
	}
	if err := f.BodyParser(&body); err != nil || (body.IsSupplier == nil && body.ShippingRate == nil) {
		return badParams(f, exception.ParameterError{FailedField: "isSupplier", Tag: "required", Value: ""})
	}
	updates := map[string]any{}
	if body.IsSupplier != nil {
		updates["is_supplier"] = *body.IsSupplier
	}
	if body.ShippingRate != nil {
		if body.ShippingRate.IsNegative() || body.ShippingRate.GreaterThan(decimal.NewFromInt(1_000_000)) {
			return badParams(f, exception.ParameterError{FailedField: "shippingRate", Tag: "gte=0", Value: body.ShippingRate.String()})
		}
		updates["shipping_rate"] = body.ShippingRate.Round(2)
	}
	res := c.m.db.Model(&models.Customer{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil {
		return dbError(f, res.Error)
	}
	if res.RowsAffected == 0 {
		return notFound(f)
	}
	return f.SendStatus(fiber.StatusNoContent)
}

// GetStatement is a supplier's month or date range: quantities per product
// they shipped (the user works out the money), the bills, the shipping
// count at the supplier's rate, and whether a payment bill linked to it
// exists.
//
//	@Summary	Supplier statement
//	@Tags		Stock Module (Version 1)
//	@Produce	json
//	@Param		id		path	int		true	"supplier (customer) id"
//	@Param		period	query	string	false	"YYYY-MM (default: this month; ignored with from/to)"
//	@Param		from	query	string	false	"YYYY-MM-DD, inclusive (with to)"
//	@Param		to		query	string	false	"YYYY-MM-DD, inclusive (with from)"
//	@Success	200	{object}	StatementResponse
//	@Security	BearerAuth
//	@Router		/api/v1/suppliers/{id}/statement [get]
func (c Controller) GetStatement(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	start, end, fromDay, toDay, key, err := statementRange(f.Query("period"), f.Query("from"), f.Query("to"), time.Now())
	if err != nil {
		return badParams(f, exception.ParameterError{FailedField: "period", Tag: err.Error(), Value: f.Query("period") + f.Query("from") + f.Query("to")})
	}
	var supplier models.Customer
	// Unscoped and not requiring the flag: an old month stays readable
	// after a supplier is unflagged or removed.
	if err := c.m.db.Unscoped().First(&supplier, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return notFound(f)
		}
		return dbError(f, err)
	}
	items, err := c.repo().StatementItems(id, start, end)
	if err != nil {
		return dbError(f, err)
	}
	bills, err := c.repo().StatementBills(id, start, end)
	if err != nil {
		return dbError(f, err)
	}
	payments, err := c.repo().StatementPayments(id, key)
	if err != nil {
		return dbError(f, err)
	}
	return f.JSON(buildStatement(supplier, fromDay, toDay, key, items, bills, payments))
}
