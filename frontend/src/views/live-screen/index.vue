<template>
    <div class="ls ls-dark" :class="{ 'is-fs': isFullscreen }">
        <div class="ls-bg" />
        <header class="ls-head">
            <div class="ls-title">
                <span class="ls-title__mark" />
                <span class="ls-title__text">{{ $t('menu.liveScreen') }}</span>
            </div>
            <nav class="ls-tabs" role="tablist">
                <button
                    v-for="item in TABS"
                    :key="item.value"
                    type="button"
                    role="tab"
                    class="ls-tab"
                    :class="{ 'is-active': tab === item.value }"
                    :aria-selected="tab === item.value"
                    @click="tab = item.value"
                >
                    {{ $t(item.label) }}
                </button>
                <HelpTip v-if="help" :content="help" />
            </nav>
            <div class="ls-head__right">
                <el-select v-if="isWeb" v-model="nodeName" class="ls-node" filterable size="small">
                    <el-option :label="masterAlias" value="local" />
                    <el-option v-for="item in onlineNodes" :key="item.id" :label="item.name" :value="item.name" />
                </el-select>
                <button
                    class="ls-live"
                    :class="{ 'is-off': paused || !online[tab] }"
                    type="button"
                    :title="paused ? $t('cluster.screenResume') : $t('cluster.screenPause')"
                    @click="paused = !paused"
                >
                    <i />
                    {{ paused ? $t('cluster.screenPaused') : $t('cluster.screenLive') }}
                </button>
                <span class="ls-clock">{{ clock }}</span>
                <button class="ls-btn" type="button" :title="guardTitle" @click="guardOpen = true">
                    <el-icon><Setting /></el-icon>
                </button>
                <button
                    class="ls-btn"
                    type="button"
                    :title="isFullscreen ? $t('cluster.screenExitFullscreen') : $t('cluster.screenFullscreen')"
                    @click="toggleFullscreen"
                >
                    <el-icon>
                        <Close v-if="isFullscreen" />
                        <FullScreen v-else />
                    </el-icon>
                </button>
            </div>
        </header>

        <LiveScreen
            v-if="opened.web"
            v-show="tab === 'web'"
            :node="nodeName"
            :active="tab === 'web' && !paused"
            @online="online.web = $event"
        />
        <AiScreen
            v-if="opened.ai"
            v-show="tab === 'ai'"
            :active="tab === 'ai' && !paused"
            @online="online.ai = $event"
        />

        <el-dialog
            v-model="guardOpen"
            class="ls-dark"
            :title="guardTitle"
            width="min(1280px, 94vw)"
            top="6vh"
            append-to-body
            destroy-on-close
        >
            <WebGuard v-if="isWeb" :node="nodeName" :active="guardOpen" />
            <AiGuard v-else :active="guardOpen" />
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onDeactivated, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { Close, FullScreen, Setting } from '@element-plus/icons-vue';
import { searchClusterNodes } from '@/api/modules/cluster';
import { Cluster } from '@/api/interface/cluster';
import { useGlobalStore } from '@/composables/useGlobalStore';
import LiveScreen from '@/views/cluster/monitor/live-screen.vue';
import WebGuard from '@/views/cluster/monitor/guard.vue';
import AiScreen from './ai-screen.vue';
import AiGuard from './ai-guard.vue';
import HelpTip from './help-tip.vue';
import { clockOf, t } from './utils';

defineOptions({ name: 'LiveScreenPage' });

// One frame (header, tabs, node, clock, fullscreen) around the two screens;
// the gear opens the protection settings of the current one.
type Tab = 'web' | 'ai';
const TABS: { value: Tab; label: string }[] = [
    { value: 'web', label: 'liveScreen.tabWeb' },
    { value: 'ai', label: 'liveScreen.tabAi' },
];
// Links to the former protection tabs open the matching dialog.
const LEGACY_TABS: Record<string, Tab> = { webGuard: 'web', aiGuard: 'ai' };

const route = useRoute();
const router = useRouter();
const { globalStore } = useGlobalStore();
const masterAlias = globalStore.getMasterAlias();

const legacyTab = LEGACY_TABS[String(route.query.tab)];
const initial = legacyTab || TABS.find((item) => item.value === route.query.tab)?.value || 'web';
const tab = ref<Tab>(initial);
const guardOpen = ref(!!legacyTab);
// Mounted on first visit, then kept.
const opened = reactive<Partial<Record<Tab, boolean>>>({ [initial]: true });
const online = reactive<Partial<Record<Tab, boolean>>>({ web: true, ai: true });
const paused = ref(false);
const nodeName = ref('local');
const onlineNodes = ref<Cluster.NodeInfo[]>([]);
const clock = ref(clockOf(Date.now()));
const isFullscreen = ref(false);
let clockTimer: number | undefined;

