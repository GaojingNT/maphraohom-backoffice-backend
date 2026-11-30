package platform_type_module

import (
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/http_response"
	"maphraohom.app/maphraohom-backoffice/src/modules/platform_type_module/dtos"
)

func invalidParam(f *fiber.Ctx, field, tag, value string) error {
	return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, exception.ParameterError{
		FailedField: field,
		Tag:         tag,
		Value:       value,
	})
}

// validName trims and checks a platform name (required, ≤ 100 characters).
func validName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	return name, name != "" && utf8.RuneCountInString(name) <= 100
}

// mapPlatformError maps the module's known errors to HTTP responses.
func mapPlatformError(f *fiber.Ctx, err error) error {
	switch err {
	case exception.ErrRecordNotFound:
		return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
	case exception.ErrPlatformInUse:
		return exception.HttpErrorResponseMapping(f, fiber.StatusConflict, exception.PlatformInUseResponseError, err)
	case exception.ErrUnsupportedImageType:
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.UnsupportedImageTypeResponseError, err)
	case exception.ErrImageFileTooLarge:
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.ImageFileTooLargeResponseError, err)
	default:
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}
}

// GetPlatformTypes lists the sales platforms
//
//	@Summary		List platform types
//	@Description	Get the active sales platforms a receipt bill can be tagged with (id, code, name, logoUrl), in display order. With all=true, inactive ones are included too (settings page).
//	@Tags			Platform Type Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			all	query		bool	false	"include inactive platforms"
//	@Success		200	{array}		responses.PlatformTypeAdminResponse
//	@Failure		500	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types [get]
func (c Controller) GetPlatformTypes(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "GetPlatformTypesController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetPlatformTypes")))

	var (
		responseData any
		err          error
	)
	if f.QueryBool("all", false) {
		responseData, err = c.platformTypeService().GetAllPlatformTypes(ctx)
	} else {
		responseData, err = c.platformTypeService().GetPlatformTypes(ctx)
	}
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// GetPlatformType gets one platform by ID
//
//	@Summary		Get platform type
//	@Tags			Platform Type Module (Version 1)
//	@Produce		json
//	@Param			id	path		int	true	"platform type id"
//	@Success		200	{object}	responses.PlatformTypeAdminResponse
//	@Failure		404	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types/{id} [get]
func (c Controller) GetPlatformType(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "GetPlatformTypeController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "GetPlatformType"), attribute.Int("id", id)))

	responseData, err := c.platformTypeService().GetPlatformType(ctx, id)
	if err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// CreatePlatformType adds a platform
//
//	@Summary		Create platform type
//	@Description	Add a sales platform from just a name. The code is derived from the name, the platform goes last in the list and starts active. The logo is uploaded through its own endpoint.
//	@Tags			Platform Type Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dtos.CreatePlatformType	true	"platform type"
//	@Success		201		{object}	responses.PlatformTypeAdminResponse
//	@Failure		400		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types [post]
func (c Controller) CreatePlatformType(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "CreatePlatformTypeController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "CreatePlatformType")))

	dto := new(dtos.CreatePlatformType)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	name, ok := validName(dto.Name)
	if !ok {
		return invalidParam(f, "name", "required,max=100", dto.Name)
	}
	dto.Name = name

	responseData, err := c.platformTypeService().CreatePlatformType(ctx, dto)
	if err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusCreated).JSON(responseData)
}

// UpdatePlatformType edits a platform
//
//	@Summary		Update platform type
//	@Description	Rename a platform. The code, order, active flag and logo are not changed here.
//	@Tags			Platform Type Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int						true	"platform type id"
//	@Param			body	body		dtos.UpdatePlatformType	true	"platform type"
//	@Success		200		{object}	responses.PlatformTypeAdminResponse
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types/{id} [put]
func (c Controller) UpdatePlatformType(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UpdatePlatformTypeController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UpdatePlatformType"), attribute.Int("id", id)))

	dto := new(dtos.UpdatePlatformType)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	name, ok := validName(dto.Name)
	if !ok {
		return invalidParam(f, "name", "required,max=100", dto.Name)
	}
	dto.Name = name

	responseData, err := c.platformTypeService().UpdatePlatformType(ctx, id, dto)
	if err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(responseData)
}

// DeletePlatformType removes an unused platform
//
//	@Summary		Delete platform type
//	@Description	Delete a platform no bill uses. A platform that bills reference returns 409.
//	@Tags			Platform Type Module (Version 1)
//	@Produce		json
//	@Param			id	path		int	true	"platform type id"
//	@Success		200	{object}	http_response.OkResponse
//	@Failure		404	{object}	exception.ErrorResponse
//	@Failure		409	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types/{id} [delete]
func (c Controller) DeletePlatformType(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "DeletePlatformTypeController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "DeletePlatformType"), attribute.Int("id", id)))

	if err := c.platformTypeService().DeletePlatformType(ctx, id); err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return http_response.HttpOkResponse(f, "OK", "Platform type deleted successfully")
}

// UploadLogo attaches (or replaces) a platform's logo
//
//	@Summary		Upload a platform's logo
//	@Description	Upload a logo image (jpeg/png/webp, checked by magic bytes, ≤ 10MB). Replaces any existing logo.
//	@Tags			Platform Type Module (Version 1)
//	@Accept			mpfd
//	@Produce		json
//	@Param			id		path		int		true	"platform type id"
//	@Param			logo	formData	file	true	"logo image"
//	@Success		200		{object}	object{logoUrl=string}
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types/{id}/logo [put]
func (c Controller) UploadLogo(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UploadPlatformTypeLogoController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UploadPlatformTypeLogo"), attribute.Int("id", id)))

	file, err := f.FormFile("logo")
	if err != nil {
		return invalidParam(f, "logo", "required", "")
	}

	logoURL, err := c.platformTypeService().UploadLogo(ctx, id, file)
	if err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(fiber.Map{"logoUrl": logoURL})
}

// DeleteLogo removes a platform's logo
//
//	@Summary		Delete a platform's logo
//	@Tags			Platform Type Module (Version 1)
//	@Produce		json
//	@Param			id	path		int	true	"platform type id"
//	@Success		200	{object}	http_response.OkResponse
//	@Failure		404	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/platform-types/{id}/logo [delete]
func (c Controller) DeleteLogo(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "DeletePlatformTypeLogoController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "DeletePlatformTypeLogo"), attribute.Int("id", id)))

	if err := c.platformTypeService().DeleteLogo(ctx, id); err != nil {
		return mapPlatformError(f, err)
	}

	c.m.tracer.TraceEnd(span)
	return http_response.HttpOkResponse(f, "OK", "Logo deleted successfully")
}
