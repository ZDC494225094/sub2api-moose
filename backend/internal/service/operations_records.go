package service

import (
	"context"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

type OperationsRecordPage struct {
	Start, End time.Time
	Pagination pagination.PaginationParams
}

type OperationsUsageFilter struct {
	OperationsRecordPage
	AccountID, UserID int64
	Model             *string
}

type OperationsUsageRecord struct {
	ID          int64     `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	RequestID   string    `json:"request_id"`
	UserID      int64     `json:"user_id"`
	Email       string    `json:"email"`
	AccountID   int64     `json:"account_id"`
	AccountName string    `json:"account_name"`
	Model       string    `json:"model"`
	Consumption float64   `json:"consumption"`
	Cost        float64   `json:"cost"`
	DurationMS  *int64    `json:"duration_ms"`
}

type OperationsOrderFilter struct {
	OperationsRecordPage
	Currency string
}

type OperationsOrderRecord struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	OutTradeNo  string     `json:"out_trade_no"`
	OrderType   string     `json:"order_type"`
	PaymentType string     `json:"payment_type"`
	Currency    string     `json:"currency"`
	PayAmount   float64    `json:"pay_amount"`
	Amount      float64    `json:"amount"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	PaidAt      *time.Time `json:"paid_at"`
}

func (svc *OperationsService) ListOperationsUsage(ctx context.Context, filter OperationsUsageFilter) ([]OperationsUsageRecord, int64, error) {
	if svc.repository == nil {
		return nil, 0, ErrOperationsFunnelUnsupported
	}
	return svc.repository.ListOperationsUsage(ctx, filter)
}

func (svc *OperationsService) ListOperationsOrders(ctx context.Context, filter OperationsOrderFilter) ([]OperationsOrderRecord, int64, error) {
	if svc.repository == nil {
		return nil, 0, ErrOperationsFunnelUnsupported
	}
	return svc.repository.ListOperationsOrders(ctx, filter)
}
