package service

import (
	"bytes"
	"net"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto/request"
	"github.com/1Panel-dev/1Panel/agent/app/dto/response"
	"github.com/1Panel-dev/1Panel/agent/global"
	"github.com/1Panel-dev/1Panel/agent/utils/geo"
	"github.com/oschwald/maxminddb-golang"
)

// Node-wide realtime access map for the website monitor page.
//
// Every site with access log on is tailed incrementally: each poll reads only
// the bytes appended since the previous poll, so the cost does not grow with
// the size of the log. Today's totals / rankings are kept in memory and reset
// at local midnight; the newest requests are kept in a ring with a sequence
// number so the page can ask for "everything after seq N" and animate only
// new requests. Client IPs are located with the bundled GeoIP database
// (country / province / coordinates).

var geoLineRe = regexp.MustCompile(`^(\S+) \S+ \S+ \[([^\]]+)\] "(\S+) (\S+)[^"]*" (\d{3}) (\d+|-)`)

const (
	geoInitialWindow  = 64 << 20 // first sight of a log: only its last 64 MB
	geoMaxReadPerPoll = 16 << 20 // per site per poll; a backlog catches up over polls
	geoMinRefreshGap  = time.Second
	geoMaxEvents      = 1000
	geoMaxIPs         = 500000
	geoMaxIPCache     = 100000
	geoDefaultLimit   = 200
	geoInitialEvents  = 80
	geoMaxPoints      = 300
	geoTopN           = 10
	geoReaderRetry    = 5 * time.Minute
)

var geoCarrierNAT = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

type geoLoc struct {
	iso       string
	countryZh string
	countryEn string
	provZh    string
	provEn    string
	lat       float64
	lon       float64
	located   bool
	private   bool
}

func (l *geoLoc) key() string {
	switch {
	case l.private:
		return "~private"
	case l.iso == "" && l.countryEn == "":
		return "~unknown"
	}
	return l.iso + "|" + l.countryEn + "|" + l.provEn
}

func (l *geoLoc) country(zh bool) string {
	if zh && l.countryZh != "" {
		return l.countryZh
	}
	return l.countryEn
}

func (l *geoLoc) name(zh bool) string {
	switch {
	case l.private:
		if zh {
			return "内网"
		}
		return "Private network"
	case l.iso == "" && l.countryEn == "":
		if zh {
			return "未知"
		}
		return "Unknown"
	}
	prov := l.provEn
	if zh && l.provZh != "" {
		prov = l.provZh
	}
	country := l.country(zh)
	if prov == "" || prov == country {
		return country
	}
	return strings.TrimSpace(country + " " + prov)
}

type geoRegionAgg struct {
	loc    *geoLoc
	count  int
	bytes  int64
	errors int
}

// geoIPAgg is today's request count of one client IP.
type geoIPAgg struct {
	count  int
	errors int
}

type geoEvent struct {
	seq    int64
	time   int64
	ip     string
	domain string
	method string
	url    string
	status int
	bytes  int64
	loc    *geoLoc
}

type geoSiteCursor struct {
	info        os.FileInfo
	offset      int64
	skipPartial bool
}

type websiteGeoState struct {
	mu          sync.Mutex
	day         string
	refreshedAt time.Time
	seq         int64
	total       int
	errors      int
	traffic     int64
	hours       [24]int
	ips         map[string]*geoIPAgg
	domains     map[string]*response.WebsiteGeoRank
	regions     map[string]*geoRegionAgg
	events      []geoEvent
	cursors     map[uint]*geoSiteCursor
	ipCache     map[string]*geoLoc
	reader      *maxminddb.Reader
	readerTried time.Time
	sitesTotal  int
	sitesLogged int
}

var websiteGeo = &websiteGeoState{
	cursors: map[uint]*geoSiteCursor{},
	ipCache: map[string]*geoLoc{},
}

func (w WebsiteService) GetWebsiteLogGeo(req request.WebsiteLogGeoReq, lang string) (*response.WebsiteLogGeo, error) {
	s := websiteGeo
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refresh(); err != nil {
		return nil, err
	}
	return s.build(req, strings.HasPrefix(strings.ToLower(lang), "zh")), nil
}

