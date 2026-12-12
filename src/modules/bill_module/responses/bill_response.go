package responses

import (
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"maphraohom.app/maphraohom-backoffice/src/models"
	platformResponses "maphraohom.app/maphraohom-backoffice/src/modules/platform_type_module/responses"
)

type (
	// BillListItem is the shape returned by GET /bills (paginated list).
	BillListItem struct {
		ID              int             `json:"id"`
		Type            string          `json:"type"`
		StoreID         int             `json:"storeId"`
		StoreName       string          `json:"storeName"`
		BookNo          int             `json:"bookNo"`
		ReceiptNo       int             `json:"receiptNo"`
		CustomerName    string          `json:"customerName"`
		CustomerAddress string          `json:"customerAddress"`
		Total           decimal.Decimal `json:"total"`
		ItemCount       int             `json:"itemCount"`
		HasSlip         bool            `json:"hasSlip"`
		CreatedAt       string          `json:"createdAt"`
		// PlatformType is null when the bill has no platform.
		PlatformType *platformResponses.PlatformTypeResponse `json:"platformType"`
		// CreatedBy is who issued the bill (null for bills from before it
		// was recorded) — the "issued by" column.
		CreatedBy *BillCreatorResponse `json:"createdBy"`
		// DeletedAt/DeletedBy are set only on cancelled bills
		// (GET /bills?deleted=only).
		DeletedAt *time.Time           `json:"deletedAt"`
		DeletedBy *BillCreatorResponse `json:"deletedBy"`
		// Fulfillment channel (admins only — stripped for anyone else):
		// "stock", "supplier" with FulfillmentSupplier, or null when not set.
		FulfillmentType     *string              `json:"fulfillmentType"`
		FulfillmentSupplier *BillCounterpartyRef `json:"fulfillmentSupplier"`

		// Company customer: shop name (the row title) and company name; ""
		// on a general customer's bill.
		CustomerShopBranch  string `json:"customerShopBranch"`
		CustomerCompanyName string `json:"customerCompanyName"`
		// ApprovalStatus: pending / returned / rejected / approved;
		// ApprovalNote is the reason given with the latest return/reject.
		// bookNo/receiptNo are 0 until approved.
		ApprovalStatus string `json:"approvalStatus"`
		ApprovalNote   string `json:"approvalNote"`
		// Delivery (receipt bills approved since delivery rounds exist, else
		// null): waiting / shipped / failed, the ship date "YYYY-MM-DD" and
		// the latest postponement/failure reason. Shown to agents too —
		// unlike the channel.
		DeliveryStatus *string `json:"deliveryStatus"`
		ShipDate       *string `json:"shipDate"`
		DeliveryNote   string  `json:"deliveryNote"`
	}

	// BillItemDetail is one line item within BillDetailResponse.
	BillItemDetail struct {
		ID          int             `json:"id"`
		ProductID   int             `json:"productId"`
		ProductName string          `json:"productName"`
		Quantity    decimal.Decimal `json:"quantity"`
		Unit        string          `json:"unit"`
		Price       decimal.Decimal `json:"price"`
		Subtotal    decimal.Decimal `json:"subtotal"`
	}

	// BillDetailResponse is the shape returned by GET /bills/:id — every
	// bills table column except deleted_at, plus the issuing store's
	// printable profile (name/logo/address/phone), the slips with
	// ready-to-use URLs, and its line items (with each item's product name).
	BillDetailResponse struct {
		ID           int    `json:"id"`
		Type         string `json:"type"`
		StoreID      int    `json:"storeId"`
		StoreName    string `json:"storeName"`
		StoreLogo    string `json:"storeLogo"`
		StoreAddress string `json:"storeAddress"`
		StorePhone   string `json:"storePhone"`
		CustomerID   *int   `json:"customerId,omitempty"`
		// CustomerImage is the linked customer's profile photo URL ("" = none).
		CustomerImage string `json:"customerImage"`
		// PlatformTypeID/PlatformType are null when the bill has no
		// platform (always on payment bills).
		PlatformTypeID  *int                                    `json:"platformTypeId"`
		PlatformType    *platformResponses.PlatformTypeResponse `json:"platformType"`
		BookNo          int                                     `json:"bookNo"`
		ReceiptNo       int                                     `json:"receiptNo"`
		CustomerName    string                                  `json:"customerName"`
		CustomerAddress string                                  `json:"customerAddress"`
		CustomerPhone   string                                  `json:"customerPhone"`
		// Optional extras: shop name / branch, backup phone, delivery note.
		CustomerShopBranch string `json:"customerShopBranch"`
		CustomerPhone2     string `json:"customerPhone2"`
		CustomerNote       string `json:"customerNote"`
		// Company billing ("" = a general customer) and ship-to ("" =
		// customerAddress).
		CustomerCompanyName string          `json:"customerCompanyName"`
		CustomerTaxID       string          `json:"customerTaxId"`
		ShipAddress         string          `json:"shipAddress"`
		Discount            decimal.Decimal `json:"discount"`
		ShippingFee         decimal.Decimal `json:"shippingFee"`
		Total               decimal.Decimal `json:"total"`
		// SlipURL is the first of Slips' URLs (null when there are none) —
		// kept for clients from before a bill could carry several slips.
		SlipURL *string `json:"slipUrl"`
		// Slips are every slip in attach order — always an array, empty
		// when there are none.
		Slips     []BillSlipResponse `json:"slips"`
		CreatedAt string             `json:"createdAt"`
		UpdatedAt string             `json:"updatedAt"`
		// Audit fields — each is JSON null (never omitted, never a zero
		// time) when unknown: createdBy for bills from before it was
		// recorded, editedAt when never edited via PUT /bills/:id,
		// slipUploadedAt when there's no slip.
		CreatedBy *BillCreatorResponse `json:"createdBy"`
		// AgentSigner / Authorizer are set only on a bill issued by an
		// agent, for the printed receipt's footer: the agent signs on the
		// left as the one who received the money, the admin who created that
		// agent signs on the right as the authorised signatory (null when
		// that admin isn't known — the footer then leaves the space blank).
		// On any other bill both are null and the footer is unchanged.
		AgentSigner *BillSignerResponse `json:"agentSigner"`
		// Note is free text printed on the bill ("" = none).
		Note string `json:"note"`
		// Fulfillment (admins only — stripped for anyone else). Receipt:
		// "stock" / "supplier" (+ the supplier) / null = not set. Payment:
		// SettlesSupplierPeriod = the supplier statement it pays ("YYYY-MM"
		// or "YYYY-MM-DD..YYYY-MM-DD").
		FulfillmentType       *string              `json:"fulfillmentType"`
		FulfillmentSupplier   *BillCounterpartyRef `json:"fulfillmentSupplier"`
		SettlesSupplierPeriod *string              `json:"settlesSupplierPeriod"`
		Authorizer            *BillSignerResponse  `json:"authorizer"`
		UpdatedBy             *int                 `json:"updatedBy"`
		DeletedAt             *time.Time           `json:"deletedAt"`
		DeletedBy             *BillCreatorResponse `json:"deletedBy"`
		EditedAt              *time.Time           `json:"editedAt"`
		SlipUploadedAt        *time.Time           `json:"slipUploadedAt"`
		Items                 []BillItemDetail     `json:"items"`
		// Approval — see BillListItem. ApprovedBy/ApprovedAt are null until
		// approved; ApprovalHistory is every step, oldest first (empty for
		// bills that never needed approval).
		ApprovalStatus  string                      `json:"approvalStatus"`
		ApprovalNote    string                      `json:"approvalNote"`
		ApprovedAt      *time.Time                  `json:"approvedAt"`
		ApprovedBy      *BillCreatorResponse        `json:"approvedBy"`
		ApprovalHistory []BillApprovalEventResponse `json:"approvalHistory"`
		// Delivery — see BillListItem; ShippedAt is null unless shipped,
		// DeliveryHistory is every step, oldest first.
		DeliveryStatus  *string                     `json:"deliveryStatus"`
		ShipDate        *string                     `json:"shipDate"`
		DeliveryNote    string                      `json:"deliveryNote"`
		ShippedAt       *time.Time                  `json:"shippedAt"`
		DeliveryHistory []BillDeliveryEventResponse `json:"deliveryHistory"`
	}

	// BillDeliveryEventResponse is one step of a bill's delivery history:
	// scheduled / shipped / reopened / rescheduled / failed.
	BillDeliveryEventResponse struct {
		Action    string               `json:"action"`
		FromDate  *string              `json:"fromDate"`
		ToDate    *string              `json:"toDate"`
		Note      string               `json:"note"`
		Actor     *BillCreatorResponse `json:"actor"`
		CreatedAt time.Time            `json:"createdAt"`
	}

	// BillApprovalEventResponse is one step of a bill's approval history:
	// submitted / resubmitted / approved / returned / rejected.
	BillApprovalEventResponse struct {
		Action    string               `json:"action"`
		Note      string               `json:"note"`
		Actor     *BillCreatorResponse `json:"actor"`
		CreatedAt time.Time            `json:"createdAt"`
	}

	// BillSlipResponse is one of a bill's slips.
	BillSlipResponse struct {
		ID         int       `json:"id"`
		URL        string    `json:"url"`
		UploadedAt time.Time `json:"uploadedAt"`
	}

	// BillCounterpartyRef is a customer's id and name.
	BillCounterpartyRef struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
		// ShopBranch is the customer's ชื่อร้าน-สาขา ("" = none).
		ShopBranch string `json:"shopBranch"`
	}

	// BillSignerResponse is a name and a ready-to-use signature image URL
	// ("" when none) for the receipt footer.
	BillSignerResponse struct {
		ID        int    `json:"id"`
		Name      string `json:"name"`
		Signature string `json:"signature"`
	}

	// BillCreatorResponse is who created a bill — name only, deliberately
	// no email or signature.
	BillCreatorResponse struct {
		ID        int    `json:"id"`
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
	}
)

