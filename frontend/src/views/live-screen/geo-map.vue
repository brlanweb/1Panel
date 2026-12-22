<template>
    <div class="ls-map">
        <div ref="mapRef" class="ls-map__chart" />
        <div class="ls-srv">
            <i class="ls-srv__dot" />
            <span class="ls-srv__label">{{ serverLabel }}</span>
            <b>{{ server.ip || '—' }}</b>
            <span v-if="server.name" class="ls-srv__loc">{{ server.name }}</span>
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
                {{ serverLabel }}
            </span>
            <span>
                <i class="pt pt--cli" />
                {{ clientLabel }}
            </span>
            <span>
                <i class="pt pt--ban" />
                {{ banLabel }}
            </span>
        </div>
        <div class="ls-heat">
            <span>{{ $t('cluster.screenCountryHeat') }}</span>
            <i class="ls-heat__bar" />
            <span>0 – {{ fmtCompact(maxHeat) }}</span>
        </div>
    </div>
</template>

<script lang="ts" setup>
// The one world map of the realtime screens (website traffic and AI calls).
// Callers only feed data; everything visual lives here.
import { computed, onBeforeUnmount, onMounted, PropType, ref, watch } from 'vue';
import type { EChartsType } from 'echarts/core';
import echarts from '@/utils/echarts';
import worldJson from '@/assets/json/geo/world.json';
import { COLOR, escapeHtml, fmtCompact, fmtInt, isZh, t, tooltipBase, visible } from './utils';
import type { MapEvent, MapMark, MapServer } from './utils';

defineOptions({ name: 'LiveGeoMap' });

const props = defineProps({
    server: { type: Object as PropType<MapServer>, required: true },
    countries: { type: Array as PropType<{ iso?: string; count: number }[]>, default: () => [] },
    points: { type: Array as PropType<MapMark[]>, default: () => [] },
    bans: { type: Array as PropType<MapMark[]>, default: () => [] },
    serverLabel: { type: String, required: true },
    clientLabel: { type: String, required: true },
    banLabel: { type: String, required: true },
});

const MAP_NAME = 'live-screen-world';
const FLY_SECONDS = 1.4; // one leg of the request / response animation
const MAX_ANIM = 30; // bursts are sampled so the map stays readable
const MAX_LINES = 160;

type Feature = { properties: { name: string; zh: string; iso: string } };
const features = (worldJson as unknown as { features: Feature[] }).features;
const isoToFeature = new Map(features.map((f) => [f.properties.iso, f.properties.name]));
const featureZh = new Map(features.map((f) => [f.properties.name, f.properties.zh]));
// The bundled map draws these inside the China feature.
['TW', 'HK', 'MO'].forEach((iso) => isoToFeature.set(iso, isoToFeature.get('CN') || 'China'));
if (!echarts.getMap(MAP_NAME)) {
    echarts.registerMap(MAP_NAME, worldJson as any);
}

const mapRef = ref<HTMLElement>();
let chart: EChartsType | undefined;
let resizeObserver: ResizeObserver | undefined;
let sweepTimer: number | undefined;
const pending = new Set<number>();

type Fly = { id: string; coords: [number[], number[]]; expire: number };
type Hit = { id: string; value: number[]; err: boolean; expire: number };
const flies: Record<'req' | 'resp' | 'err', Fly[]> = { req: [], resp: [], err: [] };
let hits: Hit[] = [];
let flySeq = 0;

const heat = computed(() => {
    const map = new Map<string, number>();
    for (const c of props.countries) {
        const name = isoToFeature.get(c.iso || '');
        if (name) map.set(name, (map.get(name) || 0) + c.count);
    }
    return map;
});
const maxHeat = computed(() => Math.max(0, ...heat.value.values()));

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

const tooltip = (p: any) => {
    if (p.seriesId === 'heat') {
        const name = isZh.value ? featureZh.get(p.name) || p.name : p.name;
        const v = Number.isFinite(p.value) ? p.value : 0;
        return `<b>${escapeHtml(name)}</b><br/>${fmtInt(v)} ${t('cluster.screenTimes')}`;
    }
    if (p.seriesId === 'server') {
        return [`<b>${escapeHtml(props.serverLabel)}</b>`, escapeHtml(props.server.ip), escapeHtml(props.server.name)]
            .filter(Boolean)
            .join('<br/>');
    }
    const mark = p.data?.mark as MapMark | undefined;
    if (!mark) return '';
    const title =
        p.seriesId === 'bans'
            ? `<b style="color:${COLOR.ban}">${escapeHtml(mark.name)}</b>`
            : `<b>${escapeHtml(mark.name)}</b>`;
    const count = mark.count ? [`${fmtInt(mark.count)} ${t('cluster.screenTimes')}`] : [];
    return [title, ...count, ...(mark.lines || []).filter(Boolean).map(escapeHtml)].join('<br/>');
};

