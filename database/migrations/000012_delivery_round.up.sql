-- Delivery rounds (รอบจัดส่ง). Applied by GORM AutoMigrate on start; kept here
-- as a record. Additive only: every existing bill keeps delivery_status NULL
-- (not tracked), so nothing from before this shows up as waiting.
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS delivery_status varchar(20) NULL;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS ship_date date NULL;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS delivery_note varchar(500) NOT NULL DEFAULT '';
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS shipped_at timestamptz NULL;
CREATE INDEX IF NOT EXISTS idx_tbl_bills_ship_date ON tbl_bills (ship_date);

CREATE TABLE IF NOT EXISTS tbl_bill_delivery_events (
	id bigserial PRIMARY KEY,
	bill_id bigint NOT NULL REFERENCES tbl_bills(id) ON UPDATE CASCADE ON DELETE CASCADE,
	action varchar(20) NOT NULL,
	from_date date NULL,
	to_date date NULL,
	note varchar(500) NOT NULL DEFAULT '',
	actor_id bigint NULL REFERENCES tbl_users(id) ON UPDATE CASCADE ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_tbl_bill_delivery_events_bill_id ON tbl_bill_delivery_events (bill_id);

-- One row (id 1) once an admin saves the settings; until then 15:00 / Sunday.
CREATE TABLE IF NOT EXISTS tbl_delivery_settings (
	id bigint PRIMARY KEY,
	supplier_cutoff varchar(5) NOT NULL,
	stock_cutoff varchar(5) NOT NULL,
	closed_weekdays varchar(20) NOT NULL DEFAULT '',
	updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_by bigint NULL
);
CREATE TABLE IF NOT EXISTS tbl_delivery_holidays (
	day date PRIMARY KEY,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- delivery:manage is added to the admin role by SeedRBAC on start.
