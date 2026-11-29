package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Channel monitor V2 active probe ("主动检测"). V2 is passive: it aggregates
// real traffic, so a group/model with no users for a while shows empty cells.
// When enabled, the probe sends one minimal request (max_tokens=1) for each
// configured target that had no real traffic during the probe interval. It is
// a separate, low-token implementation: it shares nothing with the V1 monitor
// (no challenge prompt, no direct provider calls). Requests go through this
// server's own gateway with the probe account's managed keys, so routing,
// accounts and billing are exactly those of real users.

const (
	ChannelMonitorV2ProbeOutcomeOK    = "ok"
	ChannelMonitorV2ProbeOutcomeFail  = "fail"
	ChannelMonitorV2ProbeOutcomeSetup = "setup"

	ChannelMonitorV2ProbeTriggerSchedule = "schedule"
	ChannelMonitorV2ProbeTriggerManual   = "manual"

	// ChannelMonitorV2ProbeKeyNamePrefix names the managed keys created for
	// the probe account, one per probed group.
	ChannelMonitorV2ProbeKeyNamePrefix = "[渠道探测] 分组 #"

	ChannelMonitorV2ProbeMaxTargets      = 50
	channelMonitorV2ProbeDefaultInterval = 5
	channelMonitorV2ProbeRetention       = 35 * 24 * time.Hour
	channelMonitorV2ProbeLockKey         = "channel-monitor-v2-active-probe"
	channelMonitorV2ProbeTimeout         = 60 * time.Second
	channelMonitorV2ProbeConcurrency     = 4
	channelMonitorV2ProbeTick            = time.Minute
	channelMonitorV2ProbePrompt          = "hi"
	channelMonitorV2ProbeMaxTokens       = 1
	channelMonitorV2ProbeUserAgent       = "sub2api-channel-probe/1"
	channelMonitorV2ProbeRecentPerTarget = 12
)

// ChannelMonitorV2ProbeIntervals are the selectable probe intervals (minutes).
// 5 fills every cell of the 90-minute view; larger values cost less.
var ChannelMonitorV2ProbeIntervals = []int{5, 10, 15, 30, 60}

var (
	ErrChannelMonitorV2ProbeInvalidConfig  = errors.New("invalid channel monitor v2 probe config")
	ErrChannelMonitorV2ProbeConfigConflict = errors.New("channel monitor v2 probe config was modified")
	ErrChannelMonitorV2ProbeUnavailable    = errors.New("channel monitor v2 active probe is not available")
)

type ChannelMonitorV2ProbeTarget struct {
	GroupID int64  `json:"group_id"`
	Model   string `json:"model"`
}

type ChannelMonitorV2ProbeConfig struct {
	Version         int    `json:"version"`
	Enabled         bool   `json:"enabled"`
	IntervalMinutes int    `json:"interval_minutes"`
	ProbeUserID     *int64 `json:"probe_user_id"`
	// MarkResults shows probe-coloured cells with a marker and probe lines;
	// when false they are displayed like any other monitor data.
	MarkResults bool                          `json:"mark_results"`
	Targets     []ChannelMonitorV2ProbeTarget `json:"targets"`
	UpdatedAt   time.Time                     `json:"updated_at"`
	UpdatedBy   *int64                        `json:"updated_by,omitempty"`
}

type ChannelMonitorV2ProbeResult struct {
	ID             int64     `json:"id"`
	BucketStart    time.Time `json:"bucket_start"`
	CreatedAt      time.Time `json:"created_at"`
	Platform       string    `json:"platform"`
	GroupID        int64     `json:"group_id"`
	Model          string    `json:"model"`
	Trigger        string    `json:"trigger"`
	Outcome        string    `json:"outcome"`
	UpstreamState  string    `json:"upstream_state"`
	HTTPStatus     *int      `json:"http_status,omitempty"`
	UpstreamStatus *int      `json:"upstream_status,omitempty"`
	ErrorCategory  string    `json:"error_category,omitempty"`
	ErrorMessage   string    `json:"error_message,omitempty"`
	TTFTMs         *int      `json:"ttft_ms,omitempty"`
	DurationMs     *int      `json:"duration_ms,omitempty"`
	InputTokens    int       `json:"input_tokens"`
	OutputTokens   int       `json:"output_tokens"`
}