let maxPoint = 1;
const clientSize = (count: number) => 4 + Math.sqrt((count || 0) / maxPoint) * 12;

const initMap = () => {
    if (!mapRef.value) return;
    chart = echarts.init(mapRef.value, undefined, { renderer: 'canvas' });
    chart.setOption({
        backgroundColor: 'transparent',
        tooltip: { trigger: 'item', confine: true, ...tooltipBase, formatter: tooltip },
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
                // Banned / abnormal sources: a red cross with a slow pulse.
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
                    formatter: () => props.serverLabel,
                },
                data: [],
            },
        ],
    });
    renderStatic();
    flushDynamic();
};

const renderStatic = () => {
    if (!chart) return;
    const points = props.points.filter((p) => p.located);
    maxPoint = Math.max(1, ...points.map((p) => p.count || 0));
    const srv = props.server.located ? [props.server.lon, props.server.lat] : undefined;
    chart.setOption({
        visualMap: { max: Math.max(1, maxHeat.value) },
        series: [
            { id: 'heat', data: [...heat.value.entries()].map(([name, value]) => ({ name, value })) },
            {
                id: 'links',
                data: srv ? points.slice(0, 40).map((p) => ({ coords: [[p.lon, p.lat], srv] })) : [],
            },
            {
                id: 'clients',
                data: points.map((p) => ({ name: p.name, value: [p.lon, p.lat, p.count || 0], mark: p })),
            },
            { id: 'server', data: srv ? [{ name: props.server.ip, value: srv }] : [] },
            {
                id: 'bans',
                data: props.bans
                    .filter((b) => b.located)
                    .map((b) => ({ name: b.name, value: [b.lon, b.lat], mark: b })),
            },
        ],
    });
};

let flushQueued = false;
const flushDynamic = () => {
    flushQueued = false;
    if (!chart) return;
    const toData = (arr: Fly[]) => arr.map((f) => ({ id: f.id, name: f.id, coords: f.coords }));
    chart.setOption({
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
    const id = window.setTimeout(() => {
        pending.delete(id);
        fn();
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
// (red when it failed), ending in a ripple at the visitor.
const launch = (e: MapEvent) => {
    if (!e.located) return;
    const client = [e.lon, e.lat];
    if (!props.server.located) {
        addHit(client, e.err);
        return;
    }
    const server = [props.server.lon, props.server.lat];
    addLine('req', client, server);
    later(
        () => {
            addLine(e.err ? 'err' : 'resp', server, client);
            later(() => addHit(client, e.err), FLY_SECONDS * 1000 - 100);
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
};

// Animates events (oldest first), spread over the polling interval.
const play = (events: MapEvent[], spreadMs: number) => {
    const list = events.slice(-MAX_ANIM);
    const step = Math.min(260, spreadMs / Math.max(1, list.length));
    list.forEach((e, i) => later(() => launch(e), i * step));
};

const clear = () => {
    pending.forEach((id) => window.clearTimeout(id));
    pending.clear();
    flies.req = [];
    flies.resp = [];
    flies.err = [];
    hits = [];
    flushDynamic();
};

// A roamable geo map laid out at 0x0 (hidden tab, page detached by KeepAlive)
// keeps a broken NaN view, so it only exists while the element has a size.
const syncSize = () => {
    if (!visible(mapRef.value)) {
        chart?.dispose();
        chart = undefined;
    } else if (chart) {
        chart.resize();
    } else {
        initMap();
    }
};

watch(() => [props.server, props.countries, props.points, props.bans, props.serverLabel], renderStatic);

onMounted(() => {
    resizeObserver = new ResizeObserver(syncSize);
    if (mapRef.value) resizeObserver.observe(mapRef.value);
    sweepTimer = window.setInterval(sweep, 250);
});
onBeforeUnmount(() => {
    resizeObserver?.disconnect();
    if (sweepTimer) window.clearInterval(sweepTimer);
    clear();
    chart?.dispose();
    chart = undefined;
});

defineExpose({ play, clear });
</script>

<style scoped lang="scss">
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
    box-sizing: border-box;
    max-width: calc(100% - 270px);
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

@keyframes ls-blink {
    0%,
    100% {
        opacity: 1;
    }
    50% {
        opacity: 0.35;
    }
}

@media (max-width: 1100px) {
    .ls-map {
        height: 460px;
    }
}
</style>
