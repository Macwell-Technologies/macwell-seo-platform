-- Rollback Phase 3 OAuth states, sync cursors, and quota tables

DROP TABLE IF EXISTS api_quota_usage;
DROP TABLE IF EXISTS sync_cursors;
DROP TABLE IF EXISTS oauth_states;
