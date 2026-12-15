package requesttrace

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/customize"
)

const (
	ID           = "request-trace"
	syncInterval = time.Minute
	retention    = 30 * 24 * time.Hour
	pagesPerRun  = 8
)

type Runtime struct {
	Store   *Store
	manager *customize.Manager
	client  *http.Client
	cancel  context.CancelFunc
	done    chan struct{}
}

func Start(store *Store, manager *customize.Manager) *Runtime {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Runtime{
		Store: store, manager: manager, cancel: cancel, done: make(chan struct{}),
		client: &http.Client{
			Timeout:       8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	go func() {
		defer close(r.done)
		ticker := time.NewTicker(syncInterval)
		defer ticker.Stop()
		for {
			_ = r.sync(ctx, false)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return r
}

func (r *Runtime) Stop() {
	r.cancel()
	<-r.done
}

type run struct {
	revision    int64
	key         string
	credential  string
	position    cursor
	accounts    string
	accountsAt  *time.Time
	usageAt     *time.Time
	accountsErr error
	usageErr    error
	links       []link
}

// Claim in one statement across processes. Never keep a transaction open
// during network I/O. A stale owner cannot publish over a newer run.
func (s *Store) claim(ctx context.Context, now time.Time, manual bool) (*run, error) {
	var job run
	var raw string
	err := s.DB.QueryRowContext(ctx, `UPDATE request_trace_settings SET last_attempt=$1, lease_until=$2, revision=revision+1
		WHERE id=1 AND credential<>'' AND (lease_until IS NULL OR lease_until <= $1)
		AND ($3 OR last_attempt IS NULL OR last_attempt <= $4)
		RETURNING revision, code_key, credential, cursor_json`, now, now.Add(time.Minute), manual, now.Add(-syncInterval+time.Second)).
		Scan(&job.revision, &job.key, &job.credential, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errBusy
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(raw), &job.position); err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *Store) savePair(revision int64, pair credentials) error {
	sealed, err := s.seal(pair)
	if err != nil {
		return errCredential
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	result, err := s.DB.ExecContext(ctx, `UPDATE request_trace_settings SET credential=$1 WHERE id=1 AND revision=$2`, sealed, revision)
	if err != nil {
		return errCredential
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errCredential
	}
	return nil
}

func (r *Runtime) sync(parent context.Context, manual bool) error {
	ctx, cancel := context.WithTimeout(parent, 36*time.Second)
	defer cancel()
	enabled, err := r.manager.Enabled(ctx, ID)
	if err != nil || !enabled {
		return customize.Disabled(ID)
	}
	now := time.Now().UTC()
	job, err := r.Store.claim(ctx, now, manual)
	if err != nil {
		return err
	}
	src := &source{client: r.client, persist: func(pair credentials) error {
		return r.Store.savePair(job.revision, pair)
	}}
	if err = r.Store.authorize(ctx, job, src); err != nil {
		job.accountsErr, job.usageErr = err, err
	} else {
		job.accountsErr = job.fetchAccounts(ctx, src, now)
		if job.accountsErr == errCredential || job.accountsErr == errAuth {
			job.usageErr = job.accountsErr
		} else {
			job.usageErr = job.fetchUsage(ctx, src, r.Store, now)
		}
	}
	finish, stop := context.WithTimeout(context.Background(), 6*time.Second)
	defer stop()
	return r.Store.publish(finish, job, now)
}

func (s *Store) authorize(ctx context.Context, job *run, src *source) error {
	if s.Cipher == nil {
		return errCredential
	}
	plain, err := s.Cipher.Decrypt(job.credential)
	if err != nil || json.Unmarshal([]byte(plain), &src.tokens) != nil || src.tokens.Refresh == "" {
		return errCredential
	}
	if src.tokens.Access == "" || time.Now().Add(30*time.Second).After(src.tokens.Expires) {
		return src.refresh(ctx)
	}
	return nil
}

func (job *run) fetchAccounts(ctx context.Context, src *source, now time.Time) error {
	snap, err := src.accounts(ctx)
	if err != nil {
		return err
	}
	accounts, err := projectAccounts(job.key, snap)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(accounts)
	if err != nil {
		return errFormat
	}
	if snap.Updated.IsZero() {
		snap.Updated = now
	}
	job.accounts, job.accountsAt = string(raw), &snap.Updated
	return nil
}

// Each sweep follows one immutable as_of. Cover a day on first connection,
// then overlap two minutes to include delayed local usage writes. Large
// sweeps resume on the next tick, also reading the newest page for freshness.
func (job *run) fetchUsage(ctx context.Context, src *source, store *Store, now time.Time) error {
	pos := job.position
	if pos.Since.IsZero() {
		pos.Since = now.Add(-24 * time.Hour)
	}
	pos.Linked = 0
	current := now.Format(time.RFC3339Nano)
	continuing := pos.Page > 1
	if !continuing {
		pos.Page, pos.AsOf = 1, current
	}
	for i := 0; i < pagesPerRun; i++ {
		page, asOf := pos.Page, pos.AsOf
		fresh := continuing && i == 0
		if fresh {
			page, asOf = 1, current
		}
		data, err := src.usage(ctx, page, asOf)
		if err != nil {
			return err
		}
		if len(data.Items) > 1000 {
			return errFormat
		}
		links, err := store.match(ctx, job.key, data.Items)
		if err != nil {
			return errors.New("读取本站用量失败")
		}
		job.links = append(job.links, links...)
		pos.Linked += len(links)
		job.usageAt = &now
		if fresh {
			continue
		}
		if page == 1 && data.AsOf != "" {
			pos.AsOf = data.AsOf
		}
		anchor, err := time.Parse(time.RFC3339Nano, pos.AsOf)
		if err != nil {
			return errFormat
		}
		if !data.HasMore || data.Items[len(data.Items)-1].Created.Before(pos.Since) {
			job.position = cursor{Since: anchor.Add(-2 * time.Minute), Linked: pos.Linked}
			return nil
		}
		pos.Page++
		job.position = pos
	}
	return nil
}

func diagnostic(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Store) publish(ctx context.Context, job *run, now time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	position, err := json.Marshal(job.position)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `UPDATE request_trace_settings SET lease_until=NULL,
		accounts=COALESCE(NULLIF($1, ''), accounts), accounts_at=COALESCE($2, accounts_at), usage_at=COALESCE($3, usage_at),
		accounts_error=$4, usage_error=$5, cursor_json=$6 WHERE id=1 AND revision=$7`,
		job.accounts, job.accountsAt, job.usageAt, diagnostic(job.accountsErr), diagnostic(job.usageErr), string(position), job.revision)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errBusy
	}
	for _, l := range job.links {
		_, err := tx.ExecContext(ctx, `INSERT INTO request_trace_links (usage_id, user_id, created_at, code, account_name, state)
			VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (usage_id) DO UPDATE SET state=excluded.state
			WHERE request_trace_links.code=excluded.code AND request_trace_links.state='candidate' AND excluded.state='confirmed'`,
			l.UsageID, l.UserID, l.CreatedAt, l.Code, l.Name, l.State)
		if err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM request_trace_links WHERE created_at < $1`, now.Add(-retention)); err != nil {
		return err
	}
	return tx.Commit()
}
