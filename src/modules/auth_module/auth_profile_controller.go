package auth_module

import (
	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/http_response"
	"maphraohom.app/maphraohom-backoffice/internal/validator"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/auth_module/dtos"
	"regexp"
	"strings"
)

// UpdateProfile updates the signed-in user's own profile
//
//	@Summary		Update profile
//	@Description	Replace the signed-in user's first name, last name and phone. Email, address and national ID are changed only with permission profile.identity:update (admins) and are ignored otherwise. The signature and avatar are uploaded through their own endpoints.
//	@Tags			Auth Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dtos.UpdateProfileDto	true	"profile"
//	@Success		200		{object}	responses.GetProfileResponse
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		401		{object}	exception.ErrorResponse
//	@Failure		409		{object}	exception.ErrorResponse
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile [put]
func (c Controller) UpdateProfile(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UpdateProfileController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UpdateProfile")))

	user := f.Locals("authUser").(*models.User)

	dto := new(dtos.UpdateProfileDto)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	if errors := validator.Validate(*dto); errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}

	canIdentity := access.FromCtx(f).Can(models.PermProfileIdentity)
	if fieldErrors := profileFieldErrors(dto, canIdentity); len(fieldErrors) > 0 {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, fieldErrors...)
	}

	response, err := c.authService().UpdateProfile(ctx, user.ID, dto, canIdentity)

	if err != nil {
		switch err {
		case exception.ErrEmailAlreadyTaken:
			return exception.HttpErrorResponseMapping(f, fiber.StatusConflict, exception.EmailAlreadyTakenResponseError, err)
		case exception.ErrRecordNotFound:
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		default:
			return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
		}
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(response)
}

// UploadSignature attaches (or replaces) the signed-in user's signature
//
//	@Summary		Upload my signature
//	@Description	Upload a signature image (jpeg/png/webp, checked by magic bytes, ≤ 10MB) for the signed-in user. Replaces any existing signature. Printed on every receipt this user exports.
//	@Tags			Auth Module (Version 1)
//	@Accept			mpfd
//	@Produce		json
//	@Param			signature	formData	file	true	"signature image"
//	@Success		200			{object}	object{signature=string}
//	@Failure		400			{object}	exception.ErrorResponse
//	@Failure		401			{object}	exception.ErrorResponse
//	@Failure		500			{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile/signature [put]
func (c Controller) UploadSignature(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UploadSignatureController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UploadSignature")))

	user := f.Locals("authUser").(*models.User)

	file, err := f.FormFile("signature")
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, exception.ParameterError{
			FailedField: "signature",
			Tag:         "required",
			Value:       "",
		})
	}

	signatureURL, err := c.authService().UploadSignature(ctx, user.ID, file)
	if err != nil {
		switch err {
		case exception.ErrRecordNotFound:
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		case exception.ErrUnsupportedImageType:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.UnsupportedImageTypeResponseError, err)
		case exception.ErrImageFileTooLarge:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.ImageFileTooLargeResponseError, err)
		default:
			return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
		}
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(fiber.Map{"signature": signatureURL})
}

// DeleteSignature removes the signed-in user's signature
//
//	@Summary		Delete my signature
//	@Description	Clear the signed-in user's signature and remove the underlying file (best-effort)
//	@Tags			Auth Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	http_response.OkResponse
//	@Failure		401	{object}	exception.ErrorResponse
//	@Failure		500	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile/signature [delete]
func (c Controller) DeleteSignature(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "DeleteSignatureController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "DeleteSignature")))

	user := f.Locals("authUser").(*models.User)

	if err := c.authService().DeleteSignature(ctx, user.ID); err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return http_response.HttpOkResponse(f, "OK", "Signature deleted successfully")
}

