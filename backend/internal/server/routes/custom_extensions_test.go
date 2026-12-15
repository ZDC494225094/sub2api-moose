package routes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/customize"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/invoices"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/iqmonitor"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/marketing"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/rechargecampaigns"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/requesttrace"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/userguide"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/wechat"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	adminhandler "github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type extensionStoreStub struct{ reads int }

func TestWechatUserRoutesUseSinglePrefixWithoutPlayground(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, withPlayground := range []bool{false, true} {
		t.Run(fmt.Sprintf("playground=%t", withPlayground), func(t *testing.T) {
			r := gin.New()
			h := &handler.Handlers{Extensions: &handler.ExtensionHandlers{
				Wechat: wechat.NewHandler(nil, nil, nil, func(*gin.Context) (int64, bool) { return 42, true }),
			}}
			if withPlayground {
				h.Extensions.Playground = &handler.PlaygroundHandler{}
			}
			group := r.Group("/api/v1", func(c *gin.Context) {
				if c.GetHeader("X-Test-Auth") != "yes" {
					c.AbortWithStatus(http.StatusUnauthorized)
					return
				}
				c.Next()
			})
			registerCustomUserRoutes(group, h, nil)
			for _, tc := range []struct {
				method, path string
				status       int
			}{
				{"GET", "/api/v1/wechat/binding", http.StatusOK},
				{"POST", "/api/v1/wechat/bind", http.StatusInternalServerError},
				{"POST", "/api/v1/wechat/lottery-notify", http.StatusInternalServerError},
			} {
				for _, authenticated := range []bool{false, true} {
					req := httptest.NewRequest(tc.method, tc.path, nil)
					want := http.StatusUnauthorized
					if authenticated {
						req.Header.Set("X-Test-Auth", "yes")
						want = tc.status
					}
					w := httptest.NewRecorder()
					r.ServeHTTP(w, req)
					require.Equal(t, want, w.Code, tc.method+" "+tc.path)
				}
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/wechat/wechat/binding", nil))
			require.Equal(t, http.StatusNotFound, w.Code)
		})
	}
}

func (s *extensionStoreStub) GetMultiple(_ context.Context, keys []string) (map[string]string, error) {
	s.reads++
	values := map[string]string{}
	for _, key := range keys {
		values[key] = "false"
	}
	return values, nil
}
func (s *extensionStoreStub) Set(context.Context, string, string) error { return nil }

// Test real route registrars, not only the path matcher. A missing Require would
// invoke an unconfigured handler instead of returning CUSTOM_EXTENSION_DISABLED.
func TestCustomRouteRegistrarsEnforceGatesAfterHostMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &extensionStoreStub{}
	m := customize.NewManager(s)
	r := gin.New()
	r.Use(m.PageMiddleware())
	h := &handler.Handlers{Extensions: &handler.ExtensionHandlers{
		Playground: &handler.PlaygroundHandler{}, Operations: &adminhandler.OperationsHandler{},
		RechargeCampaigns: &rechargecampaigns.Handler{}, RequestTrace: &requesttrace.Handler{},
	}}
	authenticated := r.Group("/api/v1", func(c *gin.Context) {
		if c.GetHeader("X-Test-Auth") != "yes" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Next()
	})
	registerCustomUserRoutes(authenticated, h, m)
	admin := authenticated.Group("/admin")
	registerCustomOperationsRoutes(admin, h, m)
	registerCustomDashboardRoutes(admin.Group("/dashboard"), h, m)
	registerCustomPaymentUserRoutes(authenticated.Group("/payment"), h.Extensions, m)
	registerCustomPaymentAdminRoutes(admin.Group("/payment"), h.Extensions, m)
	publicLimited := false
	registerCustomPaymentPublicRoutes(r.Group("/api/v1/payment/public"), h.Extensions, m, func(c *gin.Context) {
		if publicLimited {
			c.AbortWithStatus(http.StatusTooManyRequests)
			return
		}
		c.Next()
	})
	admin.GET("/dashboard/stats", func(c *gin.Context) { c.Status(http.StatusOK) })

	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/request-trace/access"},
		{"GET", "/api/v1/request-trace/accounts"},
		{"GET", "/api/v1/request-trace/records"},
		{"POST", "/api/v1/request-trace/linked-usage-ids"},
		{"GET", "/api/v1/admin/request-trace/accounts"},
		{"GET", "/api/v1/admin/request-trace/records"},
		{"POST", "/api/v1/admin/request-trace/linked-usage-ids"},
		{"GET", "/api/v1/admin/request-trace/config"},
		{"PUT", "/api/v1/admin/request-trace/config"},
		{"POST", "/api/v1/admin/request-trace/sync"},
		{"POST", "/api/v1/playground/runs"},
		{"POST", "/api/v1/canvas/runs"}, {"GET", "/api/v1/canvas/config"},
		{"GET", "/api/v1/admin/dashboard/operations-funnel"},
		{"GET", "/api/v1/admin/dashboard/operations-finance"},
		{"GET", "/api/v1/admin/operations/balance/history"},
		{"GET", "/api/v1/admin/operations/usage"},
		{"GET", "/api/v1/admin/operations/orders"},
		{"GET", "/api/v1/admin/dashboard/operations-customers"},
		{"GET", "/api/v1/admin/dashboard/operations-users"},
		{"GET", "/api/v1/admin/dashboard/operations-marketing-recipients"},
		{"GET", "/api/v1/admin/dashboard/operations-marketing-email-records"},
		{"POST", "/api/v1/admin/dashboard/operations-marketing-email"},
		{"GET", "/api/v1/payment/campaigns"},
		{"GET", "/api/v1/admin/payment/campaigns"},
		{"POST", "/api/v1/admin/payment/campaigns"}, {"PUT", "/api/v1/admin/payment/campaigns/1"},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			reads := s.reads
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			require.Equal(t, http.StatusUnauthorized, w.Code)
			require.Equal(t, reads, s.reads, "authentication must run before extension storage")
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("X-Test-Auth", "yes")
			w = httptest.NewRecorder()
			r.ServeHTTP(w, req)
			require.Equal(t, http.StatusForbidden, w.Code)
			require.Contains(t, w.Body.String(), "CUSTOM_EXTENSION_DISABLED")
		})
	}
	for _, code := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		publicLimited = code == http.StatusTooManyRequests
		reads := s.reads
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/payment/public/campaigns", nil))
		require.Equal(t, code, w.Code)
		if publicLimited {
			require.Equal(t, reads, s.reads, "public rate limiting must run first")
		}
	}
	reads := s.reads
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/admin/dashboard/stats", nil)
	req.Header.Set("X-Test-Auth", "yes")
	r.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Equal(t, reads, s.reads, "core dashboard must not inherit the extension gate")
}

