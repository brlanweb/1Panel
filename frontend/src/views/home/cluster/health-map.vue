<template>
    <div class="health-map" v-loading="!loaded">
        <div class="health-map__toolbar">
            <div class="health-legend">
                <span
                    v-for="lv in levels"
                    :key="lv"
                    class="health-legend__item"
                    :class="{ 'is-off': hidden.includes(lv) }"
                    @click="toggleLevel(lv)"
                >
                    <i class="health-legend__dot" :class="'bg-' + lv" />
                    {{ $t('home.health.' + lv) }} {{ countBy(lv) }}
                </span>
            </div>
            <el-segmented v-model="metric" :options="metricOptions" size="small" />
        </div>

        <div class="health-map__body">
            <!-- Node tiles: one square per node, color = health level, inner
            fill = the chosen metric. Scales to many nodes without scrolling
            through cards. -->
            <el-scrollbar class="health-grid-scroll">
                <div class="health-grid">
                    <el-tooltip
                        v-for="node in visibleNodes"
                        :key="node.nodeId"
                        placement="top"
                        :show-after="150"
                        :raw-content="false"
                    >
                        <template #content>
                            <div class="tile-tip">
                                <div class="tile-tip__title">{{ node.name }} · {{ node.ip }}</div>
                                <div>
                                    CPU {{ node.cpu.toFixed(1) }}% · {{ $t('cluster.memShort') }}
                                    {{ node.mem.toFixed(1) }}% · {{ $t('cluster.diskShort') }}
                                    {{ node.disk.toFixed(1) }}%
                                    <template v-if="node.gpu !== null">· GPU {{ node.gpu.toFixed(0) }}%</template>
                                </div>
                                <div v-if="node.cpuTemp || node.gpuTemp">
                                    <template v-if="node.cpuTemp">
                                        {{ $t('home.cpuTemp') }} {{ node.cpuTemp.toFixed(0) }}°C
                                    </template>
                                    <template v-if="node.gpuTemp">
                                        {{ $t('home.gpuTemp') }} {{ node.gpuTemp.toFixed(0) }}°C
                                    </template>
                                </div>
                                <div v-for="(r, i) in node.risks" :key="i">⚠ {{ riskText(r) }}</div>
                                <div v-if="!node.online && node.error">{{ node.error }}</div>
                            </div>
                        </template>
                        <div
                            class="health-tile"
                            :class="['tile-' + node.level, { 'is-master': node.isMaster }]"
                            @click="routerToName('ClusterResource')"
                        >
                            <div
                                class="health-tile__fill"
                                :style="{ height: (node.online ? metricValue(node) : 0) + '%' }"
                            />
                            <span class="health-tile__value">
                                {{ node.online ? metricValue(node).toFixed(0) + '%' : '—' }}
                            </span>
                            <span class="health-tile__name">{{ node.name }}</span>
                        </div>
                    </el-tooltip>
                    <div v-if="loaded && !visibleNodes.length" class="health-empty">
                        {{ $t('home.clusterNoNode') }}
                    </div>
                </div>
            </el-scrollbar>

            <div class="health-side">
                <div class="health-score">
                    <el-progress
                        type="dashboard"
                        :width="118"
                        :stroke-width="10"
                        :percentage="summary.score"
                        :color="scoreColor"
                    >
                        <template #default>
                            <div class="health-score__value">{{ summary.score }}</div>
                            <div class="health-score__label">{{ $t('home.clusterHealthScore') }}</div>
                        </template>
                    </el-progress>
                </div>
                <div class="health-risks-title">
                    {{ $t('home.securityRisks') }}
                    <el-tag size="small" :type="risks.length ? 'danger' : 'success'" round>{{ risks.length }}</el-tag>
                </div>
                <el-scrollbar class="health-risks">
                    <div v-if="!risks.length" class="health-risks__ok">{{ $t('home.noRisk') }}</div>
                    <div v-for="(r, i) in risks" :key="i" class="health-risk" :class="'risk-' + r.level">
                        <span class="health-risk__node">{{ r.nodeId === 0 ? masterName : r.name }}</span>
                        <span class="health-risk__text">{{ riskText(r) }}</span>
                    </div>
                </el-scrollbar>
            </div>
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import i18n from '@/lang';
import { routerToName } from '@/utils/router';
import { HealthLevel, HealthNode, riskText, useClusterHealth } from './useClusterHealth';

const { loaded, healthNodes, risks, summary } = useClusterHealth();

const levels: HealthLevel[] = ['healthy', 'warning', 'critical', 'offline'];
const hidden = ref<HealthLevel[]>([]);
const toggleLevel = (lv: HealthLevel) => {
    hidden.value = hidden.value.includes(lv) ? hidden.value.filter((x) => x !== lv) : [...hidden.value, lv];
};
const countBy = (lv: HealthLevel) => healthNodes.value.filter((n) => n.level === lv).length;
const visibleNodes = computed(() => healthNodes.value.filter((n) => !hidden.value.includes(n.level)));

