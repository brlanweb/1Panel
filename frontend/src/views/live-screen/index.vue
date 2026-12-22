<template>
    <div class="lsp">
        <div class="lsp-bar">
            <el-segmented v-model="tab" :options="tabOptions" size="large" class="lsp-tabs" />
            <div v-if="tab === 'web'" class="lsp-node">
                <span>{{ $t('cluster.nodeName') }}</span>
                <el-select v-model="nodeName" class="p-w-200" filterable size="default">
                    <el-option :label="masterAlias" value="local" />
                    <el-option v-for="item in onlineNodes" :key="item.id" :label="item.name" :value="item.name" />
                </el-select>
            </div>
            <span v-else class="lsp-hint">{{ $t('liveScreen.aiMasterOnly') }}</span>
            <el-link class="lsp-guard" type="primary" @click="openGuard">
                {{ $t('liveScreen.guardSettings') }}
            </el-link>
        </div>

        <div v-show="tab === 'web'">
            <LiveScreen :node="nodeName" :node-label="nodeLabel" :active="tab === 'web'" />
        </div>
        <div v-show="tab === 'ai'">
            <AiScreen :active="tab === 'ai'" />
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
import AiScreen from './ai-screen.vue';

defineOptions({ name: 'LiveScreenPage' });

// The realtime screen only shows the two screens; their protection settings
// live in Website monitor (cluster/monitor), tabs webGuard / aiGuard.
type Tab = 'web' | 'ai';
const TABS: Tab[] = ['web', 'ai'];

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
]);

// Keep the screen in the URL so a refresh or a shared link reopens it.
watch(tab, (v) => router.replace({ query: { ...route.query, tab: v } }));

const openGuard = () =>
    router.push({ path: '/cluster/monitor', query: { tab: tab.value === 'ai' ? 'aiGuard' : 'webGuard' } });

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
    gap: 16px;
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
.lsp-guard {
    margin-left: auto;
}
</style>
