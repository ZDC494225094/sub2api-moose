package gatewaylogarchive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

const (
	maxSessionSpool = 512 << 20 // rotate one session document at this size
	maxSessions     = 20000
	maxPendingBytes = 512 << 20 // captured bytes waiting for the spool goroutine
	intakeCapacity  = 4096
	flushWorkers    = 2
	flushRetryDelay = 30 * time.Second
)

type sessionState struct {
	header sessionHeader
	path   string
	bytes  int64
	count  int
	lastAt time.Time
}

type flushJob struct {
	path    string
	retryAt time.Time
}

type bundle struct {
	mu          sync.Mutex
	row         Bundle
	writer      archiveAppender
	sealed      bool
	size        atomic.Int64
	entries     atomic.Int64
	mapKey      string
	hasFallback atomic.Bool
}

// pipeline owns the on-disk state of one node: session spools, open bundles
// and the upload queue. It is created when the module is enabled.
type pipeline struct {
	store   archiveStore
	objects func(BucketConfig) (objectStore, error)
	node    string
	dir     string
	day     func(time.Time) string
	report  func(error)
	stats   *stats

	cfg          atomic.Pointer[Config]
	buckets      atomic.Pointer[[]BucketConfig]
	clientsMu    sync.Mutex
	clients      map[int64]bucketClient
	stageBackoff atomic.Int64
	stageProbe   atomic.Pointer[stagingProbeResult]
	stageWake    chan struct{}
	maxFile      atomic.Int64
	idle         atomic.Int64
	keepLocal    atomic.Int64

	detectorMu     sync.Mutex
	detectorClient *detectorClient
	remoteDetector atomic.Pointer[remoteDetector]

	intakeMu sync.RWMutex
	open     bool
	in       chan *Exchange
	pending  atomic.Int64

	sessions  map[string]*sessionState // spool goroutine only
	nextPart  map[string]int
	active    atomic.Int64
	flushReq  chan chan struct{}
	stopSpool chan bool
	spoolDone chan struct{}

	jobs     chan flushJob
	retryMu  sync.Mutex
	retry    []flushJob
	inFlight atomic.Int64 // queued or running flush jobs
	quitting atomic.Bool

	bundlesMu sync.Mutex
	bundles   map[string]*bundle

	uploadWake chan struct{}
	relayWake  chan struct{}
	uploading  atomic.Pointer[uploadProgress]
	deleteWake chan struct{}
	// Buckets whose endpoint broke HTTP/2 in this process start on HTTP/1.1.
	http1Buckets sync.Map

	ctx       context.Context
	cancel    context.CancelFunc
	workers   sync.WaitGroup
	lastPrune time.Time
}

type uploadProgress struct {
	BundleID  int64  `json:"bundle_id"`
	FileName  string `json:"file_name"`
	Total     int64  `json:"total"`
	sent      atomic.Int64
	bodyBytes atomic.Int64 // read by the HTTP transport; includes replayed parts
	retries   atomic.Int64
	phase     atomic.Pointer[string]
	startedAt time.Time
	attempt   int
	bucket    string
	delivery  bool
	cancel    context.CancelCauseFunc
	// Statistics of this attempt: redaction work, time with a storage request
	// in flight, and whether the upload was recorded as complete.
	redacted  bool
	redaction redactStats
	network   networkClock
	completed atomic.Bool
}

func (p *pipeline) spoolDir() string  { return filepath.Join(p.dir, "spool") }
func (p *pipeline) bundleDir() string { return filepath.Join(p.dir, "bundles") }

