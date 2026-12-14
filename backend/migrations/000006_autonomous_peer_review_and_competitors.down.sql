ALTER TABLE agent_github_changes
    DROP COLUMN merged_commit_sha,
    DROP COLUMN reviewer_notes,
    DROP COLUMN reviewer_verdict,
    DROP COLUMN reviewer_model;

ALTER TABLE agent_configs
    DROP COLUMN auto_discover_competitors,
    DROP COLUMN require_peer_review,
    DROP COLUMN auto_merge_low_risk_pr;
