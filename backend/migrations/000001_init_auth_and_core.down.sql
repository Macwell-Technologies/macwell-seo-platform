-- Rollback Phase 2 core tables in reverse dependency order

DROP TABLE IF EXISTS activity_logs;
DROP TABLE IF EXISTS sites;
DROP TABLE IF EXISTS app_settings;
DROP TABLE IF EXISTS user_sessions;
DROP TABLE IF EXISTS users;
