<template>
    <div class="h-overview compute-stats" v-loading="loading && !loaded">
        <el-row>
            <el-col v-for="item in items" :key="item.key" class="overview-item">
                <span>{{ item.label }}</span>
                <div class="count">
                    <el-tooltip :content="item.tip" :disabled="!item.tip" placement="top">
                        <el-button link :type="item.type" @click="routerToName(item.route)">
                            {{ item.value }}
                        </el-button>
                    </el-tooltip>
                </div>
            </el-col>
        </el-row>
        <div v-if="error" class="compute-stats__error">{{ error }}</div>
    </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { getComputeOverview } from '@/api/modules/compute';
import { Compute } from '@/api/interface/compute';
import { routerToName } from '@/utils/router';
import i18n from '@/lang';

// Model / compute-pool numbers for the home overview card. Read from the
// master core only (compute endpoints never follow node switching).
const REFRESH_MS = 30000;
const overview = ref<Compute.Overview | null>(null);
const loading = ref(false);
const loaded = ref(false);
const error = ref('');
let timer: ReturnType<typeof setInterval> | undefined;

const load = async () => {
    if (document.hidden || loading.value) return;
    loading.value = true;
    try {
        const res = await getComputeOverview();
        overview.value = res.data;
        error.value = '';
    } catch (e: any) {
        error.value = e?.message || i18n.global.t('home.computeLoadFailed');
    } finally {
        loading.value = false;
        loaded.value = true;
    }
};

const items = computed(() => {
    const t = (key: string, args: unknown[] = []) => i18n.global.t(key, args);
    const o = overview.value;
    const models = o?.models || [];
    // A model is "online" while at least one of its instances is healthy.
    const onlineModels = models.filter((m) => m.healthy > 0).length;
    const queued = Math.round(models.reduce((sum, m) => sum + (m.waiting || 0), 0));
    const dash = (v: number) => (o ? String(v) : '—');
    return [
        {
            key: 'models',
            label: t('home.computeModels'),
            value: dash(models.length),
            tip: o ? t('home.computeModelsTip', [onlineModels, models.length - onlineModels]) : '',
            type: 'primary',
            route: 'ComputePools',
        },
        {
            key: 'nodesOnline',
            label: t('home.computeNodesOnline'),
            value: dash(o?.hostsOnline || 0),
            tip: o ? t('home.computeNodesTip', [o.hosts, o.hostsIdle, o.hostsCordoned]) : '',
            type: 'success',
            route: 'ComputePools',
        },
        {
            key: 'nodesOffline',
            label: t('home.computeNodesOffline'),
            value: dash((o?.hosts || 0) - (o?.hostsOnline || 0)),
            tip: '',
            type: o && o.hosts - o.hostsOnline > 0 ? 'danger' : 'primary',
            route: 'ComputePools',
        },
        {
            key: 'instances',
            label: t('home.computeInstances'),
            value: o ? `${o.instHealthy}/${o.instances}` : '—',
            tip: '',
            type: o && o.instHealthy < o.instances ? 'warning' : 'primary',
            route: 'ComputePools',
        },
        {
            key: 'queued',
            label: t('home.computeQueued'),
            value: dash(queued),
            tip: o ? t('home.computeQueuedTip', [o.runningJobs]) : '',
            type: queued > 0 ? 'warning' : 'primary',
            route: 'ComputePools',
        },
        {
            key: 'tps',
            label: t('home.computeGenTps'),
            value: o ? String(Math.round(o.genTps || 0)) : '—',
            tip: o ? `GPU ${o.gpus} · NPU ${o.npus} · ${t('home.computeGpuAvg')} ${o.gpuUtilAvg}%` : '',
            type: 'primary',
            route: 'ComputePools',
        },
    ];
});

const onVisibilityChange = () => {
    if (!document.hidden) load();
};

onMounted(() => {
    load();
    timer = setInterval(load, REFRESH_MS);
    document.addEventListener('visibilitychange', onVisibilityChange);
});

onBeforeUnmount(() => {
    if (timer) clearInterval(timer);
    document.removeEventListener('visibilitychange', onVisibilityChange);
});
</script>

<style scoped lang="scss">
.h-overview {
    text-align: center;

    .overview-item {
        flex: 1;
        min-width: 0;
    }

    span:first-child {
        font-size: 14px;
        color: var(--el-text-color-regular);
    }

    @media only screen and (max-width: 1300px) {
        span:first-child {
            font-size: 12px;
        }
    }

    .count {
        margin-top: 10px;

        :deep(.el-button) {
            font-size: 18px;
            line-height: 32px;
        }
    }
}

.compute-stats__error {
    margin-top: 8px;
    font-size: 12px;
    color: var(--el-color-danger);
}
</style>
