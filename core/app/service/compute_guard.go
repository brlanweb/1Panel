package service

import (
	"encoding/json"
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

// AI call guard: a manual blocklist for the model router.
//
// Nothing is ever blocked automatically: a false positive would cut off a
// production service. Calls are only recorded, so an operator who spots an
// abnormal caller on the realtime screen can block its IP, CIDR or key.
// Blocks are enforced by the router itself before the request body is read,
// answered with 403 "blocked", so a blocked caller never reaches an upstream
// model. The block list is persisted in the settings table.

const (
	computeGuardSettingBans = "ComputeGuardBans"
	computeGuardMaxBans     = 20000
	computeGuardMaxEvents   = 300

	ComputeGuardReasonManual = "manual"

	computeGuardKindIP  = "ip"
	computeGuardKindKey = "key"
)

type computeGuardState struct {
	mu         sync.Mutex
	loaded     bool
	bans       map[string]*dto.ComputeGuardBan // "ip:1.2.3.4" | "key:<consumer>"
	events     []dto.ComputeGuardEvent
	day        string
	bannedDay  int
	blockedDay int
	dirty      bool
	geoReader  *maxminddb.Reader
	geoTried   time.Time
}

var computeGuard = &computeGuardState{
	bans: map[string]*dto.ComputeGuardBan{},
}

func computeGuardKey(kind, id string) string { return kind + ":" + id }

// ---- persistence -------------------------------------------------------

func (g *computeGuardState) load() {
	if g.loaded {
		return
	}
	// The guard sits on the router's request path: without a database
	// (tests, early startup) it stays off instead of failing requests, and
	// tries again on the next call.
	if global.DB == nil {
		return
	}
	g.loaded = true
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

// computeGuardObserve records one finished router call for the realtime
// screen (blocked calls are not observed). It never blocks anything.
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
	g.rollDay(time.Now())
	g.pushEvent(l, authFailed)
}

func (g *computeGuardState) prune(now int64) {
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
		Bans:  make([]dto.ComputeGuardBan, 0, len(g.bans)),
		Total: len(g.bans), BannedToday: g.bannedDay, BlockedToday: g.blockedDay,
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

func (u *ComputeService) BanGuard(req dto.ComputeGuardBanReq) error {
	g := computeGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	now := time.Now()
	g.rollDay(now)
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
		k := computeGuardKey(kind, target)
		if _, ok := g.bans[k]; !ok {
			g.bannedDay++
		}
		g.bans[k] = b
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
			g.dirty = true
		}
	}
	g.saveBans()
	return nil
}
