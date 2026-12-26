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
                <div v-if="k.sub" class="ls-kpi__sub">{{ k.sub }}</div>
                <i class="ls-kpi__glow" />
            </div>
        </section>

        <section class="ls-grid ai-grid">
            <aside class="ls-col">
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">{{ $t('liveScreen.sourceRegions') }}</div>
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
                    <div v-else class="ls-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">{{ $t('liveScreen.modelRank') }}</div>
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
                    <div v-else class="ls-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">{{ $t('liveScreen.consumerRank') }}</div>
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
                    <div v-else class="ls-empty">{{ $t('liveScreen.noCalls') }}</div>
                </div>
            </aside>

            <main class="ls-col">
                <GeoMap
                    ref="mapRef"
                    class="ai-map"
                    :server="mapServer"
                    :countries="countries"
                    :points="points"
                    :bans="abnormal"
                    :server-label="$t('liveScreen.aiServer')"
                    :client-label="$t('liveScreen.legendSource')"
                    :ban-label="$t('liveScreen.legendAbnormal')"
                />
                <div class="ls-panel ai-chart">
                    <div class="ls-panel__title">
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

            <aside class="ls-col">
                <div class="ls-panel ai-sources">
                    <div class="ls-panel__title">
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
                                    @click="banIp(s.ip)"
                                >
                                    {{ $t('liveScreen.banIp') }}
                                </button>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ls-empty">
                        {{ onlyAbnormal ? $t('liveScreen.noAbnormal') : $t('liveScreen.noCalls') }}
                    </div>
                </div>
                <div class="ls-panel ls-panel--grow">
                    <div class="ls-panel__title">
                        {{ $t('liveScreen.callFeed') }}
                        <span class="ls-qps">{{ data.rpm.toFixed(1) }} RPM</span>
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
                            <button
                                v-if="canBan(e.clientIp)"
                                class="src__ban feed__ban"
                                type="button"
                                :disabled="banning === e.clientIp"
                                @click="banIp(e.clientIp)"
                            >
                                {{ $t('liveScreen.banIp') }}
                            </button>
                        </li>
                    </ul>
                    <div v-else class="ls-empty">{{ $t('cluster.screenWaiting') }}</div>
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
import { banComputeGuard, getComputeLive } from '@/api/modules/compute';
import { Compute } from '@/api/interface/compute';
import { MsgSuccess } from '@/utils/message';
import GeoMap from './geo-map.vue';
import { COLOR, barPct, clockOf, fmtCompact, fmtInt, isZh, pad, sinceText, t, tooltipBase, visible } from './utils';

defineOptions({ name: 'AiLiveScreen' });
const props = defineProps({ active: { type: Boolean, default: true } });
const emit = defineEmits<{ online: [value: boolean] }>();

const POLL_MS = 3000;

const fmtMs = (ms: number) => (ms >= 1000 ? `${(ms / 1000).toFixed(1)}s` : `${Math.round(ms)}ms`);
const pct = (a: number, b: number) => (b ? `${((a / b) * 100).toFixed(1)}%` : '0%');
const statusClass = (e: Compute.GuardEvent) =>
    e.authFailed || (e.status >= 400 && e.status < 500) ? 's4' : !e.success || e.status >= 500 ? 's5' : 's2';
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

const mapRef = ref<InstanceType<typeof GeoMap>>();
const trendRef = ref<HTMLElement>();
const data = ref<Compute.Live>(emptyLive());
const loaded = ref(false);
const errorMsg = ref('');
const onlyAbnormal = ref(false);
const banning = ref('');
let chart: EChartsType | undefined;
let pollTimer: number | undefined;
let resizeObserver: ResizeObserver | undefined;
let inflight = false;
let lastEventTime = 0;

const abnormalCount = computed(() => data.value.sources.filter(isAbnormal).length);
const shownSources = computed(() => (onlyAbnormal.value ? data.value.sources.filter(isAbnormal) : data.value.sources));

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
            color: COLOR.server,
        },
        {
            key: 'src',
            label: t('liveScreen.sourceIps'),
            value: fmtInt(d.sourceTotal),
            unit: 'IP',
            sub: t('liveScreen.regionsN', [d.regions.length]),
            color: COLOR.client,
        },
        {
            key: 'abn',
            label: t('liveScreen.abnormalSources'),
            value: fmtInt(abnormalCount.value),
            unit: '',
            sub: '',
            color: COLOR.ban,
        },
        {
            key: 'fail',
            label: t('liveScreen.failRate'),
            value: d.requests ? ((d.failures / d.requests) * 100).toFixed(2) : '0.00',
            unit: '%',
            sub: d.avgLatencyMs ? `${t('liveScreen.latency')} ${fmtMs(d.avgLatencyMs)}` : '',
            color: COLOR.err,
        },
        {
            key: 'guard',
            label: t('liveScreen.blockedNow'),
            value: fmtInt(d.guard.total),
            unit: '',
            sub: t('liveScreen.refusedN', [fmtCompact(d.guard.blockedToday)]),
            color: COLOR.ban,
        },
    ];
});

