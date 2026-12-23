package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/global"
	"github.com/1Panel-dev/1Panel/core/utils/geo"
	"github.com/oschwald/maxminddb-golang"
)

// AI call guard: abnormal-call protection for the model router.
//
// Every request through the router is observed; per caller (API key) and per
// client IP the guard counts, inside a sliding window:
//
//   - authfail: requests with a missing / invalid / disabled key (key
//               guessing, leaked-key scanning) — counted per client IP;
//   - requests: all requests of one key or one IP (abuse / runaway loops);
//   - failures: failed calls (4xx/5xx from the router or upstream);
//   - tokens:   prompt + completion tokens (cost blow-up).
//
// Crossing a threshold blocks the IP or the key for BanMinutes. Blocks are
// enforced by the router itself before the request body is read, answered
// with 403 "blocked", so a blocked caller never reaches an upstream model.
// The config and the block list are persisted in the settings table.

const (
	computeGuardSettingConfig = "ComputeGuardConfig"
	computeGuardSettingBans   = "ComputeGuardBans"
	computeGuardMaxTracked    = 100000
	computeGuardMaxBans       = 20000
	computeGuardMaxEvents     = 300

	ComputeGuardReasonAuth     = "authfail"
	ComputeGuardReasonRequests = "requests"
	ComputeGuardReasonFailures = "failures"
	ComputeGuardReasonTokens   = "tokens"
	ComputeGuardReasonManual   = "manual"

	computeGuardKindIP  = "ip"
	computeGuardKindKey = "key"
)

type computeGuardHits struct {
	times []int64 // unix seconds, ascending
	vals  []int64 // weight per hit (1, or tokens)
	sum   int64
}

func (h *computeGuardHits) add(t, window, v int64) int64 {
	cut := 0
	for cut < len(h.times) && h.times[cut] <= t-window {
		h.sum -= h.vals[cut]
		cut++
	}
	h.times = append(h.times[cut:], t)
	h.vals = append(h.vals[cut:], v)
	h.sum += v
	// Bound memory for one hot caller: fold the oldest half into one entry.
	if len(h.times) > 4096 {
		half := len(h.times) / 2
		var folded int64
		for _, x := range h.vals[:half] {
			folded += x
		}
		h.times = append([]int64{h.times[half-1]}, h.times[half:]...)
		h.vals = append([]int64{folded}, h.vals[half:]...)
	}
	return h.sum
}

type computeGuardTrack struct {
	last     int64
	authFail computeGuardHits
	requests computeGuardHits
	failures computeGuardHits
	tokens   computeGuardHits
	model    string
	consumer string
}

type computeGuardState struct {
	mu         sync.Mutex
	loaded     bool
	cfg        dto.ComputeGuardConfig
	allowNets  []netip.Prefix
	bans       map[string]*dto.ComputeGuardBan // "ip:1.2.3.4" | "key:<consumer>"
	tracks     map[string]*computeGuardTrack
	events     []dto.ComputeGuardEvent
	day        string
	bannedDay  int
	blockedDay int
	lastPrune  int64
	dirty      bool
	geoReader  *maxminddb.Reader
	geoTried   time.Time
}

var computeGuard = &computeGuardState{
	bans:   map[string]*dto.ComputeGuardBan{},
	tracks: map[string]*computeGuardTrack{},
}

func computeGuardDefaultConfig() dto.ComputeGuardConfig {
	return dto.ComputeGuardConfig{
		Enable:      false,
		Window:      600,
		MaxAuthFail: 10,
		MaxRequests: 0,
		MaxFailures: 50,
		MaxTokens:   0,
		BanMinutes:  60,
		Whitelist:   []string{},
	}
}

func computeGuardKey(kind, id string) string { return kind + ":" + id }

// ---- persistence -------------------------------------------------------

func (g *computeGuardState) load() {
	if g.loaded {
		return
	}
	g.cfg = computeGuardDefaultConfig()
	// The guard sits on the router's request path: without a database
	// (tests, early startup) it stays off instead of failing requests, and
	// tries again on the next call.
	if global.DB == nil {
		return
	}
	g.loaded = true
	if v, err := settingRepo.GetValueByKey(computeGuardSettingConfig); err == nil && v != "" {
		var cfg dto.ComputeGuardConfig
		if json.Unmarshal([]byte(v), &cfg) == nil {
			g.cfg = cfg
		}
	}
	if g.cfg.Whitelist == nil {
		g.cfg.Whitelist = []string{}
	}
	g.compile()
	if v, err := settingRepo.GetValueByKey(computeGuardSettingBans); err == nil && v != "" {
		var bans []dto.ComputeGuardBan
		if json.Unmarshal([]byte(v), &bans) == nil {
			for i := range bans {
				b := bans[i]
				g.bans[computeGuardKey(b.Kind, b.Target)] = &b
			}
		}
	}
}

