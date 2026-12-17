package service

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestOpenAI502FailoverScheduling(t *testing.T) {
	groupID := int64(35)
	account := func(id int64, base string, group int64) Account {
		return Account{
			ID: id, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, GroupIDs: []int64{group},
			Priority: int(id), Status: StatusActive, Schedulable: true, Concurrency: 1,
			Credentials: map[string]any{"base_url": base},
		}
	}
	for _, tc := range []struct {
		name            string
		advanced, batch bool
		loadErr         error
		busy, cost      bool
		want            int64
	}{
		{name: "legacy", want: 4},
		{name: "batch", batch: true, want: 4},
		{name: "batch failure", batch: true, loadErr: errors.New("load lookup failed"), want: 4},
		{name: "advanced top one", advanced: true, want: 4},
		{name: "busy alternate batch", batch: true, busy: true, want: 3},
		{name: "busy alternate advanced", advanced: true, busy: true, want: 3},
		{name: "low rate first legacy", cost: true, want: 3},
		{name: "low rate first batch", batch: true, cost: true, want: 3},
		{name: "weighted cost first", advanced: true, cost: true, want: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetOpenAIAdvancedSchedulerSettingCacheForTest()
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			accounts := []Account{
				account(1, "https://other-group.test", groupID+1),
				account(2, "https://Relay.test:443/v1", groupID),
				account(3, "https://relay.test/", groupID),
				account(4, "https://relay.test:8443", groupID),
			}
			settings := &openAIAdvancedSchedulerSettingRepoStub{values: map[string]string{
				openAIAdvancedSchedulerSettingKey:              strconv.FormatBool(tc.advanced),
				SettingKeyOpenAILowUpstreamRatePriorityEnabled: strconv.FormatBool(tc.cost),
			}}
			cfg := &config.Config{}
			cfg.Gateway.Scheduling.LoadBatchEnabled = tc.batch
			cfg.Gateway.OpenAIWS.LBTopK = 1
			if tc.cost {
				accounts[2].RateMultiplier = floatPtr(0.15)
				cfg.Gateway.OpenAIWS.SchedulerScoreWeights.UpstreamCost = 1
			}
			svc := &OpenAIGatewayService{
				cfg: cfg, accountRepo: schedulerGroupAwareOpenAIAccountRepo{schedulerTestOpenAIAccountRepo{accounts: accounts}},
				rateLimitService: &RateLimitService{settingService: NewSettingService(settings, cfg)},
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{
					loadBatchErr: tc.loadErr, acquireResults: map[int64]bool{4: !tc.busy},
				}),
			}
			excluded := map[int64]struct{}{2: {}}
			pick := func(ctx context.Context) int64 {
				selection, _, err := svc.SelectAccountWithScheduler(ctx, &groupID, "", "", "gpt-test", excluded, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.True(t, selection.Acquired)
				selection.ReleaseFunc()
				return selection.Account.ID
			}
			ctx := WithOpenAI502Failover(t.Context(), &accounts[1], &UpstreamFailoverError{
				StatusCode: http.StatusBadGateway, ResponseBody: []byte("error code: 502\n"),
			})
			require.Equal(t, tc.want, pick(ctx))
			require.Equal(t, int64(3), pick(t.Context()), "another request keeps its normal order")
			require.Len(t, excluded, 1)
		})
	}
}

