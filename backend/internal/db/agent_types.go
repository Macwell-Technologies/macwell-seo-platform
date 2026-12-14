package db

import "time"

// AgentConfigInput holds defaults when initializing per-site autonomous agent config.
type AgentConfigInput struct {
	Enabled                 bool
	AutoExecuteLowRisk      bool
	AllowMediumRiskAuto     bool
	RequirePRForChanges     bool
	AutoMergeLowRiskPR      bool
	RequirePeerReview       bool
	AutoDiscoverCompetitors bool
	AuthorizedRepoOwner     string
	AuthorizedRepoName      string
	BaseBranch              string
	Timezone                string
	MaxConcurrentTasks      uint8
	MaxDailyGitHubChanges   uint16
	MemorySoftLimitMB       uint32
	CPULoadThreshold        float64
	AllowedAutoCategories   string
	QuietHoursJSON          string
}

// AgentConfigUpdate describes mutable configuration updates authorized by admins.
type AgentConfigUpdate struct {
	Enabled                 *bool    `json:"enabled"`
	AutoExecuteLowRisk      *bool    `json:"auto_execute_low_risk"`
	AllowMediumRiskAuto     *bool    `json:"allow_medium_risk_auto"`
	RequirePRForChanges     *bool    `json:"require_pr_for_changes"`
	AutoMergeLowRiskPR      *bool    `json:"auto_merge_low_risk_pr"`
	RequirePeerReview       *bool    `json:"require_peer_review"`
	AutoDiscoverCompetitors *bool    `json:"auto_discover_competitors"`
	AuthorizedRepoOwner     *string  `json:"authorized_repo_owner"`
	AuthorizedRepoName      *string  `json:"authorized_repo_name"`
	BaseBranch              *string  `json:"base_branch"`
	Timezone                *string  `json:"timezone"`
	MaxConcurrentTasks      *uint8   `json:"max_concurrent_tasks"`
	MaxDailyGitHubChanges   *uint16  `json:"max_daily_github_changes"`
	MemorySoftLimitMB       *uint32  `json:"memory_soft_limit_mb"`
	CPULoadThreshold        *float64 `json:"cpu_load_threshold"`
	AllowedAutoCategories   *string  `json:"allowed_auto_categories_json"`
}