func (g *computeGuardState) saveBans() {
	if !g.dirty || global.DB == nil {
		return
	}
	g.dirty = false
	list := make([]dto.ComputeGuardBan, 0, len(g.bans))
	for _, b := range g.bans {
		list = append(list, *b)
	}
	data, _ := json.Marshal(list)
	if err := settingRepo.UpdateOrCreate(computeGuardSettingBans, string(data)); err != nil && global.LOG != nil {
		global.LOG.Errorf("ai call guard: save blocks failed: %v", err)
	}
}

func (g *computeGuardState) compile() {
	g.allowNets = g.allowNets[:0]
	for _, item := range g.cfg.Whitelist {
		if p, ok := computeGuardParseTarget(item); ok {
			g.allowNets = append(g.allowNets, p)
		}
	}
}

func computeGuardParseTarget(item string) (netip.Prefix, bool) {
	item = strings.TrimSpace(item)
	if item == "" {
		return netip.Prefix{}, false
	}
	if strings.Contains(item, "/") {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			return netip.Prefix{}, false
		}
		return p.Masked(), true
	}
	a, err := netip.ParseAddr(item)
	if err != nil {
		return netip.Prefix{}, false
	}
	a = a.Unmap()
	return netip.PrefixFrom(a, a.BitLen()), true
}

func (g *computeGuardState) ipExempt(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return true
	}
	a = a.Unmap()
	if a.IsLoopback() || a.IsUnspecified() {
		return true
	}
	for _, p := range g.allowNets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ---- enforcement -------------------------------------------------------

// computeGuardCheck is called by the router before serving a request. It
// returns a non-empty reason when the client IP or the key is blocked.
func computeGuardCheck(ip, consumer string) (blocked bool, reason string) {
	defer func() {
		if r := recover(); r != nil {
			blocked, reason = false, ""
			if global.LOG != nil {
				global.LOG.Errorf("ai call guard check panic: %v", r)
			}
		}
	}()
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	now := time.Now().Unix()
	g.rollDay(time.Now())
	for _, k := range []string{computeGuardKey(computeGuardKindIP, ip), computeGuardKey(computeGuardKindKey, consumer)} {
		if strings.HasSuffix(k, ":") {
			continue
		}
		b, ok := g.bans[k]
		if !ok {
			continue
		}
		if b.ExpireAt > 0 && b.ExpireAt <= now {
			delete(g.bans, k)
			g.dirty = true
			continue
		}
		b.Blocked++
		g.blockedDay++
		return true, b.Reason
	}
	// CIDR blocks (manual) for IPs.
	if a, err := netip.ParseAddr(ip); err == nil {
		a = a.Unmap()
		for k, b := range g.bans {
			if b.Kind != computeGuardKindIP || !strings.Contains(b.Target, "/") {
				continue
			}
			if p, ok := computeGuardParseTarget(b.Target); ok && p.Contains(a) {
				if b.ExpireAt > 0 && b.ExpireAt <= now {
					delete(g.bans, k)
					g.dirty = true
					continue
				}
				b.Blocked++
				g.blockedDay++
				return true, b.Reason
			}
		}
	}
	return false, ""
}

// computeGuardObserve feeds one finished router call (blocked calls are not
// observed: they are already handled).
func computeGuardObserve(l dto.ComputeCallLog, authFailed bool) {
	defer func() {
		if r := recover(); r != nil && global.LOG != nil {
			global.LOG.Errorf("ai call guard observe panic: %v", r)
		}
	}()
	computeSourceObserve(l, authFailed)
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	nowT := time.Now()
	g.rollDay(nowT)
	g.pushEvent(l, authFailed)
	cfg := g.cfg
	if !cfg.Enable {
		return
	}
	now := nowT.Unix()
	window := int64(cfg.Window)
	ts := l.Time / 1000
	if ts <= now-window {
		return
	}
	tokens := l.PromptTokens + l.CompletionTokens
	if l.TokensEstimated {
		tokens = 0 // never ban on an estimate
	}
	failed := !l.Success

	// Per IP: auth failures, requests, failures, tokens.
	if !g.ipExempt(l.ClientIP) {
		k := computeGuardKey(computeGuardKindIP, l.ClientIP)
		tr := g.track(k, now)
		tr.last, tr.model, tr.consumer = ts, l.Model, l.Consumer
		reason, hits := "", int64(0)
		if authFailed && cfg.MaxAuthFail > 0 {
			if n := tr.authFail.add(ts, window, 1); n >= int64(cfg.MaxAuthFail) {
				reason, hits = ComputeGuardReasonAuth, n
			}
		}
		if reason == "" && !authFailed {
			reason, hits = g.thresholds(tr, cfg, ts, window, failed, tokens)
		}
		if reason != "" {
			g.ban(computeGuardKindIP, l.ClientIP, reason, hits, l, nowT)
		}
	}
	// Per key: requests, failures, tokens (a leaked key used from many IPs).
	if !authFailed && l.Consumer != "" {
		k := computeGuardKey(computeGuardKindKey, l.Consumer)
		tr := g.track(k, now)
		tr.last, tr.model, tr.consumer = ts, l.Model, l.Consumer
		if reason, hits := g.thresholds(tr, cfg, ts, window, failed, tokens); reason != "" {
			g.ban(computeGuardKindKey, l.Consumer, reason, hits, l, nowT)
		}
	}
	if now-g.lastPrune > 60 {
		g.prune(now)
	}
}

