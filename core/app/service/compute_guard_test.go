package service

import (
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

// newTestGuard returns an enabled guard that never touches the database.
func newTestGuard(cfg dto.ComputeGuardConfig) *computeGuardState {
	cfg.Enable = true
	if cfg.Window == 0 {
		cfg.Window = 600
	}
	g := &computeGuardState{loaded: true, cfg: cfg,
		bans: map[string]*dto.ComputeGuardBan{}, tracks: map[string]*computeGuardTrack{}}
	g.compile()
	return g
}

func withGuard(t *testing.T, g *computeGuardState) {
	saved := computeGuard
	computeGuard = g
	t.Cleanup(func() { computeGuard = saved })
}

func TestComputeGuardBlocksKeyGuessingIP(t *testing.T) {
	g := newTestGuard(dto.ComputeGuardConfig{MaxAuthFail: 5, BanMinutes: 60})
	withGuard(t, g)
	now := time.Now().UnixMilli()
	for i := 0; i < 4; i++ {
		computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "203.0.113.5", Status: 401}, true)
	}
	if blocked, _ := computeGuardCheck("203.0.113.5", ""); blocked {
		t.Fatal("blocked before the threshold")
	}
	computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "203.0.113.5", Status: 401}, true)
	blocked, reason := computeGuardCheck("203.0.113.5", "")
	if !blocked || reason != ComputeGuardReasonAuth {
		t.Fatalf("expected authfail block, got %v %q", blocked, reason)
	}
	if g.blockedDay != 1 || g.bannedDay != 1 {
		t.Fatalf("counters: banned=%d blocked=%d", g.bannedDay, g.blockedDay)
	}
	// Another IP is not affected.
	if blocked, _ := computeGuardCheck("203.0.113.6", ""); blocked {
		t.Fatal("unrelated IP blocked")
	}
}

func TestComputeGuardBlocksRunawayKeyAcrossIPs(t *testing.T) {
	g := newTestGuard(dto.ComputeGuardConfig{MaxRequests: 10, BanMinutes: 0})
	withGuard(t, g)
	now := time.Now().UnixMilli()
	// A leaked key used from 10 different IPs: no single IP reaches 10,
	// but the key does.
	for i := 0; i < 10; i++ {
		ip := "198.51.100." + string(rune('1'+i%9))
		computeGuardObserve(dto.ComputeCallLog{Time: now, Consumer: "leaked", Model: "qwen", ClientIP: ip, Success: true}, false)
	}
	blocked, reason := computeGuardCheck("", "leaked")
	if !blocked || reason != ComputeGuardReasonRequests {
		t.Fatalf("key not blocked: %v %q", blocked, reason)
	}
	b := g.bans[computeGuardKey(computeGuardKindKey, "leaked")]
	if b == nil || b.ExpireAt != 0 || b.Model != "qwen" {
		t.Fatalf("unexpected ban: %+v", b)
	}
}

func TestComputeGuardTokenBudget(t *testing.T) {
	g := newTestGuard(dto.ComputeGuardConfig{MaxTokens: 100000, BanMinutes: 30})
	withGuard(t, g)
	now := time.Now().UnixMilli()
	computeGuardObserve(dto.ComputeCallLog{Time: now, Consumer: "app", ClientIP: "203.0.113.9", Success: true, PromptTokens: 60000, CompletionTokens: 30000}, false)
	if blocked, _ := computeGuardCheck("", "app"); blocked {
		t.Fatal("blocked under the token budget")
	}
	computeGuardObserve(dto.ComputeCallLog{Time: now, Consumer: "app", ClientIP: "203.0.113.9", Success: true, PromptTokens: 20000}, false)
	if blocked, reason := computeGuardCheck("", "app"); !blocked || reason != ComputeGuardReasonTokens {
		t.Fatalf("token budget not enforced: %v %q", blocked, reason)
	}
}

func TestComputeGuardWhitelistDisabledAndOldCalls(t *testing.T) {
	g := newTestGuard(dto.ComputeGuardConfig{MaxAuthFail: 2, Whitelist: []string{"10.0.0.0/8"}})
	withGuard(t, g)
	now := time.Now()
	for i := 0; i < 5; i++ {
		computeGuardObserve(dto.ComputeCallLog{Time: now.UnixMilli(), ClientIP: "10.1.2.3"}, true)
		computeGuardObserve(dto.ComputeCallLog{Time: now.Add(-time.Hour).UnixMilli(), ClientIP: "203.0.113.20"}, true)
	}
	if blocked, _ := computeGuardCheck("10.1.2.3", ""); blocked {
		t.Fatal("whitelisted network blocked")
	}
	if blocked, _ := computeGuardCheck("203.0.113.20", ""); blocked {
		t.Fatal("calls outside the window must not block")
	}
	g.cfg.Enable = false
	for i := 0; i < 5; i++ {
		computeGuardObserve(dto.ComputeCallLog{Time: now.UnixMilli(), ClientIP: "203.0.113.21"}, true)
	}
	if blocked, _ := computeGuardCheck("203.0.113.21", ""); blocked {
		t.Fatal("disabled guard blocked")
	}
}