func (s *websiteGeoState) resetDay(day string) {
	s.day = day
	s.total, s.errors, s.traffic = 0, 0, 0
	s.hours = [24]int{}
	s.ips = map[string]*geoIPAgg{}
	s.domains = map[string]*response.WebsiteGeoRank{}
	s.regions = map[string]*geoRegionAgg{}
}

func (s *websiteGeoState) refresh() error {
	now := time.Now()
	day := now.Format("2006-01-02")
	if day != s.day {
		s.resetDay(day)
	}
	if now.Sub(s.refreshedAt) < geoMinRefreshGap {
		return nil
	}
	s.refreshedAt = now
	websites, err := websiteRepo.List()
	if err != nil {
		return err
	}
	exists := make(map[uint]bool, len(websites))
	s.sitesTotal, s.sitesLogged = len(websites), 0
	for _, site := range websites {
		// Cursors of sites whose log is switched off are kept: re-enabling
		// must not re-count lines that were already counted today.
		exists[site.ID] = true
		if !site.AccessLog {
			continue
		}
		s.sitesLogged++
		s.scanSite(site.ID, site.PrimaryDomain, GetSitePath(site, SiteAccessLog), day)
	}
	for id := range s.cursors {
		if !exists[id] {
			delete(s.cursors, id)
		}
	}
	return nil
}

func (s *websiteGeoState) scanSite(id uint, domain, file, day string) {
	f, err := os.Open(file)
	if err != nil {
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return
	}
	cur := s.cursors[id]
	switch {
	case cur == nil:
		cur = &geoSiteCursor{}
		if info.Size() > geoInitialWindow {
			cur.offset = info.Size() - geoInitialWindow
			cur.skipPartial = true
		}
		s.cursors[id] = cur
	case !os.SameFile(cur.info, info) || info.Size() < cur.offset:
		// Log was cut / cleared / recreated: read the new file from the top.
		cur.offset, cur.skipPartial = 0, false
	}
	cur.info = info

	remaining := info.Size() - cur.offset
	if remaining <= 0 {
		return
	}
	if remaining > geoMaxReadPerPoll {
		remaining = geoMaxReadPerPoll
	}
	buf := make([]byte, remaining)
	n, _ := f.ReadAt(buf, cur.offset)
	if n <= 0 {
		return
	}
	buf = buf[:n]
	consumed := 0
	if cur.skipPartial {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			cur.offset += int64(n)
			return
		}
		buf = buf[i+1:]
		consumed = i + 1
		cur.skipPartial = false
	}
	last := bytes.LastIndexByte(buf, '\n')
	if last < 0 {
		// Only a partial line so far. A single line larger than the read
		// window is skipped instead of blocking the cursor forever.
		if n == geoMaxReadPerPoll {
			cur.offset += int64(n)
			cur.skipPartial = true
		} else {
			cur.offset += int64(consumed)
		}
		return
	}
	chunk := buf[:last]
	for len(chunk) > 0 {
		line := chunk
		if i := bytes.IndexByte(chunk, '\n'); i >= 0 {
			line, chunk = chunk[:i], chunk[i+1:]
		} else {
			chunk = nil
		}
		s.ingest(string(bytes.TrimRight(line, "\r")), domain, day)
	}
	cur.offset += int64(consumed + last + 1)
}

func (s *websiteGeoState) ingest(line, domain, day string) {
	m := geoLineRe.FindStringSubmatch(line)
	if m == nil {
		return
	}
	t, err := time.Parse("02/Jan/2006:15:04:05 -0700", m[2])
	if err != nil {
		return
	}
	t = t.In(time.Local)
	status, _ := strconv.Atoi(m[5])
	// Scanner-ban rule (website_guard.go) sees every line, including the
	// last minutes of yesterday right after midnight.
	websiteGuard.observe(m[1], domain, m[3], m[4], status, t, func() *geoLoc { return s.locate(m[1]) })
	if t.Format("2006-01-02") != day {
		return
	}
	var size int64
	if m[6] != "-" {
		size, _ = strconv.ParseInt(m[6], 10, 64)
	}
	isErr := status >= 400

	s.total++
	s.traffic += size
	if isErr {
		s.errors++
	}
	s.hours[t.Hour()]++
	agg := s.ips[m[1]]
	if agg == nil && len(s.ips) < geoMaxIPs {
		agg = &geoIPAgg{}
		s.ips[m[1]] = agg
	}
	if agg != nil {
		agg.count++
		if isErr {
			agg.errors++
		}
	}
	d := s.domains[domain]
	if d == nil {
		d = &response.WebsiteGeoRank{Name: domain}
		s.domains[domain] = d
	}
	d.Count++
	d.Bytes += size
	if isErr {
		d.Errors++
	}

	loc := s.locate(m[1])
	key := loc.key()
	r := s.regions[key]
	if r == nil {
		r = &geoRegionAgg{loc: loc}
		s.regions[key] = r
	}
	r.count++
	r.bytes += size
	if isErr {
		r.errors++
	}

	url := m[4]
	if len(url) > 200 {
		url = url[:200]
	}
	s.seq++
	s.events = append(s.events, geoEvent{
		seq: s.seq, time: t.UnixMilli(), ip: m[1], domain: domain, method: m[3],
		url: url, status: status, bytes: size, loc: loc,
	})
	if len(s.events) > geoMaxEvents+200 {
		s.events = append([]geoEvent(nil), s.events[len(s.events)-geoMaxEvents:]...)
	}
}

