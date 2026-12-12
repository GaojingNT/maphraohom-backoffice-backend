package bill_module

import (
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
	"maphraohom.app/maphraohom-backoffice/internal/exception"
	"maphraohom.app/maphraohom-backoffice/pkg/database/paginator"
	"maphraohom.app/maphraohom-backoffice/pkg/imagevalidate"
	"maphraohom.app/maphraohom-backoffice/src/access"
	"maphraohom.app/maphraohom-backoffice/src/models"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/dtos"
	"maphraohom.app/maphraohom-backoffice/src/modules/bill_module/responses"
)

// billSlipPath is the MinIO/local-storage folder bill slips are kept under,
// partitioned by day so no single folder grows unbounded.
const billSlipPath = "slip"

func (s Service) GetBills(ctx context.Context, paginate *paginator.Pagination) (*paginator.Pagination, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetBillsService", trace.WithAttributes(attribute.String("service", "GetBills")))

	result, err := s.billRepository().GetBillPaginate(ctx, paginate)

	// Convert the result to a collection of responses
	if result != nil && result.Data != nil {
		result.Data = responses.BillListItem{}.Collection(result.Data.([]models.Bill))
	}

	s.tracer.TraceEnd(childSpan)

	return result, err
}

// GetBill loads a bill the user may see: any bill with bill:view:any, only
// their own with bill:view:own; cancelled bills too with
// bill:view_deleted. Anything else is ErrRecordNotFound (404, not 403, so
// other users' bill ids aren't confirmed to exist).
func (s Service) GetBill(ctx context.Context, id int, a *access.Access) (*responses.BillDetailResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "GetBillService", trace.WithAttributes(attribute.String("service", "GetBill")))

	owner, ok := a.Owner(models.PermBillViewAny, models.PermBillViewOwn)
	if !ok {
		s.tracer.TraceEnd(childSpan)
		return nil, exception.ErrRecordNotFound
	}

	bill, err := s.billRepository().GetBillByID(ctx, id, owner, a.Can(models.PermBillViewDeleted))

	s.tracer.TraceEnd(childSpan)

	if err != nil {
		return nil, err
	}

	return new(responses.BillDetailResponse).Make(bill), nil
}

// matchTypedItems points each typed-in item (productId 0) of a payment bill
// at the existing product with the same name, if there is one, so picking
// it from the list and typing it again end up the same. Names are
// normalized (see models.NormalizeProductName) either way. Items still at
// productId 0 afterwards are new products, created with the bill.
func (s Service) matchTypedItems(ctx context.Context, billType string, items []dtos.CreateBillItem) ([]dtos.CreateBillItem, error) {
	if billType != models.BillTypePayment {
		return items, nil
	}

	matched := slices.Clone(items)
	names := make([]string, 0)
	for i := range matched {
		if matched[i].ProductID == 0 {
			matched[i].ProductName = models.NormalizeProductName(matched[i].ProductName)
			if matched[i].ProductName != "" {
				names = append(names, matched[i].ProductName)
			}
		}
	}
	if len(names) == 0 {
		return matched, nil
	}

	byName, err := s.billRepository().GetProductsByName(ctx, names)
	if err != nil {
		return nil, err
	}
	for i := range matched {
		if matched[i].ProductID != 0 {
			continue
		}
		if product, ok := byName[strings.ToLower(matched[i].ProductName)]; ok {
			matched[i].ProductID = product.ID
		}
	}
	return matched, nil
}

