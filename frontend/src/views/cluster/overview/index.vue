<template>
    <div>
        <LayoutContent :title="$t('menu.clusterOverview')" v-loading="loading">
            <template #rightToolBar>
                <TableRefresh @search="loadAll()" />
            </template>
            <template #main>
                <el-row :gutter="12">
                    <!-- Left: node list, demo /xpack/node/dashboard style -->
                    <el-col :span="6">
                        <el-card shadow="never" class="node-list-card">
                            <template #header>
                                <div class="node-list-header">
                                    <el-select
                                        v-model="groupFilter"
                                        class="p-w-150"
                                        :placeholder="$t('cluster.group')"
                                        clearable
                                        @change="loadAll"
                                    >
                                        <el-option
                                            v-for="item in groups"
                                            :key="item.id"
                                            :label="item.name"
                                            :value="item.id"
                                        />
                                    </el-select>
                                    <el-tooltip :content="$t('commons.table.manageGroup')" placement="top">
                                        <el-button :icon="FolderAdd" circle @click="openGroupManage" />
                                    </el-tooltip>
                                    <el-tooltip :content="$t('menu.clusterNodes')" placement="top">
                                        <el-button :icon="Setting" circle @click="goNodeManage" />
                                    </el-tooltip>
                                </div>
                                <el-button
                                    class="upgrade-all-btn mt-2"
                                    size="small"
                                    type="primary"
                                    plain
                                    :disabled="!upgradeableNodes.length || upgradingAll"
                                    @click="onUpgradeAll"
                                >
                                    {{ $t('cluster.upgradeAll') }}
                                    <span v-if="upgradeableNodes.length">({{ upgradeableNodes.length }})</span>
                                </el-button>
                                <el-input
                                    v-model="searchKeyword"
                                    :placeholder="$t('cluster.searchNodePlaceholder')"
                                    clearable
                                    class="mt-2"
                                />
                                <div class="node-filter-row mt-2">
                                    <el-radio-group v-model="statusFilter" size="small">
                                        <el-radio-button value="all">
                                            {{ $t('commons.table.all') }} {{ statusCounts.all }}
                                        </el-radio-button>
                                        <el-radio-button value="online">
                                            {{ $t('cluster.online') }} {{ statusCounts.online }}
                                        </el-radio-button>
                                        <el-radio-button value="abnormal">
                                            {{ $t('cluster.abnormal') }} {{ statusCounts.abnormal }}
                                        </el-radio-button>
                                    </el-radio-group>
                                    <el-select v-model="sortBy" size="small" class="node-sort-select">
                                        <el-option :label="$t('cluster.sortDefault')" value="default" />
                                        <el-option :label="$t('cluster.sortName')" value="name" />
                                        <el-option :label="$t('cluster.sortCpu')" value="cpu" />
                                        <el-option :label="$t('cluster.sortMem')" value="mem" />
                                        <el-option :label="$t('cluster.sortDisk')" value="disk" />
                                    </el-select>
                                </div>
                            </template>
                            <!-- Compact rows in their own scroll area: with dozens of
                            nodes the old full cards (3 bars + 3 buttons each)
                            stretched the page to thousands of pixels. -->
                            <el-scrollbar class="node-list-scroll" ref="nodeScrollRef">
                                <div
                                    v-for="node in filteredNodes"
                                    :key="node.key"
                                    :data-key="node.key"
                                    class="node-row"
                                    :class="{ 'node-row-selected': selectedKey === node.key }"
                                    @click="selectNode(node)"
                                >
                                    <div class="node-row-title">
                                        <span class="status-dot" :class="'status-dot-' + statusTagType(node.status)" />
                                        <span class="node-row-name" :title="node.displayName">
                                            {{ node.displayName }}
                                        </span>
                                        <el-tooltip v-if="node.fetchError" :content="node.fetchError" placement="top">
                                            <el-icon class="node-row-warn"><Warning /></el-icon>
                                        </el-tooltip>
                                        <el-tag
                                            v-if="upgradeStates[node.key]"
                                            size="small"
                                            type="warning"
                                            class="node-row-tag"
                                        >
                                            {{ upgradeStageText(upgradeStates[node.key]) }}
                                        </el-tag>
                                        <el-tag
                                            v-else-if="canUpgrade(node)"
                                            size="small"
                                            type="primary"
                                            class="node-row-tag"
                                        >
                                            {{ $t('cluster.upgradeAvailable') }}
                                        </el-tag>
                                    </div>
                                    <div class="node-row-metrics">
                                        <div
                                            v-for="m in rowMetrics(node)"
                                            :key="m.label"
                                            class="mini-metric"
                                            :title="m.title"
                                        >
                                            <span class="mini-metric-label">{{ m.label }}</span>
                                            <div class="mini-bar">
                                                <div
                                                    class="mini-bar-fill"
                                                    :class="metricLevel(m.value)"
                                                    :style="{ width: Math.min(100, m.value) + '%' }"
                                                />
                                            </div>
                                            <span class="mini-metric-value">{{ m.text }}</span>
                                        </div>
                                    </div>
                                </div>
                                <el-empty
                                    v-if="!filteredNodes.length"
                                    :image-size="60"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-scrollbar>
                        </el-card>
                    </el-col>

                    <!-- Right: summary cards of the selected node -->
                    <el-col :span="18">
                        <div v-if="selectedNode">
                            <!-- Selected node header: the details and actions that
                            used to be repeated inside every node card. -->
                            <el-card shadow="never" class="mb-4 node-detail">
                                <div class="node-detail-head">
                                    <div class="node-detail-title">
                                        <span class="node-detail-name">{{ selectedNode.displayName }}</span>
                                        <el-tag :type="statusTagType(selectedNode.status)" size="small">
                                            {{ statusLabel(selectedNode.status) }}
                                        </el-tag>
                                        <span class="node-detail-addr">{{ selectedNode.addr }}</span>
                                    </div>
                                    <div class="node-detail-actions">
                                        <el-button size="small" @click="openTerminal(selectedNode)">
                                            {{ $t('cluster.openTerminal') }}
                                        </el-button>
                                        <el-button size="small" @click="openNodeLog(selectedNode)">
                                            {{ $t('cluster.openLogs') }}
                                        </el-button>
                                        <el-tooltip :content="$t('cluster.restartUnsupported')" placement="top">
                                            <el-button size="small" disabled>
                                                {{ $t('commons.button.restart') }}
                                            </el-button>
                                        </el-tooltip>
                                    </div>
                                </div>
                                <div class="node-detail-version">
                                    <span>{{ $t('cluster.panelVersion') }}: {{ selectedNode.version || '—' }}</span>
                                    <el-tag v-if="upgradeStates[selectedNode.key]" size="small" type="warning">
                                        {{ upgradeStageText(upgradeStates[selectedNode.key]) }}
                                    </el-tag>
                                    <el-button
                                        v-else-if="canUpgrade(selectedNode)"
                                        size="small"
                                        type="primary"
                                        link
                                        @click="onUpgradeNode(selectedNode)"
                                    >
                                        {{ $t('cluster.upgradeTo', [latestVersion]) }}
                                    </el-button>
                                    <el-text v-else-if="isLatest(selectedNode)" size="small" type="success">
                                        {{ $t('cluster.latestVersion') }}
                                    </el-text>
                                </div>
                                <el-alert
                                    v-if="selectedNode.fetchError"
                                    class="mt-2"
                                    type="error"
                                    :closable="false"
                                    :title="`${$t('cluster.fetchError')}: ${selectedNode.fetchError}`"
                                />
                                <div class="node-detail-metrics">
                                    <div>
                                        <span>
                                            {{ $t('cluster.cpu') }} {{ selectedNode.cpuUsedPercent.toFixed(1) }}% /
                                            {{ selectedNode.cpuTotal || '—' }}{{ $t('cluster.cores') }}
                                        </span>
                                        <el-progress
                                            :percentage="Math.min(100, selectedNode.cpuUsedPercent)"
                                            :show-text="false"
                                            :stroke-width="8"
                                        />
                                    </div>
                                    <div>
                                        <span>
                                            {{ $t('cluster.memory') }} {{ selectedNode.memUsedPercent.toFixed(1) }}% /
                                            {{ formatMem(selectedNode.memTotal) }}
                                        </span>
                                        <el-progress
                                            :percentage="Math.min(100, selectedNode.memUsedPercent)"
                                            :show-text="false"
                                            :stroke-width="8"
                                        />
                                    </div>
                                    <div>
                                        <span>
                                            {{ $t('cluster.disk') }}
                                            {{
                                                selectedNode.diskTotal
                                                    ? selectedNode.diskUsedPercent.toFixed(1) + '%'
                                                    : '—'
                                            }}
                                            / {{ formatBytes(selectedNode.diskTotal) }}
                                        </span>
                                        <el-progress
                                            :percentage="Math.min(100, selectedNode.diskUsedPercent)"
                                            :status="selectedNode.diskUsedPercent >= 90 ? 'exception' : undefined"
                                            :show-text="false"
                                            :stroke-width="8"
                                        />
                                    </div>
                                </div>
                            </el-card>

                            <!-- Three equal-height stat cards: every card has the same
                            title / number / note structure, and the note line is
                            always rendered (empty or not) so a hint under one
                            number can never make that card taller than the rest. -->
                            <div class="stat-cards mb-4">
                                <el-card v-for="stat in statCards" :key="stat.key" shadow="hover" class="stat-card">
                                    <div class="stat-title">{{ stat.title }}</div>
                                    <div class="stat-value">{{ stat.value }}</div>
                                    <div class="stat-note" :class="{ 'stat-note-warn': stat.warn }">
                                        {{ stat.note || '\u00a0' }}
                                    </div>
                                </el-card>
                            </div>

                            <el-card shadow="never" class="mb-4">
                                <template #header>{{ $t('menu.app') }}</template>
                                <el-table :data="apps" style="width: 100%" v-loading="appsLoading">
                                    <el-table-column :label="$t('commons.table.name')" prop="name" min-width="160px" />
                                    <el-table-column :label="$t('commons.table.status')" prop="status" width="120px" />
                                    <el-table-column :label="$t('app.version')" prop="version" width="120px" />
                                    <el-table-column :label="$t('commons.table.operate')" width="120px" align="center">
                                        <template #default="{ row }">
                                            <el-button link type="primary" @click="openAppLog(row)">
                                                {{ $t('commons.button.log') }}
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <el-empty
                                    v-if="!apps.length && !appsLoading"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-card>

                            <el-card shadow="never" class="mb-4">
                                <template #header>{{ $t('menu.website') }}</template>
                                <el-table :data="websites" style="width: 100%" v-loading="websitesLoading">
                                    <el-table-column
                                        :label="$t('commons.table.name')"
                                        prop="primaryDomain"
                                        min-width="180px"
                                    />
                                    <el-table-column :label="$t('cluster.websiteType')" prop="type" width="110px" />
                                    <el-table-column :label="$t('commons.table.status')" prop="status" width="110px" />
                                    <el-table-column :label="$t('website.expireDate')" width="130px">
                                        <template #default="{ row }">
                                            {{ row.expireDate || '—' }}
                                        </template>
                                    </el-table-column>
                                    <el-table-column :label="$t('commons.table.operate')" width="120px" align="center">
                                        <template #default="{ row }">
                                            <el-button link type="primary" @click="openWebsiteBackup(row)">
                                                {{ $t('database.backupList') }}
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <el-empty
                                    v-if="!websites.length && !websitesLoading"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-card>

                            <el-card shadow="never" class="mb-4">
                                <template #header>{{ $t('menu.ssl') }}</template>
                                <el-table :data="certs" style="width: 100%" v-loading="certsLoading">
                                    <el-table-column
                                        :label="$t('commons.table.name')"
                                        prop="primaryDomain"
                                        min-width="180px"
                                    />
                                    <el-table-column :label="$t('cluster.sslProvider')" prop="provider" width="130px" />
                                    <el-table-column :label="$t('website.expireDate')" width="150px">
                                        <template #default="{ row }">
                                            {{ row.expireDate || '—' }}
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <el-empty
                                    v-if="!certs.length && !certsLoading"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-card>

                            <el-card shadow="never" class="mb-4">
                                <template #header>
                                    <div class="card-header-with-select">
                                        <span>{{ $t('menu.database') }}</span>
                                        <el-select v-model="dbType" class="p-w-150" @change="loadDatabases">
                                            <el-option label="MySQL" value="mysql" />
                                            <el-option label="PostgreSQL" value="postgresql" />
                                        </el-select>
                                        <el-select
                                            v-model="dbInstance"
                                            class="p-w-200"
                                            :disabled="!dbOptions.length"
                                            :placeholder="$t('cluster.dbNoInstance')"
                                            @change="loadDatabases"
                                        >
                                            <el-option
                                                v-for="item in dbOptions"
                                                :key="item.database"
                                                :label="item.database"
                                                :value="item.database"
                                            />
                                        </el-select>
                                    </div>
                                </template>
                                <el-table :data="databases" style="width: 100%" v-loading="databasesLoading">
                                    <el-table-column :label="$t('commons.table.name')" prop="name" min-width="160px" />
                                    <el-table-column
                                        :label="$t('cluster.dbUsername')"
                                        prop="username"
                                        min-width="140px"
                                    />
                                    <el-table-column :label="$t('commons.table.description')" min-width="160px">
                                        <template #default="{ row }">
                                            {{ row.description || row.format || '—' }}
                                        </template>
                                    </el-table-column>
                                    <el-table-column :label="$t('commons.table.operate')" width="120px" align="center">
                                        <template #default="{ row }">
                                            <el-button link type="primary" @click="openDbBackup(row)">
                                                {{ $t('database.backupList') }}
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <el-empty
                                    v-if="!databases.length && !databasesLoading"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-card>

                            <el-card shadow="never">
                                <template #header>{{ $t('menu.cronjob') }}</template>
                                <el-table :data="cronjobs" style="width: 100%" v-loading="cronjobsLoading">
                                    <el-table-column :label="$t('commons.table.name')" prop="name" min-width="180px" />
                                    <el-table-column :label="$t('commons.table.status')" prop="status" width="120px" />
                                    <el-table-column :label="$t('cluster.cronSpec')" prop="spec" min-width="140px" />
                                    <el-table-column :label="$t('commons.table.operate')" width="120px" align="center">
                                        <template #default="{ row }">
                                            <el-button link type="primary" @click="runCronjob(row)">
                                                {{ $t('cluster.runOnce') }}
                                            </el-button>
                                        </template>
                                    </el-table-column>
                                </el-table>
                                <el-empty
                                    v-if="!cronjobs.length && !cronjobsLoading"
                                    :description="$t('commons.msg.noneData')"
                                />
                            </el-card>
                        </div>
                        <el-empty v-else :description="$t('commons.msg.noneData')" />
                    </el-col>
                </el-row>
            </template>
        </LayoutContent>

        <!-- Terminal drawer: same page, no jump to the remote panel URL -->
        <DrawerPro
            v-model="terminalVisible"
            :header="terminalTitle"
            :resource="terminalNodeName"
            size="70%"
            @close="terminalVisible = false"
        >
            <template #extra>
                <el-button @click="terminalVisible = false">{{ $t('commons.button.back') }}</el-button>
            </template>
            <template #content>
                <div v-if="terminalNodeOffline" class="drawer-note">
                    <el-alert type="warning" :closable="false" :title="$t('cluster.terminalNodeOffline')" />
                </div>
                <div v-if="terminalExpired" class="drawer-note">
                    <el-alert type="error" :closable="false" :title="$t('cluster.terminalDisconnected')">
                        <template #default>
                            <el-button type="primary" size="small" @click="reconnectTerminal">
                                {{ $t('cluster.terminalReconnect') }}
                            </el-button>
                            <span class="ml-2">{{ $t('cluster.terminalReconnectHelper') }}</span>
                        </template>
                    </el-alert>
                </div>
                <div class="terminal-drawer-body">
                    <Terminal ref="terminalRef" @session="terminalExpired = false" @expired="terminalExpired = true" />
                </div>
            </template>
        </DrawerPro>

        <!-- Node (system) log drawer -->
        <DrawerPro
            v-model="nodeLogVisible"
            :header="nodeLogTitle"
            :resource="nodeLogNodeName"
            size="70%"
            @close="nodeLogVisible = false"
        >
            <template #content>
                <el-form :inline="true" class="mb-4">
                    <el-form-item :label="$t('cluster.logService')">
                        <el-select v-model="logService" class="p-w-200" clearable @change="loadNodeLogs">
                            <el-option v-for="item in logServices" :key="item" :label="item" :value="item" />
                        </el-select>
                    </el-form-item>
                    <el-form-item :label="$t('commons.table.date')">
                        <el-date-picker v-model="logDate" type="date" @change="loadNodeLogs" />
                    </el-form-item>
                </el-form>
                <div class="log-black" v-loading="nodeLogLoading">
                    <div v-for="(item, idx) in nodeLogs" :key="idx" class="log-line">
                        {{ item.time }} {{ item.service }} {{ item.message }}
                    </div>
                    <div v-if="!nodeLogs.length && !nodeLogLoading">{{ $t('commons.msg.noneData') }}</div>
                </div>
            </template>
        </DrawerPro>

        <!-- Container / app log drawer -->
        <DrawerPro
            v-model="containerLogVisible"
            :header="containerLogTitle"
            :resource="containerLogName"
            size="70%"
            @close="containerLogVisible = false"
        >
            <template #content>
                <ContainerLog
                    :container="containerLogName"
                    :compose="containerLogCompose"
                    :node="containerLogNode"
                    :highlightDiff="420"
                />
            </template>
        </DrawerPro>

        <!-- Node panel update: confirm + download mode -->
        <el-dialog
            v-model="upgradeDialog.visible"
            :title="upgradeDialog.nodes.length > 1 ? $t('cluster.upgradeAll') : $t('commons.button.upgrade')"
            width="560px"
            :close-on-click-modal="false"
        >
            <div class="mb-3">{{ upgradeDialogText }}</div>
            <el-form label-position="top">
                <el-form-item :label="$t('cluster.upgradeMode')">
                    <el-radio-group v-model="upgradeDialog.mode" class="upgrade-mode-group">
                        <el-radio value="master">
                            {{ $t('cluster.upgradeModeMaster') }}
                        </el-radio>
                        <div class="upgrade-mode-hint">{{ $t('cluster.upgradeModeMasterHint') }}</div>
                        <el-radio value="direct">
                            {{ $t('cluster.upgradeModeDirect') }}
                        </el-radio>
                        <div class="upgrade-mode-hint">{{ $t('cluster.upgradeModeDirectHint') }}</div>
                    </el-radio-group>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="upgradeDialog.visible = false">{{ $t('commons.button.cancel') }}</el-button>
                <el-button type="primary" :loading="upgradeDialog.submitting" @click="submitUpgrade">
                    {{ $t('commons.button.confirm') }}
                </el-button>
            </template>
        </el-dialog>

        <Backups ref="backupRef" />
        <GroupDialog ref="groupRef" @search="loadGroups" />
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import { FolderAdd, Setting, Warning } from '@element-plus/icons-vue';
import i18n from '@/lang';
import {
    getClusterAggregateOverview,
    loadClusterNodeUpgradeStatus,
    searchClusterNodes,
    upgradeClusterNode,
} from '@/api/modules/cluster';
import { getGroupList } from '@/api/modules/group';
import { searchAppInstalled } from '@/api/modules/app';
import { searchWebsites } from '@/api/modules/website';
import { searchSSL } from '@/api/modules/website';
import { searchMysqlDBs, searchPostgresqlDBs, listDatabases } from '@/api/modules/database';
import { searchCronjobPage, handleOnce } from '@/api/modules/cronjob';
import { pageAgents } from '@/api/modules/ai';
import { listRunningServices, readSystemLogs } from '@/api/modules/log';
import { loadCurrentInfo } from '@/api/modules/dashboard';
import { App } from '@/api/interface/app';
import { Website } from '@/api/interface/website';
import { Database } from '@/api/interface/database';
import { Cronjob } from '@/api/interface/cronjob';
import { Log } from '@/api/interface/log';
import { Cluster } from '@/api/interface/cluster';
import { Group } from '@/api/interface/group';
import { MsgError, MsgSuccess } from '@/utils/message';
import { useGlobalStore } from '@/composables/useGlobalStore';
import Terminal from '@/components/terminal/index.vue';
import ContainerLog from '@/components/log/container/index.vue';
import Backups from '@/components/backup/index.vue';
import GroupDialog from '@/components/group/index.vue';

