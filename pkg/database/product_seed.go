package database

// BackfillLitersSQL sets the litres per bottle of the coconut-water product
// (น้ำมะพร้าว = 1 litre) and copies each product's litres onto the bill items
// that don't have a snapshot yet, so past months can be totalled in litres.
// Only touches NULL values, so it's a no-op once filled (and never undoes
// an admin's later edit). Same statements as migration 000009.
const BackfillLitersSQL = `
UPDATE tbl_products SET liters_per_unit = 1
WHERE liters_per_unit IS NULL AND report_group = 'coconut_water' AND btrim(name) = 'น้ำมะพร้าว';

UPDATE tbl_bill_items bi SET liters_per_unit = p.liters_per_unit
FROM tbl_products p
WHERE p.id = bi.product_id AND bi.liters_per_unit IS NULL AND p.liters_per_unit IS NOT NULL;
`

// BillNumberIndexSQL keeps bill numbers unique per store, type and
// numbering year. Numbering restarts at book 1 / receipt 1 every January,
// so the old index on (store, type, book, receipt) would reject the first
// bill of a new year; and bills waiting for approval have no number yet
// (0/0), so only numbered bills are covered. Fills number_year for bills
// numbered before the column existed (the year they were dated). Safe to
// run on every start.
const BillNumberIndexSQL = `
UPDATE tbl_bills SET number_year = EXTRACT(YEAR FROM created_at)::int
WHERE number_year IS NULL AND book_no > 0;

CREATE UNIQUE INDEX IF NOT EXISTS tbl_bills_store_type_year_no_uq
	ON tbl_bills (store_id, type, number_year, book_no, receipt_no)
	WHERE deleted_at IS NULL AND book_no > 0;

DROP INDEX IF EXISTS tbl_bills_store_type_no_uq;
`

// RelaxTargetAmountSQL lets the retired baht column tbl_agent_targets
// .target_amount stay empty: targets are in kilograms now (target_kg), and
// that column used to be NOT NULL. The column itself isn't dropped here —
// see database/migrations/000009 for the optional manual drop.
const RelaxTargetAmountSQL = `
DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'tbl_agent_targets' AND column_name = 'target_amount'
	) THEN
		ALTER TABLE tbl_agent_targets ALTER COLUMN target_amount DROP NOT NULL;
	END IF;
END $$;
`
