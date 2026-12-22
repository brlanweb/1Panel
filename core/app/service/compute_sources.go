package service

import (
	"context"
	"io"
	"net"
	"net/http"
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

// Call sources of the model router, for the realtime screen: per client IP
// and per minute, kept for the last hour in memory only. Every request is
// counted, including the ones refused for a wrong key or by the guard, so
// key guessing and blocked callers show up as sources too.

const (
	computeSourceMinutes      = 60
	computeSourceMaxPerMinute = 5000 // distinct IPs per minute
	computeSourceMaxSet       = 16   // keys / models remembered per IP
	computeSourceTop          = 60
	computeSourceMaxLocate    = 5000
)

type computeSourceAgg struct {
	req, fail, authFail, blocked, tokens int64
	keys, models                         map[string]struct{}
	last                                 int64 // unix ms
}

type computeSourceStore struct {
	mu      sync.Mutex
	minutes map[int64]map[string]*computeSourceAgg
}

var computeSources = &computeSourceStore{minutes: map[int64]map[string]*computeSourceAgg{}}

func computeSourceAddSet(set *map[string]struct{}, v string) {
	if v == "" {
		return
	}
	if *set == nil {
		*set = map[string]struct{}{}
	}
	if len(*set) < computeSourceMaxSet {
		(*set)[v] = struct{}{}
	}
}

// slot returns the aggregate of ip in the minute of ts; nil when the minute
// is full. The caller holds s.mu.
func (s *computeSourceStore) slot(ts int64, ip string) *computeSourceAgg {
	minute := ts / 60000
	m := s.minutes[minute]
	if m == nil {
		m = map[string]*computeSourceAgg{}
		s.minutes[minute] = m
		for k := range s.minutes {
			if k < minute-computeSourceMinutes {
				delete(s.minutes, k)
			}
		}
	}
	a := m[ip]
	if a == nil {
		if len(m) >= computeSourceMaxPerMinute {
			return nil
		}
		a = &computeSourceAgg{}
		m[ip] = a
	}
	if ts > a.last {
		a.last = ts
	}
	return a
}

// computeSourceObserve counts one finished (or key-refused) router call.
func computeSourceObserve(l dto.ComputeCallLog, authFailed bool) {
	if l.ClientIP == "" {
		return
	}
	ts := l.Time
	if ts <= 0 {
		ts = time.Now().UnixMilli()
	}
	s := computeSources
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.slot(ts, l.ClientIP)
	if a == nil {
		return
	}
	a.req++
	switch {
	case authFailed:
		a.authFail++
	case !l.Success:
		a.fail++
	}
	a.tokens += l.PromptTokens + l.CompletionTokens
	computeSourceAddSet(&a.keys, l.Consumer)
	computeSourceAddSet(&a.models, l.Model)
}

// computeSourceBlocked counts one request refused by the guard.
func computeSourceBlocked(ip, consumer string) {
	if ip == "" {
		return
	}
	s := computeSources
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.slot(time.Now().UnixMilli(), ip)
	if a == nil {
		return
	}
	a.req++
	a.blocked++
	computeSourceAddSet(&a.keys, consumer)
}

// ---- geo ---------------------------------------------------------------

type computeGeoLoc struct {
	zh, en, iso string
	lat, lon    float64
	located     bool
	private     bool
}

var computeGeo = struct {
	mu     sync.Mutex
	reader *maxminddb.Reader
	tried  time.Time
	cache  map[string]computeGeoLoc
}{cache: map[string]computeGeoLoc{}}

// computeLocate resolves an IP with the bundled GeoIP database (cached).
func computeLocate(ip string) computeGeoLoc {
	parsed := net.ParseIP(strings.TrimSpace(ip))
	if parsed == nil {
		return computeGeoLoc{}
	}
	if parsed.IsPrivate() || parsed.IsLoopback() || parsed.IsLinkLocalUnicast() || parsed.IsUnspecified() {
		return computeGeoLoc{zh: "内网", en: "Private network", private: true}
	}
	g := &computeGeo
	g.mu.Lock()
	defer g.mu.Unlock()
	if c, ok := g.cache[ip]; ok {
		return c
	}
	if g.reader == nil && (g.tried.IsZero() || time.Since(g.tried) > 5*time.Minute) {
		g.tried = time.Now()
		if global.CONF.Base.InstallDir != "" {
			if r, err := geo.NewGeo(); err == nil {
				g.reader = r
			}
		}
	}
	if g.reader == nil {
		return computeGeoLoc{} // not cached: retried once the database exists
	}
	var loc computeGeoLoc
	var res geo.LocationRes
	if err := g.reader.Lookup(parsed, &res); err == nil {
		loc.zh = strings.TrimSpace(res.Country.Zh + " " + res.Province.Zh)
		loc.en = strings.TrimSpace(res.Country.En + " " + res.Province.En)
		loc.iso = res.Iso
		loc.lat, loc.lon = res.Latitude, res.Longitude
		loc.located = res.Latitude != 0 || res.Longitude != 0
	}
	if len(g.cache) >= 20000 {
		g.cache = map[string]computeGeoLoc{}
	}
	g.cache[ip] = loc
	return loc
}

// ---- server location -----------------------------------------------------

// The router host on the map: the panel's SystemIP when it is public,
// otherwise the public IP seen by a lookup service. Refreshed in the
// background so the screen never waits on it.
var computeServer = struct {
	mu      sync.Mutex
	value   dto.ComputeLiveServer
	expires time.Time
	running bool
}{}

var computePublicIPEndpoints = []string{
	"https://api.ipify.org",
	"https://ipv4.icanhazip.com",
	"https://ifconfig.me/ip",
}

func computeServerLoc() dto.ComputeLiveServer {
	s := &computeServer
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().After(s.expires) && !s.running && global.DB != nil {
		s.running = true
		go computeRefreshServerLoc()
	}
	return s.value
}

func computeRefreshServerLoc() {
	var v dto.ComputeLiveServer
	defer func() {
		_ = recover()
		s := &computeServer
		s.mu.Lock()
		defer s.mu.Unlock()
		s.running = false
		if v.IP != "" {
			s.value = v
			s.expires = time.Now().Add(30 * time.Minute)
		} else {
			s.expires = time.Now().Add(5 * time.Minute)
		}
	}()
	candidates := []string{}
	if ip, err := settingRepo.GetValueByKey("SystemIP"); err == nil {
		candidates = append(candidates, strings.TrimSpace(ip))
	}
	candidates = append(candidates, computeLookupPublicIP())
	for _, ip := range candidates {
		loc := computeLocate(ip)
		if ip == "" || loc.private || net.ParseIP(ip) == nil {
			continue
		}
		v = dto.ComputeLiveServer{IP: ip, LocZh: loc.zh, LocEn: loc.en, Lat: loc.lat, Lon: loc.lon, Located: loc.located}
		if loc.located {
			return
		}
	}
}

func computeLookupPublicIP() string {
	client := &http.Client{Timeout: 4 * time.Second}
	for _, endpoint := range computePublicIPEndpoints {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "curl/8.0")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64))
		_ = resp.Body.Close()
		cancel()
		ip := strings.TrimSpace(string(body))
		if resp.StatusCode == http.StatusOK && net.ParseIP(ip) != nil {
			return ip
		}
	}
	return ""
}