// SlipURLBuilder turns a bill's stored slip object key into a URL the
// client can load directly. Set once at startup (see bill_module.go) to the
// existing GET /api/v1/files/* proxy, which streams from whichever storage
// backend (local disk or S3/MinIO) is configured — bill_response never talks
// to storage directly.
var SlipURLBuilder = func(key string) string {
	return fmt.Sprintf("/api/v1/files/%s", key)
}

func MakeBillSlipResponse(slip models.BillSlip) *BillSlipResponse {
	return &BillSlipResponse{
		ID:         slip.ID,
		URL:        SlipURLBuilder(slip.ObjectKey),
		UploadedAt: slip.CreatedAt,
	}
}

func (BillListItem) Collection(bills []models.Bill) []BillListItem {
	items := make([]BillListItem, 0, len(bills))
	for _, bill := range bills {
		storeName := ""
		if bill.Store != nil {
			storeName = bill.Store.Name
		}

		items = append(items, BillListItem{
			ID:                  bill.ID,
			Type:                bill.Type,
			StoreID:             bill.StoreID,
			StoreName:           storeName,
			BookNo:              bill.BookNo,
			ReceiptNo:           bill.ReceiptNo,
			CustomerName:        bill.CustomerName,
			CustomerAddress:     bill.CustomerAddress,
			Total:               bill.Total,
			ItemCount:           len(bill.Items),
			HasSlip:             bill.Slip != nil,
			CreatedAt:           bill.CreatedAt.Format("2006-01-02 15:04:05"),
			PlatformType:        platformResponses.Make(bill.PlatformType),
			CreatedBy:           makeUserName(bill.Creator),
			DeletedAt:           deletedAt(bill),
			DeletedBy:           makeUserName(bill.Deleter),
			FulfillmentType:     bill.FulfillmentType,
			FulfillmentSupplier: makeCounterparty(bill.FulfillmentSupplier),
			CustomerShopBranch:  bill.CustomerShopBranch,
			CustomerCompanyName: bill.CustomerCompanyName,
			ApprovalStatus:      bill.ApprovalStatus,
			ApprovalNote:        bill.ApprovalNote,
			DeliveryStatus:      bill.DeliveryStatus,
			ShipDate:            FormatDay(bill.ShipDate),
			DeliveryNote:        bill.DeliveryNote,
		})
	}
	return items
}

