-- Agent targets in kilograms, litres for coconut water, user personal
-- details, who created each agent.
--
-- On a normal deployment this file is a no-op for everything except the
-- OPTIONAL last section: GORM AutoMigrate adds every column below on app
-- start, the app runs the same backfill and relaxes target_amount
-- (pkg/database/product_seed.go), and seeds the น้ำมะพร้าว 250 ml product.
-- Kept for applying by hand and as a record.
--
-- Data-safe: only adds columns and fills NULLs. No bill or customer row is
-- touched.
--
-- Idempotent.
BEGIN;

-- Agent targets: kilograms (the baht column target_amount is retired)
ALTER TABLE tbl_agent_targets ADD COLUMN IF NOT EXISTS target_kg numeric(12,3) NULL;
DO $$
BEGIN
	IF EXISTS (
		SELECT 1 FROM information_schema.columns
		WHERE table_name = 'tbl_agent_targets' AND column_name = 'target_amount'
	) THEN
		ALTER TABLE tbl_agent_targets ALTER COLUMN target_amount DROP NOT NULL;
	END IF;
END $$;

-- Litres per unit (coconut water), snapshotted on bill items
ALTER TABLE tbl_products ADD COLUMN IF NOT EXISTS liters_per_unit numeric(8,3) NULL;
ALTER TABLE tbl_bill_items ADD COLUMN IF NOT EXISTS liters_per_unit numeric(8,3) NULL;

UPDATE tbl_products SET liters_per_unit = 1
WHERE liters_per_unit IS NULL AND report_group = 'coconut_water' AND btrim(name) = 'น้ำมะพร้าว';

UPDATE tbl_bill_items bi SET liters_per_unit = p.liters_per_unit
FROM tbl_products p
WHERE p.id = bi.product_id AND bi.liters_per_unit IS NULL AND p.liters_per_unit IS NOT NULL;

-- New product: น้ำมะพร้าว 250 ml = 0.25 litre per bottle (the app also seeds
-- it on start when no product with this name exists, deleted ones included)
INSERT INTO tbl_products (name, unit, bill_scope, report_group, liters_per_unit, created_at, updated_at)
SELECT 'น้ำมะพร้าว 250 ml', 'ขวด', 'all', 'coconut_water', 0.25, now(), now()
WHERE NOT EXISTS (SELECT 1 FROM tbl_products WHERE lower(name) = lower('น้ำมะพร้าว 250 ml'));

-- User personal details and the creator of each user
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS phone varchar(30) NULL;
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS address text NULL;
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS national_id varchar(13) NULL;
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS avatar varchar(255) NULL;
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS created_by bigint NULL;

COMMIT;

-- ---------------------------------------------------------------------------
-- OPTIONAL, run by hand AFTER the deploy and a backup — irreversible.
-- The old baht targets mean nothing now that targets are in kilograms.
-- Removes the retired column and the old rows that have no kg target
-- (targets only; no bill or customer data):
--
--   BEGIN;
--   DELETE FROM tbl_agent_targets WHERE target_kg IS NULL;
--   ALTER TABLE tbl_agent_targets DROP COLUMN IF EXISTS target_amount;
--   COMMIT;
