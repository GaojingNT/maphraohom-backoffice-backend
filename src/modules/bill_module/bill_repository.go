package bill_module

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/shopspring/decimal"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/internal/utils"
	"maphraohom.app/maphraohom-backoffice/pkg/database/paginator"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// CreateBillItemInput is one already-priced, already-validated line item —
// Unit and Subtotal are resolved by the service before the repository ever
// sees them.
//
// ProductID 0 means a typed-in payment-bill item whose product doesn't
// exist yet: the repository creates it (or picks up one created
// concurrently) from NewProductName/Unit inside the bill's transaction.
//
// RememberUnit makes Unit the product's new default unit (payment-only
// products, when billed in a different unit than their current one).
type CreateBillItemInput struct {
	ProductID      int
	NewProductName string
	Unit           string
	RememberUnit   bool
	// ReportGroup is the product's report group (snapshotted onto the
	// item); ignored for a new typed-in product, which is always "other".
	ReportGroup string
	// LitersPerUnit is the product's litres per unit (nil if none),
	// snapshotted onto the item.
	LitersPerUnit *decimal.Decimal
	Quantity      decimal.Decimal
	Price         decimal.Decimal
	Subtotal      decimal.Decimal
}

// CreateBillInput carries the already-validated, already-priced fields the
// service resolved from the request. Total is computed by the service (not
// re-derived here) so create and update share one formula. Book/receipt
// numbers and customer linkage are resolved inside the repository
// transaction so they stay consistent under concurrent writes.
type CreateBillInput struct {
	Type            string
	StoreID         int
	CustomerID      *int
	CustomerName    string
	CustomerAddress string
	CustomerPhone   string
	CustomerExtras  CustomerExtras
	Party           PartyInput
	Discount        decimal.Decimal
	ShippingFee     decimal.Decimal
	Total           decimal.Decimal
	Items           []CreateBillItemInput
	PlatformTypeID  *int
	Note            string
	// Fulfillment fields, already validated/decided by the service.
	FulfillmentType       *string
	FulfillmentSupplierID *int
	SettlesSupplierPeriod *string
	// CreatedAt back-/post-dates the bill when set — nil means "now" (the
	// database column's own default). Never affects book/receipt numbering,
	// which is scoped by the real server clock's calendar year regardless.
	CreatedAt *time.Time
	// CreatedBy is the id of the logged-in user issuing the bill.
	CreatedBy *int
	// CustomerOwner limits which existing customers the bill may link to
	// (nil = any); new customers are created with CreatedBy as owner.
	CustomerOwner *int
	// Approved: issued by someone allowed to approve bills — it takes its
	// book/receipt number now. Otherwise it waits (pending, 0/0) and gets
	// a "submitted" history entry.
	Approved bool
	// ShipDate is the delivery day of an approved receipt bill (nil = not
	// tracked: a payment bill or one still waiting for approval).
	ShipDate *time.Time
}

// UpdateBillInput carries the already-validated fields for replacing a
// bill's editable fields and its full set of line items (existing items are
// deleted and recreated, not diffed). Book/receipt numbers and the slip are
// never touched.
type UpdateBillInput struct {
	Type            string
	StoreID         int
	CustomerID      *int
	CustomerName    string
	CustomerAddress string
	CustomerPhone   string
	CustomerExtras  CustomerExtras
	Party           PartyInput
	Discount        decimal.Decimal
	ShippingFee     decimal.Decimal
	Total           decimal.Decimal
	Items           []CreateBillItemInput
	PlatformTypeID  *int
	Note            string
	// Fulfillment fields, already validated/decided by the service.
	FulfillmentType       *string
	FulfillmentSupplierID *int
	SettlesSupplierPeriod *string
	// Owner limits the update to bills this user created (nil = any bill).
	Owner *int
	// UpdatedBy is the logged-in user editing the bill.
	UpdatedBy *int
	// CustomerOwner — see CreateBillInput.
	CustomerOwner *int
	// AgentEdit: the editor may not approve bills, so the bill must still
	// be pending or returned (else ErrBillLocked); a returned bill goes
	// back to pending with a "resubmitted" history entry.
	AgentEdit bool
}

// billListFilters narrows GetBillPaginate beyond the generic search/period
// scopes — every field is optional (zero value = no filter on it).
type billListFilters struct {
	Type    string
	StoreID int
	From    time.Time
	To      time.Time
}