func (response *BillDetailResponse) Make(bill models.Bill) *BillDetailResponse {
	items := make([]BillItemDetail, 0, len(bill.Items))
	for _, item := range bill.Items {
		productName := ""
		if item.Product != nil {
			productName = item.Product.Name
		}

		items = append(items, BillItemDetail{
			ID:          item.ID,
			ProductID:   item.ProductID,
			ProductName: productName,
			Quantity:    item.Quantity,
			Unit:        item.Unit,
			Price:       item.Price,
			Subtotal:    item.Subtotal,
		})
	}

	var storeName, storeLogo, storeAddress, storePhone string
	if bill.Store != nil {
		storeName = bill.Store.Name
		storeAddress = bill.Store.Address
		storePhone = bill.Store.Phone
		if bill.Store.Logo != "" {
			storeLogo = SlipURLBuilder(bill.Store.Logo)
		}
	}

	var customerImage string
	if bill.Customer != nil && bill.Customer.Image != "" {
		customerImage = SlipURLBuilder(bill.Customer.Image)
	}

	var slipURL *string
	if bill.Slip != nil {
		url := SlipURLBuilder(*bill.Slip)
		slipURL = &url
	}

	slips := make([]BillSlipResponse, 0, len(bill.Slips))
	for _, slip := range bill.Slips {
		slips = append(slips, *MakeBillSlipResponse(slip))
	}

	createdBy := makeUserName(bill.Creator)
	agentSigner, authorizer := makeReceiptSigners(bill.Creator)

	history := make([]BillApprovalEventResponse, 0, len(bill.ApprovalEvents))
	for _, e := range bill.ApprovalEvents {
		history = append(history, BillApprovalEventResponse{
			Action:    e.Action,
			Note:      e.Note,
			Actor:     makeUserName(e.Actor),
			CreatedAt: e.CreatedAt,
		})
	}

	deliveryHistory := make([]BillDeliveryEventResponse, 0, len(bill.DeliveryEvents))
	for _, e := range bill.DeliveryEvents {
		deliveryHistory = append(deliveryHistory, BillDeliveryEventResponse{
			Action:    e.Action,
			FromDate:  FormatDay(e.FromDate),
			ToDate:    FormatDay(e.ToDate),
			Note:      e.Note,
			Actor:     makeUserName(e.Actor),
			CreatedAt: e.CreatedAt,
		})
	}

	return &BillDetailResponse{
		ID:                    bill.ID,
		Type:                  bill.Type,
		StoreID:               bill.StoreID,
		StoreName:             storeName,
		StoreLogo:             storeLogo,
		StoreAddress:          storeAddress,
		StorePhone:            storePhone,
		CustomerID:            bill.CustomerID,
		CustomerImage:         customerImage,
		PlatformTypeID:        bill.PlatformTypeID,
		PlatformType:          platformResponses.Make(bill.PlatformType),
		BookNo:                bill.BookNo,
		ReceiptNo:             bill.ReceiptNo,
		CustomerName:          bill.CustomerName,
		CustomerAddress:       bill.CustomerAddress,
		CustomerPhone:         bill.CustomerPhone,
		CustomerShopBranch:    bill.CustomerShopBranch,
		CustomerPhone2:        bill.CustomerPhone2,
		CustomerNote:          bill.CustomerNote,
		CustomerCompanyName:   bill.CustomerCompanyName,
		CustomerTaxID:         bill.CustomerTaxID,
		ShipAddress:           bill.ShipAddress,
		Discount:              bill.Discount,
		ShippingFee:           bill.ShippingFee,
		Total:                 bill.Total,
		SlipURL:               slipURL,
		Slips:                 slips,
		CreatedAt:             bill.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:             bill.UpdatedAt.Format("2006-01-02 15:04:05"),
		CreatedBy:             createdBy,
		AgentSigner:           agentSigner,
		Note:                  bill.Note,
		FulfillmentType:       bill.FulfillmentType,
		FulfillmentSupplier:   makeCounterparty(bill.FulfillmentSupplier),
		SettlesSupplierPeriod: bill.SettlesSupplierPeriod,
		Authorizer:            authorizer,
		UpdatedBy:             bill.UpdatedBy,
		DeletedAt:             deletedAt(bill),
		DeletedBy:             makeUserName(bill.Deleter),

		EditedAt:       bill.EditedAt,
		SlipUploadedAt: bill.SlipUploadedAt,
		Items:          items,

		ApprovalStatus:  bill.ApprovalStatus,
		ApprovalNote:    bill.ApprovalNote,
		ApprovedAt:      bill.ApprovedAt,
		ApprovedBy:      makeUserName(bill.Approver),
		ApprovalHistory: history,

		DeliveryStatus:  bill.DeliveryStatus,
		ShipDate:        FormatDay(bill.ShipDate),
		DeliveryNote:    bill.DeliveryNote,
		ShippedAt:       bill.ShippedAt,
		DeliveryHistory: deliveryHistory,
	}
}

