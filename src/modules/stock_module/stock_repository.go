package stock_module

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"maphraohom.app/maphraohom-backoffice/src/models"
)

// Repository holds the stock and supplier queries.
type Repository struct {
	db *gorm.DB
}

// stockSalesWhere selects the bill items that take coconut meat out of the
// warehouse: kilograms of coconut-meat items on live, approved receipt
// bills whose channel is "stock". The dot of กก. is ignored (one product was saved as
// "กก"). Reads the report group snapshotted on the item.
const stockSalesWhere = `
	b.deleted_at IS NULL
	AND b.approval_status = 'approved'
	AND b.type = 'receipt'
	AND b.fulfillment_type = 'stock'
	AND bi.report_group = 'coconut_meat'
	AND replace(bi.unit, '.', '') = 'กก'`

type balanceRow struct {
	ProductID int
	InKg      decimal.Decimal
	AdjustKg  decimal.Decimal
	OutKg     decimal.Decimal
}

// Balances returns, per product, the kilograms received, adjusted and sold
// from stock (all time).
func (r Repository) Balances() (map[int]balanceRow, error) {
	out := make(map[int]balanceRow)
	var moves []balanceRow
	if err := r.db.Raw(`
		SELECT product_id,
			COALESCE(SUM(quantity_kg) FILTER (WHERE kind = 'in'), 0) AS in_kg,
			COALESCE(SUM(quantity_kg) FILTER (WHERE kind = 'adjust'), 0) AS adjust_kg
		FROM tbl_stock_movements
		WHERE deleted_at IS NULL
		GROUP BY product_id`).Scan(&moves).Error; err != nil {
		return nil, err
	}
	for _, m := range moves {
		out[m.ProductID] = m
	}
	var sales []balanceRow
	if err := r.db.Raw(`
		SELECT bi.product_id, COALESCE(SUM(bi.quantity), 0) AS out_kg
		FROM tbl_bills b JOIN tbl_bill_items bi ON bi.bill_id = b.id
		WHERE ` + stockSalesWhere + `
		GROUP BY bi.product_id`).Scan(&sales).Error; err != nil {
		return nil, err
	}
	for _, s := range sales {
		row := out[s.ProductID]
		row.ProductID = s.ProductID
		row.OutKg = s.OutKg
		out[s.ProductID] = row
	}
	return out, nil
}

// ProductsByID loads products (soft-deleted included, so history keeps
// their names).
func (r Repository) ProductsByID(ids []int) (map[int]models.Product, error) {
	out := make(map[int]models.Product)
	if len(ids) == 0 {
		return out, nil
	}
	var products []models.Product
	if err := r.db.Unscoped().Where("id IN ?", ids).Find(&products).Error; err != nil {
		return nil, err
	}
	for _, p := range products {
		out[p.ID] = p
	}
	return out, nil
}

// MeatProducts lists the live coconut-meat products (the warehouse's
// catalogue), by id.
func (r Repository) MeatProducts() ([]models.Product, error) {
	var products []models.Product
	err := r.db.Where("report_group = ?", models.ReportGroupCoconutMeat).Order("id").Find(&products).Error
	return products, err
}

// movementRow is one line of the stock history: a manual movement or a
// sale from a bill.
type movementRow struct {
	Kind         string
	ID           *int
	BillID       *int
	BookNo       *int
	ReceiptNo    *int
	CustomerName *string
	ProductID    int
	ProductName  string
	QuantityKg   decimal.Decimal
	MovedAt      time.Time
	Note         string
	CreatedBy    *string
}

