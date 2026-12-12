-- Not run automatically. Dropping these loses company/ship-to details on bills.
DROP TABLE IF EXISTS tbl_customer_ship_addresses;
ALTER TABLE tbl_customers DROP COLUMN IF EXISTS tax_id, DROP COLUMN IF EXISTS company_name;
ALTER TABLE tbl_bills DROP COLUMN IF EXISTS ship_address, DROP COLUMN IF EXISTS customer_tax_id, DROP COLUMN IF EXISTS customer_company_name;
