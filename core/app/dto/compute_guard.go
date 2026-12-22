package dto

// ComputeGuardConfig is the abnormal-call rule of the model router. Every
// threshold counts inside the sliding Window (seconds); 0 disables a check.
type ComputeGuardConfig struct {
	Enable bool `json:"enable"`
	Window int  `json:"window" validate:"min=10,max=86400"`
	// MaxAuthFail: requests with a missing / invalid / disabled key from one IP.
	MaxAuthFail int `json:"maxAuthFail" validate:"min=0,max=1000000"`
	// MaxRequests: all requests of one key or one IP.
	MaxRequests int `json:"maxRequests" validate:"min=0,max=100000000"`
	// MaxFailures: failed calls of one key or one IP.
	MaxFailures int `json:"maxFailures" validate:"min=0,max=100000000"`
	// MaxTokens: prompt + completion tokens of one key or one IP.
	MaxTokens  int64    `json:"maxTokens" validate:"min=0"`
	BanMinutes int      `json:"banMinutes" validate:"min=0,max=5256000"`
	Whitelist  []string `json:"whitelist"`
}

type ComputeGuardBan struct {
	Kind     string `json:"kind"`   // ip | key
	Target   string `json:"target"` // IP / CIDR, or consumer name
	Reason   string `json:"reason"`
	Hits     int64  `json:"hits"`
	Model    string `json:"model"`
	Consumer string `json:"consumer"`
	ClientIP string `json:"clientIp"`
	LocZh    string `json:"locZh"`
	LocEn    string `json:"locEn"`
	Blocked  int64  `json:"blocked"`
	BannedAt int64  `json:"bannedAt"`
	ExpireAt int64  `json:"expireAt"`
}

type ComputeGuardInfo struct {
	Config       ComputeGuardConfig `json:"config"`
	Bans         []ComputeGuardBan  `json:"bans"`
	Total        int                `json:"total"`
	BannedToday  int                `json:"bannedToday"`
	BlockedToday int                `json:"blockedToday"`
}

type ComputeGuardBanReq struct {
	Kind    string   `json:"kind" validate:"required,oneof=ip key"`
	Targets []string `json:"targets" validate:"required,min=1,max=500"`
	Minutes int      `json:"minutes" validate:"min=0,max=5256000"`
}

type ComputeGuardUnbanTarget struct {
	Kind   string `json:"kind" validate:"required,oneof=ip key"`
	Target string `json:"target" validate:"required"`
}

type ComputeGuardUnbanReq struct {
	Targets []ComputeGuardUnbanTarget `json:"targets" validate:"required,min=1,max=20000,dive"`
}

// ComputeGuardEvent is one recent router call for the realtime screen.
type ComputeGuardEvent struct {
	Time       int64  `json:"time"`
	Consumer   string `json:"consumer"`
	Model      string `json:"model"`
	ClientIP   string `json:"clientIp"`
	Status     int    `json:"status"`
	Success    bool   `json:"success"`
	AuthFailed bool   `json:"authFailed"`
	Blocked    bool   `json:"blocked"`
	Tokens     int64  `json:"tokens"`
	LatencyMs  int64  `json:"latencyMs"`
	// Filled by the realtime screen only.
	LocZh   string  `json:"locZh,omitempty"`
	LocEn   string  `json:"locEn,omitempty"`
	Lat     float64 `json:"lat,omitempty"`
	Lon     float64 `json:"lon,omitempty"`
	Located bool    `json:"located,omitempty"`
}

type ComputeLiveRank struct {
	Name     string `json:"name"`
	Requests int64  `json:"requests"`
	Failures int64  `json:"failures"`
	Tokens   int64  `json:"tokens"`
	Blocked  bool   `json:"blocked"`
}

// ComputeLive is the AI model section of the realtime screen: the last hour
// of router traffic per minute, today's rankings and the guard state.
type ComputeLive struct {
	RouterEnabled bool                `json:"routerEnabled"`
	RouterRunning bool                `json:"routerRunning"`
	Requests      int64               `json:"requests"` // last 60 min
	Failures      int64               `json:"failures"`
	Tokens        int64               `json:"tokens"`
	AvgLatencyMs  float64             `json:"avgLatencyMs"`
	AvgTTFTMs     float64             `json:"avgTtftMs"`
	RPM           float64             `json:"rpm"` // last 5 min average
	TodayRequests int64               `json:"todayRequests"`
	TodayTokens   int64               `json:"todayTokens"`
	Minutes       []ComputeLiveMinute `json:"minutes"`
	Models        []ComputeLiveRank   `json:"models"`
	Consumers     []ComputeLiveRank   `json:"consumers"`
	Guard         ComputeGuardInfo    `json:"guard"`
	Events        []ComputeGuardEvent `json:"events"`
	// Call sources (client IPs) of the last 60 minutes, busiest first.
	Server      ComputeLiveServer   `json:"server"`
	Sources     []ComputeLiveSource `json:"sources"`
	SourceTotal int                 `json:"sourceTotal"`
	Regions     []ComputeLiveRegion `json:"regions"`
	GeoReady    bool                `json:"geoReady"`
}

type ComputeLiveServer struct {
	IP      string  `json:"ip"`
	LocZh   string  `json:"locZh"`
	LocEn   string  `json:"locEn"`
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	Located bool    `json:"located"`
}

// ComputeLiveSource is one caller IP of the model router.
type ComputeLiveSource struct {
	IP       string   `json:"ip"`
	LocZh    string   `json:"locZh"`
	LocEn    string   `json:"locEn"`
	Iso      string   `json:"iso"`
	Lat      float64  `json:"lat"`
	Lon      float64  `json:"lon"`
	Located  bool     `json:"located"`
	Private  bool     `json:"private"`
	Requests int64    `json:"requests"`
	Failures int64    `json:"failures"`
	AuthFail int64    `json:"authFail"`
	Refused  int64    `json:"refused"` // refused by the guard
	Tokens   int64    `json:"tokens"`
	Keys     []string `json:"keys"`
	Models   []string `json:"models"`
	Last     int64    `json:"last"` // unix ms
	Banned   bool     `json:"banned"`
	// Abnormal markers: authfail | failures | multikey | refused | burst
	Flags []string `json:"flags"`
}

type ComputeLiveRegion struct {
	Iso      string `json:"iso"`
	NameZh   string `json:"nameZh"`
	NameEn   string `json:"nameEn"`
	Requests int64  `json:"requests"`
	IPs      int    `json:"ips"`
}

type ComputeLiveMinute struct {
	Time     int64 `json:"time"` // unix ms
	Requests int64 `json:"requests"`
	Failures int64 `json:"failures"`
	Tokens   int64 `json:"tokens"`
}