const router = useRouter();
const { globalStore } = useGlobalStore();

interface OverviewNode {
    key: string;
    name: string;
    displayName: string;
    addr: string;
    status: string;
    cpuUsedPercent: number;
    cpuTotal: number;
    memUsedPercent: number;
    memTotal: number;
    appCount: number | null;
    websiteCount: number | null;
    agentCount: number | null;
    groupId: number;
    fetchError: string;
    nodeId: number;
    version: string;
    diskUsedPercent: number;
    diskTotal: number;
    disks: Cluster.DiskInfo[];
}

const loading = ref(false);
const groups = ref<Group.GroupInfo[]>([]);
const groupFilter = ref<number | undefined>(undefined);
const searchKeyword = ref('');
const nodes = ref<OverviewNode[]>([]);
const selectedKey = ref('');
const apps = ref<App.AppInstallDto[]>([]);
const appsLoading = ref(false);
const websites = ref<Website.WebsiteRes[]>([]);
const websitesLoading = ref(false);
const certs = ref<Website.SSLDTO[]>([]);
const certsLoading = ref(false);
const dbType = ref<'mysql' | 'postgresql'>('mysql');
const databases = ref<Array<Database.MysqlDBInfo | Database.PostgresqlDBInfo>>([]);
const databasesLoading = ref(false);
// Database server instances of the selected node for the current dbType.
// The search APIs require a non-empty `database` (instance name), so the
// options are loaded first and the first available instance is used; when
// the node has no instance at all the card shows an empty state instead
// of calling search with an empty database (backend `required` error).
const dbOptions = ref<Array<Database.DatabaseOption>>([]);
const dbInstance = ref('');
const dbOptionsKey = ref('');
const cronjobs = ref<Cronjob.CronjobInfo[]>([]);
const cronjobsLoading = ref(false);

