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