func TestCoreRoutesDoNotRequireExtensionContainer(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, h := range []*handler.Handlers{nil, {}, {Extensions: &handler.ExtensionHandlers{}}} {
		r := gin.New()
		group := r.Group("/api/v1")
		require.NotPanics(t, func() {
			registerCustomUserRoutes(group, h, nil)
			registerCustomDashboardRoutes(group.Group("/admin/dashboard"), h, nil)
			var extensions *handler.ExtensionHandlers
			if h != nil {
				extensions = h.Extensions
			}
			registerCustomPaymentUserRoutes(group.Group("/payment"), extensions, nil)
			registerCustomPaymentPublicRoutes(group.Group("/payment/public"), extensions, nil, nil)
			registerCustomPaymentAdminRoutes(group.Group("/admin/payment"), extensions, nil)
		})
		group.GET("/admin/dashboard/stats", func(c *gin.Context) { c.Status(http.StatusOK) })
		require.Len(t, r.Routes(), 1, "an absent extension container must not register broken handlers")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/dashboard/stats", nil))
		require.Equal(t, http.StatusOK, w.Code)
	}
}

// A marketing-only container must not depend on the campaign module existing.
// All 14 legacy endpoints retain the host guard chain and URL/method contract.
func TestMarketingRoutesInheritHostGuardsWithoutCampaignDependency(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authenticated := func(c *gin.Context) {
		if c.GetHeader("X-Test-Auth") != "yes" {
			c.AbortWithStatus(401)
			return
		}
		c.Next()
	}
	admin := func(c *gin.Context) {
		if c.GetHeader("X-Test-Admin") != "yes" {
			c.AbortWithStatus(403)
			return
		}
		c.Next()
	}
	limited := func(c *gin.Context) {
		if c.GetHeader("X-Test-Limited") == "yes" {
			c.AbortWithStatus(429)
			return
		}
		c.Next()
	}
	audited := func(c *gin.Context) { c.Header("X-Test-Audited", "yes"); c.Next() }
	h := &handler.ExtensionHandlers{Marketing: marketing.NewHandler[service.RedeemCode](nil, nil, func(*gin.Context) (int64, bool) { return 42, true })}
	registerCustomPaymentUserRoutes(r.Group("/api/v1/payment", authenticated, limited), h, nil)
	registerCustomPaymentAdminRoutes(r.Group("/api/v1/admin/payment", authenticated, admin, audited), h, nil)
	registerCustomPaymentPublicRoutes(r.Group("/api/v1/payment/public"), h, nil, limited)
	cases := []struct {
		method, path string
		status       int
	}{
		{"GET", "/coupons", 200}, {"GET", "/lottery/active", 200}, {"GET", "/lottery/wechat-active", 200}, {"POST", "/lottery/draw", 500}, {"GET", "/lottery/my-records", 200},
		{"GET", "/admin/coupon-templates", 200}, {"POST", "/admin/coupon-templates", 500}, {"PUT", "/admin/coupon-templates/3", 500},
		{"GET", "/admin/lottery/activities", 200}, {"POST", "/admin/lottery/activities", 500}, {"PUT", "/admin/lottery/activities/3", 500}, {"DELETE", "/admin/lottery/activities/3", 500},
		{"GET", "/admin/lottery/activities/3/draw-records", 200}, {"POST", "/admin/lottery/prizes", 500}, {"PUT", "/admin/lottery/prizes/3", 500},
	}
	require.Len(t, r.Routes(), len(cases))
	for _, tc := range cases {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			isAdmin := strings.HasPrefix(tc.path, "/admin/")
			path := "/api/v1/payment" + tc.path
			if isAdmin {
				path = "/api/v1/admin/payment" + strings.TrimPrefix(tc.path, "/admin")
			}
			for _, state := range []string{"anonymous", "user", "limited", "admin"} {
				req := httptest.NewRequest(tc.method, path, nil)
				if state != "anonymous" {
					req.Header.Set("X-Test-Auth", "yes")
				}
				if state == "admin" {
					req.Header.Set("X-Test-Admin", "yes")
				}
				if state == "limited" {
					req.Header.Set("X-Test-Limited", "yes")
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, req)
				want := tc.status
				switch {
				case state == "anonymous":
					want = 401
				case isAdmin && state != "admin":
					want = 403
				case !isAdmin && state == "limited":
					want = 429
				}
				require.Equal(t, want, w.Code, tc.path+" "+state)
				if isAdmin && state == "admin" {
					require.Equal(t, "yes", w.Header().Get("X-Test-Audited"))
				}
			}
		})
	}
	for _, path := range []string{"/api/v1/payment/public/coupons", "/api/v1/payment/public/lottery/active"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 404, w.Code)
	}
}

