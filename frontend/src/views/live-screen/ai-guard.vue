<template>
    <div v-loading="loading" class="aig">
        <div class="aig-stats">
            <div v-for="s in stats" :key="s.key" class="aig-stat" :style="{ '--c': s.color }">
                <div class="aig-stat__label">{{ s.label }}</div>
                <div class="aig-stat__value">{{ s.value }}</div>
            </div>
        </div>

        <el-card shadow="never">
            <template #header>
                <div class="aig-head">
                    <span>
                        {{ $t('liveScreen.aiBlockList') }}
                        <HelpTip :content="$t('liveScreen.aiGuardDesc')" />
                    </span>
                    <div class="aig-tools">
                        <el-button :disabled="!selected.length" @click="unban(selected)">
                            {{ $t('cluster.guardUnbanSelected') }}
                        </el-button>
                        <el-button type="primary" plain @click="manualOpen = true">
                            {{ $t('liveScreen.manualBlock') }}
                        </el-button>
                        <el-button @click="load()">{{ $t('commons.button.refresh') }}</el-button>
                    </div>
                </div>
            </template>
            <el-table
                :data="info.bans"
                max-height="560"
                :empty-text="$t('cluster.guardEmpty')"
                @selection-change="(rows: Compute.GuardBan[]) => (selected = rows)"
            >
                <el-table-column type="selection" width="40" />
                <el-table-column :label="$t('liveScreen.colTarget')" min-width="170">
                    <template #default="{ row }">
                        <el-tag size="small" :type="row.kind === 'key' ? 'warning' : 'info'" class="mr-1">
                            {{ row.kind === 'key' ? 'KEY' : 'IP' }}
                        </el-tag>
                        <span class="aig-target">{{ row.target }}</span>
                    </template>
                </el-table-column>
                <el-table-column :label="$t('cluster.guardColReason')" min-width="130">
                    <template #default="{ row }">
                        <el-tag size="small" :type="reasonType(row.reason)" effect="light">
                            {{ $t('liveScreen.reason_' + row.reason) }}
                        </el-tag>
                    </template>
                </el-table-column>
                <el-table-column :label="$t('liveScreen.colModel')" min-width="120" show-overflow-tooltip>
                    <template #default="{ row }">{{ row.model || '-' }}</template>
                </el-table-column>
                <el-table-column :label="$t('cluster.guardColLoc')" min-width="110" show-overflow-tooltip>
                    <template #default="{ row }">{{ (isZh ? row.locZh : row.locEn) || '-' }}</template>
                </el-table-column>
                <el-table-column :label="$t('cluster.guardColHits')" prop="hits" width="80" align="right" />
                <el-table-column :label="$t('liveScreen.refused')" prop="blocked" width="80" align="right" />
                <el-table-column :label="$t('cluster.guardColExpire')" min-width="110">
                    <template #default="{ row }">
                        {{ row.expireAt ? fmt(row.expireAt) : $t('cluster.guardForever') }}
                    </template>
                </el-table-column>
                <el-table-column width="80" fixed="right">
                    <template #default="{ row }">
                        <el-button link type="primary" @click="unban([row])">
                            {{ $t('cluster.guardUnban') }}
                        </el-button>
                    </template>
                </el-table-column>
            </el-table>
        </el-card>

        <el-dialog
            v-model="manualOpen"
            class="ls-dark"
            :title="$t('liveScreen.manualBlock')"
            width="460px"
            append-to-body
        >
            <el-form label-position="top">
                <el-form-item :label="$t('liveScreen.blockKind')">
                    <el-radio-group v-model="manualKind">
                        <el-radio-button value="ip">IP</el-radio-button>
                        <el-radio-button value="key">{{ $t('liveScreen.keyName') }}</el-radio-button>
                    </el-radio-group>
                </el-form-item>
                <el-form-item :label="manualKind === 'ip' ? 'IP / CIDR' : $t('liveScreen.keyName')">
                    <el-input v-model="manualTargets" type="textarea" :rows="4" />
                </el-form-item>
                <el-form-item>
                    <template #label>
                        {{ $t('cluster.guardBanTime') }}
                        <HelpTip :content="$t('cluster.guardBanForever')" />
                    </template>
                    <el-input-number v-model="manualMinutes" :min="0" :max="5256000" :step="30" />
                    <span class="aig-unit">{{ $t('cluster.guardMinutes') }}</span>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="manualOpen = false">{{ $t('commons.button.cancel') }}</el-button>
                <el-button type="primary" :loading="saving" :disabled="!manualList.length" @click="manualBan">
                    {{ $t('commons.button.confirm') }}
                </el-button>
            </template>
        </el-dialog>
    </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import i18n from '@/lang';
