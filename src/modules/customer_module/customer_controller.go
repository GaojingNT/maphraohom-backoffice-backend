package customer_module

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/validator"
	"maphraohom.app/maphraohom-backoffice/pkg/database/paginator"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/customer_module/dtos"
)

// GetCustomers lists all existing customers
//
//	@Summary		List customers
//	@Description	Get customers (paginated)
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			page	query		string	false	"page number"
//	@Param			limit	query		string	false	"page size"
//	@Param			search	query		string	false	"search keyword"
//	@Param			supplier	query	string	false	"\"exclude\" leaves out customers flagged as suppliers"
//	@Success		200		{object}	paginator.Pagination
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers [get]
func (c Controller) GetCustomers(f *fiber.Ctx) error {
	var (
		ctx, span    = c.m.tracer.TraceStart(f.Context(), "GetCustomersController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetCustomers")))
		responseData *paginator.Pagination
		err          error
	)

	queryPage := f.QueryInt("page", 1)
	queryLimit := f.QueryInt("limit", 20)
	querySearch := f.Query("search")
	querySearchBy := f.Query("searchBy")

	paginate := paginator.NewPagination(
		paginator.WithPage(queryPage),
		paginator.WithLimit(queryLimit),
		paginator.WithAttributes("search", querySearch),
		paginator.WithAttributes("search_by", querySearchBy),
		paginator.WithAttributes("searchable", models.CustomerSearchable()),
		paginator.WithAttributes("owner_id", ownerAttr(customerOwner(f))),
		paginator.WithAttributes("exclude_suppliers", f.Query("supplier") == "exclude"),
	)

	responseData, err = c.customerService().GetCustomers(ctx, paginate)
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// GetCustomer get existing customer by ID
//
//	@Summary		Get customer
//	@Description	Get customer by id
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"customer id"
//	@Success		200	{object}	responses.CustomerDetailResponse
//	@Failure		404	{object}	exception.ErrorResponse
//	@Failure		500	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id} [get]
func (c Controller) GetCustomer(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "GetCustomerController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetCustomer"), attribute.Int("id", id)))

	responseData, err := c.customerService().GetCustomer(ctx, id, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// GetCustomerAddresses lists a customer's addresses
//
//	@Summary		List a customer's addresses
//	@Description	Get every address on file for this customer
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"customer id"
//	@Success		200	{array}		responses.CustomerAddressItem
//	@Failure		500	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/addresses [get]
func (c Controller) GetCustomerAddresses(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "GetCustomerAddressesController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetCustomerAddresses"), attribute.Int("id", id)))

	responseData, err := c.customerService().GetCustomerAddresses(ctx, id, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// GetCustomerShipAddresses is GET /customers/:id/ship-addresses: where the
// customer's goods were sent before, most recent first.
func (c Controller) GetCustomerShipAddresses(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	responseData, err := c.customerService().GetCustomerShipAddresses(f.Context(), id, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// GetCustomerPhones lists a customer's phone numbers
//
//	@Summary		List a customer's phone numbers
//	@Description	Get every phone number on file for this customer (default-first)
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id	path		int	true	"customer id"
//	@Success		200	{array}		responses.CustomerPhoneItem
//	@Failure		500	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/phones [get]
func (c Controller) GetCustomerPhones(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "GetCustomerPhonesController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetCustomerPhones"), attribute.Int("id", id)))

	responseData, err := c.customerService().GetCustomerPhones(ctx, id, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// CreateCustomer creates a new customer
//
//	@Summary		Create customer
//	@Description	Create a new customer by name
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dtos.CreateCustomer	true	"customer"
//	@Success		200		{object}	responses.CustomerDetailResponse
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers [post]
func (c Controller) CreateCustomer(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "CreateCustomerController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "CreateCustomer")))

	dto := new(dtos.CreateCustomer)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	errors := validator.Validate(*dto)
	if errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}

	responseData, err := c.customerService().CreateCustomer(ctx, dto, access.FromCtx(f).UserID)
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// CreateCustomerAddress adds a new address for a customer
//
//	@Summary		Add a customer address
//	@Description	Add a new address for a customer, optionally marking it default
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int							true	"customer id"
//	@Param			body	body		dtos.CreateCustomerAddress	true	"address"
//	@Success		200		{object}	responses.CustomerAddressItem
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/addresses [post]
func (c Controller) CreateCustomerAddress(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "CreateCustomerAddressController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "CreateCustomerAddress"), attribute.Int("id", id)))

	dto := new(dtos.CreateCustomerAddress)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	errors := validator.Validate(*dto)
	if errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}

	responseData, err := c.customerService().CreateCustomerAddress(ctx, id, dto, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// CreateCustomerPhone adds a new phone number for a customer
//
//	@Summary		Add a customer phone number
//	@Description	Add a new phone number for a customer, optionally marking it default
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int							true	"customer id"
//	@Param			body	body		dtos.CreateCustomerPhone	true	"phone"
//	@Success		200		{object}	responses.CustomerPhoneItem
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/phones [post]
func (c Controller) CreateCustomerPhone(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "CreateCustomerPhoneController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "CreateCustomerPhone"), attribute.Int("id", id)))

	dto := new(dtos.CreateCustomerPhone)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	errors := validator.Validate(*dto)
	if errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}

	responseData, err := c.customerService().CreateCustomerPhone(ctx, id, dto, customerOwner(f))

	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// customerOwner is the request's customer data scope: nil with
// customer:view:any (every customer), else the user's own id. The routes
// require one of the two, so the user always has at least view:own here.
func customerOwner(f *fiber.Ctx) *int {
	owner, ok := access.FromCtx(f).Owner(models.PermCustomerViewAny, models.PermCustomerViewOwn)
	if !ok {
		// Unreachable behind the route guard; fail closed to "own".
		id := access.FromCtx(f).UserID
		return &id
	}
	return owner
}

// ownerAttr turns an owner scope into the paginator attribute (0 = any).
func ownerAttr(owner *int) int {
	if owner == nil {
		return 0
	}
	return *owner
}

// CreateCustomerShipAddress adds a ship-to address to a customer's list
//
//	@Summary		Add a customer ship-to address
//	@Tags			Customer Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int								true	"customer id"
//	@Param			body	body		dtos.CreateCustomerShipAddress	true	"address"
//	@Success		200		{object}	responses.CustomerShipAddressItem
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/ship-addresses [post]
func (c Controller) CreateCustomerShipAddress(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	dto := new(dtos.CreateCustomerShipAddress)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}
	dto.Address = strings.TrimSpace(dto.Address)
	if errors := validator.Validate(*dto); errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}
	responseData, err := c.customerService().CreateCustomerShipAddress(f.Context(), id, dto.Address, customerOwner(f))
	if err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// DeleteCustomerShipAddress removes a saved ship-to address
//
//	@Summary		Delete a customer ship-to address
//	@Tags			Customer Module (Version 1)
//	@Param			id			path	int	true	"customer id"
//	@Param			addressId	path	int	true	"ship-to address id"
//	@Success		204
//	@Failure		404	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/ship-addresses/{addressId} [delete]
func (c Controller) DeleteCustomerShipAddress(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	addressID, _ := f.ParamsInt("addressId")
	if err := c.customerService().DeleteCustomerShipAddress(f.Context(), id, addressID, customerOwner(f)); err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}
	return f.SendStatus(fiber.StatusNoContent)
}
