-- Approval of agents' bills. Applied by GORM AutoMigrate on start; kept here
-- as a record. Additive only: every existing bill becomes "approved" through
-- the column default, so past totals don't change.
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS approval_status varchar(20) NOT NULL DEFAULT 'approved';
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS approval_note varchar(500) NOT NULL DEFAULT '';
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS approved_at timestamptz NULL;
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS approved_by bigint NULL REFERENCES tbl_users(id) ON UPDATE CASCADE ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_tbl_bills_approval_status ON tbl_bills (approval_status);

CREATE TABLE IF NOT EXISTS tbl_bill_approval_events (
	id bigserial PRIMARY KEY,
	bill_id bigint NOT NULL REFERENCES tbl_bills(id) ON UPDATE CASCADE ON DELETE CASCADE,
	action varchar(20) NOT NULL,
	note varchar(500) NOT NULL DEFAULT '',
	actor_id bigint NULL REFERENCES tbl_users(id) ON UPDATE CASCADE ON DELETE SET NULL,
	created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_tbl_bill_approval_events_bill_id ON tbl_bill_approval_events (bill_id);

-- bill:approve is added to the admin role by SeedRBAC on start.

-- Bill numbers are unique per store, type and numbering year (numbering
-- restarts every January; the old index had no year and would reject the
-- first bill of a new year). Pending bills are 0/0, so only numbered bills
-- are covered. Run on every start as BillNumberIndexSQL.
ALTER TABLE tbl_bills ADD COLUMN IF NOT EXISTS number_year integer NULL;
UPDATE tbl_bills SET number_year = EXTRACT(YEAR FROM created_at)::int
WHERE number_year IS NULL AND book_no > 0;
CREATE UNIQUE INDEX IF NOT EXISTS tbl_bills_store_type_year_no_uq
	ON tbl_bills (store_id, type, number_year, book_no, receipt_no)
	WHERE deleted_at IS NULL AND book_no > 0;
DROP INDEX IF EXISTS tbl_bills_store_type_no_uq;