import { MsgSuccess } from '@/utils/message';
import { Compute } from '@/api/interface/compute';
import { banComputeGuard, getComputeGuard, unbanComputeGuard } from '@/api/modules/compute';
import HelpTip from './help-tip.vue';

const props = defineProps<{ active: boolean }>();
const t = (k: string, args?: any[]) => i18n.global.t(k, args || []);
const isZh = computed(() => String(i18n.global.locale.value).startsWith('zh'));

const loading = ref(false);
const saving = ref(false);
const info = ref<Compute.GuardInfo>({ bans: [], total: 0, bannedToday: 0, blockedToday: 0 });
const selected = ref<Compute.GuardBan[]>([]);
const manualOpen = ref(false);
const manualKind = ref<'ip' | 'key'>('ip');
const manualTargets = ref('');
const manualMinutes = ref(60);

const lines = (s: string) =>
    s
        .split(/[\n,，\s]+/)
        .map((x) => x.trim())
        .filter(Boolean);
const manualList = computed(() => lines(manualTargets.value));

const stats = computed(() => [
    { key: 'total', label: t('liveScreen.blockedNow'), value: info.value.total, color: '#f56c6c' },
    { key: 'today', label: t('cluster.guardStatToday'), value: info.value.bannedToday, color: '#e6a23c' },
    { key: 'refused', label: t('liveScreen.refused'), value: info.value.blockedToday, color: '#409eff' },
]);

const reasonType = (r: string) =>
    ({ authfail: 'danger', requests: 'warning', failures: 'warning', tokens: 'primary', manual: 'info' })[r] as any;
const pad = (n: number) => String(n).padStart(2, '0');
const fmt = (sec: number) => {
    const d = new Date(sec * 1000);
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
};

let seq = 0;
const load = async (silent = false) => {
    const my = ++seq;
    if (!silent) loading.value = true;
    try {
        const res = await getComputeGuard();
        if (my !== seq) return;
        info.value = { ...res.data, bans: res.data.bans || [] };
    } finally {
        if (my === seq) loading.value = false;
    }
};

const unban = (rows: Compute.GuardBan[]) => {
    if (!rows.length) return;
    ElMessageBox.confirm(t('cluster.guardUnbanConfirm', [rows.length]), t('cluster.guardUnban'), {
        confirmButtonText: t('commons.button.confirm'),
        cancelButtonText: t('commons.button.cancel'),
        type: 'warning',
    }).then(async () => {
        await unbanComputeGuard(rows.map((r) => ({ kind: r.kind, target: r.target })));
        MsgSuccess(t('commons.msg.operationSuccess'));
        load(true);
    });
};

const manualBan = async () => {
    saving.value = true;
    try {
        await banComputeGuard({ kind: manualKind.value, targets: manualList.value, minutes: manualMinutes.value });
        MsgSuccess(t('commons.msg.operationSuccess'));
        manualOpen.value = false;
        manualTargets.value = '';
        load(true);
    } finally {
        saving.value = false;
    }
};

let timer: ReturnType<typeof setInterval> | undefined;
const stopTimer = () => {
    if (timer) clearInterval(timer);
    timer = undefined;
};
watch(
    () => props.active,
    (active) => {
        stopTimer();
        if (!active) return;
        load(true);
        timer = setInterval(() => !document.hidden && load(true), 10000);
    },
    { immediate: true },
);
onBeforeUnmount(stopTimer);
</script>

<style scoped lang="scss">
.aig-stats {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 12px;
    margin-bottom: 12px;
}
.aig-stat {
    position: relative;
    padding: 14px 16px;
    overflow: hidden;
    background: var(--panel-main-bg-color-10, var(--el-bg-color));
    border: 1px solid var(--el-border-color-lighter);
    border-radius: 8px;

    &::before {
        content: '';
        position: absolute;
        left: 0;
        top: 0;
        bottom: 0;
        width: 3px;
        background: var(--c);
    }

    &__label {
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }

    &__value {
        margin-top: 4px;
        font-size: 24px;
        font-weight: 700;
        color: var(--c);
    }
}
.aig-head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
}
.aig-tools {
    display: flex;
    gap: 8px;
}
.aig-unit {
    margin-left: 8px;
    color: var(--el-text-color-secondary);
}
.aig-target {
    font-family: var(--el-font-family-mono, ui-monospace, Menlo, Consolas, monospace);
}
.mr-1 {
    margin-right: 4px;
}
</style>