// resolveAndPriceItems turns already-validated dto-level items into priced
// CreateBillItemInput rows, each billed in itemUnit (on a payment bill, the
// unit the user set). Typed-in items' products are created by the
// repository.
func (s Service) resolveAndPriceItems(ctx context.Context, billType string, items []dtos.CreateBillItem, products map[int]models.Product) []CreateBillItemInput {
	priced := make([]CreateBillItemInput, 0, len(items))
	for _, item := range items {
		if item.ProductID == 0 {
			priced = append(priced, CreateBillItemInput{
				NewProductName: item.ProductName,
				Unit:           itemUnit(billType, item, nil),
				Quantity:       item.Quantity,
				Price:          item.Price,
				Subtotal:       computeSubtotal(item.Quantity, item.Price),
			})
			continue
		}
		product, ok := products[item.ProductID]
		if !ok {
			// Already reported by validateBillInput — skip so pricing
			// doesn't panic on a zero-value Product.
			continue
		}
		unit := itemUnit(billType, item, &product)
		priced = append(priced, CreateBillItemInput{
			ProductID:     item.ProductID,
			Unit:          unit,
			ReportGroup:   product.ReportGroup,
			LitersPerUnit: product.LitersPerUnit,
			// A payment-only product defaults to the unit it was last
			// billed in; catalog products keep theirs (receipt bills use it).
			RememberUnit: product.BillScope == models.ProductScopePayment && unit != product.Unit,
			Quantity:     item.Quantity,
			Price:        item.Price,
			Subtotal:     computeSubtotal(item.Quantity, item.Price),
		})
	}
	return priced
}

// validateAndPrice runs every check shared by create/update (type, item
// rules, product/customer existence, and the total >= 0 rule), returning the
// priced items and total on success, or the list of field errors otherwise.
func (s Service) validateAndPrice(ctx context.Context, billType string, customerID *int, customerOwner *int, platformTypeID *int, discount decimal.Decimal, shippingFee decimal.Decimal, items []dtos.CreateBillItem) ([]CreateBillItemInput, decimal.Decimal, []exception.ParameterError, error) {
	items, err := s.matchTypedItems(ctx, billType, items)
	if err != nil {
		return nil, decimal.Zero, nil, err
	}

	productIDs := make([]int, 0, len(items))
	seen := make(map[int]bool, len(items))
	for _, item := range items {
		if item.ProductID != 0 && !seen[item.ProductID] {
			seen[item.ProductID] = true
			productIDs = append(productIDs, item.ProductID)
		}
	}

	products, err := s.billRepository().GetProductsByID(ctx, productIDs)
	if err != nil {
		return nil, decimal.Zero, nil, err
	}

	fieldErrors := validateBillInput(billType, discount, shippingFee, items, products)

	if platformErrors := validateBillPlatform(billType, platformTypeID); len(platformErrors) > 0 {
		fieldErrors = append(fieldErrors, platformErrors...)
	} else if platformTypeID != nil {
		exists, err := s.billRepository().PlatformTypeExists(ctx, *platformTypeID)
		if err != nil {
			return nil, decimal.Zero, nil, err
		}
		if !exists {
			fieldErrors = append(fieldErrors, exception.ParameterError{FailedField: "platformTypeId", Tag: "exists", Value: fmt.Sprintf("%d", *platformTypeID)})
		}
	}

	if customerID != nil {
		exists, err := s.billRepository().CustomerExists(ctx, *customerID, customerOwner)
		if err != nil {
			return nil, decimal.Zero, nil, err
		}
		if !exists {
			fieldErrors = append(fieldErrors, exception.ParameterError{FailedField: "customerId", Tag: "exists", Value: fmt.Sprintf("%d", *customerID)})
		}
	}

	if len(fieldErrors) > 0 {
		return nil, decimal.Zero, fieldErrors, nil
	}

	pricedItems := s.resolveAndPriceItems(ctx, billType, items, products)

	subtotals := make([]decimal.Decimal, 0, len(pricedItems))
	for _, item := range pricedItems {
		subtotals = append(subtotals, item.Subtotal)
	}
	total := computeTotal(subtotals, discount, shippingFee)

	if total.IsNegative() {
		fieldErrors = append(fieldErrors, exception.ParameterError{FailedField: "total", Tag: "gte=0", Value: total.String()})
		return nil, decimal.Zero, fieldErrors, nil
	}

	return pricedItems, total, nil, nil
}

