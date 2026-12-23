package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/buserr"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/encrypt"
	"gorm.io/gorm"
)

// Model router: an OpenAI compatible data plane on its own listener.
//
//   POST /v1/chat/completions, /v1/completions, /v1/embeddings, ...
//   GET  /v1/models
//
// Callers (new-api, VPS services) authenticate with a consumer key. The
// request body is read once (bounded) to find "model"; the upstream is
// picked by a load score from live engine metrics and in-flight counts,
// and the response is streamed back unbuffered (SSE friendly). Failures
// before the first response byte are retried on another instance and feed
// a small circuit breaker that ejects an instance for a while.

const (
	computeSettingRouter = "ComputeRouter"
	computeMaxBody       = 32 << 20
	computeEjectAfter    = 3
	computeEjectFor      = 30 * time.Second
	computeUsageFlush    = 10 * time.Second
	// computeRouterCacheTTL: age after which the instance / consumer cache
	// is reloaded in the background.
	computeRouterCacheTTL = 5 * time.Second
)

type computeRouterConf struct {
	Enabled           bool   `json:"enabled"`
	Listen            string `json:"listen"`
	MaxRetries        int    `json:"maxRetries"`
	RequestTimeout    int    `json:"requestTimeout"`
	LogRetentionHours int    `json:"logRetentionHours"`
}

type computeRouterSrv struct {
	mu      sync.Mutex
	srv     *http.Server
	conf    computeRouterConf
	running bool
	lastErr string

	reloadMu  sync.Mutex   // one cache reload at a time
	reloading atomic.Bool  // a background reload is running
	triedAt   atomic.Int64 // unix ms of the last reload attempt
	cacheMu   sync.RWMutex
	cacheAt   time.Time
	insts     []model.ComputeInstance
	consumers map[string]model.ComputeConsumer // keyHash -> consumer
	keys      map[uint]string                  // instance id -> upstream key

	rlMu sync.Mutex
	rl   map[uint]*computeBucket

	usageMu sync.Mutex
	usage   map[uint]*computeUsage

	// live is the config read by requests; r.mu is held while the
	// listener restarts (up to 10 s) and must not be on the request path.
	live atomic.Pointer[computeRouterConf]
}

func (r *computeRouterSrv) liveConf() computeRouterConf {
	if c := r.live.Load(); c != nil {
		return *c
	}
	return computeDefaultRouterConf()
}

type computeBucket struct {
	tokens float64
	last   time.Time
}

type computeUsage struct {
	req, fail, prompt, completion int64
	last                          time.Time
}

var computeRouter = &computeRouterSrv{rl: map[uint]*computeBucket{}, usage: map[uint]*computeUsage{}}
var computeRouterDirty atomic.Bool

func computeRouterInvalidate() { computeRouterDirty.Store(true) }

func computeDefaultRouterConf() computeRouterConf {
	return computeRouterConf{Enabled: false, Listen: "0.0.0.0:18080", MaxRetries: 1, RequestTimeout: 600, LogRetentionHours: computeLogDefaultHours}
}

func computeLoadRouterConf() computeRouterConf {
	conf := computeDefaultRouterConf()
	if v, err := settingRepo.GetValueByKey(computeSettingRouter); err == nil && v != "" {
		_ = json.Unmarshal([]byte(v), &conf)
	}
	if conf.RequestTimeout <= 0 {
		conf.RequestTimeout = 600
	}
	return conf
}

// computeRouterApply (re)starts or stops the listener to match settings.
func computeRouterApply() error {
	conf := computeLoadRouterConf()
	computeSetLogRetention(conf.LogRetentionHours)
	r := computeRouter
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.srv != nil && (!conf.Enabled || conf.Listen != r.conf.Listen) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = r.srv.Shutdown(ctx)
		cancel()
		r.srv, r.running = nil, false
	}
	r.conf = conf
	live := conf
	r.live.Store(&live)
	if !conf.Enabled || r.srv != nil {
		return nil
	}
	ln, err := net.Listen("tcp", conf.Listen)
	if err != nil {
		r.lastErr = err.Error()
		return err
	}
	srv := &http.Server{Handler: http.HandlerFunc(r.serve), ReadHeaderTimeout: 15 * time.Second, IdleTimeout: 120 * time.Second}
	r.srv, r.running, r.lastErr = srv, true, ""
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			global.LOG.Errorf("compute router stopped: %v", err)
			r.mu.Lock()
			r.running, r.lastErr = false, err.Error()
			r.mu.Unlock()
		}
	}()
	global.LOG.Infof("compute model router listening on %s", conf.Listen)
	return nil
}

