<template>
    <div ref="rootRef" class="ai" :class="{ 'is-fs': isFullscreen }">
        <div class="ai-bg" />
        <header class="ai-head">
            <div>
                <div class="ai-title">
                    <span class="ai-title__mark" />
                    {{ $t('liveScreen.aiTitle') }}
                </div>
                <div class="ai-sub">{{ $t('liveScreen.aiSubtitle') }}</div>
            </div>
            <div class="ai-head__right">
                <span class="ai-guard__state" :class="data.guard.config.enable ? 'is-on' : 'is-off'">
                    {{ $t('liveScreen.aiGuard') }}:
                    {{ data.guard.config.enable ? $t('cluster.screenGuardOn') : $t('cluster.screenGuardOff') }}
                </span>
                <span class="ai-live" :class="{ 'is-off': !data.routerRunning || !!errorMsg }">
                    <i />
                    {{ data.routerRunning ? $t('cluster.screenLive') : $t('liveScreen.routerOff') }}
                </span>
                <span class="ai-clock">{{ clock }}</span>
                <button class="ai-btn" type="button" @click="toggleFullscreen">
                    {{ isFullscreen ? $t('cluster.screenExitFullscreen') : $t('cluster.screenFullscreen') }}
                </button>
            </div>
        </header>

        <div v-if="notice" class="ai-notice" :class="{ 'is-error': !!errorMsg }">{{ notice }}</div>

        <section class="ai-kpis">
            <div v-for="k in kpis" :key="k.key" class="ai-kpi" :style="{ '--c': k.color }">
                <div class="ai-kpi__label">{{ k.label }}</div>
                <div class="ai-kpi__value">
                    {{ k.value }}
                    <small v-if="k.unit">{{ k.unit }}</small>
                </div>
                <div v-if="k.sub" class="ai-kpi__sub">{{ k.sub }}</div>
                <i class="ai-kpi__glow" />
            </div>
        </section>

        <section class="ai-grid">
            <aside class="ai-col">
                <div class="ai-panel ai-panel--grow">
                    <div class="ai-panel__title">{{ $t('liveScreen.sourceRegions') }}</div>
                    <ul v-if="data.regions.length" class="rk-list">
                        <li v-for="(r, i) in data.regions" :key="r.iso" class="rk">
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name">{{ regionName(r) }}</span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.requests) }}
                                        <em>{{ r.ips }} IP</em>
                                    </span>
                                </div>
                                <div class="rk__bar rk__bar--amber">
                                    <i :style="{ width: barPct(r.requests, data.regions[0].requests) }" />
                                </div>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
                <div class="ai-panel ai-panel--grow">
                    <div class="ai-panel__title">{{ $t('liveScreen.modelRank') }}</div>
                    <ul v-if="data.models.length" class="rk-list">
                        <li v-for="(r, i) in data.models" :key="r.name" class="rk">
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name" :title="r.name">{{ r.name }}</span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.requests) }}
                                        <em>{{ fmtCompact(r.tokens) }} tok</em>
                                    </span>
                                </div>
                                <div class="rk__bar rk__bar--cyan">
                                    <i :style="{ width: barPct(r.requests, data.models[0].requests) }" />
                                </div>
                                <div v-if="r.failures" class="rk__err">
                                    {{ $t('liveScreen.failRate') }} {{ pct(r.failures, r.requests) }}
                                </div>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
                <div class="ai-panel ai-panel--grow">
                    <div class="ai-panel__title">{{ $t('liveScreen.consumerRank') }}</div>
                    <ul v-if="data.consumers.length" class="rk-list">
                        <li
                            v-for="(r, i) in data.consumers"
                            :key="r.name"
                            class="rk"
                            :class="{ 'is-banned': r.blocked }"
                        >
                            <span class="rk__no" :class="'rk__no--' + Math.min(i + 1, 4)">{{ i + 1 }}</span>
                            <div class="rk__main">
                                <div class="rk__top">
                                    <span class="rk__name" :title="r.name">
                                        <b v-if="r.blocked" class="rk__ban">{{ $t('liveScreen.blocked') }}</b>
                                        {{ r.name }}
                                    </span>
                                    <span class="rk__val">
                                        {{ fmtInt(r.requests) }}
                                        <em>{{ fmtCompact(r.tokens) }} tok</em>
                                    </span>
                                </div>
                                <div class="rk__bar" :class="r.blocked ? 'rk__bar--red' : 'rk__bar--violet'">
                                    <i :style="{ width: barPct(r.requests, data.consumers[0].requests) }" />
                                </div>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
            </aside>

            <main class="ai-center">
                <div class="ai-panel ai-panel--map">
                    <div class="ai-panel__title">
                        {{ $t('liveScreen.sourceMap') }}
                        <span class="ai-legend">
                            <i class="dot dot--srv" />
                            {{ $t('liveScreen.aiServer') }}
                            <i class="dot dot--src" />
                            {{ $t('liveScreen.legendSource') }}
                            <i class="dot dot--fail" />
                            {{ $t('liveScreen.legendAbnormal') }}
                            <i class="dot dot--ok" />
                            {{ $t('liveScreen.legendOk') }}
                        </span>
                    </div>
                    <div ref="mapRef" class="ai-map" />
                    <div v-if="data.server.ip" class="ai-srv">
                        <span>{{ $t('liveScreen.aiServer') }}</span>
                        <b>{{ data.server.ip }}</b>
                        <em v-if="serverLoc">{{ serverLoc }}</em>
                    </div>
                </div>
                <div class="ai-panel ai-panel--chart">
                    <div class="ai-panel__title">
                        {{ $t('liveScreen.trend60') }}
                        <span class="ai-legend">
                            <i class="dot dot--req" />
                            {{ $t('liveScreen.calls') }}
                            <i class="dot dot--fail" />
                            {{ $t('liveScreen.failures') }}
                            <i class="dot dot--tok" />
                            Tokens
                        </span>
                    </div>
                    <div ref="trendRef" class="ai-trend" />
                </div>
            </main>

            <aside class="ai-col">
                <div class="ai-panel ai-panel--sources">
                    <div class="ai-panel__title">
                        {{ $t('liveScreen.sourceList') }}
                        <span class="ai-count">{{ shownSources.length }} / {{ data.sourceTotal }}</span>
                        <label class="ai-only">
                            <input v-model="onlyAbnormal" type="checkbox" />
                            {{ $t('liveScreen.onlyAbnormal') }}
                        </label>
                    </div>
                    <ul v-if="shownSources.length" class="src-list">
                        <li
                            v-for="s in shownSources"
                            :key="s.ip"
                            class="src"
                            :class="{ 'is-bad': isAbnormal(s), 'is-banned': s.banned }"
                        >
                            <div class="src__top">
                                <span class="src__ip">{{ s.ip }}</span>
                                <span class="src__loc">{{ locOf(s) }}</span>
                                <span class="src__req">{{ fmtInt(s.requests) }} {{ $t('cluster.screenTimes') }}</span>
                            </div>
                            <div class="src__flags">
                                <b v-if="s.banned" class="flag flag--ban">{{ $t('liveScreen.blocked') }}</b>
                                <b v-for="f in s.flags" :key="f" class="flag" :class="'flag--' + f">
                                    {{ $t('liveScreen.flag_' + f) }}
                                </b>
                                <span v-if="s.authFail" class="src__stat is-warn">
                                    {{ $t('liveScreen.authFail') }} {{ fmtInt(s.authFail) }}
                                </span>
                                <span v-if="s.failures" class="src__stat is-err">
                                    {{ $t('liveScreen.failures') }} {{ fmtInt(s.failures) }}
                                </span>
                                <span v-if="s.refused" class="src__stat is-err">
                                    {{ $t('liveScreen.refusedN', [fmtInt(s.refused)]) }}
                                </span>
                                <span v-if="s.tokens" class="src__stat">{{ fmtCompact(s.tokens) }} tok</span>
                            </div>
                            <div class="src__meta">
                                <span :title="s.keys.join(', ')">
                                    Key: {{ s.keys.length ? s.keys.join(', ') : $t('liveScreen.anonymous') }}
                                </span>
                                <span v-if="s.models.length" :title="s.models.join(', ')">
                                    · {{ s.models.join(', ') }}
                                </span>
                            </div>
                            <div class="src__foot">
                                <span>{{ sinceText(Math.floor(s.last / 1000)) }}</span>
                                <button
                                    v-if="!s.banned && !s.private"
                                    class="src__ban"
                                    type="button"
                                    :disabled="banning === s.ip"
                                    @click="banSource(s)"
                                >
                                    {{ $t('liveScreen.banIp') }}
                                </button>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">
                        {{ onlyAbnormal ? $t('liveScreen.noAbnormal') : $t('liveScreen.noCalls') }}
                    </div>
                </div>
                <div class="ai-panel ai-panel--feed">
                    <div class="ai-panel__title">
                        {{ $t('liveScreen.callFeed') }}
                        <span class="ai-qps">{{ data.rpm.toFixed(1) }} RPM</span>
                    </div>
                    <ul v-if="data.events.length" class="feed">
                        <li
                            v-for="(e, i) in data.events"
                            :key="e.time + '-' + i"
                            class="feed__row"
                            :class="{ 'is-bad': !e.success }"
                        >
                            <span class="feed__time">{{ clockOf(e.time) }}</span>
                            <span class="feed__status" :class="statusClass(e)">{{ e.status || 200 }}</span>
                            <div class="feed__main">
                                <div class="feed__url">
                                    <b>{{ e.model || (e.authFailed ? $t('liveScreen.authFail') : '-') }}</b>
                                    <span>{{ e.consumer || $t('liveScreen.anonymous') }}</span>
                                </div>
                                <div class="feed__meta">
                                    {{ e.clientIp }}
                                    <template v-if="locOf(e)">· {{ locOf(e) }}</template>
                                    <template v-if="e.tokens">· {{ fmtInt(e.tokens) }} tok</template>
                                    <template v-if="e.latencyMs">· {{ fmtMs(e.latencyMs) }}</template>
                                </div>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('cluster.screenWaiting') }}</div>
                </div>
            </aside>
        </section>
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import type { EChartsType } from 'echarts/core';
import { ElMessageBox } from 'element-plus';
import echarts from '@/utils/echarts';
import worldJson from '@/assets/json/geo/world.json';
import { banComputeGuard, getComputeLive } from '@/api/modules/compute';
import { Compute } from '@/api/interface/compute';
import { MsgSuccess } from '@/utils/message';
import i18n from '@/lang';

