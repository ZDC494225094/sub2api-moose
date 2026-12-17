package service

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func circuitTestKey(accountID, proxyID int64) openAIProxyStreamCircuitKey {
	return openAIProxyStreamCircuitKey{accountID: accountID, proxyID: proxyID}
}

func TestOpenAIStreamInterruptionBufferedRecovery(t *testing.T) {
	for _, passthrough := range []bool{false, true} {
		svc := newNonStreamingFailoverService()
		svc.cfg.Gateway.OpenAIProxyStreamCircuit.FailureThreshold = 1
		account := newNonStreamingFailoverAccount()
		forward := func(event string) error {
			c, _ := newNonStreamingFailoverContext(t)
			resp := newNonStreamingSSEResponse()
			body := []byte("data: " + event + "\n\n")
			if passthrough {
				_, err := svc.handlePassthroughSSEToJSON(resp, c, account, body, "model", "model")
				return err
			}
			_, err := svc.handleSSEToJSON(resp, c, account, body, "model", "model")
			return err
		}
		var failover *UpstreamFailoverError
		require.ErrorAs(t, forward(`{"type":"error","code":"upstream_stream_read_error","message":"Upstream response stream was interrupted"}`), &failover)
		require.True(t, svc.isOpenAIProxyStreamQuarantined(t.Context(), account, "model"))
		require.NoError(t, forward(`{"type":"response.created","response":{"id":"prelude"}}`+"\n\ndata: [DONE]"))
		require.True(t, svc.isOpenAIProxyStreamQuarantined(t.Context(), account, "model"))
		require.NoError(t, forward(`{"type":"response.completed","response":{"id":"ok","status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`))
		require.False(t, svc.isOpenAIProxyStreamQuarantined(t.Context(), account, "model"))
	}
}

func TestOpenAIStreamInterruptionDirectRelayScheduling(t *testing.T) {
	resetOpenAIAdvancedSchedulerSettingCacheForTest()
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	accounts := []Account{
		{ID: 164, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1,
			Credentials: map[string]any{"model_mapping": map[string]any{"alias": "gpt-6.1-sol", "other": "other"}}},
		{ID: 252, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, Priority: 5},
	}
	svc := &OpenAIGatewayService{
		cfg: &config.Config{}, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts},
		concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
		// Count both test streams separately, without the production burst merge.
		openaiProxyStreamCircuit: newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{failureThreshold: 2}),
	}
	pick := func(model string, exclude map[int64]struct{}) int64 {
		selection, _, err := svc.SelectAccountWithScheduler(t.Context(), nil, "", "", model, exclude, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		if selection.ReleaseFunc != nil {
			selection.ReleaseFunc()
		}
		return selection.Account.ID
	}
	forward := func(body io.Reader) error {
		c, _ := newNonStreamingFailoverContext(t)
		resp := newNonStreamingSSEResponse()
		resp.Body = io.NopCloser(body)
		_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, &accounts[0], time.Now(), "alias", "gpt-6.1-sol")
		return err
	}
	const partial = `data: {"type":"response.output_text.delta","delta":"partial"}` + "\n\n"
	const failure = `data: {"type":"error","code":"upstream_stream_read_error","message":"Upstream response stream was interrupted"}` + "\n\n"
	require.Equal(t, int64(164), pick("alias", nil))
	var failover *UpstreamFailoverError
	err := forward(strings.NewReader(partial + failure))
	require.Error(t, err)
	require.NotErrorAs(t, err, &failover)
	require.Equal(t, int64(164), pick("alias", nil))
	err = forward(&openAIStreamReadThenErrorCloser{reader: strings.NewReader(partial), err: io.ErrUnexpectedEOF})
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.NotErrorAs(t, err, &failover)
	require.Equal(t, int64(252), pick("alias", nil))
	require.Equal(t, int64(164), pick("other", nil), "a different model is still healthy")
	require.Equal(t, int64(164), pick("alias", map[int64]struct{}{252: {}}), "last candidate must remain available")
	require.NoError(t, forward(strings.NewReader(partial+`data: {"type":"response.completed","response":{"usage":{"input_tokens":1,"output_tokens":1}}}`+"\n\n")))
	require.Equal(t, int64(164), pick("alias", nil), "a completed stream clears the incident")
}

func TestOpenAIProxyStreamCircuitThresholdTTLAndSuccessReset(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 2,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       16,
	})
	key := circuitTestKey(1, 1)

	tripped, _ := circuit.recordFailure(key, base)
	require.False(t, tripped)
	require.False(t, circuit.isBlocked(key, base))
	require.True(t, circuit.recordSuccess(key))

	tripped, _ = circuit.recordFailure(key, base.Add(10*time.Second))
	require.False(t, tripped, "success must clear the previous failure observation")
	tripped, until := circuit.recordFailure(key, base.Add(20*time.Second))
	require.True(t, tripped)
	require.Equal(t, base.Add(20*time.Second+10*time.Minute), until)
	require.True(t, circuit.isBlocked(key, until.Add(-time.Nanosecond)))
	require.False(t, circuit.isBlocked(key, until), "TTL expiry must re-admit the account+proxy pair")

	other := circuitTestKey(2, 1)
	tripped, _ = circuit.recordFailure(other, base)
	require.False(t, tripped)
	tripped, _ = circuit.recordFailure(other, base.Add(2*time.Minute))
	require.False(t, tripped, "failures outside the window must not accumulate")
}

