-- Company billing (name, tax ID) and ship-to on bills. Applied by GORM
-- AutoMigrate on start; kept here as a record. Additive only: every existing
-- bill and customer keeps "" = a general customer, shipped to customer_address.
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS customer_company_name varchar(255) NOT NULL DEFAULT '';
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS customer_tax_id varchar(13) NOT NULL DEFAULT '';
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS ship_address varchar(255) NOT NULL DEFAULT '';
ALTER TABLE tbl_customers ADD COLUMN IF NOT EXISTS company_name varchar(255) NOT NULL DEFAULT '';
ALTER TABLE tbl_customers ADD COLUMN IF NOT EXISTS tax_id varchar(13) NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS tbl_customer_ship_addresses (
	id bigserial PRIMARY KEY,
	customer_id bigint NOT NULL REFERENCES tbl_customers(id) ON UPDATE CASCADE ON DELETE CASCADE,
	address varchar(255) NOT NULL,
	last_used_at timestamptz NOT NULL,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_customer_ship_address ON tbl_customer_ship_addresses (customer_id, address);
