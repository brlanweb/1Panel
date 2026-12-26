package service

import (
	"testing"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

// newTestGuard returns an empty blocklist that never touches the database.
func newTestGuard() *computeGuardState {
	return &computeGuardState{loaded: true, bans: map[string]*dto.ComputeGuardBan{}}
}

func withGuard(t *testing.T, g *computeGuardState) {
	saved := computeGuard
	computeGuard = g
	t.Cleanup(func() { computeGuard = saved })
}

// Whatever a caller does, only an operator may block it.
func TestComputeGuardNeverBlocksAutomatically(t *testing.T) {
	g := newTestGuard()
	withGuard(t, g)
	now := time.Now().UnixMilli()
	for i := 0; i < 2000; i++ {
		computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "203.0.113.5", Status: 401}, true)
		computeGuardObserve(dto.ComputeCallLog{Time: now, ClientIP: "203.0.113.5", Consumer: "app", Status: 500, PromptTokens: 1000000}, false)
	}
	if blocked, reason := computeGuardCheck("203.0.113.5", "app"); blocked || len(g.bans) != 0 {
		t.Fatalf("blocked automatically: %q %v", reason, g.bans)
	}
	if len(g.events) == 0 {
		t.Fatal("calls not recorded")
	}
}

func TestComputeGuardManualBan(t *testing.T) {
	g := newTestGuard()
	withGuard(t, g)
	u := &ComputeService{}
	req := dto.ComputeGuardBanReq{Kind: computeGuardKindIP, Targets: []string{"203.0.113.5"}, Minutes: 60}
	for i := 0; i < 2; i++ { // blocking again only renews the block
		if err := u.BanGuard(req); err != nil {
			t.Fatal(err)
		}
	}
	if err := u.BanGuard(dto.ComputeGuardBanReq{Kind: computeGuardKindKey, Targets: []string{"leaked"}}); err != nil {
		t.Fatal(err)
	}
	if blocked, reason := computeGuardCheck("203.0.113.5", ""); !blocked || reason != ComputeGuardReasonManual {
		t.Fatalf("IP not blocked: %v %q", blocked, reason)
	}
	if blocked, _ := computeGuardCheck("198.51.100.1", "leaked"); !blocked {
		t.Fatal("key not blocked")
	}
	if blocked, _ := computeGuardCheck("203.0.113.6", "app"); blocked {
		t.Fatal("unrelated caller blocked")
	}
	if info := u.GetGuard(); info.Total != 2 || info.BannedToday != 2 || info.BlockedToday != 2 {
		t.Fatalf("counters: %+v", info)
	}
	if err := u.UnbanGuard(dto.ComputeGuardUnbanReq{Targets: []dto.ComputeGuardUnbanTarget{{Kind: computeGuardKindIP, Target: "203.0.113.5"}}}); err != nil {
		t.Fatal(err)
	}
	if blocked, _ := computeGuardCheck("203.0.113.5", ""); blocked {
		t.Fatal("unblocked IP still refused")
	}
}

func TestComputeGuardManualCIDRExpiryAndUnban(t *testing.T) {
	g := newTestGuard()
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
	withGuard(t, newTestGuard())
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
	g := newTestGuard()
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
