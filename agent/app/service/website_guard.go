package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/dto/response"
	"github.com/1Panel-dev/1Panel/agent/constant"
	"github.com/1Panel-dev/1Panel/agent/global"
)

// Website guard: a fail2ban-style rule over the access logs of every website
// on the node. The logs are already tailed incrementally by the realtime
// access map (website_log_geo.go); each parsed line is also fed to the guard,
// which counts per-IP hits inside a sliding window:
//
//   - probe:  sensitive paths and services (/.env, /.git, private keys,
//             phpmyadmin, actuator, backup archives, ...) answered with 4xx
//             — a real site would serve them, a scanner just guesses;
//   - attack: injection payloads in the URL (traversal, SQLi, log4j, command,
//             template, SSRF, ...) whatever the response;
//   - flood:  all requests.
//
// Plain 404s are deliberately not counted: some services answer many of them
// in normal use.
//
// Crossing a threshold bans the IP. Bans are enforced by OpenResty through a
// managed "deny" list included at http level (http.d), so a banned scanner
// gets 403 on every site but SSH and the panel are never affected. Bans and
// the config are persisted in the settings table and survive restarts.

const (
	guardSettingConfig = "WebsiteGuardConfig"
	guardSettingBans   = "WebsiteGuardBans"
	guardDenyFile      = "1panel-guard-deny.conf"
	guardLoopInterval  = 5 * time.Second
	guardMaxTracked    = 200000
	guardMaxBans       = 20000
	guardMaxSamples    = 5
	guardMaxKeywords   = 200

	guardReasonProbe  = "probe"
	guardReasonAttack = "attack"
	guardReasonFlood  = "flood"
	guardReasonManual = "manual"
)

var guardProbeRe = regexp.MustCompile(`(?i)(` +
	`/\.(env|git|svn|hg|ds_store|aws|ssh|docker|vscode|idea|htpasswd|htaccess|bash_history|npmrc|kube)(/|$|\.|\?)` +
	`|/(wp-config|configuration|config|settings|database|db|credentials|secrets?|local_settings)\.(php|inc|bak|old|txt|json|yml|yaml|xml|ini|sql|swp|save|orig|php~)` +
	`|\.(sql|bak|old|swp|tar|tgz|tar\.gz|zip|rar|7z|gz)(\?|$)` +
	`|/(phpmyadmin|pma|myadmin|mysqladmin|adminer|dbadmin|sqlmanager|phpminiadmin)` +
	`|/(wp-login|xmlrpc|wp-admin/install|wp-admin/setup-config)\.php` +
	`|/(shell|cmd|webshell|c99|r57|wso|alfa|b374k|eval-stdin|upl|uploader|up)\.(php|jsp|asp|aspx)` +
	`|/(cgi-bin|boaform|hnap1|goform|setup\.cgi|vendor/phpunit|actuator|jmx-console|web-console|manager/html|solr/admin|_ignition|telescope|console/login|\.well-known/security\.txt\.php)` +
	`|/(phpinfo|info|test|i|php_info|probe)\.php` +
	`|/\.(github|gitlab-ci|circleci|terraform|azure|gcloud|netrc|pgpass|pypirc|s3cfg|boto|ftpconfig|zsh_history|mysql_history|my\.cnf)(/|$|\.)` +
	`|/(id_(rsa|dsa|ecdsa|ed25519)|authorized_keys|kubeconfig|terraform\.tfstate|web\.config|sftp(-config)?\.json|(docker-)?compose\.ya?ml|appsettings(\.[a-z]+)?\.json|(application|bootstrap)(-[a-z]+)?\.(properties|ya?ml))$` +
	`|/(web-inf|meta-inf)/` +
	`|/(heapdump|jolokia|wls-wsat|_async/asyncresponseservice|bea_wls_internal|invoker/(jmx|ejb)invokerservlet|xxl-job-admin|geoserver/web|druid/(index|login|websession|sql)\.html|nacos/v1/auth/users|jenkins/script|debug/pprof|_profiler/|containers/json|latest/meta-data)` +
	`|/(server-status|server-info|owa/|ecp/|autodiscover/|remote/login|sslvpn|dana-na|global-protect|api/v1/pods|_cat/indices)` +
	`)`)

