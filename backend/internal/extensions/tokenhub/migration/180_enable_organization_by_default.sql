-- 企业空间默认开启。
-- 旧版本首次引入企业空间时默认关闭；升级后统一切换为开启，管理员仍可在系统设置中关闭。
INSERT INTO settings (key, value, updated_at)
VALUES ('organization_enabled', 'true', NOW())
ON CONFLICT (key) DO UPDATE
SET value = EXCLUDED.value,
    updated_at = EXCLUDED.updated_at;
