-- Intentionally a no-op. Dropping these columns would erase who created
-- customers and who edited/cancelled bills, and the agent targets — data
-- that can't be rebuilt. Roll back the app instead; the extra columns and
-- table are harmless to the previous version.
SELECT 1;
