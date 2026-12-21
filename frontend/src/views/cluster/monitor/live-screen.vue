<template>
    <div ref="rootRef" class="ls" :class="{ 'is-fs': isFullscreen }">
        <div class="ls-bg" />
        <header class="ls-head">
            <div class="ls-head__left">
                <div class="ls-title">
                    <span class="ls-title__mark" />
                    {{ $t('cluster.screenTitle') }}
                </div>
                <div class="ls-sub">
                    {{ $t('cluster.screenSubtitle', [nodeLabel, data.sitesLogged, data.sitesTotal]) }}
                </div>
            </div>
            <div class="ls-head__right">
                <span class="ls-live" :class="{ 'is-off': paused || !!errorMsg }">
                    <i />
                    {{ paused ? $t('cluster.screenPaused') : $t('cluster.screenLive') }}
                </span>
                <span class="ls-clock">{{ clock }}</span>
                <button class="ls-btn" type="button" @click="togglePause">
                    {{ paused ? $t('cluster.screenResume') : $t('cluster.screenPause') }}
                </button>
                <button class="ls-btn" type="button" @click="toggleFullscreen">
                    {{ isFullscreen ? $t('cluster.screenExitFullscreen') : $t('cluster.screenFullscreen') }}
                </button>
            </div>
        </header>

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
                        <span v-if="floodHint" class="ls-hint" :title="floodHint">
                            {{ $t('cluster.screenFloodOff') }}
                        </span>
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

            <main class="ls-map">
                <div ref="mapRef" class="ls-map__chart" />
                <div class="ls-srv">
                    <i class="ls-srv__dot" />
                    <span class="ls-srv__label">{{ $t('cluster.screenServer') }}</span>
                    <b>{{ data.server.ip || '—' }}</b>
                    <span v-if="data.server.name" class="ls-srv__loc">{{ data.server.name }}</span>
                </div>
                <div class="ls-legend">
                    <span>
                        <i class="ln ln--req" />
                        {{ $t('cluster.screenLegendReq') }}
                    </span>
                    <span>
                        <i class="ln ln--resp" />
                        {{ $t('cluster.screenLegendResp') }}
                    </span>
                    <span>
                        <i class="ln ln--err" />
                        {{ $t('cluster.screenLegendErr') }}
                    </span>
                    <span>
                        <i class="pt pt--srv" />
                        {{ $t('cluster.screenServer') }}
                    </span>
                    <span>
                        <i class="pt pt--cli" />
                        {{ $t('cluster.screenClients') }}
                    </span>
                    <span>
                        <i class="pt pt--ban" />
                        {{ $t('cluster.screenBannedIp') }}
                    </span>
                </div>
                <div class="ls-heat">
                    <span>{{ $t('cluster.screenCountryHeat') }}</span>
                    <i class="ls-heat__bar" />
                    <span>0 – {{ fmtCompact(maxCountry) }}</span>
                </div>
            </main>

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
import worldJson from '@/assets/json/geo/world.json';
import { getWebsiteLogGeo } from '@/api/modules/website';
import { Website } from '@/api/interface/website';
import i18n from '@/lang';

defineOptions({ name: 'WebsiteLiveScreen' });

const props = defineProps({
    node: { type: String, required: true },
    nodeLabel: { type: String, default: '' },
    active: { type: Boolean, default: true },
});

// ---------- constants ----------
const POLL_MS = 2000;
const FLY_SECONDS = 1.4; // one leg of the request / response animation
const MAX_ANIM_PER_POLL = 30; // bursts are sampled so the map stays readable
const MAX_LINES = 160;
const FEED_SIZE = 60;
const COLOR = {
    req: '#38bdf8',
    resp: '#34d399',
    err: '#fb7185',
    server: '#fbbf24',
    client: '#c084fc',
    ban: '#f43f5e',
};
const MAP_NAME = 'website-monitor-world';

type Feature = { properties: { name: string; zh: string; iso: string } };
const features = (worldJson as unknown as { features: Feature[] }).features;
const isoToFeature = new Map(features.map((f) => [f.properties.iso, f.properties.name]));
const featureZh = new Map(features.map((f) => [f.properties.name, f.properties.zh]));
// The bundled map draws these inside the China feature.
['TW', 'HK', 'MO'].forEach((iso) => isoToFeature.set(iso, isoToFeature.get('CN') || 'China'));
if (!echarts.getMap(MAP_NAME)) {
    echarts.registerMap(MAP_NAME, worldJson as any);
}