const terminalVisible = ref(false);
const terminalRef = ref();
const terminalNodeName = ref('');
const terminalNodeOffline = ref(false);
const terminalNode = ref<OverviewNode | undefined>(undefined);
const terminalExpired = ref(false);
const nodeLogVisible = ref(false);
const nodeLogNodeName = ref('');
const nodeLogNodeKey = ref('');
const logServices = ref<string[]>([]);
const logService = ref('');
const logDate = ref<Date>(new Date());
const nodeLogs = ref<Log.SystemLogItem[]>([]);
const nodeLogLoading = ref(false);
const containerLogVisible = ref(false);
const containerLogName = ref('');
const containerLogCompose = ref('');
const containerLogNode = ref('');
const backupRef = ref();
const groupRef = ref();
const latestVersion = ref('');
// Upgrade progress per node key; set while an upgrade runs on that node.
const upgradeStates = ref<Record<string, Cluster.NodeUpgradeStatus>>({});

const selectedNode = computed(() => nodes.value.find((item) => item.key === selectedKey.value));
const countText = (value: number | null) => (value === null || value < 0 ? '—' : String(value));
const statCards = computed(() => {
    const node = selectedNode.value;
    const t = (key: string) => i18n.global.t(key);
    const notRefreshed = t('cluster.countsNotRefreshed');
    const counts = [node?.agentCount ?? null, node?.appCount ?? null, node?.websiteCount ?? null];
    const cards = [
        { key: 'agent', title: t('cluster.agent'), value: countText(counts[0]) },
        { key: 'app', title: t('cluster.appCount'), value: countText(counts[1]) },
        { key: 'website', title: t('cluster.websiteCount'), value: countText(counts[2]) },
    ].map((card, idx) => {
        const failed = counts[idx] === null || (counts[idx] as number) < 0;
        return { ...card, warn: failed, note: failed ? notRefreshed : '' };
    });
    // Disk usage is shown only in the node list on the left.
    return cards;
});
// The aggregate's master-panel counts (null when the aggregate failed).
const localSnap = (aggRes: PromiseSettledResult<any>) => {
    if (aggRes.status !== 'fulfilled' || aggRes.value?.data?.localError) {
        return { appCount: null as number | null, websiteCount: null as number | null };
    }
    const local = aggRes.value?.data?.local;
    return {
        appCount: typeof local?.appCount === 'number' && local.appCount >= 0 ? local.appCount : null,
        websiteCount: typeof local?.websiteCount === 'number' && local.websiteCount >= 0 ? local.websiteCount : null,
    };
};
// Master-panel version and disk usage from the aggregate.
const localExtras = (aggRes: PromiseSettledResult<any>) => {
    const local = aggRes.status === 'fulfilled' ? aggRes.value?.data?.local : undefined;
    return {
        nodeId: 0,
        version: local?.version || '',
        diskUsedPercent: local?.diskUsedPercent || 0,
        diskTotal: local?.diskTotal || 0,
        disks: (local?.disks || []) as Cluster.DiskInfo[],
    };
};
// ---- Node list filtering / sorting (scales to dozens of nodes) ---------
const statusFilter = ref<'all' | 'online' | 'abnormal'>('all');
const sortBy = ref<'default' | 'name' | 'cpu' | 'mem' | 'disk'>('default');
const nodeScrollRef = ref();
const isAbnormal = (node: OverviewNode) => node.status !== 'online' || !!node.fetchError;
// Group + keyword narrowing; the status chips count within this set.
const scopedNodes = computed(() => {
    const kw = searchKeyword.value.trim().toLowerCase();
    return nodes.value.filter((item) => {
        if (groupFilter.value && item.key !== 'local' && item.groupId !== groupFilter.value) return false;
        if (kw && ![item.displayName, item.addr, item.version].some((v) => (v || '').toLowerCase().includes(kw))) {
            return false;
        }
        return true;
    });
});
const statusCounts = computed(() => {
    const list = scopedNodes.value;
    const abnormal = list.filter(isAbnormal).length;
    return { all: list.length, online: list.length - abnormal, abnormal };
});
const filteredNodes = computed(() => {
    let list = scopedNodes.value.filter((item) => {
        if (statusFilter.value === 'online') return !isAbnormal(item);
        if (statusFilter.value === 'abnormal') return isAbnormal(item);
        return true;
    });
    if (sortBy.value !== 'default') {
        const key = sortBy.value;
        const metric = (n: OverviewNode) =>
            key === 'cpu' ? n.cpuUsedPercent : key === 'mem' ? n.memUsedPercent : n.diskUsedPercent;
        list = [...list].sort((a, b) => {
            // The master panel always stays on top.
            if (a.key === 'local') return -1;
            if (b.key === 'local') return 1;
            if (key === 'name') return a.displayName.localeCompare(b.displayName);
            return metric(b) - metric(a);
        });
    } else {
        // Default: master first, then abnormal nodes so problems surface.
        list = [...list].sort((a, b) => {
            if (a.key === 'local') return -1;
            if (b.key === 'local') return 1;
            return Number(isAbnormal(b)) - Number(isAbnormal(a));
        });
    }
    return list;
});
const metricLevel = (value: number) => (value >= 90 ? 'level-danger' : value >= 70 ? 'level-warning' : 'level-ok');
const rowMetrics = (node: OverviewNode) => [
    {
        label: 'CPU',
        value: node.cpuUsedPercent,
        text: `${node.cpuUsedPercent.toFixed(0)}%`,
        title: `CPU ${node.cpuUsedPercent.toFixed(1)}% / ${node.cpuTotal || '—'}`,
    },
    {
        label: i18n.global.t('cluster.memShort'),
        value: node.memUsedPercent,
        text: `${node.memUsedPercent.toFixed(0)}%`,
        title: `${i18n.global.t('cluster.memory')} ${node.memUsedPercent.toFixed(1)}% / ${formatMem(node.memTotal)}`,
    },
    {
        label: i18n.global.t('cluster.diskShort'),
        value: node.diskTotal ? node.diskUsedPercent : 0,
        text: node.diskTotal ? `${node.diskUsedPercent.toFixed(0)}%` : '—',
        title: `${i18n.global.t('cluster.disk')} ${
            node.diskTotal ? node.diskUsedPercent.toFixed(1) + '%' : '—'
        } / ${formatBytes(node.diskTotal)}`,
    },
];
// Keep the selection on a visible node when the filter hides it.
watch(filteredNodes, (list) => {
    if (list.length && !list.some((item) => item.key === selectedKey.value)) {
        selectNode(list[0]);
    }
});
const terminalTitle = computed(() => `${i18n.global.t('cluster.openTerminal')} - ${terminalNodeName.value}`);
const nodeLogTitle = computed(() => `${i18n.global.t('cluster.openLogs')} - ${nodeLogNodeName.value}`);
const containerLogTitle = computed(() => `${i18n.global.t('commons.button.log')} - ${containerLogName.value}`);