func (r Repository) GetBillPaginate(ctx context.Context, pagination *paginator.Pagination) (*paginator.Pagination, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetBillPaginateRepository", trace.WithAttributes(attribute.String("repository", "GetBillPaginate")))
		bills        = make([]models.Bill, 0)
		err          error
	)

	// Get attributes
	searchAttribute, _ := pagination.GetStringAttribute("search")
	searchByAttribute, _ := pagination.GetStringAttribute("search_by")
	typeAttribute, _ := pagination.GetStringAttribute("type")
	storeIDAttribute, _ := pagination.GetIntAttribute("store_id")
	fromAttribute, _ := pagination.GetStringAttribute("from")
	toAttribute, _ := pagination.GetStringAttribute("to")
	platformAttribute, _ := pagination.GetStringAttribute("platform_type_id")
	ownerAttribute, _ := pagination.GetIntAttribute("owner_id")
	createdByAttribute, _ := pagination.GetIntAttribute("created_by")
	deletedAttribute, _ := pagination.GetStringAttribute("deleted")
	fulfillmentAttribute, _ := pagination.GetStringAttribute("fulfillment")
	approvalAttribute, _ := pagination.GetStringAttribute("approval_status")

	// Set tracing attributes
	r.tracer.SetAttributes(childSpan, attribute.String("search", searchAttribute))
	r.tracer.SetAttributes(childSpan, attribute.String("search_by", searchByAttribute))
	r.tracer.SetAttributes(childSpan, attribute.String("type", typeAttribute))

	tx := r.db
	// "only" lists cancelled (soft-deleted) bills instead of live ones —
	// the controller only passes it to users with bill:view_deleted.
	if deletedAttribute == DeletedFilterOnly {
		tx = tx.Unscoped().Where("deleted_at IS NOT NULL")
	}
	// owner_id: data scope (bill:view:own) — only bills this user created.
	if ownerAttribute != 0 {
		tx = tx.Where("created_by = ?", ownerAttribute)
	}
	// created_by: the admin's "issued by" filter.
	if createdByAttribute != 0 {
		tx = tx.Where("created_by = ?", createdByAttribute)
	}
	// fulfillment: stock | supplier | none (not set) — admins only (the
	// controller drops it for anyone else).
	switch fulfillmentAttribute {
	case models.FulfillmentStock, models.FulfillmentSupplier:
		tx = tx.Where("fulfillment_type = ?", fulfillmentAttribute)
	case FulfillmentFilterNone:
		// Only receipt bills have a channel; payment bills never do.
		tx = tx.Where("fulfillment_type IS NULL AND type = ?", models.BillTypeReceipt)
	}
	// approval_status: pending | returned | rejected | approved (validated
	// by the controller).
	if approvalAttribute != "" {
		tx = tx.Where("approval_status = ?", approvalAttribute)
	}
	if typeAttribute != "" {
		tx = tx.Where("type = ?", typeAttribute)
	}
	if storeIDAttribute != 0 {
		tx = tx.Where("store_id = ?", storeIDAttribute)
	}
	// "none" = bills without a platform; otherwise a platform id (already
	// validated by the controller).
	if platformAttribute == PlatformFilterNone {
		tx = tx.Where("platform_type_id IS NULL")
	} else if platformAttribute != "" {
		tx = tx.Where("platform_type_id = ?", platformAttribute)
	}
	if from, err := time.ParseInLocation("2006-01-02", fromAttribute, time.Local); err == nil {
		tx = tx.Where("created_at >= ?", from)
	}
	if to, err := time.ParseInLocation("2006-01-02", toAttribute, time.Local); err == nil {
		tx = tx.Where("created_at < ?", to.AddDate(0, 0, 1))
	}

	utils.Block{
		Try: func() {
			// Execute query
			if err = tx.
				Preload("Items").
				Preload("Store").
				Preload("PlatformType").
				Preload("Creator", selectUserName).
				Preload("Deleter", selectUserName).
				Preload("FulfillmentSupplier", selectCustomerName).
				Scopes(models.SearchingScope(models.BillSearchable(), searchAttribute, searchByAttribute)).
				Scopes(paginator.Paginate(bills, pagination, tx)).
				Find(&bills).Error; err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			err = e.(error)
			// Logging
			r.logger.Error(err.Error())
			sentry.CaptureException(err)
			exception.SqlErrorMessage = err.Error()
			err = exception.ErrDbQueryStatement
		},
		Finally: nil,
	}.Do()

	// Set data
	pagination.Data = bills

	r.tracer.TraceEnd(childSpan)

	// Check error
	if err != nil {
		return nil, err
	}

	return pagination, nil
}