// ChannelMonitorV2ProbeSummary aggregates probe results of one cell, row or
// window. Setup results (probe account / target misconfiguration) never count
// toward channel health and are only reported to admins.
type ChannelMonitorV2ProbeSummary struct {
	Count         int64      `json:"count"`
	Success       int64      `json:"success"`
	Failure       int64      `json:"failure"`
	Setup         int64      `json:"setup,omitempty"`
	Status        string     `json:"status"`
	AvgTTFTMs     *float64   `json:"avg_ttft_ms,omitempty"`
	AvgDurationMs *float64   `json:"avg_duration_ms,omitempty"`
	LastAt        *time.Time `json:"last_at,omitempty"`
	LastOutcome   string     `json:"last_outcome,omitempty"`
	LastCategory  string     `json:"last_category,omitempty"`
	// Marked mirrors ChannelMonitorV2ProbeConfig.MarkResults for the UI.
	Marked bool `json:"marked"`
}

// ChannelMonitorV2ProbeAccumulator builds a summary from results.
type ChannelMonitorV2ProbeAccumulator struct {
	success, failure, setup int64
	ttftSum, ttftCount      int64
	durationSum, durCount   int64
	lastAt                  time.Time
	lastOutcome             string
	lastCategory            string
}

func (a *ChannelMonitorV2ProbeAccumulator) Add(outcome string, ttftMs, durationMs *int, at time.Time, category string) {
	var ttftSum, ttftCount, durationSum, durationCount int64
	if ttftMs != nil {
		ttftSum, ttftCount = int64(*ttftMs), 1
	}
	if durationMs != nil {
		durationSum, durationCount = int64(*durationMs), 1
	}
	a.AddAggregate(outcome, 1, ttftSum, ttftCount, durationSum, durationCount, at, category)
}

// AddAggregate adds count results of one outcome with their latency sums
// (repository aggregates). Setup results carry no channel latency.
func (a *ChannelMonitorV2ProbeAccumulator) AddAggregate(outcome string, count, ttftSum, ttftCount, durationSum, durationCount int64, at time.Time, category string) {
	if a == nil || count <= 0 {
		return
	}
	switch outcome {
	case ChannelMonitorV2ProbeOutcomeOK:
		a.success += count
	case ChannelMonitorV2ProbeOutcomeFail:
		a.failure += count
	default:
		a.setup += count
	}
	if outcome != ChannelMonitorV2ProbeOutcomeSetup {
		a.ttftSum += ttftSum
		a.ttftCount += ttftCount
		a.durationSum += durationSum
		a.durCount += durationCount
	}
	if at.After(a.lastAt) {
		a.lastAt, a.lastOutcome, a.lastCategory = at, outcome, category
	}
}

func (a *ChannelMonitorV2ProbeAccumulator) Merge(other *ChannelMonitorV2ProbeAccumulator) {
	if a == nil || other == nil {
		return
	}
	a.success += other.success
	a.failure += other.failure
	a.setup += other.setup
	a.ttftSum += other.ttftSum
	a.ttftCount += other.ttftCount
	a.durationSum += other.durationSum
	a.durCount += other.durCount
	if other.lastAt.After(a.lastAt) {
		a.lastAt, a.lastOutcome, a.lastCategory = other.lastAt, other.lastOutcome, other.lastCategory
	}
}

func (a *ChannelMonitorV2ProbeAccumulator) Empty() bool {
	return a == nil || a.success+a.failure+a.setup == 0
}

