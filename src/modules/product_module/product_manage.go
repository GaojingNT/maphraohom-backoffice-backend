package product_module

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/validator"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/product_module/responses"
)

// SaveProduct is the JSON body of POST /products and PUT /products/:id.
type SaveProduct struct {
	Name string `json:"name" validate:"required,max=255"`
	Unit string `json:"unit" validate:"required,max=20"`
	// BillScope: "all" (receipt and payment bills) or "payment" (payment
	// bills only).
	BillScope string `json:"billScope" validate:"required"`
	// ReportGroup: coconut_meat | coconut_water | other.
	ReportGroup string `json:"reportGroup" validate:"required"`
	// LitersPerUnit: litres in one unit; required (and > 0) for
	// coconut_water, optional (or null) otherwise.
	LitersPerUnit *decimal.Decimal `json:"litersPerUnit"`
}

// normalizeSave trims and checks a product body that passed the tag
// validation. It returns the field errors, and the cleaned Product on
// success: coconut meat must be sold by the kilogram (agent targets count
// kilograms of it) and coconut water needs its litres per unit.
func normalizeSave(dto SaveProduct) (models.Product, []exception.ParameterError) {
	var errs []exception.ParameterError
	product := models.Product{
		Name:        models.NormalizeProductName(dto.Name),
		Unit:        strings.TrimSpace(dto.Unit),
		BillScope:   dto.BillScope,
		ReportGroup: dto.ReportGroup,
	}
	if product.Name == "" {
		errs = append(errs, exception.ParameterError{FailedField: "name", Tag: "required", Value: ""})
	}
	if product.Unit == "" {
		errs = append(errs, exception.ParameterError{FailedField: "unit", Tag: "required", Value: ""})
	}
	if product.BillScope != models.ProductScopeAll && product.BillScope != models.ProductScopePayment {
		errs = append(errs, exception.ParameterError{FailedField: "billScope", Tag: "oneof=all payment", Value: product.BillScope})
	}
	if !models.IsValidReportGroup(product.ReportGroup) {
		errs = append(errs, exception.ParameterError{FailedField: "reportGroup", Tag: "oneof=coconut_meat coconut_water other", Value: product.ReportGroup})
	}
	if dto.LitersPerUnit != nil {
		if dto.LitersPerUnit.IsNegative() || dto.LitersPerUnit.Exponent() < -3 {
			errs = append(errs, exception.ParameterError{FailedField: "litersPerUnit", Tag: "gte=0,max 3 decimals", Value: dto.LitersPerUnit.String()})
		} else if dto.LitersPerUnit.IsPositive() {
			product.LitersPerUnit = dto.LitersPerUnit
		}
	}
	if product.ReportGroup == models.ReportGroupCoconutWater && product.LitersPerUnit == nil {
		errs = append(errs, exception.ParameterError{FailedField: "litersPerUnit", Tag: "required_for_coconut_water", Value: ""})
	}
	if product.ReportGroup == models.ReportGroupCoconutMeat && strings.ReplaceAll(product.Unit, ".", "") != "กก" {
		errs = append(errs, exception.ParameterError{FailedField: "unit", Tag: "coconut_meat_must_be_kg", Value: product.Unit})
	}
	if product.ReportGroup == models.ReportGroupCoconutMeat {
		product.Unit = "กก."
	}
	return product, errs
}

func (r Repository) nameTaken(name string, exceptID int) (bool, error) {
	var count int64
	err := r.db.Model(&models.Product{}).Where("lower(name) = lower(?) AND id <> ?", name, exceptID).Count(&count).Error
	return count > 0, err
}

func dbError(f *fiber.Ctx, err error) error {
	exception.SqlErrorMessage = err.Error()
	return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, exception.ErrDbQueryStatement)
}

func saveErrors(f *fiber.Ctx, errs []exception.ParameterError) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errs...)
}

// GetProduct returns one product.
//
//	@Summary	Get product
//	@Tags		Product Module (Version 1)
//	@Produce	json
//	@Param		id	path		int	true	"product id"
//	@Success	200	{object}	responses.ProductListItem
//	@Security	BearerAuth
//	@Router		/api/v1/products/{id} [get]
func (c Controller) GetProduct(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	var product models.Product
	if err := c.m.db.First(&product, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, exception.ErrRecordNotFound)
		}
		return dbError(f, err)
	}
	return f.JSON(responses.ProductListItem{}.Make(product))
}

// CreateProduct adds a product to the catalog.
//
//	@Summary		Create product
//	@Description	Add a product. Its report group decides where its sales count on the agent dashboard; coconut_water needs litresPerUnit, coconut_meat is sold by the kilogram. Needs permission product:manage.
//	@Tags			Product Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			body	body		SaveProduct	true	"product"
//	@Success		201		{object}	responses.ProductListItem
//	@Failure		400		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/products [post]
func (c Controller) CreateProduct(f *fiber.Ctx) error {
	dto := new(SaveProduct)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if errs := validator.Validate(*dto); errs != nil {
		return saveErrors(f, errs)
	}
	product, errs := normalizeSave(*dto)
	if len(errs) > 0 {
		return saveErrors(f, errs)
	}
	repo := Repository{db: c.m.db}
	taken, err := repo.nameTaken(product.Name, 0)
	if err != nil {
		return dbError(f, err)
	}
	if taken {
		return saveErrors(f, []exception.ParameterError{{FailedField: "name", Tag: "unique", Value: product.Name}})
	}
	if err := c.m.db.Create(&product).Error; err != nil {
		return dbError(f, err)
	}
	return f.Status(fiber.StatusCreated).JSON(responses.ProductListItem{}.Make(product))
}

// UpdateProduct edits a product.
//
//	@Summary		Update product
//	@Description	Edit a product's name, unit, bill scope, report group and litres per unit. Bills already issued keep the unit, group and litres they were billed with, so past months' totals don't change. Needs permission product:manage.
//	@Tags			Product Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int			true	"product id"
//	@Param			body	body		SaveProduct	true	"product"
//	@Success		200		{object}	responses.ProductListItem
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/products/{id} [put]
func (c Controller) UpdateProduct(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	dto := new(SaveProduct)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	if errs := validator.Validate(*dto); errs != nil {
		return saveErrors(f, errs)
	}
	next, errs := normalizeSave(*dto)
	if len(errs) > 0 {
		return saveErrors(f, errs)
	}
	repo := Repository{db: c.m.db}
	var product models.Product
	if err := c.m.db.First(&product, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, exception.ErrRecordNotFound)
		}
		return dbError(f, err)
	}
	taken, err := repo.nameTaken(next.Name, id)
	if err != nil {
		return dbError(f, err)
	}
	if taken {
		return saveErrors(f, []exception.ParameterError{{FailedField: "name", Tag: "unique", Value: next.Name}})
	}
	// Map update so a nil litres clears the column.
	if err := c.m.db.Model(&models.Product{}).Where("id = ?", id).Updates(map[string]any{
		"name":            next.Name,
		"unit":            next.Unit,
		"bill_scope":      next.BillScope,
		"report_group":    next.ReportGroup,
		"liters_per_unit": next.LitersPerUnit,
	}).Error; err != nil {
		return dbError(f, err)
	}
	if err := c.m.db.First(&product, id).Error; err != nil {
		return dbError(f, err)
	}
	return f.JSON(responses.ProductListItem{}.Make(product))
}
