package requesttrace

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/customize"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

type testCipher struct{}

func (testCipher) Encrypt(value string) (string, error) {
	return base64.StdEncoding.EncodeToString([]byte(value)), nil
}
func (testCipher) Decrypt(value string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(value)
	return string(b), err
}

type testFlags struct{ enabled bool }

func (f *testFlags) GetMultiple(context.Context, []string) (map[string]string, error) {
	return map[string]string{customize.Key(ID): fmt.Sprint(f.enabled)}, nil
}
func (*testFlags) Set(context.Context, string, string) error { return nil }

type transport func(*http.Request) (*http.Response, error)

func (fn transport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }
func reply(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func testStore(t *testing.T) *Store {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	ddl, err := os.ReadFile("../../migrations/sql/request-trace/202612140001_request_trace.sql")
	require.NoError(t, err)
	_, err = db.Exec(`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT, updated_at TIMESTAMP);
		CREATE TABLE usage_logs (id INTEGER PRIMARY KEY, user_id INTEGER, created_at TIMESTAMP,
		request_id TEXT, upstream_request_id TEXT, model TEXT DEFAULT 'internal', requested_model TEXT DEFAULT 'public',
		stream BOOLEAN DEFAULT true, input_tokens INTEGER DEFAULT 12, output_tokens INTEGER DEFAULT 23,
		cache_creation_tokens INTEGER DEFAULT 0, cache_read_tokens INTEGER DEFAULT 45);` +
		strings.ReplaceAll(string(ddl), "TIMESTAMPTZ", "TIMESTAMP"))
	require.NoError(t, err)
	return &Store{DB: db, Cipher: testCipher{}}
}

const requestA = "12345678-1234-4567-8901-0123456789ab"
const requestB = "12345678-1234-4567-8901-0123456789ac"

func addUsage(t *testing.T, store *Store, id, uid int, local, upstream string) {
	t.Helper()
	_, err := store.DB.Exec(`INSERT INTO usage_logs (id,user_id,created_at,request_id,upstream_request_id) VALUES ($1,$2,$3,$4,$5)`,
		id, uid, time.Now().UTC(), local, upstream)
	require.NoError(t, err)
}

func TestSyncUsesServerIDAndIsolatesUsers(t *testing.T) {
	ctx := context.Background()
	s := testStore(t)
	addUsage(t, s, 1, 7, "client:local-a", requestA)
	addUsage(t, s, 2, 8, "client:local-b", "client:"+requestB)
	addUsage(t, s, 3, 7, "client:"+requestB, "")
	flags := &testFlags{enabled: true}
	r := &Runtime{Store: s, manager: customize.NewManager(flags)}
	const snapshotAt = "2026-12-14T15:13:17.030966244Z"
	calls := 0
	r.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https://tntapi.com", req.URL.Scheme+"://"+req.URL.Host)
		if req.URL.Path == "/api/v1/auth/refresh" {
			require.Equal(t, "POST", req.Method)
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			require.JSONEq(t, `{"refresh_token":"test-original"}`, string(body))
			return reply(200, `{"code":0,"data":{"access_token":"test-access","refresh_token":"test-rotated","expires_in":3600}}`)
		}
		require.Equal(t, "GET", req.Method)
		require.Equal(t, "Bearer test-access", req.Header.Get("Authorization"))
		require.Equal(t, "Asia/Shanghai", req.URL.Query().Get("timezone"))
		if req.URL.Path == "/api/v1/claude-pool/pool" {
			return reply(200, `{"code":0,"data":{"nodes":[{"name":"private-1","alias":"node-1","status":"normal","schedulable":true,"sevenDay":{"percent":7.42,"resetAt":"2026-12-21T10:00:00Z"}},{"name":"private-2","alias":"node-2","status":"banned"}]}}`)
		}
		require.Equal(t, "/api/v1/claude-pool/usage", req.URL.Path)
		if req.URL.Query().Get("page") == "1" {
			return reply(200, fmt.Sprintf(`{"code":0,"data":{"items":[{"node":"node-1","account_name":"private-1","request":"client:%s","created":"%s","state":"candidate","channel":"private-channel"}],"has_more":true,"as_of":"%s"}}`, requestA, time.Now().UTC().Format(time.RFC3339Nano), snapshotAt))
		}
		require.Equal(t, "2", req.URL.Query().Get("page"))
		require.Equal(t, snapshotAt, req.URL.Query().Get("as_of"))
		return reply(200, fmt.Sprintf(`{"code":0,"data":{"items":[{"node":"node-2","account_name":"private-2","request":"client:%s","state":"confirmed"}],"has_more":false}}`, requestB))
	})}
	h := &Handler{Runtime: r}
	engine := gin.New()
	h.RegisterUser(engine.Group("/api/v1", func(c *gin.Context) {
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 7})
	}), r.manager)
	h.RegisterAdmin(engine.Group("/api/v1/admin"), r.manager)
	call := func(method, path, body string, status int) string {
		t.Helper()
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body)))
		require.Equal(t, status, w.Code, w.Body.String())
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		for _, private := range []string{"test-access", "test-original", "test-rotated", "tntapi", "private-channel", "node-1", "node-2"} {
			require.NotContains(t, w.Body.String(), private)
		}
		return w.Body.String()
	}
	call("PUT", "admin/request-trace/config", `{"refresh_token":"test-original"}`, 200)
	call("GET", "request-trace/accounts", "", 403)
	call("GET", "request-trace/records", "", 403)
	const lookup = "request-trace/linked-usage-ids"
	const pageIDs = `{"usage_ids":[2,1,3,1]}`
	call("POST", lookup, pageIDs, 403)
	require.Contains(t, call("POST", "admin/request-trace/sync", "", 200), `"linked":2`)
	require.Equal(t, 4, calls)
	require.ErrorIs(t, r.sync(ctx, false), errBusy)
	call("PUT", "admin/request-trace/config", `{"visible":true}`, 200)
	require.Contains(t, call("GET", "request-trace/access", "", 200), `"allowed":true`)
	require.Contains(t, call("POST", lookup+"?user_id=8", pageIDs, 200), `"usage_ids":[1]`)
	require.Contains(t, call("POST", "admin/"+lookup, pageIDs, 200), `"usage_ids":[1,2]`)
	require.Contains(t, call("POST", lookup, `{"usage_ids":[2,3]}`, 200), `"usage_ids":[]`)
	call("POST", lookup, `{"usage_ids":[]}`, 400)
	call("POST", lookup, `{"usage_ids":[1,0]}`, 400)
	call("POST", lookup, `{"usage_ids":[`+strings.Repeat("1,", 1000)+`1]}`, 400)
	ov, err := s.overview(ctx, 7)
	require.NoError(t, err)
	require.Len(t, ov.Accounts, 1)
	require.Empty(t, ov.Accounts[0].Name)
	require.Equal(t, 7.42, *ov.Accounts[0].SevenDay.Percent)
	wire := call("GET", "request-trace/records?user_id=8", "", 200)
	for _, want := range []string{"client:local-a", "public", ov.Accounts[0].Code, `"state":"candidate"`, `"input":12`} {
		require.Contains(t, wire, want)
	}
	for _, private := range []string{"private-", "client:local-b", "user_id", "internal", requestA, requestB} {
		require.NotContains(t, wire, private)
	}
	require.Contains(t, call("GET", "request-trace/records?request_id=local-a", "", 200), ov.Accounts[0].Code)
	require.Contains(t, call("GET", "request-trace/records?usage_id=2", "", 200), `"items":[]`)
	require.Contains(t, call("GET", "request-trace/records?usage_id=3", "", 200), `"state":"unlinked"`)
	require.Contains(t, call("GET", "admin/request-trace/records", "", 200), "private-2")
	call("PUT", "admin/request-trace/config", `{"visible":true,"show_all_accounts":true}`, 200)
	accounts := call("GET", "request-trace/accounts", "", 200)
	require.Contains(t, accounts, "banned")
	require.NotContains(t, accounts, "private-")
	require.Contains(t, call("GET", "request-trace/records?request_id=local-b", "", 200), `"items":[]`)
	var sealed string
	require.NoError(t, s.DB.QueryRow(`SELECT credential FROM request_trace_settings`).Scan(&sealed))
	plain, err := s.Cipher.Decrypt(sealed)
	require.NoError(t, err)
	require.Contains(t, plain, "test-rotated")
	require.NotContains(t, sealed, "test-rotated")
	flags.enabled = false
	require.Error(t, r.sync(ctx, true))
	require.Equal(t, 4, calls)
	flags.enabled = true
	call("PUT", "admin/request-trace/config", `{"clear_token":true}`, 200)
	call("GET", "request-trace/records", "", 403)
}