// refresh keeps the instance / consumer cache current without putting the
// database on the request path: the periodic reload runs in the
// background while requests keep using the previous cache. Only the first
// load and an explicit invalidation (a key, consumer or instance was
// changed) reload synchronously, so such changes take effect at once.
func (r *computeRouterSrv) refresh() {
	r.cacheMu.RLock()
	at := r.cacheAt
	r.cacheMu.RUnlock()
	if at.IsZero() || computeRouterDirty.Load() {
		r.reloadMu.Lock()
		defer r.reloadMu.Unlock()
		r.cacheMu.RLock()
		at = r.cacheAt
		r.cacheMu.RUnlock()
		// Another request may have reloaded while this one waited.
		if at.IsZero() || computeRouterDirty.Load() {
			r.reload()
		}
		return
	}
	tried := time.UnixMilli(r.triedAt.Load())
	if time.Since(at) < computeRouterCacheTTL || time.Since(tried) < computeRouterCacheTTL ||
		!r.reloading.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer r.reloading.Store(false)
		defer func() {
			if e := recover(); e != nil {
				global.LOG.Errorf("compute router reload panic: %v", e)
			}
		}()
		r.reloadMu.Lock()
		defer r.reloadMu.Unlock()
		r.reload()
	}()
}

// reload reads instances and consumers; callers hold reloadMu.
func (r *computeRouterSrv) reload() {
	// Clear the flag before reading: an invalidation that arrives during
	// the read sets it again and is not lost. On a database error the
	// previous cache is kept and the next background attempt waits one TTL
	// (triedAt), so a broken database is not hit by every request.
	computeRouterDirty.Store(false)
	r.triedAt.Store(time.Now().UnixMilli())
	insts, err := repo.ComputeInstanceRepo.List()
	if err != nil {
		global.LOG.Errorf("compute router reload instances: %v", err)
		return
	}
	// A failed read must not replace the consumers with an empty set:
	// that would reject every key until the next reload.
	cons, err := repo.ComputeConsumerRepo.List()
	if err != nil {
		global.LOG.Errorf("compute router reload consumers: %v", err)
		return
	}
	cm := make(map[string]model.ComputeConsumer, len(cons))
	for _, c := range cons {
		cm[c.KeyHash] = c
	}
	keys := map[uint]string{}
	for _, in := range insts {
		keys[in.ID] = computeInstanceKey(in)
	}
	r.cacheMu.Lock()
	r.insts, r.consumers, r.keys, r.cacheAt = insts, cm, keys, time.Now()
	r.cacheMu.Unlock()
}

func computeHashKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func computeRandomKey(prefix string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

func computeEncrypt(s string) (string, error) { return encrypt.StringEncrypt(s) }

func computeWriteErr(w http.ResponseWriter, code int, typ, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"error": map[string]string{"message": msg, "type": typ}})
}

func (r *computeRouterSrv) auth(req *http.Request) (model.ComputeConsumer, bool) {
	key := computeRequestKey(req)
	if key == "" {
		return model.ComputeConsumer{}, false
	}
	r.cacheMu.RLock()
	c, ok := r.consumers[computeHashKey(key)]
	r.cacheMu.RUnlock()
	return c, ok && c.Enabled
}

