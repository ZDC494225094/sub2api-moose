package service

import (
	"regexp"
	"slices"
	"strings"

	"github.com/tidwall/gjson"
)

type OpsErrorDiagnostic struct {
	LogID          int64             `json:"log_id"`
	GatewayStatus  int               `json:"gateway_status,omitempty"`
	UpstreamStatus int               `json:"upstream_status,omitempty"`
	AttemptCount   int               `json:"attempt_count,omitempty"`
	AccountCount   int               `json:"account_count,omitempty"`
	Evidence       *OpsErrorEvidence `json:"evidence,omitempty"`
}

type OpsErrorEvidence struct {
	Attempt   int    `json:"attempt,omitempty"`
	AccountID int64  `json:"account_id,omitempty"`
	Status    int    `json:"status,omitempty"`
	Message   string `json:"message"`
}

var opsBareHTTPError = regexp.MustCompile(`(?i)^(?:(?:error code|http|status code)\s*:?\s*)?[45]\d\d(?:\s+(?:bad gateway|service unavailable|gateway timeout|internal server error))?$`)

func opsDiagnosticMessage(candidates ...string) string {
	for _, candidate := range candidates {
		text := strings.TrimSpace(candidate)
		if strings.HasPrefix(text, "{") {
			if !gjson.Valid(text) {
				continue
			}
			text = extractUpstreamErrorMessage([]byte(text))
			if text == "" {
				text = gjson.Get(candidate, "error.code").String()
			}
			if text == "" {
				if scalar := gjson.Get(candidate, "error"); scalar.Type == gjson.String {
					text = scalar.String()
				}
			}
		}
		text = strings.Join(strings.Fields(text), " ")
		if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") || strings.HasPrefix(text, "<") || opsBareHTTPError.MatchString(text) {
			continue
		}
		switch strings.ToLower(strings.TrimRight(text, ".!")) {
		case "", "null", "bad gateway", "service unavailable", "internal server error", "server error",
			"upstream request failed", "upstream request failed after retries", "upstream gateway error",
			"upstream service temporarily unavailable", "service temporarily unavailable":
			continue
		}
		return truncateString(sanitizeCanvasRunError(sanitizeUpstreamErrorMessage(text)), 320)
	}
	return ""
}

func BuildOpsErrorDiagnostic(logID int64, gatewayStatus, upstreamStatus int, message, detail, rawEvents string) *OpsErrorDiagnostic {
	result := &OpsErrorDiagnostic{LogID: logID, GatewayStatus: gatewayStatus, UpstreamStatus: upstreamStatus}
	events, _ := ParseOpsUpstreamErrors(rawEvents)
	events = slices.DeleteFunc(events, func(event *OpsUpstreamErrorEvent) bool { return event == nil })
	if len(events) == 0 {
		if text := opsDiagnosticMessage(message, detail); text != "" {
			result.Evidence = &OpsErrorEvidence{Status: upstreamStatus, Message: text}
		}
		return result
	}
	dropped := max(0, events[0].DroppedEarlierAttempts)
	result.AttemptCount = len(events) + dropped
	if dropped == 0 {
		accounts := make(map[int64]struct{})
		for _, event := range events {
			accounts[event.AccountID] = struct{}{}
		}
		if _, unknown := accounts[0]; !unknown {
			result.AccountCount = len(accounts)
		}
	}
	for index := len(events) - 1; index >= 0; index-- {
		event := events[index]
		attempt := dropped + index + 1
		if text := opsDiagnosticMessage(event.Message, event.Detail, event.UpstreamResponseBody, event.Reason); text != "" {
			result.Evidence = &OpsErrorEvidence{Attempt: attempt, AccountID: event.AccountID, Status: event.UpstreamStatusCode, Message: text}
			return result
		}
		if attempt == result.AttemptCount {
			if text := opsDiagnosticMessage(message, detail); text != "" {
				result.Evidence = &OpsErrorEvidence{Status: upstreamStatus, Message: text}
				return result
			}
			if event.Stage == string(GatewayFailureStageAccountAuth) {
				return result
			}
		}
	}
	return result
}
