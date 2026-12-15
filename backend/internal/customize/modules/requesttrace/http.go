package requesttrace

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/customize"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

type Handler struct{ Runtime *Runtime }

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Next()
}

func (h *Handler) RegisterUser(group *gin.RouterGroup, manager *customize.Manager) {
	g := group.Group("/request-trace", manager.Require(ID), noStore)
	g.GET("/access", h.access)
	g.GET("/accounts", h.forUser(h.accounts))
	g.GET("/records", h.forUser(h.records))
	g.POST("/linked-usage-ids", h.forUser(h.linkedUsageIDs))
}

func (h *Handler) RegisterAdmin(group *gin.RouterGroup, manager *customize.Manager) {
	g := group.Group("/request-trace", manager.Require(ID), noStore)
	g.GET("/config", h.getConfig)
	g.PUT("/config", h.saveConfig)
	g.POST("/sync", h.sync)
	g.GET("/accounts", func(c *gin.Context) { h.accounts(c, 0) })
	g.GET("/records", func(c *gin.Context) { h.records(c, 0) })
	g.POST("/linked-usage-ids", func(c *gin.Context) { h.linkedUsageIDs(c, 0) })
}

func (h *Handler) allowed(c *gin.Context) (int64, bool) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		return 0, false
	}
	var allowed bool
	err := h.Runtime.Store.DB.QueryRowContext(c.Request.Context(), `SELECT visible AND credential<>'' FROM request_trace_settings WHERE id=1`).Scan(&allowed)
	return subject.UserID, err == nil && allowed
}

func (h *Handler) access(c *gin.Context) {
	_, ok := h.allowed(c)
	response.Success(c, gin.H{"allowed": ok})
}

func (h *Handler) forUser(next func(*gin.Context, int64)) gin.HandlerFunc {
	return func(c *gin.Context) {
		uid, ok := h.allowed(c)
		if !ok {
			response.Forbidden(c, "请求追踪暂未开放")
			return
		}
		next(c, uid)
	}
}

func (h *Handler) accounts(c *gin.Context, uid int64) {
	result, err := h.Runtime.Store.overview(c.Request.Context(), uid)
	if err != nil {
		response.InternalError(c, "读取账号状态失败")
		return
	}
	response.Success(c, result)
}

func (h *Handler) records(c *gin.Context, uid int64) {
	page, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 10000 {
		response.BadRequest(c, "页码无效")
		return
	}
	f := filter{Page: page, UserID: uid, RequestID: strings.TrimSpace(c.Query("request_id")), Code: strings.ToUpper(strings.TrimSpace(c.Query("code")))}
	if id, ok := c.GetQuery("usage_id"); ok {
		f.UsageID, err = strconv.ParseInt(id, 10, 64)
		if err != nil || f.UsageID <= 0 {
			response.BadRequest(c, "用量编号无效")
			return
		}
	}
	if len(f.RequestID) > 128 || len(f.Code) > 12 {
		response.BadRequest(c, "查询条件无效")
		return
	}
	result, err := h.Runtime.Store.records(c.Request.Context(), f)
	if err != nil {
		response.InternalError(c, "读取请求记录失败")
		return
	}
	response.Success(c, result)
}

func (h *Handler) linkedUsageIDs(c *gin.Context, uid int64) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var in struct {
		UsageIDs []int64 `json:"usage_ids" binding:"required,min=1,max=1000,dive,gt=0"`
	}
	if c.ShouldBindJSON(&in) != nil {
		response.BadRequest(c, "用量编号列表无效")
		return
	}
	ids, err := h.Runtime.Store.linkedUsageIDs(c.Request.Context(), uid, in.UsageIDs)
	if err != nil {
		response.InternalError(c, "读取请求关联状态失败")
		return
	}
	response.Success(c, gin.H{"usage_ids": ids})
}

func (h *Handler) getConfig(c *gin.Context) {
	cfg, err := h.Runtime.Store.config(c.Request.Context())
	if err != nil {
		response.InternalError(c, "读取追踪设置失败")
		return
	}
	response.Success(c, cfg)
}

func (h *Handler) saveConfig(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 24<<10)
	var in configInput
	if c.ShouldBindJSON(&in) != nil {
		response.BadRequest(c, "配置格式错误")
		return
	}
	in.RefreshToken = strings.TrimSpace(in.RefreshToken)
	if len(in.RefreshToken) > 16384 || strings.ContainsAny(in.RefreshToken, "\r\n\t ") || (in.ClearToken && in.RefreshToken != "") {
		response.BadRequest(c, "请检查刷新令牌")
		return
	}
	if in.Visible && in.RefreshToken == "" && !in.ClearToken {
		cfg, err := h.Runtime.Store.config(c.Request.Context())
		if err != nil || !cfg.Configured {
			response.BadRequest(c, "请先配置刷新令牌")
			return
		}
	}
	err := h.Runtime.Store.saveConfig(c.Request.Context(), in)
	switch {
	case errors.Is(err, errBusy):
		response.Error(c, http.StatusConflict, errBusy.Error())
	case errors.Is(err, errCredential):
		response.BadRequest(c, errCredential.Error())
	case err != nil:
		response.InternalError(c, "保存追踪设置失败")
	default:
		h.getConfig(c)
	}
}

func (h *Handler) sync(c *gin.Context) {
	err := h.Runtime.sync(c.Request.Context(), true)
	if errors.Is(err, errBusy) {
		response.Error(c, http.StatusConflict, "请配置刷新令牌，或等待当前同步结束")
		return
	}
	if err != nil {
		response.InternalError(c, "同步失败，请稍后重试")
		return
	}
	h.getConfig(c)
}