const statusTagType = (status: string) => {
    if (status === 'online') return 'success';
    if (status === 'offline') return 'danger';
    return 'info';
};
const statusLabel = (status: string) => {
    if (status === 'online') return i18n.global.t('cluster.online');
    if (status === 'offline') return i18n.global.t('cluster.offline');
    return i18n.global.t('cluster.unknown');
};
const formatMem = (bytes: number) => {
    if (!bytes) return '—';
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
};
const formatBytes = (bytes: number) => {
    if (!bytes) return '—';
    const units = ['B', 'KB', 'MB', 'GB', 'TB', 'PB'];
    let value = bytes;
    let idx = 0;
    while (value >= 1024 && idx < units.length - 1) {
        value /= 1024;
        idx++;
    }
    return `${value.toFixed(idx >= 3 ? 1 : 0)} ${units[idx]}`;
};

// ---- Panel version / one-click update -------------------------------
// Remote nodes only: the master panel updates itself from its footer.
const compareVersion = (a: string, b: string) => {
    const split = (v: string) => v.replace(/^v/, '').split(/[.\-]/);
    const pa = split(a);
    const pb = split(b);
    for (let i = 0; i < Math.max(pa.length, pb.length); i++) {
        const x = pa[i] ?? '';
        const y = pb[i] ?? '';
        if (x === y) continue;
        const nx = Number(x);
        const ny = Number(y);
        if (x !== '' && y !== '' && !isNaN(nx) && !isNaN(ny)) return nx > ny ? 1 : -1;
        if (x === '') return -1;
        if (y === '') return 1;
        return x > y ? 1 : -1;
    }
    return 0;
};
const canUpgrade = (node: OverviewNode) =>
    node.key !== 'local' &&
    node.status === 'online' &&
    !!latestVersion.value &&
    !!node.version &&
    compareVersion(latestVersion.value, node.version) > 0 &&
    !upgradeStates.value[node.key];
