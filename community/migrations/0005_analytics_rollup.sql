CREATE TABLE IF NOT EXISTS analytics_rollup_daily (
  day TEXT NOT NULL,
  app_version TEXT NOT NULL DEFAULT 'unknown',
  platform TEXT NOT NULL DEFAULT 'unknown',
  event TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'unknown',
  engine TEXT NOT NULL DEFAULT 'unknown',
  count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(day, app_version, platform, event, source, engine)
);
CREATE INDEX IF NOT EXISTS analytics_rollup_daily_day ON analytics_rollup_daily(day);

CREATE TABLE IF NOT EXISTS analytics_rollup_installs (
  day TEXT NOT NULL,
  app_version TEXT NOT NULL DEFAULT 'unknown',
  platform TEXT NOT NULL DEFAULT 'unknown',
  install_hash TEXT NOT NULL,
  PRIMARY KEY(day, app_version, platform, install_hash)
);
CREATE INDEX IF NOT EXISTS analytics_rollup_installs_day ON analytics_rollup_installs(day);

CREATE TABLE IF NOT EXISTS analytics_rollup_errors (
  day TEXT NOT NULL,
  app_version TEXT NOT NULL DEFAULT 'unknown',
  platform TEXT NOT NULL DEFAULT 'unknown',
  event TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'unknown',
  engine TEXT NOT NULL DEFAULT 'unknown',
  error TEXT NOT NULL DEFAULT 'unknown',
  http_status INTEGER NOT NULL DEFAULT 0,
  stage TEXT NOT NULL DEFAULT 'unknown',
  count INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(day, app_version, platform, event, source, engine, error, http_status, stage)
);
CREATE INDEX IF NOT EXISTS analytics_rollup_errors_day ON analytics_rollup_errors(day);

CREATE TABLE IF NOT EXISTS analytics_rollup_error_installs (
  day TEXT NOT NULL,
  app_version TEXT NOT NULL DEFAULT 'unknown',
  event TEXT NOT NULL,
  source TEXT NOT NULL DEFAULT 'unknown',
  engine TEXT NOT NULL DEFAULT 'unknown',
  error TEXT NOT NULL DEFAULT 'unknown',
  http_status INTEGER NOT NULL DEFAULT 0,
  stage TEXT NOT NULL DEFAULT 'unknown',
  install_hash TEXT NOT NULL,
  PRIMARY KEY(day, app_version, event, source, engine, error, http_status, stage, install_hash)
);
CREATE INDEX IF NOT EXISTS analytics_rollup_err_inst_day ON analytics_rollup_error_installs(day);