func startPipeline(store archiveStore, objects func(BucketConfig) (objectStore, error), node, dir string, day func(time.Time) string, cfg Config, report func(error), st *stats, buckets ...BucketConfig) (*pipeline, error) {
	p := &pipeline{
		store: store, objects: objects, node: node, dir: dir, day: day, report: report, stats: st,
		open: true, in: make(chan *Exchange, intakeCapacity),
		sessions: map[string]*sessionState{}, nextPart: map[string]int{},
		flushReq: make(chan chan struct{}), stopSpool: make(chan bool, 1), spoolDone: make(chan struct{}),
		jobs: make(chan flushJob, 65536), bundles: map[string]*bundle{}, uploadWake: make(chan struct{}, 1), relayWake: make(chan struct{}, 1), stageWake: make(chan struct{}, 1), deleteWake: make(chan struct{}, 1),
	}
	p.setConfig(cfg)
	p.setBuckets(buckets)
	for _, d := range []string{p.spoolDir(), p.bundleDir()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	p.ctx, p.cancel = context.WithCancel(context.Background())
	if err := p.recover(); err != nil {
		p.cancel()
		return nil, err
	}
	go p.spoolLoop()
	for i := 0; i < flushWorkers; i++ {
		p.workers.Add(1)
		go p.flushLoop()
	}
	p.workers.Add(1)
	go p.uploadLoop()
	if _, ok := store.(*Store); ok {
		p.workers.Add(1)
		go p.stagingProbeLoop()
		p.workers.Add(1)
		go p.relayLoop()
		p.workers.Add(1)
		go p.deleteLoop()
	}
	return p, nil
}

func (p *pipeline) setBuckets(buckets []BucketConfig) {
	list := append([]BucketConfig(nil), buckets...)
	p.buckets.Store(&list)
	p.clientsMu.Lock()
	for id := range p.clients {
		if !bucketExists(list, id) {
			delete(p.clients, id)
		}
	}
	p.clientsMu.Unlock()
}

func (p *pipeline) enabledBuckets() []BucketConfig {
	if list := p.buckets.Load(); list != nil {
		return enabledBuckets(*list)
	}
	return nil
}

func (p *pipeline) setConfig(cfg Config) {
	c := cfg
	p.cfg.Store(&c)
	p.maxFile.Store(cfg.MaxFileSizeMB << 20)
	p.idle.Store(int64(cfg.SessionIdleSeconds) * int64(time.Second))
	p.keepLocal.Store(int64(cfg.KeepLocalHours) * int64(time.Hour))
}

// detector returns the configured detection service, or nil for the
// built-in rules only.
func (p *pipeline) detector() textDetector {
	if d := p.remoteDetector.Load(); d != nil {
		return d
	}
	return nil
}

// setDetector applies the detection settings. The client, with its cache and
// statistics, is kept while the address, key and timeout stay the same.
func (p *pipeline) setDetector(cfg DetectorConfig, key string, keyErr error) {
	p.detectorMu.Lock()
	defer p.detectorMu.Unlock()
	if !cfg.Enabled {
		p.remoteDetector.Store(nil)
		return
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	if !p.detectorClient.sameTransport(cfg.URL, key, timeout, keyErr) {
		p.detectorClient = newDetectorClient(cfg.URL, key, timeout, keyErr)
	}
	p.remoteDetector.Store(newRemoteDetector(p.detectorClient, cfg))
}

// submit never blocks the request goroutine; a full queue drops the exchange.
func (p *pipeline) submit(x *Exchange) bool {
	p.intakeMu.RLock()
	defer p.intakeMu.RUnlock()
	if !p.open {
		return false
	}
	size := x.size()
	if p.pending.Add(size) > maxPendingBytes {
		p.pending.Add(-size)
		return false
	}
	select {
	case p.in <- x:
		return true
	default:
		p.pending.Add(-size)
		return false
	}
}

func (p *pipeline) spoolLoop() {
	defer close(p.spoolDone)
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case x := <-p.in:
			p.pending.Add(-x.size())
			p.appendExchange(x)
		case <-ticker.C:
			p.flushIdle(time.Now(), false)
			p.retryDue(time.Now())
		case done := <-p.flushReq:
			p.drainIntake()
			p.flushIdle(time.Now(), true)
			close(done)
		case drain := <-p.stopSpool:
			p.drainIntake()
			if drain {
				p.flushIdle(time.Now(), true)
			}
			return
		}
	}
}

func (p *pipeline) drainIntake() {
	for {
		select {
		case x := <-p.in:
			p.pending.Add(-x.size())
			p.appendExchange(x)
		default:
			return
		}
	}
}

