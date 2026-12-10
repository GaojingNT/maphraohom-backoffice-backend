package customer_module

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/pkg/imagevalidate"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/customer_module/responses"
)

// customerImagePath is the storage folder customer photos are kept under,
// partitioned by upload date.
const customerImagePath = "customer/image"

// ---------------------------------------------------------------- controller

// UploadCustomerImage sets a customer's profile photo (multipart field
// "image"; jpg/png/webp, size-limited like store logos). Admins
// (customer:update).
//
//	@Summary		Upload customer image
//	@Tags			Customer Module (Version 1)
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			id		path		int		true	"customer id"
//	@Param			image	formData	file	true	"image file"
//	@Success		200		{object}	map[string]string
//	@Failure		400		{object}	exception.ErrorResponse
//	@Failure		404		{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/image [put]
func (c Controller) UploadCustomerImage(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "UploadCustomerImageController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "UploadCustomerImage"), attribute.Int("id", id)))
	defer c.m.tracer.TraceEnd(span)

	file, err := f.FormFile("image")
	if err != nil {
		return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.InvalidRequestParameterResponseError, exception.ErrInvalidRequestParameter, exception.ParameterError{
			FailedField: "image",
			Tag:         "required",
			Value:       "",
		})
	}

	url, err := c.customerService().UploadImage(ctx, id, file)
	if err != nil {
		switch err {
		case exception.ErrRecordNotFound:
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		case exception.ErrUnsupportedImageType:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.UnsupportedImageTypeResponseError, err)
		case exception.ErrImageFileTooLarge:
			return exception.HttpErrorResponseMapping(f, fiber.StatusBadRequest, exception.ImageFileTooLargeResponseError, err)
		default:
			return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
		}
	}
	return f.Status(fiber.StatusOK).JSON(fiber.Map{"image": url})
}

// DeleteCustomerImage removes a customer's profile photo (no-op when there
// is none). Admins (customer:update).
//
//	@Summary		Delete customer image
//	@Tags			Customer Module (Version 1)
//	@Produce		json
//	@Param			id	path	int	true	"customer id"
//	@Success		204
//	@Failure		404	{object}	exception.ErrorResponse
//	@Security		BearerAuth
//	@Router			/api/v1/customers/{id}/image [delete]
func (c Controller) DeleteCustomerImage(f *fiber.Ctx) error {
	id, _ := f.ParamsInt("id")
	ctx, span := c.m.tracer.TraceStart(f.Context(), "DeleteCustomerImageController", trace.WithAttributes(attribute.String("server", "http"), attribute.String("controller", "DeleteCustomerImage"), attribute.Int("id", id)))
	defer c.m.tracer.TraceEnd(span)

	if err := c.customerService().DeleteImage(ctx, id); err != nil {
		if err == exception.ErrRecordNotFound {
			return exception.HttpErrorResponseMapping(f, fiber.StatusNotFound, exception.RecordNotFoundResponseError, err)
		}
		return exception.HttpErrorResponseMapping(f, fiber.StatusInternalServerError, exception.DbQueryStatementResponseError, err)
	}
	return f.SendStatus(fiber.StatusNoContent)
}

// ------------------------------------------------------------------- service

// UploadImage stores the new photo, points the customer at it, then
// best-effort removes the previous one.
func (s Service) UploadImage(ctx context.Context, id int, file *multipart.FileHeader) (string, error) {
	ctx, span := s.tracer.TraceStart(ctx, "UploadCustomerImageService", trace.WithAttributes(attribute.String("service", "UploadCustomerImage"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(span)

	repo := s.customerRepository()
	oldKey, err := repo.GetCustomerImageKey(ctx, id)
	if err != nil {
		return "", err
	}
	if file.Size > imagevalidate.MaxFileSize {
		return "", exception.ErrImageFileTooLarge
	}
	ext, err := imagevalidate.DetectExtension(file)
	if err != nil {
		if errors.Is(err, imagevalidate.ErrUnsupported) {
			return "", exception.ErrUnsupportedImageType
		}
		return "", err
	}

	folder := fmt.Sprintf("%s/%s", customerImagePath, time.Now().Format("2006-01-02"))
	fileName := uuid.New().String() + ext
	key := folder + "/" + fileName
	if err := s.fileSystem.Put(ctx, folder, fileName, file); err != nil {
		return "", err
	}
	if err := repo.UpdateCustomerImage(ctx, id, key); err != nil {
		_ = s.fileSystem.Delete(ctx, key) // roll back the upload, best-effort
		return "", err
	}
	if oldKey != "" && oldKey != key {
		if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
			s.log.Error(fmt.Sprintf("[CustomerModule] failed to delete old image %q: %v", oldKey, delErr))
		}
	}
	return responses.ImageURL(key), nil
}

// DeleteImage clears the customer's photo and best-effort removes the
// object. Idempotent.
func (s Service) DeleteImage(ctx context.Context, id int) error {
	ctx, span := s.tracer.TraceStart(ctx, "DeleteCustomerImageService", trace.WithAttributes(attribute.String("service", "DeleteCustomerImage"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(span)

	repo := s.customerRepository()
	oldKey, err := repo.GetCustomerImageKey(ctx, id)
	if err != nil || oldKey == "" {
		return err
	}
	if err := repo.UpdateCustomerImage(ctx, id, ""); err != nil {
		return err
	}
	if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
		s.log.Error(fmt.Sprintf("[CustomerModule] failed to delete image %q: %v", oldKey, delErr))
	}
	return nil
}

// ---------------------------------------------------------------- repository

// GetCustomerImageKey is the customer's current photo key; ErrRecordNotFound
// when the customer doesn't exist (or is deleted).
func (r Repository) GetCustomerImageKey(ctx context.Context, id int) (string, error) {
	var customer models.Customer
	err := r.db.WithContext(ctx).Select("id", "image").First(&customer, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", exception.ErrRecordNotFound
	}
	return customer.Image, err
}

// UpdateCustomerImage sets the customer's photo key ("" clears it).
func (r Repository) UpdateCustomerImage(ctx context.Context, id int, key string) error {
	res := r.db.WithContext(ctx).Model(&models.Customer{}).Where("id = ?", id).Update("image", key)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return exception.ErrRecordNotFound
	}
	return nil
}