func (r *computeRouterSrv) allow(c model.ComputeConsumer) bool {
	if c.RPM <= 0 {
		return true
	}
	r.rlMu.Lock()
	defer r.rlMu.Unlock()
	b := r.rl[c.ID]
	now := time.Now()
	if b == nil {
		b = &computeBucket{tokens: float64(c.RPM), last: now}
		r.rl[c.ID] = b
	}
	b.tokens = math.Min(float64(c.RPM), b.tokens+now.Sub(b.last).Minutes()*float64(c.RPM))
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func computeModelAllowed(c model.ComputeConsumer, m string) bool {
	if strings.TrimSpace(c.AllowedModels) == "" {
		return true
	}
	for _, a := range strings.Split(c.AllowedModels, ",") {
		if strings.TrimSpace(a) == m {
			return true
		}
	}
	return false
}

func (r *computeRouterSrv) serve(w http.ResponseWriter, req *http.Request) {
	if req.URL.Path == "/healthz" {
		_, _ = w.Write([]byte("ok"))
		return
	}
	// Browser based clients (web chat UIs fetching the model list) send a
	// CORS preflight without credentials: answer it before auth.
	computeSetCORS(w, req)
	if req.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	// Clients configured with the bare host call /models, /chat/completions.
	req.URL.Path = computeNormalizePath(req.URL.Path)
	r.refresh()
	clientIP := computeClientIP(req)
	// AI call guard: a blocked IP is refused before anything else is done.
	if blocked, reason := computeGuardCheck(clientIP, ""); blocked {
		computeSourceBlocked(clientIP, "")
		computeWriteErr(w, http.StatusForbidden, "blocked", "blocked by ai call guard: "+reason)
		return
	}
	c, ok := r.auth(req)
	if !ok {
		computeGuardObserve(dto.ComputeCallLog{Time: time.Now().UnixMilli(), Path: req.URL.Path,
			Status: http.StatusUnauthorized, ClientIP: clientIP, Error: "invalid api key"}, true)
		computeWriteErr(w, http.StatusUnauthorized, "invalid_api_key", "invalid api key")
		return
	}
	if blocked, reason := computeGuardCheck("", c.Name); blocked {
		computeSourceBlocked(clientIP, c.Name)
		computeWriteErr(w, http.StatusForbidden, "blocked", "this key is blocked by ai call guard: "+reason)
		return
	}
	if req.Method == http.MethodGet && req.URL.Path == "/v1/models" {
		r.listModels(w, c)
		return
	}
	if req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/v1/models/") {
		r.getModel(w, c, strings.TrimPrefix(req.URL.Path, "/v1/models/"))
		return
	}
	if !strings.HasPrefix(req.URL.Path, "/v1/") {
		computeWriteErr(w, http.StatusNotFound, "not_found", "unsupported path")
		return
	}
	start := time.Now()
	if !r.allow(c) {
		rl := dto.ComputeCallLog{Time: start.UnixMilli(), Consumer: c.Name, ConsumerID: c.ID, Path: req.URL.Path,
			Status: http.StatusTooManyRequests, Error: "rate limit exceeded", ClientIP: clientIP}
		computeCallLogs.add(rl)
		computeGuardObserve(rl, false)
		computeWriteErr(w, http.StatusTooManyRequests, "rate_limit", "rate limit exceeded")
		return
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, computeMaxBody+1))
	if err != nil || len(body) > computeMaxBody {
		computeWriteErr(w, http.StatusRequestEntityTooLarge, "invalid_request", "body too large")
		return
	}
	// The body is parsed once here; the stream usage option is injected
	// once for all attempts instead of re-parsing the body per retry.
	// JSON, multipart (audio transcription, image edits, video references)
	// and form bodies are understood.
	head, body, injected := computeParseRequest(req.Header.Get("Content-Type"), body)
	// Follow-up requests of an async job (GET /v1/videos/{id}, .../content,
	// DELETE ...) carry no model: they go to the instance that created it.
	var pinned *model.ComputeInstance
	if head.Model == "" || req.Method != http.MethodPost {
		if t, ok := computeTasks.lookup(req.URL.Path, req.URL.Query(), c.ID); ok {
			if head.Model == "" {
				head.Model = t.model
			}
			if t.model == head.Model {
				in, ok := r.pickByID(t.instID, head.Model)
				if !ok {
					computeWriteErr(w, http.StatusNotFound, "task_not_found", "the instance that ran this task is gone")
					return
				}
				pinned = &in
			}
		}
	}
	if head.Model == "" {
		computeWriteErr(w, http.StatusBadRequest, "invalid_request", "model is required")
		return
	}
	if !computeModelAllowed(c, head.Model) {
		computeWriteErr(w, http.StatusForbidden, "model_not_allowed", "model not allowed for this key")
		return
	}
	call := &computeCall{log: dto.ComputeCallLog{Time: start.UnixMilli(), Consumer: c.Name, ConsumerID: c.ID,
		Model: head.Model, Path: req.URL.Path, Stream: head.Stream, ClientIP: clientIP}}
	defer func() {
		call.log.LatencyMs = time.Since(start).Milliseconds()
		computeCallLogs.add(call.log)
		computeGuardObserve(call.log, false)
	}()
	tried := map[uint]bool{}
	conf := r.liveConf()
	var lastErr string
	for attempt := 0; attempt <= conf.MaxRetries; attempt++ {
		var in model.ComputeInstance
		if pinned != nil {
			// A job lives on one instance only: no retry elsewhere.
			if attempt > 0 {
				break
			}
			in = *pinned
		} else {
			var ok bool
			if in, ok = r.pick(head.Model, tried); !ok {
				break
			}
		}
		tried[in.ID] = true
		call.log.Retries = len(tried) - 1
		done, retryable, errMsg := r.forward(w, req, in, body, injected, conf, c, head.Stream, call, start)
		if done {
			return
		}
		lastErr = errMsg
		if !retryable {
			return
		}
	}
	r.addUsage(c.ID, 0, 0, true)
	if len(tried) == 0 {
		call.fail(http.StatusServiceUnavailable, "no healthy instance")
		computeWriteErr(w, http.StatusServiceUnavailable, "model_unavailable", "no healthy instance for model "+head.Model)
		return
	}
	call.fail(http.StatusBadGateway, lastErr)
	computeWriteErr(w, http.StatusBadGateway, "upstream_error", lastErr)
}