const upgradeableNodes = computed(() => nodes.value.filter(canUpgrade));
const upgradingAll = ref(false);
const isLatest = (node: OverviewNode) =>
    !!latestVersion.value && !!node.version && compareVersion(latestVersion.value, node.version) <= 0;

const upgradeStageText = (state: Cluster.NodeUpgradeStatus) => {
    const t = (key: string, args?: any[]) => i18n.global.t(key, args || []);
    if (!state.reachable) return t('cluster.upgradeRestarting');
    const pct = state.total ? Math.floor((state.done * 100) / state.total) : 0;
    if (state.stage === 'downloading') {
        return t('cluster.upgradeDownloading', [pct]);
    }
    // Master distribution: the master downloads, then pushes to the node.
    if (state.stage === 'preparing') return t('cluster.upgradePreparing', [pct]);
    if (state.stage === 'pushing') return t('cluster.upgradePushing', [pct]);
    if (state.stage === 'verifying') return t('setting.upgradeVerifying');
    if (state.stage === 'installing') return t('cluster.upgradeRestarting');
    return t('cluster.upgradeStarting');
};

const upgradeTimers: Record<string, ReturnType<typeof setTimeout>> = {};
const stopUpgradePoll = (key: string) => {
    if (upgradeTimers[key]) clearTimeout(upgradeTimers[key]);
    delete upgradeTimers[key];
};
const finishUpgrade = (node: OverviewNode, error = '') => {
    stopUpgradePoll(node.key);
    delete upgradeStates.value[node.key];
    if (error) {
        MsgError(`${node.displayName}: ${error}`);
    } else {
        MsgSuccess(i18n.global.t('cluster.upgradeDone', [node.displayName]));
    }
    loadAll();
};
// Polls until the node reports a version >= the target, fails, or the
// 20-minute budget runs out. Unreachable = the node is restarting.
const pollUpgrade = (node: OverviewNode, target: string, deadline: number) => {
    stopUpgradePoll(node.key);
    upgradeTimers[node.key] = setTimeout(async () => {
        try {
            const res = await loadClusterNodeUpgradeStatus(node.nodeId);
            const state = res.data;
            upgradeStates.value[node.key] = state;
            if (state.reachable && state.currentVersion && compareVersion(state.currentVersion, target) >= 0) {
                finishUpgrade(node);
                return;
            }
            if (state.reachable && state.stage === 'failed') {
                finishUpgrade(node, state.error || i18n.global.t('commons.msg.operationFailed'));
                return;
            }
        } catch {
            // master request failed; keep polling until the deadline
        }
        if (Date.now() > deadline) {
            finishUpgrade(node, i18n.global.t('cluster.upgradeTimeout'));
            return;
        }
        pollUpgrade(node, target, deadline);
    }, 3000);
};
// Download mode of the last update, remembered per browser.
type UpgradeMode = 'master' | 'direct';
const UPGRADE_MODE_KEY = 'cluster-node-upgrade-mode';
const loadUpgradeMode = (): UpgradeMode => (localStorage.getItem(UPGRADE_MODE_KEY) === 'direct' ? 'direct' : 'master');
const upgradeDialog = ref({
    visible: false,
    submitting: false,
    mode: 'master' as UpgradeMode,
    target: '',
    nodes: [] as OverviewNode[],
});
const upgradeDialogText = computed(() => {
    const d = upgradeDialog.value;
    if (d.nodes.length === 1) {
        const node = d.nodes[0];
        return i18n.global.t('cluster.upgradeConfirm', [node.displayName, node.version, d.target]);
    }
    return i18n.global.t('cluster.upgradeAllConfirm', [d.nodes.length, d.target]);
});
const openUpgradeDialog = (list: OverviewNode[]) => {
    const target = latestVersion.value;
    if (!list.length || !target) return;
    upgradeDialog.value = { visible: true, submitting: false, mode: loadUpgradeMode(), target, nodes: list };
};

