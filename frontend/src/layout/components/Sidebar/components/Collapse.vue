<template>
    <div>
        <el-popover
            v-model:visible="popoverVisible"
            placement="right-end"
            :show-arrow="false"
            :offset="0"
            :width="200"
            trigger="click"
            @before-enter="showPopover"
            popper-class="custom-popover-dropdown"
        >
            <template #reference>
                <div class="el-dropdown-link" v-if="!menuStore.isCollapse">
                    <el-badge is-dot :value="taskCount" :show-zero="false" :offset="[5, 5]">
                        <el-button link>
                            <SvgIcon class="icon" iconName="p-pcm" />
                            <span class="ellipsis-text">{{ loadCurrentName() }}</span>
                        </el-button>
                    </el-badge>
                </div>
                <div v-else class="el-dropdown-link">
                    <el-badge is-dot :value="taskCount" :show-zero="false" :offset="[-5, 5]">
                        <SvgIcon class="icon" iconName="p-pcm" />
                    </el-badge>
                </div>
            </template>
            <div class="dropdown-menu" v-loading="loading || switchingNode">
                <div class="dropdown-item" @click="openTask">
                    <SvgIcon class="icon" iconName="p-renwuzhongxin1" />
                    {{ $t('menu.msgCenter') }}
                    <el-tag class="msg-tag" v-if="taskCount !== 0" size="small" round>{{ taskCount }}</el-tag>
                </div>
                <el-divider v-if="showNodes()" class="divider" />
                <div class="dropdown-item" @click="openNodeDashboard" v-if="showClusterOverview">
                    <SvgIcon class="icon" iconName="p-gailan1" />
                    {{ isXpackOrEE ? $t('xpack.node.multiOverview') : $t('menu.clusterOverview') }}
                </div>
                <el-divider v-if="showClusterOverview" class="divider" />

                <div v-if="showNodes()">
                    <div v-if="nodeOptions.length > defaultNodeLimit" class="node-search" @click.stop>
                        <el-input
                            ref="nodeSearchRef"
                            v-model="nodeKeyword"
                            size="small"
                            clearable
                            :placeholder="$t('xpack.node.searchNodePlaceholder')"
                            @keydown.enter="pickFirstNode"
                        />
                    </div>
                    <el-scrollbar max-height="288px" :noresize="true">
                        <div
                            class="dropdown-item"
                            :class="{ 'is-current': isCurrentNode(item) }"
                            @click="changeNode(item.name)"
                            :disabled="item.source === 'cluster' ? false : item.status !== 'Healthy'"
                            v-for="item in visibleNodeOptions"
                            :key="item.name"
                            :title="item.addr"
                        >
                            <span class="node-dot" :class="nodeDotClass(item)" />
                            <span class="node-name">{{ displayNodeName(item) }}</span>
                            <el-icon v-if="isCurrentNode(item)" class="icon-current"><Check /></el-icon>
                            <el-tooltip
                                v-if="item.status !== 'Healthy' || !item.isBound"
                                :content="item.isBound ? $t('xpack.node.nodeUnhealthy') : $t('xpack.node.nodeUnbind')"
                                placement="right"
                            >
                                <el-icon class="icon-status" type="danger">
                                    <Warning />
                                </el-icon>
                            </el-tooltip>
                        </div>
                        <div v-if="!visibleNodeOptions.length" class="node-empty">
                            {{ $t('commons.msg.noneData') }}
                        </div>
                    </el-scrollbar>
                    <div v-if="showMoreNodes" class="dropdown-item more-node-button" @click.stop="openNodeDrawer">
                        <span class="more-node-label">{{ $t('tabs.more') }}</span>
                        <span class="more-node-count">+{{ hiddenNodeCount }}</span>
                        <el-icon class="more-node-arrow">
                            <ArrowRight />
                        </el-icon>
                    </div>
                </div>
            </div>
        </el-popover>
        <NodeDrawer
            v-model="nodeDrawerVisible"
            :nodes="nodeOptions"
            :master-alias="globalStore.getMasterAlias()"
            @change="changeNode"
            @favorite-change="handleFavoriteChange"
        />
        <UserInfo ref="userInfoRef" :currentUser="currentUser" @search="loadCurrentUser()" />
    </div>
</template>