// CreateBill validates, prices, and creates a bill. Returns field errors
// (for a 400 response) when the request itself is invalid; err is reserved
// for infrastructure failures. The logged-in user (a) becomes the bill's
// owner (created_by). Fields the user may not set are decided here instead
// of taken from the request — see applyCreateFieldRules.
func (s Service) CreateBill(ctx context.Context, dto *dtos.CreateBill, a *access.Access) (*responses.BillDetailResponse, []exception.ParameterError, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "CreateBillService", trace.WithAttributes(attribute.String("service", "CreateBill")))
	defer s.tracer.TraceEnd(childSpan)

	if err := applyCreateFieldRules(dto, a); err != nil {
		return nil, nil, err
	}

	billType := dto.Type
	if billType == "" {
		billType = models.BillTypeReceipt
	}

	customerOwner, _ := a.Owner(models.PermCustomerViewAny, models.PermCustomerViewOwn)
	createdBy := a.UserID

	pricedItems, total, fieldErrors, err := s.validateAndPrice(ctx, billType, dto.CustomerID, customerOwner, dto.PlatformTypeID, dto.Discount, dto.ShippingFee, dto.Items)
	if err != nil {
		return nil, nil, err
	}
	fulfillmentErrors, err := s.fulfillmentFor(ctx, a, billType, dto.CustomerID, &dto.Fulfillment)
	if err != nil {
		return nil, nil, err
	}
	fieldErrors = append(fieldErrors, validateBillNote(dto.Note)...)
	fieldErrors = append(fieldErrors, validateCustomerExtras(dto.CustomerShopBranch, dto.CustomerPhone2, dto.CustomerNote)...)
	party, partyErrors := billParty(dto.Party, billType)
	fieldErrors = append(fieldErrors, partyErrors...)
	if fieldErrors = append(fieldErrors, fulfillmentErrors...); len(fieldErrors) > 0 {
		return nil, fieldErrors, nil
	}

	// Issued by an approver = approved now, so it joins a delivery round.
	approved := a.Can(models.PermBillApprove)
	var shipDate *time.Time
	if approved && billType == models.BillTypeReceipt {
		if shipDate, fieldErrors, err = s.shipDateFor(ctx, dto.Fulfillment, time.Now()); err != nil {
			return nil, nil, err
		}
		if len(fieldErrors) > 0 {
			return nil, fieldErrors, nil
		}
	}

	bill, err := s.billRepository().CreateBill(ctx, CreateBillInput{
		FulfillmentType:       dto.FulfillmentType,
		FulfillmentSupplierID: dto.FulfillmentSupplierID,
		SettlesSupplierPeriod: dto.SettlesSupplierPeriod,
		Note:                  strings.TrimSpace(dto.Note),
		CustomerOwner:         customerOwner,
		Type:                  billType,
		StoreID:               dto.StoreID,
		CustomerID:            dto.CustomerID,
		CustomerName:          dto.CustomerName,
		CustomerAddress:       dto.CustomerAddress,
		CustomerPhone:         dto.CustomerPhone,
		CustomerExtras:        customerExtras(dto.CustomerShopBranch, dto.CustomerPhone2, dto.CustomerNote),
		Party:                 party,
		Discount:              dto.Discount,
		ShippingFee:           dto.ShippingFee,
		Total:                 total,
		Items:                 pricedItems,
		PlatformTypeID:        dto.PlatformTypeID,
		CreatedAt:             dto.CreatedAt,
		CreatedBy:             &createdBy,
		Approved:              approved,
		ShipDate:              shipDate,
	})
	if err != nil {
		return nil, nil, err
	}
	if bill.ApprovalStatus == models.BillApprovalPending {
		s.notifyApprovers(bill.ID, false)
	}

	return new(responses.BillDetailResponse).Make(bill), nil, nil
}