func (s *websiteGeoState) geoReader() *maxminddb.Reader {
	if s.reader != nil {
		return s.reader
	}
	if !s.readerTried.IsZero() && time.Since(s.readerTried) < geoReaderRetry {
		return nil
	}
	s.readerTried = time.Now()
	reader, err := geo.NewGeo()
	if err != nil {
		if global.LOG != nil {
			global.LOG.Warnf("website monitor: load GeoIP database failed, client locations unavailable: %v", err)
		}
		return nil
	}
	s.reader = reader
	return reader
}

func (s *websiteGeoState) locate(ip string) *geoLoc {
	if l, ok := s.ipCache[ip]; ok {
		return l
	}
	l := &geoLoc{}
	parsed := net.ParseIP(ip)
	switch {
	case parsed == nil:
	case parsed.IsLoopback() || parsed.IsPrivate() || parsed.IsLinkLocalUnicast() || parsed.IsUnspecified() || geoCarrierNAT.Contains(parsed):
		l.private = true
	default:
		if reader := s.geoReader(); reader != nil {
			var res geo.LocationRes
			if err := reader.Lookup(parsed, &res); err == nil {
				l.iso = strings.ToUpper(res.Iso)
				l.countryZh, l.countryEn = res.Country.Zh, res.Country.En
				l.provZh, l.provEn = res.Province.Zh, res.Province.En
				l.lat, l.lon = res.Latitude, res.Longitude
				l.located = res.Latitude != 0 || res.Longitude != 0
			}
		}
	}
	// A nil reader is retried later; do not cache "unknown" because of it.
	if s.reader == nil && !l.private {
		return l
	}
	if len(s.ipCache) >= geoMaxIPCache {
		s.ipCache = map[string]*geoLoc{}
	}
	s.ipCache[ip] = l
	return l
}

func (s *websiteGeoState) point(ip string, loc *geoLoc, zh bool, count int) response.WebsiteGeoPoint {
	return response.WebsiteGeoPoint{
		IP: ip, Name: loc.name(zh), ISO: loc.iso,
		Lat: loc.lat, Lon: loc.lon, Located: loc.located, Count: count,
	}
}

func (s *websiteGeoState) serverPoint(zh bool) response.WebsiteGeoPoint {
	ip := publicIPCache.get()
	if ip == "" {
		if v, err := settingRepo.GetValueByKey("SystemIP"); err == nil && net.ParseIP(strings.TrimSpace(v)) != nil {
			ip = strings.TrimSpace(v)
		}
	}
	if ip == "" {
		return response.WebsiteGeoPoint{}
	}
	return s.point(ip, s.locate(ip), zh, 0)
}

func sortRanks(items []response.WebsiteGeoRank, limit int) []response.WebsiteGeoRank {
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		return items[i].Name < items[j].Name
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}

