-- TokenHub branding defaults.
-- Preserve customized branding; only fill missing values or replace legacy built-in defaults.

INSERT INTO settings (key, value, updated_at)
VALUES ('site_name', 'TokenHub', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value = 'TokenHub';

INSERT INTO settings (key, value, updated_at)
VALUES ('site_subtitle', 'AI Access Gateway', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value IN (
      'Subscription to API Conversion Platform',
      'AI API Gateway',
      'AI API Gateway Platform'
   );

INSERT INTO settings (key, value, updated_at)
VALUES ('smtp_from_name', 'TokenHub', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value = 'TokenHub';

UPDATE settings
SET value = 'TokenHub',
    updated_at = NOW()
WHERE key = 'PRODUCT_NAME_PREFIX'
  AND value = 'TokenHub';
