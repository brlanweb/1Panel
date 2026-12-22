<template>
    <div class="ls-body">
        <div v-if="notice" class="ls-notice" :class="{ 'is-error': !!errorMsg }">{{ notice }}</div>

        <section class="ls-kpis">
            <div v-for="k in kpis" :key="k.key" class="ls-kpi" :style="{ '--c': k.color }">
                <div class="ls-kpi__label">{{ k.label }}</div>
                <div class="ls-kpi__value">
                    {{ k.value }}
                    <small v-if="k.unit">{{ k.unit }}</small>
                </div>
                <i class="ls-kpi__glow" />
            </div>
        </section>

        <section class="ls-grid">
            <aside class="ls-col">
                <div class="ls-panel ls-panel--half">
                    <div class="ls-panel__title">{{ $t('cluster.screenDomainRank') }}</div>
                    <TransitionGroup v-if="data.domains.length" tag="ul" name="rk" class="rk-list">
                        <li v-for="(r, i) in data.domains" :key="r.name" class="rk">
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name" :title="r.name">{{ r.name }}</span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.count) }}
                                        <em>{{ share(r.count) }}</em>
                                    </span>
                                </div>
                                <div class="rk__bar">
                                    <i :style="{ width: barPct(r.count, data.domains[0].count) }" />
                                </div>
                            </div>
                        </li>
                    </TransitionGroup>
                    <div v-else class="ls-empty">{{ $t('commons.msg.noneData') }}</div>
                </div>
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">
                        {{ $t('cluster.screenIpRank') }}
                        <HelpTip v-if="floodHint" :content="floodHint" />
                    </div>
                    <TransitionGroup v-if="data.topIps.length" tag="ul" name="rk" class="rk-list">
                        <li v-for="(r, i) in data.topIps" :key="r.ip" class="rk" :class="{ 'is-banned': r.banned }">
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name" :title="r.ip + ' · ' + r.name">
                                        <b v-if="r.banned" class="rk__ban">{{ $t('cluster.screenBanned') }}</b>
                                        {{ r.ip }}
                                        <em class="rk__sub">{{ r.name }}</em>
                                    </span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.count) }}
                                        <em>{{ share(r.count) }}</em>
                                    </span>
                                </div>
                                <div class="rk__bar" :class="r.banned ? 'rk__bar--red' : 'rk__bar--amber'">
                                    <i :style="{ width: barPct(r.count, data.topIps[0].count) }" />
                                </div>
                            </div>
                        </li>
                    </TransitionGroup>
                    <div v-else class="ls-empty">{{ $t('commons.msg.noneData') }}</div>
                </div>
                <div class="ls-panel">
                    <div class="ls-panel__title">{{ $t('cluster.screenHourly') }}</div>
                    <div ref="hourRef" class="ls-hours" />
                </div>
            </aside>

            <GeoMap
                ref="mapRef"
                :server="data.server"
                :countries="data.countries"
                :points="data.points"
                :bans="banMarks"
                :server-label="$t('cluster.screenServer')"
                :client-label="$t('cluster.screenClients')"
                :ban-label="$t('cluster.screenBannedIp')"
            />

            <aside class="ls-col">
                <div class="ls-panel ls-panel--half">
                    <div class="ls-panel__title">{{ $t('cluster.screenRegionRank') }}</div>
                    <TransitionGroup v-if="data.regions.length" tag="ul" name="rk" class="rk-list">
                        <li v-for="(r, i) in data.regions" :key="r.name" class="rk">
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name" :title="r.name">
                                        <b v-if="r.iso" class="rk__iso">{{ r.iso }}</b>
                                        {{ r.name }}
                                    </span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.count) }}
                                        <em>{{ share(r.count) }}</em>
                                    </span>
                                </div>
                                <div class="rk__bar rk__bar--violet">
                                    <i :style="{ width: barPct(r.count, data.regions[0].count) }" />
                                </div>
                            </div>
                        </li>
                    </TransitionGroup>
                    <div v-else class="ls-empty">{{ $t('commons.msg.noneData') }}</div>
                </div>
                <div class="ls-panel ls-guard">
                    <div class="ls-panel__title">
                        {{ $t('cluster.screenGuard') }}
                        <span class="ls-guard__state" :class="guardState.cls">{{ guardState.text }}</span>
                    </div>
                    <div class="ls-guard__stats">
                        <div>
                            <b>{{ fmtInt(data.guard.total) }}</b>
                            <span>{{ $t('cluster.guardStatTotal') }}</span>
                        </div>
                        <div>
                            <b>{{ fmtInt(data.guard.bannedToday) }}</b>
                            <span>{{ $t('cluster.guardStatToday') }}</span>
                        </div>
                        <div>
                            <b>{{ fmtInt(data.guard.blockedToday) }}</b>
                            <span>{{ $t('cluster.guardStatBlocked') }}</span>
                        </div>
                    </div>
                    <TransitionGroup v-if="data.guard.bans.length" tag="ul" name="feed" class="ban-list">
                        <li v-for="b in data.guard.bans.slice(0, 6)" :key="b.ip + b.bannedAt" class="ban">
                            <span class="ban__reason" :class="'r-' + b.reason">
                                {{ $t('cluster.guardReason_' + b.reason) }}
                            </span>
                            <div class="ban__main">
                                <div class="ban__ip">{{ b.ip }}</div>
                                <div class="ban__meta">
                                    {{ b.name || '—' }}{{ b.domain ? ' · ' + b.domain : '' }}
                                    {{ b.hits ? ' · ' + b.hits + ' ' + $t('cluster.screenTimes') : '' }}
                                </div>
                            </div>
                            <span class="ban__time">{{ sinceText(b.bannedAt) }}</span>
                        </li>
                    </TransitionGroup>
                    <div v-else class="ls-empty ls-empty--sm">{{ $t('cluster.screenNoBans') }}</div>
                </div>
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">
                        {{ $t('cluster.screenFeed') }}
                        <span class="ls-qps">{{ qpsText }} QPS</span>
                    </div>
                    <TransitionGroup v-if="feed.length" tag="ul" name="feed" class="feed">
                        <li v-for="f in feed" :key="f.seq" class="feed__row" :class="{ 'is-banned': f.banned }">
                            <span class="feed__time">{{ f.clock }}</span>
                            <span class="feed__status" :class="statusClass(f.status)">{{ f.status }}</span>
                            <div class="feed__main">
                                <div class="feed__url" :title="f.domain + f.url">
                                    <b>{{ f.method }}</b>
                                    {{ f.domain }}{{ f.url }}
                                </div>
                                <div class="feed__meta">
                                    <b v-if="f.banned" class="rk__ban">{{ $t('cluster.screenBanned') }}</b>
                                    {{ f.ip }} · {{ f.name }}
                                </div>
                            </div>
                        </li>
                    </TransitionGroup>
                    <div v-else class="ls-empty">{{ $t('cluster.screenWaiting') }}</div>
                </div>
            </aside>
        </section>
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import type { EChartsType } from 'echarts/core';
import echarts from '@/utils/echarts';
import { getWebsiteLogGeo } from '@/api/modules/website';
import { Website } from '@/api/interface/website';
import GeoMap from '@/views/live-screen/geo-map.vue';
import HelpTip from '@/views/live-screen/help-tip.vue';
import {
    COLOR,
    barPct,
    clockOf,
    fmtCompact,
    fmtInt,
    isZh,
    sinceText,
    t,
    tooltipBase,
    visible,
} from '@/views/live-screen/utils';