// ---------- helpers ----------
const t = (key: string, args?: unknown[]) => (args ? i18n.global.t(key, args as any) : i18n.global.t(key));
const isZh = computed(() => String(i18n.global.locale.value || '').startsWith('zh'));
const fmtInt = (n: number) => Math.round(n || 0).toLocaleString();
const fmtCompact = (n: number) =>
    new Intl.NumberFormat(isZh.value ? 'zh-CN' : 'en', { notation: 'compact', maximumFractionDigits: 1 }).format(
        n || 0,
    );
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
const escapeHtml = (s: string) =>
    String(s ?? '').replace(
        /[&<>"']/g,
        (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] as string,
    );
const pad = (n: number) => String(n).padStart(2, '0');
const clockOf = (ms: number) => {
    const d = new Date(ms);
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
};
const statusClass = (s: number) => (s >= 500 ? 's5' : s >= 400 ? 's4' : s >= 300 ? 's3' : 's2');
const barPct = (v: number, max: number) => `${max ? Math.max(3, (v / max) * 100) : 0}%`;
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

const rootRef = ref<HTMLElement>();
const mapRef = ref<HTMLElement>();
const hourRef = ref<HTMLElement>();
const data = ref<Website.WebSiteLogGeo>(emptyData());
const feed = ref<FeedItem[]>([]);
const loaded = ref(false);
const errorMsg = ref('');
const paused = ref(false);
const isFullscreen = ref(false);
const clock = ref(clockOf(Date.now()));
const qps = ref(0);

let mapChart: EChartsType | undefined;
let hourChart: EChartsType | undefined;
let pollTimer: number | undefined;
let clockTimer: number | undefined;
let sweepTimer: number | undefined;
let resizeObserver: ResizeObserver | undefined;
let lastSeq = 0;
let generation = 0;
let inflight = false;
const pending = new Set<number>();
const arrivals: Array<{ at: number; n: number }> = [];

type Fly = { id: string; coords: [number[], number[]]; expire: number };
type Hit = { id: string; value: number[]; err: boolean; expire: number };
const flies: Record<'req' | 'resp' | 'err', Fly[]> = { req: [], resp: [], err: [] };
let hits: Hit[] = [];
let flySeq = 0;

const maxCountry = computed(() => data.value.countries.reduce((m, c) => Math.max(m, c.count), 0));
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

const sinceText = (sec: number) => {
    const d = Math.max(0, Math.floor(Date.now() / 1000 - sec));
    if (d < 60) return t('cluster.screenAgoSec', [d]);
    if (d < 3600) return t('cluster.screenAgoMin', [Math.floor(d / 60)]);
    if (d < 86400) return t('cluster.screenAgoHour', [Math.floor(d / 3600)]);
    return t('cluster.screenAgoDay', [Math.floor(d / 86400)]);
};

const notice = computed(() => {
    if (errorMsg.value) return errorMsg.value;
    if (!loaded.value) return '';
    if (data.value.sitesLogged === 0) return t('cluster.screenNoLogs');
    if (!data.value.geoReady) return t('cluster.screenNoGeo');
    if (!data.value.server.located) return t('cluster.screenNoServerLoc');
    return '';
});

// ---------- charts ----------
const tooltipBase = {
    backgroundColor: 'rgba(6, 18, 36, 0.94)',
    borderColor: 'rgba(56, 189, 248, 0.35)',
    borderWidth: 1,
    padding: [8, 12],
    textStyle: { color: '#e2e8f0', fontSize: 12 },
    extraCssText: 'box-shadow: 0 8px 24px rgba(0,0,0,.45); border-radius: 8px;',
};

const flySeries = (id: string, color: string) => ({
    id,
    type: 'lines',
    coordinateSystem: 'geo',
    zlevel: 2,
    silent: true,
    animation: false,
    polyline: false,
    effect: {
        show: true,
        loop: false, // each line is one flight; the sweep removes it afterwards
        period: FLY_SECONDS,
        trailLength: 0.55,
        symbol: 'circle',
        symbolSize: 5,
        color,
    },
    lineStyle: { color, width: 1, opacity: 0.22, curveness: 0.28 },
    data: [] as unknown[],
});

const mapTooltip = (p: any) => {
    if (p.seriesId === 'heat') {
        const name = isZh.value ? featureZh.get(p.name) || p.name : p.name;
        const v = Number.isFinite(p.value) ? p.value : 0;
        return `<b>${escapeHtml(name)}</b><br/>${fmtInt(v)} ${t('cluster.screenTimes')}`;
    }
    if (p.seriesId === 'clients') {
        return `<b>${escapeHtml(p.name)}</b><br/>${fmtInt(p.value?.[2])} ${t('cluster.screenTimes')}`;
    }
    if (p.seriesId === 'bans') {
        const b = p.data?.ban as Website.WebSiteGeoBan | undefined;
        if (!b) return '';
        return (
            `<b style="color:${COLOR.ban}">${t('cluster.screenBanned')}</b> ${escapeHtml(b.ip)}<br/>` +
            `${escapeHtml(b.name)}<br/>${t('cluster.guardReason_' + b.reason)}` +
            (b.domain ? ` · ${escapeHtml(b.domain)}` : '')
        );
    }
    if (p.seriesId === 'server') {
        const s = data.value.server;
        return `<b>${t('cluster.screenServer')}</b><br/>${escapeHtml(s.ip)}<br/>${escapeHtml(s.name)}`;
    }
    return '';
};

const initMap = () => {
    if (!mapRef.value || mapChart) return;
    mapChart = echarts.init(mapRef.value, undefined, { renderer: 'canvas' });
    mapChart.setOption({
        backgroundColor: 'transparent',
        tooltip: { trigger: 'item', confine: true, ...tooltipBase, formatter: mapTooltip },
        visualMap: {
            show: false,
            seriesIndex: 0,
            min: 0,
            max: 1,
            inRange: { color: ['#0d2847', '#0c4a6e', '#0e7490', '#06b6d4', '#67e8f9'] },
        },
        geo: {
            map: MAP_NAME,
            roam: true,
            scaleLimit: { min: 1, max: 8 },
            top: '4%',
            bottom: '4%',
            left: '2%',
            right: '2%',
            selectedMode: false,
            label: { show: false },
            itemStyle: {
                areaColor: '#0a1c33',
                borderColor: 'rgba(103, 232, 249, 0.32)',
                borderWidth: 0.6,
                shadowColor: 'rgba(14, 165, 233, 0.35)',
                shadowBlur: 8,
            },
            emphasis: {
                label: { show: false },
                itemStyle: { areaColor: '#164e63', borderColor: 'rgba(165, 243, 252, 0.8)', borderWidth: 1 },
            },
        },
        series: [
            { id: 'heat', type: 'map', geoIndex: 0, data: [] },
            {
                id: 'links',
                type: 'lines',
                coordinateSystem: 'geo',
                zlevel: 1,
                silent: true,
                animation: false,
                lineStyle: { color: 'rgba(148, 197, 255, 0.10)', width: 0.7, curveness: 0.28 },
                data: [],
            },
            {
                id: 'clients',
                type: 'scatter',
                coordinateSystem: 'geo',
                zlevel: 1,
                symbolSize: (v: number[]) => clientSize(v[2]),
                itemStyle: {
                    color: COLOR.client,
                    opacity: 0.85,
                    shadowBlur: 10,
                    shadowColor: 'rgba(192, 132, 252, 0.8)',
                },
                data: [],
            },
            {
                // Banned scanners: a red cross with a slow pulse.
                id: 'bans',
                type: 'effectScatter',
                coordinateSystem: 'geo',
                zlevel: 3,
                symbol: 'path://M2 0 L5 3 L8 0 L10 2 L7 5 L10 8 L8 10 L5 7 L2 10 L0 8 L3 5 L0 2 Z',
                symbolSize: 11,
                rippleEffect: { brushType: 'stroke', scale: 3, period: 3, number: 1, color: COLOR.ban },
                itemStyle: { color: COLOR.ban, shadowBlur: 12, shadowColor: 'rgba(244, 63, 94, 0.9)' },
                data: [],
            },
            flySeries('fly-req', COLOR.req),
            flySeries('fly-resp', COLOR.resp),
            flySeries('fly-err', COLOR.err),
            {
                id: 'hits',
                type: 'effectScatter',
                coordinateSystem: 'geo',
                // Off the motion-blur layer used by the flight trails.
                zlevel: 3,
                silent: true,
                animation: false,
                symbolSize: 7,
                rippleEffect: { brushType: 'stroke', scale: 4.5, period: 1.6, number: 2 },
                data: [],
            },
            {
                id: 'server',
                type: 'effectScatter',
                coordinateSystem: 'geo',
                zlevel: 3,
                symbolSize: 14,
                rippleEffect: { brushType: 'stroke', scale: 5, period: 2.4, number: 3 },
                itemStyle: { color: COLOR.server, shadowBlur: 20, shadowColor: 'rgba(251, 191, 36, 0.9)' },
                label: {
                    show: true,
                    position: 'right',
                    distance: 10,
                    color: COLOR.server,
                    fontSize: 12,
                    fontWeight: 600,
                    textShadowColor: 'rgba(0,0,0,.8)',
                    textShadowBlur: 4,
                    formatter: () => t('cluster.screenServer'),
                },
                data: [],
            },
        ],
    });
};

let maxPoint = 1;
const clientSize = (count: number) => 4 + Math.sqrt((count || 0) / maxPoint) * 12;

const renderStatic = () => {
    if (!mapChart) return;
    const d = data.value;
    const heat = new Map<string, number>();
    for (const c of d.countries) {
        const name = isoToFeature.get(c.iso || '');
        if (name) heat.set(name, (heat.get(name) || 0) + c.count);
    }
    const points = d.points.filter((p) => p.located);
    maxPoint = Math.max(1, ...points.map((p) => p.count));
    const srv = d.server.located ? [d.server.lon, d.server.lat] : undefined;
    mapChart.setOption({
        visualMap: { max: Math.max(1, ...heat.values()) },
        series: [
            { id: 'heat', data: [...heat.entries()].map(([name, value]) => ({ name, value })) },
            {
                id: 'links',
                data: srv ? points.slice(0, 40).map((p) => ({ coords: [[p.lon, p.lat], srv] })) : [],
            },
            { id: 'clients', data: points.map((p) => ({ name: p.name, value: [p.lon, p.lat, p.count] })) },
            { id: 'server', data: srv ? [{ name: d.server.ip, value: srv }] : [] },
            {
                id: 'bans',
                data: d.guard.bans.filter((b) => b.located).map((b) => ({ name: b.ip, value: [b.lon, b.lat], ban: b })),
            },
        ],
    });
};

const initHours = () => {
    if (!hourRef.value || hourChart) return;
    hourChart = echarts.init(hourRef.value, undefined, { renderer: 'canvas' });
};

const renderHours = () => {
    if (!hourChart) return;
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

let flushQueued = false;
const flushDynamic = () => {
    flushQueued = false;
    if (!mapChart) return;
    const toData = (arr: Fly[]) => arr.map((f) => ({ id: f.id, name: f.id, coords: f.coords }));
    mapChart.setOption({
        series: [
            { id: 'fly-req', data: toData(flies.req) },
            { id: 'fly-resp', data: toData(flies.resp) },
            { id: 'fly-err', data: toData(flies.err) },
            {
                id: 'hits',
                data: hits.map((h) => ({
                    id: h.id,
                    name: h.id,
                    value: h.value,
                    itemStyle: { color: h.err ? COLOR.err : COLOR.resp },
                })),
            },
        ],
    });
};
const queueFlush = () => {
    if (flushQueued) return;
    flushQueued = true;
    requestAnimationFrame(flushDynamic);
};

const later = (fn: () => void, ms: number) => {
    const gen = generation;
    const id = window.setTimeout(() => {
        pending.delete(id);
        if (gen === generation) fn();
    }, ms);
    pending.add(id);
};

const addLine = (kind: 'req' | 'resp' | 'err', from: number[], to: number[]) => {
    const arr = flies[kind];
    arr.push({ id: `f${++flySeq}`, coords: [from, to], expire: Date.now() + FLY_SECONDS * 1000 + 200 });
    if (arr.length > MAX_LINES) arr.splice(0, arr.length - MAX_LINES);
    queueFlush();
};

const addHit = (at: number[], err: boolean) => {
    hits.push({ id: `h${++flySeq}`, value: at, err, expire: Date.now() + 1700 });
    if (hits.length > MAX_LINES) hits = hits.slice(-MAX_LINES);
    queueFlush();
};

// One request: visitor -> server, then the response server -> visitor
// (red for 4xx / 5xx), ending in a ripple at the visitor.
const launch = (e: Website.WebSiteGeoEvent) => {
    const srv = data.value.server;
    if (!e.located) return;
    const client = [e.lon, e.lat];
    const err = e.status >= 400;
    if (!srv.located) {
        addHit(client, err);
        return;
    }
    const server = [srv.lon, srv.lat];
    addLine('req', client, server);
    later(
        () => {
            addLine(err ? 'err' : 'resp', server, client);
            later(() => addHit(client, err), FLY_SECONDS * 1000 - 100);
        },
        FLY_SECONDS * 1000 + 80,
    );
};

const sweep = () => {
    const now = Date.now();
    let changed = false;
    (['req', 'resp', 'err'] as const).forEach((k) => {
        const kept = flies[k].filter((f) => f.expire > now);
        if (kept.length !== flies[k].length) {
            flies[k] = kept;
            changed = true;
        }
    });
    const keptHits = hits.filter((h) => h.expire > now);
    if (keptHits.length !== hits.length) {
        hits = keptHits;
        changed = true;
    }
    if (changed) queueFlush();
    const cutoff = now - 10000;
    while (arrivals.length && arrivals[0].at < cutoff) arrivals.shift();
    qps.value = arrivals.reduce((s, a) => s + a.n, 0) / 10;
};

const ingestEvents = (events: Website.WebSiteGeoEvent[], first: boolean) => {
    if (!events.length) return;
    const items = events.map((e) => ({ ...e, clock: clockOf(e.time) })).reverse();
    feed.value = [...items, ...feed.value].slice(0, FEED_SIZE);
    if (!first) arrivals.push({ at: Date.now(), n: events.length });
    const animate = events.slice(first ? -8 : -MAX_ANIM_PER_POLL);
    const step = Math.min(260, POLL_MS / Math.max(1, animate.length));
    animate.forEach((e, i) => later(() => launch(e), i * step));
};

// ---------- polling ----------
const poll = async () => {
    if (inflight || paused.value || !props.active || document.hidden) return;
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
        loaded.value = true;
        ensureCharts();
        renderStatic();
        renderHours();
        ingestEvents(d.events || [], first);
    } catch (e: any) {
        if (gen !== generation) return;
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
    pending.forEach((id) => window.clearTimeout(id));
    pending.clear();
    lastSeq = 0;
    data.value = emptyData();
    feed.value = [];
    flies.req = [];
    flies.resp = [];
    flies.err = [];
    hits = [];
    arrivals.length = 0;
    qps.value = 0;
    loaded.value = false;
    errorMsg.value = '';
    flushDynamic();
    renderStatic();
    renderHours();
};

const ensureCharts = () => {
    initMap();
    initHours();
};

// Never resize a chart to 0x0: that happens while the page is detached by the
// route KeepAlive or hidden by the tabs, and a roamable geo map laid out at
// zero size keeps a broken (NaN) view after it becomes visible again.
const visible = (el?: HTMLElement) => !!el && el.clientWidth > 0 && el.clientHeight > 0;
const resizeCharts = () => {
    if (mapChart && visible(mapRef.value)) mapChart.resize();
    if (hourChart && visible(hourRef.value)) hourChart.resize();
};

// Coming back to the screen: rebuild the map from scratch (cheap, and immune
// to whatever state it was left in), then redraw everything.
const revive = () => {
    nextTick(() => {
        if (!visible(mapRef.value)) return;
        mapChart?.dispose();
        mapChart = undefined;
        ensureCharts();
        resizeCharts();
        renderStatic();
        flushDynamic();
        renderHours();
        poll();
    });
};

const togglePause = () => {
    paused.value = !paused.value;
    if (!paused.value) poll();
};

const toggleFullscreen = async () => {
    try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await rootRef.value?.requestFullscreen();
    } catch {
        /* fullscreen refused by the browser */
    }
};
const onFullscreenChange = () => {
    isFullscreen.value = document.fullscreenElement === rootRef.value;
    nextTick(resizeCharts);
};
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
watch(isZh, () => {
    renderHours();
    mapChart?.setOption({ series: [{ id: 'server', label: { formatter: () => t('cluster.screenServer') } }] });
});

onMounted(() => {
    nextTick(() => {
        if (props.active) ensureCharts();
        renderHours();
    });
    resizeObserver = new ResizeObserver(() => resizeCharts());
    if (rootRef.value) resizeObserver.observe(rootRef.value);
    document.addEventListener('fullscreenchange', onFullscreenChange);
    document.addEventListener('visibilitychange', onVisibility);
    clockTimer = window.setInterval(() => (clock.value = clockOf(Date.now())), 1000);
    sweepTimer = window.setInterval(sweep, 250);
    startPolling();
});

onBeforeUnmount(() => {
    generation++;
    stopPolling();
    if (clockTimer) window.clearInterval(clockTimer);
    if (sweepTimer) window.clearInterval(sweepTimer);
    pending.forEach((id) => window.clearTimeout(id));
    rafs.forEach((id) => cancelAnimationFrame(id));
    resizeObserver?.disconnect();
    document.removeEventListener('fullscreenchange', onFullscreenChange);
    document.removeEventListener('visibilitychange', onVisibility);
    mapChart?.dispose();
    hourChart?.dispose();
    mapChart = undefined;
    hourChart = undefined;
});
</script>

<style scoped lang="scss">
.ls {
    --ls-bg: #030b18;
    --ls-line: rgba(56, 189, 248, 0.18);
    --ls-text: #e2e8f0;
    --ls-muted: #7c8ba1;
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 12px;
    height: max(780px, calc(100vh - 250px));
    padding: 16px 18px 18px;
    overflow: hidden;
    color: var(--ls-text);
    background: var(--ls-bg);
    border: 1px solid rgba(56, 189, 248, 0.16);
    border-radius: 14px;
    font-variant-numeric: tabular-nums;

    &.is-fs {
        height: 100vh;
        border-radius: 0;
        border: none;
    }
}

.ls-bg {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background:
        radial-gradient(1200px 600px at 50% 55%, rgba(14, 116, 144, 0.22), transparent 70%),
        radial-gradient(600px 300px at 0% 0%, rgba(56, 189, 248, 0.1), transparent 70%),
        radial-gradient(600px 300px at 100% 100%, rgba(192, 132, 252, 0.08), transparent 70%),
        linear-gradient(rgba(56, 189, 248, 0.04) 1px, transparent 1px) 0 0 / 32px 32px,
        linear-gradient(90deg, rgba(56, 189, 248, 0.04) 1px, transparent 1px) 0 0 / 32px 32px;
}

.ls > *:not(.ls-bg) {
    position: relative;
    z-index: 1;
}

/* ---------- header ---------- */
.ls-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding-bottom: 10px;
    border-bottom: 1px solid var(--ls-line);

    &__right {
        display: flex;
        align-items: center;
        gap: 10px;
    }
}