func TestCustomWechatPublicRoutesAreRateLimited(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	limited := func(c *gin.Context) {
		if c.GetHeader("X-Test-Limited") == "yes" {
			c.AbortWithStatus(429)
			return
		}
		c.Next()
	}
	h := &handler.ExtensionHandlers{Wechat: wechat.NewHandler(nil, nil, nil, nil)}
	registerCustomPaymentPublicRoutes(r.Group("/api/v1/payment/public"), h, nil, limited)
	for _, path := range []string{"/api/v1/payment/public/wechat/oauth/url", "/api/v1/payment/public/wechat/oauth/callback"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Test-Limited", "yes")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		require.Equal(t, 429, w.Code, path)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 500, w.Code, path+" reaches the unconfigured handler")
	}
}

type publicAnnouncementStore struct{ value string }

func (s publicAnnouncementStore) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key("premium-home"): s.value}, nil
}
func (publicAnnouncementStore) Set(context.Context, string, string) error { return nil }

func TestPublicAnnouncementRouteRequiresPremiumHome(t *testing.T) {
	for _, tc := range []struct {
		value string
		code  int
	}{{"false", 403}, {"true", 204}, {"invalid", 503}} {
		t.Run(tc.value, func(t *testing.T) {
			r := gin.New()
			v1 := r.Group("/api/v1")
			calls := 0
			registerCustomPublicAnnouncementRoute(v1, customize.NewManager(publicAnnouncementStore{tc.value}), func(c *gin.Context) { calls++; c.Status(204) })
			v1.GET("/announcements", func(c *gin.Context) { c.Status(204) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/announcements/public", nil))
			require.Equal(t, tc.code, w.Code)
			if tc.code != 204 {
				require.Zero(t, calls)
			} else {
				require.Equal(t, 1, calls)
			}
			w = httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/announcements", nil))
			require.Equal(t, 204, w.Code)
		})
	}
}

type guideFlagStore struct{ value string }

func (s guideFlagStore) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key(userguide.ID): s.value}, nil
}
func (guideFlagStore) Set(context.Context, string, string) error { return nil }

