package handler

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

type PlaygroundHandler struct {
	runService     *service.PlaygroundRunService
	apiKeyService  *service.APIKeyService
	gatewayService *service.GatewayService
}

func NewPlaygroundHandler(runService *service.PlaygroundRunService, apiKeyService *service.APIKeyService, gatewayService *service.GatewayService) *PlaygroundHandler {
	return &PlaygroundHandler{runService: runService, apiKeyService: apiKeyService, gatewayService: gatewayService}
}

type canvasRunRequest struct {
	GroupID int64 `json:"groupId"`
	service.PlaygroundRunRequest
}

func (h *PlaygroundHandler) ListCanvasRuns(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 20
	}
	status := c.Query("status")
	if status != "" && status != "reserved" && status != "succeeded" && status != "failed" {
		response.BadRequest(c, "Invalid task status")
		return
	}
	result, err := h.runService.ListCanvasRuns(c.Request.Context(), page, size, strings.TrimSpace(c.Query("search")), status)
	if err != nil {
		response.InternalError(c, "读取画布任务失败，请检查数据库迁移及服务端日志")
		return
	}
	response.Success(c, result)
}

type canvasGroupConfig struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Platform       string              `json:"platform"`
	RateMultiplier float64             `json:"rateMultiplier"`
	Models         []canvasModelConfig `json:"models"`
}

type canvasModelConfig struct {
	Name     string `json:"name"`
	Platform string `json:"platform,omitempty"`
}

// GetCanvasConfig exposes only the current user's allowed groups and the
// models schedulable within each group. It intentionally contains no gateway
// credential because canvas requests are signed by the logged-in user session.
func (h *PlaygroundHandler) GetCanvasConfig(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.apiKeyService == nil {
		response.InternalError(c, "Canvas service is not available")
		return
	}

	groups, err := h.apiKeyService.GetAvailableGroups(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	result := make([]canvasGroupConfig, 0, len(groups))
	for i := range groups {
		group := groups[i]
		platform := group.Platform
		if platform == service.PlatformComposite {
			platform = ""
		}
		models := make([]canvasModelConfig, 0)
		if h.gatewayService != nil {
			for _, model := range h.gatewayService.GetAvailableModelDetails(c.Request.Context(), &group.ID, platform) {
				models = append(models, canvasModelConfig{Name: model.Name, Platform: model.Platform})
			}
		}
		result = append(result, canvasGroupConfig{
			ID:             group.ID,
			Name:           group.Name,
			Platform:       platform,
			RateMultiplier: h.canvasGroupRateMultiplier(c.Request.Context(), subject.UserID, group, timezone.Now()),
			Models:         models,
		})
	}
	response.Success(c, result)
}

// canvasGroupRateMultiplier follows the same user override and peak-rate
// order as gateway usage billing. Image/video-specific pricing remains on the
// normal gateway path and is deliberately not duplicated in canvas metadata.
func (h *PlaygroundHandler) canvasGroupRateMultiplier(ctx context.Context, userID int64, group service.Group, now time.Time) float64 {
	rate := group.RateMultiplier
	if h.gatewayService != nil {
		rate = h.gatewayService.ResolveUserGroupRateMultiplier(ctx, userID, group.ID, rate)
	}
	return rate * group.PeakMultiplierAt(now)
}

// StartCanvasRun binds a canvas job to a user-selected group without exposing
// or requiring a user-managed API key. The internally managed key enters the
// normal gateway path, so account selection and billing semantics remain the
// same as external API traffic.
func (h *PlaygroundHandler) StartCanvasRun(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil || h.apiKeyService == nil {
		response.InternalError(c, "Canvas service is not available")
		return
	}

	var req canvasRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	req.Trace = service.PlaygroundTraceMeta{Source: service.PlaygroundTraceSourceCanvas, GroupID: req.GroupID}
	if !h.canvasModelAvailable(c.Request.Context(), subject.UserID, req.GroupID, req.Model) {
		h.runService.RecordStartFailure(subject.UserID, req.PlaygroundRunRequest, service.PlaygroundStageValidation, errors.New("所选分组中没有可用的该模型"))
		response.BadRequest(c, "Model is not available in the selected group")
		return
	}
	managedKey, err := h.apiKeyService.GetOrCreateCanvasManagedKey(c.Request.Context(), subject.UserID, req.GroupID)
	if err != nil {
		h.runService.RecordStartFailure(subject.UserID, req.PlaygroundRunRequest, service.PlaygroundStageValidation, err)
		response.ErrorFrom(c, err)
		return
	}
	if req.Mode == "audio" && managedKey.Platform != service.PlatformGrok {
		h.runService.RecordStartFailure(subject.UserID, req.PlaygroundRunRequest, service.PlaygroundStageValidation, errors.New("音频生成目前仅支持 Grok 分组"))
		response.BadRequest(c, "Audio generation is currently available only for Grok groups")
		return
	}
	req.CanvasKey = managedKey
	req.APIKey = managedKey.Key
	req.Platform = managedKey.Platform
	req.EndpointBase = ""
	req.DisplayEndpoint = ""

	run, err := h.runService.Start(subject.UserID, req.PlaygroundRunRequest, playgroundRequestBaseURL(c))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Accepted(c, run)
}

func (h *PlaygroundHandler) canvasModelAvailable(ctx context.Context, userID, groupID int64, model string) bool {
	if h.gatewayService == nil || groupID <= 0 || strings.TrimSpace(model) == "" {
		return false
	}
	groups, err := h.apiKeyService.GetAvailableGroups(ctx, userID)
	if err != nil {
		return false
	}
	for i := range groups {
		group := groups[i]
		if group.ID != groupID {
			continue
		}
		platform := group.Platform
		if platform == service.PlatformComposite {
			platform = ""
		}
		for _, available := range h.gatewayService.GetAvailableModels(ctx, &group.ID, platform) {
			if available == model {
				return true
			}
		}
		return false
	}
	return false
}

func (h *PlaygroundHandler) StartRun(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}

	var req service.PlaygroundRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	req.Trace = h.playgroundTraceMeta(c.Request.Context(), subject.UserID, req.APIKey)

	run, err := h.runService.Start(subject.UserID, req, playgroundRequestBaseURL(c))
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Accepted(c, run)
}