// computeCall is the call log entry of one router request.
type computeCall struct {
	log dto.ComputeCallLog
}

func (c *computeCall) fail(status int, msg string) {
	c.log.Status, c.log.Success, c.log.Error = status, false, computeTrim(msg, 300)
}

func computeClientIP(req *http.Request) string {
	if xf := req.Header.Get("X-Forwarded-For"); xf != "" {
		return strings.TrimSpace(strings.Split(xf, ",")[0])
	}
	if xr := req.Header.Get("X-Real-IP"); xr != "" {
		return xr
	}
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}

// computeLoadScore: the active requests of a replica, with queued ones
// weighing 4x, then the recent time to first token (every 500 ms counts
// like one running request, so a slow replica — e.g. one whose prefill
// competes with long prompts — gets less new traffic), then KV usage.
//
// The engine's running + waiting and the router's own in-flight count are
// two views of mostly the same requests (the engine view is sampled, the
// in-flight one is live), so the larger one is used instead of their sum:
// adding them punished a busy but strong replica twice for the same work.
// KV usage counts over its whole range so a replica with free cache wins
// ties, with an extra penalty once it is nearly full.
func computeLoadScore(m dto.ComputeEngineMetrics, inflight int64) float64 {
	active := m.Running + m.Waiting
	if f := float64(inflight); f > active {
		active = f
	}
	score := active + m.Waiting*3
	if m.TTFTMs > 0 {
		score += math.Min(m.TTFTMs/500, 20)
	}
	if m.KVUsage > 0 {
		score += math.Min(m.KVUsage, 1) * 10
	}
	if m.KVUsage > 0.9 {
		score += (m.KVUsage - 0.9) * 100
	}
	return score
}

// pick chooses an instance with the lowest load score among the healthy,
// routable ones; ties are broken randomly weighted by Weight.
func (r *computeRouterSrv) pick(modelName string, tried map[uint]bool) (model.ComputeInstance, bool) {
	r.cacheMu.RLock()
	insts := r.insts
	r.cacheMu.RUnlock()
	now := time.Now().UnixMilli()
	// Candidates are kept as indexes into the cache (no struct copies) and
	// the best score is found in one pass instead of sorting.
	type cand struct {
		idx   int
		score float64
	}
	var buf [16]cand
	cands := buf[:0]
	best := math.MaxFloat64
	for i := range insts {
		in := &insts[i]
		if in.ServedName != modelName || !in.RouteEnabled || in.Weight <= 0 || tried[in.ID] {
			continue
		}
		if in.Status != model.ComputeInstRunning && in.Status != model.ComputeInstUnknown {
			continue
		}
		st := computeState.inst(in.ID)
		if st.ejectUntil.Load() > now {
			continue
		}
		m := computeState.instMetrics(in.ID)
		if m.SampledAt > 0 && !m.Healthy {
			continue
		}
		score := (computeLoadScore(m, st.inflight.Load()) + 1) * 100 / float64(in.Weight)
		cands = append(cands, cand{i, score})
		best = min(best, score)
	}
	if len(cands) == 0 {
		return model.ComputeInstance{}, false
	}
	near := cands[:0]
	for _, c := range cands {
		if c.score <= best*1.1+0.01 {
			near = append(near, c)
		}
	}
	return insts[near[mrand.IntN(len(near))].idx], true
}

var computeUpstream = &http.Transport{
	Proxy:       nil,
	DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	// Long streams keep many connections busy per engine; beyond the idle
	// limit every finished request closes its connection and the next one
	// pays a new TCP handshake.
	MaxIdleConns:          1024,
	MaxIdleConnsPerHost:   256,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 0,
	DisableCompression:    true,
}

// computeCopyBufs reuses the 32 KB response copy buffers instead of
// allocating one per request.
var computeCopyBufs = sync.Pool{New: func() any {
	b := make([]byte, 32*1024)
	return &b
}}

var computeHopHeaders = []string{"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Content-Length"}