<script setup lang="ts">
import { MenuStore } from '@/store';
import { countExecutingTask } from '@/api/modules/log';
import { MsgError, MsgSuccess } from '@/utils/message';
import i18n from '@/lang';
import { getAgentSettingInfo } from '@/api/modules/setting';
import { computed, nextTick, onMounted, ref } from 'vue';
import { Check } from '@element-plus/icons-vue';
import bus from '@/global/bus';
import { logOutApi } from '@/api/modules/auth';
import { submitSAML2Navigation } from '@/utils/saml2';
import router from '@/routers';
import { loadProductProFromDB } from '@/utils/xpack';
import { routerToNameWithQuery } from '@/utils/router';
import { changeToLocal, listNodes, setDefaultNodeInfo } from '@/utils/node';
import { listClusterNodeOptions, testClusterNode } from '@/api/modules/cluster';
import { Login } from '@/api/interface/auth';
import { syncAuthInfo } from '@/utils/rbac';
import UserInfo from './user-info/index.vue';
import NodeDrawer from './node-drawer/index.vue';
import { useGlobalStore } from '@/composables/useGlobalStore';

const currentUser = ref<Login.AuthInfo>();
const { globalStore, currentNode, currentNodeAddr, defaultNetwork, entrance, isAdmin, isEnterprise, isXpackOrEE } =
    useGlobalStore();
const menuStore = MenuStore();
const nodes = ref([]);
const nodeOptions = ref([]);
const loading = ref();
const switchingNode = ref(false);
const popoverVisible = ref(false);
const nodeDrawerVisible = ref(false);
const userInfoRef = ref();
const props = defineProps({
    version: String,
});

const defaultNodeLimit = 8;

const emit = defineEmits(['openTask', 'nodeSwitching', 'userChange']);
bus.on('refreshTask', () => {
    checkTask();
});

const loadCurrentName = () => {
    if (currentNode.value) {
        if (currentNode.value === 'local') {
            return globalStore.getMasterAlias();
        }
        return currentNode.value;
    }
    return globalStore.getMasterAlias();
};

const nodeKeyword = ref('');
const nodeSearchRef = ref();
const isCurrentNode = (item) => (currentNode.value || 'local') === item.name;
const nodeDotClass = (item) => {
    if (item.status === 'Healthy') return 'is-healthy';
    if (item.status === 'Unhealthy' || !item.isBound) return 'is-unhealthy';
    return 'is-unknown';
};
// Master first, then the current node, then the rest in list order, so the
// node you are on is always visible even with dozens of nodes.
const matchedNodeOptions = computed(() => {
    const kw = nodeKeyword.value.trim().toLowerCase();
    const list = nodeOptions.value.filter((item) => {
        if (!kw) return true;
        return [displayNodeName(item), item.addr, item.groupBelong].some((v) =>
            String(v || '')
                .toLowerCase()
                .includes(kw),
        );
    });
    const rank = (item) => (item.name === 'local' ? 0 : isCurrentNode(item) ? 1 : 2);
    return [...list].sort((a, b) => rank(a) - rank(b));
});
// While searching, show every match in the scroll area instead of the
// first 8 only.
const visibleNodeOptions = computed(() => {
    if (nodeKeyword.value.trim()) return matchedNodeOptions.value;
    return matchedNodeOptions.value.slice(0, defaultNodeLimit);
});
const hiddenNodeCount = computed(() => matchedNodeOptions.value.length - visibleNodeOptions.value.length);
const showMoreNodes = computed(() => {
    return nodeOptions.value.length > defaultNodeLimit;
});
const pickFirstNode = () => {
    const first = visibleNodeOptions.value[0];
    if (first) {
        popoverVisible.value = false;
        changeNode(first.name);
    }
};

const showPopover = async () => {
    nodeKeyword.value = '';
    await loadNodes();
    nextTick(() => nodeSearchRef.value?.focus?.());
};

const displayNodeName = (item) => {
    return item.name === 'local' ? globalStore.getMasterAlias() : item.name;
};

const openNodeDrawer = () => {
    nodeDrawerVisible.value = true;
    popoverVisible.value = false;
};

const handleFavoriteChange = async () => {
    await loadNodes();
};

