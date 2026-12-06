CREATE INDEX IF NOT EXISTS announcements_public ON announcements(published, pinned DESC, date DESC, updated_at DESC);
DROP INDEX IF EXISTS analytics_rollup_daily_day;
DROP INDEX IF EXISTS analytics_rollup_installs_day;
DROP INDEX IF EXISTS analytics_rollup_errors_day;
DROP INDEX IF EXISTS analytics_rollup_err_inst_day;
