-- Retire the duplicate "น้ำมะพร้าว 250 ml" (#33) that SeedProducts re-created
-- on 2026-12-09 after the original had been renamed. Soft delete only, and
-- only when no bill item uses it — otherwise nothing happens.
UPDATE tbl_products p SET deleted_at = now()
WHERE p.id = 33 AND p.name = 'น้ำมะพร้าว 250 ml' AND p.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM tbl_bill_items bi WHERE bi.product_id = p.id);
