<template>
    <div class="cluster-status" v-loading="!loaded">
        <!-- Master node: the control plane of the cluster, shown first and
        highlighted instead of being just another row. -->
        <div v-if="master" class="master-card" :class="'is-' + master.level">
            <div class="master-card__head">
                <span class="master-badge">{{ $t('home.clusterMaster') }}</span>
                <span class="master-card__name">{{ master.name }}</span>
                <span class="master-card__ip">{{ master.ip }}</span>
                <el-tag size="small" :type="levelTag(master.level)" class="master-card__level">
                    {{ $t('home.health.' + master.level) }}
                </el-tag>
            </div>
            <div class="master-card__metrics">
                <div v-for="m in masterMetrics" :key="m.label" class="master-metric">
                    <div class="master-metric__top">
                        <span>{{ m.label }}</span>
                        <span :style="{ color: levelColor(m.value) }">{{ m.text }}</span>
                    </div>
                    <el-progress
                        :percentage="m.value"
                        :show-text="false"
                        :stroke-width="6"
                        :color="levelColor(m.value)"
                    />
                </div>
            </div>
            <div v-if="master.risks.length" class="master-card__risks">
                <span v-for="(r, i) in master.risks" :key="i" :class="'risk-' + r.level">{{ riskText(r) }}</span>
            </div>
        </div>

        <div class="cluster-stats">
            <div v-for="s in stats" :key="s.key" class="cluster-stat" @click="routerToName('ClusterResource')">
                <div class="cluster-stat__value" :class="s.cls">{{ s.value }}</div>
                <div class="cluster-stat__label">{{ s.label }}</div>
            </div>
        </div>

        <div class="cluster-avg">
            <div v-for="m in avgMetrics" :key="m.label" class="cluster-avg__item">
                <span class="cluster-avg__label">{{ m.label }}</span>
                <el-progress
                    :percentage="m.value"
                    :stroke-width="10"
                    :color="levelColor(m.value)"
                    :format="() => m.value.toFixed(1) + '%'"
                />
            </div>
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import i18n from '@/lang';
import { routerToName } from '@/utils/router';
import { HealthLevel, riskText, useClusterHealth } from './useClusterHealth';

const { loaded, summary, thresholds } = useClusterHealth();
const t = (key: string) => i18n.global.t(key);

const master = computed(() => summary.value.master);

const levelColor = (value: number) => {
    if (value >= thresholds.value.crit) return 'var(--el-color-danger)';
    if (value >= thresholds.value.warn) return 'var(--el-color-warning)';
    return 'var(--el-color-success)';
};
const levelTag = (level: HealthLevel) => (level === 'healthy' ? 'success' : level === 'warning' ? 'warning' : 'danger');

const masterMetrics = computed(() => {
    const m = master.value;
    if (!m) return [];
    const list = [
        { label: 'CPU', value: m.cpu },
        { label: t('cluster.memShort'), value: m.mem },
        { label: t('cluster.diskShort'), value: m.disk },
    ];
    if (m.gpu !== null) list.push({ label: 'GPU', value: m.gpu });
    return list.map((item) => ({ ...item, value: Math.round(item.value), text: `${item.value.toFixed(0)}%` }));
});

const stats = computed(() => {
    const s = summary.value;
    return [
        { key: 'total', label: t('home.clusterTotal'), value: s.total, cls: '' },
        { key: 'online', label: t('cluster.online'), value: s.online, cls: 'is-success' },
        { key: 'offline', label: t('cluster.offline'), value: s.offline, cls: s.offline ? 'is-danger' : '' },
        { key: 'warning', label: t('home.health.warning'), value: s.warning, cls: s.warning ? 'is-warning' : '' },
        { key: 'critical', label: t('home.health.critical'), value: s.critical, cls: s.critical ? 'is-danger' : '' },
        { key: 'score', label: t('home.clusterHealthScore'), value: `${s.score}%`, cls: scoreClass(s.score) },
    ];
});
const scoreClass = (score: number) => (score >= 90 ? 'is-success' : score >= 70 ? 'is-warning' : 'is-danger');

const avgMetrics = computed(() => [
    { label: t('home.clusterAvgCpu'), value: summary.value.avgCpu },
    { label: t('home.clusterAvgMem'), value: summary.value.avgMem },
    { label: t('home.clusterAvgDisk'), value: summary.value.avgDisk },
]);
</script>

<style scoped lang="scss">
.cluster-status {
    padding: 4px 18px 0;
    min-height: 200px;
}

.master-card {
    padding: 10px 12px;
    border: 1px solid var(--el-border-color-lighter);
    border-left: 4px solid var(--el-color-success);
    border-radius: 8px;
    background: var(--el-fill-color-lighter);

    &.is-warning {
        border-left-color: var(--el-color-warning);
    }
    &.is-critical,
    &.is-offline {
        border-left-color: var(--el-color-danger);
    }

    &__head {
        display: flex;
        align-items: center;
        gap: 8px;
        min-width: 0;
    }

    &__name {
        font-weight: 600;
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
    }

    &__ip {
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }

    &__level {
        margin-left: auto;
    }

    &__metrics {
        display: grid;
        grid-template-columns: repeat(auto-fit, minmax(90px, 1fr));
        gap: 12px;
        margin-top: 10px;
    }

    &__risks {
        display: flex;
        flex-wrap: wrap;
        gap: 4px 12px;
        margin-top: 8px;
        font-size: 12px;
    }
}

.master-badge {
    flex-shrink: 0;
    padding: 0 6px;
    border-radius: 4px;
    font-size: 11px;
    line-height: 18px;
    color: #fff;
    background: var(--el-color-primary);
}

.master-metric__top {
    display: flex;
    justify-content: space-between;
    font-size: 12px;
    margin-bottom: 4px;
    color: var(--el-text-color-regular);
}

.risk-warning {
    color: var(--el-color-warning);
}
.risk-critical {
    color: var(--el-color-danger);
}

.cluster-stats {
    display: grid;
    grid-template-columns: repeat(6, minmax(0, 1fr));
    gap: 8px;
    margin-top: 14px;
}

.cluster-stat {
    text-align: center;
    padding: 6px 0;
    border-radius: 6px;
    cursor: pointer;

    &:hover {
        background: var(--el-fill-color-light);
    }

    &__value {
        font-size: 20px;
        font-weight: 600;
        line-height: 28px;
        color: var(--el-text-color-primary);

        &.is-success {
            color: var(--el-color-success);
        }
        &.is-warning {
            color: var(--el-color-warning);
        }
        &.is-danger {
            color: var(--el-color-danger);
        }
    }

    &__label {
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }
}

.cluster-avg {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    margin-top: 14px;

    &__label {
        display: block;
        margin-bottom: 4px;
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }
}

@media only screen and (max-width: 767px) {
    .cluster-stats {
        grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .cluster-avg {
        grid-template-columns: 1fr;
    }
}
</style>