const onUpgradeNode = (node: OverviewNode) => openUpgradeDialog([node]);
const onUpgradeAll = () => openUpgradeDialog(upgradeableNodes.value.slice());

const submitUpgrade = async () => {
    const d = upgradeDialog.value;
    localStorage.setItem(UPGRADE_MODE_KEY, d.mode);
    d.submitting = true;
    upgradingAll.value = d.nodes.length > 1;
    let started = 0;
    try {
        for (const node of d.nodes) {
            try {
                await startNodeUpgrade(node, d.target, d.mode);
                started++;
            } catch {
                // The request layer already shows the error for this node.
            }
        }
    } finally {
        d.submitting = false;
        upgradingAll.value = false;
        d.visible = false;
    }
    if (!started) return;
    if (d.nodes.length === 1) {
        MsgSuccess(i18n.global.t('cluster.upgradeStarted', [d.nodes[0].displayName]));
    } else {
        MsgSuccess(i18n.global.t('cluster.upgradeAllStarted', [started]));
    }
};

const startNodeUpgrade = async (node: OverviewNode, target: string, mode: UpgradeMode) => {
    await upgradeClusterNode(node.nodeId, target, mode);
    upgradeStates.value[node.key] = {
        id: node.nodeId,
        stage: mode === 'master' ? 'preparing' : 'downloading',
        version: target,
        currentVersion: node.version,
        done: 0,
        total: 0,
        error: '',
        reachable: true,
    };
    // Master distribution of many nodes queues behind the master's uplink.
    const budget = mode === 'master' ? 60 * 60 * 1000 : 20 * 60 * 1000;
    pollUpgrade(node, target, Date.now() + budget);
};

const loadGroups = async () => {
    try {
        const res = await getGroupList('cluster_node');
        groups.value = res.data || [];
    } catch {
        groups.value = [];
    }
};
const openGroupManage = () => {
    groupRef.value?.acceptParams({ type: 'cluster_node', hideDefaultButton: false });
};
// The summary APIs take a node name for the operateNode selector. Always
// pass it explicitly — even 'local' — so a globally switched node cannot
// leak into this page's per-node reads.
const nodeParam = (node: OverviewNode) => node.name;

const loadAll = async () => {
    loading.value = true;
    try {
        const [aggRes, nodesRes, groupsRes] = await Promise.allSettled([
            getClusterAggregateOverview(),
            searchClusterNodes({ page: 1, pageSize: 500 }),
            getGroupList('cluster_node'),
        ]);
        const entryUrls: Record<number, string> = {};
        const groupIds: Record<number, number> = {};
        const nodeVersions: Record<number, string> = {};
        if (nodesRes.status === 'fulfilled') {
            for (const item of nodesRes.value.data.items || []) {
                entryUrls[item.id] = item.entryUrl;
                groupIds[item.id] = item.groupId;
                nodeVersions[item.id] = item.version;
            }
        }
        if (groupsRes.status === 'fulfilled') {
            groups.value = groupsRes.value.data || [];
        }
        latestVersion.value = aggRes.status === 'fulfilled' ? aggRes.value.data.latestVersion || '' : '';
        const list: OverviewNode[] = [];
        // Master node first, from the local dashboard (not part of the
        // aggregate, which only covers registered remote nodes).
        try {
            const local = await loadCurrentInfo('all', 'all', 'local');
            list.push({
                key: 'local',
                name: 'local',
                displayName: globalStore.getMasterAlias(),
                addr: '127.0.0.1',
                status: 'online',
                cpuUsedPercent: local.data.cpuUsedPercent || 0,
                cpuTotal: local.data.cpuTotal || 0,
                memUsedPercent: local.data.memoryUsedPercent || 0,
                memTotal: local.data.memoryTotal || 0,
                // Header counts are NOT taken from the aggregate snapshot
                // (the master node is not in it, so it used to show 0,
                // and a failed refresh kept a stale number). They are
                // filled by loadSelectedNodeData from the same live
                // queries as the tables below; null means not refreshed.
                appCount: localSnap(aggRes).appCount,
                websiteCount: localSnap(aggRes).websiteCount,
                agentCount: null,
                groupId: 0,
                fetchError: '',
                ...localExtras(aggRes),
            });
        } catch {
            list.push({
                key: 'local',
                name: 'local',
                displayName: globalStore.getMasterAlias(),
                addr: '127.0.0.1',
                status: 'unknown',
                cpuUsedPercent: 0,
                cpuTotal: 0,
                memUsedPercent: 0,
                memTotal: 0,
                appCount: localSnap(aggRes).appCount,
                websiteCount: localSnap(aggRes).websiteCount,
                agentCount: null,
                groupId: 0,
                fetchError: '',
                ...localExtras(aggRes),
            });
        }
        if (aggRes.status === 'fulfilled') {
            for (const snap of aggRes.value.data.nodes || []) {
                list.push({
                    key: `node-${snap.nodeId}`,
                    name: snap.name,
                    displayName: snap.name,
                    addr: (entryUrls[snap.nodeId] || '').replace(/\/$/, ''),
                    status: snap.status,
                    cpuUsedPercent: snap.cpuUsedPercent || 0,
                    cpuTotal: snap.cpuTotal || 0,
                    memUsedPercent: snap.memUsedPercent || 0,
                    memTotal: snap.memTotal || 0,
                    // Server-side counts from the aggregate refresh (same
                    // query bodies as the tables below). The live totals
                    // in loadSelectedNodeData overwrite them when they
                    // succeed; a failed live query keeps these instead of
                    // falling back to 0.
                    appCount: snap.fetchError ? null : snap.appCount,
                    websiteCount: snap.fetchError ? null : snap.websiteCount,
                    agentCount: null,
                    groupId: groupIds[snap.nodeId] || 0,
                    fetchError: snap.fetchError || '',
                    nodeId: snap.nodeId,
                    version: snap.version || nodeVersions[snap.nodeId] || '',
                    diskUsedPercent: snap.diskUsedPercent || 0,
                    diskTotal: snap.diskTotal || 0,
                    disks: snap.disks || [],
                });
            }
        }
        nodes.value = list;
        if (!selectedKey.value || !list.some((item) => item.key === selectedKey.value)) {
            selectedKey.value = list.length ? list[0].key : '';
        }
        if (selectedNode.value) {
            await loadSelectedNodeData();
        }
    } finally {
        loading.value = false;
    }
};

