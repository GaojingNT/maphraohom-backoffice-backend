package customer_module

import (
	"context"
	"time"

	"github.com/getsentry/sentry-go"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/utils"
	"maphraohom.app/maphraohom-backoffice/pkg/database/paginator"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

func (r Repository) GetCustomerPaginate(ctx context.Context, pagination *paginator.Pagination) (*paginator.Pagination, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetCustomerPaginateRepository", trace.WithAttributes(attribute.String("repository", "GetCustomerPaginate")))
		customers    = make([]models.Customer, 0)
		err          error
	)

	searchAttribute, _ := pagination.GetStringAttribute("search")
	searchByAttribute, _ := pagination.GetStringAttribute("search_by")
	ownerAttribute, _ := pagination.GetIntAttribute("owner_id")

	tx := r.db
	// owner_id: data scope (customer:view:own) — only customers this user
	// created.
	if ownerAttribute != 0 {
		tx = tx.Where("created_by = ?", ownerAttribute)
	}
	// exclude_suppliers: the admin list shows suppliers in their own zone.
	if exclude, _ := pagination.Attributes["exclude_suppliers"].(bool); exclude {
		tx = tx.Where("NOT is_supplier")
	}
	// Search before Paginate, so totalRows/totalPages count the matches,
	// not every customer.
	tx = tx.Scopes(models.SearchingScope(models.CustomerSearchable(), searchAttribute, searchByAttribute))

	utils.Block{
		Try: func() {
			if err = tx.
				Scopes(paginator.Paginate(customers, pagination, tx)).
				Find(&customers).Error; err != nil {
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

	pagination.Data = customers

	r.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return pagination, nil
}

// GetCustomerByID loads a customer within owner's scope (nil = any); one
// outside it is ErrRecordNotFound.
func (r Repository) GetCustomerByID(ctx context.Context, id int, owner *int) (models.Customer, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetCustomerByIDRepository", trace.WithAttributes(attribute.String("repository", "GetCustomerByID"), attribute.Int64("id", int64(id))))
		customer     models.Customer
		err          error
	)

	utils.Block{
		Try: func() {
			if err = scopeOwner(r.db, owner).First(&customer, id).Error; err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			if err == gorm.ErrRecordNotFound {
				err = exception.ErrRecordNotFound
			} else {
				err = e.(error)
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	if err != nil {
		return customer, err
	}

	return customer, nil
}

func (r Repository) GetCustomerAddresses(ctx context.Context, customerID int) ([]models.CustomerAddress, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetCustomerAddressesRepository", trace.WithAttributes(attribute.String("repository", "GetCustomerAddresses"), attribute.Int("customerId", customerID)))
		addresses    = make([]models.CustomerAddress, 0)
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.
				Where("customer_id = ?", customerID).
				Order("is_default DESC, id DESC").
				Find(&addresses).Error; err != nil {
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

	return addresses, nil
}

func (r Repository) GetCustomerPhones(ctx context.Context, customerID int) ([]models.CustomerPhone, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetCustomerPhonesRepository", trace.WithAttributes(attribute.String("repository", "GetCustomerPhones"), attribute.Int("customerId", customerID)))
		phones       = make([]models.CustomerPhone, 0)
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.
				Where("customer_id = ?", customerID).
				Order("is_default DESC, id DESC").
				Find(&phones).Error; err != nil {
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

	return phones, nil
}

func (r Repository) CreateCustomer(ctx context.Context, name string, createdBy *int) (models.Customer, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CreateCustomerRepository", trace.WithAttributes(attribute.String("repository", "CreateCustomer")))
		customer     = models.Customer{Name: name, CreatedBy: createdBy}

		err error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Create(&customer).Error; err != nil {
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
		return customer, err
	}

	return customer, nil
}

// CreateCustomerAddress adds a new address for a customer. When isDefault is
// true, every other address of this customer is demoted first so at most
// one stays default.
func (r Repository) CreateCustomerAddress(ctx context.Context, customerID int, address string, isDefault bool) (models.CustomerAddress, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CreateCustomerAddressRepository", trace.WithAttributes(attribute.String("repository", "CreateCustomerAddress"), attribute.Int("customerId", customerID)))
		record       models.CustomerAddress
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				if txErr := tx.First(&models.Customer{}, customerID).Error; txErr != nil {
					return txErr
				}

				if isDefault {
					if txErr := tx.Model(&models.CustomerAddress{}).
						Where("customer_id = ?", customerID).
						Update("is_default", false).Error; txErr != nil {
						return txErr
					}
				}

				record = models.CustomerAddress{
					CustomerID: customerID,
					Address:    address,
					IsDefault:  isDefault,
				}
				return tx.Create(&record).Error
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			if err == gorm.ErrRecordNotFound {
				err = exception.ErrRecordNotFound
			} else {
				err = e.(error)
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	if err != nil {
		return record, err
	}

	return record, nil
}

// CreateCustomerPhone adds a new phone number for a customer. When isDefault
// is true, every other phone of this customer is demoted first so at most
// one stays default.
func (r Repository) CreateCustomerPhone(ctx context.Context, customerID int, phone string, isDefault bool) (models.CustomerPhone, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CreateCustomerPhoneRepository", trace.WithAttributes(attribute.String("repository", "CreateCustomerPhone"), attribute.Int("customerId", customerID)))
		record       models.CustomerPhone
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				if txErr := tx.First(&models.Customer{}, customerID).Error; txErr != nil {
					return txErr
				}

				if isDefault {
					if txErr := tx.Model(&models.CustomerPhone{}).
						Where("customer_id = ?", customerID).
						Update("is_default", false).Error; txErr != nil {
						return txErr
					}
				}

				record = models.CustomerPhone{
					CustomerID: customerID,
					Phone:      phone,
					IsDefault:  isDefault,
				}
				return tx.Create(&record).Error
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			if err == gorm.ErrRecordNotFound {
				err = exception.ErrRecordNotFound
			} else {
				err = e.(error)
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	if err != nil {
		return record, err
	}

	return record, nil
}

// scopeOwner narrows a customers query to owner's customers (nil = all).
func scopeOwner(db *gorm.DB, owner *int) *gorm.DB {
	if owner != nil {
		return db.Where("created_by = ?", *owner)
	}
	return db
}

// CustomerVisible returns ErrRecordNotFound unless a customer with this id
// exists within owner's scope (nil = any).
func (r Repository) CustomerVisible(ctx context.Context, id int, owner *int) error {
	var count int64
	if err := scopeOwner(r.db, owner).Model(&models.Customer{}).Where("id = ?", id).Count(&count).Error; err != nil {
		r.logger.Error(err.Error())
		exception.SqlErrorMessage = err.Error()
		return exception.ErrDbQueryStatement
	}
	if count == 0 {
		return exception.ErrRecordNotFound
	}
	return nil
}

// GetCustomerShipAddresses: most recent first, at most 20.
func (r Repository) GetCustomerShipAddresses(ctx context.Context, customerID int) ([]models.CustomerShipAddress, error) {
	rows := make([]models.CustomerShipAddress, 0)
	if err := r.db.WithContext(ctx).Where("customer_id = ?", customerID).Order("last_used_at DESC, id DESC").Limit(20).Find(&rows).Error; err != nil {
		r.logger.Error(err.Error())
		return nil, exception.ErrDbQueryStatement
	}
	return rows, nil
}

// CreateCustomerShipAddress saves a ship-to address (or marks an existing
// one as just used) and returns the row.
func (r Repository) CreateCustomerShipAddress(ctx context.Context, customerID int, address string) (*models.CustomerShipAddress, error) {
	now := time.Now()
	db := r.db.WithContext(ctx)
	if err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "customer_id"}, {Name: "address"}},
		DoUpdates: clause.Assignments(map[string]any{"last_used_at": now, "updated_at": now}),
	}).Create(&models.CustomerShipAddress{CustomerID: customerID, Address: address, LastUsedAt: now}).Error; err != nil {
		r.logger.Error(err.Error())
		return nil, exception.ErrDbQueryStatement
	}
	row := models.CustomerShipAddress{}
	if err := db.Where("customer_id = ? AND address = ?", customerID, address).First(&row).Error; err != nil {
		r.logger.Error(err.Error())
		return nil, exception.ErrDbQueryStatement
	}
	return &row, nil
}

// DeleteCustomerShipAddress removes one saved ship-to address from the
// customer's list. Bills keep their own copy of the address.
func (r Repository) DeleteCustomerShipAddress(ctx context.Context, customerID, id int) error {
	res := r.db.WithContext(ctx).Where("id = ? AND customer_id = ?", id, customerID).Delete(&models.CustomerShipAddress{})
	if res.Error != nil {
		r.logger.Error(res.Error.Error())
		return exception.ErrDbQueryStatement
	}
	if res.RowsAffected == 0 {
		return exception.ErrRecordNotFound
	}
	return nil
}