func (g *computeGuardState) thresholds(tr *computeGuardTrack, cfg dto.ComputeGuardConfig, ts, window int64, failed bool, tokens int64) (string, int64) {
	if cfg.MaxRequests > 0 {
		if n := tr.requests.add(ts, window, 1); n >= int64(cfg.MaxRequests) {
			return ComputeGuardReasonRequests, n
		}
	}
	if failed && cfg.MaxFailures > 0 {
		if n := tr.failures.add(ts, window, 1); n >= int64(cfg.MaxFailures) {
			return ComputeGuardReasonFailures, n
		}
	}
	if tokens > 0 && cfg.MaxTokens > 0 {
		if n := tr.tokens.add(ts, window, tokens); n >= cfg.MaxTokens {
			return ComputeGuardReasonTokens, n
		}
	}
	return "", 0
}

func (g *computeGuardState) track(k string, now int64) *computeGuardTrack {
	tr := g.tracks[k]
	if tr == nil {
		if len(g.tracks) >= computeGuardMaxTracked {
			g.prune(now)
			if len(g.tracks) >= computeGuardMaxTracked {
				g.tracks = map[string]*computeGuardTrack{}
			}
		}
		tr = &computeGuardTrack{}
		g.tracks[k] = tr
	}
	return tr
}

func (g *computeGuardState) ban(kind, target, reason string, hits int64, l dto.ComputeCallLog, now time.Time) {
	k := computeGuardKey(kind, target)
	if _, ok := g.bans[k]; ok || len(g.bans) >= computeGuardMaxBans {
		return
	}
	b := &dto.ComputeGuardBan{Kind: kind, Target: target, Reason: reason, Hits: hits,
		Model: l.Model, Consumer: l.Consumer, ClientIP: l.ClientIP, BannedAt: now.Unix()}
	if g.cfg.BanMinutes > 0 {
		b.ExpireAt = now.Add(time.Duration(g.cfg.BanMinutes) * time.Minute).Unix()
	}
	if kind == computeGuardKindIP {
		b.LocZh, b.LocEn = g.locName(target)
	}
	g.bans[k] = b
	delete(g.tracks, k)
	g.bannedDay++
	g.dirty = true
	if global.LOG != nil {
		global.LOG.Infof("ai call guard: blocked %s %s (%s, %d in %ds)", kind, target, reason, hits, g.cfg.Window)
	}
}

func (g *computeGuardState) prune(now int64) {
	g.lastPrune = now
	window := int64(g.cfg.Window)
	if window <= 0 {
		window = 600
	}
	for k, tr := range g.tracks {
		if tr.last <= now-window {
			delete(g.tracks, k)
		}
	}
	for k, b := range g.bans {
		if b.ExpireAt > 0 && b.ExpireAt <= now {
			delete(g.bans, k)
			g.dirty = true
		}
	}
}

func (g *computeGuardState) rollDay(now time.Time) {
	if day := now.Format("2006-01-02"); day != g.day {
		g.day, g.bannedDay, g.blockedDay = day, 0, 0
	}
}

func (g *computeGuardState) pushEvent(l dto.ComputeCallLog, authFailed bool) {
	g.events = append(g.events, dto.ComputeGuardEvent{Time: l.Time, Consumer: l.Consumer, Model: l.Model,
		ClientIP: l.ClientIP, Status: l.Status, Success: l.Success, AuthFailed: authFailed,
		Tokens: l.PromptTokens + l.CompletionTokens, LatencyMs: l.LatencyMs})
	if len(g.events) > computeGuardMaxEvents+50 {
		g.events = append([]dto.ComputeGuardEvent(nil), g.events[len(g.events)-computeGuardMaxEvents:]...)
	}
}