const selectNode = async (node: OverviewNode) => {
    if (selectedKey.value === node.key) return;
    selectedKey.value = node.key;
    await loadSelectedNodeData();
};

const loadSelectedNodeData = async () => {
    const node = selectedNode.value;
    if (!node) return;
    const param = nodeParam(node);
    appsLoading.value = true;
    websitesLoading.value = true;
    certsLoading.value = true;
    databasesLoading.value = true;
    cronjobsLoading.value = true;
    try {
        const [appsRes, sitesRes, certsRes, cronRes, agentsRes] = await Promise.allSettled([
            searchAppInstalled({ page: 1, pageSize: 8 }, param),
            searchWebsites(
                { page: 1, pageSize: 8, name: '', orderBy: 'created_at', order: 'descending', websiteGroupId: 0 },
                param,
            ),
            searchSSL({ page: 1, pageSize: 8 }, param),
            searchCronjobPage(
                { page: 1, pageSize: 8, info: '', groupIDs: [], orderBy: 'createdAt', order: 'null' },
                param,
            ),
            pageAgents({ page: 1, pageSize: 1, info: '' }, param),
        ]);
        // Another node was clicked while these requests were in flight:
        // do not paint this node's data under the newer selection.
        if (selectedKey.value !== node.key) return;
        apps.value = appsRes.status === 'fulfilled' ? appsRes.value.data.items || [] : [];
        websites.value = sitesRes.status === 'fulfilled' ? sitesRes.value.data.items || [] : [];
        certs.value = certsRes.status === 'fulfilled' ? certsRes.value.data.items || [] : [];
        cronjobs.value = cronRes.status === 'fulfilled' ? cronRes.value.data.items || [] : [];
        // Header counts use the totals of this same batch of live queries,
        // so the number always matches the tables below. A failed query
        // leaves null ("—" + 未刷新) instead of a stale snapshot value.
        // A successful live total wins; a failed one keeps the server-side
        // aggregate count (never silently 0).
        const liveTotal = (res: PromiseSettledResult<any>) =>
            res.status === 'fulfilled' && typeof res.value?.data?.total === 'number' ? res.value.data.total : null;
        node.appCount = liveTotal(appsRes) ?? node.appCount;
        node.websiteCount = liveTotal(sitesRes) ?? node.websiteCount;
        node.agentCount = liveTotal(agentsRes);
        await loadDatabases();
    } finally {
        appsLoading.value = false;
        websitesLoading.value = false;
        certsLoading.value = false;
        cronjobsLoading.value = false;
    }
};

const loadDatabases = async () => {
    const node = selectedNode.value;
    if (!node) return;
    databasesLoading.value = true;
    try {
        const param = nodeParam(node);
        // Instance options are per node + dbType: reload when either changes.
        const optionsKey = `${node.key}:${dbType.value}`;
        if (dbOptionsKey.value !== optionsKey) {
            dbOptions.value = [];
            dbInstance.value = '';
            try {
                const type = dbType.value === 'mysql' ? 'mysql,mariadb,mysql-cluster' : 'postgresql,postgresql-cluster';
                const res = await listDatabases(type, param);
                dbOptions.value = res.data || [];
            } catch {
                dbOptions.value = [];
            }
            dbOptionsKey.value = optionsKey;
            if (dbOptions.value.length) {
                dbInstance.value = dbOptions.value[0].database;
            }
        }
        // No database server instance on this node: empty state, no search
        // call (searching with an empty `database` is a backend 400).
        if (!dbInstance.value) {
            databases.value = [];
            return;
        }
        const search = {
            info: '',
            database: dbInstance.value,
            page: 1,
            pageSize: 8,
            orderBy: 'createdAt',
            order: 'null',
        };
        if (dbType.value === 'mysql') {
            const res = await searchMysqlDBs(search, param);
            databases.value = res.data.items || [];
        } else {
            const res = await searchPostgresqlDBs(search, param);
            databases.value = res.data.items || [];
        }
    } catch {
        databases.value = [];
    } finally {
        databasesLoading.value = false;
    }
};

const goNodeManage = () => {
    router.push({ name: 'ClusterNodes' });
};

const openTerminal = (node: OverviewNode) => {
    terminalNodeName.value = node.displayName;
    terminalNodeOffline.value = node.status !== 'online';
    terminalNode.value = node;
    terminalExpired.value = false;
    terminalVisible.value = true;
    nextTick(() => {
        terminalRef.value?.acceptParams({
            endpoint: '/api/v2/hosts/terminal/local',
            args: '',
            error: '',
            initCmd: '',
            node: node.name,
        });
    });
};

// The Terminal component emits `expired` when the agent drops the session
// (lease revalidation failed, session not found, shell exited). Without
// this the drawer only shows one red "disconnected" line inside xterm;
// the alert below gives the user a reconnect button instead.
const reconnectTerminal = () => {
    const node = terminalNode.value;
    if (!node) return;
    terminalExpired.value = false;
    nextTick(() => {
        terminalRef.value?.acceptParams({
            endpoint: '/api/v2/hosts/terminal/local',
            args: '',
            error: '',
            initCmd: '',
            node: node.name,
        });
    });
};

const openNodeLog = async (node: OverviewNode) => {
    nodeLogNodeName.value = node.displayName;
    nodeLogNodeKey.value = node.key;
    nodeLogVisible.value = true;
    nodeLogs.value = [];
    logServices.value = [];
    logService.value = '';
    const param = nodeParam(node);
    try {
        const res = await listRunningServices(param);
        logServices.value = res.data || [];
    } catch {
        // Services list is best-effort; the log read still works without it.
    }
    await loadNodeLogs();
};

const loadNodeLogs = async () => {
    const node = nodes.value.find((item) => item.key === nodeLogNodeKey.value);
    if (!node) return;
    nodeLogLoading.value = true;
    try {
        const day = new Date(logDate.value);
        day.setHours(0, 0, 0, 0);
        const end = new Date(day);
        end.setDate(end.getDate() + 1);
        const res = await readSystemLogs(
            { pageSize: 500, service: logService.value || undefined, startTime: day, endTime: end },
            nodeParam(node),
        );
        nodeLogs.value = res.data?.items || [];
    } catch {
        nodeLogs.value = [];
    } finally {
        nodeLogLoading.value = false;
    }
};