// AgentConfigRecord mirrors agent_configs.
type AgentConfigRecord struct {
	ID                      uint64    `json:"id"`
	SiteID                  uint64    `json:"site_id"`
	Enabled                 bool      `json:"enabled"`
	AutoExecuteLowRisk      bool      `json:"auto_execute_low_risk"`
	AllowMediumRiskAuto     bool      `json:"allow_medium_risk_auto"`
	RequirePRForChanges     bool      `json:"require_pr_for_changes"`
	AutoMergeLowRiskPR      bool      `json:"auto_merge_low_risk_pr"`
	RequirePeerReview       bool      `json:"require_peer_review"`
	AutoDiscoverCompetitors bool      `json:"auto_discover_competitors"`
	AuthorizedRepoOwner     string    `json:"authorized_repo_owner"`
	AuthorizedRepoName      string    `json:"authorized_repo_name"`
	BaseBranch              string    `json:"base_branch"`
	Timezone                string    `json:"timezone"`
	MaxConcurrentTasks      uint8     `json:"max_concurrent_tasks"`
	MaxDailyGitHubChanges   uint16    `json:"max_daily_github_changes"`
	MemorySoftLimitMB       uint32    `json:"memory_soft_limit_mb"`
	CPULoadThreshold        float64   `json:"cpu_load_threshold"`
	AllowedAutoCategories   string    `json:"allowed_auto_categories_json"`
	QuietHoursJSON          string    `json:"quiet_hours_json,omitempty"`
	UpdatedBy               *uint64   `json:"updated_by,omitempty"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}

// AgentScheduledJobInput defines a default persistent schedule.
type AgentScheduledJobInput struct {
	JobKey         string
	DisplayName    string
	Description    string
	Cadence        string
	ScheduleSpec   string
	Timezone       string
	IsEnabled      bool
	Priority       uint8
	TimeoutSeconds uint32
	MaxRetries     uint8
	NextRunAt      time.Time
}

// AgentScheduledJobRecord mirrors agent_scheduled_jobs.
type AgentScheduledJobRecord struct {
	ID             uint64     `json:"id"`
	SiteID         uint64     `json:"site_id"`
	JobKey         string     `json:"job_key"`
	DisplayName    string     `json:"display_name"`
	Description    string     `json:"description"`
	Cadence        string     `json:"cadence"`
	ScheduleSpec   string     `json:"schedule_spec"`
	Timezone       string     `json:"timezone"`
	IsEnabled      bool       `json:"is_enabled"`
	Priority       uint8      `json:"priority"`
	TimeoutSeconds uint32     `json:"timeout_seconds"`
	MaxRetries     uint8      `json:"max_retries"`
	LastRunAt      *time.Time `json:"last_run_at,omitempty"`
	LastSuccessAt  *time.Time `json:"last_success_at,omitempty"`
	NextRunAt      time.Time  `json:"next_run_at"`
	LastStatus     string     `json:"last_status"`
	LastSummary    string     `json:"last_summary"`
	LockOwner      string     `json:"lock_owner,omitempty"`
	LockedUntil    *time.Time `json:"locked_until,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// AgentJobExecutionInput creates a row in agent_job_executions.
type AgentJobExecutionInput struct {
	JobID       uint64
	SiteID      uint64
	JobKey      string
	TriggerType string
	Status      string
	WorkerID    string
	Attempt     uint8
	Notes       string
}

// AgentJobExecutionRecord mirrors agent_job_executions.
type AgentJobExecutionRecord struct {
	ID           uint64     `json:"id"`
	JobID        uint64     `json:"job_id"`
	SiteID       uint64     `json:"site_id"`
	JobKey       string     `json:"job_key"`
	TriggerType  string     `json:"trigger_type"`
	Status       string     `json:"status"`
	WorkerID     string     `json:"worker_id"`
	Attempt      uint8      `json:"attempt"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at,omitempty"`
	DurationMS   uint32     `json:"duration_ms"`
	SummaryJSON  string     `json:"summary_json,omitempty"`
	Notes        string     `json:"notes"`
	ErrorMessage string     `json:"error_message,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// AgentPlanInput stores an improvement plan in agent_plans.
type AgentPlanInput struct {
	SiteID               uint64
	PlanType             string
	Title                string
	Summary              string
	ObjectivesJSON       string
	TasksGenerated       uint32
	EvidenceSnapshotJSON string
	GeneratedBy          string
}

// AgentPlanRecord mirrors agent_plans.
type AgentPlanRecord struct {
	ID                   uint64    `json:"id"`
	SiteID               uint64    `json:"site_id"`
	PlanType             string    `json:"plan_type"`
	Title                string    `json:"title"`
	Summary              string    `json:"summary"`
	ObjectivesJSON       string    `json:"objectives_json,omitempty"`
	TasksGenerated       uint32    `json:"tasks_generated"`
	EvidenceSnapshotJSON string    `json:"evidence_snapshot_json,omitempty"`
	GeneratedBy          string    `json:"generated_by"`
	Status               string    `json:"status"`
	CreatedAt            time.Time `json:"created_at"`
}

// AgentTaskInput creates an idempotent task in agent_tasks.
type AgentTaskInput struct {
	SiteID                 uint64
	PlanID                 *uint64
	IdempotencyKey         string
	SourceType             string
	SourceRefID            *uint64
	ActionCategory         string
	Title                  string
	Description            string
	Evidence               string
	ObservedFactsJSON      string
	CalculatedMetricsJSON  string
	HeuristicNotes         string
	AISuggestion           string
	AffectedURLsJSON       string
	ExpectedBenefit        string
	Confidence             float64
	Severity               string
	PriorityScore          float64
	EstimatedEffort        string
	RiskLevel              string
	RequiredPermission     string
	ProposedActionJSON     string
	ValidationCriteriaJSON string
	RollbackPlan           string
	Status                 string
	MaxAttempts            uint8
	CreatedBy              *uint64
}

// AgentTaskFilter queries agent_tasks with pagination.
type AgentTaskFilter struct {
	SiteID    uint64
	Status    string
	RiskLevel string
	Limit     int
	Offset    int
}

// AgentTaskRecord mirrors agent_tasks.
type AgentTaskRecord struct {
	ID                     uint64     `json:"id"`
	SiteID                 uint64     `json:"site_id"`
	PlanID                 *uint64    `json:"plan_id,omitempty"`
	IdempotencyKey         string     `json:"idempotency_key"`
	SourceType             string     `json:"source_type"`
	SourceRefID            *uint64    `json:"source_ref_id,omitempty"`
	ActionCategory         string     `json:"action_category"`
	Title                  string     `json:"title"`
	Description            string     `json:"description"`
	Evidence               string     `json:"evidence"`
	ObservedFactsJSON      string     `json:"observed_facts_json,omitempty"`
	CalculatedMetricsJSON  string     `json:"calculated_metrics_json,omitempty"`
	HeuristicNotes         string     `json:"heuristic_notes,omitempty"`
	AISuggestion           string     `json:"ai_suggestion,omitempty"`
	AffectedURLsJSON       string     `json:"affected_urls_json,omitempty"`
	ExpectedBenefit        string     `json:"expected_benefit"`
	Confidence             float64    `json:"confidence"`
	Severity               string     `json:"severity"`
	PriorityScore          float64    `json:"priority_score"`
	EstimatedEffort        string     `json:"estimated_effort"`
	RiskLevel              string     `json:"risk_level"`
	RequiredPermission     string     `json:"required_permission"`
	ProposedActionJSON     string     `json:"proposed_action_json,omitempty"`
	ValidationCriteriaJSON string     `json:"validation_criteria_json,omitempty"`
	RollbackPlan           string     `json:"rollback_plan"`
	Status                 string     `json:"status"`
	PreClaimStatus         string     `json:"-"`
	AttemptCount           uint8      `json:"attempt_count"`
	MaxAttempts            uint8      `json:"max_attempts"`
	NextAttemptAt          time.Time  `json:"next_attempt_at"`
	LockedBy               string     `json:"locked_by,omitempty"`
	LockedUntil            *time.Time `json:"locked_until,omitempty"`
	LastError              string     `json:"last_error,omitempty"`
	CreatedBy              *uint64    `json:"created_by,omitempty"`
	StartedAt              *time.Time `json:"started_at,omitempty"`
	CompletedAt            *time.Time `json:"completed_at,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

// AgentTaskAttemptRecord mirrors agent_task_attempts.
type AgentTaskAttemptRecord struct {
	ID             uint64     `json:"id"`
	TaskID         uint64     `json:"task_id"`
	AttemptNumber  uint8      `json:"attempt_number"`
	WorkerID       string     `json:"worker_id"`
	Status         string     `json:"status"`
	BackoffSeconds uint32     `json:"backoff_seconds"`
	ErrorMessage   string     `json:"error_message,omitempty"`
	DetailsJSON    string     `json:"details_json,omitempty"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
}

// AgentApprovalInput creates an approval request.
type AgentApprovalInput struct {
	SiteID         uint64
	TaskID         uint64
	ApprovalNonce  string
	Title          string
	RiskLevel      string
	ActionCategory string
	Evidence       string
	ProposedDiff   string
	ExpectedImpact string
	RollbackPlan   string
	ExpiresAt      *time.Time
}

// AgentApprovalRecord mirrors agent_approvals.
type AgentApprovalRecord struct {
	ID             uint64     `json:"id"`
	SiteID         uint64     `json:"site_id"`
	TaskID         uint64     `json:"task_id"`
	ApprovalNonce  string     `json:"approval_nonce"`
	Title          string     `json:"title"`
	RiskLevel      string     `json:"risk_level"`
	ActionCategory string     `json:"action_category"`
	Evidence       string     `json:"evidence"`
	ProposedDiff   string     `json:"proposed_diff,omitempty"`
	ExpectedImpact string     `json:"expected_impact"`
	RollbackPlan   string     `json:"rollback_plan"`
	Status         string     `json:"status"`
	RequestedAt    time.Time  `json:"requested_at"`
	DecidedBy      *uint64    `json:"decided_by,omitempty"`
	DecisionNote   string     `json:"decision_note,omitempty"`
	DecidedAt      *time.Time `json:"decided_at,omitempty"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty"`
}

// AgentDecisionInput records an immutable agent or human decision.
type AgentDecisionInput struct {
	SiteID                uint64
	TaskID                *uint64
	JobExecutionID        *uint64
	DecisionType          string
	Outcome               string
	Rationale             string
	ObservedFactsJSON     string
	CalculatedMetricsJSON string
	HeuristicInputsJSON   string
	AIInputsJSON          string
	PolicyRule            string
	RiskLevel             string
	ActorType             string
	ActorUserID           *uint64
}

// AgentDecisionRecord mirrors agent_decisions.
type AgentDecisionRecord struct {
	ID                    uint64    `json:"id"`
	SiteID                uint64    `json:"site_id"`
	TaskID                *uint64   `json:"task_id,omitempty"`
	JobExecutionID        *uint64   `json:"job_execution_id,omitempty"`
	DecisionType          string    `json:"decision_type"`
	Outcome               string    `json:"outcome"`
	Rationale             string    `json:"rationale"`
	ObservedFactsJSON     string    `json:"observed_facts_json,omitempty"`
	CalculatedMetricsJSON string    `json:"calculated_metrics_json,omitempty"`
	HeuristicInputsJSON   string    `json:"heuristic_inputs_json,omitempty"`
	AIInputsJSON          string    `json:"ai_inputs_json,omitempty"`
	PolicyRule            string    `json:"policy_rule"`
	RiskLevel             string    `json:"risk_level"`
	ActorType             string    `json:"actor_type"`
	ActorUserID           *uint64   `json:"actor_user_id,omitempty"`
	CreatedAt             time.Time `json:"created_at"`
}

// GitHubChangeInput stores a controlled code change record.
type GitHubChangeInput struct {
	SiteID             uint64
	TaskID             *uint64
	ApprovalID         *uint64
	RepoOwner          string
	RepoName           string
	BaseBranch         string
	BranchName         string
	CommitSHA          string
	MergedCommitSHA    string
	RollbackCommitSHA  string
	PRNumber           *uint32
	PRURL              string
	ChangedFilesJSON   string
	DiffSummary        string
	ValidationOutput   string
	ReviewerModel      string
	ReviewerVerdict    string
	ReviewerNotes      string
	CIStatus           string
	DeploymentStatus   string
	VerificationNotes  string
	BeforeSnapshotJSON string
	AfterSnapshotJSON  string
	VerifiedAt         *time.Time
}

// GitHubChangeRecord mirrors agent_github_changes.
type GitHubChangeRecord struct {
	ID                 uint64     `json:"id"`
	SiteID             uint64     `json:"site_id"`
	TaskID             *uint64    `json:"task_id,omitempty"`
	ApprovalID         *uint64    `json:"approval_id,omitempty"`
	RepoOwner          string     `json:"repo_owner"`
	RepoName           string     `json:"repo_name"`
	BaseBranch         string     `json:"base_branch"`
	BranchName         string     `json:"branch_name"`
	CommitSHA          string     `json:"commit_sha"`
	MergedCommitSHA    string     `json:"merged_commit_sha,omitempty"`
	RollbackCommitSHA  string     `json:"rollback_commit_sha"`
	PRNumber           *uint32    `json:"pr_number,omitempty"`
	PRURL              string     `json:"pr_url"`
	ChangedFilesJSON   string     `json:"changed_files_json,omitempty"`
	DiffSummary        string     `json:"diff_summary,omitempty"`
	ValidationOutput   string     `json:"validation_output,omitempty"`
	ReviewerModel      string     `json:"reviewer_model,omitempty"`
	ReviewerVerdict    string     `json:"reviewer_verdict,omitempty"`
	ReviewerNotes      string     `json:"reviewer_notes,omitempty"`
	CIStatus           string     `json:"ci_status"`
	DeploymentStatus   string     `json:"deployment_status"`
	VerificationNotes  string     `json:"verification_notes"`
	BeforeSnapshotJSON string     `json:"before_snapshot_json,omitempty"`
	AfterSnapshotJSON  string     `json:"after_snapshot_json,omitempty"`
	VerifiedAt         *time.Time `json:"verified_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// LLMUsageInput records a LiteLLM request attempt and cost telemetry.
type LLMUsageInput struct {
	SiteID           *uint64
	UsageDate        time.Time
	ProviderModel    string
	Purpose          string
	PromptTokens     uint32
	CompletionTokens uint32
	TotalTokens      uint32
	EstimatedCostUSD float64
	UsedFallback     bool
	Status           string
	LatencyMS        uint32
	ErrorMessage     string
}

// LLMUsageSummary aggregates daily LiteLLM token and spend tracking.
type LLMUsageSummary struct {
	UsageDate        string  `json:"usage_date"`
	RequestsTotal    uint64  `json:"requests_total"`
	TotalTokens      uint64  `json:"total_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	ErrorsCount      uint64  `json:"errors_count"`
}

// WorkerHeartbeatRecord mirrors agent_worker_heartbeats.
type WorkerHeartbeatRecord struct {
	WorkerID        string     `json:"worker_id"`
	Status          string     `json:"status"`
	CurrentActivity string     `json:"current_activity"`
	HeapAllocMB     float64    `json:"heap_alloc_mb"`
	SysMemMB        float64    `json:"sys_mem_mb"`
	Goroutines      uint32     `json:"goroutines"`
	CPULoad1M       float64    `json:"cpu_load_1m"`
	MemoryPressure  bool       `json:"memory_pressure"`
	LastError       string     `json:"last_error,omitempty"`
	StartedAt       time.Time  `json:"started_at"`
	LastHeartbeatAt time.Time  `json:"last_heartbeat_at"`
	StoppedAt       *time.Time `json:"stopped_at,omitempty"`
}

// ChangeImpactInput creates a post-deploy monitoring row.
type ChangeImpactInput struct {
	SiteID               uint64
	ChangeID             uint64
	TaskID               *uint64
	TargetURL            string
	EvaluationWindowDays uint32
	BaselineSnapshotJSON string
	Notes                string
}

// ChangeImpactRecord mirrors agent_change_impacts.
type ChangeImpactRecord struct {
	ID                   uint64     `json:"id"`
	SiteID               uint64     `json:"site_id"`
	ChangeID             uint64     `json:"change_id"`
	TaskID               *uint64    `json:"task_id,omitempty"`
	TargetURL            string     `json:"target_url"`
	EvaluationWindowDays uint32     `json:"evaluation_window_days"`
	BaselineSnapshotJSON string     `json:"baseline_snapshot_json,omitempty"`
	ObservedSnapshotJSON string     `json:"observed_snapshot_json,omitempty"`
	GSCBeforeJSON        string     `json:"gsc_before_json,omitempty"`
	GSCAfterJSON         string     `json:"gsc_after_json,omitempty"`
	RegressionDetected   bool       `json:"regression_detected"`
	Outcome              string     `json:"outcome"`
	Notes                string     `json:"notes"`
	EvaluatedAt          *time.Time `json:"evaluated_at,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
}