var guardAttackRe = regexp.MustCompile(`(?i)(` +
	`\.\./|\.\.\\|/etc/(passwd|shadow|hosts)|/proc/self/|c:\\windows|boot\.ini|win\.ini` +
	`|union(\s|\+|/\*.*\*/)+(all(\s|\+)+)?select|select(\s|\+).+(\s|\+)from(\s|\+)|information_schema|sleep\(\s*\d|benchmark\(|waitfor(\s|\+)+delay|extractvalue\(|updatexml\(|(\s|\+|')or(\s|\+)+1=1` +
	`|\$\{(jndi|env|sys|java|lower|upper|::-)` +
	`|<script|javascript:|onerror\s*=|onload\s*=|<svg/onload|alert\(|document\.cookie` +
	`|base64_decode\(|eval\(|assert\(|system\(|passthru\(|shell_exec\(|phpinfo\(|call_user_func|allow_url_include|auto_prepend_file|php://(input|filter)|data://text|expect://` +
	`|/bin/(sh|bash)|;\s*(wget|curl|nc|bash|sh|chmod|rm)\s|\|\s*(wget|curl|nc|bash|sh)\s|\$\((wget|curl|id|whoami)|` + "`" + `(id|whoami|uname)` +
	`|class\.module\.classloader|java\.lang\.runtime|ognl|%\{\(#|struts|invokefunction|think\\app|index/\\think` +
	`|/\.\.;/|\x00` +
	`|load_file\(|into\s+(out|dump)file|xp_cmdshell|group_concat\(|concat\(0x|dbms_pipe\.receive_message|utl_(http|inaddr)\.|;\s*(drop|truncate)\s+table\s|'\s*(or|and)\s*'?\d+'?\s*=\s*'?\d|\[\$where\]` +
	`|(\{\{|\$\{|#\{)\s*\d+\s*\*\s*\d+\s*\}|__(globals|subclasses|import|builtins)__|freemarker\.template|java\.lang\.processbuilder` +
	`|169\.254\.169\.254|100\.100\.100\.200|metadata\.google\.internal|=(gopher|dict|file|phar|zip|glob|ldaps?|rmi)://|<!entity|=ro0ab|o:\d+:"[a-z_\\]+":\d+:\{` +
	`|[\r\n]\s*(set-cookie|location|content-type|content-length)\s*:|\$\{?ifs\b|&&\s*(wget|curl|whoami)\s|;\s*(cat\s+/|uname\s+-|whoami)|powershell(\.exe)?\s+-|cmd(\.exe)?\s+/c\s|pearcmd|<(img|svg|body|iframe|video|details)[^>]*\son[a-z]+\s*=` +
	`)`)

type guardHits struct {
	times []int64 // unix seconds, ascending, capped at the threshold
}

// add records a hit at t and reports how many hits fall inside the window.
func (h *guardHits) add(t, window int64, limit int) int {
	cut := 0
	for cut < len(h.times) && h.times[cut] <= t-window {
		cut++
	}
	h.times = append(h.times[cut:], t)
	if len(h.times) > limit {
		h.times = h.times[len(h.times)-limit:]
	}
	return len(h.times)
}

type guardTrack struct {
	last    int64
	probe   guardHits
	attack  guardHits
	flood   guardHits
	samples []string
	domain  string
}

type websiteGuardState struct {
	mu         sync.Mutex
	loaded     bool
	cfg        dto.WebsiteGuardConfig
	allowNets  []netip.Prefix
	keywords   []string
	bans       map[string]*dto.WebsiteGuardBan
	tracks     map[string]*guardTrack
	dirty      bool
	applyErr   string
	appliedAt  int64
	day        string
	bannedDay  int
	blockedDay int
	lastPrune  int64
}

var websiteGuard = &websiteGuardState{
	bans:   map[string]*dto.WebsiteGuardBan{},
	tracks: map[string]*guardTrack{},
}

var guardOnce sync.Once

func defaultGuardConfig() dto.WebsiteGuardConfig {
	return dto.WebsiteGuardConfig{
		Enable:      false,
		Window:      600,
		MaxProbe:    8,
		MaxAttack:   3,
		MaxRequests: 0,
		BanMinutes:  1440,
		Whitelist:   []string{},
		Keywords:    []string{},
	}
}

// StartWebsiteGuard loads the persisted rule and bans, re-applies the deny
// list and keeps the logs tailed while the guard is on. Safe to call twice.
func StartWebsiteGuard() {
	guardOnce.Do(func() {
		g := websiteGuard
		g.mu.Lock()
		g.load()
		g.dirty = true // rewrite the deny list once: bans may have expired while down
		g.mu.Unlock()
		go g.loop()
	})
}