// forward returns done (response written), retryable (nothing written yet).
func (r *computeRouterSrv) forward(w http.ResponseWriter, req *http.Request, in model.ComputeInstance, body []byte,
	injected bool, conf computeRouterConf, c model.ComputeConsumer, stream bool, call *computeCall, start time.Time) (bool, bool, string) {
	st := computeState.inst(in.ID)
	st.inflight.Add(1)
	defer st.inflight.Add(-1)

	ctx, cancel := context.WithTimeout(req.Context(), time.Duration(conf.RequestTimeout)*time.Second)
	defer cancel()
	// One pool may hold engines serving the model under another name: the
	// client asks for the pool name, the engine must see its own.
	body = computeRewriteBody(body, req.Header.Get("Content-Type"), in)
	url := strings.TrimRight(in.Endpoint, "/") + req.URL.Path
	if req.URL.RawQuery != "" {
		url += "?" + req.URL.RawQuery
	}
	up, err := http.NewRequestWithContext(ctx, req.Method, url, bytes.NewReader(body))
	if err != nil {
		return false, false, err.Error()
	}
	for k, vs := range req.Header {
		if strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "x-api-key") {
			continue
		}
		for _, v := range vs {
			up.Header.Add(k, v)
		}
	}
	for _, h := range computeHopHeaders {
		up.Header.Del(h)
	}
	r.cacheMu.RLock()
	key := r.keys[in.ID]
	r.cacheMu.RUnlock()
	if key != "" {
		up.Header.Set("Authorization", "Bearer "+key)
	}
	up.ContentLength = int64(len(body))
	resp, err := computeUpstream.RoundTrip(up)
	if err != nil {
		r.fail(st)
		if req.Context().Err() != nil {
			return true, false, "client gone"
		}
		return false, true, fmt.Sprintf("%s: %v", in.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		r.fail(st)
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return false, true, fmt.Sprintf("%s: http %d %s", in.Name, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	st.failStreak.Store(0)
	for k, vs := range resp.Header {
		for _, v := range vs {
			w.Header().Add(k, v)
		}
	}
	for _, h := range computeHopHeaders {
		w.Header().Del(h)
	}
	w.Header().Set("X-Upstream-Instance", in.Name)
	w.WriteHeader(resp.StatusCode)
	call.log.Instance, call.log.Status = in.Name, resp.StatusCode
	usage := &computeUsageSniffer{}
	errTail := &computeErrTail{on: resp.StatusCode >= 400}
	task := &computeTaskSniffer{on: resp.StatusCode < 400 && computeTaskTracked(req.Method, req.URL.Path, stream)}
	asr := &computeASRSniffer{on: resp.StatusCode < 400 && computeASRTracked(req.Method, req.URL.Path)}
	var filter *computeUsageFilter
	if injected && resp.StatusCode < 400 {
		filter = &computeUsageFilter{}
	}
	flusher, _ := w.(http.Flusher)
	bp := computeCopyBufs.Get().(*[]byte)
	defer computeCopyBufs.Put(bp)
	buf := *bp
	var readErr error
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if call.log.TTFTMs == 0 && stream {
				// First body byte of an SSE stream = the first token event.
				// A non-streamed (JSON) answer only starts once it is
				// complete, so its first byte is the full latency, not a
				// time to first token: it is left at 0 and not averaged.
				call.log.TTFTMs = max(time.Since(start).Milliseconds(), 1)
			}
			usage.feed(chunk)
			errTail.feed(chunk)
			task.feed(chunk)
			asr.feed(chunk)
			if filter != nil {
				chunk = filter.feed(chunk)
			}
			if len(chunk) > 0 {
				if _, werr := w.Write(chunk); werr != nil {
					break
				}
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				readErr = rerr
			}
			break
		}
	}
	if filter != nil {
		if rest := filter.flush(); len(rest) > 0 {
			_, _ = w.Write(rest)
		}
	}
	call.log.Success = resp.StatusCode < 400 && readErr == nil
	if call.log.Success && asr.on && usage.prompt == 0 && usage.completion == 0 {
		usage.prompt, usage.completion = asr.estimate(req.Header.Get("Content-Type"), body,
			resp.Header.Get("Content-Type"), resp.Header.Get("Content-Encoding"))
		call.log.TokensEstimated = true
	}
	call.log.PromptTokens, call.log.CompletionTokens = usage.prompt, usage.completion
	if call.log.Success && task.on && !task.overflow {
		computeTasks.remember(task.buf, in.ID, call.log.Model, c.ID)
	}
	switch {
	case resp.StatusCode >= 400:
		call.log.Error = computeTrim(errTail.String(), 300)
	case readErr != nil:
		call.log.Error = "stream interrupted: " + computeTrim(readErr.Error(), 200)
		if req.Context().Err() != nil {
			call.log.Error = "client closed the connection"
		}
	}
	r.addUsage(c.ID, usage.prompt, usage.completion, !call.log.Success)
	return true, false, ""
}

// computeErrTail keeps the first bytes of an error response body.
type computeErrTail struct {
	on  bool
	buf []byte
}

func (t *computeErrTail) feed(b []byte) {
	if !t.on || len(t.buf) >= 512 {
		return
	}
	t.buf = append(t.buf, b[:min(len(b), 512-len(t.buf))]...)
}