func TestAmbiguousRequestIDsDoNotLink(t *testing.T) {
	s := testStore(t)
	addUsage(t, s, 1, 7, "local-a", requestA)
	addUsage(t, s, 2, 8, "local-b", "client:"+requestA)
	addUsage(t, s, 3, 7, "local-c", requestB)
	links, err := s.match(context.Background(), "key", []usageItem{{Request: requestA, Node: "one"}, {Request: requestB, Node: "two"}, {Request: requestB, Node: "three"}})
	require.NoError(t, err)
	require.Empty(t, links)
}

func TestUnauthorizedRetriesOnceAndDoesNotExposeResponse(t *testing.T) {
	var saved credentials
	var calls int
	s := source{tokens: credentials{Access: "expired", Refresh: "original"}, persist: func(pair credentials) error { saved = pair; return nil }}
	s.client = &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method == "POST" {
			return reply(200, `{"code":0,"data":{"access_token":"next","refresh_token":"rotated"}}`)
		}
		if calls == 3 {
			require.Equal(t, "Bearer next", req.Header.Get("Authorization"))
			require.Equal(t, "rotated", saved.Refresh)
		}
		return reply(401, `{"message":"private upstream error"}`)
	})}
	_, err := s.accounts(context.Background())
	require.ErrorIs(t, err, errAuth)
	require.Equal(t, 3, calls)
}

func TestSnapshotSurvivesPartialFailureAndOldLeaseCannotPublish(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	require.NoError(t, s.saveConfig(ctx, configInput{RefreshToken: "test"}))
	now := time.Now().UTC()
	first, err := s.claim(ctx, now, true)
	require.NoError(t, err)
	_, err = s.claim(ctx, now, true)
	require.ErrorIs(t, err, errBusy)
	second, err := s.claim(ctx, now.Add(2*time.Minute), true)
	require.NoError(t, err)
	require.ErrorIs(t, s.savePair(first.revision, credentials{Refresh: "stale"}), errCredential)
	require.ErrorIs(t, s.publish(ctx, first, now), errBusy)
	snap, err := json.Marshal([]account{{Code: "abc"}})
	require.NoError(t, err)
	second.accounts = string(snap)
	second.accountsAt = &now
	require.NoError(t, s.publish(ctx, second, now))
	third, err := s.claim(ctx, now.Add(3*time.Minute), true)
	require.NoError(t, err)
	third.accountsErr = errFetch
	third.usageAt = &now
	require.NoError(t, s.publish(ctx, third, now))
	ov, err := s.overview(ctx, 0)
	require.NoError(t, err)
	require.Len(t, ov.Accounts, 1)
	require.Equal(t, "abc", ov.Accounts[0].Code)
	require.NotNil(t, ov.UsageAt)
}
