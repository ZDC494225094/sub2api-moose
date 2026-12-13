package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpsErrorDiagnosticKeepsEvidenceWithOriginalAccount(t *testing.T) {
	events := `[
		{"account_id":252,"upstream_status_code":502,"detail":"{\"error\":{\"message\":\"Upstream access forbidden, please contact administrator\"}}","reported_headers":{"x-private":"secret-header"}},
		{"account_id":253,"upstream_status_code":502,"detail":"error code: 502"},
		{"account_id":164,"upstream_status_code":502,"message":"Upstream service temporarily unavailable"}
	]`
	result := BuildOpsErrorDiagnostic(35, 502, 502, "", "error code: 502", events)
	require.Equal(t, 3, result.AttemptCount)
	require.Equal(t, 3, result.AccountCount)
	require.Equal(t, &OpsErrorEvidence{Attempt: 1, AccountID: 252, Status: 502, Message: "Upstream access forbidden, please contact administrator"}, result.Evidence)
	payload, err := json.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(payload), "secret-header")
	require.NotContains(t, string(payload), "reported_headers")
}

func TestOpsErrorDiagnosticRepeatedImagePermission(t *testing.T) {
	event := `{"account_id":7728,"upstream_status_code":403,"message":"Image generation is not enabled for this group"}`
	result := BuildOpsErrorDiagnostic(41, 502, 403, "", "", "["+strings.Join([]string{event, event, event, event}, ",")+"]")
	require.Equal(t, 4, result.AttemptCount)
	require.Equal(t, 1, result.AccountCount)
	require.Equal(t, &OpsErrorEvidence{Attempt: 4, AccountID: 7728, Status: 403, Message: ImageGenerationPermissionMessage()}, result.Evidence)
}

func TestOpsErrorDiagnosticPrefersFinalSpecificEvidence(t *testing.T) {
	events := `[null,{"dropped_earlier_attempts":4,"upstream_status_code":403,"message":"access denied"},{"account_id":18,"upstream_status_code":429,"message":"rate limited"}]`
	result := BuildOpsErrorDiagnostic(7, 502, 429, "rate limited", "", events)
	require.Equal(t, 502, result.GatewayStatus)
	require.Equal(t, 429, result.UpstreamStatus)
	require.Equal(t, 6, result.AttemptCount)
	require.Equal(t, &OpsErrorEvidence{Attempt: 6, AccountID: 18, Status: 429, Message: "rate limited"}, result.Evidence)
	auth := BuildOpsErrorDiagnostic(8, 503, 0, "", "", `[{"message":"old error"},{"stage":"account_auth","message":"Service temporarily unavailable"}]`)
	require.Nil(t, auth.Evidence)
}

func TestOpsErrorDiagnosticAvoidsGenericPayloadsAndRedacts(t *testing.T) {
	for _, raw := range []string{"", "null", "[]", "[null]", "not-json", `[{"detail":"<html>error</html>"}]`, `[{"message":"Bad Gateway"}]`} {
		diagnostic := BuildOpsErrorDiagnostic(9, 503, 0, "Service temporarily unavailable", "error code: 502", raw)
		require.Nil(t, diagnostic.Evidence, raw)
	}
	result := BuildOpsErrorDiagnostic(10, 502, 400, "", `{"error":{"message":"Invalid tools schema: Bearer abcd https://example.test/?key=secret"}}`, "bad-json")
	require.Contains(t, result.Evidence.Message, "Invalid tools schema")
	require.NotContains(t, result.Evidence.Message, "abcd")
	require.NotContains(t, result.Evidence.Message, "example.test")
	require.LessOrEqual(t, len(opsDiagnosticMessage(strings.Repeat("工具", 2000))), 320)
	user := ToUserErrorRequestDetail(&OpsErrorLogDetail{OpsErrorLog: OpsErrorLog{Message: "Service temporarily unavailable", ErrorDiagnostic: result}})
	payload, err := json.Marshal(user)
	require.NoError(t, err)
	require.NotContains(t, string(payload), "error_diagnostic")
	require.NotContains(t, string(payload), "Invalid tools schema")
	require.Equal(t, "Service temporarily unavailable", user.Message)
}
