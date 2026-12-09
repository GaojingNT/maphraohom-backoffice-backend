-- Stock (คลัง) and per-bill fulfillment channel (คลัง / ฝากส่ง).
--
-- On a normal deployment this file is a no-op: GORM AutoMigrate adds every
-- column/table below on app start, and the new permissions and menus are
-- seeded and linked to admin (pkg/database/rbac_seed.go). Kept for applying
-- by hand and as a record.
--
-- Data-safe: only adds columns (all nullable or defaulted) and a table. No
-- bill or customer row is changed; existing bills' channel stays "not set".
--
-- Idempotent.
BEGIN;

-- Customers who ship for us
ALTER TABLE tbl_customers ADD COLUMN IF NOT EXISTS is_supplier boolean NOT NULL DEFAULT false;

-- Receipt bills: how the goods go out; payment bills: supplier month paid
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS fulfillment_type varchar(20) NULL;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS fulfillment_supplier_id bigint NULL
	REFERENCES tbl_customers (id) ON UPDATE CASCADE ON DELETE RESTRICT;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS settles_supplier_period varchar(7) NULL;
CREATE INDEX IF NOT EXISTS idx_tbl_bills_fulfillment_type ON tbl_bills (fulfillment_type);
CREATE INDEX IF NOT EXISTS idx_tbl_bills_fulfillment_supplier_id ON tbl_bills (fulfillment_supplier_id);

-- Warehouse movements (coconut meat, kg): goods received and adjustments.
-- Sales from stock are read from bills, not stored here.
CREATE TABLE IF NOT EXISTS tbl_stock_movements (
	id bigserial PRIMARY KEY,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	product_id bigint NOT NULL REFERENCES tbl_products (id) ON UPDATE CASCADE ON DELETE RESTRICT,
	kind varchar(10) NOT NULL,
	quantity_kg numeric(12,3) NOT NULL,
	moved_on date NOT NULL,
	note varchar(255),
	created_by bigint NULL REFERENCES tbl_users (id) ON UPDATE CASCADE ON DELETE SET NULL,
	deleted_at timestamptz NULL
);
CREATE INDEX IF NOT EXISTS idx_tbl_stock_movements_product_id ON tbl_stock_movements (product_id);
CREATE INDEX IF NOT EXISTS idx_tbl_stock_movements_moved_on ON tbl_stock_movements (moved_on);
CREATE INDEX IF NOT EXISTS idx_tbl_stock_movements_deleted_at ON tbl_stock_movements (deleted_at);

COMMIT;
