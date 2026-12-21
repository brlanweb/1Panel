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
                                    <template v-if="e.tokens">· {{ fmtInt(e.tokens) }} tok</template>
                                    <template v-if="e.latencyMs">· {{ fmtMs(e.latencyMs) }}</template>
                                </div>
                            </div>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('cluster.screenWaiting') }}</div>
                </div>
            </main>

            <aside class="ai-col">
                <div class="ai-panel ai-guard">
                    <div class="ai-panel__title">
                        {{ $t('liveScreen.aiGuard') }}
                        <span class="ai-guard__state" :class="data.guard.config.enable ? 'is-on' : 'is-off'">
                            {{ data.guard.config.enable ? $t('cluster.screenGuardOn') : $t('cluster.screenGuardOff') }}
                        </span>
                    </div>
                    <div class="ai-guard__stats">
                        <div>
                            <b>{{ fmtInt(data.guard.total) }}</b>
                            <span>{{ $t('liveScreen.blockedNow') }}</span>
                        </div>
                        <div>
                            <b>{{ fmtInt(data.guard.bannedToday) }}</b>
                            <span>{{ $t('cluster.guardStatToday') }}</span>
                        </div>
                        <div>
                            <b>{{ fmtInt(data.guard.blockedToday) }}</b>
                            <span>{{ $t('liveScreen.refused') }}</span>
                        </div>
                    </div>
                    <div class="ai-rules">
                        <span v-for="r in ruleChips" :key="r.key" class="ai-rule" :class="{ 'is-off': !r.on }">
                            {{ r.label }}
                        </span>
                    </div>
                </div>
                <div class="ai-panel ai-panel--grow">
                    <div class="ai-panel__title">{{ $t('liveScreen.recentBlocks') }}</div>
                    <ul v-if="data.guard.bans.length" class="ban-list">
                        <li v-for="b in data.guard.bans.slice(0, 12)" :key="b.kind + b.target" class="ban">
                            <span class="ban__reason" :class="'r-' + b.reason">
                                {{ $t('liveScreen.reason_' + b.reason) }}
                            </span>
                            <div class="ban__main">
                                <div class="ban__ip">
                                    <em>{{ b.kind === 'key' ? 'KEY' : 'IP' }}</em>
                                    {{ b.target }}
                                </div>
                                <div class="ban__meta">
                                    {{ (isZh ? b.locZh : b.locEn) || b.model || '—' }}
                                    <template v-if="b.hits">· {{ fmtCompact(b.hits) }}</template>
                                    <template v-if="b.blocked">· {{ $t('liveScreen.refusedN', [b.blocked]) }}</template>
                                </div>
                            </div>
                            <span class="ban__time">{{ sinceText(b.bannedAt) }}</span>
                        </li>
                    </ul>
                    <div v-else class="ai-empty">{{ $t('cluster.screenNoBans') }}</div>
                </div>
            </aside>
        </section>
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import type { EChartsType } from 'echarts/core';
import echarts from '@/utils/echarts';
import { getComputeLive } from '@/api/modules/compute';
import { Compute } from '@/api/interface/compute';
import i18n from '@/lang';

defineOptions({ name: 'AiLiveScreen' });
const props = defineProps({ active: { type: Boolean, default: true } });

const POLL_MS = 3000;
const COLOR = { req: '#38bdf8', fail: '#fb7185', tok: '#a78bfa', ok: '#34d399', amber: '#fbbf24' };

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
});