// GetBillByID loads one bill. owner limits it to bills that user created
// (nil = any); includeDeleted also finds cancelled bills. A bill outside
// the scope is ErrRecordNotFound, same as a missing one.
func (r Repository) GetBillByID(ctx context.Context, id int, owner *int, includeDeleted bool) (models.Bill, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetBillByIDRepository", trace.WithAttributes(attribute.String("repository", "GetBillByID"), attribute.Int64("id", int64(id))))
		bill         models.Bill
		err          error
	)

	utils.Block{
		Try: func() {
			// Execute query
			if err = preloadBillDetail(scopeBills(r.db, owner, includeDeleted)).First(&bill, id).Error; err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			if err == gorm.ErrRecordNotFound {
				err = exception.ErrRecordNotFound
			} else {
				err = e.(error)
				// Logging
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	// Check error
	if err != nil {
		return bill, err
	}

	return bill, nil
}

// GetProductsByID returns every requested product that exists and hasn't
// been soft-deleted, keyed by id — a missing key in the result means the
// caller should treat that id as invalid.
func (r Repository) GetProductsByID(ctx context.Context, ids []int) (map[int]models.Product, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetProductsByIDRepository", trace.WithAttributes(attribute.String("repository", "GetProductsByID")))
		products     = make([]models.Product, 0, len(ids))
		err          error
	)

	if len(ids) == 0 {
		r.tracer.TraceEnd(childSpan)
		return map[int]models.Product{}, nil
	}

	utils.Block{
		Try: func() {
			if err = r.db.Where("id IN ?", ids).Find(&products).Error; err != nil {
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

	byID := make(map[int]models.Product, len(products))
	for _, p := range products {
		byID[p.ID] = p
	}
	return byID, nil
}

// GetProductsByName returns the (non-deleted) products whose name matches
// one of names, case-insensitively, keyed by the lower-cased name. names must
// already be normalized (models.NormalizeProductName).
func (r Repository) GetProductsByName(ctx context.Context, names []string) (map[string]models.Product, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "GetProductsByNameRepository", trace.WithAttributes(attribute.String("repository", "GetProductsByName")))
		products     = make([]models.Product, 0, len(names))
		err          error
	)

	lowered := make([]string, 0, len(names))
	for _, name := range names {
		lowered = append(lowered, strings.ToLower(name))
	}

	utils.Block{
		Try: func() {
			if err = r.db.Where("lower(name) IN ?", lowered).Order("id").Find(&products).Error; err != nil {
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

	byName := make(map[string]models.Product, len(products))
	for _, p := range products {
		// Oldest wins if two ever share a name.
		if _, taken := byName[strings.ToLower(p.Name)]; !taken {
			byName[strings.ToLower(p.Name)] = p
		}
	}
	return byName, nil
}

// resolveItemProductID returns the item's product id, creating the product
// first for a typed-in payment-bill item (ProductID 0). A transaction-scoped
// advisory lock on the name serializes concurrent bills typing the same new
// name, and the lookup is repeated under it, so they end up sharing one
// product instead of creating two. A payment-only product's default unit
// follows the unit it was last billed in.
func resolveItemProductID(tx *gorm.DB, item CreateBillItemInput) (int, string, *decimal.Decimal, error) {
	if item.ProductID != 0 {
		if item.RememberUnit {
			if err := rememberProductUnit(tx, item.ProductID, item.Unit); err != nil {
				return 0, "", nil, err
			}
		}
		return item.ProductID, reportGroupOrOther(item.ReportGroup), item.LitersPerUnit, nil
	}

	key := strings.ToLower(item.NewProductName)
	if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "product:"+key).Error; err != nil {
		return 0, "", nil, err
	}

	var existing models.Product
	err := tx.Where("lower(name) = ?", key).Order("id").First(&existing).Error
	if err == nil {
		// Created by a concurrent bill since the service looked it up.
		if existing.Unit != item.Unit {
			if err := rememberProductUnit(tx, existing.ID, item.Unit); err != nil {
				return 0, "", nil, err
			}
		}
		return existing.ID, reportGroupOrOther(existing.ReportGroup), existing.LitersPerUnit, nil
	}
	if err != gorm.ErrRecordNotFound {
		return 0, "", nil, err
	}

	// Typed-in products only come from payment bills — never counted
	// toward an agent's target.
	product := models.Product{
		Name:        item.NewProductName,
		Unit:        item.Unit,
		BillScope:   models.ProductScopePayment,
		ReportGroup: models.ReportGroupOther,
	}
	if err := tx.Create(&product).Error; err != nil {
		return 0, "", nil, err
	}
	return product.ID, product.ReportGroup, nil, nil
}

// reportGroupOrOther falls back to "other" for a product that hasn't been
// classified (only possible before the startup backfill has run).
func reportGroupOrOther(group string) string {
	if group == "" {
		return models.ReportGroupOther
	}
	return group
}

// rememberProductUnit sets a payment-only product's default unit. Catalog
// ("all") products are never touched — receipt bills bill in their unit.
func rememberProductUnit(tx *gorm.DB, productID int, unit string) error {
	return tx.Model(&models.Product{}).
		Where("id = ? AND bill_scope = ?", productID, models.ProductScopePayment).
		Update("unit", unit).Error
}

// CustomerExists reports whether a (non-deleted) customer with this id
// exists.
// PlatformTypeExists reports whether a platform with this id exists.
// Inactive platforms count: a bill already tagged with one can still be
// saved unchanged.
func (r Repository) PlatformTypeExists(ctx context.Context, id int) (bool, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "PlatformTypeExistsRepository", trace.WithAttributes(attribute.String("repository", "PlatformTypeExists"), attribute.Int("id", id)))
		count        int64
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Model(&models.PlatformType{}).Where("id = ?", id).Count(&count).Error; err != nil {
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
		return false, err
	}

	return count > 0, nil
}

func (r Repository) CustomerExists(ctx context.Context, id int, owner *int) (bool, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CustomerExistsRepository", trace.WithAttributes(attribute.String("repository", "CustomerExists"), attribute.Int("id", id)))
		count        int64
		err          error
	)

	utils.Block{
		Try: func() {
			if err = scopeCustomers(r.db, owner).Model(&models.Customer{}).Where("id = ?", id).Count(&count).Error; err != nil {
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
		return false, err
	}

	return count > 0, nil
}

// nextBillNumbers atomically advances tbl_bill_sequences for (storeID, type)
// and returns the book/receipt numbers the new bill should use. Must run
// inside the same transaction as the bill insert. The CASE expressions here
// must stay in sync with the pure nextBookReceipt function in calc.go (kept
// there purely so the rule has a unit test — this SQL is what actually runs,
// since only a single atomically-locked UPDATE is safe under concurrent
// requests: the row lock Postgres takes for the UPDATE serializes concurrent
// callers for the same (store, type), so no separate advisory lock is
// needed).
func nextBillNumbers(tx *gorm.DB, storeID int, billType string) (bookNo int, receiptNo int, err error) {
	row := tx.Raw(`
		UPDATE tbl_bill_sequences
		SET
			last_book_no = CASE
				WHEN last_book_no = 0 OR EXTRACT(YEAR FROM updated_at) <> EXTRACT(YEAR FROM now()) THEN 1
				WHEN last_receipt_no >= ? THEN last_book_no + 1
				ELSE last_book_no
			END,
			last_receipt_no = CASE
				WHEN last_book_no = 0 OR EXTRACT(YEAR FROM updated_at) <> EXTRACT(YEAR FROM now()) THEN 1
				WHEN last_receipt_no >= ? THEN 1
				ELSE last_receipt_no + 1
			END,
			updated_at = now()
		WHERE store_id = ? AND type = ?
		RETURNING last_book_no, last_receipt_no
	`, MaxReceiptNoPerBook, MaxReceiptNoPerBook, storeID, billType).Row()

	if scanErr := row.Scan(&bookNo, &receiptNo); scanErr != nil {
		if scanErr == sql.ErrNoRows {
			return 0, 0, exception.ErrBillSequenceMissing
		}
		return 0, 0, scanErr
	}

	return bookNo, receiptNo, nil
}

// numberYear is the calendar year nextBillNumbers numbers in — the same
// now() (fixed for the whole transaction) its yearly reset compares with.
func numberYear(tx *gorm.DB) (int, error) {
	var year int
	err := tx.Raw(`SELECT EXTRACT(YEAR FROM now())::int`).Row().Scan(&year)
	return year, err
}

// preloadBillDetail loads everything responses.BillDetailResponse.Make
// reads: the store, each item's product, the slips (in attach order), and
// the creator's name — only id/first_name/last_name, so email, password
// hash and signature never leave the users table.
func preloadBillDetail(db *gorm.DB) *gorm.DB {
	return db.
		Preload("Store").
		Preload("PlatformType").
		Preload("Items.Product").
		Preload("Slips", func(db *gorm.DB) *gorm.DB {
			return db.Order("id")
		}).
		Preload("FulfillmentSupplier", selectCustomerName).
		Preload("Customer", selectCustomerImage).
		Preload("Creator", selectCreatorForReceipt).
		Preload("Creator.Role", func(db *gorm.DB) *gorm.DB { return db.Select("id", "name") }).
		Preload("Creator.CreatedByUser", selectSignerUser).
		Preload("Deleter", selectUserName).
		Preload("Approver", selectUserName).
		Preload("ApprovalEvents", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Preload("ApprovalEvents.Actor", selectUserName).
		Preload("DeliveryEvents", func(db *gorm.DB) *gorm.DB { return db.Order("id") }).
		Preload("DeliveryEvents.Actor", selectUserName)
}

// selectCreatorForReceipt loads what the receipt footer needs from the
// bill's issuer: their name, signature, role (to tell an agent) and who
// created them (the authorised signatory). Only the response builder
// decides what leaves the API — the signature never goes into createdBy.
func selectCreatorForReceipt(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "first_name", "last_name", "signature", "role_id", "created_by")
}

// selectCustomerName is a customer's id, name and shop/branch (unscoped — a bill keeps
// showing its supplier after that customer is removed).
func selectCustomerName(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "name", "shop_branch")
}

// selectCustomerImage is the linked customer's photo key (unscoped, like
// selectCustomerName).
func selectCustomerImage(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "image")
}

// selectSignerUser is a signatory's name and signature only.
func selectSignerUser(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "first_name", "last_name", "signature")
}

// selectUserName preloads a user's id and name only (no email, password
// hash or signature). Unscoped: a bill keeps showing who issued/cancelled
// it after that user is removed.
func selectUserName(db *gorm.DB) *gorm.DB {
	return db.Unscoped().Select("id", "first_name", "last_name")
}

// scopeBills narrows a bills query to owner's bills (nil = all) and, with
// includeDeleted, also matches cancelled bills.
func scopeBills(db *gorm.DB, owner *int, includeDeleted bool) *gorm.DB {
	if includeDeleted {
		db = db.Unscoped()
	}
	if owner != nil {
		db = db.Where("created_by = ?", *owner)
	}
	return db
}

// BillVisible returns ErrRecordNotFound unless a live bill with this id
// exists within owner's scope (nil = any).
func (r Repository) BillVisible(ctx context.Context, id int, owner *int) error {
	var count int64
	if err := scopeBills(r.db, owner, false).Model(&models.Bill{}).Where("id = ?", id).Count(&count).Error; err != nil {
		r.logger.Error(err.Error())
		exception.SqlErrorMessage = err.Error()
		return exception.ErrDbQueryStatement
	}
	if count == 0 {
		return exception.ErrRecordNotFound
	}
	return nil
}

// newBill builds the row CreateBill inserts. EditedAt and SlipUploadedAt
// start nil: a new bill has never been edited and has no slip yet.
func newBill(input CreateBillInput, bookNo int, receiptNo int, customerID int) models.Bill {
	bill := models.Bill{
		StoreID:               input.StoreID,
		Type:                  input.Type,
		CustomerID:            &customerID,
		BookNo:                bookNo,
		ReceiptNo:             receiptNo,
		CustomerName:          input.CustomerName,
		CustomerAddress:       input.CustomerAddress,
		CustomerPhone:         input.CustomerPhone,
		CustomerShopBranch:    input.CustomerExtras.ShopBranch,
		CustomerPhone2:        input.CustomerExtras.Phone2,
		CustomerNote:          input.CustomerExtras.Note,
		CustomerCompanyName:   input.Party.CompanyName,
		CustomerTaxID:         input.Party.TaxID,
		ShipAddress:           input.Party.ShipAddress,
		Discount:              input.Discount,
		ShippingFee:           input.ShippingFee,
		Total:                 input.Total,
		PlatformTypeID:        input.PlatformTypeID,
		FulfillmentType:       input.FulfillmentType,
		FulfillmentSupplierID: input.FulfillmentSupplierID,
		SettlesSupplierPeriod: input.SettlesSupplierPeriod,
		Note:                  input.Note,
		Slip:                  nil,
		CreatedBy:             input.CreatedBy,
		ApprovalStatus:        models.BillApprovalPending,
	}
	if input.Approved {
		now := time.Now()
		bill.ApprovalStatus = models.BillApprovalApproved
		bill.ApprovedAt = &now
		bill.ApprovedBy = input.CreatedBy
		if input.ShipDate != nil {
			waiting := models.DeliveryWaiting
			bill.DeliveryStatus = &waiting
			bill.ShipDate = input.ShipDate
		}
	}
	// A caller-supplied CreatedAt back-/post-dates the bill — GORM only
	// auto-fills CreatedAt when it's still the zero value, so setting it
	// here before Create is enough to override the column's
	// CURRENT_TIMESTAMP default.
	if input.CreatedAt != nil {
		bill.CreatedAt = *input.CreatedAt
	}
	return bill
}

// applyBillUpdate copies an edit onto the loaded bill and stamps EditedAt.
// Slip and SlipUploadedAt are left as loaded — an edit is not a slip change.
func applyBillUpdate(bill *models.Bill, input UpdateBillInput, customerID int, now time.Time) {
	bill.CustomerID = &customerID
	bill.CustomerName = input.CustomerName
	bill.CustomerAddress = input.CustomerAddress
	bill.CustomerPhone = input.CustomerPhone
	bill.CustomerShopBranch = input.CustomerExtras.ShopBranch
	bill.CustomerPhone2 = input.CustomerExtras.Phone2
	bill.CustomerNote = input.CustomerExtras.Note
	bill.CustomerCompanyName = input.Party.CompanyName
	bill.CustomerTaxID = input.Party.TaxID
	bill.ShipAddress = input.Party.ShipAddress
	bill.Discount = input.Discount
	bill.ShippingFee = input.ShippingFee
	bill.Total = input.Total
	bill.PlatformTypeID = input.PlatformTypeID
	bill.FulfillmentType = input.FulfillmentType
	bill.FulfillmentSupplierID = input.FulfillmentSupplierID
	bill.SettlesSupplierPeriod = input.SettlesSupplierPeriod
	bill.Note = input.Note
	bill.EditedAt = &now
	bill.UpdatedBy = input.UpdatedBy
}

// billSlipMirror is what tbl_bills.slip/slip_uploaded_at hold for a bill
// with these slips (in id order): the first slip's key and the most recent
// attach time, or nil/nil when there are none.
func billSlipMirror(slips []models.BillSlip) (*string, *time.Time) {
	if len(slips) == 0 {
		return nil, nil
	}
	key := slips[0].ObjectKey
	latest := slips[0].CreatedAt
	for _, slip := range slips[1:] {
		if slip.CreatedAt.After(latest) {
			latest = slip.CreatedAt
		}
	}
	return &key, &latest
}

// syncBillSlipMirror re-derives tbl_bills.slip/slip_uploaded_at from the
// bill's current tbl_bill_slips rows — run in the same transaction as every
// slip change. edited_at is not touched: a slip change is not an edit of
// the bill.
func syncBillSlipMirror(tx *gorm.DB, billID int) error {
	var slips []models.BillSlip
	if err := tx.Where("bill_id = ?", billID).Order("id").Find(&slips).Error; err != nil {
		return err
	}
	key, uploadedAt := billSlipMirror(slips)
	return tx.Model(&models.Bill{}).Where("id = ?", billID).Updates(map[string]any{
		"slip":             key,
		"slip_uploaded_at": uploadedAt,
	}).Error
}

// lockBill takes a row lock on a (non-deleted) bill for the rest of the
// transaction, so concurrent slip uploads to the same bill are serialized
// and can't push it past models.MaxSlipsPerBill together.
func lockBill(tx *gorm.DB, billID int) error {
	var bill models.Bill
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&bill, billID).Error
	if err == gorm.ErrRecordNotFound {
		return exception.ErrRecordNotFound
	}
	return err
}