func TestComputeGuardManualCIDRExpiryAndUnban(t *testing.T) {
	g := newTestGuard(dto.ComputeGuardConfig{})
	withGuard(t, g)
	g.bans[computeGuardKey(computeGuardKindIP, "203.0.113.0/24")] = &dto.ComputeGuardBan{
		Kind: computeGuardKindIP, Target: "203.0.113.0/24", Reason: ComputeGuardReasonManual}
	if blocked, _ := computeGuardCheck("203.0.113.77", ""); !blocked {
		t.Fatal("CIDR block not enforced")
	}
	g.bans[computeGuardKey(computeGuardKindKey, "old")] = &dto.ComputeGuardBan{
		Kind: computeGuardKindKey, Target: "old", Reason: ComputeGuardReasonManual, ExpireAt: time.Now().Add(-time.Minute).Unix()}
	if blocked, _ := computeGuardCheck("", "old"); blocked {
		t.Fatal("expired block still enforced")
	}
	delete(g.bans, computeGuardKey(computeGuardKindIP, "203.0.113.0/24"))
	if blocked, _ := computeGuardCheck("203.0.113.77", ""); blocked {
		t.Fatal("unblocked range still enforced")
	}
}

func TestComputeLiveAggregates(t *testing.T) {
	saved := computeCallLogs
	defer func() { computeCallLogs = saved }()
	computeCallLogs = newTestLogStore(100)
	withGuard(t, newTestGuard(dto.ComputeGuardConfig{}))
	now := time.Now()
	for i := 0; i < 3; i++ {
		computeCallLogs.add(dto.ComputeCallLog{Time: now.UnixMilli(), Model: "qwen", Consumer: "app", Success: true, PromptTokens: 10, CompletionTokens: 5, LatencyMs: 100})
	}
	computeCallLogs.add(dto.ComputeCallLog{Time: now.Add(-2 * time.Hour).UnixMilli(), Model: "old", Consumer: "x", Success: true})
	live := (&ComputeService{}).Live()
	if live.Requests != 3 || live.Tokens != 45 || len(live.Minutes) != 60 {
		t.Fatalf("live: req=%d tokens=%d minutes=%d", live.Requests, live.Tokens, len(live.Minutes))
	}
	if len(live.Models) != 1 || live.Models[0].Name != "qwen" || live.Models[0].Requests != 3 {
		t.Fatalf("models: %+v", live.Models)
	}
}

func TestComputeLiveSources(t *testing.T) {
	savedLogs, savedSrc := computeCallLogs, computeSources
	defer func() { computeCallLogs, computeSources = savedLogs, savedSrc }()
	computeCallLogs = newTestLogStore(100)
	computeSources = &computeSourceStore{minutes: map[int64]map[string]*computeSourceAgg{}}
	g := newTestGuard(dto.ComputeGuardConfig{})
	g.cfg.Enable = false
	withGuard(t, g)
	now := time.Now().UnixMilli()
	for i := 0; i < 4; i++ {
		computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "203.0.113.50", Status: 401}, true)
	}
	for _, k := range []string{"a", "b", "c"} {
		computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "198.51.100.7", Consumer: k, Model: "qwen", Success: true, PromptTokens: 5}, false)
	}
	computeSourceBlocked("198.51.100.9", "")
	g.bans[computeGuardKey(computeGuardKindIP, "198.51.100.0/24")] = &dto.ComputeGuardBan{Kind: computeGuardKindIP, Target: "198.51.100.0/24"}
	// Outside the hour: ignored.
	computeGuardObserve(dto.ComputeCallLog{Time: now - 2*3600*1000, ClientIP: "192.0.2.1", Success: true}, false)

	live := (&ComputeService{}).Live()
	if live.SourceTotal != 3 || len(live.Sources) != 3 {
		t.Fatalf("sources: total=%d %+v", live.SourceTotal, live.Sources)
	}
	first := live.Sources[0]
	if first.IP != "203.0.113.50" || first.AuthFail != 4 || !contains(first.Flags, "authfail") || first.Banned {
		t.Fatalf("auth-failing source not first: %+v", first)
	}
	for _, s := range live.Sources {
		switch s.IP {
		case "198.51.100.7":
			if len(s.Keys) != 3 || !contains(s.Flags, "multikey") || s.Tokens != 15 || !s.Banned {
				t.Fatalf("multikey source: %+v", s)
			}
		case "198.51.100.9":
			if s.Refused != 1 || !contains(s.Flags, "refused") {
				t.Fatalf("refused source: %+v", s)
			}
		}
	}
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