func (s *websiteGeoState) build(req request.WebsiteLogGeoReq, zh bool) *response.WebsiteLogGeo {
	res := &response.WebsiteLogGeo{
		GeoReady:    s.reader != nil,
		Day:         s.day,
		Seq:         s.seq,
		Server:      s.serverPoint(zh),
		Total:       s.total,
		UniqueIPs:   len(s.ips),
		TopIPs:      []response.WebsiteGeoIP{},
		Traffic:     s.traffic,
		Errors:      s.errors,
		SitesTotal:  s.sitesTotal,
		SitesLogged: s.sitesLogged,
		Hours:       append([]int(nil), s.hours[:]...),
		Domains:     []response.WebsiteGeoRank{},
		Regions:     []response.WebsiteGeoRank{},
		Countries:   []response.WebsiteGeoRank{},
		Points:      []response.WebsiteGeoPoint{},
		Events:      []response.WebsiteGeoEvent{},
	}
	for _, d := range s.domains {
		res.Domains = append(res.Domains, *d)
	}
	res.Domains = sortRanks(res.Domains, geoTopN)

	countries := map[string]*response.WebsiteGeoRank{}
	regionList := make([]*geoRegionAgg, 0, len(s.regions))
	for _, r := range s.regions {
		regionList = append(regionList, r)
		res.Regions = append(res.Regions, response.WebsiteGeoRank{
			Name: r.loc.name(zh), ISO: r.loc.iso, Count: r.count, Bytes: r.bytes, Errors: r.errors,
		})
		if r.loc.iso == "" {
			continue
		}
		c := countries[r.loc.iso]
		if c == nil {
			c = &response.WebsiteGeoRank{Name: r.loc.country(zh), ISO: r.loc.iso}
			countries[r.loc.iso] = c
		}
		c.Count += r.count
		c.Bytes += r.bytes
		c.Errors += r.errors
	}
	res.Regions = sortRanks(res.Regions, geoTopN)
	for _, c := range countries {
		res.Countries = append(res.Countries, *c)
	}
	res.Countries = sortRanks(res.Countries, 0)

	sort.Slice(regionList, func(i, j int) bool { return regionList[i].count > regionList[j].count })
	for _, r := range regionList {
		if len(res.Points) >= geoMaxPoints {
			break
		}
		if r.loc.private || (r.loc.iso == "" && !r.loc.located) {
			continue
		}
		res.Points = append(res.Points, s.point("", r.loc, zh, r.count))
	}

	limit := req.Limit
	if limit <= 0 {
		limit = geoDefaultLimit
	}
	after := req.After
	if after <= 0 || after > s.seq {
		// First call, or the agent restarted and the sequence started over.
		after = s.seq - geoInitialEvents
		if limit > geoInitialEvents {
			limit = geoInitialEvents
		}
	}
	start := sort.Search(len(s.events), func(i int) bool { return s.events[i].seq > after })
	picked := s.events[start:]
	if len(picked) > limit {
		picked = picked[len(picked)-limit:]
	}
	// Lock order: geo (held by the caller) then guard — same as observe().
	guard, banned := websiteGuard.snapshot(s, zh)
	res.Guard = guard
	for _, e := range picked {
		res.Events = append(res.Events, response.WebsiteGeoEvent{
			Seq: e.seq, Time: e.time, IP: e.ip, Domain: e.domain, Method: e.method, URL: e.url,
			Status: e.status, Bytes: e.bytes, Name: e.loc.name(zh), ISO: e.loc.iso,
			Lat: e.loc.lat, Lon: e.loc.lon, Located: e.loc.located, Banned: banned(e.ip),
		})
	}
	res.TopIPs = s.topIPs(zh, banned)
	return res
}

// topIPs ranks today's client IPs by request count.
func (s *websiteGeoState) topIPs(zh bool, banned func(string) bool) []response.WebsiteGeoIP {
	type kv struct {
		ip  string
		agg *geoIPAgg
	}
	top := make([]kv, 0, geoTopN+1)
	for ip, agg := range s.ips {
		if len(top) == geoTopN && agg.count <= top[geoTopN-1].agg.count {
			continue
		}
		top = append(top, kv{ip, agg})
		sort.Slice(top, func(i, j int) bool {
			if top[i].agg.count != top[j].agg.count {
				return top[i].agg.count > top[j].agg.count
			}
			return top[i].ip < top[j].ip
		})
		if len(top) > geoTopN {
			top = top[:geoTopN]
		}
	}
	out := make([]response.WebsiteGeoIP, 0, len(top))
	for _, it := range top {
		loc := s.locate(it.ip)
		out = append(out, response.WebsiteGeoIP{
			IP: it.ip, Name: loc.name(zh), ISO: loc.iso,
			Count: it.agg.count, Errors: it.agg.errors, Banned: banned(it.ip),
		})
	}
	return out
}