const notice = computed(() => {
    if (errorMsg.value) return errorMsg.value;
    if (!loaded.value) return '';
    if (!data.value.routerEnabled) return t('liveScreen.routerDisabledHint');
    if (!data.value.routerRunning) return t('liveScreen.routerOff');
    if (!data.value.geoReady) return t('cluster.screenNoGeo');
    return '';
});

// ---------- map data ----------
const mapServer = computed(() => ({ ...data.value.server, name: locOf(data.value.server) }));
const countries = computed(() => data.value.regions.map((r) => ({ iso: r.iso, count: r.requests })));
const toMark = (s: Compute.LiveSource) => ({
    name: s.ip,
    lat: s.lat,
    lon: s.lon,
    located: s.located,
    count: s.requests,
    lines: [
        locOf(s),
        s.failures ? `${t('liveScreen.failures')} ${fmtInt(s.failures)}` : '',
        s.authFail ? `${t('liveScreen.authFail')} ${fmtInt(s.authFail)}` : '',
        `Key: ${s.keys.join(', ') || t('liveScreen.anonymous')}`,
        [...(s.banned ? [t('liveScreen.blocked')] : []), ...s.flags.map((f) => t('liveScreen.flag_' + f))].join(' · '),
    ],
});
const points = computed(() => data.value.sources.filter((s) => !isAbnormal(s)).map(toMark));
const abnormal = computed(() => data.value.sources.filter(isAbnormal).map(toMark));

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
                itemStyle: { color: COLOR.err, borderRadius: [2, 2, 0, 0] },
                data: mins.map((m) => m.failures),
            },
            {
                name: 'Tokens',
                type: 'line',
                yAxisIndex: 1,
                smooth: true,
                showSymbol: false,
                lineStyle: { width: 1.5, color: COLOR.token, type: 'dashed' },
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
        emit('online', d.routerRunning);
        nextTick(() => {
            renderTrend();
            // The core lists the newest call first, the map plays oldest first.
            const flights = fresh.map((e) => ({ lat: e.lat, lon: e.lon, located: e.located, err: !e.success }));
            mapRef.value?.play(flights.reverse(), POLL_MS);
        });
    } catch (e: any) {
        emit('online', false);
        const status = e?.response?.status;
        errorMsg.value = status === 404 ? t('liveScreen.aiUnsupported') : e?.message || t('cluster.monitorLoadError');
        loaded.value = true;
    } finally {
        inflight = false;
    }
};

// IPs of the call feed that are already blocked or private get no button.
const unbannable = computed(() => {
    const ips = new Set<string>();
    data.value.sources.forEach((s) => (s.banned || s.private) && ips.add(s.ip));
    (data.value.guard.bans || []).forEach((b) => b.kind === 'ip' && ips.add(b.target));
    return ips;
});
const canBan = (ip: string) => !!ip && !unbannable.value.has(ip);

const banIp = async (ip: string) => {
    try {
        await ElMessageBox.confirm(t('liveScreen.banConfirm', [ip]), t('liveScreen.banIp'), { type: 'warning' });
    } catch {
        return;
    }
    banning.value = ip;
    try {
        await banComputeGuard({ kind: 'ip', targets: [ip], minutes: 0 });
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

const revive = () =>
    nextTick(() => {
        renderTrend();
        poll();
    });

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
watch(isZh, renderTrend);

onMounted(() => {
    resizeObserver = new ResizeObserver(() => {
        if (chart && visible(trendRef.value)) chart.resize();
        else renderTrend();
    });
    if (trendRef.value) resizeObserver.observe(trendRef.value);
    startPolling();
});
onBeforeUnmount(() => {
    stopPolling();
    resizeObserver?.disconnect();
    chart?.dispose();
    chart = undefined;
});
</script>

<style scoped lang="scss" src="./screen.scss"></style>
<style scoped lang="scss">
.ai-map {
    flex: 1.7;
    min-height: 0;
}

.ai-chart {
    flex: 0.9;
}

.ai-sources {
    flex: 1.6;
}

@media (min-width: 1401px) {
    .ai-grid {
        grid-template-columns: 290px minmax(0, 1fr) 360px;
    }
}

@media (max-width: 1100px) {
    .ai-map {
        flex: none;
    }
}

.ai-legend {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-left: auto;
    font-size: 11px;
    font-weight: 400;
    color: var(--ls-muted);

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

.rk__bar--cyan i {
    background: linear-gradient(90deg, #0284c7, #38bdf8);
}

.rk__err {
    margin-top: 3px;
    font-size: 11px;
    color: #fda4af;
}

.feed__row.is-bad {
    background: linear-gradient(90deg, rgba(244, 63, 94, 0.08), transparent);
}

.feed__url span {
    color: #c4b5fd;
}

.ai-count {
    font-size: 11px;
    font-weight: 400;
    color: var(--ls-muted);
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
        font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
    }

    &__loc {
        flex: 1;
        min-width: 0;
        overflow: hidden;
        font-size: 11px;
        color: var(--ls-muted);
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
        color: var(--ls-muted);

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
        color: var(--ls-muted);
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

.feed__ban {
    flex-shrink: 0;
    align-self: center;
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
</style>
