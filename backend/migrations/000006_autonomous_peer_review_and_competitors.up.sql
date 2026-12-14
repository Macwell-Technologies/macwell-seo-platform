ALTER TABLE agent_configs
    ADD COLUMN auto_merge_low_risk_pr BOOLEAN NOT NULL DEFAULT FALSE AFTER require_pr_for_changes,
    ADD COLUMN require_peer_review BOOLEAN NOT NULL DEFAULT TRUE AFTER auto_merge_low_risk_pr,
    ADD COLUMN auto_discover_competitors BOOLEAN NOT NULL DEFAULT TRUE AFTER require_peer_review;

ALTER TABLE agent_github_changes
    ADD COLUMN reviewer_model VARCHAR(128) NOT NULL DEFAULT '' AFTER validation_output,
    ADD COLUMN reviewer_verdict VARCHAR(32) NOT NULL DEFAULT '' AFTER reviewer_model,
    ADD COLUMN reviewer_notes TEXT NULL AFTER reviewer_verdict,
    ADD COLUMN merged_commit_sha VARCHAR(64) NOT NULL DEFAULT '' AFTER commit_sha;