// ---- realtime screen ----------------------------------------------------

// computeLiveSources fills the caller sources of the last hour, their
// regions, the server location and the location of each recent call.
func computeLiveSources(res *dto.ComputeLive, now time.Time) {
	defer func() { _ = recover() }()
	nowMin := now.UnixMilli() / 60000
	merged := map[string]*computeSourceAgg{}
	s := computeSources
	s.mu.Lock()
	for minute, m := range s.minutes {
		if minute <= nowMin-computeSourceMinutes || minute > nowMin {
			continue
		}
		for ip, a := range m {
			t := merged[ip]
			if t == nil {
				t = &computeSourceAgg{}
				merged[ip] = t
			}
			t.req += a.req
			t.fail += a.fail
			t.authFail += a.authFail
			t.blocked += a.blocked
			t.tokens += a.tokens
			if a.last > t.last {
				t.last = a.last
			}
			for k := range a.keys {
				computeSourceAddSet(&t.keys, k)
			}
			for k := range a.models {
				computeSourceAddSet(&t.models, k)
			}
		}
	}
	s.mu.Unlock()

	res.SourceTotal = len(merged)
	var total int64
	for _, a := range merged {
		total += a.req
	}
	avg := float64(0)
	if len(merged) > 0 {
		avg = float64(total) / float64(len(merged))
	}

	type row struct {
		ip string
		a  *computeSourceAgg
	}
	rows := make([]row, 0, len(merged))
	for ip, a := range merged {
		rows = append(rows, row{ip, a})
	}
	// Abnormal sources first, then the busiest.
	score := func(a *computeSourceAgg) int64 { return a.authFail*20 + a.blocked*10 + a.fail*5 + a.req }
	sort.Slice(rows, func(i, j int) bool {
		si, sj := score(rows[i].a), score(rows[j].a)
		if si != sj {
			return si > sj
		}
		return rows[i].ip < rows[j].ip
	})

	banned := computeBannedIPs()
	regions := map[string]*dto.ComputeLiveRegion{}
	regionIPs := map[string]int{}
	located := 0
	for i, r := range rows {
		var loc computeGeoLoc
		if located < computeSourceMaxLocate {
			loc = computeLocate(r.ip)
			located++
		}
		key := loc.iso
		if loc.private {
			key = "LAN"
		}
		if key != "" {
			g := regions[key]
			if g == nil {
				zh, en := strings.Fields(loc.zh), strings.Fields(loc.en)
				g = &dto.ComputeLiveRegion{Iso: key}
				if len(zh) > 0 {
					g.NameZh = zh[0]
				}
				if len(en) > 0 {
					g.NameEn = en[0]
				}
				regions[key] = g
			}
			g.Requests += r.a.req
			regionIPs[key]++
		}
		if i >= computeSourceTop {
			continue
		}
		src := dto.ComputeLiveSource{IP: r.ip, LocZh: loc.zh, LocEn: loc.en, Iso: loc.iso, Lat: loc.lat, Lon: loc.lon,
			Located: loc.located, Private: loc.private, Requests: r.a.req, Failures: r.a.fail, AuthFail: r.a.authFail,
			Refused: r.a.blocked, Tokens: r.a.tokens, Last: r.a.last, Banned: banned(r.ip),
			Keys: computeSortedSet(r.a.keys), Models: computeSortedSet(r.a.models), Flags: []string{}}
		src.Flags = computeSourceFlags(r.a, avg, len(merged))
		res.Sources = append(res.Sources, src)
	}
	for k, g := range regions {
		g.IPs = regionIPs[k]
		res.Regions = append(res.Regions, *g)
	}
	sort.Slice(res.Regions, func(i, j int) bool {
		if res.Regions[i].Requests != res.Regions[j].Requests {
			return res.Regions[i].Requests > res.Regions[j].Requests
		}
		return res.Regions[i].Iso < res.Regions[j].Iso
	})
	if len(res.Regions) > 15 {
		res.Regions = res.Regions[:15]
	}
	for i := range res.Events {
		loc := computeLocate(res.Events[i].ClientIP)
		res.Events[i].LocZh, res.Events[i].LocEn = loc.zh, loc.en
		res.Events[i].Lat, res.Events[i].Lon, res.Events[i].Located = loc.lat, loc.lon, loc.located
	}
	computeGeo.mu.Lock()
	res.GeoReady = computeGeo.reader != nil
	computeGeo.mu.Unlock()
	res.Server = computeServerLoc()
}

