<template>
    <div v-loading="loading">
        <div class="app-status card-interval">
            <el-card>
                <div class="flex w-full flex-col gap-4 md:flex-row">
                    <div class="flex flex-wrap gap-4 ml-3">
                        <el-tag effect="dark" type="success">{{ $t('toolbox.security.monitor') }}</el-tag>
                        <Status v-if="status.isExist" class="mt-0.5" :status="status.isActive ? 'enable' : 'disable'" />
                        <el-tag v-else type="info">{{ $t('toolbox.security.notInstalled') }}</el-tag>
                        <el-tag>Falco {{ status.version }}</el-tag>
                        <el-tag v-if="status.isActive" :type="status.isReceiving ? 'success' : 'warning'">
                            {{
                                $t(status.isReceiving ? 'toolbox.security.receiving' : 'toolbox.security.notReceiving')
                            }}
                        </el-tag>
                    </div>
                    <div class="mt-0.5">
                        <el-button
                            v-if="!status.isExist"
                            v-permission
                            v-node-admin
                            type="primary"
                            link
                            :disabled="!status.isSupported"
                            @click="onInstall"
                        >
                            {{ operationText('install') }}
                        </el-button>
                        <template v-else>
                            <el-button
                                v-for="item in status.isActive
                                    ? ['stop', 'restart', 'uninstall']
                                    : ['start', 'uninstall']"
                                :key="item"
                                v-permission
                                v-node-admin
                                type="primary"
                                link
                                @click="onOperate(item)"
                            >
                                {{ operationText(item) }}
                            </el-button>
                        </template>
                        <el-divider direction="vertical" />
                        <el-button v-permission v-node-admin type="primary" link @click="settingRef.acceptParams()">
                            {{ $t('commons.button.set') }}
                        </el-button>
                    </div>
                </div>
                <el-alert
                    v-if="status.message"
                    class="!mt-4"
                    type="warning"
                    :closable="false"
                    :title="status.message"
                />
            </el-card>
        </div>

        <LayoutContent :title="$t('toolbox.security.title')" :divider="true">
            <template #prompt>
                <el-alert type="info" :closable="false" :title="$t('toolbox.security.helper')" />
            </template>
            <template #leftToolBar>
                <el-button v-permission v-node-admin type="primary" @click="onScan">
                    {{ $t('toolbox.security.scanNow') }}
                </el-button>
                <el-button v-permission v-node-admin type="primary" plain @click="onAnalyze(0)">
                    {{ $t('toolbox.security.analyzeNow') }}
                </el-button>
            </template>
            <template #rightToolBar>
                <template v-if="tab === 'event'">
                    <el-select v-model="severity" class="p-w-200" @change="search(true)">
                        <template #prefix>{{ $t('toolbox.security.severity') }}</template>
                        <el-option :label="$t('commons.table.all')" value="" />
                        <el-option v-for="item in severities" :key="item" :label="severityText(item)" :value="item" />
                    </el-select>
                    <TableSearch v-model:searchName="info" @search="search(true)" />
                </template>
                <TableRefresh @search="refresh" />
            </template>
            <template #main>
                <el-radio-group v-model="tab" class="mb-4" @change="search(true)">
                    <el-radio-button value="event">{{ $t('toolbox.security.events') }}</el-radio-button>
                    <el-radio-button value="scan">{{ $t('toolbox.security.scans') }}</el-radio-button>
                    <el-radio-button value="analysis">{{ $t('toolbox.security.analyses') }}</el-radio-button>
                    <el-radio-button value="action">
                        {{ $t('toolbox.security.actions') }}
                        <span v-if="status.pendingActions">({{ status.pendingActions }})</span>
                    </el-radio-button>
                </el-radio-group>

                <ComplexTable
                    v-if="tab === 'event'"
                    :data="events"
                    :pagination-config="pagination"
                    :cache-pagination="false"
                    @search="search(false)"
                >
                    <el-table-column type="expand">
                        <template #default="{ row }">
                            <div class="security-detail">{{ row.output }}</div>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.severity')" width="100">
                        <template #default="{ row }">
                            <el-tag :type="severityType(row.severity)">{{ severityText(row.severity) }}</el-tag>
                        </template>
                    </el-table-column>
                    <el-table-column
                        :label="$t('toolbox.security.rule')"
                        prop="rule"
                        min-width="220"
                        show-overflow-tooltip
                    />
                    <el-table-column :label="$t('toolbox.security.source')" min-width="140" show-overflow-tooltip>
                        <template #default="{ row }">
                            {{ row.containerName || row.containerId || $t('toolbox.security.host') }}
                        </template>
                    </el-table-column>
                    <el-table-column
                        :label="$t('toolbox.security.command')"
                        prop="commandLine"
                        min-width="200"
                        show-overflow-tooltip
                    />
                    <el-table-column :label="$t('toolbox.security.remoteIP')" prop="remoteIp" min-width="130" />
                    <el-table-column :label="$t('toolbox.security.count')" prop="count" width="90" />
                    <el-table-column
                        :label="$t('toolbox.security.lastSeen')"
                        prop="lastSeenAt"
                        :formatter="dateFormat"
                        width="180"
                    />
                </ComplexTable>

                <ComplexTable
                    v-if="tab === 'scan'"
                    :data="scans"
                    :pagination-config="pagination"
                    :cache-pagination="false"
                    @search="search(false)"
                >
                    <el-table-column type="expand">
                        <template #default="{ row }">
                            <div class="security-detail">
                                <el-alert
                                    v-if="row.warnings.length"
                                    class="!mb-2"
                                    type="warning"
                                    :closable="false"
                                    :title="$t('toolbox.security.incomplete')"
                                    :description="row.warnings.join('; ')"
                                />
                                <el-table :data="row.findings">
                                    <el-table-column :label="$t('toolbox.security.severity')" width="100">
                                        <template #default="{ row: finding }">
                                            <el-tag :type="severityType(finding.severity)">
                                                {{ severityText(finding.severity) }}
                                            </el-tag>
                                        </template>
                                    </el-table-column>
                                    <el-table-column :label="$t('toolbox.security.finding')" min-width="180">
                                        <template #default="{ row: finding }">{{ reasonText(finding.code) }}</template>
                                    </el-table-column>
                                    <el-table-column
                                        :label="$t('toolbox.security.target')"
                                        prop="target"
                                        min-width="200"
                                        show-overflow-tooltip
                                    />
                                    <el-table-column
                                        :label="$t('toolbox.security.evidence')"
                                        prop="detail"
                                        min-width="240"
                                        show-overflow-tooltip
                                    />
                                </el-table>
                            </div>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('commons.table.status')" min-width="110">
                        <template #default="{ row }">
                            <el-tag :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.findingCount')" min-width="110">
                        <template #default="{ row }">{{ row.findings.length }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.message')" min-width="220" show-overflow-tooltip>
                        <template #default="{ row }">
                            {{ row.message || (row.warnings.length ? $t('toolbox.security.incomplete') : '-') }}
                        </template>
                    </el-table-column>
                    <el-table-column
                        :label="$t('commons.table.createdAt')"
                        prop="createdAt"
                        :formatter="dateFormat"
                        width="180"
                    />
                    <fu-table-operations
                        width="120px"
                        :buttons="scanButtons"
                        :label="$t('commons.table.operate')"
                        fix
                    />
                </ComplexTable>

                <ComplexTable
                    v-if="tab === 'analysis'"
                    :data="analyses"
                    :pagination-config="pagination"
                    :cache-pagination="false"
                    @search="search(false)"
                >
                    <el-table-column type="expand">
                        <template #default="{ row }">
                            <div class="security-detail">
                                <p>{{ row.summary || row.message }}</p>
                                <ol v-if="row.attackChain.length">
                                    <li v-for="(stage, index) in row.attackChain" :key="index">{{ stage }}</li>
                                </ol>
                            </div>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('commons.table.status')" width="110">
                        <template #default="{ row }">
                            <el-tag :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.severity')" width="100">
                        <template #default="{ row }">
                            <el-tag v-if="row.severity" :type="severityType(row.severity)">
                                {{ severityText(row.severity) }}
                            </el-tag>
                            <span v-else>-</span>
                        </template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.summary')" min-width="300" show-overflow-tooltip>
                        <template #default="{ row }">{{ row.summary || row.message }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.model')" prop="model" min-width="140" />
                    <el-table-column
                        :label="$t('commons.table.createdAt')"
                        prop="createdAt"
                        :formatter="dateFormat"
                        width="180"
                    />
                </ComplexTable>

                <ComplexTable
                    v-if="tab === 'action'"
                    :data="actions"
                    :pagination-config="pagination"
                    :cache-pagination="false"
                    @search="search(false)"
                >
                    <el-table-column :label="$t('toolbox.security.action')" min-width="120">
                        <template #default="{ row }">{{ $t('toolbox.security.' + row.action) }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.target')" min-width="200" show-overflow-tooltip>
                        <template #default="{ row }">{{ actionTarget(row) }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('toolbox.security.reason')" min-width="200" show-overflow-tooltip>
                        <template #default="{ row }">{{ reasonText(row.reason) }}</template>
                    </el-table-column>
                    <el-table-column :label="$t('commons.table.status')" width="110">
                        <template #default="{ row }">
                            <el-tag :type="statusType(row.status)">{{ statusText(row.status) }}</el-tag>
                        </template>
                    </el-table-column>
                    <el-table-column
                        :label="$t('toolbox.security.message')"
                        prop="message"
                        min-width="160"
                        show-overflow-tooltip
                    />
                    <el-table-column :label="$t('toolbox.security.operator')" prop="operator" width="110" />
                    <el-table-column
                        :label="$t('commons.table.createdAt')"
                        prop="createdAt"
                        :formatter="dateFormat"
                        width="180"
                    />
                    <fu-table-operations
                        width="200px"
                        :buttons="actionButtons"
                        :label="$t('commons.table.operate')"
                        fix
                    />
                </ComplexTable>
            </template>
        </LayoutContent>

        <Setting ref="settingRef" />
        <TaskLog ref="taskLogRef" width="70%" @close="refresh" />
    </div>
