package handler

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetImageCompression(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	cfg, err := h.settingService.GetImageCompression(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *SettingHandler) SaveImageCompression(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2048)
	var input struct {
		Enabled *bool `json:"enabled" binding:"required"`
		MinKB   *int  `json:"min_kb" binding:"required,min=0,max=16384"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid image compression settings")
		return
	}
	cfg := service.ImageCompressionConfig{Enabled: *input.Enabled, MinKB: *input.MinKB}
	if err := h.settingService.SaveImageCompression(c.Request.Context(), cfg); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, cfg)
}

func (h *SettingHandler) UserImageCompressionRecords(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	h.imageCompressionRecords(c, subject.UserID)
}

func (h *SettingHandler) AdminImageCompressionRecords(c *gin.Context) {
	h.imageCompressionRecords(c, 0)
}

func (h *SettingHandler) imageCompressionRecords(c *gin.Context, userID int64) {
	c.Header("Cache-Control", "private, no-store")
	records, err := h.settingService.ImageCompressionRecords(c.Request.Context(), userID)
	if err != nil {
		response.InternalError(c, "Image compression history unavailable")
		return
	}
	response.Success(c, records)
}