// Summary renders the accumulator. Non-admin summaries drop setup results
// entirely (they describe the probe account, not the channel).
func (a *ChannelMonitorV2ProbeAccumulator) Summary(admin bool) *ChannelMonitorV2ProbeSummary {
	if a.Empty() {
		return nil
	}
	out := &ChannelMonitorV2ProbeSummary{Success: a.success, Failure: a.failure}
	out.Count = a.success + a.failure
	if admin {
		out.Setup = a.setup
		out.Count += a.setup
	}
	if !admin && out.Count == 0 {
		return nil
	}
	out.Status = ChannelMonitorV2ProbeStatusOf(a.success, a.failure)
	if a.ttftCount > 0 {
		value := float64(a.ttftSum) / float64(a.ttftCount)
		out.AvgTTFTMs = &value
	}
	if a.durCount > 0 {
		value := float64(a.durationSum) / float64(a.durCount)
		out.AvgDurationMs = &value
	}
	if !a.lastAt.IsZero() && (admin || a.lastOutcome != ChannelMonitorV2ProbeOutcomeSetup) {
		at := a.lastAt
		out.LastAt = &at
		out.LastOutcome = a.lastOutcome
		out.LastCategory = a.lastCategory
	}
	return out
}

// ChannelMonitorV2ProbeStatusOf maps probe counts to a health band.
func ChannelMonitorV2ProbeStatusOf(success, failure int64) string {
	switch {
	case success+failure == 0:
		return "unknown"
	case failure == 0:
		return "healthy"
	case success == 0:
		return "critical"
	default:
		return "warning"
	}
}

// ChannelMonitorV2ProbeTargetStatus is one target on the admin status page.
type ChannelMonitorV2ProbeTargetStatus struct {
	GroupID   int64                         `json:"group_id"`
	GroupName string                        `json:"group_name,omitempty"`
	Platform  string                        `json:"platform,omitempty"`
	Model     string                        `json:"model"`
	Last      *ChannelMonitorV2ProbeResult  `json:"last,omitempty"`
	Recent    []ChannelMonitorV2ProbeResult `json:"recent"`
	Summary   *ChannelMonitorV2ProbeSummary `json:"summary_24h,omitempty"`
	NextDueAt *time.Time                    `json:"next_due_at,omitempty"`
}

type ChannelMonitorV2ProbeStatus struct {
	Config               ChannelMonitorV2ProbeConfig         `json:"config"`
	Active               bool                                `json:"active"`
	InactiveReason       string                              `json:"inactive_reason,omitempty"`
	Intervals            []int                               `json:"intervals"`
	Targets              []ChannelMonitorV2ProbeTargetStatus `json:"targets"`
	MaxDailyProbes       int                                 `json:"max_daily_probes"`
	ProbeKeyNamePrefix   string                              `json:"probe_key_name_prefix"`
	LastTickAt           *time.Time                          `json:"last_tick_at,omitempty"`
	MaxOutputTokens      int                                 `json:"max_output_tokens"`
	ProbePrompt          string                              `json:"probe_prompt"`
	PassiveIdleThreshold int                                 `json:"passive_idle_threshold_minutes"`
}

type ChannelMonitorV2ProbeGroupInfo struct {
	Name     string
	Platform string
	Active   bool
}

type ChannelMonitorV2ProbeRepository interface {
	GetConfig(ctx context.Context) (*ChannelMonitorV2ProbeConfig, error)
	UpdateConfig(ctx context.Context, cfg ChannelMonitorV2ProbeConfig, expectedVersion int) (*ChannelMonitorV2ProbeConfig, error)
	InsertResult(ctx context.Context, result *ChannelMonitorV2ProbeResult) (int64, error)
	// LatestByTarget returns each target's newest result created after since.
	LatestByTarget(ctx context.Context, since time.Time) (map[ChannelMonitorV2ProbeTarget]ChannelMonitorV2ProbeResult, error)
	// RecentByTarget returns up to perTarget newest results per target after since.
	RecentByTarget(ctx context.Context, since time.Time, perTarget int) (map[ChannelMonitorV2ProbeTarget][]ChannelMonitorV2ProbeResult, error)
	// HasRealTraffic reports usage or error rows of other users for the target since.
	HasRealTraffic(ctx context.Context, groupID int64, model string, since time.Time, excludeUserID int64) (bool, error)
	FindManagedKeyID(ctx context.Context, userID, groupID int64, name string) (int64, error)
	GroupInfo(ctx context.Context, ids []int64) (map[int64]ChannelMonitorV2ProbeGroupInfo, error)
	Prune(ctx context.Context, before time.Time) (int64, error)
	OverlayMatrix(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, matrix *ChannelMonitorV2Matrix, admin bool) error
	OverlayModels(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, list *ChannelMonitorV2List[ChannelMonitorV2ModelRow], admin bool) error
	OverlaySnapshot(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, snap *ChannelMonitorV2Snapshot, admin bool) error
}