// Exercise the real public/admin registrars: disabled or corrupt switches must
// reject before the manual is read, while enabled routes return saved content.
func TestUserGuideRoutesRequireEnabledModule(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, value := range []string{"false", "true", "invalid"} {
		t.Run(value, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			guide := &userguide.Handler{Store: &userguide.Store{DB: db}}
			manager := customize.NewManager(guideFlagStore{value})
			r := gin.New()
			v1 := r.Group("/api/v1")
			registerCustomPublicGuideRoute(v1, &handler.Handlers{
				Extensions: &handler.ExtensionHandlers{UserGuide: guide},
			}, manager)
			guide.RegisterAdmin(v1.Group("/admin", func(c *gin.Context) {
				if c.GetHeader("X-Test-Admin") != "yes" {
					c.AbortWithStatus(http.StatusUnauthorized)
					return
				}
				c.Next()
			}), manager)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/guide/config", nil))
			require.Equal(t, http.StatusUnauthorized, w.Code)
			for _, path := range []string{"/api/v1/guide", "/api/v1/admin/guide/config"} {
				code := http.StatusForbidden
				if value == "invalid" {
					code = http.StatusServiceUnavailable
				} else if value == "true" {
					code = http.StatusOK
					mock.ExpectQuery("SELECT title, content_md, updated_at FROM user_guide_config").
						WillReturnRows(sqlmock.NewRows([]string{"title", "content_md", "updated_at"}).AddRow("Saved guide", "# Saved content", nil))
				}
				req := httptest.NewRequest("GET", path, nil)
				req.Header.Set("X-Test-Admin", "yes")
				w = httptest.NewRecorder()
				r.ServeHTTP(w, req)
				require.Equal(t, code, w.Code, path)
				if value == "true" {
					require.Contains(t, w.Body.String(), "# Saved content")
				} else {
					require.NotContains(t, w.Body.String(), "Saved content")
					require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

type invoiceFlagStore struct{ value string }

func (s invoiceFlagStore) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key(invoices.ID): s.value}, nil
}
func (invoiceFlagStore) Set(context.Context, string, string) error { return nil }

// Exercise the real registrars: a disabled or corrupt switch rejects before any
// invoice table is read, and an enabled switch still keeps users who are not on
// the allowlist out of everything except the overview.
func TestInvoiceRoutesRequireEnabledModuleAndAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	settingsRow := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"min_amount", "allow_special", "order_window_days", "access_mode", "item_name", "notice", "updated_at"}).
			AddRow("100.00", true, 365, "allowlist", "信息技术服务费", "", nil)
	}
	for _, value := range []string{"false", "true", "invalid"} {
		t.Run(value, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			h := &handler.Handlers{Extensions: &handler.ExtensionHandlers{Invoices: &invoices.Handler{Store: &invoices.Store{DB: db}}}}
			manager := customize.NewManager(invoiceFlagStore{value})
			r := gin.New()
			v1 := r.Group("/api/v1")
			authenticated := v1.Group("", func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
				c.Next()
			})
			registerCustomUserRoutes(authenticated, h, manager)
			registerCustomOperationsRoutes(authenticated.Group("/admin"), h, manager)

			if value == "true" {
				mock.ExpectQuery("SELECT min_amount, allow_special").WillReturnRows(settingsRow())
				mock.ExpectQuery("SELECT 1 FROM invoice_user_access").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"one"}))
				mock.ExpectQuery("SELECT min_amount, allow_special").WillReturnRows(settingsRow())
				mock.ExpectQuery("SELECT 1 FROM invoice_user_access").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"one"}))
				mock.ExpectQuery("SELECT min_amount, allow_special").WillReturnRows(settingsRow())
			}
			for _, tc := range []struct {
				path, enabledBody string
				enabledCode       int
			}{
				{"/api/v1/invoices/overview", `"allowed":false`, http.StatusOK},
				{"/api/v1/invoices/orders", "INVOICE_ACCESS_DENIED", http.StatusForbidden},
				{"/api/v1/admin/invoices/settings", `"min_amount":"100.00"`, http.StatusOK},
			} {
				code := http.StatusForbidden
				if value == "invalid" {
					code = http.StatusServiceUnavailable
				} else if value == "true" {
					code = tc.enabledCode
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
				require.Equal(t, code, w.Code, tc.path)
				require.Equal(t, "no-store", w.Header().Get("Cache-Control"), tc.path)
				if value == "true" {
					require.Contains(t, w.Body.String(), tc.enabledBody, tc.path)
				} else {
					require.NotContains(t, w.Body.String(), "min_amount", tc.path)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

type iqMonitorFlagStore struct{ value string }

func (s iqMonitorFlagStore) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key(iqmonitor.ID): s.value}, nil
}
func (iqMonitorFlagStore) Set(context.Context, string, string) error { return nil }

// Exercise the real registrars: a disabled or corrupt switch rejects before any
// iq-monitor table is read; an enabled switch still keeps users off the
// allowlist out of the page data, and unsigned previews are refused without a
// database read.
func TestIQMonitorRoutesRequireEnabledModuleAndAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)
	configRow := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"config", "updated_at"}).AddRow(`{"visibility":"allowlist"}`, nil)
	}
	for _, value := range []string{"false", "true", "invalid"} {
		t.Run(value, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			h := &handler.Handlers{Extensions: &handler.ExtensionHandlers{IQMonitor: &iqmonitor.Handler{Runtime: &iqmonitor.Runtime{Store: &iqmonitor.Store{DB: db}}}}}
			manager := customize.NewManager(iqMonitorFlagStore{value})
			r := gin.New()
			v1 := r.Group("/api/v1")
			registerCustomPublicIQMonitorRoute(v1, h, manager)
			authenticated := v1.Group("", func(c *gin.Context) {
				c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
				c.Next()
			})
			registerCustomUserRoutes(authenticated, h, manager)
			registerCustomOperationsRoutes(authenticated.Group("/admin"), h, manager)

			if value == "true" {
				mock.ExpectQuery("SELECT config, updated_at FROM iq_monitor_settings").WillReturnRows(configRow())
				mock.ExpectQuery("SELECT 1 FROM iq_monitor_viewers").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"one"}))
				mock.ExpectQuery("SELECT config, updated_at FROM iq_monitor_settings").WillReturnRows(configRow())
				mock.ExpectQuery("SELECT 1 FROM iq_monitor_viewers").WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"one"}))
				mock.ExpectQuery("SELECT config, updated_at FROM iq_monitor_settings").WillReturnRows(configRow())
			}
			for _, tc := range []struct {
				path, enabledBody string
				enabledCode       int
			}{
				{"/api/v1/iq-monitor/access", `"allowed":false`, http.StatusOK},
				{"/api/v1/iq-monitor/overview", "IQ_MONITOR_FORBIDDEN", http.StatusForbidden},
				{"/api/v1/admin/iq-monitor/config", `"interval_minutes"`, http.StatusOK},
				{"/api/v1/iq-monitor/preview/1", "预览链接无效", http.StatusForbidden},
			} {
				code := http.StatusForbidden
				if value == "invalid" {
					code = http.StatusServiceUnavailable
				} else if value == "true" {
					code = tc.enabledCode
				}
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
				require.Equal(t, code, w.Code, tc.path)
				if value == "true" {
					require.Contains(t, w.Body.String(), tc.enabledBody, tc.path)
				} else {
					require.Equal(t, "no-store", w.Header().Get("Cache-Control"), tc.path)
					require.NotContains(t, w.Body.String(), "interval_minutes", tc.path)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