defineOptions({ name: 'WebsiteLiveScreen' });

const props = defineProps({
    node: { type: String, required: true },
    active: { type: Boolean, default: true },
});
const emit = defineEmits<{ online: [value: boolean] }>();

const POLL_MS = 2000;
const FEED_SIZE = 60;

// ---------- helpers ----------
const splitBytes = (bytes: number): [string, string] => {
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let v = Math.max(0, bytes || 0);
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024;
        i++;
    }
    return [i === 0 ? String(Math.round(v)) : v.toFixed(v >= 100 ? 0 : v >= 10 ? 1 : 2), units[i]];
};
const statusClass = (s: number) => (s >= 500 ? 's5' : s >= 400 ? 's4' : s >= 300 ? 's3' : 's2');
const share = (v: number) => (data.value.total ? `${((v / data.value.total) * 100).toFixed(1)}%` : '');

// Eased number animation for the KPI tiles.
const rafs = new Set<number>();
const useTween = (src: () => number, ms = 900) => {
    const out = ref(0);
    let raf = 0;
    watch(
        src,
        (to) => {
            cancelAnimationFrame(raf);
            rafs.delete(raf);
            const from = out.value;
            const t0 = performance.now();
            const step = () => {
                // performance.now() on both ends: the rAF timestamp can be
                // earlier than t0, which would push k below 0 and overshoot.
                const k = Math.min(1, Math.max(0, (performance.now() - t0) / ms));
                out.value = from + (to - from) * (1 - Math.pow(1 - k, 3));
                rafs.delete(raf);
                if (k < 1) {
                    raf = requestAnimationFrame(step);
                    rafs.add(raf);
                }
            };
            raf = requestAnimationFrame(step);
            rafs.add(raf);
        },
        { immediate: true },
    );
    return out;
};

