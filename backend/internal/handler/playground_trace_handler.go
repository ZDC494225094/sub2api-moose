package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

var (
	playgroundTraceModes    = map[string]bool{"chat": true, "image": true, "video": true, "audio": true}
	playgroundTraceStatuses = map[string]bool{
		service.PlaygroundTraceStatusRunning:   true,
		service.PlaygroundTraceStatusSucceeded: true,
		service.PlaygroundTraceStatusFailed:    true,
		service.PlaygroundTraceStatusCanceled:  true,
	}
	playgroundTraceUpstreamStates = map[string]bool{
		service.UpstreamStatePending: true,
		service.UpstreamStateReached: true,
		service.UpstreamStateNotSent: true,
		service.UpstreamStateNetwork: true,
		service.UpstreamStateUnknown: true,
	}
	playgroundTraceSources = map[string]bool{
		service.PlaygroundTraceSourcePlayground: true,
		service.PlaygroundTraceSourceCanvas:     true,
	}
)

// ListTraces lists the current user's playground / canvas run ledger.
// GET /api/v1/playground/traces
func (h *PlaygroundHandler) ListTraces(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}
	page, pageSize := response.ParsePagination(c)
	if pageSize > 100 {
		pageSize = 100
	}
	filter := service.PlaygroundTraceFilter{Page: page, PageSize: pageSize}
	if !playgroundTraceEnum(c, "mode", playgroundTraceModes, &filter.Mode) ||
		!playgroundTraceEnum(c, "status", playgroundTraceStatuses, &filter.Status) ||
		!playgroundTraceEnum(c, "upstream_state", playgroundTraceUpstreamStates, &filter.UpstreamState) ||
		!playgroundTraceEnum(c, "source", playgroundTraceSources, &filter.Source) {
		return
	}
	filter.Model = strings.TrimSpace(c.Query("model"))
	if len(filter.Model) > 200 {
		response.BadRequest(c, "Invalid model")
		return
	}
	if raw := strings.TrimSpace(c.Query("api_key_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 0 {
			response.BadRequest(c, "Invalid api_key_id")
			return
		}
		filter.APIKeyID = id
	}
	userTZ := c.Query("timezone")
	if raw := strings.TrimSpace(c.Query("start_date")); raw != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid start_date format, use YYYY-MM-DD")
			return
		}
		filter.StartTime = &t
	}
	if raw := strings.TrimSpace(c.Query("end_date")); raw != "" {
		t, err := timezone.ParseInUserLocation("2006-01-02", raw, userTZ)
		if err != nil {
			response.BadRequest(c, "Invalid end_date format, use YYYY-MM-DD")
			return
		}
		end := t.AddDate(0, 0, 1)
		filter.EndTime = &end
	}
	items, total, err := h.runService.ListTraces(c.Request.Context(), subject.UserID, filter)
	if err != nil {
		if errors.Is(err, service.ErrPlaygroundTraceUnavailable) {
			response.Error(c, http.StatusServiceUnavailable, "体验中心记录暂不可用")
			return
		}
		response.InternalError(c, "读取体验中心记录失败")
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

// GetTrace returns one run with its gateway calls and matched usage.
// GET /api/v1/playground/traces/:id
func (h *PlaygroundHandler) GetTrace(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid id")
		return
	}
	trace, err := h.runService.GetTrace(c.Request.Context(), subject.UserID, id)
	if err != nil {
		writePlaygroundTraceError(c, err)
		return
	}
	response.Success(c, trace)
}

// AdminGetTrace returns any user's run for the admin usage records.
// GET /api/v1/admin/usage/runs/:id
func (h *PlaygroundHandler) AdminGetTrace(c *gin.Context) {
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid id")
		return
	}
	trace, err := h.runService.GetTraceAdmin(c.Request.Context(), id)
	if err != nil {
		writePlaygroundTraceError(c, err)
		return
	}
	response.Success(c, trace)
}

func writePlaygroundTraceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrPlaygroundTraceNotFound):
		response.NotFound(c, "体验中心记录不存在")
	case errors.Is(err, service.ErrPlaygroundTraceUnavailable):
		response.Error(c, http.StatusServiceUnavailable, "体验中心记录暂不可用")
	default:
		response.InternalError(c, "读取体验中心记录失败")
	}
}

func playgroundTraceEnum(c *gin.Context, name string, allowed map[string]bool, target *string) bool {
	value := strings.TrimSpace(c.Query(name))
	if value == "" {
		return true
	}
	if !allowed[value] {
		response.BadRequest(c, "Invalid "+name)
		return false
	}
	*target = value
	return true
}