func (r Repository) CreateBill(ctx context.Context, input CreateBillInput) (models.Bill, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CreateBillRepository", trace.WithAttributes(attribute.String("repository", "CreateBill")))
		bill         models.Bill
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				// A bill waiting for approval takes no number yet (0/0).
				bookNo, receiptNo := 0, 0
				var year *int
				if input.Approved {
					var txErr error
					if bookNo, receiptNo, txErr = nextBillNumbers(tx, input.StoreID, input.Type); txErr != nil {
						return txErr
					}
					y, txErr := numberYear(tx)
					if txErr != nil {
						return txErr
					}
					year = &y
				}

				customerID, txErr := r.resolveCustomerID(tx, input.CustomerID, input.CustomerName, input.CustomerAddress, input.CustomerPhone, input.CustomerOwner, input.CreatedBy)
				if txErr != nil {
					return txErr
				}
				if txErr = saveCustomerExtras(tx, customerID, input.CustomerExtras); txErr != nil {
					return txErr
				}
				if txErr = saveCustomerParty(tx, customerID, input.Party, time.Now()); txErr != nil {
					return txErr
				}

				billItems := make([]models.BillItem, 0, len(input.Items))
				for _, item := range input.Items {
					productID, reportGroup, liters, txErr := resolveItemProductID(tx, item)
					if txErr != nil {
						return txErr
					}
					billItems = append(billItems, models.BillItem{
						ProductID:     productID,
						Unit:          item.Unit,
						Quantity:      item.Quantity,
						Price:         item.Price,
						Subtotal:      item.Subtotal,
						ReportGroup:   reportGroup,
						LitersPerUnit: liters,
					})
				}

				bill = newBill(input, bookNo, receiptNo, customerID)
				bill.NumberYear = year

				if txErr := tx.Create(&bill).Error; txErr != nil {
					return txErr
				}
				if !input.Approved {
					if txErr := addApprovalEvent(tx, bill.ID, models.BillEventSubmitted, "", input.CreatedBy); txErr != nil {
						return txErr
					}
				}

				if bill.ShipDate != nil {
					if txErr := addScheduledEvent(tx, bill.ID, bill.ShipDate, input.CreatedBy); txErr != nil {
						return txErr
					}
				}

				for i := range billItems {
					billItems[i].BillID = bill.ID
				}

				if txErr := tx.Create(&billItems).Error; txErr != nil {
					return txErr
				}

				bill.Items = billItems

				return nil
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			switch e {
			case exception.ErrBillSequenceMissing:
				err = exception.ErrBillSequenceMissing
			default:
				err = e.(error)
				// Logging
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	// Check error
	if err != nil {
		return bill, err
	}

	// Reload with Store + Items.Product preloaded to match the shape
	// responses.BillDetailResponse.Make expects (storeName, each item's
	// productName).
	if err = preloadBillDetail(r.db).First(&bill, bill.ID).Error; err != nil {
		return bill, err
	}

	return bill, nil
}

// UpdateBill replaces a bill's editable fields and line items in one
// transaction. Book/receipt numbers and the slip are never touched. Line
// items are deleted and recreated wholesale rather than diffed against the
// request. Returns exception.ErrBillFieldImmutable if input.StoreID or
// input.Type differ from the bill's current values.
func (r Repository) UpdateBill(ctx context.Context, id int, input UpdateBillInput) (models.Bill, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "UpdateBillRepository", trace.WithAttributes(attribute.String("repository", "UpdateBill"), attribute.Int64("id", int64(id))))
		bill         models.Bill
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				if txErr := scopeBills(tx, input.Owner, false).First(&bill, id).Error; txErr != nil {
					if txErr == gorm.ErrRecordNotFound {
						return exception.ErrRecordNotFound
					}
					return txErr
				}

				if bill.StoreID != input.StoreID || bill.Type != input.Type {
					return exception.ErrBillFieldImmutable
				}
				resubmitted := false
				if input.AgentEdit {
					if !models.BillApprovalAgentEditable(bill.ApprovalStatus) {
						return exception.ErrBillLocked
					}
					resubmitted = bill.ApprovalStatus == models.BillApprovalReturned
				}

				customerID, txErr := r.resolveCustomerID(tx, input.CustomerID, input.CustomerName, input.CustomerAddress, input.CustomerPhone, input.CustomerOwner, input.UpdatedBy)
				if txErr != nil {
					return txErr
				}
				if txErr = saveCustomerExtras(tx, customerID, input.CustomerExtras); txErr != nil {
					return txErr
				}
				if txErr = saveCustomerParty(tx, customerID, input.Party, time.Now()); txErr != nil {
					return txErr
				}

				billItems := make([]models.BillItem, 0, len(input.Items))
				for _, item := range input.Items {
					productID, reportGroup, liters, txErr := resolveItemProductID(tx, item)
					if txErr != nil {
						return txErr
					}
					billItems = append(billItems, models.BillItem{
						BillID:        bill.ID,
						ProductID:     productID,
						Unit:          item.Unit,
						Quantity:      item.Quantity,
						Price:         item.Price,
						Subtotal:      item.Subtotal,
						ReportGroup:   reportGroup,
						LitersPerUnit: liters,
					})
				}

				// Replace line items wholesale rather than diffing.
				if txErr := tx.Where("bill_id = ?", bill.ID).Delete(&models.BillItem{}).Error; txErr != nil {
					return txErr
				}
				if txErr := tx.Create(&billItems).Error; txErr != nil {
					return txErr
				}

				applyBillUpdate(&bill, input, customerID, time.Now())
				if resubmitted {
					bill.ApprovalStatus = models.BillApprovalPending
					bill.ApprovalNote = ""
					if txErr := addApprovalEvent(tx, bill.ID, models.BillEventResubmitted, "", input.UpdatedBy); txErr != nil {
						return txErr
					}
				}

				// The slip columns are owned by the slip endpoints — omit
				// them so a concurrent slip change isn't overwritten with
				// the values loaded above. Same for the delivery columns
				// (see delivery_module).
				if txErr := tx.Omit("slip", "slip_uploaded_at", "delivery_status", "ship_date", "delivery_note", "shipped_at", "DeliveryEvents", "Slips", "PlatformType", "Creator", "Deleter", "FulfillmentSupplier", "Approver", "ApprovalEvents").Save(&bill).Error; txErr != nil {
					return txErr
				}

				bill.Items = billItems

				return nil
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			switch e {
			case exception.ErrRecordNotFound:
				err = exception.ErrRecordNotFound
			case exception.ErrBillFieldImmutable:
				err = exception.ErrBillFieldImmutable
			case exception.ErrBillLocked:
				err = exception.ErrBillLocked
			default:
				err = e.(error)
				// Logging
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
		return bill, err
	}

	// Reload with Store + Items.Product preloaded to match the shape
	// responses.BillDetailResponse.Make expects.
	if err = preloadBillDetail(r.db).First(&bill, bill.ID).Error; err != nil {
		return bill, err
	}

	return bill, nil
}

