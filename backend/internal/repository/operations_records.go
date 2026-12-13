package repository

import (
	"context"
	"encoding/json"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const operationsUsageRecordsQuery = `WITH filtered AS NOT MATERIALIZED (
 SELECT ul.id, ul.created_at, COALESCE(ul.request_id,'') AS request_id,
 ul.user_id, ul.account_id, ul.model, ul.actual_cost AS consumption,
 ` + operationsUsageCost + ` AS cost, ul.duration_ms
 FROM usage_logs ul
 WHERE ul.created_at >= $1 AND ul.created_at < $2
 AND ($3::bigint = 0 OR ul.account_id = $3) AND ($4::bigint = 0 OR ul.user_id = $4)
 AND ($5::text IS NULL OR ul.model = $5)
), page AS (
 SELECT * FROM filtered ORDER BY created_at DESC, id DESC LIMIT $6 OFFSET $7
), records AS (
 SELECT page.*, COALESCE(users.email,'') AS email, COALESCE(accounts.name,'') AS account_name
 FROM page LEFT JOIN users ON users.id = page.user_id LEFT JOIN accounts ON accounts.id = page.account_id
)`

const operationsOrderRecordsQuery = `WITH filtered AS NOT MATERIALIZED (
 SELECT id, user_id, out_trade_no, order_type, payment_type, ` + operationsOrderCurrency + ` AS currency,
 pay_amount, amount, status, created_at, paid_at
 ` + operationsPaidOrders + ` AND ($3::text = '' OR ` + operationsOrderCurrency + ` = $3)
), records AS (
 SELECT * FROM filtered ORDER BY created_at DESC, id DESC LIMIT $7 OFFSET $8
)`

const operationsRecordsResult = ` SELECT (SELECT COUNT(*) FROM filtered),
 COALESCE(json_agg(records ORDER BY created_at DESC, id DESC),'[]'::json) FROM records`

func operationsRecords[Record any](ctx context.Context, database sqlQueryer, query string, args ...any) ([]Record, int64, error) {
	var total int64
	var payload []byte
	if err := scanSingleRow(ctx, database, query+operationsRecordsResult, args, &total, &payload); err != nil {
		return nil, 0, err
	}
	var records []Record
	if err := json.Unmarshal(payload, &records); err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

func (repo *operationsRepository) ListOperationsUsage(ctx context.Context, filter service.OperationsUsageFilter) ([]service.OperationsUsageRecord, int64, error) {
	return operationsRecords[service.OperationsUsageRecord](ctx, repo.sql, operationsUsageRecordsQuery,
		filter.Start, filter.End, filter.AccountID, filter.UserID, filter.Model, filter.Pagination.Limit(), filter.Pagination.Offset())
}

func (repo *operationsRepository) ListOperationsOrders(ctx context.Context, filter service.OperationsOrderFilter) ([]service.OperationsOrderRecord, int64, error) {
	return operationsRecords[service.OperationsOrderRecord](ctx, repo.sql, operationsOrderRecordsQuery,
		filter.Start, filter.End, filter.Currency, service.OrderStatusPaid, service.OrderStatusRecharging, service.OrderStatusCompleted,
		filter.Pagination.Limit(), filter.Pagination.Offset())
}