func (t *computeErrTail) String() string { return strings.TrimSpace(string(t.buf)) }

// computeRewriteModel replaces the top-level "model" of a JSON request body
// with the instance's upstream model name. Every other field, and its raw
// encoding (numbers, unicode, key order of nested objects), is kept as is.
// Bodies that are not a JSON object are returned untouched.
func computeRewriteModel(body []byte, in model.ComputeInstance) []byte {
	upstream := computeUpstreamModel(in)
	if upstream == in.ServedName {
		return body
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return body
	}
	if _, ok := obj["model"]; !ok {
		return body
	}
	name, err := json.Marshal(upstream)
	if err != nil {
		return body
	}
	obj["model"] = name
	out, err := json.Marshal(obj)
	if err != nil {
		return body
	}
	return out
}

// computeStreamUsage asks the engine to append a usage chunk to a stream
// (stream_options.include_usage), so streamed calls are counted too. A
// request that already sets stream_options is left as is; vLLM / SGLang
// send the usage as the last data chunk before [DONE].
func computeStreamUsage(body []byte) ([]byte, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(body, &obj); err != nil {
		return body, false
	}
	if _, ok := obj["stream_options"]; ok {
		return body, false
	}
	obj["stream_options"] = json.RawMessage(`{"include_usage":true}`)
	out, err := json.Marshal(obj)
	if err != nil {
		return body, false
	}
	return out, true
}

type computeReqHead struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
}

// computeParseBody reads model / stream from a request body in a single
// parse and, for a stream without stream_options, adds
// stream_options.include_usage by splicing it in after the opening brace:
// the rest of the body is forwarded byte for byte, with no re-encoding of
// a possibly large prompt.
func computeParseBody(body []byte) (computeReqHead, []byte, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(body, &obj) != nil {
		return computeReqHead{}, body, false
	}
	var head computeReqHead
	_ = json.Unmarshal(obj["model"], &head.Model)
	_ = json.Unmarshal(obj["stream"], &head.Stream)
	if !head.Stream {
		return head, body, false
	}
	if _, ok := obj["stream_options"]; ok {
		return head, body, false
	}
	i := bytes.IndexByte(body, '{')
	if i < 0 {
		return head, body, false
	}
	const opt = `"stream_options":{"include_usage":true}`
	out := make([]byte, 0, len(body)+len(opt)+1)
	out = append(out, body[:i+1]...)
	out = append(out, opt...)
	if len(obj) > 0 {
		out = append(out, ',')
	}
	out = append(out, body[i+1:]...)
	return head, out, true
}

// computeUsageFilter removes the usage-only SSE event ("choices": [] plus
// "usage") that the router asked for on behalf of a client that did not:
// some clients index choices[0] of every chunk. Events are passed through
// as soon as they are complete; only a partial event is held back.
type computeUsageFilter struct {
	pending []byte
}

var computeSSESep = []byte("\n\n")

func (f *computeUsageFilter) feed(b []byte) []byte {
	f.pending = append(f.pending, b...)
	var out []byte
	for {
		i := bytes.Index(f.pending, computeSSESep)
		if i < 0 {
			break
		}
		ev := f.pending[:i+2]
		if !computeUsageOnlyEvent(ev) {
			out = append(out, ev...)
		}
		f.pending = f.pending[i+2:]
	}
	return out
}

func (f *computeUsageFilter) flush() []byte {
	out := f.pending
	f.pending = nil
	return out
}

func computeUsageOnlyEvent(ev []byte) bool {
	if !bytes.Contains(ev, []byte(`"usage"`)) {
		return false
	}
	data := bytes.TrimSpace(ev)
	if !bytes.HasPrefix(data, []byte("data:")) {
		return false
	}
	var chunk struct {
		Choices []json.RawMessage `json:"choices"`
		Usage   json.RawMessage   `json:"usage"`
	}
	if json.Unmarshal(bytes.TrimSpace(data[5:]), &chunk) != nil {
		return false
	}
	return len(chunk.Choices) == 0 && len(chunk.Usage) > 0 && string(chunk.Usage) != "null"
}

func (r *computeRouterSrv) fail(st *computeInstState) {
	if st.failStreak.Add(1) >= computeEjectAfter {
		st.ejectUntil.Store(time.Now().Add(computeEjectFor).UnixMilli())
		st.failStreak.Store(0)
	}
}

func (r *computeRouterSrv) listModels(w http.ResponseWriter, c model.ComputeConsumer) {
	r.cacheMu.RLock()
	insts := r.insts
	r.cacheMu.RUnlock()
	// Always an array (never null): several clients reject "data": null.
	data := []map[string]interface{}{}
	for _, name := range computeVisibleModels(insts, c) {
		data = append(data, computeModelObject(name))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"object": "list", "data": data})
}