// ---------- state ----------
const emptyGuard = (): Website.WebSiteGeoGuard => ({
    enable: false,
    total: 0,
    bannedToday: 0,
    blockedToday: 0,
    maxRequests: 0,
    window: 0,
    applyError: '',
    bans: [],
});
const emptyData = (): Website.WebSiteLogGeo => ({
    geoReady: true,
    day: '',
    seq: 0,
    server: { ip: '', name: '', iso: '', lat: 0, lon: 0, located: false, count: 0 },
    total: 0,
    uniqueIps: 0,
    traffic: 0,
    errors: 0,
    sitesTotal: 0,
    sitesLogged: 0,
    hours: new Array(24).fill(0),
    domains: [],
    regions: [],
    countries: [],
    points: [],
    events: [],
    topIps: [],
    guard: emptyGuard(),
});

type FeedItem = Website.WebSiteGeoEvent & { clock: string };

const mapRef = ref<InstanceType<typeof GeoMap>>();
const hourRef = ref<HTMLElement>();
const data = ref<Website.WebSiteLogGeo>(emptyData());
const feed = ref<FeedItem[]>([]);
const loaded = ref(false);
const errorMsg = ref('');
const qps = ref(0);

let hourChart: EChartsType | undefined;
let pollTimer: number | undefined;
let qpsTimer: number | undefined;
let resizeObserver: ResizeObserver | undefined;
let lastSeq = 0;
let generation = 0;
let inflight = false;
const arrivals: Array<{ at: number; n: number }> = [];

const qpsTween = useTween(() => qps.value, 600);
const qpsText = computed(() => qpsTween.value.toFixed(1));
const totalTween = useTween(() => data.value.total);
const ipsTween = useTween(() => data.value.uniqueIps);
const trafficTween = useTween(() => data.value.traffic);
const errRate = computed(() => (data.value.total ? (data.value.errors / data.value.total) * 100 : 0));
const errTween = useTween(() => errRate.value);
const banTween = useTween(() => data.value.guard.bannedToday);