func (g *websiteGuardState) loop() {
	defer func() {
		if r := recover(); r != nil && global.LOG != nil {
			global.LOG.Errorf("website guard stopped: %v", r)
		}
	}()
	ticker := time.NewTicker(guardLoopInterval)
	defer ticker.Stop()
	for {
		g.mu.Lock()
		enabled := g.cfg.Enable
		g.mu.Unlock()
		if enabled {
			s := websiteGeo
			s.mu.Lock()
			if err := s.refresh(); err != nil && global.LOG != nil {
				global.LOG.Debugf("website guard: scan logs failed: %v", err)
			}
			s.mu.Unlock()
		}
		g.mu.Lock()
		g.expire(time.Now().Unix())
		g.flush()
		g.mu.Unlock()
		<-ticker.C
	}
}

// ---- persistence -------------------------------------------------------

func (g *websiteGuardState) load() {
	if g.loaded {
		return
	}
	g.loaded = true
	g.cfg = defaultGuardConfig()
	if v, err := settingRepo.GetValueByKey(guardSettingConfig); err == nil && v != "" {
		var cfg dto.WebsiteGuardConfig
		if json.Unmarshal([]byte(v), &cfg) == nil {
			g.cfg = cfg
		}
	}
	g.compile()
	if v, err := settingRepo.GetValueByKey(guardSettingBans); err == nil && v != "" {
		var bans []dto.WebsiteGuardBan
		if json.Unmarshal([]byte(v), &bans) == nil {
			for i := range bans {
				b := bans[i]
				g.bans[b.IP] = &b
			}
		}
	}
}

func (g *websiteGuardState) saveBans() {
	list := make([]dto.WebsiteGuardBan, 0, len(g.bans))
	for _, b := range g.bans {
		list = append(list, *b)
	}
	data, _ := json.Marshal(list)
	if err := settingRepo.UpdateOrCreate(guardSettingBans, string(data)); err != nil && global.LOG != nil {
		global.LOG.Errorf("website guard: save bans failed: %v", err)
	}
}

func (g *websiteGuardState) compile() {
	g.allowNets = g.allowNets[:0]
	for _, item := range g.cfg.Whitelist {
		if p, ok := parseGuardTarget(item); ok {
			g.allowNets = append(g.allowNets, p)
		}
	}
	g.keywords = g.keywords[:0]
	for _, k := range g.cfg.Keywords {
		k = strings.ToLower(strings.TrimSpace(k))
		if k != "" {
			g.keywords = append(g.keywords, k)
		}
	}
}

// parseGuardTarget accepts an IP or a CIDR.
func parseGuardTarget(item string) (netip.Prefix, bool) {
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

func guardPrefixString(p netip.Prefix) string {
	if p.Bits() == p.Addr().BitLen() {
		return p.Addr().String()
	}
	return p.String()
}

// ---- detection ---------------------------------------------------------

func (g *websiteGuardState) exempt(ip string) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return true
	}
	a = a.Unmap()
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsUnspecified() {
		return true
	}
	if geoCarrierNAT.Contains(net.IP(a.AsSlice())) {
		return true
	}
	for _, p := range g.allowNets {
		if p.Contains(a) {
			return true
		}
	}
	if own := publicIPCache.get(); own != "" && own == a.String() {
		return true
	}
	return false
}

func guardDecode(raw string) string {
	s := raw
	for i := 0; i < 2; i++ {
		d, err := url.QueryUnescape(s)
		if err != nil || d == s {
			break
		}
		s = d
	}
	return strings.ToLower(s)
}

func (g *websiteGuardState) isProbe(lowerPath string) bool {
	if guardProbeRe.MatchString(lowerPath) {
		return true
	}
	for _, k := range g.keywords {
		if strings.Contains(lowerPath, k) {
			return true
		}
	}
	return false
}