// ChangePassword changes the signed-in user's own password
//
//	@Summary		Change my password
//	@Description	Replace the signed-in user's password. The current password must be given and correct; newPassword must be 8+ characters and match confirmPassword.
//	@Tags			Auth Module (Version 1)
//	@Accept			json
//	@Produce		json
//	@Param			body	body		dtos.ChangePasswordDto	true	"passwords"
//	@Success		200		{object}	http_response.OkResponse
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		401		{object}	exception.ErrorResponse
//	@Failure		500		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile/password [put]
func (c Controller) ChangePassword(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "ChangePasswordController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "ChangePassword")))

	user := f.Locals("authUser").(*models.User)

	dto := new(dtos.ChangePasswordDto)
	if err := f.BodyParser(dto); err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, err)
	}

	if errors := validator.Validate(*dto); errors != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, errors...)
	}

	if err := c.authService().ChangePassword(ctx, user.ID, dto); err != nil {
		switch err {
		case exception.ErrPasswordConfirmMismatch:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.PasswordConfirmMismatchResponseError, err)
		// 400, not 401: the session is fine — only the typed password is
		// wrong, and a 401 would sign the user out on the frontend.
		case exception.ErrCurrentPasswordIncorrect:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.CurrentPasswordIncorrectResponseError, err)
		case exception.ErrRecordNotFound:
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		default:
			return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
		}
	}

	c.m.tracer.TraceEnd(span)
	return http_response.HttpOkResponse(f, "OK", "Password changed successfully")
}

// phonePattern: digits with the usual separators, up to 30 characters.
var phonePattern = regexp.MustCompile(`^[0-9+\-\s()]{0,30}$`)

// profileFieldErrors checks what the validator tags can't: the phone's
// shape, and — for users who may change identity details — a non-empty
// email and a valid Thai national ID (13 digits with the check digit; empty
// clears it).
func profileFieldErrors(dto *dtos.UpdateProfileDto, canIdentity bool) []exception.ParameterError {
	var errs []exception.ParameterError
	if !phonePattern.MatchString(strings.TrimSpace(dto.Phone)) {
		errs = append(errs, exception.ParameterError{FailedField: "phone", Tag: "phone", Value: dto.Phone})
	}
	if canIdentity {
		if strings.TrimSpace(dto.Email) == "" {
			errs = append(errs, exception.ParameterError{FailedField: "email", Tag: "required", Value: ""})
		}
		if dto.NationalID != nil {
			id := models.NormalizeNationalID(*dto.NationalID)
			if id != "" && !models.ValidNationalID(id) {
				errs = append(errs, exception.ParameterError{FailedField: "nationalId", Tag: "thai_national_id", Value: ""})
			}
		}
	}
	return errs
}

// UploadAvatar attaches (or replaces) the signed-in user's profile picture
//
//	@Summary		Upload my profile picture
//	@Description	Upload a profile picture (jpeg/png/webp, checked by magic bytes, ≤ 10MB) for the signed-in user. Replaces any existing one. Every role may change their own.
//	@Tags			Auth Module (Version 1)
//	@Accept			mpfd
//	@Produce		json
//	@Param			avatar	formData	file	true	"profile picture"
//	@Success		200		{object}	object{avatar=string}
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		401		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile/avatar [put]
func (c Controller) UploadAvatar(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UploadAvatarController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UploadAvatar")))

	user := f.Locals("authUser").(*models.User)

	file, err := f.FormFile("avatar")
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, exception.ParameterError{
			FailedField: "avatar",
			Tag:         "required",
			Value:       "",
		})
	}

	avatarURL, err := c.authService().UploadAvatar(ctx, user.ID, file)
	if err != nil {
		switch err {
		case exception.ErrRecordNotFound:
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		case exception.ErrUnsupportedImageType:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.UnsupportedImageTypeResponseError, err)
		case exception.ErrImageFileTooLarge:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.ImageFileTooLargeResponseError, err)
		default:
			return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
		}
	}

	c.m.tracer.TraceEnd(span)
	return f.Status(fiber.StatusOK).JSON(fiber.Map{"avatar": avatarURL})
}

// DeleteAvatar removes the signed-in user's profile picture
//
//	@Summary		Delete my profile picture
//	@Tags			Auth Module (Version 1)
//	@Produce		json
//	@Success		200	{object}	http_response.OkResponse
//	@Failure		401	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/auth/profile/avatar [delete]
func (c Controller) DeleteAvatar(f *fiber.Ctx) error {
	ctx, span := c.m.tracer.TraceStart(f.Context(), "DeleteAvatarController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "DeleteAvatar")))

	user := f.Locals("authUser").(*models.User)

	if err := c.authService().DeleteAvatar(ctx, user.ID); err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusUnauthorized, exception.UnauthorizedResponseError, exception.ErrUnauthorized)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}

	c.m.tracer.TraceEnd(span)
	return http_response.HttpOkResponse(f, "OK", "Profile picture deleted successfully")
}
