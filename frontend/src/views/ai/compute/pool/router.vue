<template>
    <div>
        <RouterButton :buttons="buttons" />
        <LayoutContent :title="$t('compute.pool.routerSetting')" back-name="ComputePools">
            <template #rightToolBar>
                <span class="sync-hint">
                    <el-tag v-if="paused" type="info" size="small">{{ $t('compute.paused') }}</el-tag>
                    <span v-else-if="refreshedAt">{{ $t('compute.refreshedAt') }} {{ refreshedAt }}</span>
                </span>
                <el-button :icon="Refresh" @click="tick(true)" />
            </template>
            <template #main>
                <AccessTab ref="tabRef" />
            </template>
        </LayoutContent>
    </div>
</template>

<script lang="ts" setup>
import { computed, ref } from 'vue';
import { Refresh } from '@element-plus/icons-vue';
import i18n from '@/lang';
import { useComputePoll } from '../poll';
import AccessTab from '../access/index.vue';

// Model router setting and external keys, as a full page.
const buttons = computed(() => [
    { label: i18n.global.t('aiTools.model.services'), path: '/ai/model-services' },
    { label: i18n.global.t('compute.pool.title'), path: '/ai/model-services/pools' },
    { label: i18n.global.t('compute.ana.title'), path: '/ai/model-services/analytics' },
]);
const tabRef = ref<any>();
// Polls the key usage counters only; the setting form is never overwritten.
const { paused, refreshedAt, tick } = useComputePoll(tabRef);
</script>

<style scoped>
.sync-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
    margin-right: 12px;
}
</style>