func (g *computeGuardState) locName(ip string) (string, string) {
	if g.geoReader == nil && (g.geoTried.IsZero() || time.Since(g.geoTried) > 5*time.Minute) {
		g.geoTried = time.Now()
		if r, err := geo.NewGeo(); err == nil {
			g.geoReader = r
		}
	}
	if g.geoReader == nil {
		return "", ""
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return "", ""
	}
	if parsed.IsPrivate() || parsed.IsLoopback() {
		return "内网", "Private network"
	}
	var res geo.LocationRes
	if err := g.geoReader.Lookup(parsed, &res); err != nil {
		return "", ""
	}
	zh := strings.TrimSpace(res.Country.Zh + " " + res.Province.Zh)
	en := strings.TrimSpace(res.Country.En + " " + res.Province.En)
	return zh, en
}

// computeGuardJanitor saves blocks and drops expired state periodically.
func computeGuardJanitor() {
	defer func() {
		if r := recover(); r != nil && global.LOG != nil {
			global.LOG.Errorf("ai call guard janitor stopped: %v", r)
		}
	}()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		g := computeGuard
		g.mu.Lock()
		g.load()
		g.prune(time.Now().Unix())
		g.saveBans()
		g.mu.Unlock()
	}
}

// ---- service API -------------------------------------------------------

func (u *ComputeService) GetGuard() dto.ComputeGuardInfo {
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	g.rollDay(time.Now())
	res := dto.ComputeGuardInfo{
		Config: g.cfg, Bans: make([]dto.ComputeGuardBan, 0, len(g.bans)),
		Total: len(g.bans), BannedToday: g.bannedDay, BlockedToday: g.blockedDay,
	}
	if res.Config.Whitelist == nil {
		res.Config.Whitelist = []string{}
	}
	for _, b := range g.bans {
		res.Bans = append(res.Bans, *b)
	}
	sort.Slice(res.Bans, func(i, j int) bool { return res.Bans[i].BannedAt > res.Bans[j].BannedAt })
	if len(res.Bans) > 2000 {
		res.Bans = res.Bans[:2000]
	}
	return res
}

func (u *ComputeService) UpdateGuard(req dto.ComputeGuardConfig) error {
	clean := make([]string, 0, len(req.Whitelist))
	seen := map[string]bool{}
	for _, it := range req.Whitelist {
		it = strings.TrimSpace(it)
		if it == "" || seen[it] {
			continue
		}
		if _, ok := computeGuardParseTarget(it); !ok {
			return fmt.Errorf("invalid whitelist entry: %s", it)
		}
		seen[it] = true
		clean = append(clean, it)
	}
	if len(clean) > 5000 {
		return errors.New("too many whitelist entries (max 5000)")
	}
	req.Whitelist = clean
	if req.Window < 10 {
		req.Window = 10
	}
	data, _ := json.Marshal(req)
	if err := settingRepo.UpdateOrCreate(computeGuardSettingConfig, string(data)); err != nil {
		return err
	}
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	g.cfg = req
	g.compile()
	g.tracks = map[string]*computeGuardTrack{}
	for k, b := range g.bans {
		if b.Kind == computeGuardKindIP && b.Reason != ComputeGuardReasonManual && g.ipExempt(b.Target) {
			delete(g.bans, k)
			g.dirty = true
		}
	}
	g.saveBans()
	return nil
}

func (u *ComputeService) BanGuard(req dto.ComputeGuardBanReq) error {
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	now := time.Now()
	for _, raw := range req.Targets {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		kind := req.Kind
		target := raw
		if kind == computeGuardKindIP {
			p, ok := computeGuardParseTarget(raw)
			if !ok {
				return fmt.Errorf("invalid IP or CIDR: %s", raw)
			}
			if p.Bits() < 8 && p.Addr().Is4() || p.Bits() < 32 && p.Addr().Is6() {
				return fmt.Errorf("range too wide: %s", raw)
			}
			if p.Bits() == p.Addr().BitLen() {
				target = p.Addr().String()
			} else {
				target = p.String()
			}
		}
		if len(g.bans) >= computeGuardMaxBans {
			break
		}
		b := &dto.ComputeGuardBan{Kind: kind, Target: target, Reason: ComputeGuardReasonManual, BannedAt: now.Unix()}
		if req.Minutes > 0 {
			b.ExpireAt = now.Add(time.Duration(req.Minutes) * time.Minute).Unix()
		}
		if kind == computeGuardKindIP && !strings.Contains(target, "/") {
			b.LocZh, b.LocEn = g.locName(target)
		}
		g.bans[computeGuardKey(kind, target)] = b
		g.dirty = true
	}
	g.saveBans()
	return nil
}

func (u *ComputeService) UnbanGuard(req dto.ComputeGuardUnbanReq) error {
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	for _, t := range req.Targets {
		k := computeGuardKey(t.Kind, strings.TrimSpace(t.Target))
		if _, ok := g.bans[k]; ok {
			delete(g.bans, k)
			delete(g.tracks, k)
			g.dirty = true
		}
	}
	g.saveBans()
	return nil
}