const isWeb = computed(() => tab.value === 'web');
const help = computed(() => (isWeb.value ? '' : t('liveScreen.aiHelp')));
const guardTitle = computed(() => t(isWeb.value ? 'liveScreen.tabWebGuard' : 'liveScreen.tabAiGuard'));

watch([tab, nodeName], () => (paused.value = false));
// Keep the tab in the URL so a refresh or a shared link reopens it.
watch(tab, (v) => {
    opened[v] = true;
    router.replace({ query: { ...route.query, tab: v } });
});

// The whole document goes fullscreen with this page fixed on top of it:
// dialogs, dropdowns and tooltips are appended to body and must stay visible.
const toggleFullscreen = async () => {
    try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await document.documentElement.requestFullscreen();
    } catch {
        /* fullscreen refused by the browser */
    }
};
const onFullscreenChange = () => {
    isFullscreen.value = document.fullscreenElement === document.documentElement;
};
const leaveFullscreen = () => {
    if (isFullscreen.value && document.fullscreenElement) document.exitFullscreen().catch(() => undefined);
};

onDeactivated(() => {
    guardOpen.value = false;
    leaveFullscreen();
});
onMounted(async () => {
    if (legacyTab) router.replace({ query: { ...route.query, tab: initial } });
    document.addEventListener('fullscreenchange', onFullscreenChange);
    clockTimer = window.setInterval(() => (clock.value = clockOf(Date.now())), 1000);
    try {
        const res = await searchClusterNodes({ page: 1, pageSize: 500 });
        onlineNodes.value = (res.data.items || []).filter((item) => item.status !== 'offline');
    } catch {
        onlineNodes.value = [];
    }
});
onBeforeUnmount(() => {
    leaveFullscreen();
    document.removeEventListener('fullscreenchange', onFullscreenChange);
    if (clockTimer) window.clearInterval(clockTimer);
});
</script>

<style lang="scss">
// Global: the dialogs are appended to body and need the same dark palette.
.ls-dark {
    --ls-bg: #030b18;
    --ls-line: rgba(56, 189, 248, 0.18);
    --ls-text: #e2e8f0;
    --ls-muted: #7c8ba1;
    // The page is always dark: Element Plus controls follow it in any theme.
    --el-color-primary: #22b8dc;
    --el-color-primary-light-3: #1a8fae;
    --el-color-primary-light-5: #156f8a;
    --el-color-primary-light-7: #10485f;
    --el-color-primary-light-8: #0d384d;
    --el-color-primary-light-9: #0a2a3d;
    --el-color-primary-dark-2: #67d8f0;
    --el-color-info-light-9: rgba(56, 189, 248, 0.08);
    --el-color-info-light-8: rgba(148, 163, 184, 0.3);
    --el-color-warning-light-9: rgba(251, 191, 36, 0.1);
    --el-color-warning-light-8: rgba(251, 191, 36, 0.3);
    --el-color-danger-light-9: rgba(251, 113, 133, 0.1);
    --el-color-danger-light-8: rgba(251, 113, 133, 0.3);
    --el-border: 1px solid rgba(56, 189, 248, 0.24);
    --el-bg-color: #0a1a30;
    --el-bg-color-overlay: #0c1e38;
    --el-fill-color-blank: #081629;
    --el-fill-color: #10294a;
    --el-fill-color-light: #0d213c;
    --el-fill-color-lighter: #0b1c34;
    --el-text-color-primary: #e2e8f0;
    --el-text-color-regular: #cbd5e1;
    --el-text-color-secondary: #8494ab;
    --el-text-color-placeholder: #5b6b82;
    --el-border-color: rgba(56, 189, 248, 0.24);
    --el-border-color-light: rgba(56, 189, 248, 0.18);
    --el-border-color-lighter: rgba(56, 189, 248, 0.14);
    --el-border-color-hover: rgba(56, 189, 248, 0.5);
    --el-disabled-bg-color: #0d213c;
    --el-disabled-border-color: rgba(56, 189, 248, 0.14);
    --el-mask-color: rgba(3, 11, 24, 0.6);
    --panel-main-bg-color-10: #0a1a30;
}
</style>

