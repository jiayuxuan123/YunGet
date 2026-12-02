CREATE TABLE IF NOT EXISTS version_policies (
  id TEXT PRIMARY KEY,
  enabled INTEGER NOT NULL DEFAULT 0,
  platform TEXT NOT NULL DEFAULT 'all' CHECK(platform IN ('all','android','windows')),
  min_version TEXT NOT NULL DEFAULT '',
  max_version TEXT NOT NULL DEFAULT '',
  level TEXT NOT NULL DEFAULT 'optional' CHECK(level IN ('optional','warn','restrict','block','retire')),
  effective_at INTEGER NOT NULL DEFAULT 0,
  rollout_percent INTEGER NOT NULL DEFAULT 100 CHECK(rollout_percent >= 0 AND rollout_percent <= 100),
  withdraw_assets INTEGER NOT NULL DEFAULT 0,
  target_version TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL DEFAULT '',
  message TEXT NOT NULL DEFAULT '',
  download_url TEXT NOT NULL DEFAULT '',
  internal_note TEXT NOT NULL DEFAULT '',
  priority INTEGER NOT NULL DEFAULT 100,
  updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS version_policies_active ON version_policies(enabled, priority DESC, updated_at DESC);

CREATE TABLE IF NOT EXISTS policy_settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_at INTEGER NOT NULL
);
