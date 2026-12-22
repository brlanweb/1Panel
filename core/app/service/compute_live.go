package service

import (
	"sort"
	"time"

	"github.com/1Panel-dev/1Panel/core/app/dto"
)

// Live is the AI model section of the realtime screen. It reads only the
// in-memory per-minute aggregates of the router, so polling it every few
// seconds costs nothing.
func (u *ComputeService) Live() dto.ComputeLive {
	now := time.Now()
	nowMin := now.Unix() / 60
	from := nowMin - 59
	res := dto.ComputeLive{Minutes: make([]dto.ComputeLiveMinute, 0, 60),
		Models: []dto.ComputeLiveRank{}, Consumers: []dto.ComputeLiveRank{}, Events: []dto.ComputeGuardEvent{},
		Sources: []dto.ComputeLiveSource{}, Regions: []dto.ComputeLiveRegion{}}

	byMin := map[int64]*dto.ComputeLiveMinute{}
	models := map[string]*dto.ComputeLiveRank{}
	consumers := map[string]*dto.ComputeLiveRank{}
	var ttftSum, ttftN, latSum, recent int64

	s := computeCallLogs
	s.mu.RLock()
	for minute, m := range s.minutes {
		if minute < from || minute > nowMin {
			continue
		}
		b := byMin[minute]
		if b == nil {
			b = &dto.ComputeLiveMinute{Time: minute * 60000}
			byMin[minute] = b
		}
		for k, a := range m {
			b.Requests += a.req
			b.Failures += a.fail
			b.Tokens += a.prompt + a.completion
			res.Requests += a.req
			res.Failures += a.fail
			res.Tokens += a.prompt + a.completion
			ttftSum += a.ttftSum
			ttftN += a.ttftN
			latSum += a.latSum
			if minute > nowMin-5 {
				recent += a.req
			}
			for _, pair := range []struct {
				m    map[string]*dto.ComputeLiveRank
				name string
			}{{models, k.model}, {consumers, k.consumer}} {
				if pair.name == "" {
					continue
				}
				r := pair.m[pair.name]
				if r == nil {
					r = &dto.ComputeLiveRank{Name: pair.name}
					pair.m[pair.name] = r
				}
				r.Requests += a.req
				r.Failures += a.fail
				r.Tokens += a.prompt + a.completion
			}
		}
	}
	s.mu.RUnlock()

	for m := from; m <= nowMin; m++ {
		if b := byMin[m]; b != nil {
			res.Minutes = append(res.Minutes, *b)
		} else {
			res.Minutes = append(res.Minutes, dto.ComputeLiveMinute{Time: m * 60000})
		}
	}
	res.AvgTTFTMs = computeAvg(ttftSum, ttftN)
	res.AvgLatencyMs = computeAvg(latSum, res.Requests)
	res.RPM = float64(recent) / 5

	totals := computeUsageTotals("", "")
	res.TodayRequests, res.TodayTokens = totals.TodayRequests, totals.TodayTokens

	if live := computeRouter.live.Load(); live != nil {
		res.RouterEnabled = live.Enabled
	}
	computeRouter.mu.Lock()
	res.RouterRunning = computeRouter.running
	computeRouter.mu.Unlock()

	res.Guard = u.GetGuard()
	blockedKeys := map[string]bool{}
	for _, b := range res.Guard.Bans {
		if b.Kind == computeGuardKindKey {
			blockedKeys[b.Target] = true
		}
	}
	if len(res.Guard.Bans) > 30 {
		res.Guard.Bans = res.Guard.Bans[:30]
	}
	rank := func(m map[string]*dto.ComputeLiveRank, mark bool) []dto.ComputeLiveRank {
		out := make([]dto.ComputeLiveRank, 0, len(m))
		for _, r := range m {
			if mark {
				r.Blocked = blockedKeys[r.Name]
			}
			out = append(out, *r)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Requests != out[j].Requests {
				return out[i].Requests > out[j].Requests
			}
			return out[i].Name < out[j].Name
		})
		if len(out) > 10 {
			out = out[:10]
		}
		return out
	}
	res.Models = rank(models, false)
	res.Consumers = rank(consumers, true)

	g := computeGuard
	g.mu.Lock()
	n := len(g.events)
	start := n - 40
	if start < 0 {
		start = 0
	}
	for i := n - 1; i >= start; i-- {
		res.Events = append(res.Events, g.events[i])
	}
	g.mu.Unlock()
	computeLiveSources(&res, now)
	return res
}
