<template>
    <div>
        <RouterButton :buttons="buttons" />
        <LayoutContent :title="$t('compute.pool.cluster')" back-name="ComputePools">
            <template #rightToolBar>
                <span class="sync-hint">
                    <el-tag v-if="paused" type="info" size="small">{{ $t('compute.paused') }}</el-tag>
                    <span v-else-if="refreshedAt">{{ $t('compute.refreshedAt') }} {{ refreshedAt }}</span>
                </span>
                <el-button :icon="Refresh" @click="tick(true)" />
            </template>
            <template #main>
                <OverviewTab ref="tabRef" @goto="onGoto" />
            </template>
        </LayoutContent>
    </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Refresh } from '@element-plus/icons-vue';
import i18n from '@/lang';
import { useComputePoll } from '../poll';
import OverviewTab from '../overview/index.vue';

// Cluster overview of the compute pools, as a full page.
const router = useRouter();
const buttons = computed(() => [
    { label: i18n.global.t('aiTools.model.services'), path: '/ai/model-services' },
    { label: i18n.global.t('compute.pool.title'), path: '/ai/model-services/pools' },
    { label: i18n.global.t('compute.ana.title'), path: '/ai/model-services/analytics' },
]);
const tabRef = ref<any>();
const { paused, refreshedAt, tick } = useComputePoll(tabRef);

const onGoto = (tab: string) => {
    if (tab === 'hosts') router.push('/ai/gpu/scheduling');
    else if (tab === 'instances') router.push('/ai/vllm/cluster');
    else if (tab === 'access') router.push('/ai/model-services/pools/router');
    else if (tab === 'pools') router.push('/ai/model-services/pools');
};
</script>

<style scoped>
.sync-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-right: 12px;
}
</style>
