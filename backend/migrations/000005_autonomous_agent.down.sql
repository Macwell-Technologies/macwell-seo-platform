-- Rollback Phase 5 autonomous agent tables cleanly in reverse foreign-key order.

DROP TABLE IF EXISTS agent_change_impacts;
DROP TABLE IF EXISTS agent_worker_heartbeats;
DROP TABLE IF EXISTS agent_llm_usage;
DROP TABLE IF EXISTS agent_github_changes;
DROP TABLE IF EXISTS agent_decisions;
DROP TABLE IF EXISTS agent_approvals;
DROP TABLE IF EXISTS agent_task_attempts;
DROP TABLE IF EXISTS agent_tasks;
DROP TABLE IF EXISTS agent_plans;
DROP TABLE IF EXISTS agent_job_executions;
DROP TABLE IF EXISTS agent_scheduled_jobs;
DROP TABLE IF EXISTS agent_configs;
