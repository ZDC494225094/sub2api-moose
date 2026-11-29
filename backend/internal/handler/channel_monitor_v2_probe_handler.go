package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// GetProbeStatus returns the active-probe config, schedule state and the
// recent results of every target (admin).
// GET /api/v1/admin/channel-monitor-v2/probe
func (h *ChannelMonitorV2Handler) GetProbeStatus(c *gin.Context) {
	if h.probe == nil {
		response.Error(c, http.StatusServiceUnavailable, "主动检测不可用")
		return
	}
	status, err := h.probe.Status(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, status)
}

// UpdateProbeConfig saves the active-probe config with optimistic locking.
// PUT /api/v1/admin/channel-monitor-v2/probe/config
func (h *ChannelMonitorV2Handler) UpdateProbeConfig(c *gin.Context) {
	if h.probe == nil {
		response.Error(c, http.StatusServiceUnavailable, "主动检测不可用")
		return
	}
	var input service.ChannelMonitorV2ProbeConfig
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "invalid channel monitor v2 probe config")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "user not found in context")
		return
	}
	updated, err := h.probe.UpdateConfig(c.Request.Context(), input, subject.UserID)
	if err != nil {
		writeChannelMonitorV2ProbeError(c, err)
		return
	}
	response.Success(c, updated)
}

type channelMonitorV2RunProbeRequest struct {
	GroupID int64  `json:"group_id"`
	Model   string `json:"model"`
}

// RunProbe probes one saved target immediately.
// POST /api/v1/admin/channel-monitor-v2/probe/run
func (h *ChannelMonitorV2Handler) RunProbe(c *gin.Context) {
	if h.probe == nil {
		response.Error(c, http.StatusServiceUnavailable, "主动检测不可用")
		return
	}
	var input channelMonitorV2RunProbeRequest
	if err := c.ShouldBindJSON(&input); err != nil || input.GroupID <= 0 || strings.TrimSpace(input.Model) == "" {
		response.BadRequest(c, "group_id and model are required")
		return
	}
	result, err := h.probe.RunNow(c.Request.Context(), service.ChannelMonitorV2ProbeTarget{GroupID: input.GroupID, Model: input.Model})
	if err != nil {
		writeChannelMonitorV2ProbeError(c, err)
		return
	}
	response.Success(c, result)
}

// ProbeGroupModels lists the models schedulable in a group for the target picker.
// GET /api/v1/admin/channel-monitor-v2/probe/group-models?group_id=
func (h *ChannelMonitorV2Handler) ProbeGroupModels(c *gin.Context) {
	if h.probe == nil {
		response.Error(c, http.StatusServiceUnavailable, "主动检测不可用")
		return
	}
	groupID, err := strconv.ParseInt(strings.TrimSpace(c.Query("group_id")), 10, 64)
	if err != nil || groupID <= 0 {
		response.BadRequest(c, "invalid group_id")
		return
	}
	models, err := h.probe.GroupModels(c.Request.Context(), groupID)
	if err != nil {
		writeChannelMonitorV2ProbeError(c, err)
		return
	}
	response.Success(c, gin.H{"models": models})
}

func writeChannelMonitorV2ProbeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrChannelMonitorV2ProbeConfigConflict):
		response.Error(c, http.StatusConflict, "主动检测配置已被其他人修改，请刷新后重试")
	case errors.Is(err, service.ErrChannelMonitorV2ProbeInvalidConfig):
		response.BadRequest(c, err.Error())
	case errors.Is(err, service.ErrChannelMonitorV2ProbeUnavailable):
		response.Error(c, http.StatusServiceUnavailable, "主动检测不可用")
	default:
		response.ErrorFrom(c, err)
	}
}