<style scoped lang="scss">
.ls {
    position: relative;
    display: flex;
    flex-direction: column;
    gap: 12px;
    height: max(820px, calc(100vh - 150px));
    padding: 14px 18px 18px;
    overflow: hidden;
    color: var(--ls-text);
    background: var(--ls-bg);
    border: 1px solid rgba(56, 189, 248, 0.16);
    border-radius: 14px;
    font-variant-numeric: tabular-nums;

    &.is-fs {
        position: fixed;
        inset: 0;
        // Below the Element Plus popups (2000+), above the panel layout.
        z-index: 1900;
        box-sizing: border-box;
        height: 100vh;
        overflow-y: auto;
        border: none;
        border-radius: 0;
    }
}

.ls-bg {
    position: absolute;
    inset: 0;
    pointer-events: none;
    background:
        radial-gradient(1200px 600px at 50% 55%, rgba(14, 116, 144, 0.22), transparent 70%),
        radial-gradient(600px 300px at 0% 0%, rgba(56, 189, 248, 0.1), transparent 70%),
        radial-gradient(600px 300px at 100% 100%, rgba(192, 132, 252, 0.08), transparent 70%),
        linear-gradient(rgba(56, 189, 248, 0.04) 1px, transparent 1px) 0 0 / 32px 32px,
        linear-gradient(90deg, rgba(56, 189, 248, 0.04) 1px, transparent 1px) 0 0 / 32px 32px;
}

.ls > *:not(.ls-bg) {
    position: relative;
    z-index: 1;
}

.ls-head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 28px;
    border-bottom: 1px solid var(--ls-line);

    &__right {
        display: flex;
        align-items: center;
        gap: 12px;
        margin-left: auto;
        padding-bottom: 10px;
    }
}

.ls-title {
    display: flex;
    align-items: center;
    gap: 10px;
    padding-bottom: 10px;
    font-size: 20px;
    font-weight: 700;
    letter-spacing: 2px;

    &__mark {
        width: 4px;
        height: 20px;
        border-radius: 2px;
        background: linear-gradient(180deg, #22d3ee, #6366f1);
        box-shadow: 0 0 12px rgba(34, 211, 238, 0.8);
    }

    &__text {
        background: linear-gradient(90deg, #e0f2fe, #67e8f9 60%, #a5b4fc);
        -webkit-background-clip: text;
        background-clip: text;
        color: transparent;
    }
}

// Underline tabs sitting on the header line, part of the screen itself.
.ls-tabs {
    display: flex;
    align-items: center;
    align-self: flex-end;
    gap: 22px;
}

.ls-tab {
    margin-bottom: -1px;
    padding: 6px 2px 12px;
    font-size: 14px;
    color: var(--ls-muted);
    cursor: pointer;
    background: none;
    border: none;
    border-bottom: 2px solid transparent;
    transition: color 0.2s;

    &:hover,
    &:focus-visible {
        color: #cbe7ff;
        outline: none;
    }

    &.is-active {
        font-weight: 600;
        color: #e0f7ff;
        border-bottom-color: #22d3ee;
        text-shadow: 0 0 14px rgba(34, 211, 238, 0.7);
    }
}

.ls-node {
    width: 150px;
}

.ls-live {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 3px 10px;
    font-size: 12px;
    font-weight: 600;
    color: #4ade80;
    cursor: pointer;
    background: rgba(74, 222, 128, 0.08);
    border: 1px solid rgba(74, 222, 128, 0.35);
    border-radius: 999px;

    i {
        width: 7px;
        height: 7px;
        border-radius: 50%;
        background: currentColor;
        box-shadow: 0 0 8px currentColor;
        animation: ls-blink 1.4s ease-in-out infinite;
    }

    &.is-off {
        color: #94a3b8;
        background: rgba(148, 163, 184, 0.08);
        border-color: rgba(148, 163, 184, 0.3);

        i {
            animation: none;
            box-shadow: none;
        }
    }
}

.ls-clock {
    font-size: 15px;
    font-weight: 600;
    color: #bae6fd;
    letter-spacing: 1px;
}

.ls-btn {
    display: inline-flex;
    align-items: center;
    padding: 5px;
    font-size: 15px;
    color: #bae6fd;
    cursor: pointer;
    background: rgba(14, 116, 144, 0.18);
    border: 1px solid rgba(56, 189, 248, 0.35);
    border-radius: 6px;
    transition: all 0.2s;

    &:hover {
        color: #fff;
        background: rgba(14, 165, 233, 0.35);
    }
}

@keyframes ls-blink {
    0%,
    100% {
        opacity: 1;
    }
    50% {
        opacity: 0.35;
    }
}

@media (max-width: 1100px) {
    .ls {
        height: auto;
    }
}
</style>