func TestOpenAIProxyStreamCircuitCollapsesBurstFailures(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 2,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		collapseInterval: 3 * time.Second,
		maxEntries:       16,
	})
	key := circuitTestKey(1, 1)

	// One HTTP/2 connection loss kills several multiplexed streams at once:
	// the near-simultaneous reports must count as a single failure event.
	tripped, _ := circuit.recordFailure(key, base)
	require.False(t, tripped)
	tripped, _ = circuit.recordFailure(key, base.Add(time.Second))
	require.False(t, tripped, "burst failures inside the collapse interval must merge")
	tripped, _ = circuit.recordFailure(key, base.Add(2*time.Second))
	require.False(t, tripped, "burst failures inside the collapse interval must merge")
	require.False(t, circuit.isBlocked(key, base.Add(2*time.Second)))

	// A second, distinct incident past the collapse interval still trips.
	tripped, _ = circuit.recordFailure(key, base.Add(5*time.Second))
	require.True(t, tripped)
	require.True(t, circuit.isBlocked(key, base.Add(5*time.Second)))
}

func TestOpenAIProxyStreamCircuitDisabled(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		disabled:         true,
		failureThreshold: 1,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       16,
	})
	key := circuitTestKey(1, 1)

	tripped, _ := circuit.recordFailure(key, base)
	require.False(t, tripped)
	require.False(t, circuit.isBlocked(key, base))
	require.Equal(t, 0, circuit.activeBlockCount(base))
}

func TestOpenAIProxyStreamCircuitActiveBlockCount(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 1,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       16,
	})

	require.Equal(t, 0, circuit.activeBlockCount(base))
	tripped, until := circuit.recordFailure(circuitTestKey(1, 1), base)
	require.True(t, tripped)
	circuit.recordFailure(circuitTestKey(2, 1), base) // second account on the same proxy also tripped (threshold 1)
	require.Equal(t, 2, circuit.activeBlockCount(base.Add(time.Second)))
	require.Equal(t, 0, circuit.activeBlockCount(until), "expired quarantines must not count")
}

func TestOpenAIProxyStreamCircuitIsolatesAccountsSharingProxy(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 2,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       16,
	})

	failing := circuitTestKey(1, 7)
	healthy := circuitTestKey(2, 7)
	tripped, _ := circuit.recordFailure(failing, base)
	require.False(t, tripped)
	tripped, _ = circuit.recordFailure(failing, base.Add(time.Second))
	require.True(t, tripped)
	require.True(t, circuit.isBlocked(failing, base.Add(time.Second)))
	require.False(t, circuit.isBlocked(healthy, base.Add(time.Second)),
		"another account on the same proxy must stay schedulable (#5010)")

	// Success on the healthy account must not clear the failing account's
	// quarantine, and clearing the failing account must not clear a third one.
	tripped, _ = circuit.recordFailure(healthy, base.Add(2*time.Second))
	require.False(t, tripped)
	require.True(t, circuit.recordSuccess(healthy))
	require.True(t, circuit.isBlocked(failing, base.Add(2*time.Second)))
	require.True(t, circuit.recordSuccess(failing))
	require.False(t, circuit.isBlocked(failing, base.Add(2*time.Second)))
}

func TestOpenAIProxyStreamQuarantineBypassContext(t *testing.T) {
	proxyID := int64(7)
	account := &Account{ID: 1, Platform: PlatformOpenAI, ProxyID: &proxyID}
	svc := &OpenAIGatewayService{}
	svc.openaiProxyStreamCircuit = newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 1,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       16,
	})
	svc.openaiProxyStreamCircuit.recordFailure(circuitTestKey(account.ID, proxyID), time.Now())

	ctx := context.Background()
	require.True(t, svc.isOpenAIProxyStreamQuarantined(ctx, account, ""))
	require.False(t, svc.isOpenAIProxyStreamQuarantined(withOpenAIProxyStreamQuarantineBypass(ctx), account, ""))
}

func TestOpenAIProxyStreamCircuitBoundsEntries(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	circuit := newOpenAIProxyStreamCircuit(openAIProxyStreamCircuitSettings{
		failureThreshold: 1,
		failureWindow:    time.Minute,
		quarantineTTL:    10 * time.Minute,
		maxEntries:       2,
	})

	circuit.recordFailure(circuitTestKey(1, 1), base)
	circuit.recordFailure(circuitTestKey(2, 1), base.Add(time.Second))
	circuit.recordFailure(circuitTestKey(3, 1), base.Add(2*time.Second))

	circuit.mu.Lock()
	defer circuit.mu.Unlock()
	require.Len(t, circuit.entries, 2)
	_, oldestRetained := circuit.entries[circuitTestKey(1, 1)]
	require.False(t, oldestRetained, "the oldest entry must be evicted at the bound")
}
