// Package requesttrace relates local usage to account snapshots. Only this
// adapter knows the remote wire format. Browser requests use local IDs.
package requesttrace

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const sourceURL = "https://tntapi.com/api/v1"

var (
	errAuth       = errors.New("授权已失效，请更新刷新令牌")
	errFormat     = errors.New("返回的数据格式不匹配")
	errFetch      = errors.New("数据服务暂时不可用")
	errCredential = errors.New("凭证读写失败，请检查服务端加密密钥")
)

type credentials struct {
	Refresh string    `json:"refresh_token"`
	Access  string    `json:"access_token"`
	Expires time.Time `json:"expires"`
}

type source struct {
	client  *http.Client
	tokens  credentials
	persist func(credentials) error
}

type sourceAccount struct {
	Alias               string    `json:"alias"`
	Name                string    `json:"name"`
	Status              string    `json:"status"`
	Plan                string    `json:"plan"`
	Schedulable         bool      `json:"schedulable"`
	BannedToday         bool      `json:"bannedToday"`
	VerificationPending bool      `json:"verificationPending"`
	CreatedAt           time.Time `json:"createdAt"`
	SampledAt           time.Time `json:"sampledAt"`
	FiveHour            *window   `json:"fiveHour"`
	SevenDay            *window   `json:"sevenDay"`
	Fable               *window   `json:"fable"`
}

type window struct {
	Percent *float64   `json:"percent"`
	ResetAt *time.Time `json:"resetAt"`
}

type snapshot struct {
	Updated time.Time       `json:"updated"`
	Nodes   []sourceAccount `json:"nodes"`
}

type usageItem struct {
	Request string    `json:"request"`
	Created time.Time `json:"created"`
	State   string    `json:"state"`
	Node    string    `json:"node"`
	Name    string    `json:"account_name"`
}

type usagePage struct {
	Items   []usageItem `json:"items"`
	HasMore bool        `json:"has_more"`
	AsOf    string      `json:"as_of"`
}

// Keep credentials on the fixed TLS origin. Error pages, URLs and remote
// messages must never enter API responses or persisted diagnostics.
func (s *source) call(ctx context.Context, path string, body []byte, out any) error {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, sourceURL+path, bytes.NewReader(body))
	if err != nil {
		return errFetch
	}
	req.Header.Set("Accept", "application/json")
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/json")
	} else {
		req.Header.Set("Authorization", "Bearer "+s.tokens.Access)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return errFetch
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return errAuth
	case http.StatusOK:
	default:
		return errors.New("数据服务返回 HTTP " + strconv.Itoa(resp.StatusCode))
	}
	const maxBody = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return errFetch
	}
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil {
		return errFormat
	}
	if *envelope.Code == http.StatusUnauthorized {
		return errAuth
	}
	if *envelope.Code != 0 || json.Unmarshal(envelope.Data, out) != nil {
		return errFormat
	}
	return nil
}

func (s *source) refresh(ctx context.Context) error {
	body, _ := json.Marshal(map[string]string{"refresh_token": s.tokens.Refresh})
	var pair struct {
		Access    string `json:"access_token"`
		Refresh   string `json:"refresh_token"`
		ExpiresIn int64  `json:"expires_in"`
	}
	if err := s.call(ctx, "/auth/refresh", body, &pair); err != nil {
		return err
	}
	if strings.TrimSpace(pair.Access) == "" {
		return errFormat
	}
	if pair.Refresh == "" {
		pair.Refresh = s.tokens.Refresh
	}
	if pair.ExpiresIn <= 0 {
		pair.ExpiresIn = 900
	}
	next := credentials{Access: pair.Access, Refresh: pair.Refresh, Expires: time.Now().Add(time.Duration(pair.ExpiresIn) * time.Second)}
	// Refresh tokens may rotate on every exchange. Commit the new pair even
	// if the next data request fails or the admin closes the page.
	if err := s.persist(next); err != nil {
		return errCredential
	}
	s.tokens = next
	return nil
}

func (s *source) get(ctx context.Context, path string, out any) error {
	if err := s.call(ctx, path, nil, out); err != errAuth {
		return err
	}
	if err := s.refresh(ctx); err != nil {
		return err
	}
	return s.call(ctx, path, nil, out)
}

func (s *source) accounts(ctx context.Context) (snapshot, error) {
	var data snapshot
	err := s.get(ctx, "/claude-pool/pool?timezone=Asia%2FShanghai", &data)
	if err == nil && data.Nodes == nil {
		err = errFormat
	}
	return data, err
}

func (s *source) usage(ctx context.Context, page int, asOf string) (usagePage, error) {
	params := url.Values{"timezone": {"Asia/Shanghai"}, "page": {strconv.Itoa(page)}, "as_of": {asOf}}
	var data usagePage
	err := s.get(ctx, "/claude-pool/usage?"+params.Encode(), &data)
	if err == nil && (data.Items == nil || (data.HasMore && len(data.Items) == 0)) {
		err = errFormat
	}
	return data, err
}