// playgroundTraceMeta links a run to the caller's own key and group. A key the
// user only pasted (owned by someone else) stays unlinked: its usage belongs
// to its owner and must not be joined into this user's records.
func (h *PlaygroundHandler) playgroundTraceMeta(ctx context.Context, userID int64, rawKey string) service.PlaygroundTraceMeta {
	meta := service.PlaygroundTraceMeta{Source: service.PlaygroundTraceSourcePlayground}
	rawKey = strings.TrimSpace(rawKey)
	if h.apiKeyService == nil || rawKey == "" {
		return meta
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	key, err := h.apiKeyService.GetByKey(lookupCtx, rawKey)
	if err != nil || key == nil || key.UserID != userID {
		return meta
	}
	meta.APIKeyID = key.ID
	if key.GroupID != nil {
		meta.GroupID = *key.GroupID
	}
	if key.Group != nil && key.Group.Platform != "" {
		meta.Platform = key.Group.Platform
	} else if key.Platform != "" {
		meta.Platform = key.Platform
	}
	return meta
}

func (h *PlaygroundHandler) GetRun(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}

	run, ok := h.runService.Get(subject.UserID, c.Param("id"))
	if !ok {
		response.NotFound(c, "Playground run not found")
		return
	}
	response.Success(c, run)
}

func (h *PlaygroundHandler) GetRunImage(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}

	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		response.BadRequest(c, "Invalid image index")
		return
	}
	asset, found, err := h.runService.GetImage(subject.UserID, c.Param("id"), index)
	if !found {
		response.NotFound(c, "Playground image not found")
		return
	}
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Length", strconv.Itoa(len(asset.Data)))
	c.Data(http.StatusOK, asset.ContentType, asset.Data)
}

func (h *PlaygroundHandler) GetRunVideo(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		response.BadRequest(c, "Invalid video index")
		return
	}
	asset, found, err := h.runService.GetVideoContext(c.Request.Context(), subject.UserID, c.Param("id"), index)
	if !found {
		response.NotFound(c, "Playground video not found")
		return
	}
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Length", strconv.Itoa(len(asset.Data)))
	c.Data(http.StatusOK, asset.ContentType, asset.Data)
}

func (h *PlaygroundHandler) GetRunAudio(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}
	index, err := strconv.Atoi(c.Param("index"))
	if err != nil || index < 0 {
		response.BadRequest(c, "Invalid audio index")
		return
	}
	asset, found, err := h.runService.GetAudio(subject.UserID, c.Param("id"), index)
	if !found {
		response.NotFound(c, "Playground audio not found")
		return
	}
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Length", strconv.Itoa(len(asset.Data)))
	c.Data(http.StatusOK, asset.ContentType, asset.Data)
}

func (h *PlaygroundHandler) CancelRun(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	if h.runService == nil {
		response.InternalError(c, "Playground run service is not available")
		return
	}

	run, ok := h.runService.Cancel(subject.UserID, c.Param("id"))
	if ok && run != nil && (run.Status == service.PlaygroundRunQueued || run.Status == service.PlaygroundRunRunning) {
		response.InternalError(c, "任务取消或退款尚未完成，请稍后重试")
		return
	}
	if !ok {
		response.NotFound(c, "Playground run not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data":    run,
	})
}

func playgroundRequestBaseURL(c *gin.Context) string {
	// Playground jobs call this server's gateway asynchronously. Use the actual
	// listener address so long image requests do not hairpin through a CDN.
	if c.Request != nil {
		if localAddr, ok := c.Request.Context().Value(http.LocalAddrContextKey).(net.Addr); ok {
			address := strings.TrimSpace(localAddr.String())
			if address != "" {
				scheme := "http"
				if c.Request.TLS != nil {
					scheme = "https"
				}
				return scheme + "://" + address
			}
		}
	}

	scheme := strings.TrimSpace(c.GetHeader("X-Forwarded-Proto"))
	if scheme == "" {
		scheme = strings.TrimSpace(c.GetHeader("X-Forwarded-Scheme"))
	}
	if scheme == "" {
		if c.Request != nil && c.Request.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	if comma := strings.Index(scheme, ","); comma >= 0 {
		scheme = strings.TrimSpace(scheme[:comma])
	}

	host := strings.TrimSpace(c.GetHeader("X-Forwarded-Host"))
	if host == "" && c.Request != nil {
		host = c.Request.Host
	}
	if comma := strings.Index(host, ","); comma >= 0 {
		host = strings.TrimSpace(host[:comma])
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return scheme + "://" + host
}
