package dto

// WebsiteGuardConfig is the scanner-ban rule (fail2ban style) applied to the
// access logs of every website on the node. Every threshold counts hits from
// one client IP inside the sliding Window; 0 disables that check.
type WebsiteGuardConfig struct {
	Enable bool `json:"enable"`
	// Window is the sliding window in seconds (fail2ban "findtime").
	Window int `json:"window" validate:"min=10,max=86400"`
	// MaxProbe: requests to well-known scanner paths (/.env, /.git,
	// /phpmyadmin, backup archives, ...) answered with 4xx.
	MaxProbe int `json:"maxProbe" validate:"min=0,max=100000"`
	// MaxAttack: requests carrying attack payloads (path traversal, SQL
	// injection, log4j, shell commands, ...), whatever the response.
	MaxAttack int `json:"maxAttack" validate:"min=0,max=100000"`
	// MaxNotFound: any 404 response.
	MaxNotFound int `json:"maxNotFound" validate:"min=0,max=100000"`
	// MaxRequests: all requests (CC / flood).
	MaxRequests int `json:"maxRequests" validate:"min=0,max=10000000"`
	// BanMinutes is the ban duration; 0 bans permanently.
	BanMinutes int      `json:"banMinutes" validate:"min=0,max=5256000"`
	Whitelist  []string `json:"whitelist"`
	Keywords   []string `json:"keywords"`
}

type WebsiteGuardBan struct {
	IP       string   `json:"ip"`
	Reason   string   `json:"reason"`
	Domain   string   `json:"domain"`
	Hits     int      `json:"hits"`
	Samples  []string `json:"samples"`
	LocZh    string   `json:"locZh"`
	LocEn    string   `json:"locEn"`
	BannedAt int64    `json:"bannedAt"`
	ExpireAt int64    `json:"expireAt"`
}

type WebsiteGuardInfo struct {
	Config       WebsiteGuardConfig `json:"config"`
	Bans         []WebsiteGuardBan  `json:"bans"`
	Total        int                `json:"total"`
	BannedToday  int                `json:"bannedToday"`
	BlockedToday int                `json:"blockedToday"`
	SitesLogged  int                `json:"sitesLogged"`
	ApplyError   string             `json:"applyError"`
	AppliedAt    int64              `json:"appliedAt"`
}

type WebsiteGuardBanReq struct {
	IPs     []string `json:"ips" validate:"required,min=1,max=500"`
	Minutes int      `json:"minutes" validate:"min=0,max=5256000"`
}

type WebsiteGuardUnbanReq struct {
	IPs []string `json:"ips" validate:"required,min=1,max=20000"`
}