func TestOpenAIStreamInterruptionClassification(t *testing.T) {
	for _, tc := range []struct {
		body  string
		retry bool
	}{
		{`{"type":"error","code":"upstream_stream_read_error","param":null}`, true},
		{`{"type":"error","error":{"type":"server_error","code":"upstream_http2_stream_error"}}`, true},
		{`{"type":"error","response":{"error":{"code":"upstream_stream_truncated"}}}`, true},
		{`{"type":"error","error":{"type":"upstream_error","message":"Upstream response stream was interrupted"}}`, true},
		{`{"type":"error","message":"echo: Upstream response stream was interrupted"}`, false},
		{`{"type":"error","code":"invalid_request_error","message":"Upstream response stream was interrupted"}`, false},
		{`{"type":"error","code":"upstream_stream_read_error","param":"reasoning.effort"}`, false},
		{`{"type":"error","error":{"type":"invalid_request_error","code":"upstream_stream_read_error"}}`, false},
		{`{"type":"error","code":"invalid_request_error","error":{"code":"upstream_stream_read_error"}}`, false},
		{`{"type":"error","param":"reasoning.effort","error":{"message":"Upstream response stream was interrupted"}}`, false},
		{`{"type":"error","status_code":403,"message":"Upstream response stream was interrupted"}`, false},
		{`{"type":"error","error":{"status":400,"code":"upstream_stream_read_error"}}`, false},
		{`{"type":"error","error":{"code":"content_policy_violation","message":"Upstream response stream was interrupted"}}`, false},
	} {
		payload := []byte(tc.body)
		require.Equal(t, tc.retry, openAIStreamErrorEventShouldFailover(payload, extractOpenAISSEErrorMessage(payload)), tc.body)
		require.Equal(t, tc.retry, isOpenAIRelay502(&UpstreamFailoverError{StreamFailedFrame: &OpenAIStreamFailedFrame{Payload: payload}}), tc.body)
	}
}

func TestOpenAI502FailoverScope(t *testing.T) {
	ctx := t.Context()
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.test"}}
	bare := &UpstreamFailoverError{StatusCode: 502, ResponseBody: []byte("error code: 502")}
	forbidden := []byte(`{"error":{"type":"upstream_error","message":"Upstream access forbidden, please contact administrator"}}`)
	require.Len(t, openAIFailedOriginsFromContext(WithOpenAI502Failover(ctx, account, &UpstreamFailoverError{StatusCode: 502, ResponseBody: forbidden})), 1)
	for _, failure := range []*UpstreamFailoverError{
		{StatusCode: 503, ResponseBody: bare.ResponseBody},
		{StatusCode: 403, ResponseBody: forbidden},
		{StatusCode: 502, ResponseBody: forbidden, StreamFailedFrame: &OpenAIStreamFailedFrame{}},
		{StatusCode: 502, ResponseBody: forbidden, Stage: GatewayFailureStageAccountAuth},
		{StatusCode: 502, ResponseBody: []byte(`{"error":{"type":"invalid_request_error","message":"Upstream access forbidden, please contact administrator"}}`)},
		{StatusCode: 502, ResponseBody: []byte(`{"error":{"type":"upstream_error","code":"account_disabled","message":"Upstream access forbidden, please contact administrator"}}`)},
		{StatusCode: 502, ResponseBody: []byte(`{"error":{"type":"upstream_error","message":"echo: Upstream access forbidden, please contact administrator"}}`)},
		{StatusCode: 502, ResponseBody: []byte(`{"error":{"message":"error code: 502"}}`)},
		{StatusCode: 502, ResponseBody: openAITransportFailoverBody},
	} {
		require.Empty(t, openAIFailedOriginsFromContext(WithOpenAI502Failover(ctx, account, failure)))
	}
	pool := WithCompositeCandidatePlatforms(ctx, []string{PlatformOpenAI, PlatformGrok})
	require.Empty(t, openAIFailedOriginsFromContext(WithOpenAI502Failover(pool, account, bare)))
	first := WithOpenAI502Failover(ctx, account, bare)
	account.Credentials["base_url"] = "https://second.test"
	second := WithOpenAI502Failover(first, account, bare)
	require.Len(t, openAIFailedOriginsFromContext(first), 1)
	require.Len(t, openAIFailedOriginsFromContext(second), 2)
	account.Type = AccountTypeOAuth
	require.Empty(t, openAIFailedOriginsFromContext(WithOpenAI502Failover(ctx, account, bare)))
}
