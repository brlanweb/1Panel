<template>
    <div class="lsp">
        <div class="lsp-bar">
            <el-segmented v-model="tab" :options="tabOptions" size="large" class="lsp-tabs" />
            <div v-if="tab === 'web' || tab === 'webGuard'" class="lsp-node">
                <span>{{ $t('cluster.nodeName') }}</span>
                <el-select v-model="nodeName" class="p-w-200" filterable size="default">
                    <el-option :label="masterAlias" value="local" />
                    <el-option v-for="item in onlineNodes" :key="item.id" :label="item.name" :value="item.name" />
                </el-select>
            </div>
            <span v-else class="lsp-hint">{{ $t('liveScreen.aiMasterOnly') }}</span>
        </div>

        <div v-show="tab === 'web'">
            <LiveScreen :node="nodeName" :node-label="nodeLabel" :active="tab === 'web'" />
        </div>
        <div v-show="tab === 'ai'">
            <AiScreen :active="tab === 'ai'" />
        </div>
        <div v-show="tab === 'webGuard'">
            <WebGuard :node="nodeName" :active="tab === 'webGuard'" />
        </div>
        <div v-show="tab === 'aiGuard'">
            <AiGuard :active="tab === 'aiGuard'" />
        </div>
    </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import i18n from '@/lang';
import { searchClusterNodes } from '@/api/modules/cluster';
import { Cluster } from '@/api/interface/cluster';
import { useGlobalStore } from '@/composables/useGlobalStore';
import LiveScreen from '@/views/cluster/monitor/live-screen.vue';
import WebGuard from '@/views/cluster/monitor/guard.vue';
import AiScreen from './ai-screen.vue';
import AiGuard from './ai-guard.vue';

defineOptions({ name: 'LiveScreenPage' });

type Tab = 'web' | 'ai' | 'webGuard' | 'aiGuard';
const TABS: Tab[] = ['web', 'ai', 'webGuard', 'aiGuard'];

const route = useRoute();
const router = useRouter();
const { globalStore } = useGlobalStore();
const masterAlias = globalStore.getMasterAlias();

const initial = String(route.query.tab || '') as Tab;
const tab = ref<Tab>(TABS.includes(initial) ? initial : 'web');
const nodeName = ref('local');
const onlineNodes = ref<Cluster.NodeInfo[]>([]);
const nodeLabel = computed(() => (nodeName.value === 'local' ? masterAlias : nodeName.value));

const tabOptions = computed(() => [
    { label: i18n.global.t('liveScreen.tabWeb'), value: 'web' },
    { label: i18n.global.t('liveScreen.tabAi'), value: 'ai' },
    { label: i18n.global.t('liveScreen.tabWebGuard'), value: 'webGuard' },
    { label: i18n.global.t('liveScreen.tabAiGuard'), value: 'aiGuard' },
]);

// Keep the tab in the URL so a refresh or a shared link reopens it.
watch(tab, (v) => router.replace({ query: { ...route.query, tab: v } }));

onMounted(async () => {
    try {
        const res = await searchClusterNodes({ page: 1, pageSize: 500 });
        onlineNodes.value = (res.data.items || []).filter((item) => item.status !== 'offline');
    } catch {
        onlineNodes.value = [];
    }
});
</script>

<style scoped lang="scss">
.lsp {
    display: flex;
    flex-direction: column;
    gap: 12px;
}
.lsp-bar {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
}
.lsp-node {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--el-text-color-regular);
}
.lsp-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
}
</style>
