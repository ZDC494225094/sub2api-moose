package routes

import (
	"github.com/Wei-Shaw/sub2api/internal/customize"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/gin-gonic/gin"
)

// These helpers inherit their caller's authentication, rate-limit and audit
// middleware. Runtime switches are enforced by customize.Manager before entry.
func registerCustomUserRoutes(authenticated *gin.RouterGroup, h *handler.Handlers, extensions *customize.Manager) {
	if h != nil && h.Extensions != nil && h.Extensions.Wechat != nil {
		h.Extensions.Wechat.RegisterUserRoutes(authenticated)
	}
	if h != nil && h.Extensions != nil && h.Extensions.Invoices != nil {
		h.Extensions.Invoices.RegisterUser(authenticated, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.IQMonitor != nil {
		h.Extensions.IQMonitor.RegisterUser(authenticated, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.RequestTrace != nil {
		h.Extensions.RequestTrace.RegisterUser(authenticated, extensions)
	}
	// Core-only hosts and upstream route tests do not have to construct plugins.
	if h == nil || h.Extensions == nil || h.Extensions.Playground == nil {
		return
	}
	playground := authenticated.Group("/playground")
	playground.POST("/runs", extensions.Require("playground"), h.Extensions.Playground.StartRun)
	playground.GET("/runs/:id", h.Extensions.Playground.GetRun)
	playground.GET("/runs/:id/images/:index", h.Extensions.Playground.GetRunImage)
	playground.GET("/runs/:id/videos/:index", h.Extensions.Playground.GetRunVideo)
	playground.GET("/runs/:id/audio/:index", h.Extensions.Playground.GetRunAudio)
	playground.DELETE("/runs/:id", h.Extensions.Playground.CancelRun)
	// Run ledger stays readable while the extension is off, like run queries.
	playground.GET("/traces", h.Extensions.Playground.ListTraces)
	playground.GET("/traces/:id", h.Extensions.Playground.GetTrace)
	canvas := authenticated.Group("/canvas")
	canvas.GET("/config", extensions.Require("infinite-canvas"), h.Extensions.Playground.GetCanvasConfig)
	canvas.POST("/runs", extensions.Require("infinite-canvas"), h.Extensions.Playground.StartCanvasRun)
	canvas.GET("/runs/:id", h.Extensions.Playground.GetRun)
	canvas.GET("/runs/:id/images/:index", h.Extensions.Playground.GetRunImage)
	canvas.GET("/runs/:id/videos/:index", h.Extensions.Playground.GetRunVideo)
	canvas.GET("/runs/:id/audio/:index", h.Extensions.Playground.GetRunAudio)
	canvas.DELETE("/runs/:id", h.Extensions.Playground.CancelRun)
}

func registerCustomOperationsRoutes(admin *gin.RouterGroup, h *handler.Handlers, extensions *customize.Manager) {
	if h != nil && h.Extensions != nil && h.Extensions.BotNotify != nil {
		h.Extensions.BotNotify.Register(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.UserGuide != nil {
		h.Extensions.UserGuide.RegisterAdmin(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.GatewayLogArchive != nil {
		h.Extensions.GatewayLogArchive.Register(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.Invoices != nil {
		h.Extensions.Invoices.RegisterAdmin(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.IQMonitor != nil {
		h.Extensions.IQMonitor.RegisterAdmin(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.RequestTrace != nil {
		h.Extensions.RequestTrace.RegisterAdmin(admin, extensions)
	}
	if h != nil && h.Extensions != nil && h.Extensions.Playground != nil {
		// Detail of a failed playground / canvas run listed in usage records.
		admin.GET("/usage/runs/:id", h.Extensions.Playground.AdminGetTrace)
	}
	if h == nil || h.Extensions == nil || h.Extensions.Operations == nil {
		return
	}
	operations := admin.Group("/operations", extensions.Require("operations-analytics"))
	operations.GET("/balance/history", h.Extensions.Operations.GetOperationsBalanceHistory)
	operations.GET("/usage", h.Extensions.Operations.ListOperationsUsage)
	operations.GET("/orders", h.Extensions.Operations.ListOperationsOrders)
}

func registerCustomDashboardRoutes(dashboard *gin.RouterGroup, h *handler.Handlers, extensions *customize.Manager) {
	if h == nil || h.Extensions == nil || h.Extensions.Operations == nil {
		return
	}
	// A child group keeps the gate off upstream dashboard endpoints.
	dashboard = dashboard.Group("", extensions.Require("operations-analytics"))
	dashboard.GET("/operations-funnel", h.Extensions.Operations.GetOperationsFunnel)
	dashboard.GET("/operations-finance", h.Extensions.Operations.GetOperationsFinance)
	dashboard.GET("/operations-customers", h.Extensions.Operations.GetOperationsCustomers)
	dashboard.GET("/operations-users", h.Extensions.Operations.GetOperationsUserDetails)
	dashboard.GET("/operations-marketing-recipients", h.Extensions.Operations.ListOperationsMarketingRecipients)
	dashboard.GET("/operations-marketing-email-records", h.Extensions.Operations.ListOperationsMarketingEmailRecords)
	dashboard.POST("/operations-marketing-email", h.Extensions.Operations.SendOperationsMarketingEmail)
}

func registerCustomPaymentUserRoutes(group *gin.RouterGroup, h *handler.ExtensionHandlers, extensions *customize.Manager) {
	if h != nil && h.Marketing != nil {
		h.Marketing.RegisterUserRoutes(group)
	}
	if h == nil || h.RechargeCampaigns == nil {
		return
	}
	group.GET("/campaigns", extensions.Require(customize.RechargeCampaigns), h.RechargeCampaigns.ListPublic)
}
func registerCustomPaymentPublicRoutes(group *gin.RouterGroup, h *handler.ExtensionHandlers, extensions *customize.Manager, rateLimit gin.HandlerFunc) {
	if h != nil && h.Wechat != nil {
		wechatGroup := group
		if rateLimit != nil {
			// Anonymous callbacks each trigger an outbound WeChat code exchange.
			wechatGroup = group.Group("", rateLimit)
		}
		h.Wechat.RegisterPublicRoutes(wechatGroup)
	}
	if h == nil || h.RechargeCampaigns == nil {
		return
	}
	group.GET("/campaigns", rateLimit, extensions.Require(customize.RechargeCampaigns), h.RechargeCampaigns.ListPublic)
}
func registerCustomPaymentAdminRoutes(group *gin.RouterGroup, h *handler.ExtensionHandlers, extensions *customize.Manager) {
	if h != nil && h.Marketing != nil {
		h.Marketing.RegisterAdminRoutes(group)
	}
	if h == nil || h.RechargeCampaigns == nil {
		return
	}
	group = group.Group("", extensions.Require(customize.RechargeCampaigns))
	group.GET("/campaigns", h.RechargeCampaigns.ListAdmin)
	group.POST("/campaigns", h.RechargeCampaigns.Save)
	group.PUT("/campaigns/:id", h.RechargeCampaigns.Save)
}

// Public announcements are a premium-home addition; authenticated upstream
// announcement routes remain independent of this switch.
func registerCustomPublicAnnouncementRoute(v1 *gin.RouterGroup, extensions *customize.Manager, list gin.HandlerFunc) {
	v1.GET("/announcements/public", extensions.Require("premium-home"), list)
}

// The public user guide is a user-guide extension addition, mounted next to
// the public announcements route and gated by its own switch.
func registerCustomPublicGuideRoute(v1 *gin.RouterGroup, h *handler.Handlers, extensions *customize.Manager) {
	if h == nil || h.Extensions == nil || h.Extensions.UserGuide == nil {
		return
	}
	v1.GET("/guide", extensions.Require("user-guide"), h.Extensions.UserGuide.Public)
}

// The iq-monitor drawing preview is loaded by iframes, which cannot send the
// console's bearer token; a short-lived HMAC signature in the URL is the
// credential and the response carries its own sandboxing CSP.
func registerCustomPublicIQMonitorRoute(v1 *gin.RouterGroup, h *handler.Handlers, extensions *customize.Manager) {
	if h == nil || h.Extensions == nil || h.Extensions.IQMonitor == nil {
		return
	}
	h.Extensions.IQMonitor.RegisterPublic(v1, extensions)
}

// customGatewayCapture archives gateway request/response bodies for the
// gateway-log-archive extension and records the outcome of this server's own
// loopback requests (playground runs, channel probes) for their run ledgers.
// It is mounted after API key auth and before composite rewriting; without
// the archive extension only the loopback capture remains.
func customGatewayCapture(h *handler.Handlers) gin.HandlerFunc {
	archive := func(c *gin.Context) { c.Next() }
	if h != nil && h.Extensions != nil && h.Extensions.GatewayLogArchive != nil {
		archive = h.Extensions.GatewayLogArchive.GatewayCapture()
	}
	return func(c *gin.Context) {
		if finish := handler.BeginLoopbackTraceCapture(c); finish != nil {
			defer finish()
		}
		archive(c)
		// Keep the remaining handlers inside this frame so the deferred
		// capture sees their result; a no-op when archive already ran them.
		c.Next()
	}
}