type MetricKey = 'cpu' | 'mem' | 'disk' | 'gpu';
const metric = ref<MetricKey>('cpu');
const metricOptions = computed(() => {
    const list = [
        { label: 'CPU', value: 'cpu' },
        { label: i18n.global.t('cluster.memShort'), value: 'mem' },
        { label: i18n.global.t('cluster.diskShort'), value: 'disk' },
    ];
    if (healthNodes.value.some((n) => n.gpu !== null)) list.push({ label: 'GPU', value: 'gpu' });
    return list;
});
const metricValue = (node: HealthNode) => {
    if (metric.value === 'gpu') return node.gpu ?? 0;
    return node[metric.value];
};

const masterName = computed(() => i18n.global.t('xpack.alert.clusterMasterNode'));
const scoreColor = computed(() => {
    const s = summary.value.score;
    if (s >= 90) return 'var(--el-color-success)';
    if (s >= 70) return 'var(--el-color-warning)';
    return 'var(--el-color-danger)';
});
</script>

<style scoped lang="scss">
.health-map {
    padding: 0 12px 12px;
}

.health-map__toolbar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    margin-bottom: 10px;
}

.health-legend {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    font-size: 12px;
    color: var(--el-text-color-regular);

    &__item {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        cursor: pointer;
        user-select: none;

        &.is-off {
            opacity: 0.35;
        }
    }

    &__dot {
        width: 10px;
        height: 10px;
        border-radius: 2px;
    }
}

.bg-healthy {
    background: var(--el-color-success);
}
.bg-warning {
    background: var(--el-color-warning);
}
.bg-critical {
    background: var(--el-color-danger);
}
.bg-offline {
    background: var(--el-color-info);
}

.health-map__body {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 220px;
    gap: 12px;
}

.health-grid-scroll {
    height: 400px;
}

.health-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(78px, 1fr));
    gap: 6px;
    padding-right: 6px;
}

.health-tile {
    position: relative;
    height: 64px;
    border-radius: 6px;
    overflow: hidden;
    cursor: pointer;
    display: flex;
    flex-direction: column;
    justify-content: center;
    align-items: center;
    border: 1px solid transparent;
    transition: transform 0.12s ease;

    &:hover {
        transform: translateY(-1px);
    }

    &.is-master {
        box-shadow: inset 0 0 0 2px var(--el-color-primary);
    }

    &__fill {
        position: absolute;
        left: 0;
        right: 0;
        bottom: 0;
        opacity: 0.35;
        transition: height 0.3s ease;
    }

    &__value {
        position: relative;
        font-size: 15px;
        font-weight: 600;
        line-height: 20px;
    }

    &__name {
        position: relative;
        max-width: 92%;
        font-size: 11px;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }
}

.tile-healthy {
    background: var(--el-color-success-light-9);
    border-color: var(--el-color-success-light-7);
    color: var(--el-color-success-dark-2);
    .health-tile__fill {
        background: var(--el-color-success);
    }
}
.tile-warning {
    background: var(--el-color-warning-light-9);
    border-color: var(--el-color-warning-light-5);
    color: var(--el-color-warning-dark-2);
    .health-tile__fill {
        background: var(--el-color-warning);
    }
}
.tile-critical {
    background: var(--el-color-danger-light-9);
    border-color: var(--el-color-danger-light-5);
    color: var(--el-color-danger-dark-2);
    animation: tile-pulse 2s ease-in-out infinite;
    .health-tile__fill {
        background: var(--el-color-danger);
    }
}
.tile-offline {
    background: var(--el-fill-color);
    border-color: var(--el-border-color);
    color: var(--el-text-color-secondary);
}

@keyframes tile-pulse {
    50% {
        box-shadow: 0 0 0 3px var(--el-color-danger-light-7);
    }
}

.health-empty {
    grid-column: 1 / -1;
    padding: 40px 0;
    text-align: center;
    font-size: 13px;
    color: var(--el-text-color-secondary);
}

.health-side {
    display: flex;
    flex-direction: column;
    min-height: 0;
    height: 400px;
}

.health-score {
    display: flex;
    justify-content: center;

    &__value {
        font-size: 26px;
        font-weight: 600;
    }

    &__label {
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }
}

.health-risks-title {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 6px;
    font-size: 13px;
    font-weight: 600;
}

.health-risks {
    flex: 1;
    min-height: 0;

    &__ok {
        padding: 20px 0;
        text-align: center;
        font-size: 12px;
        color: var(--el-color-success);
    }
}

.health-risk {
    display: flex;
    flex-direction: column;
    padding: 5px 8px;
    margin-bottom: 4px;
    border-radius: 4px;
    font-size: 12px;
    border-left: 3px solid var(--el-color-warning);
    background: var(--el-color-warning-light-9);

    &.risk-critical {
        border-left-color: var(--el-color-danger);
        background: var(--el-color-danger-light-9);
    }

    &__node {
        font-weight: 600;
    }

    &__text {
        color: var(--el-text-color-regular);
        word-break: break-all;
    }
}

.tile-tip {
    line-height: 18px;

    &__title {
        font-weight: 600;
        margin-bottom: 2px;
    }
}

@media only screen and (max-width: 991px) {
    .health-map__body {
        grid-template-columns: 1fr;
    }
    .health-side {
        height: auto;
    }
    .health-risks {
        max-height: 200px;
    }
}
</style>