</template>

<script lang="ts" setup>
import { onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import i18n from '@/lang';
import {
    analyzeSecurity,
    getSecurityStatus,
    installSecurity,
    operateSecurity,
    operateSecurityAction,
    scanSecurity,
    searchSecurityActions,
    searchSecurityAnalyses,
    searchSecurityEvents,
    searchSecurityScans,
} from '@/api/modules/toolbox';
import { Toolbox } from '@/api/interface/toolbox';
import TaskLog from '@/components/log/task/index.vue';
import Setting from '@/views/toolbox/security/setting/index.vue';
import { dateFormat } from '@/utils/date';
import { newUUID } from '@/utils/id';
import { MsgInfo, MsgSuccess } from '@/utils/message';

const severities = ['critical', 'high', 'medium', 'low'];
const loading = ref(false);
const tab = ref<'event' | 'scan' | 'analysis' | 'action'>('event');
const severity = ref('');
const info = ref('');
const settingRef = ref();
const taskLogRef = ref();
const status = ref<Toolbox.SecurityStatus>({
    isSupported: false,
    isExist: false,
    isActive: false,
    isReceiving: false,
    version: '',
    message: '',
    lastEventAt: null,
    pendingActions: 0,
});
const events = ref<Toolbox.SecurityEvent[]>([]);
const scans = ref<Toolbox.SecurityScan[]>([]);
const analyses = ref<Toolbox.SecurityAnalysis[]>([]);
const actions = ref<Toolbox.SecurityAction[]>([]);
const pagination = reactive({ currentPage: 1, pageSize: 20, total: 0 });
let timer: ReturnType<typeof setTimeout> | undefined;
let requestID = 0;

const operationText = (value: string) => {
    const group = value === 'install' || value === 'uninstall' ? 'button' : 'operate';
    return i18n.global.t(`commons.${group}.${value}`);
};
const severityText = (value: string) => i18n.global.t('toolbox.security.' + value);
const statusText = (value: string) => i18n.global.t('toolbox.security.status' + value);
const severityType = (value: string) => {
    if (value === 'critical' || value === 'high') return 'danger';
    return value === 'medium' ? 'warning' : 'info';
};
const statusType = (value: string) => {
    if (value === 'Success') return 'success';
    if (value === 'Failed') return 'danger';
    return value === 'Pending' ? 'warning' : 'info';
};
// A reason is either a scanner code or the name of a Falco rule.
const reasonText = (value: string) => {
    if (!/^[a-z_]+$/.test(value)) return value;
    const key = 'toolbox.security.code.' + value;
    const text = i18n.global.t(key);
    return text === key ? value : text;
};
const actionTarget = (row: Toolbox.SecurityAction) => (row.pid ? `${row.target} (PID ${row.pid})` : row.target);

const loadStatus = async () => {
    status.value = (await getSecurityStatus()).data;
};

const search = async (reset: boolean) => {
    if (reset) pagination.currentPage = 1;
    clearTimeout(timer);
    const current = ++requestID;
    const page = { page: pagination.currentPage, pageSize: pagination.pageSize };
    let running = false;
    if (tab.value === 'event') {
        const { data } = await searchSecurityEvents({ ...page, info: info.value, severity: severity.value });
        if (current !== requestID) return;
        events.value = data.items || [];
        pagination.total = data.total;
    } else if (tab.value === 'scan') {
        const { data } = await searchSecurityScans(page);
        if (current !== requestID) return;
        scans.value = data.items || [];
        pagination.total = data.total;
        running = scans.value.some((item) => item.status === 'Executing');
    } else if (tab.value === 'analysis') {
        const { data } = await searchSecurityAnalyses(page);
        if (current !== requestID) return;
        analyses.value = data.items || [];
        pagination.total = data.total;
        running = analyses.value.some((item) => item.status === 'Executing');
    } else {
        const { data } = await searchSecurityActions({ ...page, status: '' });
        if (current !== requestID) return;
        actions.value = data.items || [];
        pagination.total = data.total;
        running = actions.value.some((item) => item.status === 'Executing');
    }
    if (running) timer = setTimeout(refresh, 3000);
};

const refresh = async () => {
    await Promise.all([loadStatus(), search(false)]);
};

const confirm = (message: string) =>
    ElMessageBox.confirm(message, i18n.global.t('toolbox.security.title'), {
        confirmButtonText: i18n.global.t('commons.button.confirm'),
        cancelButtonText: i18n.global.t('commons.button.cancel'),
        type: 'warning',
    }).then(
        () => true,
        () => false,
    );

const showSuccess = () => MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));

