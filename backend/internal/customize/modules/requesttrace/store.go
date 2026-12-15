package requesttrace

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

type Encryptor interface {
	Encrypt(string) (string, error)
	Decrypt(string) (string, error)
}

type Store struct {
	DB     *sql.DB
	Cipher Encryptor
}

type config struct {
	Visible         bool       `json:"visible"`
	ShowAllAccounts bool       `json:"show_all_accounts"`
	Configured      bool       `json:"configured"`
	AccountsAt      *time.Time `json:"accounts_at"`
	UsageAt         *time.Time `json:"usage_at"`
	AccountsError   string     `json:"accounts_error"`
	UsageError      string     `json:"usage_error"`
	Syncing         bool       `json:"syncing"`
	NextPage        int        `json:"next_page"`
	Linked          int        `json:"linked"`
}

type configInput struct {
	Visible         bool   `json:"visible"`
	ShowAllAccounts bool   `json:"show_all_accounts"`
	RefreshToken    string `json:"refresh_token"`
	ClearToken      bool   `json:"clear_token"`
}

type cursor struct {
	AsOf   string    `json:"as_of"`
	Page   int       `json:"page"`
	Since  time.Time `json:"since"`
	Linked int       `json:"linked"`
}

func (s *Store) config(ctx context.Context) (config, error) {
	var cfg config
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT visible, show_all_accounts, credential <> '', accounts_at, usage_at,
		accounts_error, usage_error, COALESCE(lease_until > CURRENT_TIMESTAMP, false), cursor_json
		FROM request_trace_settings WHERE id=1`).Scan(&cfg.Visible, &cfg.ShowAllAccounts, &cfg.Configured,
		&cfg.AccountsAt, &cfg.UsageAt, &cfg.AccountsError, &cfg.UsageError, &cfg.Syncing, &raw)
	if err != nil {
		return cfg, err
	}
	var pos cursor
	err = json.Unmarshal([]byte(raw), &pos)
	cfg.NextPage, cfg.Linked = pos.Page, pos.Linked
	return cfg, err
}

func (s *Store) seal(pair credentials) (string, error) {
	if s.Cipher == nil {
		return "", errCredential
	}
	data, err := json.Marshal(pair)
	if err != nil {
		return "", errCredential
	}
	return s.Cipher.Encrypt(string(data))
}

var errBusy = errors.New("正在同步，请稍后重试")

func (s *Store) saveConfig(ctx context.Context, in configInput) error {
	if in.RefreshToken == "" && !in.ClearToken {
		_, err := s.DB.ExecContext(ctx, `UPDATE request_trace_settings SET visible=$1, show_all_accounts=$2 WHERE id=1`, in.Visible, in.ShowAllAccounts)
		return err
	}
	var encrypted string
	if !in.ClearToken {
		var err error
		encrypted, err = s.seal(credentials{Refresh: in.RefreshToken})
		if err != nil {
			return errCredential
		}
	}
	// Stable per-installation account codes, independent of token rotation.
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	result, err := s.DB.ExecContext(ctx, `UPDATE request_trace_settings SET visible=$1, show_all_accounts=$2,
		credential=$3, code_key=CASE WHEN code_key='' THEN $4 ELSE code_key END, revision=revision+1,
		accounts='[]', accounts_at=NULL, usage_at=NULL, cursor_json='{}', last_attempt=NULL,
		accounts_error='', usage_error='', lease_until=NULL
		WHERE id=1 AND (lease_until IS NULL OR lease_until <= CURRENT_TIMESTAMP)`,
		in.Visible && !in.ClearToken, in.ShowAllAccounts, encrypted, hex.EncodeToString(key))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errBusy
	}
	return nil
}

func accountCode(key, alias string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(alias))
	return strings.ToUpper(hex.EncodeToString(mac.Sum(nil)[:6]))
}

// Account fields are explicitly projected. The original alias is used only
// while deriving the local code. Name is only present on admin responses.
type account struct {
	Code                string    `json:"code"`
	Name                string    `json:"name,omitempty"`
	Status              string    `json:"status"`
	Plan                string    `json:"plan"`
	Schedulable         bool      `json:"schedulable"`
	BannedToday         bool      `json:"banned_today"`
	VerificationPending bool      `json:"verification_pending"`
	CreatedAt           time.Time `json:"created_at"`
	SampledAt           time.Time `json:"sampled_at"`
	FiveHour            *window   `json:"five_hour,omitempty"`
	SevenDay            *window   `json:"seven_day,omitempty"`
	Fable               *window   `json:"fable,omitempty"`
}

func projectAccounts(key string, snap snapshot) ([]account, error) {
	accounts := make([]account, 0, len(snap.Nodes))
	seen := make(map[string]bool)
	for _, n := range snap.Nodes {
		code := accountCode(key, n.Alias)
		if n.Alias == "" || seen[code] {
			return nil, errFormat
		}
		seen[code] = true
		switch n.Status {
		case "normal", "limited", "banned":
		default:
			n.Status = "unknown"
		}
		accounts = append(accounts, account{
			Code: code, Name: n.Name, Status: n.Status, Plan: n.Plan, Schedulable: n.Schedulable,
			BannedToday: n.BannedToday, VerificationPending: n.VerificationPending,
			CreatedAt: n.CreatedAt, SampledAt: n.SampledAt,
			FiveHour: n.FiveHour, SevenDay: n.SevenDay, Fable: n.Fable,
		})
	}
	return accounts, nil
}

type link struct {
	UsageID   int64
	UserID    int64
	CreatedAt time.Time
	Code      string
	Name      string
	State     string
}

// X-Client-Request-ID from the upstream response is stored without the
// billing prefix. The gateway's own request_id is a different UUID.
func requestKey(id string) string {
	return strings.TrimPrefix(strings.TrimSpace(id), "client:")
}

func (s *Store) match(ctx context.Context, key string, items []usageItem) ([]link, error) {
	byID := make(map[string]usageItem)
	var args []any
	var placeholders []string
	for _, item := range items {
		id := requestKey(item.Request)
		if len(id) != 36 || uuid.Validate(id) != nil || item.Node == "" || utf8.RuneCountInString(item.Name) > 128 {
			continue
		}
		if previous, exists := byID[id]; exists {
			if previous.Node != item.Node {
				byID[id] = usageItem{} // ambiguous
			}
			continue
		}
		byID[id] = item
		args = append(args, id, "client:"+id)
		placeholders = append(placeholders, fmt.Sprintf("$%d,$%d", len(args)-1, len(args)))
	}
	if len(args) == 0 {
		return nil, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, user_id, created_at, upstream_request_id FROM usage_logs
		WHERE upstream_request_id IN (`+strings.Join(placeholders, ",")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	matches := make(map[string]link)
	for rows.Next() {
		var row link
		var raw string
		if err := rows.Scan(&row.UsageID, &row.UserID, &row.CreatedAt, &raw); err != nil {
			return nil, err
		}
		id := requestKey(raw)
		item := byID[id]
		if _, duplicate := matches[id]; duplicate || item.Node == "" {
			matches[id] = link{}
			continue
		}
		row.Code, row.Name = accountCode(key, item.Node), item.Name
		row.State = "candidate"
		if item.State == "confirmed" {
			row.State = "confirmed"
		}
		matches[id] = row
	}
	links := make([]link, 0, len(matches))
	for _, row := range matches {
		if row.UsageID > 0 {
			links = append(links, row)
		}
	}
	return links, rows.Err()
}
