package handler

import (
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// BeginLoopbackTraceCapture starts capturing the gateway outcome of a request
// this server sent to itself (playground runs, channel probes). It returns nil
// for every other request. The trace header is removed before any handler
// runs so it never reaches an upstream provider.
//
// The returned finish function must run after the rest of the handler chain;
// successful chat probes also receive a private, non-serialized receipt.
func BeginLoopbackTraceCapture(c *gin.Context) func() {
	return beginLoopbackTraceCapture(c, service.DefaultLoopbackTraces)
}

func beginLoopbackTraceCapture(c *gin.Context, registry *service.LoopbackTraceRegistry) func() {
	if c == nil || c.Request == nil {
		return nil
	}
	token := strings.TrimSpace(c.Request.Header.Get(service.LoopbackTraceHeader))
	if token == "" {
		return nil
	}
	c.Request.Header.Del(service.LoopbackTraceHeader)
	if !registry.Observe(token) {
		return nil
	}
	return func() {
		registry.Complete(token, loopbackTraceOutcomeFromContext(c))
	}
}

const chatReceiptKey = "loopback_chat_receipt"

// Only the account which actually finished forwarding can be attributed.
// A selection, failed attempt or partially written stream is insufficient.
func recordChatProbeSuccess(c *gin.Context, key *service.APIKey, account *service.Account) {
	probe := service.ChatProbeFromContext(c.Request.Context())
	if probe == nil || key == nil || key.ID != probe.APIKeyID || !probe.AllowsAccount(account) {
		return
	}
	var groupID int64
	if key.GroupID != nil {
		groupID = *key.GroupID
	}
	if probe.GroupID > 0 && probe.GroupID != groupID {
		return
	}
	c.Set(chatReceiptKey, &service.LoopbackChatReceipt{GroupID: groupID, AccountID: account.ID, AccountName: account.Name})
}

func loopbackTraceOutcomeFromContext(c *gin.Context) service.LoopbackTraceOutcome {
	outcome := service.LoopbackTraceOutcome{Observed: true}
	if c == nil {
		return outcome
	}
	if c.Writer != nil {
		outcome.Status = c.Writer.Status()
	}
	if v, ok := c.Get(chatReceiptKey); ok && outcome.Status == 200 {
		outcome.Chat, _ = v.(*service.LoopbackChatReceipt)
	}
	if v, ok := c.Get(opsAccountIDKey); ok {
		if id, ok := v.(int64); ok && id > 0 {
			outcome.AccountSelected = true
		}
	}
	outcome.RoutingLimited = isOpsRoutingCapacityLimited(c)
	outcome.ClientBusinessLimited = service.HasOpsClientBusinessLimited(c)
	if v, ok := c.Get(service.OpsUpstreamStatusCodeKey); ok {
		switch code := v.(type) {
		case int:
			if code > 0 {
				outcome.UpstreamStatus = code
			}
		case int64:
			if code > 0 {
				outcome.UpstreamStatus = int(code)
			}
		}
	}
	if v, ok := c.Get(service.OpsUpstreamErrorsKey); ok {
		if events, ok := v.([]*service.OpsUpstreamErrorEvent); ok {
			lastStatus := 0
			for _, event := range events {
				if event == nil {
					continue
				}
				outcome.UpstreamErrorEvents++
				if event.AccountID > 0 {
					outcome.AccountSelected = true
				}
				if event.UpstreamStatusCode > 0 {
					lastStatus = event.UpstreamStatusCode
				} else if event.Kind == "request_error" {
					outcome.UpstreamNetworkError = true
				}
			}
			if outcome.UpstreamStatus == 0 && lastStatus > 0 {
				outcome.UpstreamStatus = lastStatus
			}
		}
	}
	return outcome
}