const run = async (request: () => Promise<unknown>) => {
    loading.value = true;
    try {
        // A request that reports its own result returns false.
        if ((await request()) !== false) showSuccess();
    } catch {
        // The request layer has already shown the error.
    } finally {
        loading.value = false;
    }
    await refresh();
};

const onInstall = async () => {
    if (!(await confirm(i18n.global.t('toolbox.security.installConfirm')))) return;
    const taskID = newUUID();
    await installSecurity(taskID);
    taskLogRef.value.openWithTaskID(taskID);
};

const onOperate = async (operation: string) => {
    const message = i18n.global.t('toolbox.security.operateConfirm', [operationText(operation)]);
    if (!(await confirm(message))) return;
    await run(() => operateSecurity(operation));
};

const onScan = async () => {
    tab.value = 'scan';
    pagination.currentPage = 1;
    await run(scanSecurity);
};

const onAnalyze = async (scanId: number) => {
    tab.value = 'analysis';
    pagination.currentPage = 1;
    await run(async () => {
        const { data } = await analyzeSecurity(scanId, i18n.global.locale.value);
        // Having nothing to analyze is a normal result, not a failure.
        if (!data.started) MsgInfo(i18n.global.t('toolbox.security.noEvidence'));
        return data.started;
    });
};

const onAction = async (row: Toolbox.SecurityAction, operation: 'execute' | 'rollback' | 'ignore') => {
    const message = i18n.global.t(`toolbox.security.${operation}Confirm`, [
        i18n.global.t('toolbox.security.' + row.action),
        actionTarget(row),
    ]);
    if (!(await confirm(message))) return;
    await run(() => operateSecurityAction(row.id, operation));
};

