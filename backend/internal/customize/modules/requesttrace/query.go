package requesttrace

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type overview struct {
	Accounts    []account  `json:"accounts"`
	AccountsAt  *time.Time `json:"accounts_at"`
	UsageAt     *time.Time `json:"usage_at"`
	AllAccounts bool       `json:"all_accounts"`
}

func (s *Store) overview(ctx context.Context, uid int64) (overview, error) {
	var result overview
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT accounts, accounts_at, usage_at, show_all_accounts
		FROM request_trace_settings WHERE id=1 AND ($1=0 OR (visible AND credential<>''))`, uid).
		Scan(&raw, &result.AccountsAt, &result.UsageAt, &result.AllAccounts)
	if err != nil {
		return result, err
	}
	var accounts []account
	if err := json.Unmarshal([]byte(raw), &accounts); err != nil {
		return result, err
	}
	result.AllAccounts = uid == 0 || result.AllAccounts
	allowed := make(map[string]bool)
	if !result.AllAccounts {
		rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT l.code FROM request_trace_links l
			JOIN usage_logs u ON u.id=l.usage_id AND u.user_id=l.user_id WHERE l.user_id=$1 AND l.created_at >= $2`, uid, time.Now().Add(-retention))
		if err != nil {
			return result, err
		}
		defer rows.Close()
		for rows.Next() {
			var code string
			if err := rows.Scan(&code); err != nil {
				return result, err
			}
			allowed[code] = true
		}
		if err := rows.Err(); err != nil {
			return result, err
		}
	}
	result.Accounts = make([]account, 0)
	for _, a := range accounts {
		if !result.AllAccounts && !allowed[a.Code] {
			continue
		}
		if uid != 0 {
			a.Name = ""
		}
		result.Accounts = append(result.Accounts, a)
	}
	return result, nil
}

type record struct {
	ID         int64     `json:"id"`
	RequestID  string    `json:"request_id"`
	CreatedAt  time.Time `json:"created_at"`
	Model      string    `json:"model"`
	Stream     bool      `json:"stream"`
	Input      int       `json:"input"`
	Output     int       `json:"output"`
	CacheWrite int       `json:"cache_write"`
	CacheRead  int       `json:"cache_read"`
	Code       string    `json:"code"`
	Name       string    `json:"name,omitempty"`
	UserID     int64     `json:"user_id,omitempty"`
	State      string    `json:"state"`
}

type filter struct {
	UserID    int64
	UsageID   int64
	RequestID string
	Code      string
	Page      int
}

const pageSize = 20

type records struct {
	Items   []record `json:"items"`
	HasMore bool     `json:"has_more"`
}

// Return only the IDs on this usage page with an account in the trace window.
func (s *Store) linkedUsageIDs(ctx context.Context, uid int64, usageIDs []int64) ([]int64, error) {
	ids := make([]int64, 0)
	if len(usageIDs) == 0 {
		return ids, nil
	}
	args := []any{time.Now().Add(-retention)}
	placeholders := make([]string, len(usageIDs))
	for i, id := range usageIDs {
		args = append(args, id)
		placeholders[i] = fmt.Sprintf("$%d", len(args))
	}
	query := `SELECT l.usage_id FROM request_trace_links l
		JOIN usage_logs u ON u.id=l.usage_id AND u.user_id=l.user_id
		WHERE l.created_at >= $1 AND l.code<>'' AND l.state IN ('candidate','confirmed')
		AND l.usage_id IN (` + strings.Join(placeholders, ",") + `)`
	if uid != 0 {
		args = append(args, uid)
		query += fmt.Sprintf(" AND u.user_id=$%d", len(args))
	}
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY l.usage_id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) records(ctx context.Context, f filter) (records, error) {
	result := records{Items: []record{}}
	// A deep link from usage also shows an unlinked local row. Ordinary
	// browsing only lists attributed requests, ordered by local time.
	join := "JOIN"
	order := "l.created_at DESC, l.usage_id DESC"
	var where []string
	var args []any
	add := func(expr string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(expr, len(args)))
	}
	if f.UsageID > 0 || f.RequestID != "" {
		join, order = "LEFT JOIN", "u.created_at DESC, u.id DESC"
		if f.UsageID > 0 {
			add("u.id=$%d", f.UsageID)
		}
		if f.RequestID != "" {
			id := requestKey(f.RequestID)
			args = append(args, id, "client:"+id)
			where = append(where, fmt.Sprintf("u.request_id IN ($%d, $%d)", len(args)-1, len(args)))
		}
	} else {
		add("l.created_at >= $%d", time.Now().Add(-retention))
	}
	if f.UserID != 0 {
		add("u.user_id=$%d", f.UserID)
	}
	if f.Code != "" {
		add("l.code=$%d", f.Code)
	}
	query := `SELECT u.id, COALESCE(u.request_id,''), u.created_at, COALESCE(NULLIF(u.requested_model,''), u.model),
		u.stream, u.input_tokens, u.output_tokens, u.cache_creation_tokens, u.cache_read_tokens,
		COALESCE(l.code,''), COALESCE(l.state,'unlinked'), COALESCE(l.account_name,''), u.user_id
		FROM usage_logs u ` + join + ` request_trace_links l ON l.usage_id=u.id AND l.user_id=u.user_id
		WHERE ` + strings.Join(where, " AND ") + ` ORDER BY ` + order + fmt.Sprintf(" LIMIT %d OFFSET %d", pageSize+1, (f.Page-1)*pageSize)
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		if len(result.Items) == pageSize {
			result.HasMore = true
			break
		}
		var item record
		if err := rows.Scan(&item.ID, &item.RequestID, &item.CreatedAt, &item.Model, &item.Stream, &item.Input, &item.Output,
			&item.CacheWrite, &item.CacheRead, &item.Code, &item.State, &item.Name, &item.UserID); err != nil {
			return result, err
		}
		if f.UserID != 0 {
			item.Name, item.UserID = "", 0
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