func (p *pipeline) appendExchange(x *Exchange) {
	s := p.sessions[x.SessionKey]
	if s == nil {
		part := p.nextPart[x.SessionKey]
		header := sessionHeader{
			SessionID: x.SessionID, Key: x.SessionKey, Model: x.Model, ModelKey: x.ModelKey, Platform: x.Platform,
			UserID: x.UserID, APIKeyID: x.APIKeyID, Part: part, StartedAt: x.StartedAt, Ephemeral: x.Ephemeral,
			NodeID: p.node, SegmentID: uuid.NewString(), CorrelationID: sessionCorrelationID(x.APIKeyID, x.SessionID),
		}
		raw, _ := json.Marshal(header)
		path := filepath.Join(p.spoolDir(), x.SessionKey+"-"+fmt.Sprint(time.Now().UnixNano())+".spool")
		n, err := appendRecord(path, x.StartedAt, raw)
		if err != nil {
			p.stats.dropped.Add(1)
			p.report(fmt.Errorf("写入会话缓存失败：%w", err))
			return
		}
		s = &sessionState{header: header, path: path, bytes: n}
		p.sessions[x.SessionKey] = s
		p.active.Store(int64(len(p.sessions)))
	}
	n, err := appendRecord(s.path, x.FinishedAt, encodeExchange(s.count+1, x))
	if err != nil {
		p.stats.dropped.Add(1)
		p.report(fmt.Errorf("写入会话缓存失败：%w", err))
		return
	}
	s.count++
	s.bytes += n
	s.lastAt = time.Now()
	if x.Ephemeral {
		p.enqueue(s, false)
	} else if s.bytes >= maxSessionSpool {
		p.enqueue(s, true)
	}
	if len(p.sessions) > maxSessions {
		p.flushOldest()
	}
}

func (p *pipeline) enqueue(s *sessionState, rotated bool) {
	delete(p.sessions, s.header.Key)
	if rotated {
		next := s.header.Part + 1
		if next < 2 {
			next = 2
		}
		p.nextPart[s.header.Key] = next
	} else {
		delete(p.nextPart, s.header.Key)
	}
	p.active.Store(int64(len(p.sessions)))
	p.push(flushJob{path: s.path})
}

func (p *pipeline) push(job flushJob) {
	p.inFlight.Add(1)
	select {
	case p.jobs <- job:
	default:
		p.inFlight.Add(-1)
		p.retryMu.Lock()
		job.retryAt = time.Now()
		p.retry = append(p.retry, job)
		p.retryMu.Unlock()
	}
}

func (p *pipeline) flushOldest() {
	var oldest *sessionState
	for _, s := range p.sessions {
		if oldest == nil || s.lastAt.Before(oldest.lastAt) {
			oldest = s
		}
	}
	if oldest != nil {
		p.enqueue(oldest, false)
	}
}

func (p *pipeline) flushIdle(now time.Time, all bool) {
	idle := time.Duration(p.idle.Load())
	for _, s := range p.sessions {
		if all || now.Sub(s.lastAt) >= idle {
			p.enqueue(s, false)
		}
	}
}

func (p *pipeline) retryDue(now time.Time) {
	p.retryMu.Lock()
	var keep []flushJob
	var due []flushJob
	for _, j := range p.retry {
		if now.Before(j.retryAt) {
			keep = append(keep, j)
		} else {
			due = append(due, j)
		}
	}
	p.retry = keep
	p.retryMu.Unlock()
	for _, j := range due {
		p.push(j)
	}
}

func (p *pipeline) flushLoop() {
	defer p.workers.Done()
	for job := range p.jobs {
		if p.quitting.Load() {
			p.inFlight.Add(-1)
			continue // left on disk; recovered on the next start
		}
		if err := p.flush(job); err != nil {
			p.stats.flushErrors.Add(1)
			p.report(err)
			p.retryMu.Lock()
			job.retryAt = time.Now().Add(flushRetryDelay)
			p.retry = append(p.retry, job)
			p.retryMu.Unlock()
		} else {
			p.stats.sessions.Add(1)
		}
		p.inFlight.Add(-1)
	}
}