// getModel answers GET /v1/models/{id} (OpenAI "retrieve model"), used by
// some clients to validate a configured model.
func (r *computeRouterSrv) getModel(w http.ResponseWriter, c model.ComputeConsumer, id string) {
	r.cacheMu.RLock()
	insts := r.insts
	r.cacheMu.RUnlock()
	for _, name := range computeVisibleModels(insts, c) {
		if name == id {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(computeModelObject(name))
			return
		}
	}
	computeWriteErr(w, http.StatusNotFound, "model_not_found", "model not found")
}

// computeUsageSniffer finds the last "usage" object in a JSON or SSE body
// without buffering the whole response (keeps a short tail).
type computeUsageSniffer struct {
	tail               []byte
	prompt, completion int64
}

func (s *computeUsageSniffer) feed(b []byte) {
	s.tail = append(s.tail, b...)
	for {
		i := bytes.Index(s.tail, []byte(`"usage"`))
		if i < 0 {
			if len(s.tail) > 64 {
				s.tail = append([]byte(nil), s.tail[len(s.tail)-64:]...)
			}
			return
		}
		// The value of "usage" may hold nested objects (prompt_tokens_details,
		// completion_tokens_details), so take the whole balanced object
		// instead of stopping at the first '}'.
		k := i + len(`"usage"`)
		for k < len(s.tail) && (s.tail[k] == ' ' || s.tail[k] == ':' || s.tail[k] == '\t' || s.tail[k] == '\r' || s.tail[k] == '\n') {
			k++
		}
		if k >= len(s.tail) {
			s.keepFrom(i)
			return
		}
		if s.tail[k] != '{' {
			// "usage": null, or the word inside a string: skip it.
			s.tail = s.tail[k:]
			continue
		}
		end := computeJSONObjectEnd(s.tail[k:])
		if end < 0 {
			s.keepFrom(i)
			return
		}
		// Chat/completions report prompt_/completion_tokens; audio
		// transcriptions (OpenAI style) and the Responses API report
		// input_/output_tokens instead.
		var u struct {
			Prompt     int64 `json:"prompt_tokens"`
			Completion int64 `json:"completion_tokens"`
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
		}
		if json.Unmarshal(s.tail[k:k+end], &u) == nil {
			if u.Prompt == 0 && u.Completion == 0 {
				u.Prompt, u.Completion = u.Input, u.Output
			}
			if u.Prompt > 0 || u.Completion > 0 {
				s.prompt, s.completion = u.Prompt, u.Completion
			}
		}
		s.tail = s.tail[k+end:]
	}
}

// keepFrom holds back an incomplete usage object for the next chunk.
func (s *computeUsageSniffer) keepFrom(i int) {
	if len(s.tail)-i > 8192 {
		s.tail = nil
		return
	}
	s.tail = append([]byte(nil), s.tail[i:]...)
}

