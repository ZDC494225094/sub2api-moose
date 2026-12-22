package gatewaylogarchive

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Encryptor protects storage credentials at rest (host SecretEncryptor).
type Encryptor interface {
	Encrypt(string) (string, error)
	Decrypt(string) (string, error)
}

const (
	StatusOpen      = "open"
	StatusSealed    = "sealed"
	StatusUploading = "uploading"
	StatusUploaded  = "uploaded"
	StatusFailed    = "failed"
)

type Bundle struct {
	ID            int64      `json:"id"`
	NodeID        string     `json:"node_id"`
	Day           string     `json:"day"`
	ModelKey      string     `json:"model_key"`
	Part          int        `json:"part"`
	FileName      string     `json:"file_name"`
	LocalPath     string     `json:"-"`
	Status        string     `json:"status"`
	SizeBytes     int64      `json:"size_bytes"`
	EntryCount    int        `json:"entry_count"`
	Bucket        string     `json:"bucket"`
	BucketID      *int64     `json:"bucket_id"`
	ObjectKey     string     `json:"object_key"`
	Attempts      int        `json:"attempts"`
	LastError     string     `json:"last_error"`
	LocalDeleted  bool       `json:"local_deleted"`
	CreatedAt     time.Time  `json:"created_at"`
	SealedAt      *time.Time `json:"sealed_at"`
	UploadedAt    *time.Time `json:"uploaded_at"`
	StageBucketID *int64     `json:"stage_bucket_id,omitempty"`
	StagePrefix   string     `json:"-"`
	StageRedacted bool       `json:"stage_redacted,omitempty"`
	// Set by an admin delete; the owning node removes the file, then the row.
	DeleteRequestedAt *time.Time `json:"delete_requested_at,omitempty"`
}

type Entry struct {
	ID            int64     `json:"id"`
	BundleID      int64     `json:"bundle_id"`
	Seq           int       `json:"seq"`
	Name          string    `json:"entry_name"`
	SessionID     string    `json:"session_id"`
	Model         string    `json:"model"`
	Platform      string    `json:"platform"`
	UserID        int64     `json:"user_id"`
	APIKeyID      int64     `json:"api_key_id"`
	ExchangeCount int       `json:"exchange_count"`
	Offset        int64     `json:"-"`
	CSize         int64     `json:"compressed_size"`
	USize         int64     `json:"uncompressed_size"`
	CRC           uint32    `json:"-"`
	StartedAt     time.Time `json:"started_at"`
	EndedAt       time.Time `json:"ended_at"`
	CreatedAt     time.Time `json:"created_at"`
	StagedRemote  bool      `json:"-"`
	StageKey      string    `json:"-"`
	StageEvent    string    `json:"-"`
	// Joined bundle fields for listings.
	Day          string `json:"day"`
	FileName     string `json:"file_name"`
	BundleStatus string `json:"bundle_status"`
}

// archiveStore is what the pipeline needs; Store implements it with SQL.
type archiveStore interface {
	CreateBundle(ctx context.Context, node, day, modelKey string, pathFor func(file string) string) (Bundle, error)
	CommitEntry(ctx context.Context, bundleSize int64, e Entry) error
	OpenBundles(ctx context.Context, node string) ([]Bundle, error)
	BundleEntries(ctx context.Context, bundleID int64) ([]zipEntry, error)
	MarkSealed(ctx context.Context, id, size int64) error
	MarkBroken(ctx context.Context, id int64, reason string) error
	ResetUploading(ctx context.Context, node string) error
	ClaimUpload(ctx context.Context, node string, now time.Time) (*Bundle, error)
	ObjectKeyTaken(ctx context.Context, bucket, key string, exceptID int64) (bool, error)
	commitUploaded(ctx context.Context, id, bucketID int64, bucket, key string, layout *uploadLayout, copies []delivery, sourceRedacted bool) error
	MarkUploadFailed(ctx context.Context, id int64, reason string, next time.Time) error
	MarkLocalDeleted(ctx context.Context, id int64) error
	LocalExpired(ctx context.Context, node string, before time.Time) ([]Bundle, error)
	Prune(ctx context.Context, before time.Time) error
}

type Store struct {
	DB     *sql.DB
	Cipher Encryptor

	bucketsAdopted atomic.Bool
}

var errStoreUnavailable = errors.New("gateway-log-archive: store unavailable")

