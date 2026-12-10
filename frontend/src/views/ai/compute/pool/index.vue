<template>
    <div>
        <RouterButton :buttons="buttons" />
        <LayoutContent v-loading="loading" :title="$t('compute.pool.title')">
            <template #leftToolBar>
                <el-button type="primary" @click="createRef.open()">{{ $t('compute.pool.create') }}</el-button>
                <el-button @click="router.push('/ai/model-services/pools/cluster')">
                    {{ $t('compute.pool.cluster') }}
                </el-button>
                <el-button @click="router.push('/ai/model-services/pools/router')">
                    {{ $t('compute.pool.routerSetting') }}
                </el-button>
            </template>
            <template #rightToolBar>
                <span class="sync-hint">
                    <el-tag v-if="paused" type="info" size="small">{{ $t('compute.paused') }}</el-tag>
                    <span v-else-if="refreshedAt">{{ $t('compute.refreshedAt') }} {{ refreshedAt }}</span>
                </span>
                <el-button :icon="Refresh" @click="tick(true)" />
            </template>
            <template #prompt>
                <el-alert type="info" :closable="false" :title="$t('compute.pool.helper')" />
                <el-alert
                    v-if="setting && setting.enabled && !setting.running"
                    class="mt-2"
                    type="error"
                    :closable="false"
                    show-icon
                    :title="$t('compute.pool.routerDown', [setting.listen, setting.error || ''])"
                />
            </template>
            <template #main>
                <div v-if="alerts.length" class="sug-bar mb-3">
                    <div v-for="s in alerts" :key="s.id" class="sug-item">
                        <el-tag size="small" :type="sevType(s.severity)">{{ $t('compute.suggest.' + s.kind) }}</el-tag>
                        <span class="strong ml-2">{{ poolName(s.servedName) }}</span>
                        <span class="sub ml-2">{{ s.reason }}</span>
                        <span class="spacer" />
                        <el-button size="small" link @click="onDismiss(s)">
                            {{ $t('compute.suggest.dismiss') }}
                        </el-button>
                    </div>
                </div>
                <el-table :data="pools" row-key="id" :empty-text="$t('compute.pool.empty')">
                    <el-table-column :label="$t('commons.table.name')" min-width="200" fixed="left">
                        <template #default="{ row }">
                            <el-button link type="primary" @click="gotoDetail(row)">
                                {{ row.name || row.servedName }}
                            </el-button>
                            <div class="sub mono">{{ row.servedName }}</div>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('compute.pool.replicas')" width="120">
                        <template #default="{ row }">
                            <span :class="row.healthy < 1 ? 'stat-danger' : 'stat-success'">{{ row.healthy }}</span>
                            / {{ row.instances }}
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('compute.metric.load')" min-width="150">
                        <template #default="{ row }">
                            <template v-if="metric(row)">
                                <div>
                                    {{ $t('compute.metric.running') }} {{ num(metric(row)!.running, 0) }} ·
                                    <span :class="metric(row)!.waiting ? 'stat-warning' : ''">
                                        {{ $t('compute.metric.waiting') }} {{ num(metric(row)!.waiting, 0) }}
                                    </span>
                                </div>
                                <div class="sub">{{ num(metric(row)!.genTps) }} tok/s</div>
                            </template>
                            <span v-else>—</span>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('compute.metric.kv')" min-width="130">
                        <template #default="{ row }">
                            <el-progress
                                v-if="metric(row)"
                                :percentage="pct(metric(row)!.kvUsage * 100)"
                                :color="barColor(metric(row)!.kvUsage * 100)"
                                :stroke-width="8"
                            />
                            <span v-else>—</span>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('compute.metric.ttft')" width="110">
                        <template #default="{ row }">{{ ms(metric(row)?.ttftMs || 0) }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('compute.pool.service')" min-width="140">
                        <template #default="{ row }">
                            <el-tag
                                v-if="row.serviceMissing || !row.accountId"
                                size="small"
                                type="warning"
                                effect="plain"
                            >
                                {{ $t('compute.pool.noService') }}
                            </el-tag>
                            <el-button v-else link type="primary" @click="gotoService(row)">
                                {{ $t('compute.pool.openService') }}
                            </el-button>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('commons.table.operate')" width="200" fixed="right">
                        <template #default="{ row }">
                            <el-button link type="primary" @click="gotoDetail(row)">
                                {{ $t('compute.pool.manage') }}
                            </el-button>
                            <el-button
                                v-if="row.serviceMissing || !row.accountId"
                                link
                                type="primary"
                                @click="onBind(row)"
                            >
                                {{ $t('compute.pool.bind') }}
                            </el-button>
                            <el-button link type="danger" @click="onDelete(row)">
                                {{ $t('commons.button.delete') }}
                            </el-button>
                        </template>
                    </el-table-column>
                </el-table>
            </template>
        </LayoutContent>

        <PoolCreate ref="createRef" @created="onCreated" />
        <KeyDialog ref="keyRef" />
    </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Refresh } from '@element-plus/icons-vue';