// observe is called for every parsed access-log line (with the realtime map
// lock held). locate is only invoked when an IP gets banned.
func (g *websiteGuardState) observe(ip, domain, method, rawURL string, status int, t time.Time, locate func() *geoLoc) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.loaded {
		g.load()
	}
	now := time.Now()
	g.rollDay(now)
	if _, banned := g.bans[ip]; banned {
		if status == 403 || status == 444 {
			g.blockedDay++
		}
		return
	}
	cfg := g.cfg
	if !cfg.Enable {
		return
	}
	window := int64(cfg.Window)
	ts := t.Unix()
	if ts <= now.Unix()-window {
		return // history read at startup: outside the window, never bans
	}
	if g.exempt(ip) {
		return
	}

	lower := guardDecode(rawURL)
	pathOnly := lower
	if i := strings.IndexByte(pathOnly, '?'); i >= 0 {
		pathOnly = pathOnly[:i]
	}
	probe := status >= 400 && status < 500 && g.isProbe(pathOnly)
	attack := guardAttackRe.MatchString(lower)

	tr := g.tracks[ip]
	if tr == nil {
		if len(g.tracks) >= guardMaxTracked {
			g.prune(now.Unix(), true)
		}
		tr = &guardTrack{}
		g.tracks[ip] = tr
	}
	tr.last = ts
	if probe || attack {
		sample := method + " " + rawURL
		if len(sample) > 160 {
			sample = sample[:160]
		}
		tr.samples = append(tr.samples, sample)
		if len(tr.samples) > guardMaxSamples {
			tr.samples = tr.samples[len(tr.samples)-guardMaxSamples:]
		}
		tr.domain = domain
	}

	reason, hits := "", 0
	if attack && cfg.MaxAttack > 0 {
		if n := tr.attack.add(ts, window, cfg.MaxAttack); n >= cfg.MaxAttack {
			reason, hits = guardReasonAttack, n
		}
	}
	if reason == "" && probe && cfg.MaxProbe > 0 {
		if n := tr.probe.add(ts, window, cfg.MaxProbe); n >= cfg.MaxProbe {
			reason, hits = guardReasonProbe, n
		}
	}
	if reason == "" && cfg.MaxRequests > 0 {
		if n := tr.flood.add(ts, window, cfg.MaxRequests); n >= cfg.MaxRequests {
			reason, hits = guardReasonFlood, n
		}
	}
	if reason == "" {
		if now.Unix()-g.lastPrune > 60 {
			g.prune(now.Unix(), false)
		}
		return
	}
	if len(g.bans) >= guardMaxBans {
		return
	}
	loc := locate()
	ban := &dto.WebsiteGuardBan{
		IP: ip, Reason: reason, Domain: domain, Hits: hits,
		Samples:  append([]string(nil), tr.samples...),
		LocZh:    loc.name(true),
		LocEn:    loc.name(false),
		BannedAt: now.Unix(),
	}
	if tr.domain != "" {
		ban.Domain = tr.domain
	}
	if cfg.BanMinutes > 0 {
		ban.ExpireAt = now.Add(time.Duration(cfg.BanMinutes) * time.Minute).Unix()
	}
	g.bans[ip] = ban
	delete(g.tracks, ip)
	g.bannedDay++
	g.dirty = true
	if global.LOG != nil {
		global.LOG.Infof("website guard: banned %s (%s, %d hits in %ds, %s)", ip, reason, hits, cfg.Window, ban.Domain)
	}
}

func (g *websiteGuardState) rollDay(now time.Time) {
	day := now.Format("2006-01-02")
	if day != g.day {
		g.day, g.bannedDay, g.blockedDay = day, 0, 0
	}
}

// prune drops IPs idle for longer than the window; force halves the table
// when it is full of active IPs.
func (g *websiteGuardState) prune(now int64, force bool) {
	g.lastPrune = now
	window := int64(g.cfg.Window)
	for ip, tr := range g.tracks {
		if tr.last <= now-window {
			delete(g.tracks, ip)
		}
	}
	if force && len(g.tracks) >= guardMaxTracked {
		n := 0
		for ip := range g.tracks {
			delete(g.tracks, ip)
			n++
			if n >= guardMaxTracked/2 {
				break
			}
		}
	}
}

func (g *websiteGuardState) expire(now int64) {
	for ip, b := range g.bans {
		if b.ExpireAt > 0 && b.ExpireAt <= now {
			delete(g.bans, ip)
			g.dirty = true
		}
	}
}

// ---- enforcement (OpenResty deny list) ---------------------------------

func (g *websiteGuardState) renderDeny() []byte {
	ips := make([]string, 0, len(g.bans))
	for ip := range g.bans {
		ips = append(ips, ip)
	}
	sort.Strings(ips)
	var b strings.Builder
	b.WriteString("# Managed by 1Panel website guard. Manual changes will be overwritten.\n")
	for _, ip := range ips {
		b.WriteString("deny ")
		b.WriteString(ip)
		b.WriteString(";\n")
	}
	return []byte(b.String())
}