func (s *Store) ready() error {
	if s == nil || s.DB == nil {
		return errStoreUnavailable
	}
	return nil
}

func (s *Store) configRow(ctx context.Context) (string, *time.Time, error) {
	if err := s.ready(); err != nil {
		return "", nil, err
	}
	var raw string
	var at *time.Time
	err := s.DB.QueryRowContext(ctx, `SELECT config, updated_at FROM gateway_log_archive_config WHERE id = 1`).Scan(&raw, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, fmt.Errorf("gateway-log-archive: load config: %w", err)
	}
	return raw, at, nil
}

func decodeConfig(raw string) (Config, error) {
	cfg := DefaultConfig()
	if strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return DefaultConfig(), fmt.Errorf("gateway-log-archive: decode config: %w", err)
		}
	}
	if err := cfg.Normalize(); err != nil {
		return DefaultConfig(), fmt.Errorf("gateway-log-archive: invalid config: %w", err)
	}
	if cfg.ExcludedUserIDs == nil {
		cfg.ExcludedUserIDs = []int64{}
	}
	return cfg, nil
}

// Config loads the capture configuration (storage lives in Buckets).
func (s *Store) Config(ctx context.Context) (Config, *time.Time, error) {
	raw, at, err := s.configRow(ctx)
	if err != nil {
		return DefaultConfig(), nil, err
	}
	cfg, err := decodeConfig(raw)
	return cfg, at, err
}

func (s *Store) decrypt(v string) (string, error) {
	if s.Cipher == nil {
		return "", errors.New("no cipher")
	}
	return s.Cipher.Decrypt(v)
}

func (s *Store) encrypt(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	if s.Cipher == nil {
		return "", errors.New("no cipher")
	}
	return s.Cipher.Encrypt(v)
}

// resolveDetectorKey encrypts a new service key, clears it on request, or
// keeps the stored one. Plain keys are never persisted.
func (s *Store) resolveDetectorKey(next *DetectorConfig, stored DetectorConfig) error {
	key := strings.TrimSpace(next.APIKey)
	switch {
	case key != "" && !strings.Contains(key, "****"):
		enc, err := s.encrypt(key)
		if err != nil {
			return fmt.Errorf("gateway-log-archive: encrypt detector key: %w", err)
		}
		next.APIKeyEnc = enc
	case next.ClearAPIKey:
		next.APIKeyEnc = ""
	default:
		next.APIKeyEnc = stored.APIKeyEnc
	}
	next.APIKey, next.ClearAPIKey = "", false
	return nil
}

// SaveConfig persists the capture configuration; bucket credentials are kept
// in gateway_log_archive_buckets and never pass through here.
func (s *Store) SaveConfig(ctx context.Context, cfg Config) error {
	// Compare the raw row like legacy bucket adoption. If a peer changed it
	// since our read, re-merge so an omitted list never rolls back its edit.
	for range 3 {
		before, _, err := s.configRow(ctx)
		if err != nil {
			return err
		}
		stored, err := decodeConfig(before)
		if err != nil {
			return err
		}
		next := cfg
		next.keepStorageState(stored)
		if next.ExcludedUserIDs == nil {
			next.ExcludedUserIDs = stored.ExcludedUserIDs
		}
		if err := s.resolveDetectorKey(&next.Detector, stored.Detector); err != nil {
			return err
		}
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		res, err := s.DB.ExecContext(ctx, `
			INSERT INTO gateway_log_archive_config (id, config, updated_at) VALUES (1, $1, CURRENT_TIMESTAMP)
			ON CONFLICT (id) DO UPDATE SET config = EXCLUDED.config, updated_at = CURRENT_TIMESTAMP
			WHERE gateway_log_archive_config.config = $2`, string(raw), before)
		if err != nil {
			return fmt.Errorf("gateway-log-archive: save config: %w", err)
		}
		if n, err := res.RowsAffected(); err != nil || n == 1 {
			return err
		}
	}
	return errors.New("采集配置已被其他节点修改，请重新加载后保存")
}

const bundleColumns = `id, node_id, day, model_key, part, file_name, local_path, status, size_bytes, entry_count,
	bucket, bucket_id, object_key, attempts, last_error, local_deleted, created_at, sealed_at, uploaded_at, stage_bucket_id, stage_prefix, stage_redacted, delete_requested_at`

type scanner interface{ Scan(...any) error }