.ls-title {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: 2px;
    background: linear-gradient(90deg, #e0f2fe, #67e8f9 60%, #a5b4fc);
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;

    &__mark {
        width: 4px;
        height: 20px;
        border-radius: 2px;
        background: linear-gradient(180deg, #22d3ee, #6366f1);
        box-shadow: 0 0 12px rgba(34, 211, 238, 0.8);
    }
}

.ls-sub {
    margin: 4px 0 0 14px;
    font-size: 12px;
    color: var(--ls-muted);
}

.ls-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    font-size: 12px;
    font-weight: 600;
    letter-spacing: 1px;
    color: #4ade80;
    border: 1px solid rgba(74, 222, 128, 0.35);
    border-radius: 999px;
    background: rgba(74, 222, 128, 0.08);

    i {
        width: 7px;
        height: 7px;
        border-radius: 50%;
        background: currentColor;
        box-shadow: 0 0 8px currentColor;
        animation: ls-blink 1.4s ease-in-out infinite;
    }

    &.is-off {
        color: #94a3b8;
        border-color: rgba(148, 163, 184, 0.3);
        background: rgba(148, 163, 184, 0.08);

        i {
            animation: none;
            box-shadow: none;
        }
    }
}

.ls-clock {
    font-size: 15px;
    font-weight: 600;
    color: #bae6fd;
    letter-spacing: 1px;
}

.ls-btn {
    padding: 4px 12px;
    font-size: 12px;
    color: #bae6fd;
    cursor: pointer;
    background: rgba(14, 116, 144, 0.18);
    border: 1px solid rgba(56, 189, 248, 0.35);
    border-radius: 6px;
    transition: all 0.2s;

    &:hover {
        color: #fff;
        background: rgba(14, 165, 233, 0.35);
        box-shadow: 0 0 12px rgba(56, 189, 248, 0.35);
    }
}

.ls-notice {
    padding: 6px 12px;
    font-size: 12px;
    color: #fde68a;
    background: rgba(251, 191, 36, 0.08);
    border: 1px solid rgba(251, 191, 36, 0.3);
    border-radius: 8px;

    &.is-error {
        color: #fecdd3;
        background: rgba(244, 63, 94, 0.1);
        border-color: rgba(244, 63, 94, 0.35);
    }
}

/* ---------- KPI tiles ---------- */
.ls-kpis {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 12px;
}

.ls-kpi {
    position: relative;
    padding: 12px 16px;
    overflow: hidden;
    background: linear-gradient(135deg, rgba(15, 35, 64, 0.85), rgba(8, 20, 40, 0.65));
    border: 1px solid rgba(56, 189, 248, 0.14);
    border-radius: 10px;

    &::before {
        content: '';
        position: absolute;
        top: 0;
        left: 0;
        width: 100%;
        height: 2px;
        background: linear-gradient(90deg, var(--c), transparent);
    }

    &__label {
        font-size: 12px;
        color: var(--ls-muted);
    }

    &__value {
        margin-top: 4px;
        font-size: 26px;
        font-weight: 700;
        line-height: 1.2;
        color: #f8fafc;
        text-shadow: 0 0 18px color-mix(in srgb, var(--c) 55%, transparent);

        small {
            margin-left: 4px;
            font-size: 12px;
            font-weight: 500;
            color: var(--c);
        }
    }

    &__glow {
        position: absolute;
        right: -30px;
        bottom: -30px;
        width: 90px;
        height: 90px;
        border-radius: 50%;
        background: radial-gradient(circle, color-mix(in srgb, var(--c) 30%, transparent), transparent 70%);
    }
}

/* ---------- main grid ---------- */
.ls-grid {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 300px minmax(0, 1fr) 330px;
    gap: 12px;
}

.ls-col {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-height: 0;
}

.ls-panel {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 12px 14px;
    background: linear-gradient(180deg, rgba(12, 30, 56, 0.78), rgba(6, 16, 32, 0.7));
    border: 1px solid rgba(56, 189, 248, 0.14);
    border-radius: 10px;
    box-shadow: inset 0 1px 0 rgba(148, 197, 255, 0.06);

    &--grow {
        flex: 1;
    }

    &--half {
        flex: 0 1 auto;
        max-height: 34%;
    }

    &__title {
        display: flex;
        align-items: center;
        justify-content: space-between;
        margin-bottom: 10px;
        padding-left: 10px;
        font-size: 13px;
        font-weight: 600;
        color: #cbe7ff;
        border-left: 3px solid #22d3ee;
        line-height: 1.1;
    }
}

.ls-qps {
    font-size: 11px;
    font-weight: 500;
    color: #fbbf24;
}

.ls-empty {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    min-height: 80px;
    font-size: 12px;
    color: #475569;

    &--sm {
        min-height: 44px;
    }
}

.ls-hint {
    padding: 1px 6px;
    font-size: 10px;
    font-weight: 500;
    color: #fbbf24;
    cursor: help;
    background: rgba(251, 191, 36, 0.1);
    border: 1px solid rgba(251, 191, 36, 0.3);
    border-radius: 4px;
}

/* ---------- guard ---------- */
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

/* ---------- rankings ---------- */
.rk-list {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
}

.rk {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 0;

    &__no {
        flex: none;
        width: 22px;
        height: 22px;
        font-size: 12px;
        font-weight: 700;
        line-height: 22px;
        text-align: center;
        color: #94a3b8;
        background: rgba(148, 163, 184, 0.12);
        border-radius: 6px;

        &--1 {
            color: #1f1300;
            background: linear-gradient(135deg, #fde68a, #f59e0b);
            box-shadow: 0 0 10px rgba(245, 158, 11, 0.55);
        }

        &--2 {
            color: #0b1220;
            background: linear-gradient(135deg, #e2e8f0, #94a3b8);
        }

        &--3 {
            color: #1f0d00;
            background: linear-gradient(135deg, #fdba74, #c2410c);
        }
    }

    &__main {
        flex: 1;
        min-width: 0;
    }

    &__top {
        display: flex;
        justify-content: space-between;
        gap: 8px;
        font-size: 12px;
    }

    &__name {
        overflow: hidden;
        color: #dbeafe;
        white-space: nowrap;
        text-overflow: ellipsis;
    }

    &__iso {
        display: inline-block;
        margin-right: 4px;
        padding: 0 4px;
        font-size: 10px;
        color: #e9d5ff;
        background: rgba(192, 132, 252, 0.2);
        border-radius: 3px;
    }

    &__val {
        flex: none;
        font-weight: 600;
        color: #f8fafc;

        em {
            margin-left: 4px;
            font-style: normal;
            font-weight: 400;
            color: var(--ls-muted);
        }
    }

    &__bar {
        height: 5px;
        margin-top: 5px;
        overflow: hidden;
        background: rgba(148, 163, 184, 0.1);
        border-radius: 3px;

        i {
            display: block;
            height: 100%;
            background: linear-gradient(90deg, #0ea5e9, #22d3ee);
            border-radius: 3px;
            box-shadow: 0 0 8px rgba(34, 211, 238, 0.6);
            transition: width 0.8s cubic-bezier(0.22, 1, 0.36, 1);
        }

        &--violet i {
            background: linear-gradient(90deg, #7c3aed, #c084fc);
            box-shadow: 0 0 8px rgba(192, 132, 252, 0.6);
        }

        &--amber i {
            background: linear-gradient(90deg, #d97706, #fbbf24);
            box-shadow: 0 0 8px rgba(251, 191, 36, 0.55);
        }

        &--red i {
            background: linear-gradient(90deg, #be123c, #f43f5e);
            box-shadow: 0 0 8px rgba(244, 63, 94, 0.65);
        }
    }

    &__sub {
        margin-left: 4px;
        font-size: 10px;
        font-style: normal;
        color: var(--ls-muted);
    }

    &__ban {
        display: inline-block;
        margin-right: 4px;
        padding: 0 4px;
        font-size: 10px;
        font-weight: 700;
        line-height: 15px;
        color: #fff;
        background: #e11d48;
        border-radius: 3px;
        box-shadow: 0 0 8px rgba(244, 63, 94, 0.6);
    }

    &.is-banned .rk__name {
        color: #fda4af;
    }
}

.feed__row.is-banned {
    background: linear-gradient(90deg, rgba(244, 63, 94, 0.1), transparent);

    .rk__ban {
        display: inline-block;
        margin-right: 4px;
        padding: 0 4px;
        font-size: 10px;
        font-weight: 700;
        line-height: 14px;
        color: #fff;
        background: #e11d48;
        border-radius: 3px;
    }
}

.rk-move {
    transition: transform 0.6s cubic-bezier(0.22, 1, 0.36, 1);
}

.rk-enter-from,
.rk-leave-to {
    opacity: 0;
    transform: translateX(-12px);
}

.rk-enter-active,
.rk-leave-active {
    transition: all 0.4s ease;
}

.rk-leave-active {
    position: absolute;
}

/* ---------- map ---------- */
.ls-map {
    position: relative;
    min-height: 0;
    overflow: hidden;
    background: radial-gradient(ellipse at 50% 50%, rgba(8, 47, 73, 0.55), rgba(3, 11, 24, 0.2) 70%);
    border: 1px solid rgba(56, 189, 248, 0.14);
    border-radius: 10px;

    &::before,
    &::after {
        content: '';
        position: absolute;
        width: 18px;
        height: 18px;
        border-color: #22d3ee;
        border-style: solid;
        pointer-events: none;
        z-index: 2;
    }

    &::before {
        top: -1px;
        left: -1px;
        border-width: 2px 0 0 2px;
        border-top-left-radius: 10px;
    }

    &::after {
        right: -1px;
        bottom: -1px;
        border-width: 0 2px 2px 0;
        border-bottom-right-radius: 10px;
    }

    &__chart {
        position: absolute;
        inset: 0;
    }
}

.ls-srv {
    position: absolute;
    top: 12px;
    left: 14px;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    font-size: 12px;
    background: rgba(6, 18, 36, 0.8);
    border: 1px solid rgba(251, 191, 36, 0.35);
    border-radius: 8px;
    backdrop-filter: blur(6px);

    &__dot {
        width: 8px;
        height: 8px;
        border-radius: 50%;
        background: #fbbf24;
        box-shadow: 0 0 10px #fbbf24;
        animation: ls-blink 1.6s ease-in-out infinite;
    }

    &__label {
        color: #fcd34d;
    }

    b {
        color: #fff;
        font-weight: 600;
    }

    &__loc {
        color: var(--ls-muted);
    }
}

.ls-legend {
    position: absolute;
    left: 14px;
    bottom: 12px;
    z-index: 2;
    display: flex;
    flex-wrap: wrap;
    gap: 6px 14px;
    max-width: calc(100% - 260px);
    padding: 6px 12px;
    font-size: 11px;
    color: #cbd5e1;
    background: rgba(6, 18, 36, 0.72);
    border: 1px solid rgba(56, 189, 248, 0.16);
    border-radius: 8px;
    backdrop-filter: blur(6px);

    span {
        display: inline-flex;
        align-items: center;
        gap: 6px;
    }

    .ln {
        display: inline-block;
        width: 22px;
        height: 2px;
        border-radius: 2px;

        &--req {
            background: linear-gradient(90deg, transparent, #38bdf8);
            box-shadow: 0 0 6px #38bdf8;
        }

        &--resp {
            background: linear-gradient(90deg, transparent, #34d399);
            box-shadow: 0 0 6px #34d399;
        }

        &--err {
            background: linear-gradient(90deg, transparent, #fb7185);
            box-shadow: 0 0 6px #fb7185;
        }
    }

    .pt {
        width: 8px;
        height: 8px;
        border-radius: 50%;

        &--srv {
            background: #fbbf24;
            box-shadow: 0 0 6px #fbbf24;
        }

        &--cli {
            background: #c084fc;
            box-shadow: 0 0 6px #c084fc;
        }

        &--ban {
            border-radius: 2px;
            background: #f43f5e;
            box-shadow: 0 0 6px #f43f5e;
            transform: rotate(45deg) scale(0.85);
        }
    }
}

.ls-heat {
    position: absolute;
    right: 14px;
    bottom: 12px;
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 12px;
    font-size: 11px;
    color: #94a3b8;
    background: rgba(6, 18, 36, 0.72);
    border: 1px solid rgba(56, 189, 248, 0.16);
    border-radius: 8px;

    &__bar {
        width: 80px;
        height: 6px;
        border-radius: 3px;
        background: linear-gradient(90deg, #0d2847, #0c4a6e, #0e7490, #06b6d4, #67e8f9);
    }
}

/* ---------- live feed ---------- */
.feed {
    position: relative;
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;

    &__row {
        display: flex;
        align-items: flex-start;
        gap: 8px;
        padding: 6px 4px;
        border-bottom: 1px dashed rgba(56, 189, 248, 0.1);
    }

    &__time {
        flex: none;
        padding-top: 1px;
        font-size: 11px;
        color: #64748b;
    }

    &__status {
        flex: none;
        min-width: 34px;
        padding: 1px 0;
        font-size: 11px;
        font-weight: 700;
        text-align: center;
        border-radius: 4px;

        &.s2 {
            color: #34d399;
            background: rgba(52, 211, 153, 0.12);
        }

        &.s3 {
            color: #38bdf8;
            background: rgba(56, 189, 248, 0.12);
        }

        &.s4 {
            color: #fbbf24;
            background: rgba(251, 191, 36, 0.12);
        }

        &.s5 {
            color: #fb7185;
            background: rgba(251, 113, 133, 0.14);
        }
    }

    &__main {
        flex: 1;
        min-width: 0;
    }

    &__url {
        overflow: hidden;
        font-size: 12px;
        color: #e2e8f0;
        white-space: nowrap;
        text-overflow: ellipsis;

        b {
            margin-right: 4px;
            font-size: 10px;
            color: #7dd3fc;
        }
    }

    &__meta {
        margin-top: 2px;
        overflow: hidden;
        font-size: 11px;
        color: var(--ls-muted);
        white-space: nowrap;
        text-overflow: ellipsis;
    }
}

.feed-enter-from {
    opacity: 0;
    transform: translateY(-10px);
    background: rgba(56, 189, 248, 0.15);
}

.feed-enter-active {
    transition: all 0.45s ease;
}

.feed-leave-active {
    display: none;
}

.rk-list::-webkit-scrollbar,
.feed::-webkit-scrollbar {
    width: 4px;
}

.rk-list::-webkit-scrollbar-thumb,
.feed::-webkit-scrollbar-thumb {
    background: rgba(56, 189, 248, 0.25);
    border-radius: 2px;
}

@keyframes ls-blink {
    0%,
    100% {
        opacity: 1;
    }
    50% {
        opacity: 0.35;
    }
}

@media (max-width: 1400px) {
    .ls-grid {
        grid-template-columns: 260px minmax(0, 1fr) 290px;
    }

    .ls-kpis {
        grid-template-columns: repeat(3, minmax(0, 1fr));
    }
}

@media (max-width: 1100px) {
    .ls {
        height: auto;
    }

    .ls-kpis {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }

    .ls-panel--half {
        max-height: none;
    }

    .ls-grid {
        grid-template-columns: 1fr;
    }

    .ls-map {
        height: 460px;
    }
}
</style>