// resolveCustomerID resolves the counterparty (customer on a receipt bill,
// payee on a payment bill) to a customer id. When customerID is given, it is
// verified to exist and its address/phone are synced same as the by-name
// path below. Otherwise the customer is found (matched by exact name) or
// created, and its address/phone are kept in sync with the latest ones used
// — the address and phone are stored as independent snapshots on the bill
// itself either way.
//
// owner limits which existing customers can be matched (nil = any; agents
// only reach their own), and a newly created customer is owned by
// createdBy.
func (r Repository) resolveCustomerID(tx *gorm.DB, customerID *int, name string, address string, phone string, owner *int, createdBy *int) (int, error) {
	if customerID != nil {
		var customer models.Customer
		if err := scopeCustomers(tx, owner).First(&customer, *customerID).Error; err != nil {
			return 0, err
		}
		if err := r.syncCustomerAddressPhone(tx, customer.ID, address, phone); err != nil {
			return 0, err
		}
		return customer.ID, nil
	}

	return r.resolveCustomer(tx, name, address, phone, owner, createdBy)
}

// CustomerExtras are the optional counterparty fields of a bill: shop name
// / branch, backup phone and delivery note (already trimmed).
type CustomerExtras struct {
	ShopBranch string
	Phone2     string
	Note       string
}