const loadNodes = async () => {
    loading.value = true;
    nodes.value = [];
    if (isXpackOrEE.value) {
        await listNodes('all')
            .then((res) => {
                nodes.value = res || [];
                if (nodes.value.length === 0) {
                    setDefaultNodeInfo();
                }
                nodeOptions.value = nodes.value || [];
                loading.value = false;
            })
            .catch(() => {
                setDefaultNodeInfo();
                loading.value = false;
            });
        return;
    }
    // No commercial multi-node: the switcher lists the master panel plus
    // the panel nodes registered under Cluster (URL + API Key). These are
    // panel nodes, not SSH-installed nodes.
    try {
        const res = await listClusterNodeOptions();
        const clusterNodes = (res.data || []).map((item) => ({ ...item, source: 'cluster' }));
        nodeOptions.value = [
            {
                id: 0,
                name: 'local',
                addr: '127.0.0.1',
                status: 'Healthy',
                isBound: true,
                version: props.version,
                source: 'local',
            },
            ...clusterNodes,
        ];
        nodes.value = nodeOptions.value;
        if (currentNode.value !== 'local' && !nodeOptions.value.some((item) => item.name === currentNode.value)) {
            // The node this browser was switched to no longer exists.
            changeToLocal();
        }
    } catch {
        setDefaultNodeInfo();
    } finally {
        loading.value = false;
    }
};
const changeNode = async (command: string) => {
    if (currentNode.value === command || switchingNode.value) {
        return;
    }
    switchingNode.value = true;
    emit('nodeSwitching', true);
    try {
        for (const item of nodes.value) {
            if (item.name == command) {
                if (item.source === 'cluster') {
                    await changeToClusterNode(item);
                    return;
                }
                if (command == 'local') {
                    if (isEnterprise.value) {
                        await loadCurrentUser('local');
                    }
                    await loadGlobalSetting('local');
                    if (!isEnterprise.value && !item.isXpack) {
                        globalStore.isProductPro = false;
                        globalStore.productProExpires = 0;
                    }
                    currentNode.value = 'local';
                    currentNodeAddr.value = item.addr;
                    localStorage.removeItem('dashboardCache');
                    localStorage.removeItem('upgradeChecked');
                    loadProductProFromDB();
                    routerToNameWithQuery('home', { t: Date.now() });
                    return;
                }
                if (!item.isBound) {
                    MsgError(i18n.global.t('xpack.node.nodeUnbindHelper'));
                    return;
                }
                if (item.status !== 'Healthy') {
                    MsgError(i18n.global.t('xpack.node.nodeUnhealthyHelper'));
                    return;
                }
                if (props.version != item.version) {
                    MsgError(i18n.global.t('setting.versionNotSame'));
                    return;
                }
                await loadGlobalSetting(command);
                localStorage.removeItem('dashboardCache');
                localStorage.removeItem('upgradeChecked');
                if (!isEnterprise.value && !item.isXpack) {
                    globalStore.isProductPro = false;
                    globalStore.productProExpires = 0;
                }
                currentNode.value = command;
                currentNodeAddr.value = item.addr;
                if (isEnterprise.value) {
                    await loadCurrentUser(command);
                }
                loadProductProFromDB();
                routerToNameWithQuery('home', { t: Date.now() });
                return;
            }
        }
    } finally {
        switchingNode.value = false;
        emit('nodeSwitching', false);
    }
};

const loadGlobalSetting = async (currentNode?: string, skipAuthRedirect = false) => {
    await getAgentSettingInfo(currentNode, skipAuthRedirect ? { skipAuthRedirect: true } : undefined).then((res) => {
        defaultNetwork.value = res.data.defaultNetwork;
    });
};

const changeToClusterNode = async (item) => {
    // The stored remote API key is equivalent to super admin on the target
    // panel, so only master admins may switch the whole site to a node.
    if (!isAdmin.value) {
        MsgError(i18n.global.t('cluster.switchAdminOnly'));
        return;
    }
    if (item.status !== 'Healthy') {
        // An unchecked node may simply never have been probed: test it live
        // before switching instead of refusing outright.
        try {
            const res = await testClusterNode(item.id);
            if (res?.data?.status !== 'online') {
                MsgError(res?.data?.lastError || i18n.global.t('cluster.switchTestFailed'));
                return;
            }
            item.status = 'Healthy';
        } catch {
            MsgError(i18n.global.t('cluster.switchTestFailed'));
            return;
        }
    }
    // The remote default network is a pre-switch probe, not best-effort:
    // if the remote panel rejects the API auth here, the switch must stop
    // with the remote's own error message (e.g. API interface disabled)
    // instead of switching and then bouncing to the login page. The probe
    // runs with skipAuthRedirect so a remote 401/403 can never redirect
    // the master UI to login.
    try {
        await loadGlobalSetting(item.name, true);
    } catch (e: any) {
        MsgError(e?.response?.data?.message || e?.message || i18n.global.t('cluster.switchTestFailed'));
        return;
    }
    localStorage.removeItem('dashboardCache');
    localStorage.removeItem('upgradeChecked');
    currentNode.value = item.name;
    currentNodeAddr.value = item.addr;
    loadProductProFromDB();
    routerToNameWithQuery('home', { t: Date.now() });
};

const showClusterOverview = computed(() => {
    return isXpackOrEE.value || nodeOptions.value.length > 1;
});

const showNodes = () => {
    if (isXpackOrEE.value) {
        return nodes.value.length > 0;
    }
    // Cluster mode: only show the switcher when at least one panel node is
    // registered (the list always contains the local master entry).
    return nodeOptions.value.length > 1;
};

