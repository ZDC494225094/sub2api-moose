package iqmonitor

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func scheduleConfig(mode string, drawMin, logicMin int) Config {
	cfg := DefaultConfig()
	cfg.IntervalMinutes = drawMin
	cfg.Logic.Mode, cfg.Logic.IntervalMinutes = mode, logicMin
	return cfg.normalize()
}

func TestOlderConfigKeepsCombinedSchedule(t *testing.T) {
	cfg := Config{IntervalMinutes: 30, Logic: LogicConfig{Enabled: true}, Drawing: DrawingConfig{Enabled: true}}.normalize()
	require.Equal(t, LogicSupplement, cfg.Logic.Mode)
	require.Equal(t, 30, cfg.Logic.IntervalMinutes, "a missing logic interval follows the drawing interval")
	logic, drawing := cfg.RunsPerDay()
	require.InDelta(t, 48, logic, 0.001)
	require.InDelta(t, 48, drawing, 0.001)
}

func TestRunsPerDayByMode(t *testing.T) {
	logic, drawing := scheduleConfig(LogicScheduled, 30, 15).RunsPerDay()
	require.InDelta(t, 96, logic, 0.001)
	require.InDelta(t, 48, drawing, 0.001)
	// Supplement 60/45: 32 logic slots + 24 drawing rounds, minus the 8
	// moments (every 180 min) where both slots start together.
	logic, _ = scheduleConfig(LogicSupplement, 60, 45).RunsPerDay()
	require.InDelta(t, 48, logic, 0.001)
	cfg := scheduleConfig(LogicScheduled, 30, 15)
	cfg.Drawing.Enabled = false
	logic, drawing = cfg.RunsPerDay()
	require.InDelta(t, 96, logic, 0.001)
	require.Zero(t, drawing)
	require.Error(t, func() error { c := DefaultConfig(); c.Logic.IntervalMinutes = 3; return c.Validate() }())
	require.Error(t, func() error { c := DefaultConfig(); c.Logic.Mode = "weekly"; return c.Validate() }())
}

func TestDuePlans(t *testing.T) {
	now := time.Date(2026, 11, 30, 10, 7, 0, 0, time.UTC)
	at := func(h, m int) *time.Time { v := time.Date(2026, 11, 30, h, m, 0, 0, time.UTC); return &v }

	// Scheduled: logic and drawing run in separate rounds, logic first.
	plans := duePlans(scheduleConfig(LogicScheduled, 30, 15), now, nil, nil)
	require.Len(t, plans, 2)
	require.Equal(t, schedulePlan{slotKey: "logic:15:" + unixOf(10, 0), logic: true}, plans[0])
	require.Equal(t, schedulePlan{slotKey: "draw:30:" + unixOf(10, 0), drawing: true}, plans[1])

	// Supplement: the drawing round asks logic too and goes first.
	plans = duePlans(scheduleConfig(LogicSupplement, 30, 15), now, nil, nil)
	require.Len(t, plans, 2)
	require.True(t, plans[0].drawing && plans[0].logic)
	require.True(t, plans[1].logic && !plans[1].drawing)

	// Both slots already ran: nothing due.
	require.Empty(t, duePlans(scheduleConfig(LogicScheduled, 30, 15), now, at(10, 1), at(10, 0)))

	// Supplement between drawing rounds: only the extra logic round is due.
	later := time.Date(2026, 11, 30, 10, 16, 0, 0, time.UTC)
	plans = duePlans(scheduleConfig(LogicSupplement, 30, 15), later, at(10, 1), at(10, 1))
	require.Equal(t, []schedulePlan{{slotKey: "logic:15:" + unixOf(10, 15), logic: true}}, plans)
}

func unixOf(h, m int) string {
	return strconv.FormatInt(time.Date(2026, 11, 30, h, m, 0, 0, time.UTC).Unix(), 10)
}

func TestNextRoundFollowsBothSchedules(t *testing.T) {
	now := time.Date(2026, 11, 30, 10, 7, 0, 0, time.UTC)
	at := func(h, m int) *time.Time { v := time.Date(2026, 11, 30, h, m, 0, 0, time.UTC); return &v }

	next := nextRoundOf(scheduleConfig(LogicScheduled, 30, 15), now, at(10, 0), at(10, 0))
	require.Equal(t, *at(10, 15), *next.At)
	require.True(t, next.Logic)
	require.False(t, next.Drawing)
	require.Equal(t, 15, next.IntervalMinutes)

	// At 10:30 both slots start; drawing rounds carry logic in supplement mode.
	next = nextRoundOf(scheduleConfig(LogicSupplement, 30, 15), time.Date(2026, 11, 30, 10, 20, 0, 0, time.UTC), at(10, 15), at(10, 0))
	require.Equal(t, *at(10, 30), *next.At)
	require.True(t, next.Drawing && next.Logic)
	require.Equal(t, 30, next.IntervalMinutes)
}