defineOptions({ name: 'AiLiveScreen' });
const props = defineProps({ active: { type: Boolean, default: true } });

const POLL_MS = 3000;
const MAX_FLIGHTS = 40;
const COLOR = {
    req: '#38bdf8',
    fail: '#fb7185',
    tok: '#a78bfa',
    ok: '#34d399',
    amber: '#fbbf24',
    src: '#c084fc',
    ban: '#f43f5e',
};
const MAP_NAME = 'ai-source-world';

type Feature = { properties: { name: string; zh: string; iso: string } };
const features = (worldJson as unknown as { features: Feature[] }).features;
const isoToFeature = new Map(features.map((f) => [f.properties.iso, f.properties.name]));
const featureZh = new Map(features.map((f) => [f.properties.name, f.properties.zh]));
// The bundled map draws these inside the China feature.
['TW', 'HK', 'MO'].forEach((iso) => isoToFeature.set(iso, isoToFeature.get('CN') || 'China'));
if (!echarts.getMap(MAP_NAME)) {
    echarts.registerMap(MAP_NAME, worldJson as any);
}

const t = (k: string, args?: unknown[]) => (args ? i18n.global.t(k, args as any) : i18n.global.t(k));
const isZh = computed(() => String(i18n.global.locale.value || '').startsWith('zh'));
const fmtInt = (n: number) => Math.round(n || 0).toLocaleString();
const fmtCompact = (n: number) =>
    new Intl.NumberFormat(isZh.value ? 'zh-CN' : 'en', { notation: 'compact', maximumFractionDigits: 1 }).format(
        n || 0,
    );
