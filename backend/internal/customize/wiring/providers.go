// Package wiring is the business-extension composition root. It is deliberately
// outside core service/handler provider sets and unrelated to OAuth provider plugins.
package wiring

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/marketing"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/rechargecampaigns"
	"github.com/Wei-Shaw/sub2api/internal/customize/modules/wechat"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/wire"
)

var ProviderSet = wire.NewSet(
	ProvideBotNotify,
	ProvideUserGuide,
	ProvideGatewayLogArchive,
	ProvideInvoices,
	ProvideIQMonitor,
	ProvideRequestTrace,
	repository.NewOperationsRepository,
	service.NewOperationsService,
	service.NewOperationsMarketingEmailService,
	ProvidePlaygroundRunService,
	ProvideChannelMonitorV2Probe,
	repository.NewCanvasBillingRepository,
	service.NewCanvasBillingService,
	admin.NewOperationsHandler,
	handler.NewPlaygroundHandler,
	handler.NewExtensionHandlers,
	ProvideMarketingAdmission,
	ProvideKeyRoutingAdmission,
	ProvideSubscriptionIssuance,
	ProvideSiteCustomizationAdmission,
	ProvideCouponService,
	ProvideLotteryService,
	repository.NewCouponTemplateRepository,
	repository.NewUserCouponRepository,
	repository.NewPaymentOrderDiscountRepository,
	repository.NewLotteryActivityRepository,
	repository.NewLotteryPrizeRepository,
	repository.NewLotteryUserStateRepository,
	repository.NewLotteryChanceLogRepository,
	repository.NewLotteryDrawRecordRepository,
	repository.NewLotteryConsumeProgressRepository,
	ProvideRechargeCampaigns,
	ProvideMarketingHandler,
	ProvideWechatHandler,
	repository.NewWechatBindingRepository,
)

func ProvideRechargeCampaigns(client *ent.Client, affiliate *service.AffiliateService) *rechargecampaigns.Handler {
	catalog := rechargecampaigns.NewService(rechargecampaigns.NewSQLRepository(client), func(ctx context.Context) bool {
		return affiliate != nil && affiliate.IsEnabled(ctx)
	})
	return rechargecampaigns.NewHandler(catalog)
}

func ProvideMarketingHandler(coupons *service.CouponService, lottery *service.LotteryService, bindings wechat.BindingRepository) *marketing.Handler[service.RedeemCode] {
	var couponPort marketing.CouponHTTPService
	if coupons != nil {
		couponPort = coupons
	}
	var lotteryPort marketing.LotteryHTTPService[service.RedeemCode]
	if lottery != nil {
		lotteryPort = lottery
	}
	h := marketing.NewHandler[service.RedeemCode](couponPort, lotteryPort, func(c *gin.Context) (int64, bool) {
		subject, ok := middleware.GetAuthSubjectFromContext(c)
		return subject.UserID, ok
	})
	if bindings != nil {
		// WeChat-OA-only draws trust only bindings created from a signed OAuth ticket.
		h.SetWechatOpenIDResolver(func(ctx context.Context, userID int64) (string, error) {
			b, err := bindings.GetByUserID(ctx, userID)
			if err != nil || b == nil {
				return "", err
			}
			return b.OpenID, nil
		})
	}
	return h
}

// ProvideWechatHandler wires the WeChat Official Account lottery integration.
// Credentials come from WECHAT_OA_APPID / WECHAT_OA_APPSECRET environment
// variables; the handler degrades gracefully when they are absent.
func ProvideWechatHandler(db *sql.DB, bindings wechat.BindingRepository, lottery *service.LotteryService) *wechat.Handler {
	var records wechat.LotteryRecordReader
	if lottery != nil {
		records = lottery
	}
	return wechat.NewHandler(
		wechat.NewService(wechat.LoadConfigFromEnv()),
		bindings,
		records,
		func(c *gin.Context) (int64, bool) {
			subject, ok := middleware.GetAuthSubjectFromContext(c)
			return subject.UserID, ok
		},
	)
}
