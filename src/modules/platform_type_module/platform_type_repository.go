package platform_type_module

import (
	"context"
	"errors"
	"strings"

	"github.com/getsentry/sentry-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/utils"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// dbFail logs a database error and turns it into the generic query error.
func (r Repository) dbFail(err error) error {
	r.logger.Error(err.Error())
	sentry.CaptureException(err)
	exception.SqlErrorMessage = err.Error()
	return exception.ErrDbQueryStatement
}

// GetAllPlatformTypes lists every platform, inactive ones included — for the
// settings page.
func (r Repository) GetAllPlatformTypes(ctx context.Context) ([]models.PlatformType, error) {
	_, span := r.tracer.TraceStart(ctx, "GetAllPlatformTypesRepository", trace.WithAttributes(attribute.String("repository", "GetAllPlatformTypes")))
	defer r.tracer.TraceEnd(span)

	items := make([]models.PlatformType, 0)
	if err := r.db.Order("sort_order ASC, id ASC").Find(&items).Error; err != nil {
		return nil, r.dbFail(err)
	}
	return items, nil
}

func (r Repository) GetPlatformTypeByID(ctx context.Context, id int) (models.PlatformType, error) {
	_, span := r.tracer.TraceStart(ctx, "GetPlatformTypeByIDRepository", trace.WithAttributes(attribute.String("repository", "GetPlatformTypeByID"), attribute.Int("id", id)))
	defer r.tracer.TraceEnd(span)

	var item models.PlatformType
	if err := r.db.First(&item, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return item, exception.ErrRecordNotFound
		}
		return item, r.dbFail(err)
	}
	return item, nil
}

func (r Repository) CreatePlatformType(ctx context.Context, item models.PlatformType) (models.PlatformType, error) {
	_, span := r.tracer.TraceStart(ctx, "CreatePlatformTypeRepository", trace.WithAttributes(attribute.String("repository", "CreatePlatformType")))
	defer r.tracer.TraceEnd(span)

	var taken int64
	if err := r.db.Model(&models.PlatformType{}).Where("code = ?", item.Code).Count(&taken).Error; err != nil {
		return item, r.dbFail(err)
	}
	if taken > 0 {
		return item, exception.ErrPlatformCodeTaken
	}

	wantActive := item.IsActive

	// GORM swaps a zero-value (false) is_active for the column's `default:true`
	// even when the column is selected, so a platform created inactive is
	// flipped with an explicit single-column Update in the same transaction.
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&item).Error; err != nil {
			return err
		}
		if !wantActive {
			if err := tx.Model(&item).Update("is_active", false).Error; err != nil {
				return err
			}
			item.IsActive = false
		}
		return nil
	})
	if err != nil {
		// Lost a race with another create of the same code.
		if strings.Contains(err.Error(), "SQLSTATE 23505") {
			return item, exception.ErrPlatformCodeTaken
		}
		return item, r.dbFail(err)
	}
	return item, nil
}

// UpdatePlatformType changes name, sort order and active flag only — the code
// and logo have their own rules.
func (r Repository) UpdatePlatformType(ctx context.Context, id int, name string, sortOrder int, isActive bool) (models.PlatformType, error) {
	_, span := r.tracer.TraceStart(ctx, "UpdatePlatformTypeRepository", trace.WithAttributes(attribute.String("repository", "UpdatePlatformType"), attribute.Int("id", id)))
	defer r.tracer.TraceEnd(span)

	item, err := r.GetPlatformTypeByID(ctx, id)
	if err != nil {
		return item, err
	}

	// Select(...) so a false is_active / zero sort_order is written too.
	item.Name = name
	item.SortOrder = sortOrder
	item.IsActive = isActive
	if err := r.db.Model(&item).Select("name", "sort_order", "is_active", "updated_at").Updates(&item).Error; err != nil {
		return item, r.dbFail(err)
	}
	return item, nil
}

// DeletePlatformType removes a platform no bill references. A platform in use
// is refused (the FK is ON DELETE RESTRICT) — deactivate it instead.
func (r Repository) DeletePlatformType(ctx context.Context, id int) error {
	_, span := r.tracer.TraceStart(ctx, "DeletePlatformTypeRepository", trace.WithAttributes(attribute.String("repository", "DeletePlatformType"), attribute.Int("id", id)))
	defer r.tracer.TraceEnd(span)

	if _, err := r.GetPlatformTypeByID(ctx, id); err != nil {
		return err
	}

	var used int64
	if err := r.db.Table("tbl_bills").Where("platform_type_id = ?", id).Count(&used).Error; err != nil {
		return r.dbFail(err)
	}
	if used > 0 {
		return exception.ErrPlatformInUse
	}

	if err := r.db.Delete(&models.PlatformType{}, id).Error; err != nil {
		if strings.Contains(err.Error(), "SQLSTATE 23503") {
			return exception.ErrPlatformInUse
		}
		return r.dbFail(err)
	}
	return nil
}

func (r Repository) GetPlatformTypeLogoKey(ctx context.Context, id int) (string, error) {
	item, err := r.GetPlatformTypeByID(ctx, id)
	if err != nil {
		return "", err
	}
	return item.Logo, nil
}

func (r Repository) UpdatePlatformTypeLogo(ctx context.Context, id int, key string) error {
	_, span := r.tracer.TraceStart(ctx, "UpdatePlatformTypeLogoRepository", trace.WithAttributes(attribute.String("repository", "UpdatePlatformTypeLogo"), attribute.Int("id", id)))
	defer r.tracer.TraceEnd(span)

	if err := r.db.Model(&models.PlatformType{}).Where("id = ?", id).Update("logo", key).Error; err != nil {
		return r.dbFail(err)
	}
	return nil
}

func (r Repository) GetActivePlatformTypes(ctx context.Context) ([]models.PlatformType, error) {
	var (
		_, childSpan  = r.tracer.TraceStart(ctx, "GetActivePlatformTypesRepository", trace.WithAttributes(attribute.String("repository", "GetActivePlatformTypes")))
		platformTypes = make([]models.PlatformType, 0)
		err           error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Where("is_active = ?", true).Order("sort_order ASC, id ASC").Find(&platformTypes).Error; err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			err = e.(error)
			r.logger.Error(err.Error())
			sentry.CaptureException(err)
			exception.SqlErrorMessage = err.Error()
			err = exception.ErrDbQueryStatement
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return platformTypes, nil
}