// saveCustomerExtras keeps the customer's extras equal to the bill just
// saved, so the next bill for them prefills the latest values (clearing a
// field on the bill clears it on the customer too). The bill keeps its own
// snapshot.
func saveCustomerExtras(tx *gorm.DB, customerID int, e CustomerExtras) error {
	return tx.Model(&models.Customer{}).Where("id = ?", customerID).
		Updates(map[string]any{"shop_branch": e.ShopBranch, "phone2": e.Phone2, "note": e.Note}).Error
}

// saveCustomerParty remembers a company bill's details on the customer —
// which makes them a company customer — and its ship-to address in their
// list. A general customer's bill leaves them as they are.
func saveCustomerParty(tx *gorm.DB, customerID int, p PartyInput, now time.Time) error {
	if p.IsCompany() {
		if err := tx.Model(&models.Customer{}).Where("id = ?", customerID).
			Updates(map[string]any{"company_name": p.CompanyName, "tax_id": p.TaxID}).Error; err != nil {
			return err
		}
	}
	if p.ShipAddress == "" {
		return nil
	}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "customer_id"}, {Name: "address"}},
		DoUpdates: clause.Assignments(map[string]any{"last_used_at": now, "updated_at": now}),
	}).Create(&models.CustomerShipAddress{CustomerID: customerID, Address: p.ShipAddress, LastUsedAt: now}).Error
}

