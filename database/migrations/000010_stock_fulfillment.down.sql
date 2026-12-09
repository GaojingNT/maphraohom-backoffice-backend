-- Intentionally a no-op: dropping these would erase stock history and
-- each bill's channel. Roll back the app instead; the extra columns and
-- table are harmless to the previous version.
SELECT 1;
