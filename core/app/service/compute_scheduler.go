package service

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
	"github.com/1Panel-dev/1Panel/core/app/model"
	"github.com/1Panel-dev/1Panel/core/app/repo"
	"github.com/1Panel-dev/1Panel/core/buserr"
	"github.com/1Panel-dev/1Panel/core/global"
	"gorm.io/gorm"
)

// Slow watcher (core side). Request level routing — health ejection and
// load-aware weighting — lives in the router.
//
// Replicas are deployed by hand (vLLM → cluster deployment): deploying a
// model is too involved to be done unattended, so there is no automatic
// scale up / down. Every 30s this loop only checks the optical fabric of
// the hosts that carry multi-host instances and raises alerts that the
// operator can dismiss.

const (
	computeSchedTick   = 30 * time.Second
	computeSuggestKeep = 10 * time.Minute
)

type computeSchedState struct {
	mu          sync.Mutex
	suggestions map[string]dto.ComputeSuggestion
	dismissed   map[string]time.Time
}

var computeSched = &computeSchedState{
	suggestions: map[string]dto.ComputeSuggestion{},
	dismissed:   map[string]time.Time{},
}

func computeExpr(expr string, args ...interface{}) interface{} { return gorm.Expr(expr, args...) }

var computeBackgroundOnce sync.Once

func computeSchedulerLoop() {
	defer func() {
		if r := recover(); r != nil {
			global.LOG.Errorf("compute scheduler panic: %v", r)
			time.Sleep(computeSchedTick)
			go computeSchedulerLoop()
		}
	}()
	// Restarted after a panic: the usage flush and log janitor are still
	// running and must not be started twice (a second flush loop doubled
	// the database writes).
	computeBackgroundOnce.Do(func() {
		go computeUsageFlushLoop()
		go computeCallLogJanitor()
		go computeGuardJanitor()
	})
	time.Sleep(45 * time.Second)
	ticker := time.NewTicker(computeSchedTick)
	defer ticker.Stop()
	for {
		computeSchedRound()
		<-ticker.C
	}
}

func computeSchedRound() {
	insts, err := repo.ComputeInstanceRepo.List()
	if err != nil {
		return
	}
	hosts := computeHostMap()
	now := time.Now()
	fresh := map[string]dto.ComputeSuggestion{}

	// Fabric health of domains that carry multi-host instances.
	for _, in := range insts {
		ids := computeParseIDs(in.HostIDs)
		if len(ids) < 2 || in.Status == model.ComputeInstStopped {
			continue
		}
		var bad []string
		for _, id := range ids {
			for _, r := range computeState.hostRealtime(id).Rdma {
				if r.ErrDelta > 0 || (r.NetDev != "" && r.State != "ACTIVE" && computeLinkUses(id, r.NetDev)) {
					bad = append(bad, fmt.Sprintf("%s/%s", hosts[id].Name, r.Dev))
				}
			}
		}
		if len(bad) > 0 {
			id := fmt.Sprintf("fabric:%d", in.ID)
			fresh[id] = dto.ComputeSuggestion{ID: id, Kind: "fabric", ServedName: in.ServedName, InstanceID: in.ID,
				HostIDs: ids, Severity: "critical", CreatedAt: now.UnixMilli(),
				Reason: "RDMA errors / link down: " + strings.Join(bad, ", ")}
		}
	}

	computeSched.mu.Lock()
	defer computeSched.mu.Unlock()
	for id, t := range computeSched.dismissed {
		if now.Sub(t) > computeSuggestKeep {
			delete(computeSched.dismissed, id)
		}
	}
	for id := range fresh {
		if _, ok := computeSched.dismissed[id]; ok {
			delete(fresh, id)
		} else if old, ok := computeSched.suggestions[id]; ok {
			s := fresh[id]
			s.CreatedAt = old.CreatedAt
			fresh[id] = s
		}
	}
	computeSched.suggestions = fresh
}

func computeLinkUses(hostID uint, iface string) bool {
	links, _ := computeLinks()
	for _, l := range links {
		if (l.HostAID == hostID && l.IfaceA == iface) || (l.HostBID == hostID && l.IfaceB == iface) {
			return true
		}
	}
	return false
}

// ---- service methods ------------------------------------------------------

func (u *ComputeService) Suggestions() []dto.ComputeSuggestion {
	computeSched.mu.Lock()
	defer computeSched.mu.Unlock()
	res := make([]dto.ComputeSuggestion, 0, len(computeSched.suggestions))
	for _, s := range computeSched.suggestions {
		res = append(res, s)
	}
	sev := map[string]int{"critical": 0, "warning": 1, "info": 2}
	sort.Slice(res, func(i, j int) bool {
		if sev[res[i].Severity] != sev[res[j].Severity] {
			return sev[res[i].Severity] < sev[res[j].Severity]
		}
		return res[i].ID < res[j].ID
	})
	return res
}

// DismissSuggestion hides an alert for computeSuggestKeep.
func (u *ComputeService) DismissSuggestion(req dto.ComputeSuggestionOpReq) error {
	computeSched.mu.Lock()
	defer computeSched.mu.Unlock()
	if _, ok := computeSched.suggestions[req.ID]; !ok {
		return buserr.New("ErrRecordNotFound")
	}
	delete(computeSched.suggestions, req.ID)
	computeSched.dismissed[req.ID] = time.Now()
	return nil
}