// flush writes one session spool into today's bundle of its model.
func (p *pipeline) flush(job flushJob) error {
	header, records, err := scanSpool(job.path)
	if err != nil || len(records) == 0 {
		_ = os.Remove(job.path)
		return nil
	}
	day := p.day(time.Now())
	primary, staged := primaryBucket(p.enabledBuckets())
	redact := staged && primary.redact(p.cfg.Load().RedactPII)
	b, err := p.acquire(day, header.ModelKey, primary, redact)
	if err != nil {
		return fmt.Errorf("创建归档文件失败：%w", err)
	}
	if b.entries.Load() > 0 && b.size.Load() >= p.maxFile.Load() {
		p.sealLocked(b)
		b.mu.Unlock()
		if b, err = p.acquire(day, header.ModelKey, primary, redact); err != nil {
			return fmt.Errorf("创建归档文件失败：%w", err)
		}
	}
	defer b.mu.Unlock()
	if staged {
		return p.flushStaged(job, header, records, b, primary)
	}
	doc, err := openDocument(job.path, header, records)
	if err != nil {
		return err
	}
	seq := b.writer.Count() + 1
	ended := records[len(records)-1].at
	entry, err := b.writer.Append(EntryName(seq), ended, doc)
	_ = doc.Close()
	if err != nil {
		return fmt.Errorf("写入归档文件失败：%w", err)
	}
	if err := b.writer.Sync(); err != nil {
		b.writer.RemoveLast()
		return fmt.Errorf("写入归档文件失败：%w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = p.store.CommitEntry(ctx, b.writer.Size(), Entry{
		BundleID: b.row.ID, Seq: seq, Name: entry.Name, SessionID: header.SessionID, Model: header.Model,
		Platform: header.Platform, UserID: header.UserID, APIKeyID: header.APIKeyID, ExchangeCount: len(records),
		Offset: entry.Offset, CSize: entry.CSize, USize: entry.USize, CRC: entry.CRC,
		StartedAt: header.StartedAt, EndedAt: ended,
	})
	if err != nil {
		b.writer.RemoveLast()
		return fmt.Errorf("记录归档文件条目失败：%w", err)
	}
	b.size.Store(b.writer.Size())
	b.entries.Store(int64(b.writer.Count()))
	_ = os.Remove(job.path)
	if b.writer.Size() >= p.maxFile.Load() {
		p.sealLocked(b)
	}
	return nil
}

// acquire returns the open bundle for (day, model), locked.
func (p *pipeline) acquire(day, modelKey string, primary BucketConfig, redact bool) (*bundle, error) {
	key := day + "/" + modelKey
	if primary.ID != 0 {
		key += fmt.Sprintf("/rustfs/%d/%t", primary.ID, redact)
	}
	for {
		p.bundlesMu.Lock()
		b := p.bundles[key]
		if b == nil {
			created, err := p.createBundle(day, modelKey, primary, redact)
			if err != nil {
				p.bundlesMu.Unlock()
				return nil, err
			}
			b = created
			b.mapKey = key
			p.bundles[key] = b
		}
		p.bundlesMu.Unlock()
		b.mu.Lock()
		if !b.sealed {
			return b, nil
		}
		b.mu.Unlock()
	}
}

func (p *pipeline) createBundle(day, modelKey string, primary BucketConfig, redact bool) (*bundle, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if primary.ID != 0 {
		store, ok := p.store.(*Store)
		if !ok {
			return nil, errors.New("归档索引不支持 RustFS")
		}
		row, err := store.createBundle(ctx, p.node, day, modelKey, func(string) string { return filepath.Join(p.dir, "fallback") }, &primary.ID, primary.ObjectKey("_gateway-staging", p.node), redact)
		if err != nil {
			return nil, err
		}
		return &bundle{row: row}, nil
	}
	dir := filepath.Join(p.bundleDir(), day)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	row, err := p.store.CreateBundle(ctx, p.node, day, modelKey, func(file string) string { return filepath.Join(dir, file) })
	if err != nil {
		return nil, err
	}
	z, err := createJSONL(row.LocalPath)
	if err != nil {
		_ = p.store.MarkBroken(ctx, row.ID, "创建本地文件失败："+err.Error())
		return nil, err
	}
	return &bundle{row: row, writer: z}, nil
}