const rootRef = ref<HTMLElement>();
const trendRef = ref<HTMLElement>();
const data = ref<Compute.Live>(emptyLive());
const loaded = ref(false);
const errorMsg = ref('');
const isFullscreen = ref(false);
const clock = ref(clockOf(Date.now()));
let chart: EChartsType | undefined;
let pollTimer: number | undefined;
let clockTimer: number | undefined;
let resizeObserver: ResizeObserver | undefined;
let inflight = false;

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
            key: 'hour',
            label: t('liveScreen.hourCalls'),
            value: fmtInt(d.requests),
            unit: '',
            sub: `${fmtCompact(d.tokens)} tokens`,
            color: COLOR.tok,
        },
        { key: 'rpm', label: t('liveScreen.rpm'), value: d.rpm.toFixed(1), unit: 'RPM', sub: '', color: COLOR.amber },
        {
            key: 'fail',
            label: t('liveScreen.failRate'),
            value: d.requests ? ((d.failures / d.requests) * 100).toFixed(2) : '0.00',
            unit: '%',
            sub: t('liveScreen.failN', [fmtInt(d.failures)]),
            color: COLOR.fail,
        },
        {
            key: 'lat',
            label: t('liveScreen.latency'),
            value: d.avgLatencyMs ? fmtMs(d.avgLatencyMs) : '—',
            unit: '',
            sub: d.avgTtftMs ? `TTFT ${fmtMs(d.avgTtftMs)}` : '',
            color: COLOR.ok,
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

const ruleChips = computed(() => {
    const c = data.value.guard.config;
    const on = c.enable;
    return [
        {
            key: 'auth',
            label: `${t('liveScreen.reason_authfail')} ≥${c.maxAuthFail || '-'}`,
            on: on && c.maxAuthFail > 0,
        },
        {
            key: 'req',
            label: `${t('liveScreen.reason_requests')} ≥${c.maxRequests || '-'}`,
            on: on && c.maxRequests > 0,
        },
        {
            key: 'fail',
            label: `${t('liveScreen.reason_failures')} ≥${c.maxFailures || '-'}`,
            on: on && c.maxFailures > 0,
        },
        {
            key: 'tok',
            label: `${t('liveScreen.reason_tokens')} ≥${c.maxTokens ? fmtCompact(c.maxTokens) : '-'}`,
            on: on && c.maxTokens > 0,
        },
    ];
});

const notice = computed(() => {
    if (errorMsg.value) return errorMsg.value;
    if (!loaded.value) return '';
    if (!data.value.routerEnabled) return t('liveScreen.routerDisabledHint');
    return '';
});

const visible = (el?: HTMLElement) => !!el && el.clientWidth > 0 && el.clientHeight > 0;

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
        grid: { left: 44, right: 54, top: 16, bottom: 24 },
        tooltip: {
            trigger: 'axis',
            backgroundColor: 'rgba(6, 18, 36, 0.94)',
            borderColor: 'rgba(56, 189, 248, 0.35)',
            textStyle: { color: '#e2e8f0', fontSize: 12 },
        },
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

const poll = async () => {
    if (inflight || !props.active || document.hidden) return;
    inflight = true;
    try {
        const res = await getComputeLive();
        if (!res?.data) return;
        const d = res.data;
        data.value = {
            ...emptyLive(),
            ...d,
            minutes: d.minutes || [],
            models: d.models || [],
            consumers: d.consumers || [],
            events: d.events || [],
            guard: { ...emptyLive().guard, ...(d.guard || {}), bans: d.guard?.bans || [] },
        };
        errorMsg.value = '';
        loaded.value = true;
        nextTick(renderTrend);
    } catch (e: any) {
        const status = e?.response?.status;
        errorMsg.value = status === 404 ? t('liveScreen.aiUnsupported') : e?.message || t('cluster.monitorLoadError');
        loaded.value = true;
    } finally {
        inflight = false;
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
        if (!visible(trendRef.value)) return;
        chart?.dispose();
        chart = undefined;
        renderTrend();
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
    nextTick(() => chart?.resize());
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
watch(isZh, () => renderTrend());

onMounted(() => {
    resizeObserver = new ResizeObserver(() => {
        if (chart && visible(trendRef.value)) chart.resize();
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
});
</script>

<style scoped lang="scss">
.ai {
    --ai-muted: #7c8ba1;
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 12px;
    height: max(780px, calc(100vh - 200px));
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
    grid-template-columns: 300px minmax(0, 1fr) 330px;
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
        flex: 1.1;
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