// FormatDay is a calendar date as "YYYY-MM-DD", or nil.
func FormatDay(day *time.Time) *string {
	if day == nil {
		return nil
	}
	v := day.Format(time.DateOnly)
	return &v
}

// makeUserName is a user's id and name only, or nil when unknown.
func makeUserName(user *models.User) *BillCreatorResponse {
	if user == nil {
		return nil
	}
	return &BillCreatorResponse{ID: user.ID, FirstName: user.FirstName, LastName: user.LastName}
}

// deletedAt is when a cancelled bill was cancelled, nil for a live bill.
func deletedAt(bill models.Bill) *time.Time {
	if !bill.DeletedAt.Valid {
		return nil
	}
	t := bill.DeletedAt.Time
	return &t
}

// makeReceiptSigners returns the receipt footer's signers for a bill whose
// issuer is an agent: the agent and the admin who created them. For any
// other issuer (or none) both are nil.
func makeReceiptSigners(creator *models.User) (agent *BillSignerResponse, authorizer *BillSignerResponse) {
	if creator == nil || creator.Role == nil || creator.Role.Name != models.RoleAgent {
		return nil, nil
	}
	agent = makeSigner(creator)
	if creator.CreatedByUser != nil {
		authorizer = makeSigner(creator.CreatedByUser)
	}
	return agent, authorizer
}

func makeSigner(user *models.User) *BillSignerResponse {
	signature := ""
	if user.Signature != "" {
		signature = SlipURLBuilder(user.Signature)
	}
	return &BillSignerResponse{
		ID:        user.ID,
		Name:      strings.TrimSpace(user.FirstName + " " + user.LastName),
		Signature: signature,
	}
}

// makeCounterparty is a customer's id and name, or nil.
func makeCounterparty(c *models.Customer) *BillCounterpartyRef {
	if c == nil {
		return nil
	}
	return &BillCounterpartyRef{ID: c.ID, Name: c.Name, ShopBranch: c.ShopBranch}
}