const taskCount = ref(0);
const checkTask = async () => {
    try {
        const res = await countExecutingTask();
        taskCount.value = res.data;
    } catch (error) {}
};

const openTask = () => {
    emit('openTask');
};

const openNodeDashboard = () => {
    if (isXpackOrEE.value) {
        routerToNameWithQuery('NodeDashboard', { uncached: 'true' });
        return;
    }
    routerToNameWithQuery('ClusterOverview', { uncached: 'true' });
};

const logout = () => {
    popoverVisible.value = false;
    ElMessageBox.confirm(i18n.global.t('commons.msg.sureLogOut'), i18n.global.t('commons.msg.infoTitle'), {
        confirmButtonText: i18n.global.t('commons.button.confirm'),
        cancelButtonText: i18n.global.t('commons.button.cancel'),
        type: 'warning',
    })
        .then(async () => {
            const res = await logOutApi();
            globalStore.setLogStatus(false);
            globalStore.clearAuthInfo();
            if (res.data?.saml2Navigation) {
                try {
                    submitSAML2Navigation(res.data.saml2Navigation);
                    return;
                } catch {}
            }
            router.push({ name: 'entrance', params: { code: entrance.value } });
            MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        })
        .catch(() => {});
};

const loadCurrentUser = async (currentNode?: string) => {
    const authInfo = await syncAuthInfo(currentNode);
    if (authInfo) {
        currentUser.value = authInfo;
        emit('userChange', authInfo);
    }
};
const changeUserInfo = () => {
    popoverVisible.value = false;
    loadCurrentUser();
    userInfoRef.value?.openDrawer();
};

defineExpose({ openUserInfo: changeUserInfo, logout });

onMounted(() => {
    loadNodes();
    checkTask();
    loadCurrentUser();
});
</script>

<style scoped lang="scss">
@use '../index';

.el-dropdown-link {
    display: flex;
    align-items: center;
    box-sizing: border-box;
    border-top: 1px solid var(--panel-footer-border);
    height: 48px;
    .icon {
        margin-left: 25px;
        font-size: 8px;
        margin-right: 7px;
        color: var(--panel-main-bg-color-1);
    }
    &:hover {
        .icon {
            color: var(--el-color-primary);
        }
        .el-button {
            color: var(--el-color-primary);
        }
    }
}
.custom-popover-dropdown {
    padding: 0 !important;
    border: 1px solid #e4e7ed !important;
    box-shadow: 0 2px 8px 0 rgba(0, 0, 0, 0.1) !important;
    background-color: var(--el-menu-item-bg-color);
    .divider {
        display: block;
        height: 1px;
        width: 91%;
        margin: 3px 8px;
        border-top: 1px var(--el-border-color) var(--el-border-style);
    }
}

.dropdown-menu {
    min-width: 120px;
}

.dropdown-item {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 5px 8px;
    cursor: pointer;
    line-height: 26px;
    transition: background 0.3s;
    .icon {
        font-size: 8px;
    }
    .icon-status {
        font-size: 16px;
    }
    .msg-tag {
        margin-top: 3px;
        float: right;
        background-color: transparent;
        color: var(--panel-main-bg-color-1);
    }
    &:hover {
        color: var(--el-color-primary);
        .icon {
            color: var(--el-color-primary);
        }
        .msg-tag {
            color: var(--el-color-primary);
        }
    }
}
.node-search {
    padding: 4px 8px;
}
.node-empty {
    padding: 8px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
    text-align: center;
}
.node-dot {
    flex-shrink: 0;
    width: 7px;
    height: 7px;
    margin-left: 2px;
    border-radius: 50%;
    &.is-healthy {
        background: var(--el-color-success);
    }
    &.is-unhealthy {
        background: var(--el-color-danger);
    }
    &.is-unknown {
        background: var(--el-color-info);
    }
}
.dropdown-item.is-current {
    color: var(--el-color-primary);
    font-weight: 500;
}
.icon-current {
    flex-shrink: 0;
    font-size: 14px;
    color: var(--el-color-primary);
}
.node-name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
.more-node-button {
    margin: 4px 8px 0;
    padding: 5px 8px 5px 26px;
    border-radius: 4px;
    color: var(--el-color-primary);
    font-size: 12px;
    line-height: 24px;
}
.more-node-label {
    flex: 1;
    min-width: 0;
}
.more-node-count {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 24px;
    height: 18px;
    padding: 0 7px;
    border-radius: 9px;
    color: var(--el-color-primary);
    line-height: 18px;
    font-size: 12px;
    font-weight: 500;
}
.more-node-arrow {
    margin-left: 2px;
    font-size: 12px;
}
.ellipsis-text {
    display: inline-block;
    max-width: 120px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}
</style>