// scopeCustomers narrows a customers query to owner's customers (nil = all).
func scopeCustomers(db *gorm.DB, owner *int) *gorm.DB {
	if owner != nil {
		return db.Where("created_by = ?", *owner)
	}
	return db
}

// resolveCustomer finds a customer by exact name, creating the customer and/or
// new address/phone records when needed. The address and phone are stored as
// snapshots on the bill itself; this function keeps the customer_addresses and
// customer_phones tables in sync so future bills can prefill from them.
func (r Repository) resolveCustomer(tx *gorm.DB, name string, address string, phone string, owner *int, createdBy *int) (int, error) {
	var customer models.Customer
	err := scopeCustomers(tx, owner).Where("name = ?", name).First(&customer).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return 0, err
	}

	// New customer: create with first (default) address and phone.
	if err == gorm.ErrRecordNotFound {
		customer = models.Customer{Name: name, CreatedBy: createdBy}
		if err = tx.Create(&customer).Error; err != nil {
			return 0, err
		}

		if err = tx.Create(&models.CustomerAddress{
			CustomerID: customer.ID,
			Address:    address,
			IsDefault:  true,
		}).Error; err != nil {
			return 0, err
		}

		if phone != "" {
			if err = tx.Create(&models.CustomerPhone{
				CustomerID: customer.ID,
				Phone:      phone,
				IsDefault:  true,
			}).Error; err != nil {
				return 0, err
			}
		}

		return customer.ID, nil
	}

	if err = r.syncCustomerAddressPhone(tx, customer.ID, address, phone); err != nil {
		return 0, err
	}

	return customer.ID, nil
}

// syncCustomerAddressPhone adds address/phone as a new default entry for an
// existing customer when neither is already on file verbatim — it never
// removes or edits an existing entry.
func (r Repository) syncCustomerAddressPhone(tx *gorm.DB, customerID int, address string, phone string) error {
	var existingAddress models.CustomerAddress
	err := tx.Where("customer_id = ? AND address = ?", customerID, address).First(&existingAddress).Error
	if err != nil && err != gorm.ErrRecordNotFound {
		return err
	}
	if err == gorm.ErrRecordNotFound {
		if err = tx.Model(&models.CustomerAddress{}).
			Where("customer_id = ?", customerID).
			Update("is_default", false).Error; err != nil {
			return err
		}
		if err = tx.Create(&models.CustomerAddress{
			CustomerID: customerID,
			Address:    address,
			IsDefault:  true,
		}).Error; err != nil {
			return err
		}
	}

	if phone != "" {
		var existingPhone models.CustomerPhone
		err = tx.Where("customer_id = ? AND phone = ?", customerID, phone).First(&existingPhone).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return err
		}
		if err == gorm.ErrRecordNotFound {
			if err = tx.Model(&models.CustomerPhone{}).
				Where("customer_id = ?", customerID).
				Update("is_default", false).Error; err != nil {
				return err
			}
			if err = tx.Create(&models.CustomerPhone{
				CustomerID: customerID,
				Phone:      phone,
				IsDefault:  true,
			}).Error; err != nil {
				return err
			}
		}
	}

	return nil
}

