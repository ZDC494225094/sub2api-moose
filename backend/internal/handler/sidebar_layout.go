package handler

import (
	"errors"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetUserSidebarLayout(c *gin.Context) {
	layouts, err := h.settingService.SidebarLayouts(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, service.SidebarLayouts{User: layouts.User})
}

func (h *SettingHandler) GetSidebarLayouts(c *gin.Context) {
	layouts, err := h.settingService.SidebarLayouts(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, layouts)
}

func (h *SettingHandler) SaveSidebarLayouts(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var layouts *service.SidebarLayouts
	if err := c.ShouldBindJSON(&layouts); err != nil || layouts == nil {
		response.BadRequest(c, "Invalid sidebar configuration")
		return
	}
	err := h.settingService.SaveSidebarLayouts(c.Request.Context(), *layouts)
	if errors.Is(err, service.ErrInvalidSidebarLayout) {
		response.BadRequest(c, err.Error())
		return
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, layouts)
}