const fmtMs = (ms: number) => (ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.round(ms)}ms`);
const pct = (a: number, b: number) => (b ? `${((a / b) * 100).toFixed(1)}%` : '0%');
const barPct = (v: number, max: number) => `${max ? Math.max(3, (v / max) * 100) : 0}%`;
const pad = (n: number) => String(n).padStart(2, '0');
const escapeHtml = (s: string) =>
    String(s ?? '').replace(
        /[&<>"']/g,
        (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] as string,
    );
const clockOf = (ms: number) => {
    const d = new Date(ms);
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
};
const statusClass = (e: Compute.GuardEvent) =>
    e.authFailed || (e.status >= 400 && e.status < 500) ? 's4' : !e.success || e.status >= 500 ? 's5' : 's2';
const sinceText = (sec: number) => {
    const d = Math.max(0, Math.floor(Date.now() / 1000 - sec));
    if (d < 60) return t('cluster.screenAgoSec', [d]);
    if (d < 3600) return t('cluster.screenAgoMin', [Math.floor(d / 60)]);
    if (d < 86400) return t('cluster.screenAgoHour', [Math.floor(d / 3600)]);
    return t('cluster.screenAgoDay', [Math.floor(d / 86400)]);
};
const locOf = (s: { locZh?: string; locEn?: string }) => (isZh.value ? s.locZh : s.locEn) || '';
const regionName = (r: Compute.LiveRegion) => {
    if (r.iso === 'LAN') return t('liveScreen.lan');
    return (isZh.value ? r.nameZh : r.nameEn) || r.iso;
};
const isAbnormal = (s: Compute.LiveSource) => s.banned || s.flags.length > 0;

const emptyLive = (): Compute.Live => ({
    routerEnabled: false,
    routerRunning: false,
    requests: 0,
    failures: 0,
    tokens: 0,
    avgLatencyMs: 0,
    avgTtftMs: 0,
    rpm: 0,
    todayRequests: 0,
    todayTokens: 0,
    minutes: [],
    models: [],
    consumers: [],
    guard: {
        config: {
            enable: false,
            window: 600,
            maxAuthFail: 0,
            maxRequests: 0,
            maxFailures: 0,
            maxTokens: 0,
            banMinutes: 0,
            whitelist: [],
        },
        bans: [],
        total: 0,
        bannedToday: 0,
        blockedToday: 0,
    },
    events: [],
    server: { ip: '', locZh: '', locEn: '', lat: 0, lon: 0, located: false },
    sources: [],
    sourceTotal: 0,
    regions: [],
    geoReady: true,
});

const rootRef = ref<HTMLElement>();
const trendRef = ref<HTMLElement>();
const mapRef = ref<HTMLElement>();
const data = ref<Compute.Live>(emptyLive());
const loaded = ref(false);
const errorMsg = ref('');
const isFullscreen = ref(false);
const onlyAbnormal = ref(false);
const banning = ref('');
const clock = ref(clockOf(Date.now()));
let chart: EChartsType | undefined;
let mapChart: EChartsType | undefined;
let pollTimer: number | undefined;
let clockTimer: number | undefined;
let resizeObserver: ResizeObserver | undefined;
let inflight = false;
let lastEventTime = 0;

const abnormalCount = computed(() => data.value.sources.filter(isAbnormal).length);
const shownSources = computed(() => (onlyAbnormal.value ? data.value.sources.filter(isAbnormal) : data.value.sources));
const serverLoc = computed(() => locOf(data.value.server));

const kpis = computed(() => {
    const d = data.value;
    return [
        {
            key: 'today',
            label: t('liveScreen.todayCalls'),
            value: fmtInt(d.todayRequests),
            unit: '',
            sub: `${fmtCompact(d.todayTokens)} tokens`,
            color: COLOR.req,
        },
        {
            key: 'rpm',
            label: t('liveScreen.rpm'),
            value: d.rpm.toFixed(1),
            unit: 'RPM',
            sub: `${t('liveScreen.hourCalls')} ${fmtInt(d.requests)}`,
            color: COLOR.amber,
        },
        {
            key: 'src',
            label: t('liveScreen.sourceIps'),
            value: fmtInt(d.sourceTotal),
            unit: 'IP',
            sub: t('liveScreen.regionsN', [d.regions.length]),
            color: COLOR.src,
        },
        {
            key: 'abn',
            label: t('liveScreen.abnormalSources'),
            value: fmtInt(abnormalCount.value),
            unit: '',
            sub: t('liveScreen.abnormalHint'),
            color: COLOR.ban,
        },
        {
            key: 'fail',
            label: t('liveScreen.failRate'),
            value: d.requests ? ((d.failures / d.requests) * 100).toFixed(2) : '0.00',
            unit: '%',
            sub: d.avgLatencyMs ? `${t('liveScreen.latency')} ${fmtMs(d.avgLatencyMs)}` : '',
            color: COLOR.fail,
        },
        {
            key: 'guard',
            label: t('liveScreen.blockedNow'),
            value: fmtInt(d.guard.total),
            unit: '',
            sub: t('liveScreen.refusedN', [fmtCompact(d.guard.blockedToday)]),
            color: '#f43f5e',
        },
    ];
});

const notice = computed(() => {
    if (errorMsg.value) return errorMsg.value;
    if (!loaded.value) return '';
    if (!data.value.routerEnabled) return t('liveScreen.routerDisabledHint');
    if (!data.value.geoReady) return t('cluster.screenNoGeo');
    return '';
});

const visible = (el?: HTMLElement) => !!el && el.clientWidth > 0 && el.clientHeight > 0;

const tooltipBase = {
    backgroundColor: 'rgba(6, 18, 36, 0.94)',
    borderColor: 'rgba(167, 139, 250, 0.35)',
    borderWidth: 1,
    padding: [8, 12],
    textStyle: { color: '#e2e8f0', fontSize: 12 },
    extraCssText: 'box-shadow: 0 8px 24px rgba(0,0,0,.45); border-radius: 8px;',
};

// ---------- source map ----------
const mapTooltip = (p: any) => {
    if (p.seriesId === 'heat') {
        const name = isZh.value ? featureZh.get(p.name) || p.name : p.name;
        const v = Number.isFinite(p.value) ? p.value : 0;
        return `<b>${escapeHtml(name)}</b><br/>${fmtInt(v)} ${t('cluster.screenTimes')}`;
    }
    if (p.seriesId === 'sources' || p.seriesId === 'abnormal') {
        const s = p.data?.src as Compute.LiveSource | undefined;
        if (!s) return '';
        const flags = [s.banned ? t('liveScreen.blocked') : '', ...s.flags.map((f) => t('liveScreen.flag_' + f))]
            .filter(Boolean)
            .join(' / ');
        return (
            `<b>${escapeHtml(s.ip)}</b> ${escapeHtml(locOf(s))}<br/>` +
            `${fmtInt(s.requests)} ${t('cluster.screenTimes')}` +
            (s.failures ? ` · ${t('liveScreen.failures')} ${fmtInt(s.failures)}` : '') +
            (s.authFail ? ` · ${t('liveScreen.authFail')} ${fmtInt(s.authFail)}` : '') +
            (s.keys.length ? `<br/>Key: ${escapeHtml(s.keys.join(', '))}` : '') +
            (flags ? `<br/><b style="color:${COLOR.ban}">${escapeHtml(flags)}</b>` : '')
        );
    }
    if (p.seriesId === 'server') {
        const s = data.value.server;
        return `<b>${t('liveScreen.aiServer')}</b><br/>${escapeHtml(s.ip)}<br/>${escapeHtml(locOf(s))}`;
    }
    return '';
};

const initMap = () => {
    if (!mapRef.value || mapChart || !visible(mapRef.value)) return;
    mapChart = echarts.init(mapRef.value, undefined, { renderer: 'canvas' });
    mapChart.setOption({
        backgroundColor: 'transparent',
        tooltip: { trigger: 'item', confine: true, ...tooltipBase, formatter: mapTooltip },
        visualMap: {
            show: false,
            seriesIndex: 0,
            min: 0,
            max: 1,
            inRange: { color: ['#1a1440', '#2e1f6b', '#4c2a99', '#7c3aed', '#c4b5fd'] },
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
                areaColor: '#100c2a',
                borderColor: 'rgba(196, 181, 253, 0.3)',
                borderWidth: 0.6,
                shadowColor: 'rgba(124, 58, 237, 0.35)',
                shadowBlur: 8,
            },
            emphasis: {
                label: { show: false },
                itemStyle: { areaColor: '#3b2a7a', borderColor: 'rgba(221, 214, 254, 0.8)', borderWidth: 1 },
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
                lineStyle: { color: 'rgba(196, 181, 253, 0.12)', width: 0.7, curveness: 0.28 },
                data: [],
            },
            {
                id: 'sources',
                type: 'scatter',
                coordinateSystem: 'geo',
                zlevel: 1,
                symbolSize: (v: number[]) => srcSize(v[2]),
                itemStyle: { color: COLOR.src, opacity: 0.9, shadowBlur: 10, shadowColor: 'rgba(192,132,252,.8)' },
                data: [],
            },
            {
                // Abnormal or blocked sources pulse in red.
                id: 'abnormal',
                type: 'effectScatter',
                coordinateSystem: 'geo',
                zlevel: 3,
                symbolSize: (v: number[]) => srcSize(v[2]) + 2,
                rippleEffect: { brushType: 'stroke', scale: 3.5, period: 2.6, number: 2, color: COLOR.ban },
                itemStyle: { color: COLOR.ban, shadowBlur: 12, shadowColor: 'rgba(244, 63, 94, 0.9)' },
                data: [],
            },
            {
                // New calls since the last poll fly to the router host.
                id: 'fly',
                type: 'lines',
                coordinateSystem: 'geo',
                zlevel: 2,
                silent: true,
                effect: { show: true, loop: false, period: 1.6, trailLength: 0.55, symbol: 'circle', symbolSize: 5 },
                lineStyle: { width: 1, opacity: 0.25, curveness: 0.28 },
                data: [],
            },
            {
                id: 'server',
                type: 'effectScatter',
                coordinateSystem: 'geo',
                zlevel: 3,
                symbolSize: 14,
                rippleEffect: { brushType: 'stroke', scale: 5, period: 2.4, number: 3 },
                itemStyle: { color: COLOR.amber, shadowBlur: 20, shadowColor: 'rgba(251, 191, 36, 0.9)' },
                label: {
                    show: true,
                    position: 'right',
                    distance: 10,
                    color: COLOR.amber,
                    fontSize: 12,
                    fontWeight: 600,
                    textShadowColor: 'rgba(0,0,0,.8)',
                    textShadowBlur: 4,
                    formatter: () => t('liveScreen.aiServer'),
                },
                data: [],
            },
        ],
    });
};

let maxSrc = 1;
const srcSize = (count: number) => 5 + Math.sqrt((count || 0) / maxSrc) * 12;

const renderMap = (fresh: Compute.GuardEvent[]) => {
    initMap();
    if (!mapChart) return;
    const d = data.value;
    const heat = new Map<string, number>();
    for (const r of d.regions) {
        const name = isoToFeature.get(r.iso || '');
        if (name) heat.set(name, (heat.get(name) || 0) + r.requests);
    }
    const located = d.sources.filter((s) => s.located);
    maxSrc = Math.max(1, ...located.map((s) => s.requests));
    const srv = d.server.located ? [d.server.lon, d.server.lat] : undefined;
    const point = (s: Compute.LiveSource) => ({ name: s.ip, value: [s.lon, s.lat, s.requests], src: s });
    const flights = srv
        ? fresh
              .filter((e) => e.located)
              .slice(0, MAX_FLIGHTS)
              .map((e) => ({
                  coords: [[e.lon, e.lat], srv],
                  lineStyle: { color: e.success ? COLOR.ok : e.authFailed ? COLOR.amber : COLOR.fail },
                  effect: { color: e.success ? COLOR.ok : e.authFailed ? COLOR.amber : COLOR.fail },
              }))
        : [];
    mapChart.setOption({
        visualMap: { max: Math.max(1, ...heat.values()) },
        series: [
            { id: 'heat', data: [...heat.entries()].map(([name, value]) => ({ name, value })) },
            {
                id: 'links',
                data: srv ? located.slice(0, 40).map((s) => ({ coords: [[s.lon, s.lat], srv] })) : [],
            },
            { id: 'sources', data: located.filter((s) => !isAbnormal(s)).map(point) },
            { id: 'abnormal', data: located.filter(isAbnormal).map(point) },
            { id: 'fly', data: flights },
            { id: 'server', data: srv ? [{ name: d.server.ip, value: srv }] : [] },
        ],
    });
};

// ---------- trend ----------
const renderTrend = () => {
    if (!trendRef.value || !visible(trendRef.value)) return;
    if (!chart) chart = echarts.init(trendRef.value, undefined, { renderer: 'canvas' });
    const mins = data.value.minutes;
    const labels = mins.map((m) => {
        const d = new Date(m.time);
        return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
    });
    const area = (c: string) => ({
        type: 'linear',
        x: 0,
        y: 0,
        x2: 0,
        y2: 1,
        colorStops: [
            { offset: 0, color: c + '66' },
            { offset: 1, color: c + '00' },
        ],
    });
    chart.setOption({
        animationDurationUpdate: 600,
        grid: { left: 44, right: 54, top: 12, bottom: 22 },
        tooltip: { trigger: 'axis', ...tooltipBase },
        xAxis: {
            type: 'category',
            data: labels,
            boundaryGap: false,
            axisLine: { lineStyle: { color: 'rgba(148,163,184,0.25)' } },
            axisTick: { show: false },
            axisLabel: { color: '#64748b', fontSize: 10, interval: 9 },
        },
        yAxis: [
            {
                type: 'value',
                minInterval: 1,
                splitLine: { lineStyle: { color: 'rgba(148,163,184,0.08)' } },
                axisLabel: { color: '#64748b', fontSize: 10, formatter: (v: number) => fmtCompact(v) },
            },
            {
                type: 'value',
                splitLine: { show: false },
                axisLabel: { color: '#7c6fb8', fontSize: 10, formatter: (v: number) => fmtCompact(v) },
            },
        ],
        series: [
            {
                name: t('liveScreen.calls'),
                type: 'line',
                smooth: true,
                showSymbol: false,
                lineStyle: { width: 2, color: COLOR.req },
                areaStyle: { color: area(COLOR.req) },
                data: mins.map((m) => m.requests),
            },
            {
                name: t('liveScreen.failures'),
                type: 'bar',
                barWidth: '50%',
                itemStyle: { color: COLOR.fail, borderRadius: [2, 2, 0, 0] },
                data: mins.map((m) => m.failures),
            },
            {
                name: 'Tokens',
                type: 'line',
                yAxisIndex: 1,
                smooth: true,
                showSymbol: false,
                lineStyle: { width: 1.5, color: COLOR.tok, type: 'dashed' },
                data: mins.map((m) => m.tokens),
            },
        ],
    });
};

// ---------- data ----------
const poll = async () => {
    if (inflight || !props.active || document.hidden) return;
    inflight = true;
    try {
        const res = await getComputeLive();
        if (!res?.data) return;
        const d = res.data;
        const empty = emptyLive();
        data.value = {
            ...empty,
            ...d,
            minutes: d.minutes || [],
            models: d.models || [],
            consumers: d.consumers || [],
            events: d.events || [],
            // Older cores omit the source fields.
            sources: (d.sources || []).map((s) => ({
                ...s,
                keys: s.keys || [],
                models: s.models || [],
                flags: s.flags || [],
            })),
            regions: d.regions || [],
            server: d.server || empty.server,
            geoReady: d.geoReady ?? true,
            guard: { ...empty.guard, ...(d.guard || {}), bans: d.guard?.bans || [] },
        };
        // Calls newer than the previous poll fly to the server; the first
        // load only shows the state.
        const events = data.value.events;
        const fresh = lastEventTime ? events.filter((e) => e.time > lastEventTime) : [];
        if (events.length) lastEventTime = Math.max(lastEventTime, ...events.map((e) => e.time));
        errorMsg.value = '';
        loaded.value = true;
        nextTick(() => {
            renderTrend();
            renderMap(fresh);
        });
    } catch (e: any) {
        const status = e?.response?.status;
        errorMsg.value = status === 404 ? t('liveScreen.aiUnsupported') : e?.message || t('cluster.monitorLoadError');
        loaded.value = true;
    } finally {
        inflight = false;
    }
};

const banSource = async (s: Compute.LiveSource) => {
    try {
        await ElMessageBox.confirm(t('liveScreen.banConfirm', [s.ip]), t('liveScreen.banIp'), { type: 'warning' });
    } catch {
        return;
    }
    banning.value = s.ip;
    try {
        await banComputeGuard({ kind: 'ip', targets: [s.ip], minutes: 0 });
        MsgSuccess(t('commons.msg.operationSuccess'));
        poll();
    } finally {
        banning.value = '';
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

// Charts laid out while hidden (0x0) stay blank: rebuild them when shown.
const revive = () =>
    nextTick(() => {
        if (!visible(trendRef.value)) return;
        chart?.dispose();
        chart = undefined;
        mapChart?.dispose();
        mapChart = undefined;
        renderTrend();
        renderMap([]);
        poll();
    });

const toggleFullscreen = async () => {
    try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await rootRef.value?.requestFullscreen();
    } catch {
        /* refused by the browser */
    }
};
const onFullscreenChange = () => {
    isFullscreen.value = document.fullscreenElement === rootRef.value;
    nextTick(() => {
        chart?.resize();
        mapChart?.resize();
    });
};

watch(
    () => props.active,
    (a) => {
        if (a) revive();
    },
);
let deactivated = false;
onDeactivated(() => {
    deactivated = true;
    stopPolling();
});
onActivated(() => {
    if (!deactivated) return;
    deactivated = false;
    startPolling();
    if (props.active) revive();
});
watch(isZh, () => {
    renderTrend();
    renderMap([]);
});

onMounted(() => {
    resizeObserver = new ResizeObserver(() => {
        if (chart && visible(trendRef.value)) chart.resize();
        if (mapChart && visible(mapRef.value)) mapChart.resize();
    });
    if (rootRef.value) resizeObserver.observe(rootRef.value);
    document.addEventListener('fullscreenchange', onFullscreenChange);
    clockTimer = window.setInterval(() => (clock.value = clockOf(Date.now())), 1000);
    startPolling();
});
onBeforeUnmount(() => {
    stopPolling();
    if (clockTimer) window.clearInterval(clockTimer);
    resizeObserver?.disconnect();
    document.removeEventListener('fullscreenchange', onFullscreenChange);
    chart?.dispose();
    chart = undefined;
    mapChart?.dispose();
    mapChart = undefined;
});
</script>

<style scoped lang="scss">
.ai {
    --ai-muted: #7c8ba1;
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 12px;
    height: max(860px, calc(100vh - 160px));
    padding: 16px 18px 18px;
    overflow: hidden;
    color: #e2e8f0;
    background: #030b18;
    border: 1px solid rgba(167, 139, 250, 0.18);
    border-radius: 14px;
    font-variant-numeric: tabular-nums;

    &.is-fs {
        height: 100vh;
        border: none;
        border-radius: 0;
    }
}

.ai-bg {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background:
        radial-gradient(900px 500px at 50% 40%, rgba(124, 58, 237, 0.16), transparent 70%),
        radial-gradient(600px 300px at 0% 0%, rgba(56, 189, 248, 0.1), transparent 70%),
        radial-gradient(600px 300px at 100% 100%, rgba(244, 63, 94, 0.07), transparent 70%),
        linear-gradient(rgba(167, 139, 250, 0.04) 1px, transparent 1px) 0 0 / 32px 32px,
        linear-gradient(90deg, rgba(167, 139, 250, 0.04) 1px, transparent 1px) 0 0 / 32px 32px;
}

.ai > *:not(.ai-bg) {
    position: relative;
    z-index: 1;
}

.ai-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-bottom: 10px;
    border-bottom: 1px solid rgba(167, 139, 250, 0.18);

    &__right {
        display: flex;
        align-items: center;
        gap: 10px;
    }
}

.ai-title {
    display: flex;
    align-items: center;
    gap: 10px;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: 2px;
    background: linear-gradient(90deg, #ede9fe, #c4b5fd 55%, #67e8f9);
    -webkit-background-clip: text;
    background-clip: text;
    color: transparent;

    &__mark {
        width: 4px;
        height: 20px;
        border-radius: 2px;
        background: linear-gradient(180deg, #a78bfa, #22d3ee);
        box-shadow: 0 0 12px rgba(167, 139, 250, 0.8);
    }
}

.ai-sub {
    margin: 4px 0 0 14px;
    font-size: 12px;
    color: var(--ai-muted);
}

.ai-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    font-size: 12px;
    font-weight: 600;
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
        animation: ai-blink 1.4s ease-in-out infinite;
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

.ai-clock {
    font-size: 15px;
    font-weight: 600;
    color: #ddd6fe;
}

.ai-btn {
    padding: 4px 12px;
    font-size: 12px;
    color: #ddd6fe;
    cursor: pointer;
    background: rgba(124, 58, 237, 0.18);
    border: 1px solid rgba(167, 139, 250, 0.35);
    border-radius: 6px;

    &:hover {
        color: #fff;
        background: rgba(139, 92, 246, 0.35);
    }
}

.ai-notice {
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

.ai-kpis {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 12px;
}

.ai-kpi {
    position: relative;
    padding: 12px 16px;
    overflow: hidden;
    background: linear-gradient(135deg, rgba(30, 22, 64, 0.85), rgba(10, 16, 36, 0.65));
    border: 1px solid rgba(167, 139, 250, 0.14);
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
        color: var(--ai-muted);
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
            color: var(--c);
        }
    }

    &__sub {
        margin-top: 2px;
        font-size: 11px;
        color: var(--ai-muted);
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

.ai-grid {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 290px minmax(0, 1fr) 360px;
    gap: 12px;
}

.ai-col,
.ai-center {
    display: flex;
    flex-direction: column;
    gap: 12px;
    min-height: 0;
}

.ai-panel {
    display: flex;
    flex-direction: column;
    min-height: 0;
    padding: 12px 14px;
    background: linear-gradient(180deg, rgba(24, 20, 56, 0.78), rgba(8, 14, 32, 0.7));
    border: 1px solid rgba(167, 139, 250, 0.14);
    border-radius: 10px;

    &--grow {
        flex: 1;
    }

    &--chart {
        flex: 0.9;
    }

    &--feed {
        flex: 1;
    }

    &__title {
        display: flex;
        align-items: center;
        gap: 8px;
        margin-bottom: 10px;
        padding-left: 10px;
        font-size: 14px;
        font-weight: 600;
        border-left: 3px solid #a78bfa;
    }
}

.ai-legend {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-left: auto;
    font-size: 11px;
    font-weight: 400;
    color: var(--ai-muted);

    .dot {
        width: 8px;
        height: 8px;
        margin-left: 6px;
        border-radius: 2px;

        &--req {
            background: #38bdf8;
        }

        &--fail {
            background: #fb7185;
        }

        &--tok {
            background: #a78bfa;
        }
    }
}

.ai-trend {
    flex: 1;
    min-height: 180px;
}

.ai-qps {
    margin-left: auto;
    font-size: 12px;
    color: #fbbf24;
}

.ai-empty {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    min-height: 60px;
    font-size: 12px;
    color: #475569;
}

.rk-list,
.feed,
.ban-list {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
    scrollbar-width: thin;
}

.rk {
    display: flex;
    gap: 10px;
    padding: 6px 0;

    &__no {
        display: flex;
        flex: none;
        align-items: center;
        justify-content: center;
        width: 22px;
        height: 22px;
        font-size: 12px;
        font-weight: 700;
        color: #94a3b8;
        background: rgba(148, 163, 184, 0.12);
        border-radius: 6px;

        &--1 {
            color: #1c1300;
            background: linear-gradient(135deg, #fde68a, #f59e0b);
        }

        &--2 {
            color: #0f172a;
            background: linear-gradient(135deg, #e2e8f0, #94a3b8);
        }

        &--3 {
            color: #fff;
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
        font-size: 13px;
    }

    &__name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__val {
        flex: none;
        font-weight: 600;

        em {
            margin-left: 4px;
            font-size: 11px;
            font-style: normal;
            font-weight: 400;
            color: var(--ai-muted);
        }
    }

    &__bar {
        height: 4px;
        margin-top: 5px;
        background: rgba(148, 163, 184, 0.1);
        border-radius: 2px;

        i {
            display: block;
            height: 100%;
            border-radius: 2px;
            transition: width 0.6s ease;
        }

        &--cyan i {
            background: linear-gradient(90deg, #0284c7, #38bdf8);
        }

        &--violet i {
            background: linear-gradient(90deg, #7c3aed, #c084fc);
        }

        &--red i {
            background: linear-gradient(90deg, #be123c, #f43f5e);
        }
    }

    &__err {
        margin-top: 3px;
        font-size: 11px;
        color: #fda4af;
    }

    &__ban {
        margin-right: 4px;
        padding: 0 4px;
        font-size: 10px;
        line-height: 15px;
        color: #fff;
        background: #e11d48;
        border-radius: 3px;
    }

    &.is-banned .rk__name {
        color: #fda4af;
    }
}

.feed__row {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 4px;
    border-bottom: 1px solid rgba(148, 163, 184, 0.06);
    animation: ai-in 0.4s ease;

    &.is-bad {
        background: linear-gradient(90deg, rgba(244, 63, 94, 0.08), transparent);
    }
}

.feed__time {
    flex: none;
    font-size: 11px;
    color: var(--ai-muted);
}

.feed__status {
    flex: none;
    min-width: 34px;
    padding: 1px 4px;
    font-size: 11px;
    font-weight: 700;
    text-align: center;
    border-radius: 4px;

    &.s2 {
        color: #34d399;
        background: rgba(52, 211, 153, 0.12);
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

.feed__main {
    min-width: 0;
}

.feed__url {
    overflow: hidden;
    font-size: 12px;
    text-overflow: ellipsis;
    white-space: nowrap;

    b {
        margin-right: 6px;
        color: #c4b5fd;
    }

    span {
        color: #cbd5e1;
    }
}

.feed__meta {
    font-size: 11px;
    color: var(--ai-muted);
}

.ai-guard {
    &__state {
        margin-left: auto;
        padding: 1px 8px;
        font-size: 11px;
        border-radius: 999px;

        &.is-on {
            color: #4ade80;
            background: rgba(74, 222, 128, 0.12);
        }

        &.is-off {
            color: #94a3b8;
            background: rgba(148, 163, 184, 0.12);
        }
    }

    &__stats {
        display: grid;
        grid-template-columns: repeat(3, 1fr);
        gap: 8px;

        div {
            padding: 8px 4px;
            text-align: center;
            background: rgba(244, 63, 94, 0.06);
            border: 1px solid rgba(244, 63, 94, 0.16);
            border-radius: 8px;
        }

        b {
            display: block;
            font-size: 20px;
            color: #fda4af;
        }

        span {
            font-size: 11px;
            color: var(--ai-muted);
        }
    }
}

.ai-rules {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin-top: 10px;
}

.ai-rule {
    padding: 2px 8px;
    font-size: 11px;
    color: #c4b5fd;
    background: rgba(167, 139, 250, 0.12);
    border: 1px solid rgba(167, 139, 250, 0.3);
    border-radius: 999px;

    &.is-off {
        color: #64748b;
        background: transparent;
        border-color: rgba(100, 116, 139, 0.3);
        text-decoration: line-through;
    }
}

.ban {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 7px 0;
    border-bottom: 1px solid rgba(148, 163, 184, 0.06);

    &__reason {
        flex: none;
        min-width: 64px;
        padding: 2px 6px;
        font-size: 11px;
        text-align: center;
        color: #fecdd3;
        background: rgba(244, 63, 94, 0.14);
        border-radius: 4px;

        &.r-tokens {
            color: #ddd6fe;
            background: rgba(167, 139, 250, 0.16);
        }

        &.r-requests {
            color: #fde68a;
            background: rgba(251, 191, 36, 0.14);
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
        font-size: 13px;
        font-weight: 600;

        em {
            margin-right: 4px;
            padding: 0 4px;
            font-size: 10px;
            font-style: normal;
            color: #c4b5fd;
            border: 1px solid rgba(167, 139, 250, 0.4);
            border-radius: 3px;
        }
    }

    &__meta {
        overflow: hidden;
        font-size: 11px;
        color: var(--ai-muted);
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__time {
        flex: none;
        font-size: 11px;
        color: var(--ai-muted);
    }
}

/* ---- call sources ---- */
.ai-panel--map {
    position: relative;
    flex: 1.7;
}

.ai-map {
    flex: 1;
    min-height: 260px;
}

.ai-srv {
    position: absolute;
    left: 18px;
    bottom: 14px;
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 10px;
    font-size: 12px;
    color: var(--ai-muted);
    background: rgba(8, 6, 24, 0.75);
    border: 1px solid rgba(251, 191, 36, 0.3);
    border-radius: 6px;
    pointer-events: none;

    b {
        color: #fbbf24;
    }

    em {
        font-style: normal;
        color: #e2e8f0;
    }
}

.ai-legend .dot {
    &--srv {
        background: #fbbf24;
        border-radius: 50%;
    }

    &--src {
        background: #c084fc;
        border-radius: 50%;
    }

    &--ok {
        background: #34d399;
    }
}

.rk__bar--amber i {
    background: linear-gradient(90deg, #b45309, #fbbf24);
}

.ai-panel--sources {
    flex: 1.6;
}

.ai-count {
    font-size: 11px;
    font-weight: 400;
    color: var(--ai-muted);
}

.ai-only {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin-left: auto;
    font-size: 11px;
    font-weight: 400;
    color: #fda4af;
    cursor: pointer;

    input {
        accent-color: #f43f5e;
    }
}

.src-list {
    flex: 1;
    min-height: 0;
    margin: 0;
    padding: 0;
    overflow-y: auto;
    list-style: none;
    scrollbar-width: thin;
}

.src {
    padding: 7px 8px;
    margin-bottom: 6px;
    background: rgba(148, 163, 184, 0.04);
    border: 1px solid rgba(148, 163, 184, 0.08);
    border-left: 3px solid rgba(192, 132, 252, 0.6);
    border-radius: 6px;

    &.is-bad {
        background: linear-gradient(90deg, rgba(244, 63, 94, 0.12), rgba(244, 63, 94, 0.02));
        border-color: rgba(244, 63, 94, 0.25);
        border-left-color: #f43f5e;
    }

    &.is-banned {
        opacity: 0.75;
    }

    &__top {
        display: flex;
        align-items: baseline;
        gap: 8px;
        font-size: 13px;
    }

    &__ip {
        font-weight: 700;
        color: #f1f5f9;
        font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    }

    &__loc {
        flex: 1;
        min-width: 0;
        overflow: hidden;
        font-size: 11px;
        color: var(--ai-muted);
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__req {
        flex: none;
        font-weight: 600;
        color: #c4b5fd;
    }

    &__flags {
        display: flex;
        flex-wrap: wrap;
        gap: 4px 6px;
        margin-top: 4px;
        font-size: 11px;
    }

    &__stat {
        color: var(--ai-muted);

        &.is-warn {
            color: #fbbf24;
        }

        &.is-err {
            color: #fb7185;
        }
    }

    &__meta {
        margin-top: 3px;
        overflow: hidden;
        font-size: 11px;
        color: #94a3b8;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__foot {
        display: flex;
        align-items: center;
        justify-content: space-between;
        margin-top: 3px;
        font-size: 11px;
        color: var(--ai-muted);
    }

    &__ban {
        padding: 1px 8px;
        font-size: 11px;
        color: #fecdd3;
        cursor: pointer;
        background: rgba(244, 63, 94, 0.14);
        border: 1px solid rgba(244, 63, 94, 0.4);
        border-radius: 4px;

        &:hover:not(:disabled) {
            color: #fff;
            background: rgba(244, 63, 94, 0.4);
        }

        &:disabled {
            opacity: 0.5;
            cursor: default;
        }
    }
}

.flag {
    padding: 0 5px;
    font-weight: 600;
    line-height: 16px;
    color: #fecdd3;
    background: rgba(244, 63, 94, 0.22);
    border-radius: 3px;

    &--ban {
        color: #fff;
        background: #e11d48;
    }

    &--multikey,
    &--burst {
        color: #fde68a;
        background: rgba(251, 191, 36, 0.2);
    }
}

.ai-head .ai-guard__state {
    margin-left: 0;
    padding: 3px 10px;
    font-size: 12px;
}

@keyframes ai-blink {
    50% {
        opacity: 0.35;
    }
}

@keyframes ai-in {
    from {
        opacity: 0;
        transform: translateY(-4px);
    }
}

@media (max-width: 1400px) {
    .ai-grid {
        grid-template-columns: 260px minmax(0, 1fr) 290px;
    }

    .ai-kpis {
        grid-template-columns: repeat(3, minmax(0, 1fr));
    }
}

@media (max-width: 1100px) {
    .ai {
        height: auto;
    }

    .ai-grid {
        grid-template-columns: 1fr;
    }

    .ai-kpis {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }
}
</style>
