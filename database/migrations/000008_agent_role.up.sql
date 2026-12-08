-- Admin / agent roles, agent targets and the report group used to count
-- agent sales.
--
-- On a normal deployment this file is a no-op: GORM AutoMigrate adds every
-- column/table below on app start, and the app runs the same report-group
-- backfill (pkg/database/rbac_seed.go BackfillReportGroupSQL) and seeds the
-- roles, permissions and menus (SeedRBAC) — including the first-rollout
-- step that makes every existing user an admin. It is kept for applying
-- the change by hand and as a record.
--
-- Data-safe: only adds columns/tables and fills NULL/'' report groups. No
-- row is deleted; bills and customers keep every value they had.
--
-- Idempotent.
BEGIN;

-- Audit / ownership columns
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS updated_by bigint NULL;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS deleted_by bigint NULL;
CREATE INDEX IF NOT EXISTS idx_tbl_bills_created_by ON tbl_bills (created_by);
ALTER TABLE tbl_customers ADD COLUMN IF NOT EXISTS created_by bigint NULL;
CREATE INDEX IF NOT EXISTS idx_tbl_customers_created_by ON tbl_customers (created_by);
ALTER TABLE tbl_users ADD COLUMN IF NOT EXISTS is_active boolean NOT NULL DEFAULT true;

-- Report groups: coconut_meat counts toward a target, coconut_water is shown
-- separately, other is neither. Snapshotted onto bill items.
ALTER TABLE tbl_products ADD COLUMN IF NOT EXISTS report_group varchar(20) NULL;
ALTER TABLE tbl_bill_items ADD COLUMN IF NOT EXISTS report_group varchar(20) NULL;

UPDATE tbl_products SET report_group = CASE
		WHEN bill_scope = 'all' AND btrim(name) = 'น้ำมะพร้าว' THEN 'coconut_water'
		WHEN bill_scope = 'all' THEN 'coconut_meat'
		ELSE 'other'
	END
WHERE report_group IS NULL OR report_group = '';

UPDATE tbl_bill_items bi SET report_group = p.report_group
FROM tbl_products p
WHERE p.id = bi.product_id AND (bi.report_group IS NULL OR bi.report_group = '');

-- Monthly agent targets
CREATE TABLE IF NOT EXISTS tbl_agent_targets (
	id bigserial PRIMARY KEY,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	user_id bigint NOT NULL REFERENCES tbl_users (id) ON UPDATE CASCADE ON DELETE CASCADE,
	period varchar(7) NOT NULL,
	target_amount numeric(12,2) NOT NULL,
	created_by bigint NULL,
	updated_by bigint NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_agent_targets_user_period ON tbl_agent_targets (user_id, period);

-- Menus are ordered among siblings and looked up by key_name.
ALTER TABLE tbl_menus ADD COLUMN IF NOT EXISTS sort_order bigint NOT NULL DEFAULT 0;

COMMIT;