// channelMonitorV2ProbeKeyStore is the APIKeyService subset the probe needs.
type channelMonitorV2ProbeKeyStore interface {
	GetByID(ctx context.Context, id int64) (*APIKey, error)
	Create(ctx context.Context, userID int64, req CreateAPIKeyRequest) (*APIKey, error)
}

// ChannelMonitorV2ProbeOptions are host ports injected by the composition root.
type ChannelMonitorV2ProbeOptions struct {
	// BaseURL returns this server's own gateway origin (loopback).
	BaseURL func() string
	// LoopbackHeaders adds host-required headers (CDN origin secret).
	LoopbackHeaders func(http.Header)
	// GroupModels lists the models schedulable in a group (target picker).
	GroupModels func(ctx context.Context, groupID int64, platform string) []string
	HTTPClient  *http.Client
}

type ChannelMonitorV2ProbeService struct {
	repo       ChannelMonitorV2ProbeRepository
	v2Repo     ChannelMonitorV2Repository
	settings   channelMonitorRuntimeReader
	keys       channelMonitorV2ProbeKeyStore
	leaderDB   *sql.DB
	opts       ChannelMonitorV2ProbeOptions
	instanceID string
	now        func() time.Time

	mu             sync.Mutex
	cachedConfig   *ChannelMonitorV2ProbeConfig
	cachedConfigAt time.Time
	keyCache       map[channelMonitorV2ProbeKeyRef]channelMonitorV2ProbeKey
	nextCheck      map[ChannelMonitorV2ProbeTarget]time.Time
	lastTickAt     time.Time
	lastPrune      time.Time

	stopCh    chan struct{}
	startOnce sync.Once
	stopOnce  sync.Once
	kickCh    chan struct{}
}

type channelMonitorV2ProbeKeyRef struct {
	userID, groupID int64
}

type channelMonitorV2ProbeKey struct {
	key      string
	platform string
}

func NewChannelMonitorV2ProbeService(repo ChannelMonitorV2ProbeRepository, v2Repo ChannelMonitorV2Repository, settings channelMonitorRuntimeReader, keys channelMonitorV2ProbeKeyStore, leaderDB *sql.DB, opts ChannelMonitorV2ProbeOptions) *ChannelMonitorV2ProbeService {
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{}
	}
	return &ChannelMonitorV2ProbeService{
		repo:       repo,
		v2Repo:     v2Repo,
		settings:   settings,
		keys:       keys,
		leaderDB:   leaderDB,
		opts:       opts,
		instanceID: uuid.NewString(),
		now:        time.Now,
		keyCache:   make(map[channelMonitorV2ProbeKeyRef]channelMonitorV2ProbeKey),
		nextCheck:  make(map[ChannelMonitorV2ProbeTarget]time.Time),
		stopCh:     make(chan struct{}),
		kickCh:     make(chan struct{}, 1),
	}
}

// ChannelMonitorV2ProbeKeyName is the managed key name for a probed group.
func ChannelMonitorV2ProbeKeyName(groupID int64) string {
	return ChannelMonitorV2ProbeKeyNamePrefix + strconv.FormatInt(groupID, 10)
}

func DefaultChannelMonitorV2ProbeConfig() ChannelMonitorV2ProbeConfig {
	return ChannelMonitorV2ProbeConfig{Version: 1, IntervalMinutes: channelMonitorV2ProbeDefaultInterval, MarkResults: true, Targets: []ChannelMonitorV2ProbeTarget{}}
}