func TestScheduledLogicRunsWithoutDrawing(t *testing.T) {
	r, _, _, c := newTestRuntime(t)
	ctx := context.Background()
	addTarget(t, r.Store, "smart", "")
	cfg, _, err := r.Store.Config(ctx)
	require.NoError(t, err)
	cfg.Logic.Mode, cfg.Logic.IntervalMinutes = LogicScheduled, 15
	require.NoError(t, r.Store.SaveConfig(ctx, cfg))
	cfg, _, err = r.Store.Config(ctx)
	require.NoError(t, err)

	// The first tick starts the logic round; the drawing slot waits for it.
	r.maybeSchedule(ctx, cfg, r.Store.now())
	r.wg.Wait()
	first, err := r.Store.LatestRound(ctx)
	require.NoError(t, err)
	require.True(t, first.LogicEnabled)
	require.False(t, first.DrawingEnabled)
	results, err := r.Store.RoundResults(ctx, first.ID, "")
	require.NoError(t, err)
	require.Len(t, results, 1)
	require.Equal(t, KindLogic, results[0].Kind)

	r.maybeSchedule(ctx, cfg, r.Store.now())
	r.wg.Wait()
	second, err := r.Store.LatestRound(ctx)
	require.NoError(t, err)
	require.True(t, second.DrawingEnabled)
	require.False(t, second.LogicEnabled, "scheduled mode keeps logic out of drawing rounds")

	// Both slots are done until the next logic slot 15 minutes later.
	r.maybeSchedule(ctx, cfg, r.Store.now())
	r.wg.Wait()
	same, err := r.Store.LatestRound(ctx)
	require.NoError(t, err)
	require.Equal(t, second.ID, same.ID)
	c.advance(15 * time.Minute)
	r.maybeSchedule(ctx, cfg, r.Store.now())
	r.wg.Wait()
	third, err := r.Store.LatestRound(ctx)
	require.NoError(t, err)
	require.NotEqual(t, second.ID, third.ID)
	require.True(t, third.LogicEnabled)
	require.False(t, third.DrawingEnabled)
}

func TestTriggerScope(t *testing.T) {
	r, _, _, _ := newTestRuntime(t)
	ctx := context.Background()
	addTarget(t, r.Store, "smart", "")
	id, err := r.TriggerNow(ctx, TriggerLogic)
	require.NoError(t, err)
	r.wg.Wait()
	round, err := r.Store.Round(ctx, id)
	require.NoError(t, err)
	require.True(t, round.LogicEnabled)
	require.False(t, round.DrawingEnabled)
	require.Empty(t, round.Topic, "a logic-only round takes no drawing topic")

	_, err = r.TriggerNow(ctx, "bogus")
	require.Error(t, err)
}

func TestRecordsListFilterAndDelete(t *testing.T) {
	r, _, _, _ := newTestRuntime(t)
	ctx := context.Background()
	addTarget(t, r.Store, "smart", "")
	addTarget(t, r.Store, "dumb", "")
	round := runOnce(t, r)

	page, err := r.Store.Records(ctx, RecordFilter{})
	require.NoError(t, err)
	require.Equal(t, 4, page.Total)
	require.Len(t, page.Models, 2)
	for _, rec := range page.Items {
		require.Equal(t, "manual", rec.Trigger)
		if rec.Kind == KindLogic {
			require.Equal(t, round.Question, rec.Material)
		} else {
			require.Equal(t, round.Topic, rec.Material)
		}
	}

	failed, err := r.Store.Records(ctx, RecordFilter{Status: RecordFail, Kind: KindLogic})
	require.NoError(t, err)
	require.Equal(t, 1, failed.Total)
	require.Equal(t, "dumb", failed.Items[0].Model)

	smart, err := r.Store.Records(ctx, RecordFilter{GroupID: 10, Model: "smart", PageSize: 1, Page: 2})
	require.NoError(t, err)
	require.Equal(t, 2, smart.Total)
	require.Len(t, smart.Items, 1)

	// Deleting the drawings removes the round from the public wall but keeps
	// it, so the scheduler does not re-run its slot.
	drawings, err := r.Store.Records(ctx, RecordFilter{Kind: KindDrawing})
	require.NoError(t, err)
	ids := []int64{}
	for _, rec := range drawings.Items {
		ids = append(ids, rec.ID)
	}
	n, err := r.Store.DeleteRecords(ctx, append(ids, 999999))
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	responses, err := r.Store.Responses(ctx, ids[0])
	require.NoError(t, err)
	require.Empty(t, responses)
	wall, err := r.Store.LatestDrawingRound(ctx)
	require.NoError(t, err)
	require.Nil(t, wall)
	last, err := r.Store.LastRoundStart(ctx, KindDrawing)
	require.NoError(t, err)
	require.NotNil(t, last)
	rest, err := r.Store.Records(ctx, RecordFilter{})
	require.NoError(t, err)
	require.Equal(t, 2, rest.Total)
}

func TestDeleteRecordsSkipsRunningRound(t *testing.T) {
	r, _, _, _ := newTestRuntime(t)
	ctx := context.Background()
	id, ok, err := r.Store.ClaimRound(ctx, Round{SlotKey: "slot:run", Trigger: "schedule", NodeID: "n", LogicEnabled: true})
	require.NoError(t, err)
	require.True(t, ok)
	resID, err := r.Store.CreateResult(ctx, Result{RoundID: id, TargetID: 1, Kind: KindLogic, GroupID: 10, Model: "m"})
	require.NoError(t, err)
	n, err := r.Store.DeleteRecords(ctx, []int64{resID})
	require.NoError(t, err)
	require.Zero(t, n)
	_, err = r.Store.Result(ctx, resID)
	require.NoError(t, err)
}