// flush persists bans and rewrites the deny list when something changed.
func (g *websiteGuardState) flush() {
	if !g.dirty {
		return
	}
	g.dirty = false
	g.saveBans()
	if err := g.applyDeny(); err != nil {
		g.applyErr = err.Error()
		if global.LOG != nil {
			global.LOG.Errorf("website guard: apply deny list failed: %v", err)
		}
		return
	}
	g.applyErr = ""
	g.appliedAt = time.Now().Unix()
}

func (g *websiteGuardState) applyDeny() error {
	install, err := getAppInstallByKey(constant.AppOpenresty)
	if err != nil {
		if len(g.bans) == 0 {
			return nil
		}
		return errors.New("OpenResty is not installed, bans cannot be enforced")
	}
	content := g.renderDeny()
	file := path.Join(nginxHTTPConfigDir(install), guardDenyFile)
	old, readErr := os.ReadFile(file)
	if readErr == nil && string(old) == string(content) {
		return nil
	}
	if readErr != nil && len(g.bans) == 0 {
		return nil // nothing to enforce and nothing to clean up
	}
	_, confSnapshot, err := ensureNginxHTTPIncludeActive(install)
	if err != nil {
		return fmt.Errorf("enable http.d include in nginx.conf: %w", err)
	}
	restore := func() {
		if readErr == nil {
			_ = writeNginxFileAtomic(file, old)
		} else {
			_ = os.Remove(file)
		}
		if confSnapshot != nil {
			_ = os.WriteFile(nginxMainConfigPath(install), confSnapshot, constant.FilePerm)
		}
	}
	if err = writeNginxFileAtomic(file, content); err != nil {
		restore()
		return err
	}
	status, statusErr := checkContainerStatus(install.ContainerName)
	if statusErr != nil || status != "running" {
		return nil // picked up on the next start
	}
	if err = opNginx(install.ContainerName, constant.NginxCheck); err != nil {
		restore()
		return fmt.Errorf("nginx -t: %w", err)
	}
	if err = opNginx(install.ContainerName, constant.NginxReload); err != nil {
		restore()
		return fmt.Errorf("nginx reload: %w", err)
	}
	return nil
}

// ---- realtime screen ---------------------------------------------------

const guardScreenBans = 30