// Movements returns the stock history in [from, to): manual movements (by
// their date) and stock sales (negative kg, by bill date), newest first.
// productID 0 = every product.
func (r Repository) Movements(from time.Time, to time.Time, productID int) ([]movementRow, error) {
	rows := make([]movementRow, 0)
	err := r.db.Raw(`
		SELECT * FROM (
			SELECT m.kind, m.id, NULL::bigint AS bill_id, NULL::bigint AS book_no, NULL::bigint AS receipt_no, NULL::text AS customer_name,
				m.product_id, p.name AS product_name, m.quantity_kg, m.moved_on::timestamptz AS moved_at, m.note,
				NULLIF(btrim(coalesce(u.first_name, '') || ' ' || coalesce(u.last_name, '')), '') AS created_by
			FROM tbl_stock_movements m
			JOIN tbl_products p ON p.id = m.product_id
			LEFT JOIN tbl_users u ON u.id = m.created_by
			WHERE m.deleted_at IS NULL AND m.moved_on >= ?::date AND m.moved_on < ?::date
			UNION ALL
			SELECT 'sale', NULL, b.id, b.book_no, b.receipt_no, b.customer_name,
				bi.product_id, p.name, -bi.quantity, b.created_at, '', NULL
			FROM tbl_bills b
			JOIN tbl_bill_items bi ON bi.bill_id = b.id
			JOIN tbl_products p ON p.id = bi.product_id
			WHERE `+stockSalesWhere+` AND b.created_at >= ? AND b.created_at < ?
		) h
		WHERE (? = 0 OR h.product_id = ?)
		ORDER BY h.moved_at DESC, h.kind`,
		from, to, from, to, productID, productID).Scan(&rows).Error
	return rows, err
}

// MovementByID loads a live manual movement.
func (r Repository) MovementByID(id int) (models.StockMovement, error) {
	var m models.StockMovement
	err := r.db.First(&m, id).Error
	return m, err
}

// Suppliers lists the customers flagged as suppliers, by name.
func (r Repository) Suppliers() ([]models.Customer, error) {
	var out []models.Customer
	err := r.db.Where("is_supplier").Order("name, id").Find(&out).Error
	return out, err
}

// statementItem is one product's total on a supplier statement.
type statementItem struct {
	ProductID   int
	ProductName string
	Unit        string
	Quantity    decimal.Decimal
}

// statementBill is one bill on a supplier statement.
type statementBill struct {
	ID           int
	BookNo       int
	ReceiptNo    int
	CreatedAt    time.Time
	CustomerName string
	Total        decimal.Decimal
	ShippingFee  decimal.Decimal
}

// StatementItems totals, per product and unit, the receipt bills a
// supplier shipped in [from, to) (live, approved bills, channel = that
// supplier).
func (r Repository) StatementItems(supplierID int, from time.Time, to time.Time) ([]statementItem, error) {
	rows := make([]statementItem, 0)
	err := r.db.Raw(`
		SELECT bi.product_id, p.name AS product_name, bi.unit, SUM(bi.quantity) AS quantity
		FROM tbl_bills b
		JOIN tbl_bill_items bi ON bi.bill_id = b.id
		JOIN tbl_products p ON p.id = bi.product_id
		WHERE b.deleted_at IS NULL AND b.approval_status = 'approved' AND b.type = 'receipt'
			AND b.fulfillment_type = 'supplier' AND b.fulfillment_supplier_id = ?
			AND b.created_at >= ? AND b.created_at < ?
		GROUP BY bi.product_id, p.name, bi.unit
		ORDER BY p.name, bi.unit`, supplierID, from, to).Scan(&rows).Error
	return rows, err
}

// StatementBills lists those bills.
func (r Repository) StatementBills(supplierID int, from time.Time, to time.Time) ([]statementBill, error) {
	rows := make([]statementBill, 0)
	err := r.db.Raw(`
		SELECT id, book_no, receipt_no, created_at, customer_name, total, shipping_fee
		FROM tbl_bills
		WHERE deleted_at IS NULL AND approval_status = 'approved' AND type = 'receipt'
			AND fulfillment_type = 'supplier' AND fulfillment_supplier_id = ?
			AND created_at >= ? AND created_at < ?
		ORDER BY created_at, id`, supplierID, from, to).Scan(&rows).Error
	return rows, err
}

// StatementPayments lists the live payment bills to the supplier linked to
// the statement key ("YYYY-MM" or "YYYY-MM-DD..YYYY-MM-DD").
func (r Repository) StatementPayments(supplierID int, period string) ([]statementBill, error) {
	rows := make([]statementBill, 0)
	err := r.db.Raw(`
		SELECT id, book_no, receipt_no, created_at, customer_name, total, shipping_fee
		FROM tbl_bills
		WHERE deleted_at IS NULL AND approval_status = 'approved' AND type = 'payment'
			AND customer_id = ? AND settles_supplier_period = ?
		ORDER BY created_at, id`, supplierID, period).Scan(&rows).Error
	return rows, err
}
