package auth_module

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/pkg/imagevalidate"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/auth_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/auth_module/responses"
)

// userSignaturePath is the MinIO/local-storage folder user signature images
// are kept under, partitioned by day so no single folder grows unbounded.
const userSignaturePath = "user/signature"

// userSignaturePath / userAvatarPath are the MinIO/local-storage folders the
// user images are kept under, partitioned by day so no single folder grows
// unbounded.
const userAvatarPath = "user/avatar"

// UpdateProfile replaces the signed-in user's first name, last name and
// phone, then returns the refreshed profile. canIdentity (admins) also
// lets the email, address and national ID in dto through; for everyone else
// those fields of dto are ignored.
func (s Service) UpdateProfile(ctx context.Context, id int, dto *dtos.UpdateProfileDto, canIdentity bool) (*responses.GetProfileResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "UpdateProfileService", trace.WithAttributes(attribute.String("service", "UpdateProfile"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	input := UpdateProfileInput{
		FirstName: strings.TrimSpace(dto.FirstName),
		LastName:  strings.TrimSpace(dto.LastName),
		Phone:     strings.TrimSpace(dto.Phone),
	}
	if canIdentity {
		email := strings.TrimSpace(dto.Email)
		input.Email = &email
		if dto.Address != nil {
			address := strings.TrimSpace(*dto.Address)
			input.Address = &address
		}
		if dto.NationalID != nil {
			nationalID := models.NormalizeNationalID(*dto.NationalID)
			input.NationalID = &nationalID
		}
	}

	if err := s.authRepository().UpdateProfile(ctx, id, input); err != nil {
		return nil, err
	}

	return s.GetProfile(ctx, id)
}

// UploadSignature validates, uploads and attaches a signature image to the
// signed-in user, replacing any previous one.
func (s Service) UploadSignature(ctx context.Context, id int, file *multipart.FileHeader) (string, error) {
	return s.uploadUserImage(ctx, id, file, "signature", userSignaturePath)
}

// UploadAvatar does the same for the profile picture.
func (s Service) UploadAvatar(ctx context.Context, id int, file *multipart.FileHeader) (string, error) {
	return s.uploadUserImage(ctx, id, file, "avatar", userAvatarPath)
}

// DeleteSignature clears the signed-in user's signature (idempotent).
func (s Service) DeleteSignature(ctx context.Context, id int) error {
	return s.deleteUserImage(ctx, id, "signature")
}

// DeleteAvatar clears the signed-in user's profile picture (idempotent).
func (s Service) DeleteAvatar(ctx context.Context, id int) error {
	return s.deleteUserImage(ctx, id, "avatar")
}

// uploadUserImage validates (magic bytes + size), uploads, and stores the
// object key in the user's column (signature or avatar), replacing any
// previous image. Same rollback/cleanup rules as a store logo: on a DB
// failure the new object is removed; on success the old object is removed
// best-effort.
func (s Service) uploadUserImage(ctx context.Context, id int, file *multipart.FileHeader, column string, basePath string) (string, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "UploadUserImageService", trace.WithAttributes(attribute.String("service", "UploadUserImage"), attribute.String("column", column), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	repo := s.authRepository()

	oldKey, err := repo.GetUserImageKey(ctx, id, column)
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

	folder := fmt.Sprintf("%s/%s", basePath, time.Now().Format("2006-01-02"))
	fileName := uuid.New().String() + ext
	key := fmt.Sprintf("%s/%s", folder, fileName)

	if err := s.fileSystem.Put(ctx, folder, fileName, file); err != nil {
		return "", err
	}

	if err := repo.UpdateUserImage(ctx, id, column, key); err != nil {
		// Roll back the upload — best-effort, log-only on failure.
		_ = s.fileSystem.Delete(ctx, key)
		return "", err
	}

	if oldKey != "" && oldKey != key {
		if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
			s.logger.Error(fmt.Sprintf("[AuthModule] failed to delete old %s object %q: %v", column, oldKey, delErr))
		}
	}

	return responses.FileURLBuilder(key), nil
}

// deleteUserImage clears the user's image column, then best-effort removes
// the underlying object. Nothing set is left as-is.
func (s Service) deleteUserImage(ctx context.Context, id int, column string) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "DeleteUserImageService", trace.WithAttributes(attribute.String("service", "DeleteUserImage"), attribute.String("column", column), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	repo := s.authRepository()

	oldKey, err := repo.GetUserImageKey(ctx, id, column)
	if err != nil {
		return err
	}

	if oldKey == "" {
		return nil
	}

	if err := repo.UpdateUserImage(ctx, id, column, ""); err != nil {
		return err
	}

	if delErr := s.fileSystem.Delete(ctx, oldKey); delErr != nil {
		s.logger.Error(fmt.Sprintf("[AuthModule] failed to delete %s object %q: %v", column, oldKey, delErr))
	}

	return nil
}

// ChangePassword replaces the signed-in user's password after checking the
// current one. Existing sessions (JWTs) stay valid until they expire —
// they're stateless and not tied to the password.
func (s Service) ChangePassword(ctx context.Context, id int, dto *dtos.ChangePasswordDto) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "ChangePasswordService", trace.WithAttributes(attribute.String("service", "ChangePassword"), attribute.Int("id", id)))
	defer s.tracer.TraceEnd(childSpan)

	if dto.NewPassword != dto.ConfirmPassword {
		return exception.ErrPasswordConfirmMismatch
	}

	return s.authRepository().ChangePassword(ctx, id, dto.CurrentPassword, dto.NewPassword)
}
