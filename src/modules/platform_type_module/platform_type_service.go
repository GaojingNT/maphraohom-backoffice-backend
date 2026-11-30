package platform_type_module

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/pkg/imagevalidate"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/platform_type_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/platform_type_module/responses"
)

// platformLogoPath is the storage folder uploaded platform logos live in —
// the same folder the seeded logos use.
const platformLogoPath = "platform-types"

func (s Service) GetPlatformTypes(ctx context.Context) ([]responses.PlatformTypeResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetPlatformTypesService", trace.WithAttributes(attribute.String("service", "GetPlatformTypes")))

	platformTypes, err := s.platformTypeRepository().GetActivePlatformTypes(ctx)

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return responses.Collection(platformTypes), nil
}

// GetAllPlatformTypes lists active and inactive platforms (settings page).
func (s Service) GetAllPlatformTypes(ctx context.Context) ([]responses.PlatformTypeAdminResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetAllPlatformTypesService", trace.WithAttributes(attribute.String("service", "GetAllPlatformTypes")))
	defer s.tracer.TraceEnd(childSpan)

	platformTypes, err := s.platformTypeRepository().GetAllPlatformTypes(ctx)
	if err != nil {
		return nil, err
	}
	return responses.AdminCollection(platformTypes), nil
}

func (s Service) GetPlatformType(ctx context.Context, id int) (*responses.PlatformTypeAdminResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetPlatformTypeService", trace.WithAttributes(attribute.String("service", "GetPlatformType")))
	defer s.tracer.TraceEnd(childSpan)

	item, err := s.platformTypeRepository().GetPlatformTypeByID(ctx, id)
	if err != nil {
		return nil, err
	}
	return responses.MakeAdmin(&item), nil
}

func (s Service) CreatePlatformType(ctx context.Context, dto *dtos.CreatePlatformType) (*responses.PlatformTypeAdminResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "CreatePlatformTypeService", trace.WithAttributes(attribute.String("service", "CreatePlatformType")))
	defer s.tracer.TraceEnd(childSpan)

	isActive := true
	if dto.IsActive != nil {
		isActive = *dto.IsActive
	}

	item, err := s.platformTypeRepository().CreatePlatformType(ctx, models.PlatformType{
		Code:      dto.Code,
		Name:      dto.Name,
		SortOrder: dto.SortOrder,
		IsActive:  isActive,
	})
	if err != nil {
		return nil, err
	}
	return responses.MakeAdmin(&item), nil
}

func (s Service) UpdatePlatformType(ctx context.Context, id int, dto *dtos.UpdatePlatformType) (*responses.PlatformTypeAdminResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "UpdatePlatformTypeService", trace.WithAttributes(attribute.String("service", "UpdatePlatformType")))
	defer s.tracer.TraceEnd(childSpan)

	item, err := s.platformTypeRepository().UpdatePlatformType(ctx, id, dto.Name, dto.SortOrder, dto.IsActive)
	if err != nil {
		return nil, err
	}
	return responses.MakeAdmin(&item), nil
}

// DeletePlatformType removes an unused platform and, best-effort, its logo
// object. A platform that bills reference is refused with ErrPlatformInUse.
func (s Service) DeletePlatformType(ctx context.Context, id int) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "DeletePlatformTypeService", trace.WithAttributes(attribute.String("service", "DeletePlatformType")))
	defer s.tracer.TraceEnd(childSpan)

	repo := s.platformTypeRepository()
	logoKey, err := repo.GetPlatformTypeLogoKey(ctx, id)
	if err != nil {
		return err
	}

	if err := repo.DeletePlatformType(ctx, id); err != nil {
		return err
	}

	if logoKey != "" {
		if delErr := s.fileSystem.Delete(ctx, logoKey); delErr != nil {
			s.log.Error(fmt.Sprintf("[PlatformTypeModule] failed to delete logo object %q: %v", logoKey, delErr))
		}
	}
	return nil
}

// UploadLogo validates (magic bytes + size), stores and attaches a logo. The
// object gets a fresh uuid name, so replacing a logo never serves a stale
// cached image; the previous object is removed best-effort.
func (s Service) UploadLogo(ctx context.Context, id int, file *multipart.FileHeader) (string, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "UploadPlatformTypeLogoService", trace.WithAttributes(attribute.String("service", "UploadPlatformTypeLogo"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	repo := s.platformTypeRepository()

	oldKey, err := repo.GetPlatformTypeLogoKey(ctx, id)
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

	folder := fmt.Sprintf("%s/%s", platformLogoPath, time.Now().Format("2006-01-02"))
	fileName := uuid.New().String() + ext
	key := fmt.Sprintf("%s/%s", folder, fileName)

	if err := s.fileSystem.Put(ctx, folder, fileName, file); err != nil {
		return "", err
	}

	if err := repo.UpdatePlatformTypeLogo(ctx, id, key); err != nil {
		_ = s.fileSystem.Delete(ctx, key)
		return "", err
	}

	if oldKey != "" && oldKey != key {
		if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
			s.log.Error(fmt.Sprintf("[PlatformTypeModule] failed to delete old logo object %q: %v", oldKey, delErr))
		}
	}

	return responses.FileURLBuilder(key), nil
}

// DeleteLogo clears the logo (the UI falls back to the name's first letter)
// and removes the object best-effort. Idempotent.
func (s Service) DeleteLogo(ctx context.Context, id int) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "DeletePlatformTypeLogoService", trace.WithAttributes(attribute.String("service", "DeletePlatformTypeLogo"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	repo := s.platformTypeRepository()

	oldKey, err := repo.GetPlatformTypeLogoKey(ctx, id)
	if err != nil {
		return err
	}
	if oldKey == "" {
		return nil
	}

	if err := repo.UpdatePlatformTypeLogo(ctx, id, ""); err != nil {
		return err
	}

	if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
		s.log.Error(fmt.Sprintf("[PlatformTypeModule] failed to delete logo object %q: %v", oldKey, delErr))
	}
	return nil
}