// snapshot is the guard summary for the realtime screen plus a lookup of
// banned addresses. The caller holds geo.mu (lock order geo -> guard); the
// newest bans are located through geo for the map markers.
func (g *websiteGuardState) snapshot(geo *websiteGeoState, zh bool) (response.WebsiteGeoGuard, func(string) bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	g.rollDay(time.Now())
	res := response.WebsiteGeoGuard{
		Enable:       g.cfg.Enable,
		Total:        len(g.bans),
		BannedToday:  g.bannedDay,
		BlockedToday: g.blockedDay,
		MaxRequests:  g.cfg.MaxRequests,
		Window:       g.cfg.Window,
		ApplyError:   g.applyErr,
		Bans:         []response.WebsiteGeoBan{},
	}
	list := make([]*dto.WebsiteGuardBan, 0, len(g.bans))
	set := make(map[string]struct{}, len(g.bans))
	var nets []netip.Prefix
	for ip, b := range g.bans {
		list = append(list, b)
		if strings.Contains(ip, "/") {
			if p, ok := parseGuardTarget(ip); ok {
				nets = append(nets, p)
			}
		} else {
			set[ip] = struct{}{}
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].BannedAt > list[j].BannedAt })
	if len(list) > guardScreenBans {
		list = list[:guardScreenBans]
	}
	for _, b := range list {
		item := response.WebsiteGeoBan{
			IP: b.IP, Reason: b.Reason, Domain: b.Domain, Hits: b.Hits,
			BannedAt: b.BannedAt, ExpireAt: b.ExpireAt, Name: b.LocEn,
		}
		if zh && b.LocZh != "" {
			item.Name = b.LocZh
		}
		if !strings.Contains(b.IP, "/") {
			loc := geo.locate(b.IP)
			item.Lat, item.Lon, item.Located = loc.lat, loc.lon, loc.located
			if item.Name == "" {
				item.Name = loc.name(zh)
			}
		}
		res.Bans = append(res.Bans, item)
	}
	banned := func(ip string) bool {
		if _, ok := set[ip]; ok {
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
	return res, banned
}

// ---- service API -------------------------------------------------------

func (g *websiteGuardState) info() dto.WebsiteGuardInfo {
	g.rollDay(time.Now())
	res := dto.WebsiteGuardInfo{
		Config:       g.cfg,
		Bans:         make([]dto.WebsiteGuardBan, 0, len(g.bans)),
		Total:        len(g.bans),
		BannedToday:  g.bannedDay,
		BlockedToday: g.blockedDay,
		ApplyError:   g.applyErr,
		AppliedAt:    g.appliedAt,
	}
	if res.Config.Whitelist == nil {
		res.Config.Whitelist = []string{}
	}
	if res.Config.Keywords == nil {
		res.Config.Keywords = []string{}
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

func (w WebsiteService) GetWebsiteGuard() (dto.WebsiteGuardInfo, error) {
	StartWebsiteGuard()
	websiteGeo.mu.Lock()
	logged := websiteGeo.sitesLogged
	websiteGeo.mu.Unlock()
	g := websiteGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	res := g.info()
	res.SitesLogged = logged
	return res, nil
}

func (w WebsiteService) UpdateWebsiteGuard(req dto.WebsiteGuardConfig) error {
	StartWebsiteGuard()
	clean := func(items []string, max int, check func(string) bool) ([]string, error) {
		out := make([]string, 0, len(items))
		seen := map[string]bool{}
		for _, it := range items {
			it = strings.TrimSpace(it)
			if it == "" || seen[it] {
				continue
			}
			if check != nil && !check(it) {
				return nil, fmt.Errorf("invalid entry: %s", it)
			}
			seen[it] = true
			out = append(out, it)
		}
		if len(out) > max {
			return nil, fmt.Errorf("too many entries (max %d)", max)
		}
		return out, nil
	}
	var err error
	if req.Whitelist, err = clean(req.Whitelist, 5000, func(s string) bool { _, ok := parseGuardTarget(s); return ok }); err != nil {
		return err
	}
	if req.Keywords, err = clean(req.Keywords, guardMaxKeywords, func(s string) bool { return len(s) >= 3 && len(s) <= 200 }); err != nil {
		return err
	}
	data, _ := json.Marshal(req)
	if err := settingRepo.UpdateOrCreate(guardSettingConfig, string(data)); err != nil {
		return err
	}
	g := websiteGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	g.cfg = req
	g.compile()
	g.tracks = map[string]*guardTrack{}
	// Newly whitelisted addresses are released at once.
	for ip := range g.bans {
		if g.exempt(ip) && g.bans[ip].Reason != guardReasonManual {
			delete(g.bans, ip)
			g.dirty = true
		}
	}
	g.flush()
	return nil
}

func (w WebsiteService) BanWebsiteGuard(req dto.WebsiteGuardBanReq) error {
	StartWebsiteGuard()
	targets := make([]string, 0, len(req.IPs))
	for _, raw := range req.IPs {
		p, ok := parseGuardTarget(raw)
		if !ok {
			return fmt.Errorf("invalid IP or CIDR: %s", raw)
		}
		if p.Bits() < 8 && p.Addr().Is4() || p.Bits() < 32 && p.Addr().Is6() {
			return fmt.Errorf("range too wide: %s", raw)
		}
		targets = append(targets, guardPrefixString(p))
	}
	g := websiteGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	now := time.Now()
	for _, ip := range targets {
		if len(g.bans) >= guardMaxBans {
			break
		}
		ban := &dto.WebsiteGuardBan{IP: ip, Reason: guardReasonManual, BannedAt: now.Unix(), Samples: []string{}}
		if req.Minutes > 0 {
			ban.ExpireAt = now.Add(time.Duration(req.Minutes) * time.Minute).Unix()
		}
		g.bans[ip] = ban
	}
	g.dirty = true
	g.flush()
	if g.applyErr != "" {
		return errors.New(g.applyErr)
	}
	return nil
}

func (w WebsiteService) UnbanWebsiteGuard(req dto.WebsiteGuardUnbanReq) error {
	StartWebsiteGuard()
	g := websiteGuard
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	for _, ip := range req.IPs {
		ip = strings.TrimSpace(ip)
		if _, ok := g.bans[ip]; ok {
			delete(g.bans, ip)
			delete(g.tracks, ip)
			g.dirty = true
		}
	}
	g.flush()
	if g.applyErr != "" {
		return errors.New(g.applyErr)
	}
	return nil
}
