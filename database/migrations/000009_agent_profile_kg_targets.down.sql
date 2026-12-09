-- Intentionally a no-op. Dropping these columns would erase targets,
-- personal details and who created each agent — data that can't be
-- rebuilt. Roll back the app instead; the extra columns are harmless to the
-- previous version (except that it still shows targets in baht, which are
-- now empty).
SELECT 1;