const kpis = computed(() => {
    const [tv, tu] = splitBytes(trafficTween.value);
    return [
        {
            key: 'reqs',
            label: t('cluster.screenTodayReqs'),
            value: fmtInt(totalTween.value),
            unit: '',
            color: COLOR.req,
        },
        {
            key: 'ips',
            label: t('cluster.screenTodayIps'),
            value: fmtInt(ipsTween.value),
            unit: '',
            color: COLOR.client,
        },
        { key: 'traffic', label: t('cluster.screenTodayTraffic'), value: tv, unit: tu, color: COLOR.resp },
        {
            key: 'err',
            label: t('cluster.screenErrorRate'),
            value: errTween.value.toFixed(2),
            unit: '%',
            color: COLOR.err,
        },
        { key: 'qps', label: t('cluster.screenQps'), value: qpsText.value, unit: 'req/s', color: COLOR.server },
        {
            key: 'ban',
            label: t('cluster.screenBannedToday'),
            value: fmtInt(banTween.value),
            unit: t('cluster.screenBlockedUnit', [fmtCompact(data.value.guard.blockedToday)]),
            color: COLOR.ban,
        },
    ];
});

const guardState = computed(() => {
    const g = data.value.guard;
    if (g.applyError) return { cls: 'is-err', text: t('cluster.screenGuardApplyErr') };
    if (g.enable) return { cls: 'is-on', text: t('cluster.screenGuardOn') };
    return { cls: 'is-off', text: t('cluster.screenGuardOff') };
});

// Why a busy IP is not banned: the request-count rule is off by default.
const floodHint = computed(() => {
    const g = data.value.guard;
    if (!g.enable || g.maxRequests > 0) return '';
    return t('cluster.screenFloodOffHelp');
});

const banMarks = computed(() =>
    data.value.guard.bans.map((b) => ({
        name: b.ip,
        lat: b.lat,
        lon: b.lon,
        located: b.located,
        lines: [
            [t('cluster.screenBanned'), b.name].filter(Boolean).join(' · '),
            [t('cluster.guardReason_' + b.reason), b.domain].filter(Boolean).join(' · '),
        ],
    })),
);

const notice = computed(() => {
    if (errorMsg.value) return errorMsg.value;
    if (!loaded.value) return '';
    if (data.value.sitesLogged === 0) return t('cluster.screenNoLogs');
    if (!data.value.geoReady) return t('cluster.screenNoGeo');
    if (!data.value.server.located) return t('cluster.screenNoServerLoc');
    return '';
});

// ---------- hourly chart ----------
const renderHours = () => {
    if (!visible(hourRef.value)) return;
    if (!hourChart) hourChart = echarts.init(hourRef.value, undefined, { renderer: 'canvas' });
    const cur = new Date().getHours();
    const fill = (top: string, bottom: string) => ({
        type: 'linear',
        x: 0,
        y: 0,
        x2: 0,
        y2: 1,
        colorStops: [
            { offset: 0, color: top },
            { offset: 1, color: bottom },
        ],
    });
    hourChart.setOption({
        grid: { left: 36, right: 6, top: 10, bottom: 20 },
        tooltip: {
            trigger: 'axis',
            axisPointer: { type: 'shadow', shadowStyle: { color: 'rgba(56,189,248,0.08)' } },
            ...tooltipBase,
            formatter: (ps: any) =>
                `${ps[0].axisValue}:00<br/><b>${fmtInt(ps[0].value)}</b> ${t('cluster.screenTimes')}`,
        },
        xAxis: {
            type: 'category',
            data: Array.from({ length: 24 }, (_, i) => String(i)),
            axisLine: { lineStyle: { color: 'rgba(148,163,184,0.25)' } },
            axisTick: { show: false },
            axisLabel: { color: '#64748b', fontSize: 10, interval: 3 },
        },
        yAxis: {
            type: 'value',
            minInterval: 1,
            splitLine: { lineStyle: { color: 'rgba(148,163,184,0.08)' } },
            axisLabel: { color: '#64748b', fontSize: 10, formatter: (v: number) => fmtCompact(v) },
        },
        series: [
            {
                type: 'bar',
                barWidth: '60%',
                itemStyle: { borderRadius: [3, 3, 0, 0], color: fill('#22d3ee', 'rgba(34,211,238,0.06)') },
                data: data.value.hours.map((v, i) =>
                    i === cur ? { value: v, itemStyle: { color: fill('#fbbf24', 'rgba(251,191,36,0.1)') } } : v,
                ),
            },
        ],
    });
};