// computeJSONObjectEnd returns the length of the JSON object b starts with
// (b[0] == '{'), or -1 when it is not complete yet.
func computeJSONObjectEnd(b []byte) int {
	depth, inStr, esc := 0, false, false
	for i, c := range b {
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

func (r *computeRouterSrv) addUsage(id uint, prompt, completion int64, failed bool) {
	r.usageMu.Lock()
	defer r.usageMu.Unlock()
	u := r.usage[id]
	if u == nil {
		u = &computeUsage{}
		r.usage[id] = u
	}
	u.req++
	if failed {
		u.fail++
	}
	u.prompt += prompt
	u.completion += completion
	u.last = time.Now()
}

func computeUsageFlushLoop() {
	ticker := time.NewTicker(computeUsageFlush)
	defer ticker.Stop()
	for range ticker.C {
		computeUsageFlushOnce()
	}
}

// computeUsageFlushOnce writes one batch. A panic is contained here: the
// loop must keep running, otherwise the pending counters grow without
// bound and nothing is persisted any more.
func computeUsageFlushOnce() {
	defer func() {
		if e := recover(); e != nil {
			global.LOG.Errorf("compute usage flush panic: %v", e)
		}
	}()
	computeDaily.flush()
	r := computeRouter
	r.usageMu.Lock()
	batch := r.usage
	r.usage = map[uint]*computeUsage{}
	r.usageMu.Unlock()
	if len(batch) == 0 || global.DB == nil {
		return
	}
	// One transaction for all callers: a single commit (one fsync on
	// SQLite) instead of one per caller.
	err := global.DB.Transaction(func(tx *gorm.DB) error {
		for id, u := range batch {
			if err := tx.Model(&model.ComputeConsumer{}).Where("id = ?", id).Updates(map[string]interface{}{
				"requests":          computeExpr("requests + ?", u.req),
				"failures":          computeExpr("failures + ?", u.fail),
				"prompt_tokens":     computeExpr("prompt_tokens + ?", u.prompt),
				"completion_tokens": computeExpr("completion_tokens + ?", u.completion),
				"last_used_at":      u.last,
			}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		global.LOG.Errorf("compute consumer usage flush: %v", err)
		// Put the batch back so the counts are delayed, not lost.
		r.usageMu.Lock()
		for id, u := range batch {
			cur := r.usage[id]
			if cur == nil {
				r.usage[id] = u
				continue
			}
			cur.req += u.req
			cur.fail += u.fail
			cur.prompt += u.prompt
			cur.completion += u.completion
			if u.last.After(cur.last) {
				cur.last = u.last
			}
		}
		r.usageMu.Unlock()
	}
}

// ---- service methods ------------------------------------------------------

func (u *ComputeService) ListConsumers() ([]model.ComputeConsumer, error) {
	return repo.ComputeConsumerRepo.List(repo.WithComputeOrder("name asc"))
}

func (u *ComputeService) SaveConsumer(req dto.ComputeConsumerReq) (dto.ComputeConsumerKeyRes, error) {
	if dup, err := repo.ComputeConsumerRepo.Get(repo.WithByName(req.Name)); err == nil && dup.ID != req.ID {
		return dto.ComputeConsumerKeyRes{}, buserr.New("ErrRecordExist")
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	defer computeRouterInvalidate()
	if req.ID > 0 {
		return dto.ComputeConsumerKeyRes{ID: req.ID}, repo.ComputeConsumerRepo.Update(req.ID, map[string]interface{}{
			"name": req.Name, "allowed_models": req.AllowedModels, "rpm": req.RPM, "enabled": enabled, "remark": req.Remark})
	}
	key := computeRandomKey("sk-xp-")
	c := model.ComputeConsumer{Name: req.Name, KeyHash: computeHashKey(key), KeyHint: key[:9] + "…" + key[len(key)-4:],
		AllowedModels: req.AllowedModels, RPM: req.RPM, Enabled: enabled, Remark: req.Remark}
	if err := repo.ComputeConsumerRepo.Create(&c); err != nil {
		return dto.ComputeConsumerKeyRes{}, err
	}
	return dto.ComputeConsumerKeyRes{ID: c.ID, Key: key}, nil
}

func (u *ComputeService) ResetConsumerKey(id uint) (dto.ComputeConsumerKeyRes, error) {
	if _, err := repo.ComputeConsumerRepo.Get(repo.WithByID(id)); err != nil {
		return dto.ComputeConsumerKeyRes{}, buserr.New("ErrRecordNotFound")
	}
	key := computeRandomKey("sk-xp-")
	defer computeRouterInvalidate()
	return dto.ComputeConsumerKeyRes{ID: id, Key: key}, repo.ComputeConsumerRepo.Update(id, map[string]interface{}{
		"key_hash": computeHashKey(key), "key_hint": key[:9] + "…" + key[len(key)-4:]})
}

func (u *ComputeService) DeleteConsumer(id uint) error {
	defer computeRouterInvalidate()
	return repo.ComputeConsumerRepo.Delete(repo.WithByID(id))
}

func (u *ComputeService) GetRouterSetting() (dto.ComputeRouterSetting, error) {
	conf := computeLoadRouterConf()
	r := computeRouter
	r.mu.Lock()
	running, lastErr := r.running, r.lastErr
	r.mu.Unlock()
	return dto.ComputeRouterSetting{Enabled: conf.Enabled, Listen: conf.Listen, MaxRetries: conf.MaxRetries,
		RequestTimeout: conf.RequestTimeout, LogRetentionHours: int(computeLogRetention().Hours()), Running: running,
		Error: lastErr}, nil
}

func (u *ComputeService) UpdateRouterSetting(req dto.ComputeRouterSetting) error {
	if _, _, err := net.SplitHostPort(req.Listen); err != nil {
		return buserr.WithDetail("ErrInvalidParams", "listen", nil)
	}
	retention := req.LogRetentionHours
	if retention <= 0 {
		retention = computeLogDefaultHours
	}
	conf := computeRouterConf{Enabled: req.Enabled, Listen: req.Listen, MaxRetries: req.MaxRetries, RequestTimeout: req.RequestTimeout,
		LogRetentionHours: min(retention, computeLogMaxHours)}
	b, _ := json.Marshal(conf)
	if err := settingRepo.UpdateOrCreate(computeSettingRouter, string(b)); err != nil {
		return err
	}
	computeCallLogs.prune(time.Now())
	return computeRouterApply()
}
