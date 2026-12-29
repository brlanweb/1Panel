package response

import (
	"time"

	"github.com/1Panel-dev/1Panel/agent/app/dto"
	"github.com/1Panel-dev/1Panel/agent/app/model"
)

type WebsiteDTO struct {
	model.Website
	ErrorLogPath  string `json:"errorLogPath"`
	AccessLogPath string `json:"accessLogPath"`
	SitePath      string `json:"sitePath"`
	AppName       string `json:"appName"`
	RuntimeName   string `json:"runtimeName"`
	RuntimeType   string `json:"runtimeType"`
	SiteDir       string `json:"siteDir"`
	OpenBaseDir   bool   `json:"openBaseDir"`
	Algorithm     string `json:"algorithm"`
	UDP           bool   `json:"udp"`

	Servers []dto.NginxUpstreamServer `json:"servers"`
}

type WebsiteRes struct {
	SSLDomainMismatch bool      `json:"sslDomainMismatch"`
	ID                uint      `json:"id"`
	CreatedAt         time.Time `json:"createdAt"`
	Protocol          string    `json:"protocol"`
	PrimaryDomain     string    `json:"primaryDomain"`
	Type              string    `json:"type"`
	Alias             string    `json:"alias"`
	Remark            string    `json:"remark"`
	Status            string    `json:"status"`
	ExpireDate        time.Time `json:"expireDate"`
	SitePath          string    `json:"sitePath"`
	AppName           string    `json:"appName"`
	RuntimeName       string    `json:"runtimeName"`
	SSLExpireDate     time.Time `json:"sslExpireDate"`
	SSLStatus         string    `json:"sslStatus"`
	AppInstallID      uint      `json:"appInstallId"`
	ChildSites        []string  `json:"childSites"`
	ParentSite        string    `json:"parentSite"`
	RuntimeType       string    `json:"runtimeType"`
	Favorite          bool      `json:"favorite"`
	SortOrder         int       `json:"sortOrder"`
	IPV6              bool      `json:"IPV6"`
	// Access / error log switches, so list consumers (cluster website
	// monitor) do not need one /websites/log/search call per site just to
	// learn whether the log is enabled — that call scans the whole file.
	AccessLog bool `json:"accessLog"`
	ErrorLog  bool `json:"errorLog"`
}

type WebsiteOption struct {
	WebsiteGroupID uint   `json:"webSiteGroupId"`
	ID             uint   `json:"id"`
	PrimaryDomain  string `json:"primaryDomain"`
	Alias          string `json:"alias"`
}

type WebsitePreInstallCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Version string `json:"version"`
	AppName string `json:"appName"`
}

type WebsiteNginxConfig struct {
	Enable bool         `json:"enable"`
	Params []NginxParam `json:"params"`
}

type WebsiteHTTPS struct {
	Enable                bool             `json:"enable"`
	HttpConfig            string           `json:"httpConfig"`
	GlobalRedirectPort    int              `json:"globalRedirectPort"`
	SiteRedirectPort      *int             `json:"siteRedirectPort"`
	RedirectPortManaged   bool             `json:"redirectPortManaged"`
	SSL                   model.WebsiteSSL `json:"SSL"`
	SSLProtocol           []string         `json:"SSLProtocol"`
	Algorithm             string           `json:"algorithm"`
	Hsts                  bool             `json:"hsts"`
	HstsIncludeSubDomains bool             `json:"hstsIncludeSubDomains"`
	HttpsPorts            []int            `json:"httpsPorts"`
	HttpsPort             string           `json:"httpsPort"`
	Http3                 bool             `json:"http3"`
}

type WebsiteLog struct {
	Enable  bool   `json:"enable"`
	Content string `json:"content"`
	End     bool   `json:"end"`
	Path    string `json:"path"`
}

// WebsiteLogTrend is the visitor trend of a website: hourly buckets for
// today, daily buckets for 7d / 30d. The slices share the same index.
type WebsiteLogTrend struct {
	Enable bool     `json:"enable"`
	Labels []string `json:"labels"`
	PV     []int    `json:"pv"`
	UV     []int    `json:"uv"`
	IPs    []int    `json:"ips"`
}

