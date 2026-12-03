package wiring

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/customize/modules/botnotify"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (d botData) passiveChannels(ctx context.Context) ([]botnotify.Channel, error) {
	// Chat recipients have no authenticated group scope. Only public, active
	// groups may be reported, further narrowed by the V2 monitor configuration.
	var publicIDs pq.Int64Array
	err := d.db.QueryRowContext(ctx, `SELECT ARRAY(SELECT id FROM groups
		WHERE deleted_at IS NULL AND status = 'active' AND is_exclusive = false)`).Scan(&publicIDs)
	if err != nil || len(publicIDs) == 0 {
		return nil, err
	}
	filter, err := d.passive.ParseFilter("90m", nil, nil, nil)
	if err != nil {
		return nil, err
	}
	filter.RestrictGroups, filter.AllowedGroupIDs = true, publicIDs
	// Report the website's 90-minute view as is: one read, no wider windows
	// or coarser buckets substituted for missing data.
	recent, err := d.passive.Matrix(ctx, filter, service.ChannelMonitorV2GroupByPlatformGroup, false)
	if err != nil {
		return nil, err
	}
	channels := make([]botnotify.Channel, 0, len(recent.Items))
	for _, row := range recent.Items {
		if row.GroupID == nil || row.GroupName == "" {
			continue
		}
		metrics := passiveTimeline(row.Buckets, filter.End, filter.Bucket)
		metrics.SuccessRate = passiveSuccessRate(row)
		status := passiveStatus(row.Health.Overall)
		if status == "unknown" && row.Probe != nil && row.Probe.Status != "unknown" {
			// Mirror the website's row color: a group with no scorable
			// traffic takes its state from its active probes.
			status = passiveStatus(row.Probe.Status)
		}
		channels = append(channels, botnotify.Channel{
			GroupName: row.GroupName,
			Status:    status,
			Passive:   &metrics,
		})
	}
	return channels, nil
}

// The public matrix zeroes request counts but keeps both rates. They sum to
// one whenever the window had requests and are both zero when it had none,
// so an observed 0% stays distinct from no traffic.
func passiveSuccessRate(row service.ChannelMonitorV2MatrixRow) *float64 {
	if row.Metrics.SuccessRate+row.Metrics.ErrorRate <= 0 {
		return nil
	}
	percent := row.Metrics.SuccessRate * 100
	return &percent
}

func passiveStatus(band string) string {
	switch band {
	case "healthy":
		return "operational"
	case "warning":
		return "degraded"
	case "critical":
		return "failed"
	default:
		return "unknown"
	}
}

// Align the last ten bucket starts exactly as the website's heatmap does.
// A bucket carries its probe band too: the matrix overlays probe results and
// leaves the score empty where traffic was too thin to score.
func passiveTimeline(buckets []service.ChannelMonitorV2TrendPoint, end time.Time, width time.Duration) (metrics botnotify.PassiveMetrics) {
	start := end.Add(-botnotify.StatusBarSlots * width)
	for _, bucket := range buckets {
		offset := bucket.BucketStart.Sub(start)
		if offset < 0 || !bucket.BucketStart.Before(end) || offset%width != 0 {
			continue
		}
		slot := offset / width
		metrics.Scores[slot] = bucket.Health.Score
		if bucket.Probe != nil {
			metrics.ProbeStatus[slot] = bucket.Probe.Status
		}
	}
	return metrics
}