const scanButtons = [
    {
        label: i18n.global.t('toolbox.security.analyze'),
        permission: true,
        nodeAdmin: true,
        disabled: (row: Toolbox.SecurityScan) => row.status !== 'Success',
        click: (row: Toolbox.SecurityScan) => onAnalyze(row.id),
    },
];

const isOpen = (row: Toolbox.SecurityAction) => row.status === 'Pending' || row.status === 'Failed';
const actionButtons = [
    {
        label: i18n.global.t('commons.button.handle'),
        permission: true,
        nodeAdmin: true,
        disabled: (row: Toolbox.SecurityAction) => !isOpen(row),
        click: (row: Toolbox.SecurityAction) => onAction(row, 'execute'),
    },
    {
        label: i18n.global.t('toolbox.security.rollback'),
        permission: true,
        nodeAdmin: true,
        disabled: (row: Toolbox.SecurityAction) => row.status !== 'Success' || row.action === 'kill_process',
        click: (row: Toolbox.SecurityAction) => onAction(row, 'rollback'),
    },
    {
        label: i18n.global.t('toolbox.security.ignore'),
        permission: true,
        nodeAdmin: true,
        disabled: (row: Toolbox.SecurityAction) => !isOpen(row),
        click: (row: Toolbox.SecurityAction) => onAction(row, 'ignore'),
    },
];

onMounted(refresh);
onBeforeUnmount(() => {
    requestID++;
    clearTimeout(timer);
});
</script>

<style scoped lang="scss">
.security-detail {
    padding: 8px 16px;
    white-space: pre-wrap;
    word-break: break-word;
}
</style>