// DeleteBill cancels (soft-deletes) a bill within owner's scope (nil = any
// bill), recording who did it. The row — and its book/receipt number —
// stays. A bill outside the scope is ErrRecordNotFound.
func (r Repository) DeleteBill(ctx context.Context, id int, owner *int, deletedBy *int, agentEdit bool) error {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "DeleteBillRepository", trace.WithAttributes(attribute.String("repository", "DeleteBill"), attribute.Int64("id", int64(id))))
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				var bill models.Bill
				if txErr := scopeBills(tx, owner, false).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "approval_status").First(&bill, id).Error; txErr != nil {
					return txErr
				}
				// Without bill:approve a bill can only be cancelled before
				// an admin's decision (or after it was sent back).
				if agentEdit && !models.BillApprovalAgentEditable(bill.ApprovalStatus) {
					return exception.ErrBillLocked
				}
				if txErr := tx.Model(&models.Bill{}).Where("id = ?", id).Update("deleted_by", deletedBy).Error; txErr != nil {
					return txErr
				}
				return tx.Delete(&models.Bill{}, id).Error
			}); err != nil {
				utils.Throw(err)
			}

		},
		Catch: func(e utils.Exception) {
			if err == gorm.ErrRecordNotFound {
				err = exception.ErrRecordNotFound
			} else if err == exception.ErrBillLocked {
				// returned as is
			} else {
				err = e.(error)
				// Logging
				r.logger.Error(err.Error())
				sentry.CaptureException(err)
				exception.SqlErrorMessage = err.Error()
				err = exception.ErrDbQueryStatement
			}
		},
		Finally: nil,
	}.Do()

	r.tracer.TraceEnd(childSpan)

	return err
}

// CountBillSlips returns how many slips a bill has, after checking the bill
// exists and hasn't been soft-deleted.
func (r Repository) CountBillSlips(ctx context.Context, billID int) (int, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "CountBillSlipsRepository", trace.WithAttributes(attribute.String("repository", "CountBillSlips"), attribute.Int64("id", int64(billID))))
		bill         models.Bill
		count        int64
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Select("id").First(&bill, billID).Error; err != nil {
				utils.Throw(err)
			}
			if err = r.db.Model(&models.BillSlip{}).Where("bill_id = ?", billID).Count(&count).Error; err != nil {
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
		return 0, err
	}

	return int(count), nil
}

// AddBillSlip attaches an already-uploaded object to a bill and re-syncs
// the bill's slip mirror. Returns exception.ErrTooManySlips when the bill
// already has models.MaxSlipsPerBill slips — checked under the bill's row
// lock, so concurrent uploads can't both slip past it.
func (r Repository) AddBillSlip(ctx context.Context, billID int, key string, uploadedBy *int) (models.BillSlip, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "AddBillSlipRepository", trace.WithAttributes(attribute.String("repository", "AddBillSlip"), attribute.Int64("id", int64(billID))))
		slip         models.BillSlip
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				if txErr := lockBill(tx, billID); txErr != nil {
					return txErr
				}

				var count int64
				if txErr := tx.Model(&models.BillSlip{}).Where("bill_id = ?", billID).Count(&count).Error; txErr != nil {
					return txErr
				}
				if count >= models.MaxSlipsPerBill {
					return exception.ErrTooManySlips
				}

				slip = models.BillSlip{BillID: billID, ObjectKey: key, UploadedBy: uploadedBy}
				if txErr := tx.Create(&slip).Error; txErr != nil {
					return txErr
				}

				return syncBillSlipMirror(tx, billID)
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			switch e {
			case exception.ErrRecordNotFound:
				err = exception.ErrRecordNotFound
			case exception.ErrTooManySlips:
				err = exception.ErrTooManySlips
			default:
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

	return slip, err
}

// DeleteBillSlip removes one of a bill's slips and re-syncs the bill's slip
// mirror, returning the removed slip's object key so the caller can delete
// the file. A slip id that doesn't belong to this bill is ErrRecordNotFound.
func (r Repository) DeleteBillSlip(ctx context.Context, billID int, slipID int) (string, error) {
	var (
		_, childSpan = r.tracer.TraceStart(ctx, "DeleteBillSlipRepository", trace.WithAttributes(attribute.String("repository", "DeleteBillSlip"), attribute.Int64("id", int64(billID)), attribute.Int64("slipId", int64(slipID))))
		slip         models.BillSlip
		err          error
	)

	utils.Block{
		Try: func() {
			if err = r.db.Transaction(func(tx *gorm.DB) error {
				if txErr := lockBill(tx, billID); txErr != nil {
					return txErr
				}

				if txErr := tx.Where("id = ? AND bill_id = ?", slipID, billID).First(&slip).Error; txErr != nil {
					if txErr == gorm.ErrRecordNotFound {
						return exception.ErrRecordNotFound
					}
					return txErr
				}
				if txErr := tx.Delete(&slip).Error; txErr != nil {
					return txErr
				}

				return syncBillSlipMirror(tx, billID)
			}); err != nil {
				utils.Throw(err)
			}
		},
		Catch: func(e utils.Exception) {
			switch e {
			case exception.ErrRecordNotFound:
				err = exception.ErrRecordNotFound
			default:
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
		return "", err
	}

	return slip.ObjectKey, nil
}

// SupplierExists reports whether a live customer with this id is flagged as
// a supplier (is_supplier).
func (r Repository) SupplierExists(ctx context.Context, id int) (bool, error) {
	var count int64
	if err := r.db.Model(&models.Customer{}).Where("id = ? AND is_supplier", id).Count(&count).Error; err != nil {
		r.logger.Error(err.Error())
		exception.SqlErrorMessage = err.Error()
		return false, exception.ErrDbQueryStatement
	}
	return count > 0, nil
}
