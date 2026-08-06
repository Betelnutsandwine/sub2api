-- Update only the previous built-in brand values and preserve administrator customizations.

UPDATE settings
SET value = '童木',
    updated_at = NOW()
WHERE key IN ('site_name', 'smtp_from_name', 'PRODUCT_NAME_PREFIX')
  AND BTRIM(value) = '融元';