// sealLocked finishes the archive and queues it for upload. b.mu is held.
func (p *pipeline) sealLocked(b *bundle) {
	if b.sealed {
		return
	}
	b.sealed = true
	p.bundlesMu.Lock()
	if p.bundles[b.mapKey] == b {
		delete(p.bundles, b.mapKey)
	}
	p.bundlesMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if b.row.StageBucketID != nil {
		if err := p.store.(*Store).closeStagedBundle(ctx, b.row.ID); err != nil {
			p.report(err)
			return
		}
		p.wakeUploader()
		return
	}
	if b.writer.Count() == 0 {
		_ = b.writer.Close()
		_ = os.Remove(b.row.LocalPath)
		_ = p.store.MarkBroken(ctx, b.row.ID, "空归档文件，已丢弃")
		_ = p.store.MarkLocalDeleted(ctx, b.row.ID)
		return
	}
	size, err := b.writer.Seal()
	if err != nil {
		_ = b.writer.Close()
		p.report(fmt.Errorf("封包 %s 失败：%w", b.row.FileName, err))
		_ = p.store.MarkBroken(ctx, b.row.ID, "封包失败："+err.Error())
		return
	}
	if err := p.store.MarkSealed(ctx, b.row.ID, size); err != nil {
		// The row stays "open"; the next start truncates the directory and
		// seals again, so nothing is lost.
		p.report(fmt.Errorf("记录封包状态失败：%w", err))
		return
	}
	p.wakeUploader()
}

// sealBefore seals bundles of days before today (day rollover).
func (p *pipeline) sealBefore(today string) {
	p.sealWhere(func(b *bundle) bool { return b.row.Day < today })
}

func (p *pipeline) sealAll() { p.sealWhere(func(*bundle) bool { return true }) }

func (p *pipeline) sealWhere(match func(*bundle) bool) {
	p.bundlesMu.Lock()
	var list []*bundle
	for _, b := range p.bundles {
		if match(b) {
			list = append(list, b)
		}
	}
	p.bundlesMu.Unlock()
	for _, b := range list {
		b.mu.Lock()
		p.sealLocked(b)
		b.mu.Unlock()
	}
}

func (p *pipeline) closeOpen() {
	p.bundlesMu.Lock()
	defer p.bundlesMu.Unlock()
	for key, b := range p.bundles {
		b.mu.Lock()
		if b.writer != nil {
			_ = b.writer.Close()
		}
		b.sealed = true
		b.mu.Unlock()
		delete(p.bundles, key)
	}
}

// flushNow ends every active session and seals all open bundles.
func (p *pipeline) flushNow(ctx context.Context) error {
	done := make(chan struct{})
	select {
	case p.flushReq <- done:
	case <-ctx.Done():
		return ctx.Err()
	}
	<-done
	if err := p.waitIdle(ctx); err != nil {
		return err
	}
	p.sealAll()
	return nil
}

func (p *pipeline) waitIdle(ctx context.Context) error {
	for p.inFlight.Load() > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil
}

// stop shuts the pipeline down. drain=true (module switched off) ends every
// session and seals bundles; drain=false (process exit) leaves spools and
// open bundles on disk for recovery.
func (p *pipeline) stop(drain bool) {
	p.intakeMu.Lock()
	p.open = false
	p.intakeMu.Unlock()
	p.stopSpool <- drain
	<-p.spoolDone
	if drain {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		_ = p.waitIdle(ctx)
		cancel()
	} else {
		p.quitting.Store(true)
	}
	close(p.jobs)
	p.cancel()
	p.workers.Wait()
	if drain {
		p.sealAll()
	}
	p.closeOpen()
}