// UpdateBill validates, prices, and replaces a bill's editable fields and
// items. Returns field errors (400) for invalid input, including when
// storeId/type don't match the existing bill. Only bills within the user's
// bill:update scope are reachable (others are ErrRecordNotFound); fields
// the user may not set keep the bill's current values.
func (s Service) UpdateBill(ctx context.Context, id int, dto *dtos.UpdateBill, a *access.Access) (*responses.BillDetailResponse, []exception.ParameterError, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "UpdateBillService", trace.WithAttributes(attribute.String("service", "UpdateBill")))
	defer s.tracer.TraceEnd(childSpan)

	owner, ok := a.Owner(models.PermBillUpdateAny, models.PermBillUpdateOwn)
	if !ok {
		return nil, nil, exception.ErrRecordNotFound
	}

	// Locked fields come from the bill itself, not the request. Without
	// bill:approve the bill must still be pending or returned.
	agentEdit := !a.Can(models.PermBillApprove)
	resubmit := false
	if agentEdit || !a.Can(models.PermBillStoreUpdate) || !a.Can(models.PermBillTypeUpdate) || !a.Can(models.PermBillPlatformEdit) || !a.Can(models.PermBillFulfillment) {
		current, err := s.billRepository().GetBillByID(ctx, id, owner, false)
		if err != nil {
			return nil, nil, err
		}
		if agentEdit && !models.BillApprovalAgentEditable(current.ApprovalStatus) {
			return nil, nil, exception.ErrBillLocked
		}
		resubmit = agentEdit && current.ApprovalStatus == models.BillApprovalReturned
		applyUpdateFieldRules(dto, current, a)
	}

	billType := dto.Type
	if billType == "" {
		billType = models.BillTypeReceipt
	}

	customerOwner, _ := a.Owner(models.PermCustomerViewAny, models.PermCustomerViewOwn)
	updatedBy := a.UserID

	pricedItems, total, fieldErrors, err := s.validateAndPrice(ctx, billType, dto.CustomerID, customerOwner, dto.PlatformTypeID, dto.Discount, dto.ShippingFee, dto.Items)
	if err != nil {
		return nil, nil, err
	}
	fulfillmentErrors, err := s.fulfillmentFor(ctx, a, billType, dto.CustomerID, &dto.Fulfillment)
	if err != nil {
		return nil, nil, err
	}
	fieldErrors = append(fieldErrors, validateBillNote(dto.Note)...)
	fieldErrors = append(fieldErrors, validateCustomerExtras(dto.CustomerShopBranch, dto.CustomerPhone2, dto.CustomerNote)...)
	party, partyErrors := billParty(dto.Party, billType)
	fieldErrors = append(fieldErrors, partyErrors...)
	if fieldErrors = append(fieldErrors, fulfillmentErrors...); len(fieldErrors) > 0 {
		return nil, fieldErrors, nil
	}

	bill, err := s.billRepository().UpdateBill(ctx, id, UpdateBillInput{
		FulfillmentType:       dto.FulfillmentType,
		FulfillmentSupplierID: dto.FulfillmentSupplierID,
		SettlesSupplierPeriod: dto.SettlesSupplierPeriod,
		Note:                  strings.TrimSpace(dto.Note),
		Owner:                 owner,
		UpdatedBy:             &updatedBy,
		CustomerOwner:         customerOwner,
		Type:                  billType,
		StoreID:               dto.StoreID,
		CustomerID:            dto.CustomerID,
		CustomerName:          dto.CustomerName,
		CustomerAddress:       dto.CustomerAddress,
		CustomerPhone:         dto.CustomerPhone,
		CustomerExtras:        customerExtras(dto.CustomerShopBranch, dto.CustomerPhone2, dto.CustomerNote),
		Party:                 party,
		Discount:              dto.Discount,
		ShippingFee:           dto.ShippingFee,
		Total:                 total,
		Items:                 pricedItems,
		PlatformTypeID:        dto.PlatformTypeID,
		AgentEdit:             agentEdit,
	})
	if err != nil {
		return nil, nil, err
	}
	// A returned bill the agent fixed is pending again — tell the admins.
	if resubmit && bill.ApprovalStatus == models.BillApprovalPending {
		s.notifyApprovers(bill.ID, true)
	}

	return new(responses.BillDetailResponse).Make(bill), nil, nil
}