// NormalizeChannelMonitorV2ProbeConfig validates and canonicalises a config.
func NormalizeChannelMonitorV2ProbeConfig(cfg *ChannelMonitorV2ProbeConfig) error {
	if cfg == nil {
		return ErrChannelMonitorV2ProbeInvalidConfig
	}
	if cfg.IntervalMinutes == 0 {
		cfg.IntervalMinutes = channelMonitorV2ProbeDefaultInterval
	}
	allowed := false
	for _, minutes := range ChannelMonitorV2ProbeIntervals {
		if cfg.IntervalMinutes == minutes {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("%w: interval_minutes must be one of %v", ErrChannelMonitorV2ProbeInvalidConfig, ChannelMonitorV2ProbeIntervals)
	}
	if cfg.ProbeUserID != nil && *cfg.ProbeUserID <= 0 {
		cfg.ProbeUserID = nil
	}
	seen := make(map[ChannelMonitorV2ProbeTarget]struct{}, len(cfg.Targets))
	targets := make([]ChannelMonitorV2ProbeTarget, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		target.Model = strings.TrimSpace(target.Model)
		if target.GroupID <= 0 || target.Model == "" {
			return fmt.Errorf("%w: every target needs a group and a model", ErrChannelMonitorV2ProbeInvalidConfig)
		}
		if len(target.Model) > 200 || strings.ContainsAny(target.Model, "\r\n\t") {
			return fmt.Errorf("%w: invalid model name", ErrChannelMonitorV2ProbeInvalidConfig)
		}
		if _, ok := seen[target]; ok {
			continue
		}
		seen[target] = struct{}{}
		targets = append(targets, target)
	}
	if len(targets) > ChannelMonitorV2ProbeMaxTargets {
		return fmt.Errorf("%w: at most %d targets", ErrChannelMonitorV2ProbeInvalidConfig, ChannelMonitorV2ProbeMaxTargets)
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].GroupID != targets[j].GroupID {
			return targets[i].GroupID < targets[j].GroupID
		}
		return targets[i].Model < targets[j].Model
	})
	cfg.Targets = targets
	if cfg.Enabled && cfg.ProbeUserID == nil {
		return fmt.Errorf("%w: choose a probe account before enabling", ErrChannelMonitorV2ProbeInvalidConfig)
	}
	return nil
}

func (s *ChannelMonitorV2ProbeService) GetConfig(ctx context.Context) (*ChannelMonitorV2ProbeConfig, error) {
	if s == nil || s.repo == nil {
		return nil, ErrChannelMonitorV2ProbeUnavailable
	}
	return s.repo.GetConfig(ctx)
}

func (s *ChannelMonitorV2ProbeService) UpdateConfig(ctx context.Context, cfg ChannelMonitorV2ProbeConfig, actorID int64) (*ChannelMonitorV2ProbeConfig, error) {
	if s == nil || s.repo == nil {
		return nil, ErrChannelMonitorV2ProbeUnavailable
	}
	if err := NormalizeChannelMonitorV2ProbeConfig(&cfg); err != nil {
		return nil, err
	}
	if actorID > 0 {
		cfg.UpdatedBy = &actorID
	}
	updated, err := s.repo.UpdateConfig(ctx, cfg, cfg.Version)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	// A new probe account or target list starts from a clean slate.
	s.cachedConfig = nil
	s.keyCache = make(map[channelMonitorV2ProbeKeyRef]channelMonitorV2ProbeKey)
	s.nextCheck = make(map[ChannelMonitorV2ProbeTarget]time.Time)
	s.mu.Unlock()
	s.kick()
	return updated, nil
}

// inactiveReason explains why scheduled probes are not running.
func (s *ChannelMonitorV2ProbeService) inactiveReason(ctx context.Context, cfg *ChannelMonitorV2ProbeConfig) string {
	switch {
	case cfg == nil || !cfg.Enabled:
		return "disabled"
	case cfg.ProbeUserID == nil:
		return "no_probe_user"
	case len(cfg.Targets) == 0:
		return "no_targets"
	}
	if s.settings == nil || !s.settings.GetChannelMonitorRuntime(ctx).PassiveAggregationAllowed() {
		return "mode_not_v2"
	}
	if s.v2Repo != nil {
		v2cfg, err := s.v2Repo.GetConfig(ctx)
		if err != nil || v2cfg == nil || !v2cfg.Enabled {
			return "v2_disabled"
		}
	}
	return ""
}