// Requests per second over the last 10 seconds.
const updateQps = () => {
    const cutoff = Date.now() - 10000;
    while (arrivals.length && arrivals[0].at < cutoff) arrivals.shift();
    qps.value = arrivals.reduce((s, a) => s + a.n, 0) / 10;
};

const ingestEvents = (events: Website.WebSiteGeoEvent[], first: boolean) => {
    if (!events.length) return;
    const items = events.map((e) => ({ ...e, clock: clockOf(e.time) })).reverse();
    feed.value = [...items, ...feed.value].slice(0, FEED_SIZE);
    if (!first) arrivals.push({ at: Date.now(), n: events.length });
    const flights = (first ? events.slice(-8) : events).map((e) => ({
        lat: e.lat,
        lon: e.lon,
        located: e.located,
        err: e.status >= 400,
    }));
    // After the props (server position) have reached the map.
    nextTick(() => mapRef.value?.play(flights, POLL_MS));
};

// ---------- polling ----------
const poll = async () => {
    if (inflight || !props.active || document.hidden) return;
    inflight = true;
    const gen = generation;
    try {
        const res = await getWebsiteLogGeo({ after: lastSeq, limit: 200 }, props.node);
        if (gen !== generation || !res?.data) return;
        const d = res.data;
        // seq going backwards means the agent restarted: start over.
        const first = lastSeq === 0 || d.seq < lastSeq;
        lastSeq = d.seq;
        data.value = {
            ...d,
            hours: d.hours?.length ? d.hours : new Array(24).fill(0),
            events: [],
            // Agents older than the guard integration omit these two.
            topIps: d.topIps || [],
            guard: { ...emptyGuard(), ...(d.guard || {}), bans: d.guard?.bans || [] },
        };
        errorMsg.value = '';
        emit('online', true);
        loaded.value = true;
        renderHours();
        ingestEvents(d.events || [], first);
    } catch (e: any) {
        if (gen !== generation) return;
        emit('online', false);
        const status = e?.response?.status;
        errorMsg.value = status === 404 ? t('cluster.screenUnsupported') : e?.message || t('cluster.monitorLoadError');
        loaded.value = true;
    } finally {
        if (gen === generation) inflight = false;
    }
};

const startPolling = () => {
    stopPolling();
    poll();
    pollTimer = window.setInterval(poll, POLL_MS);
};
const stopPolling = () => {
    if (pollTimer) window.clearInterval(pollTimer);
    pollTimer = undefined;
};

const reset = () => {
    generation++;
    inflight = false;
    lastSeq = 0;
    data.value = emptyData();
    feed.value = [];
    arrivals.length = 0;
    qps.value = 0;
    loaded.value = false;
    errorMsg.value = '';
    mapRef.value?.clear();
    renderHours();
};

const revive = () =>
    nextTick(() => {
        renderHours();
        poll();
    });

const onVisibility = () => {
    if (!document.hidden) poll();
};

watch(
    () => props.node,
    () => {
        reset();
        poll();
    },
);
watch(
    () => props.active,
    (active) => {
        if (active) revive();
    },
);
// Route-level KeepAlive (menu tabs): the component is detached, not unmounted.
let deactivated = false;
onDeactivated(() => {
    deactivated = true;
    stopPolling();
});
onActivated(() => {
    if (!deactivated) return; // first activation is the mount itself
    deactivated = false;
    startPolling();
    if (props.active) revive();
});
watch(isZh, renderHours);

