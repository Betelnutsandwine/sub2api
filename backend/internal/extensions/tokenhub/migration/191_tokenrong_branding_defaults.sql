-- Replace legacy built-in branding while preserving administrator customizations.

INSERT INTO settings (key, value, updated_at)
VALUES ('site_name', '童木', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value IN ('TokenHub', 'Sub2API');

INSERT INTO settings (key, value, updated_at)
VALUES ('site_subtitle', 'TokenRong', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value IN (
      'AI Access Gateway',
      'Subscription to API Conversion Platform',
      'AI API Gateway',
      'AI API Gateway Platform'
   );

INSERT INTO settings (key, value, updated_at)
VALUES ('smtp_from_name', '童木', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = NOW()
WHERE BTRIM(settings.value) = ''
   OR settings.value IN ('TokenHub', 'Sub2API');

UPDATE settings
SET value = '童木',
    updated_at = NOW()
WHERE key = 'PRODUCT_NAME_PREFIX'
  AND value IN ('TokenHub', 'Sub2API');