func (p *pipeline) wakeUploader() {
	select {
	case p.uploadWake <- struct{}{}:
	default:
	}
	select {
	case p.stageWake <- struct{}{}:
	default:
	}
}

// recover rebuilds state after a restart: open bundles continue at their
// committed length and leftover spools become active sessions again.
func (p *pipeline) recover() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := p.store.ResetUploading(ctx, p.node); err != nil {
		return err
	}
	rows, err := p.store.OpenBundles(ctx, p.node)
	if err != nil {
		return err
	}
	today := p.day(time.Now())
	for _, row := range rows {
		if row.StageBucketID != nil {
			if err := p.store.(*Store).closeStagedBundle(ctx, row.ID); err != nil {
				return err
			}
			continue
		}
		entries, err := p.store.BundleEntries(ctx, row.ID)
		if err != nil {
			return err
		}
		var z archiveAppender
		if strings.HasSuffix(row.FileName, ".jsonl") {
			z, err = reopenJSONL(row.LocalPath, row.SizeBytes, len(entries))
		} else {
			z, err = reopenZip(row.LocalPath, row.SizeBytes, entries)
		}
		if err != nil {
			_ = p.store.MarkBroken(ctx, row.ID, "本地归档文件丢失或损坏："+err.Error())
			continue
		}
		b := &bundle{row: row, writer: z}
		b.size.Store(z.Size())
		b.entries.Store(int64(z.Count()))
		if !strings.HasSuffix(row.FileName, ".jsonl") {
			// Finish legacy ZIPs without appending new sessions. The upload
			// worker converts their committed entries to JSONL.
			p.sealLocked(b)
			continue
		}
		key := row.Day + "/" + row.ModelKey
		b.mapKey = key
		if old := p.bundles[key]; old != nil {
			old.mu.Lock()
			p.sealLocked(old)
			old.mu.Unlock()
		}
		p.bundles[key] = b
	}
	p.sealBefore(today)
	files, _ := filepath.Glob(filepath.Join(p.spoolDir(), "*.spool"))
	sort.Strings(files)
	for _, path := range files {
		header, records, err := scanSpool(path)
		if err != nil || len(records) == 0 {
			_ = os.Remove(path)
			continue
		}
		info, _ := os.Stat(path)
		s := &sessionState{header: header, path: path, count: len(records), lastAt: records[len(records)-1].at}
		if info != nil {
			s.bytes = info.Size()
		}
		if header.Ephemeral || header.Key == "" {
			p.push(flushJob{path: path})
			continue
		}
		// Names sort by creation time, so an older spool of the same session
		// (a rotated part) is flushed and the newest stays active.
		if old := p.sessions[header.Key]; old != nil {
			p.push(flushJob{path: old.path})
		}
		p.sessions[header.Key] = s
	}
	p.active.Store(int64(len(p.sessions)))
	return nil
}

type openBundleView struct {
	ID       int64  `json:"id"`
	Day      string `json:"day"`
	ModelKey string `json:"model_key"`
	FileName string `json:"file_name"`
	Size     int64  `json:"size_bytes"`
	Entries  int64  `json:"entry_count"`
}

func (p *pipeline) openBundles() []openBundleView {
	p.bundlesMu.Lock()
	defer p.bundlesMu.Unlock()
	out := make([]openBundleView, 0, len(p.bundles))
	for _, b := range p.bundles {
		out = append(out, openBundleView{ID: b.row.ID, Day: b.row.Day, ModelKey: b.row.ModelKey, FileName: b.row.FileName, Size: b.size.Load(), Entries: b.entries.Load()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].FileName < out[j].FileName })
	return out
}

// RemoveLast undoes the most recent Append (its DB commit failed).
func (z *zipAppender) RemoveLast() {
	if len(z.entries) == 0 {
		return
	}
	last := z.entries[len(z.entries)-1]
	z.entries = z.entries[:len(z.entries)-1]
	_ = z.f.Truncate(last.Offset)
	z.size = last.Offset
}

var errNoStorage = errors.New("尚未配置存储桶")