// WebsiteGeoPoint is a located address: the server, or an aggregated
// client location (Count = today's requests from it).
type WebsiteGeoPoint struct {
	IP      string  `json:"ip"`
	Name    string  `json:"name"`
	ISO     string  `json:"iso"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Located bool    `json:"located"`
	Count   int     `json:"count"`
}

type WebsiteGeoRank struct {
	Name   string `json:"name"`
	ISO    string `json:"iso,omitempty"`
	Count  int    `json:"count"`
	Bytes  int64  `json:"bytes"`
	Errors int    `json:"errors"`
}

type WebsiteGeoEvent struct {
	Banned  bool    `json:"banned"`
	Seq     int64   `json:"seq"`
	Time    int64   `json:"time"`
	IP      string  `json:"ip"`
	Domain  string  `json:"domain"`
	Method  string  `json:"method"`
	URL     string  `json:"url"`
	Status  int     `json:"status"`
	Bytes   int64   `json:"bytes"`
	Name    string  `json:"name"`
	ISO     string  `json:"iso"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Located bool    `json:"located"`
}

// WebsiteGeoIP is one client IP in today's top-requesters ranking.
type WebsiteGeoIP struct {
	IP     string `json:"ip"`
	Name   string `json:"name"`
	ISO    string `json:"iso"`
	Count  int    `json:"count"`
	Errors int    `json:"errors"`
	Banned bool   `json:"banned"`
}

// WebsiteGeoBan is a banned address placed on the realtime map.
type WebsiteGeoBan struct {
	IP       string  `json:"ip"`
	Reason   string  `json:"reason"`
	Domain   string  `json:"domain"`
	Name     string  `json:"name"`
	Hits     int     `json:"hits"`
	BannedAt int64   `json:"bannedAt"`
	ExpireAt int64   `json:"expireAt"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	Located  bool    `json:"located"`
}

// WebsiteGeoGuard is the scanner-ban summary shown on the realtime screen.
type WebsiteGeoGuard struct {
	Enable       bool            `json:"enable"`
	Total        int             `json:"total"`
	BannedToday  int             `json:"bannedToday"`
	BlockedToday int             `json:"blockedToday"`
	MaxRequests  int             `json:"maxRequests"`
	Window       int             `json:"window"`
	ApplyError   string          `json:"applyError"`
	Bans         []WebsiteGeoBan `json:"bans"`
}

// WebsiteLogGeo is the node-wide realtime access map: today's totals and
// rankings over every site with access log on, plus the newest requests.
type WebsiteLogGeo struct {
	Guard       WebsiteGeoGuard   `json:"guard"`
	TopIPs      []WebsiteGeoIP    `json:"topIps"`
	GeoReady    bool              `json:"geoReady"`
	Day         string            `json:"day"`
	Seq         int64             `json:"seq"`
	Server      WebsiteGeoPoint   `json:"server"`
	Total       int               `json:"total"`
	UniqueIPs   int               `json:"uniqueIps"`
	Traffic     int64             `json:"traffic"`
	Errors      int               `json:"errors"`
	SitesTotal  int               `json:"sitesTotal"`
	SitesLogged int               `json:"sitesLogged"`
	Hours       []int             `json:"hours"`
	Domains     []WebsiteGeoRank  `json:"domains"`
	Regions     []WebsiteGeoRank  `json:"regions"`
	Countries   []WebsiteGeoRank  `json:"countries"`
	Points      []WebsiteGeoPoint `json:"points"`
	Events      []WebsiteGeoEvent `json:"events"`
}

type PHPConfig struct {
	Params           map[string]string `json:"params"`
	DisableFunctions []string          `json:"disableFunctions"`
	UploadMaxSize    string            `json:"uploadMaxSize"`
	MaxExecutionTime string            `json:"maxExecutionTime"`
}

type NginxRewriteRes struct {
	Content string `json:"content"`
}

type WebsiteDirConfig struct {
	Dirs      []string `json:"dirs"`
	User      string   `json:"user"`
	UserGroup string   `json:"userGroup"`
	Msg       string   `json:"msg"`
}

type WebsiteHtmlRes struct {
	Content string `json:"content"`
}

type WebsiteRealIP struct {
	WebsiteID uint   `json:"websiteID" validate:"required"`
	Open      bool   `json:"open"`
	IPFrom    string `json:"ipFrom"`
	IPHeader  string `json:"ipHeader"`
	IPOther   string `json:"ipOther"`
}

type Resource struct {
	Name       string      `json:"name"`
	Type       string      `json:"type"`
	ResourceID uint        `json:"resourceID"`
	Detail     interface{} `json:"detail"`
}

type Database struct {
	Name         string `json:"name"`
	DatabaseName string `json:"databaseName"`
	Type         string `json:"type"`
	From         string `json:"from"`
	ID           uint   `json:"id"`
}

type WebsiteBatchPHPVersionResult struct {
	ID      uint   `json:"id"`
	Domain  string `json:"domain"`
	Status  string `json:"status"`
	Message string `json:"message"`
}