import i18n from '@/lang';
import { Compute } from '@/api/interface/compute';
import {
    dismissComputeSuggestion,
    getComputeOverview,
    getComputeSetting,
    listComputePools,
    listComputeSuggestions,
} from '@/api/modules/compute';
import { barColor, ms, num, pct } from '../helper';
import { useComputePoll } from '../poll';
import { bindPool, deletePool } from './actions';
import PoolCreate from './create.vue';
import KeyDialog from './key.vue';

const router = useRouter();
const buttons = computed(() => [
    { label: i18n.global.t('aiTools.model.services'), path: '/ai/model-services' },
    { label: i18n.global.t('compute.pool.title'), path: '/ai/model-services/pools' },
    { label: i18n.global.t('compute.ana.title'), path: '/ai/model-services/analytics' },
]);

const loading = ref(false);
const pools = ref<Compute.Pool[]>([]);
const models = ref<Compute.ModelSummary[]>([]);
const alerts = ref<Compute.Suggestion[]>([]);
const setting = ref<Compute.RouterSetting>();
const createRef = ref();
const keyRef = ref();

const target = ref<any>({ refresh: (force = false) => refresh(force) });
const { paused, refreshedAt, tick } = useComputePoll(target);

const metric = (row: Compute.Pool) => models.value.find((m) => m.servedName === row.servedName);
const poolName = (served: string) => pools.value.find((p) => p.servedName === served)?.name || served;
const sevType = (s: string) => (s === 'critical' ? 'danger' : s === 'warning' ? 'warning' : 'info');

const refresh = async (force = false) => {
    if (force && !pools.value.length) loading.value = true;
    try {
        const [p, o, s, st] = await Promise.all([
            listComputePools(),
            getComputeOverview(),
            listComputeSuggestions(),
            getComputeSetting(),
        ]);
        pools.value = p.data || [];
        models.value = o.data?.models || [];
        alerts.value = s.data || [];
        setting.value = st.data;
    } finally {
        loading.value = false;
    }
};

const gotoDetail = (row: Compute.Pool) => {
    router.push({ name: 'ComputePoolDetail', params: { id: row.id } });
};

const onCreated = (res: Compute.PoolRes, row: Partial<Compute.Pool>) => {
    if (res?.key) keyRef.value.open(res.key, row);
    refresh(true);
};

const onBind = async (row: Compute.Pool) => {
    const res = await bindPool(row);
    keyRef.value.open(res.key, row);
    refresh(true);
};

const onDelete = async (row: Compute.Pool) => {
    await deletePool(row);
    refresh(true);
};

const gotoService = (row: Compute.Pool) => {
    router.push({ path: '/ai/model-services', query: { name: row.name } });
};

const onDismiss = async (s: Compute.Suggestion) => {
    await dismissComputeSuggestion(s.id);
    alerts.value = alerts.value.filter((x) => x.id !== s.id);
};
</script>

<style scoped src="../style.css"></style>
<style scoped>
.sync-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-right: 12px;
}
.sug-bar {
    border: 1px solid var(--el-color-danger-light-5);
    background: var(--el-color-danger-light-9);
    border-radius: 4px;
    padding: 4px 12px;
}
.sug-item {
    display: flex;
    align-items: center;
    padding: 4px 0;
}
</style>