onMounted(() => {
    resizeObserver = new ResizeObserver(() => {
        if (hourChart && visible(hourRef.value)) hourChart.resize();
        else renderHours();
    });
    if (hourRef.value) resizeObserver.observe(hourRef.value);
    document.addEventListener('visibilitychange', onVisibility);
    qpsTimer = window.setInterval(updateQps, 250);
    startPolling();
});

onBeforeUnmount(() => {
    generation++;
    stopPolling();
    if (qpsTimer) window.clearInterval(qpsTimer);
    rafs.forEach((id) => cancelAnimationFrame(id));
    resizeObserver?.disconnect();
    document.removeEventListener('visibilitychange', onVisibility);
    hourChart?.dispose();
    hourChart = undefined;
});
</script>

<style scoped lang="scss" src="@/views/live-screen/screen.scss"></style>
<style scoped lang="scss">
.ls-guard {
    border-color: rgba(244, 63, 94, 0.22);
    background: linear-gradient(180deg, rgba(48, 14, 30, 0.55), rgba(6, 16, 32, 0.75));

    .ls-panel__title {
        border-left-color: #f43f5e;
    }

    &__state {
        display: inline-flex;
        align-items: center;
        gap: 5px;
        padding: 1px 8px;
        font-size: 10px;
        font-weight: 600;
        border-radius: 10px;

        &::before {
            content: '';
            width: 6px;
            height: 6px;
            border-radius: 50%;
            background: currentColor;
        }

        &.is-on {
            color: #34d399;
            background: rgba(52, 211, 153, 0.12);

            &::before {
                box-shadow: 0 0 6px currentColor;
                animation: ls-blink 1.6s infinite;
            }
        }

        &.is-off {
            color: #94a3b8;
            background: rgba(148, 163, 184, 0.12);
        }

        &.is-err {
            color: #fb7185;
            background: rgba(251, 113, 133, 0.14);
        }
    }

    &__stats {
        display: grid;
        grid-template-columns: repeat(3, 1fr);
        gap: 6px;
        margin-bottom: 8px;

        div {
            display: flex;
            flex-direction: column;
            align-items: center;
            padding: 6px 0;
            background: rgba(244, 63, 94, 0.06);
            border: 1px solid rgba(244, 63, 94, 0.14);
            border-radius: 6px;
        }

        b {
            font-size: 18px;
            line-height: 1.2;
            color: #fda4af;
            text-shadow: 0 0 12px rgba(244, 63, 94, 0.55);
        }

        span {
            margin-top: 2px;
            font-size: 10px;
            color: var(--ls-muted);
        }
    }
}

.ban-list {
    max-height: 112px;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
}

.ban {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 5px 2px;
    border-bottom: 1px dashed rgba(244, 63, 94, 0.14);

    &__reason {
        flex: none;
        min-width: 58px;
        padding: 1px 4px;
        font-size: 10px;
        font-weight: 600;
        text-align: center;
        border-radius: 4px;
        color: #fda4af;
        background: rgba(244, 63, 94, 0.14);

        &.r-probe {
            color: #fbbf24;
            background: rgba(251, 191, 36, 0.12);
        }

        &.r-notfound {
            color: #c4b5fd;
            background: rgba(167, 139, 250, 0.14);
        }

        &.r-flood {
            color: #7dd3fc;
            background: rgba(56, 189, 248, 0.14);
        }

        &.r-manual {
            color: #cbd5e1;
            background: rgba(148, 163, 184, 0.14);
        }
    }

    &__main {
        flex: 1;
        min-width: 0;
    }

    &__ip {
        font-size: 12px;
        font-weight: 600;
        color: #fecdd3;
    }

    &__meta {
        overflow: hidden;
        font-size: 10px;
        color: var(--ls-muted);
        white-space: nowrap;
        text-overflow: ellipsis;
    }

    &__time {
        flex: none;
        font-size: 10px;
        color: #64748b;
    }
}

.ls-hours {
    height: 170px;
}
</style>