const openAppLog = (row: App.AppInstallDto) => {
    containerLogName.value = row.name;
    containerLogCompose.value = row.path ? `${row.path}/docker-compose.yml` : '';
    containerLogNode.value = selectedNode.value?.name || 'local';
    containerLogVisible.value = true;
};

const openWebsiteBackup = (row: Website.WebsiteRes) => {
    backupRef.value?.acceptParams({
        type: 'website',
        name: row.alias,
        detailName: row.alias,
        status: row.status,
        node: selectedNode.value?.name,
    });
};

const openDbBackup = (row: Database.MysqlDBInfo | Database.PostgresqlDBInfo) => {
    // Backups takes the database server/instance as `name` and the database
    // itself as `detailName`, matching the database list pages.
    const instanceName =
        dbType.value === 'mysql'
            ? (row as Database.MysqlDBInfo).mysqlName || row.name
            : (row as Database.PostgresqlDBInfo).postgresqlName || row.name;
    backupRef.value?.acceptParams({
        type: dbType.value === 'mysql' ? 'mysql' : 'postgresql',
        name: instanceName,
        detailName: row.name,
        status: '',
        node: selectedNode.value?.name,
    });
};

const runCronjob = async (row: Cronjob.CronjobInfo) => {
    try {
        await handleOnce(row.id, nodeParam(selectedNode.value!));
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
    } catch {
        MsgError(i18n.global.t('commons.msg.operationFailed'));
    }
};

onMounted(() => {
    loadAll();
});

onBeforeUnmount(() => {
    Object.keys(upgradeTimers).forEach(stopUpgradePoll);
});
</script>

<style scoped>
.mb-4 {
    margin-bottom: 16px;
}

.mt-2 {
    margin-top: 8px;
}

.stat-cards {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
    align-items: stretch;
}

.stat-card {
    height: 100%;
}

.stat-title {
    font-size: 13px;
    color: var(--el-text-color-secondary);
}

.stat-value {
    font-size: 26px;
    font-weight: 600;
    line-height: 1.4;
    margin-top: 6px;
}

.stat-note {
    font-size: 12px;
    line-height: 18px;
    min-height: 18px;
    color: var(--el-text-color-secondary);
}

.stat-note-warn {
    color: var(--el-color-warning);
}

.node-list-card {
    position: sticky;
    top: 12px;
}

.node-list-card :deep(.el-card__body) {
    padding: 4px 6px 8px;
}

/* The list scrolls inside the card instead of stretching the page. */
.node-list-scroll {
    height: calc(100vh - 380px);
    min-height: 260px;
}

.node-filter-row {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px;
}

.node-sort-select {
    width: 110px;
}

.node-row {
    padding: 6px 8px;
    margin: 2px 0;
    border-radius: 6px;
    border: 1px solid transparent;
    cursor: pointer;
}

.node-row:hover {
    background: var(--el-fill-color-light);
}

.node-row-selected {
    border-color: var(--el-color-primary);
    background: var(--el-color-primary-light-9);
}

.node-row-title {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
}

.node-row-name {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    font-size: 13px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.node-row-warn {
    color: var(--el-color-danger);
    flex-shrink: 0;
}

.node-row-tag {
    flex-shrink: 0;
}

.status-dot {
    flex-shrink: 0;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--el-color-info);
}

.status-dot-success {
    background: var(--el-color-success);
}

.status-dot-danger {
    background: var(--el-color-danger);
}

.node-row-metrics {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 6px;
    margin-top: 4px;
}

.mini-metric {
    display: flex;
    align-items: center;
    gap: 3px;
    font-size: 11px;
    color: var(--el-text-color-secondary);
    min-width: 0;
}

.mini-metric-label {
    flex-shrink: 0;
}

.mini-bar {
    flex: 1;
    min-width: 12px;
    height: 4px;
    border-radius: 2px;
    background: var(--el-fill-color-darker);
    overflow: hidden;
}

.mini-bar-fill {
    height: 100%;
    border-radius: 2px;
}

.level-ok {
    background: var(--el-color-success);
}

.level-warning {
    background: var(--el-color-warning);
}

.level-danger {
    background: var(--el-color-danger);
}

.mini-metric-value {
    flex-shrink: 0;
    min-width: 26px;
    text-align: right;
    color: var(--el-text-color-regular);
}

.node-detail-head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
}

.node-detail-title {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
}

.node-detail-name {
    font-size: 16px;
    font-weight: 600;
}

.node-detail-addr {
    color: var(--el-text-color-secondary);
    font-size: 12px;
}

.node-detail-actions {
    display: flex;
    gap: 6px;
}

.node-detail-version {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 6px;
    font-size: 12px;
    color: var(--el-text-color-regular);
}

.node-detail-metrics {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 16px;
    margin-top: 10px;
    font-size: 12px;
}

.node-list-header {
    display: flex;
    gap: 8px;
    align-items: center;
}

.upgrade-all-btn {
    width: 100%;
}

.node-card {
    border: 1px solid var(--el-border-color);
    border-radius: 6px;
    padding: 8px 10px;
    margin-top: 6px;
    cursor: pointer;
}

.node-card-selected {
    border-color: var(--el-color-primary);
    box-shadow: 0 0 0 1px var(--el-color-primary);
}

.node-card-title {
    display: flex;
    justify-content: space-between;
    align-items: center;
    gap: 8px;
}

.node-card-name {
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.node-card-addr {
    color: var(--el-text-color-secondary);
    font-size: 12px;
    margin: 2px 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.upgrade-mode-group {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
}
.upgrade-mode-hint {
    margin: -4px 0 8px 24px;
    font-size: 12px;
    line-height: 18px;
    color: var(--el-text-color-secondary);
}
.node-card-version {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    font-size: 12px;
    color: var(--el-text-color-regular);
    min-height: 22px;
}

.node-card-metric {
    display: flex;
    flex-direction: column;
    gap: 2px;
    margin-top: 4px;
    font-size: 12px;
}

.node-card-actions {
    display: flex;
    gap: 6px;
    margin-top: 6px;
}

.card-header-with-select {
    display: flex;
    justify-content: space-between;
    align-items: center;
}

.log-black {
    background: #000;
    color: #eee;
    min-height: 420px;
    max-height: 60vh;
    overflow-y: auto;
    padding: 12px;
    font-family: monospace;
    font-size: 12px;
    line-height: 1.6;
    border-radius: 4px;
}

.log-line {
    white-space: pre-wrap;
    word-break: break-all;
}

.drawer-note {
    margin-bottom: 12px;
}

.terminal-drawer-body {
    height: 600px;
}
</style>