func scanBundle(row scanner) (Bundle, error) {
	var b Bundle
	var sealed, uploaded, deleteRequested sql.NullTime
	var bucketID sql.NullInt64
	err := row.Scan(&b.ID, &b.NodeID, &b.Day, &b.ModelKey, &b.Part, &b.FileName, &b.LocalPath, &b.Status, &b.SizeBytes,
		&b.EntryCount, &b.Bucket, &bucketID, &b.ObjectKey, &b.Attempts, &b.LastError, &b.LocalDeleted, &b.CreatedAt, &sealed, &uploaded, &b.StageBucketID, &b.StagePrefix, &b.StageRedacted, &deleteRequested)
	if bucketID.Valid {
		id := bucketID.Int64
		b.BucketID = &id
	}
	if sealed.Valid {
		b.SealedAt = &sealed.Time
	}
	if uploaded.Valid {
		b.UploadedAt = &uploaded.Time
	}
	if deleteRequested.Valid {
		b.DeleteRequestedAt = &deleteRequested.Time
	}
	return b, err
}

func (s *Store) bundles(ctx context.Context, query string, args ...any) ([]Bundle, error) {
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Bundle
	for rows.Next() {
		b, err := scanBundle(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CreateBundle allocates the next part number of (day, model); the unique
// constraint arbitrates races between server instances sharing the database.
func (s *Store) CreateBundle(ctx context.Context, node, day, modelKey string, pathFor func(string) string) (Bundle, error) {
	return s.createBundle(ctx, node, day, modelKey, pathFor, nil, "", false)
}

func (s *Store) createBundle(ctx context.Context, node, day, modelKey string, pathFor func(string) string, primary *int64, prefix string, redacted bool) (Bundle, error) {
	if err := s.ready(); err != nil {
		return Bundle{}, err
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		var part int
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(MAX(part), 0) + 1 FROM gateway_log_archive_bundles WHERE day = $1 AND model_key = $2`, day, modelKey).Scan(&part); err != nil {
			return Bundle{}, err
		}
		file := BundleFileName(modelKey, day, part)
		path := pathFor(file)
		row := s.DB.QueryRowContext(ctx, `
			INSERT INTO gateway_log_archive_bundles (node_id, day, model_key, part, file_name, local_path, status, stage_bucket_id, stage_prefix, stage_redacted)
			VALUES ($1, $2, $3, $4, $5, $6, 'open', $7, $8, $9) RETURNING `+bundleColumns, node, day, modelKey, part, file, path, primary, prefix, redacted)
		b, err := scanBundle(row)
		if err == nil {
			return b, nil
		}
		lastErr = err
	}
	return Bundle{}, fmt.Errorf("gateway-log-archive: create bundle: %w", lastErr)
}

func (s *Store) CommitEntry(ctx context.Context, bundleSize int64, e Entry) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO gateway_log_archive_entries (bundle_id, seq, entry_name, session_id, model, platform, user_id, api_key_id,
			exchange_count, header_offset, compressed_size, uncompressed_size, crc32, started_at, ended_at, staged_remote, stage_key,stage_event)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
		e.BundleID, e.Seq, e.Name, e.SessionID, limit(e.Model, 255), limit(e.Platform, 32), e.UserID, e.APIKeyID,
		e.ExchangeCount, e.Offset, e.CSize, e.USize, int64(e.CRC), e.StartedAt.UTC(), e.EndedAt.UTC(), e.StagedRemote, e.StageKey, e.StageEvent); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE gateway_log_archive_bundles SET size_bytes = $1, entry_count = entry_count + 1, updated_at = CURRENT_TIMESTAMP WHERE id = $2`, bundleSize, e.BundleID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) OpenBundles(ctx context.Context, node string) ([]Bundle, error) {
	return s.bundles(ctx, `SELECT `+bundleColumns+` FROM gateway_log_archive_bundles WHERE status = 'open' AND node_id = $1 ORDER BY id`, node)
}

func (s *Store) BundleEntries(ctx context.Context, bundleID int64) ([]zipEntry, error) {
	return s.readEntries(ctx, bundleID, `SELECT entry_name, header_offset, crc32, compressed_size, uncompressed_size, ended_at, staged_remote, stage_key
		FROM gateway_log_archive_entries WHERE bundle_id = $1 ORDER BY seq`)
}

func (s *Store) localEntries(ctx context.Context, bundleID int64) ([]zipEntry, error) {
	return s.readEntries(ctx, bundleID, `SELECT e.entry_name, l.header_offset, e.crc32, l.compressed_size, l.uncompressed_size, e.ended_at, e.staged_remote, e.stage_key
		FROM gateway_log_archive_local_entries l JOIN gateway_log_archive_entries e USING (bundle_id, seq)
		WHERE l.bundle_id = $1 ORDER BY l.seq`)
}

func (s *Store) readEntries(ctx context.Context, bundleID int64, query string) ([]zipEntry, error) {
	rows, err := s.DB.QueryContext(ctx, query, bundleID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []zipEntry
	for rows.Next() {
		var e zipEntry
		var crc int64
		if err := rows.Scan(&e.Name, &e.Offset, &crc, &e.CSize, &e.USize, &e.Mod, &e.StagedRemote, &e.StageKey); err != nil {
			return nil, err
		}
		e.CRC = uint32(crc)
		e.Mod = e.Mod.UTC().Truncate(time.Second)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	_, err := s.DB.ExecContext(ctx, query, args...)
	return err
}

func (s *Store) MarkSealed(ctx context.Context, id, size int64) error {
	return s.exec(ctx, `UPDATE gateway_log_archive_bundles SET status = 'sealed', size_bytes = $1, sealed_at = CURRENT_TIMESTAMP,
		next_attempt_at = NULL, updated_at = CURRENT_TIMESTAMP WHERE id = $2`, size, id)
}

func (s *Store) MarkBroken(ctx context.Context, id int64, reason string) error {
	return s.exec(ctx, `UPDATE gateway_log_archive_bundles SET status = 'failed', last_error = $1, next_attempt_at = NULL,
		updated_at = CURRENT_TIMESTAMP WHERE id = $2`, limit(reason, 2000), id)
}

func (s *Store) ResetUploading(ctx context.Context, node string) error {
	return s.exec(ctx, `UPDATE gateway_log_archive_bundles SET status = 'sealed', updated_at = CURRENT_TIMESTAMP WHERE status = 'uploading' AND node_id = $1`, node)
}

func (s *Store) ClaimUpload(ctx context.Context, node string, now time.Time) (*Bundle, error) {
	for attempt := 0; attempt < 3; attempt++ {
		var id int64
		err := s.DB.QueryRowContext(ctx, `SELECT id FROM gateway_log_archive_bundles
			WHERE node_id = $1 AND local_deleted = false AND delete_requested_at IS NULL AND (status = 'sealed' OR (status = 'failed' AND next_attempt_at IS NOT NULL AND next_attempt_at <= $2))
			ORDER BY id LIMIT 1`, node, now.UTC()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		res, err := s.DB.ExecContext(ctx, `UPDATE gateway_log_archive_bundles SET status = 'uploading', attempts = attempts + 1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $1 AND status IN ('sealed', 'failed') AND delete_requested_at IS NULL`, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			b, err := s.Bundle(ctx, id)
			return &b, err
		}
	}
	return nil, nil
}

func (s *Store) ObjectKeyTaken(ctx context.Context, bucket, key string, exceptID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM gateway_log_archive_bundles b LEFT JOIN gateway_log_archive_buckets t ON t.id=b.stage_bucket_id
		WHERE (b.bucket=$1 OR t.bucket=$1) AND b.object_key=$2 AND b.id<>$3) + (SELECT COUNT(*) FROM gateway_log_archive_deliveries d JOIN gateway_log_archive_buckets t ON t.id=d.bucket_id WHERE t.bucket=$1 AND d.object_key=$2 AND d.key_reserved AND d.bundle_id<>$3)`, bucket, key, exceptID).Scan(&n)
	return n > 0, err
}

// MarkUploaded records the destination and adds the bundle to the cumulative
// per-bucket/model totals in one transaction; a repeated call counts nothing.
func (s *Store) MarkUploaded(ctx context.Context, id, bucketID int64, bucket, key string, layout *uploadLayout) error {
	return s.commitUploaded(ctx, id, bucketID, bucket, key, layout, nil, false)
}

func (s *Store) commitUploaded(ctx context.Context, id, bucketID int64, bucket, key string, layout *uploadLayout, copies []delivery, sourceRedacted bool) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var modelKey string
	var size, entries int64
	err = tx.QueryRowContext(ctx, `UPDATE gateway_log_archive_bundles SET status = 'uploaded', bucket = $1, bucket_id = $2, object_key = $3,
		last_error = '', next_attempt_at = NULL, uploaded_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP, stage_redacted = $5
		WHERE id = $4 AND status <> 'uploaded' AND delete_requested_at IS NULL RETURNING model_key, size_bytes, entry_count`, bucket, bucketID, key, id, sourceRedacted).Scan(&modelKey, &size, &entries)
	if errors.Is(err, sql.ErrNoRows) {
		// A repeated call is success; a delete requested mid-upload is not.
		_ = tx.Rollback()
		if s.deleteRequested(ctx, id) {
			return errBundleDeleted
		}
		return nil
	}
	if err != nil {
		return err
	}
	if layout != nil {
		if int64(len(layout.Entries)) != entries {
			return errors.New("uploaded entry count does not match index")
		}
		if len(copies) > 0 && copies[0].LocalSize != nil {
			if _, err := tx.ExecContext(ctx, `INSERT INTO gateway_log_archive_local_entries
				(bundle_id, seq, header_offset, compressed_size, uncompressed_size)
				SELECT bundle_id, seq, header_offset, compressed_size, uncompressed_size FROM gateway_log_archive_entries WHERE bundle_id = $1`, id); err != nil {
				return err
			}
		}
		if err := updateUploadEntries(ctx, tx, id, layout.Entries); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gateway_log_archive_bundles SET file_name = $1, size_bytes = $2 WHERE id = $3`, layout.FileName, layout.Size, id); err != nil {
			return err
		}
		size = layout.Size
	}
	for _, copy := range copies {
		var retryAt *time.Time
		status := "pending"
		if copy.Attempts > 0 {
			status = "failed"
			next := time.Now().UTC().Add(backoff(copy.Attempts))
			retryAt = &next
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO gateway_log_archive_deliveries
			(bundle_id,bucket_id,object_key,source_bucket_id,local_size_bytes,local_file_name,status,attempts,last_error,next_attempt_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, copy.BucketID, copy.Key, bucketID, copy.LocalSize, copy.LocalFileName,
			status, copy.Attempts, limit(copy.LastError, 2000), retryAt); err != nil {
			return err
		}
	}
	if err := recordUploadStats(ctx, tx, bucketID, modelKey, int(entries), size); err != nil {
		return err
	}
	return tx.Commit()
}

func recordUploadStats(ctx context.Context, tx *sql.Tx, bucketID int64, modelKey string, entries int, size int64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO gateway_log_archive_upload_stats (bucket_id, model_key, bundle_count, entry_count, size_bytes, last_uploaded_at)
		VALUES ($1, $2, 1, $3, $4, CURRENT_TIMESTAMP)
		ON CONFLICT (bucket_id, model_key) DO UPDATE SET bundle_count = gateway_log_archive_upload_stats.bundle_count + 1,
			entry_count = gateway_log_archive_upload_stats.entry_count + EXCLUDED.entry_count,
			size_bytes = gateway_log_archive_upload_stats.size_bytes + EXCLUDED.size_bytes,
			last_uploaded_at = EXCLUDED.last_uploaded_at`, bucketID, modelKey, entries, size)
	return err
}

// Large JSONLs can contain hundreds of thousands of sessions. Batch the index
// updates to avoid a database round trip for every line. Explicit BIGINT casts
// also make PostgreSQL infer the parameter types inside the VALUES relation.
func updateUploadEntries(ctx context.Context, tx *sql.Tx, bundleID int64, entries []zipEntry) error {
	const batchSize = 1000
	for start := 0; start < len(entries); start += batchSize {
		end := start + batchSize
		if end > len(entries) {
			end = len(entries)
		}
		var query strings.Builder
		query.WriteString(`WITH uploaded(seq, pos, csize, usize, crc) AS (VALUES `)
		args := make([]any, 0, (end-start)*5+1)
		for i := start; i < end; i++ {
			if i > start {
				query.WriteByte(',')
			}
			e := entries[i]
			query.WriteByte('(')
			for col := 0; col < 5; col++ {
				if col > 0 {
					query.WriteByte(',')
				}
				fmt.Fprintf(&query, "CAST($%d AS BIGINT)", len(args)+col+1)
			}
			query.WriteByte(')')
			args = append(args, i+1, e.Offset, e.CSize, e.USize, int64(e.CRC))
		}
		fmt.Fprintf(&query, `) UPDATE gateway_log_archive_entries AS target SET header_offset = uploaded.pos,
			compressed_size = uploaded.csize, uncompressed_size = uploaded.usize, crc32 = uploaded.crc
			FROM uploaded WHERE target.bundle_id = $%d AND target.seq = uploaded.seq`, len(args)+1)
		args = append(args, bundleID)
		res, err := tx.ExecContext(ctx, query.String(), args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n != int64(end-start) {
			return errors.New("uploaded entry index missing")
		}
	}
	return nil
}

func (s *Store) MarkUploadFailed(ctx context.Context, id int64, reason string, next time.Time) error {
	return s.exec(ctx, `UPDATE gateway_log_archive_bundles SET status = 'failed', last_error = $1, next_attempt_at = $2,
		updated_at = CURRENT_TIMESTAMP WHERE id = $3 AND status <> 'uploaded'`, limit(reason, 2000), next.UTC(), id)
}

func (s *Store) MarkLocalDeleted(ctx context.Context, id int64) error {
	return s.exec(ctx, `UPDATE gateway_log_archive_bundles SET local_deleted = true, updated_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
}

func (s *Store) LocalExpired(ctx context.Context, node string, before time.Time) ([]Bundle, error) {
	return s.bundles(ctx, `SELECT `+bundleColumns+` FROM gateway_log_archive_bundles
		WHERE node_id = $1 AND status = 'uploaded' AND local_deleted = false
		AND NOT EXISTS (SELECT 1 FROM gateway_log_archive_deliveries d WHERE d.bundle_id = gateway_log_archive_bundles.id AND d.local_size_bytes IS NOT NULL AND d.status <> 'uploaded')
		AND (uploaded_at < $2 OR
		(stage_bucket_id IS NOT NULL AND EXISTS (SELECT 1 FROM gateway_log_archive_entries e WHERE e.bundle_id=gateway_log_archive_bundles.id AND e.staged_remote AND NOT e.stage_cleaned))) ORDER BY id LIMIT 100`, node, before.UTC())
}

// Prune drops index rows of uploaded bundles whose local copy is gone; the S3
// objects are never touched.
func (s *Store) Prune(ctx context.Context, before time.Time) error {
	return s.exec(ctx, `DELETE FROM gateway_log_archive_bundles WHERE status = 'uploaded' AND local_deleted = true AND uploaded_at < $1 AND NOT EXISTS (SELECT 1 FROM gateway_log_archive_deliveries d WHERE d.bundle_id = gateway_log_archive_bundles.id AND d.status <> 'uploaded')`, before.UTC())
}

// RetryBundle puts a failed bundle that still has its local file back in the
// upload queue.
func (s *Store) RetryBundle(ctx context.Context, id int64) (bool, error) {
	res, err := s.DB.ExecContext(ctx, `UPDATE gateway_log_archive_bundles SET status = 'sealed', next_attempt_at = NULL, updated_at = CURRENT_TIMESTAMP
		WHERE id = $1 AND status = 'failed' AND local_deleted = false AND sealed_at IS NOT NULL AND delete_requested_at IS NULL`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) Bundle(ctx context.Context, id int64) (Bundle, error) {
	return scanBundle(s.DB.QueryRowContext(ctx, `SELECT `+bundleColumns+` FROM gateway_log_archive_bundles WHERE id = $1`, id))
}

type BundleFilter struct {
	Day    string
	Model  string
	Status string
}

type where struct {
	clauses []string
	args    []any
}

func (w *where) add(clause string, arg any) {
	w.args = append(w.args, arg)
	w.clauses = append(w.clauses, strings.ReplaceAll(clause, "?", "$"+strconv.Itoa(len(w.args))))
}

func (w *where) sql() string {
	if len(w.clauses) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.clauses, " AND ")
}

func (w *where) page(page, size int) string {
	w.args = append(w.args, size, (page-1)*size)
	n := len(w.args)
	return " LIMIT $" + strconv.Itoa(n-1) + " OFFSET $" + strconv.Itoa(n)
}

func (s *Store) ListBundles(ctx context.Context, f BundleFilter, page, size int) ([]Bundle, int64, error) {
	if err := s.ready(); err != nil {
		return nil, 0, err
	}
	var w where
	if f.Day != "" {
		w.add("day = ?", f.Day)
	}
	if f.Model != "" {
		w.add("LOWER(model_key) LIKE ?", "%"+strings.ToLower(f.Model)+"%")
	}
	if f.Status != "" {
		w.add("status = ?", f.Status)
	}
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM gateway_log_archive_bundles`+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	cond := w.sql()
	items, err := s.bundles(ctx, `SELECT `+bundleColumns+` FROM gateway_log_archive_bundles`+cond+` ORDER BY day DESC, model_key, part DESC`+w.page(page, size), w.args...)
	return items, total, err
}

type EntryFilter struct {
	BundleID  int64
	SessionID string
	Day       string
	Model     string
	UserID    int64
}

const entryColumns = `e.id, e.bundle_id, e.seq, e.entry_name, e.session_id, e.model, e.platform, e.user_id, e.api_key_id,
	e.exchange_count, e.header_offset, e.compressed_size, e.uncompressed_size, e.crc32, e.started_at, e.ended_at, e.created_at,
	b.day, b.file_name, b.status, e.staged_remote, e.stage_key`

func scanEntry(row scanner) (Entry, error) {
	var e Entry
	var crc int64
	err := row.Scan(entryScanTargets(&e, &crc)...)
	e.CRC = uint32(crc)
	return e, err
}

func entryScanTargets(e *Entry, crc *int64) []any {
	return []any{&e.ID, &e.BundleID, &e.Seq, &e.Name, &e.SessionID, &e.Model, &e.Platform, &e.UserID, &e.APIKeyID,
		&e.ExchangeCount, &e.Offset, &e.CSize, &e.USize, crc, &e.StartedAt, &e.EndedAt, &e.CreatedAt, &e.Day, &e.FileName, &e.BundleStatus, &e.StagedRemote, &e.StageKey}
}

func (s *Store) ListEntries(ctx context.Context, f EntryFilter, page, size int) ([]Entry, int64, error) {
	if err := s.ready(); err != nil {
		return nil, 0, err
	}
	var w where
	if f.BundleID > 0 {
		w.add("e.bundle_id = ?", f.BundleID)
	}
	if f.SessionID != "" {
		w.add("e.session_id = ?", f.SessionID)
	}
	if f.Day != "" {
		w.add("b.day = ?", f.Day)
	}
	if f.Model != "" {
		w.add("(LOWER(e.model) LIKE ? OR LOWER(b.model_key) LIKE ?)", "%"+strings.ToLower(f.Model)+"%")
	}
	if f.UserID > 0 {
		w.add("e.user_id = ?", f.UserID)
	}
	from := ` FROM gateway_log_archive_entries e JOIN gateway_log_archive_bundles b ON b.id = e.bundle_id`
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*)`+from+w.sql(), w.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	cond := w.sql()
	order := ` ORDER BY e.id DESC`
	if f.BundleID > 0 {
		order = ` ORDER BY e.seq`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+entryColumns+from+cond+order+w.page(page, size), w.args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []Entry
	for rows.Next() {
		e, err := scanEntry(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, e)
	}
	return items, total, rows.Err()
}

func (s *Store) Entry(ctx context.Context, id int64) (Entry, Bundle, error) {
	// Upload commits the remote layout atomically, but these two SELECTs can
	// straddle that commit. Retry once when the joined status changed so an old
	// local offset is never paired with an uploaded/redacted object.
	for attempt := 0; attempt < 2; attempt++ {
		e, err := scanEntry(s.DB.QueryRowContext(ctx, `SELECT `+entryColumns+` FROM gateway_log_archive_entries e
		JOIN gateway_log_archive_bundles b ON b.id = e.bundle_id WHERE e.id = $1`, id))
		if err != nil {
			return e, Bundle{}, err
		}
		b, err := s.Bundle(ctx, e.BundleID)
		if err != nil || e.BundleStatus == b.Status {
			return e, b, err
		}
	}
	return Entry{}, Bundle{}, errors.New("归档状态正在更新，请重试")
}

type StatusCount struct {
	Status string `json:"status"`
	Count  int64  `json:"count"`
	Bytes  int64  `json:"bytes"`
}

func (s *Store) Summary(ctx context.Context) ([]StatusCount, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT status, COUNT(*), COALESCE(SUM(size_bytes), 0) FROM gateway_log_archive_bundles GROUP BY status ORDER BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StatusCount
	for rows.Next() {
		var c StatusCount
		if err := rows.Scan(&c.Status, &c.Count, &c.Bytes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