// computeSourceFlags marks the patterns worth a look.
func computeSourceFlags(a *computeSourceAgg, avg float64, sources int) []string {
	flags := []string{}
	if a.authFail >= 3 {
		flags = append(flags, "authfail")
	}
	if a.fail >= 5 && a.fail*2 >= a.req {
		flags = append(flags, "failures")
	}
	if len(a.keys) >= 3 {
		flags = append(flags, "multikey")
	}
	if a.blocked > 0 {
		flags = append(flags, "refused")
	}
	if a.req >= 300 && (sources < 3 || float64(a.req) >= avg*5) {
		flags = append(flags, "burst")
	}
	return flags
}

func computeSortedSet(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// computeBannedIPs returns a matcher for IPs blocked by the guard (single
// IPs and ranges), taken from one snapshot of the block list.
func computeBannedIPs() func(ip string) bool {
	g := computeGuard
	g.mu.Lock()
	exact := map[string]bool{}
	var nets []netip.Prefix
	now := time.Now().Unix()
	for _, b := range g.bans {
		if b.Kind != computeGuardKindIP || (b.ExpireAt > 0 && b.ExpireAt <= now) {
			continue
		}
		if strings.Contains(b.Target, "/") {
			if p, ok := computeGuardParseTarget(b.Target); ok {
				nets = append(nets, p)
			}
			continue
		}
		exact[b.Target] = true
	}
	g.mu.Unlock()
	return func(ip string) bool {
		if exact[ip] {
			return true
		}
		if len(nets) == 0 {
			return false
		}
		a, err := netip.ParseAddr(ip)
		if err != nil {
			return false
		}
		a = a.Unmap()
		for _, p := range nets {
			if p.Contains(a) {
				return true
			}
		}
		return false
	}
}