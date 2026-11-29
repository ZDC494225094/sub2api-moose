package wiring

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

// ProvidePlaygroundRunService adds the host's loopback headers (CDN origin
// secret) to the playground's own gateway calls; without them a deployment
// that enforces the origin secret would reject every playground run.
func ProvidePlaygroundRunService(
	rdb *redis.Client,
	videoAssetRepo service.PlaygroundVideoAssetRepository,
	imageStorage *service.ImageStorageSettingService,
	billing *service.CanvasBillingService,
	traceRepo service.PlaygroundTraceRepository,
) *service.PlaygroundRunService {
	runs := service.ProvidePlaygroundRunService(rdb, videoAssetRepo, imageStorage, billing, traceRepo)
	runs.SetLoopbackHeaders(setLoopbackHeaders)
	return runs
}

// ProvideChannelMonitorV2Probe wires the V2 active probe (主动检测). Probes
// use this server's own gateway on loopback with the probe account's managed
// keys, so routing, billing and usage logs match a normal user request. The
// probe also feeds its results into the V2 read service.
func ProvideChannelMonitorV2Probe(
	repo service.ChannelMonitorV2ProbeRepository,
	v2Repo service.ChannelMonitorV2Repository,
	v2 *service.ChannelMonitorV2Service,
	settingService *service.SettingService,
	apiKeyService *service.APIKeyService,
	gatewayService *service.GatewayService,
	db *sql.DB,
) *service.ChannelMonitorV2ProbeService {
	probe := service.NewChannelMonitorV2ProbeService(repo, v2Repo, settingService, apiKeyService, db, service.ChannelMonitorV2ProbeOptions{
		BaseURL:         func() string { return "http://" + gatewayLoopbackAddr() },
		LoopbackHeaders: setLoopbackHeaders,
		GroupModels: func(ctx context.Context, groupID int64, platform string) []string {
			if gatewayService == nil {
				return nil
			}
			id := groupID
			return gatewayService.GetAvailableModels(ctx, &id, platform)
		},
	})
	v2.SetProbeOverlay(probe)
	probe.Start()
	return probe
}