// Status powers the admin settings card.
func (s *ChannelMonitorV2ProbeService) Status(ctx context.Context) (*ChannelMonitorV2ProbeStatus, error) {
	cfg, err := s.GetConfig(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := &ChannelMonitorV2ProbeStatus{
		Config:               *cfg,
		Intervals:            append([]int(nil), ChannelMonitorV2ProbeIntervals...),
		Targets:              []ChannelMonitorV2ProbeTargetStatus{},
		ProbeKeyNamePrefix:   ChannelMonitorV2ProbeKeyNamePrefix,
		MaxOutputTokens:      channelMonitorV2ProbeMaxTokens,
		ProbePrompt:          channelMonitorV2ProbePrompt,
		PassiveIdleThreshold: cfg.IntervalMinutes,
	}
	out.InactiveReason = s.inactiveReason(ctx, cfg)
	out.Active = out.InactiveReason == ""
	if cfg.IntervalMinutes > 0 {
		out.MaxDailyProbes = len(cfg.Targets) * (24 * 60 / cfg.IntervalMinutes)
	}
	s.mu.Lock()
	if !s.lastTickAt.IsZero() {
		tick := s.lastTickAt
		out.LastTickAt = &tick
	}
	nextCheck := make(map[ChannelMonitorV2ProbeTarget]time.Time, len(s.nextCheck))
	for target, at := range s.nextCheck {
		nextCheck[target] = at
	}
	s.mu.Unlock()

	groupIDs := make([]int64, 0, len(cfg.Targets))
	for _, target := range cfg.Targets {
		groupIDs = append(groupIDs, target.GroupID)
	}
	groups, err := s.repo.GroupInfo(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	recent, err := s.repo.RecentByTarget(ctx, now.Add(-24*time.Hour), channelMonitorV2ProbeRecentPerTarget)
	if err != nil {
		return nil, err
	}
	interval := time.Duration(cfg.IntervalMinutes) * time.Minute
	for _, target := range cfg.Targets {
		info := groups[target.GroupID]
		item := ChannelMonitorV2ProbeTargetStatus{GroupID: target.GroupID, GroupName: info.Name, Platform: info.Platform, Model: target.Model, Recent: recent[target]}
		if item.Recent == nil {
			item.Recent = []ChannelMonitorV2ProbeResult{}
		}
		acc := &ChannelMonitorV2ProbeAccumulator{}
		for i := range item.Recent {
			result := item.Recent[i]
			acc.Add(result.Outcome, result.TTFTMs, result.DurationMs, result.CreatedAt, result.ErrorCategory)
		}
		item.Summary = acc.Summary(true)
		if len(item.Recent) > 0 {
			last := item.Recent[0]
			item.Last = &last
			due := last.CreatedAt.Add(interval)
			item.NextDueAt = &due
		}
		if at, ok := nextCheck[target]; ok && (item.NextDueAt == nil || at.After(*item.NextDueAt)) {
			due := at
			item.NextDueAt = &due
		}
		out.Targets = append(out.Targets, item)
	}
	return out, nil
}

// GroupModels lists models for the admin target picker.
func (s *ChannelMonitorV2ProbeService) GroupModels(ctx context.Context, groupID int64) ([]string, error) {
	if s == nil || s.repo == nil {
		return nil, ErrChannelMonitorV2ProbeUnavailable
	}
	if groupID <= 0 {
		return nil, fmt.Errorf("%w: invalid group", ErrChannelMonitorV2ProbeInvalidConfig)
	}
	groups, err := s.repo.GroupInfo(ctx, []int64{groupID})
	if err != nil {
		return nil, err
	}
	info, ok := groups[groupID]
	if !ok {
		return nil, fmt.Errorf("%w: group not found", ErrChannelMonitorV2ProbeInvalidConfig)
	}
	if s.opts.GroupModels == nil {
		return []string{}, nil
	}
	platform := info.Platform
	if platform == PlatformComposite {
		platform = ""
	}
	models := s.opts.GroupModels(ctx, groupID, platform)
	sort.Strings(models)
	return models, nil
}

// channelMonitorV2ProbeOverlay is how the V2 read service consumes probes.
type channelMonitorV2ProbeOverlay interface {
	OverlayMatrix(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, matrix *ChannelMonitorV2Matrix, admin bool)
	OverlayModels(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, list *ChannelMonitorV2List[ChannelMonitorV2ModelRow], admin bool)
	OverlaySnapshot(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, snap *ChannelMonitorV2Snapshot, admin bool)
	ExcludeProbeUsers(ctx context.Context, rows []ChannelMonitorV2UserRow) []ChannelMonitorV2UserRow
}

// ExcludeProbeUsers drops the probe account from user rankings.
func (s *ChannelMonitorV2ProbeService) ExcludeProbeUsers(ctx context.Context, rows []ChannelMonitorV2UserRow) []ChannelMonitorV2UserRow {
	if s == nil || s.repo == nil || len(rows) == 0 {
		return rows
	}
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil || cfg == nil || cfg.ProbeUserID == nil {
		return rows
	}
	out := rows[:0]
	for _, row := range rows {
		if row.UserID != nil && *row.UserID == *cfg.ProbeUserID {
			continue
		}
		out = append(out, row)
	}
	return out
}

// overlayConfig reads the probe config for read paths, cached briefly so a
// V2 page load does not hit the config row once per panel.
func (s *ChannelMonitorV2ProbeService) overlayConfig(ctx context.Context) *ChannelMonitorV2ProbeConfig {
	s.mu.Lock()
	if s.cachedConfig != nil && s.now().Sub(s.cachedConfigAt) < 15*time.Second {
		cfg := *s.cachedConfig
		s.mu.Unlock()
		return &cfg
	}
	s.mu.Unlock()
	cfg, err := s.repo.GetConfig(ctx)
	if err != nil || cfg == nil {
		fallback := DefaultChannelMonitorV2ProbeConfig()
		return &fallback
	}
	s.mu.Lock()
	cached := *cfg
	s.cachedConfig, s.cachedConfigAt = &cached, s.now()
	s.mu.Unlock()
	return cfg
}

func stampProbeSummary(summary *ChannelMonitorV2ProbeSummary, marked bool) {
	if summary != nil {
		summary.Marked = marked
	}
}

func stampProbeTrend(points []ChannelMonitorV2TrendPoint, marked bool) {
	for i := range points {
		stampProbeSummary(points[i].Probe, marked)
	}
}

// Overlay* attach probe summaries to V2 read models. Failures only log: the
// passive data must still be served when the probe tables are unavailable.
func (s *ChannelMonitorV2ProbeService) OverlayMatrix(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, matrix *ChannelMonitorV2Matrix, admin bool) {
	if s == nil || s.repo == nil || matrix == nil {
		return
	}
	if err := s.repo.OverlayMatrix(ctx, filter, cfg, matrix, admin); err != nil {
		logChannelMonitorV2Probe("matrix overlay failed: %v", err)
		return
	}
	marked := s.overlayConfig(ctx).MarkResults
	for i := range matrix.Items {
		stampProbeSummary(matrix.Items[i].Probe, marked)
		stampProbeTrend(matrix.Items[i].Buckets, marked)
	}
}

func (s *ChannelMonitorV2ProbeService) OverlayModels(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, list *ChannelMonitorV2List[ChannelMonitorV2ModelRow], admin bool) {
	if s == nil || s.repo == nil || list == nil {
		return
	}
	if err := s.repo.OverlayModels(ctx, filter, cfg, list, admin); err != nil {
		logChannelMonitorV2Probe("models overlay failed: %v", err)
		return
	}
	marked := s.overlayConfig(ctx).MarkResults
	for i := range list.Items {
		stampProbeSummary(list.Items[i].Probe, marked)
	}
}

func (s *ChannelMonitorV2ProbeService) OverlaySnapshot(ctx context.Context, filter ChannelMonitorV2Filter, cfg ChannelMonitorV2Config, snap *ChannelMonitorV2Snapshot, admin bool) {
	if s == nil || s.repo == nil || snap == nil {
		return
	}
	if err := s.repo.OverlaySnapshot(ctx, filter, cfg, snap, admin); err != nil {
		logChannelMonitorV2Probe("snapshot overlay failed: %v", err)
		return
	}
	marked := s.overlayConfig(ctx).MarkResults
	stampProbeSummary(snap.Probe, marked)
	stampProbeTrend(snap.Trend, marked)
}
