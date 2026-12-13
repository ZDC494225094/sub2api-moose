//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestOperationsRecordsReconcileWithReport(test *testing.T) {
	ctx := context.Background()
	transaction := testTx(test)
	_, err := transaction.ExecContext(ctx, `
 CREATE TEMP TABLE users (id bigint, email text, username text, balance numeric, frozen_balance numeric, deleted_at timestamptz);
 CREATE TEMP TABLE accounts (id bigint, name text, upstream_group text);
 CREATE TEMP TABLE groups (id bigint, deleted_at timestamptz, daily_limit_usd numeric, weekly_limit_usd numeric, monthly_limit_usd numeric);
 CREATE TEMP TABLE user_subscriptions (user_id bigint, group_id bigint, status text, starts_at timestamptz, expires_at timestamptz, deleted_at timestamptz,
   daily_window_start timestamptz, weekly_window_start timestamptz, monthly_window_start timestamptz, daily_usage_usd numeric, weekly_usage_usd numeric, monthly_usage_usd numeric);
 CREATE TEMP TABLE usage_logs (id bigint, user_id bigint, account_id bigint, request_id text, created_at timestamptz, duration_ms int,
   model text, requested_model text, actual_cost numeric, total_cost numeric, account_stats_cost numeric, account_rate_multiplier numeric,
   input_tokens int DEFAULT 0, output_tokens int DEFAULT 0, cache_read_tokens int DEFAULT 0, cache_creation_tokens int DEFAULT 0,
   image_input_tokens int DEFAULT 0, image_output_tokens int DEFAULT 0, image_count int DEFAULT 0, video_count int DEFAULT 0);
 CREATE TEMP TABLE payment_orders (id bigint, user_id bigint, status text, order_type text, created_at timestamptz, pay_amount numeric,
   amount numeric, provider_snapshot jsonb, paid_at timestamptz, payment_type text, out_trade_no text);
 INSERT INTO users VALUES (1,'one@example.test','one',9,2,NULL),(2,'two@example.test','two',3,0,NULL),(3,'three@example.test','three',0,0,NULL);
 INSERT INTO accounts VALUES (11,'Account A','Vendor'),(12,'Account B',NULL);
 INSERT INTO usage_logs (id,user_id,account_id,created_at,model,requested_model,actual_cost,total_cost,account_stats_cost,account_rate_multiplier,image_output_tokens) VALUES
 (1,1,11,'2026-09-01 00:00+08','billed','original',2,3,NULL,2,0),
 (2,1,11,'2026-09-01 00:00+08','billed','another',0,5,0,3,0),
 (3,3,12,'2026-09-01 23:59+08','original','billed',0,0,0,NULL,5),
 (4,2,12,'2026-09-02 00:00+08','billed','billed',99,99,NULL,NULL,0),
 (5,2,12,'2025-01-01 01:00+08','billed','billed',2,1,NULL,NULL,0),
 (6,2,12,'2026-08-28 01:00+08','billed','billed',0,0,0,NULL,0);
 INSERT INTO payment_orders (id,user_id,status,order_type,created_at,pay_amount,amount,provider_snapshot,paid_at) VALUES
 (1,1,'COMPLETED','balance','2026-09-01 00:00+08',70,100,NULL,'2026-09-01 00:01+08'),
 (2,1,'PAID','balance','2026-09-01 00:00+08',5,6,'{"currency":" usd "}','2026-09-01 17:00+08'),
 (3,1,'RECHARGING','subscription','2026-09-01 00:00+08',7,8,'{"currency":"USD"}','2026-09-01 18:00+08'),
 (4,1,'REFUNDED','balance','2026-09-01 00:00+08',999,999,NULL,'2026-09-01 18:00+08'),
 (5,1,'COMPLETED','other','2026-09-01 00:00+08',999,999,NULL,'2026-09-01 18:00+08'),
 (6,1,'COMPLETED','balance','2026-09-02 00:00+08',999,999,NULL,'2026-09-02 00:00+08');`)
	require.NoError(test, err)
	location, err := time.LoadLocation("Asia/Shanghai")
	require.NoError(test, err)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, location)
	end := start.AddDate(0, 0, 1)
	svc := service.NewOperationsService(&operationsRepository{sql: transaction})
	report, err := svc.GetOperationsFinance(ctx, start, end)
	require.NoError(test, err)
	require.Equal(test, 12.0, report.CurrentBalance)
	require.Equal(test, 2.0, report.Inventory.FrozenBalance)
	require.Equal(test, int64(3), report.Summary.Requests)
	require.Equal(test, -4.0, report.Summary.Profit)
	require.Equal(test, int64(4), report.Summary.TotalOrders)
	require.Equal(test, int64(3), report.Summary.PaidOrders)
	require.Len(test, report.Payments, 2)
	require.Equal(test, 6.0, report.Payments[1].PendingCredit)
	paidTotal := report.Payments[1].RechargePaid + report.Payments[1].SubscriptionPaid
	require.Equal(test, 12.0, paidTotal)
	page := service.OperationsRecordPage{Start: start, End: end, Pagination: pagination.DefaultPagination()}
	counts := map[string]int64{}
	for _, row := range report.Rows {
		counts[row.Dimension] += row.Requests
		if row.Dimension != "model" {
			continue
		}
		items, total, err := svc.ListOperationsUsage(ctx, service.OperationsUsageFilter{OperationsRecordPage: page, Model: &row.Key})
		require.NoError(test, err)
		require.Equal(test, row.Requests, total)
		var cost float64
		for _, item := range items {
			require.Equal(test, row.Key, item.Model)
			cost += item.Cost
		}
		require.Equal(test, row.Cost, cost)
	}
	require.Equal(test, map[string]int64{"day": 3, "account": 3, "model": 3, "upstream": 3}, counts)
	usage, total, err := svc.ListOperationsUsage(ctx, service.OperationsUsageFilter{OperationsRecordPage: page, AccountID: 11, UserID: 1})
	require.NoError(test, err)
	require.Equal(test, int64(2), total)
	require.Len(test, usage, 2)
	require.Equal(test, 0.0, usage[0].Cost)
	require.Equal(test, 6.0, usage[1].Cost)
	orders, total, err := svc.ListOperationsOrders(ctx, service.OperationsOrderFilter{OperationsRecordPage: page})
	require.NoError(test, err)
	require.Equal(test, report.Summary.PaidOrders, total)
	require.Len(test, orders, 3)
	require.Equal(test, "CNY", orders[2].Currency)
	require.Equal(test, report.Summary.Recharge, orders[2].Amount)
	page.Pagination.PageSize = 1
	for index, expectedID := range []int64{3, 2, 0} {
		page.Pagination.Page = index + 1
		orders, total, err := svc.ListOperationsOrders(ctx, service.OperationsOrderFilter{OperationsRecordPage: page, Currency: "USD"})
		require.NoError(test, err)
		require.Equal(test, int64(2), total)
		if expectedID == 0 {
			require.Empty(test, orders)
			continue
		}
		require.Len(test, orders, 1)
		require.Equal(test, expectedID, orders[0].ID)
		paidTotal -= orders[0].PayAmount
	}
	require.Zero(test, paidTotal)
	customers, err := svc.GetOperationsCustomers(ctx, service.OperationsCustomerFilter{Start: start, End: end, Segment: "all", ChurnDays: 7, Page: 1, PageSize: 20})
	require.NoError(test, err)
	require.Equal(test, int64(2), customers.Summary.Active)
	require.Len(test, customers.Items, 3)
	require.Equal(test, int64(3), customers.Items[0].PeriodOrders)
	require.NotNil(test, customers.Items[1].LastUsedAt)
	require.True(test, customers.Items[1].LastUsedAt.Equal(time.Date(2025, 1, 1, 1, 0, 0, 0, location)))
}
