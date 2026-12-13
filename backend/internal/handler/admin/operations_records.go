package admin

import (
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func operationsRecordPage(ctx *gin.Context) (service.OperationsRecordPage, error) {
	start, end, err := parseOperationsReportingRange(ctx, timezone.Now())
	if err != nil {
		return service.OperationsRecordPage{}, err
	}
	page, size := response.ParsePagination(ctx)
	return service.OperationsRecordPage{
		Start: start, End: end, Pagination: pagination.PaginationParams{Page: page, PageSize: min(size, 100)},
	}, nil
}

func operationsRecordID(ctx *gin.Context, key string) (int64, error) {
	raw, exists := ctx.GetQuery(key)
	if !exists {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		return 0, fmt.Errorf("invalid %s", key)
	}
	return id, nil
}

func (handler *OperationsHandler) ListOperationsUsage(ctx *gin.Context) {
	page, err := operationsRecordPage(ctx)
	if err != nil {
		response.BadRequest(ctx, err.Error())
		return
	}
	filter := service.OperationsUsageFilter{OperationsRecordPage: page}
	if filter.AccountID, err = operationsRecordID(ctx, "account_id"); err != nil {
		response.BadRequest(ctx, err.Error())
		return
	}
	if filter.UserID, err = operationsRecordID(ctx, "user_id"); err != nil {
		response.BadRequest(ctx, err.Error())
		return
	}
	if model, exists := ctx.GetQuery("model"); exists {
		filter.Model = &model
	}
	items, total, err := handler.operationsService.ListOperationsUsage(ctx.Request.Context(), filter)
	if err != nil {
		slog.Error("operations_usage_failed", "error", err)
		response.InternalError(ctx, "Failed to get operations usage")
		return
	}
	response.Paginated(ctx, items, total, page.Pagination.Page, page.Pagination.PageSize)
}

func (handler *OperationsHandler) ListOperationsOrders(ctx *gin.Context) {
	page, err := operationsRecordPage(ctx)
	if err != nil {
		response.BadRequest(ctx, err.Error())
		return
	}
	filter := service.OperationsOrderFilter{OperationsRecordPage: page}
	if currency := strings.TrimSpace(ctx.Query("currency")); currency != "" {
		filter.Currency, err = payment.NormalizePaymentCurrency(currency)
		if err != nil {
			response.BadRequest(ctx, "invalid currency")
			return
		}
	}
	items, total, err := handler.operationsService.ListOperationsOrders(ctx.Request.Context(), filter)
	if err != nil {
		slog.Error("operations_orders_failed", "error", err)
		response.InternalError(ctx, "Failed to get operations orders")
		return
	}
	response.Paginated(ctx, items, total, page.Pagination.Page, page.Pagination.PageSize)
}
