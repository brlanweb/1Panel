<template>
    <div>
        <RouterButton :buttons="buttons" />
        <LayoutContent
            v-loading="loading"
            :title="pool ? pool.name || pool.servedName : $t('compute.pool.detail')"
            back-name="ComputePools"
        >
            <template #rightToolBar>
                <span class="sync-hint">
                    <el-tag v-if="paused" type="info" size="small">{{ $t('compute.paused') }}</el-tag>
                    <span v-else-if="refreshedAt">{{ $t('compute.refreshedAt') }} {{ refreshedAt }}</span>
                </span>
                <el-button v-if="pool" @click="onBind">{{ $t('compute.pool.bind') }}</el-button>
                <el-button v-if="pool" type="danger" plain @click="onDelete">
                    {{ $t('commons.button.delete') }}
                </el-button>
                <el-button :icon="Refresh" @click="tick(true)" />
            </template>
            <template #main>
                <el-result v-if="missing" icon="warning" :title="$t('compute.pool.notFound')">
                    <template #extra>
                        <el-button type="primary" @click="goBack">{{ $t('commons.button.back') }}</el-button>
                    </template>
                </el-result>
                <template v-else-if="pool">
                    <el-descriptions :column="3" border class="mb-3">
                        <el-descriptions-item :label="$t('compute.pool.model')">
                            <span class="mono">{{ pool.servedName }}</span>
                        </el-descriptions-item>
                        <el-descriptions-item :label="$t('compute.pool.endpoint')">
                            <span class="mono">{{ pool.baseUrl || '—' }}</span>
                            <el-button v-if="pool.baseUrl" link type="primary" class="ml-2" @click="copy(pool.baseUrl)">
                                {{ $t('commons.button.copy') }}
                            </el-button>
                        </el-descriptions-item>
                        <el-descriptions-item :label="$t('compute.pool.service')">
                            <el-button
                                v-if="pool.accountId && !pool.serviceMissing"
                                link
                                type="primary"
                                @click="gotoService"
                            >
                                {{ pool.name }}
                            </el-button>
                            <el-tag v-else size="small" type="warning" effect="plain">
                                {{ $t('compute.pool.noService') }}
                            </el-tag>
                        </el-descriptions-item>
                        <el-descriptions-item :label="$t('compute.pool.replicas')">
                            <span :class="pool.healthy < 1 ? 'stat-danger' : 'stat-success'">{{ pool.healthy }}</span>
                            / {{ pool.instances }}
                        </el-descriptions-item>
                        <el-descriptions-item :label="$t('compute.metric.load')">
                            <template v-if="metric">
                                {{ $t('compute.metric.running') }} {{ num(metric.running, 0) }} ·
                                {{ $t('compute.metric.waiting') }} {{ num(metric.waiting, 0) }} ·
                                {{ num(metric.genTps) }} tok/s
                            </template>
                            <span v-else>—</span>
                        </el-descriptions-item>
                        <el-descriptions-item :label="$t('compute.metric.ttft')">
                            {{ ms(metric?.ttftMs || 0) }}
                            <span v-if="metric" class="sub ml-2">KV {{ pct((metric.kvUsage || 0) * 100) }}%</span>
                        </el-descriptions-item>
                    </el-descriptions>
                    <el-alert
                        v-if="pool.instances === 0"
                        type="info"
                        :closable="false"
                        show-icon
                        class="mb-3"
                        :title="$t('compute.pool.noReplica')"
                    />
                    <el-tabs v-model="tab">
                        <el-tab-pane :label="$t('compute.pool.tabInstances')" name="instances" />
                        <el-tab-pane :label="$t('compute.pool.tabJobs')" name="jobs" />
                    </el-tabs>
                    <InstancesTab v-if="tab === 'instances'" ref="tabRef" :served-name="pool.servedName" />
                    <JobsTab v-else ref="tabRef" :served-name="pool.servedName" />
                </template>
            </template>
        </LayoutContent>
        <KeyDialog ref="keyRef" />
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Refresh } from '@element-plus/icons-vue';
import i18n from '@/lang';
import { Compute } from '@/api/interface/compute';
import { getComputeOverview, getComputePool } from '@/api/modules/compute';
import { MsgSuccess } from '@/utils/message';
import { ms, num, pct, t } from '../helper';
import { useComputePoll } from '../poll';
import { bindPool, deletePool } from './actions';
import InstancesTab from '../instances/index.vue';
import JobsTab from '../jobs/index.vue';
import KeyDialog from './key.vue';

// Full page of one compute pool (it used to be a drawer, which was too
// narrow for the replica and job tables).
const route = useRoute();
const router = useRouter();
const buttons = computed(() => [
    { label: i18n.global.t('aiTools.model.services'), path: '/ai/model-services' },
    { label: i18n.global.t('compute.pool.title'), path: '/ai/model-services/pools' },
    { label: i18n.global.t('compute.ana.title'), path: '/ai/model-services/analytics' },
]);

const id = computed(() => Number(route.params.id) || 0);
const loading = ref(false);
const missing = ref(false);
const pool = ref<Compute.Pool>();
const metric = ref<Compute.ModelSummary>();
const tab = ref('instances');
const tabRef = ref<any>();
const keyRef = ref();

const load = async () => {
    if (!id.value) {
        missing.value = true;
        return;
    }
    try {
        const [p, o] = await Promise.all([getComputePool(id.value), getComputeOverview()]);
        pool.value = p.data;
        missing.value = false;
        metric.value = (o.data?.models || []).find((m) => m.servedName === p.data.servedName);
    } catch (e) {
        if (!pool.value) missing.value = true;
        throw e;
    }
};

// The poll refreshes the summary and the visible table.
const target = ref<any>({
    refresh: async (force = false) => {
        if (force && !pool.value) loading.value = true;
        try {
            await load();
        } finally {
            loading.value = false;
        }
        await nextTick();
        await tabRef.value?.refresh?.(force);
    },
});
const { paused, refreshedAt, tick, kick } = useComputePoll(target);

watch(tab, () => nextTick(() => tabRef.value?.refresh?.(true)));
watch(id, () => {
    pool.value = undefined;
    metric.value = undefined;
    missing.value = false;
    tab.value = 'instances';
    kick();
});

const goBack = () => router.push({ name: 'ComputePools' });

const gotoService = () => {
    if (pool.value) router.push({ path: '/ai/model-services', query: { name: pool.value.name } });
};

const onBind = async () => {
    if (!pool.value) return;
    const res = await bindPool(pool.value);
    keyRef.value.open(res.key, pool.value);
    tick(true);
};

const onDelete = async () => {
    if (!pool.value) return;
    await deletePool(pool.value);
    goBack();
};

const copy = async (text: string) => {
    try {
        await navigator.clipboard.writeText(text);
        MsgSuccess(t('commons.msg.copySuccess'));
    } catch {
        // insecure context (http): the value stays selectable
    }
};
</script>

<style scoped src="../style.css"></style>
<style scoped>
.sync-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-right: 12px;
}
</style>