// DeleteBill cancels (soft-deletes) a bill within the user's bill:delete
// scope; anything else is ErrRecordNotFound.
func (s Service) DeleteBill(ctx context.Context, id int, a *access.Access) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "DeleteBillService", trace.WithAttributes(attribute.String("service", "DeleteBill")))

	owner, ok := a.Owner(models.PermBillDeleteAny, models.PermBillDeleteOwn)
	if !ok {
		s.tracer.TraceEnd(childSpan)
		return exception.ErrRecordNotFound
	}
	deletedBy := a.UserID

	err := s.billRepository().DeleteBill(ctx, id, owner, &deletedBy, !a.Can(models.PermBillApprove))

	s.tracer.TraceEnd(childSpan)

	return err
}

// AddSlip validates (magic bytes + size), uploads, and attaches one more
// slip to an existing bill — at most models.MaxSlipsPerBill per bill. On a
// DB failure after a successful upload, the newly uploaded object is
// removed. uploadedBy is the logged-in user's id.
func (s Service) AddSlip(ctx context.Context, billID int, file *multipart.FileHeader, a *access.Access) (*responses.BillSlipResponse, error) {
	ctx, childSpan := s.tracer.TraceStart(ctx, "AddSlipService", trace.WithAttributes(attribute.String("service", "AddSlip"), attribute.Int("id", billID)))
	defer s.tracer.TraceEnd(childSpan)

	// Attaching a slip is an edit of the bill — same scope as PUT.
	if err := s.checkBillEditable(ctx, billID, a); err != nil {
		return nil, err
	}
	uploadedBy := a.UserID

	// Checked before uploading so a full bill doesn't cost an upload and
	// a rollback delete; AddBillSlip re-checks under the bill's row lock.
	count, err := s.billRepository().CountBillSlips(ctx, billID)
	if err != nil {
		return nil, err
	}
	if count >= models.MaxSlipsPerBill {
		return nil, exception.ErrTooManySlips
	}

	if file.Size > imagevalidate.MaxFileSize {
		return nil, exception.ErrSlipFileTooLarge
	}

	ext, err := imagevalidate.DetectExtension(file)
	if err != nil {
		if errors.Is(err, imagevalidate.ErrUnsupported) {
			return nil, exception.ErrUnsupportedSlipType
		}
		return nil, err
	}

	folder := fmt.Sprintf("%s/%s", billSlipPath, time.Now().Format("2006-01-02"))
	fileName := uuid.New().String() + ext
	key := fmt.Sprintf("%s/%s", folder, fileName)

	if err := s.fileSystem.Put(ctx, folder, fileName, file); err != nil {
		return nil, err
	}

	slip, err := s.billRepository().AddBillSlip(ctx, billID, key, &uploadedBy)
	if err != nil {
		// Roll back the upload — best-effort, log-only on failure.
		if delErr := s.fileSystem.Delete(ctx, key); delErr != nil {
			s.log.Error(fmt.Sprintf("[BillModule] failed to roll back slip object %q: %v", key, delErr))
		}
		return nil, err
	}

	return responses.MakeBillSlipResponse(slip), nil
}

// DeleteSlip removes one of a bill's slips, then best-effort removes the
// underlying object (logged, never fails the request).
func (s Service) DeleteSlip(ctx context.Context, billID int, slipID int, a *access.Access) error {
	ctx, childSpan := s.tracer.TraceStart(ctx, "DeleteSlipService", trace.WithAttributes(attribute.String("service", "DeleteSlip"), attribute.Int("id", billID), attribute.Int("slipId", slipID)))
	defer s.tracer.TraceEnd(childSpan)

	if err := s.checkBillEditable(ctx, billID, a); err != nil {
		return err
	}

	key, err := s.billRepository().DeleteBillSlip(ctx, billID, slipID)
	if err != nil {
		return err
	}

	if delErr := s.fileSystem.Delete(ctx, key); delErr != nil {
		s.log.Error(fmt.Sprintf("[BillModule] failed to delete slip object %q: %v", key, delErr))
	}

	return nil
}
