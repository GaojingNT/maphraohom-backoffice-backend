-- PENDING — not applied automatically; run by hand when decided (deferred
-- 2026-12-09). Product 28 (เนื้อควักเบ้า 1.5-1.7) was saved with unit "กก"
-- (no dot), so reports grouped by unit show it apart from every other
-- "กก." product. Changes the label only — quantities, prices and totals
-- are untouched. No row is deleted.
--
-- Idempotent (matches only rows still at 'กก'). Back up first.
BEGIN;

UPDATE tbl_products
SET unit = 'กก.', updated_at = NOW()
WHERE id = 28 AND unit = 'กก';

-- Bill items snapshot the unit; align them so unit-grouped reports merge.
UPDATE tbl_bill_items
SET unit = 'กก.'
WHERE product_id = 28 AND unit = 'กก';

-- Optional (not yet approved): trim the trailing space in the name.
-- UPDATE tbl_products SET name = btrim(name), updated_at = NOW() WHERE id = 28;

COMMIT;
