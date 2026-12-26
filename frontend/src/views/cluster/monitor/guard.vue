<template>
    <div class="guard" v-loading="loading">
        <el-alert
            v-if="unsupported"
            type="warning"
            :closable="false"
            show-icon
            :title="$t('cluster.guardUnsupported')"
        />
        <template v-else>
            <div class="guard-stats">
                <div v-for="s in stats" :key="s.key" class="guard-stat" :style="{ '--c': s.color }">
                    <div class="guard-stat__label">{{ s.label }}</div>
                    <div class="guard-stat__value">{{ s.value }}</div>
                </div>
            </div>

            <el-alert
                v-if="info.applyError"
                class="mb-3"
                type="error"
                :closable="false"
                show-icon
                :title="$t('cluster.guardApplyError', [info.applyError])"
            />
            <el-alert
                v-else-if="info.sitesLogged === 0"
                class="mb-3"
                type="warning"
                :closable="false"
                show-icon
                :title="$t('cluster.guardNoLogs')"
            />

            <el-row :gutter="12">
                <el-col :xs="24" :lg="7">
                    <el-card shadow="never" class="guard-card">
                        <template #header>
                            <div class="guard-card__head">
                                <span>
                                    {{ $t('cluster.guardTitle') }}
                                    <HelpTip :content="$t('cluster.guardDesc')" />
                                </span>
                                <el-switch v-model="form.enable" :loading="saving" :before-change="beforeToggle" />
                            </div>
                        </template>
                        <el-form label-position="top" :model="form" :disabled="saving">
                            <el-form-item>
                                <template #label>
                                    {{ $t('cluster.guardWindow') }}
                                    <HelpTip :content="$t('cluster.guardWindowHelp')" />
                                </template>
                                <el-input-number v-model="form.window" :min="10" :max="86400" :step="60" />
                                <span class="guard-unit">{{ $t('cluster.guardSeconds') }}</span>
                            </el-form-item>
                            <el-row :gutter="12">
                                <el-col :span="12" v-for="th in thresholds" :key="th.key">
                                    <el-form-item>
                                        <template #label>
                                            {{ th.label }}
                                            <HelpTip :content="th.help + ' · ' + $t('cluster.guardZeroOff')" />
                                        </template>
                                        <el-input-number v-model="form[th.key]" :min="0" :max="th.max" class="w-full" />
                                    </el-form-item>
                                </el-col>
                            </el-row>
                            <el-form-item>
                                <template #label>
                                    {{ $t('cluster.guardBanTime') }}
                                    <HelpTip :content="$t('cluster.guardBanForever')" />
                                </template>
                                <el-input-number v-model="form.banMinutes" :min="0" :max="5256000" :step="60" />
                                <span class="guard-unit">{{ $t('cluster.guardMinutes') }}</span>
                            </el-form-item>
                            <el-form-item>
                                <template #label>
                                    {{ $t('cluster.guardWhitelist') }}
                                    <HelpTip :content="$t('cluster.guardWhitelistHelp')" />
                                </template>
                                <el-input v-model="whitelistText" type="textarea" :rows="3" />
                            </el-form-item>
                            <el-form-item>
                                <template #label>
                                    {{ $t('cluster.guardKeywords') }}
                                    <HelpTip :content="$t('cluster.guardKeywordsHelp')" />
                                </template>
                                <el-input v-model="keywordsText" type="textarea" :rows="3" />
                            </el-form-item>
                            <el-button type="primary" :loading="saving" @click="save()">
                                {{ $t('cluster.guardSave') }}
                            </el-button>
                        </el-form>
                    </el-card>
                </el-col>

                <el-col :xs="24" :lg="17">
                    <el-card shadow="never" class="guard-card">
                        <template #header>
                            <div class="guard-card__head">
                                <span>{{ $t('cluster.guardBanList') }}</span>
                                <div class="guard-tools">
                                    <el-input
                                        v-model="keyword"
                                        clearable
                                        :placeholder="$t('cluster.guardSearch')"
                                        class="p-w-200"
                                    />
                                    <el-button :disabled="!selected.length" @click="unban(selected.map((b) => b.ip))">
                                        {{ $t('cluster.guardUnbanSelected') }}
                                    </el-button>
                                    <el-button type="primary" plain @click="manualOpen = true">
                                        {{ $t('cluster.guardManualBan') }}
                                    </el-button>
                                    <el-button @click="load">{{ $t('commons.button.refresh') }}</el-button>
                                </div>
                            </div>
                        </template>
                        <el-table
                            :data="filtered"
                            max-height="560"
                            :empty-text="$t('cluster.guardEmpty')"
                            @selection-change="(rows: Website.GuardBan[]) => (selected = rows)"
                        >
                            <el-table-column type="selection" width="40" />
                            <el-table-column type="expand" width="32">
                                <template #default="{ row }">
                                    <div class="guard-samples">
                                        <div class="guard-samples__title">{{ $t('cluster.guardColSamples') }}</div>
                                        <code v-for="(s, i) in row.samples" :key="i">{{ s }}</code>
                                        <span v-if="!row.samples || !row.samples.length">-</span>
                                    </div>
                                </template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.guardColIP')" prop="ip" min-width="135">
                                <template #default="{ row }">
                                    <span class="guard-ip">{{ row.ip }}</span>
                                </template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.guardColReason')" min-width="130">
                                <template #default="{ row }">
                                    <el-tag :type="reasonType(row.reason)" size="small" effect="light">
                                        {{ $t('cluster.guardReason_' + row.reason) }}
                                    </el-tag>
                                </template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.guardColLoc')" min-width="110" show-overflow-tooltip>
                                <template #default="{ row }">{{ (isZh ? row.locZh : row.locEn) || '-' }}</template>
                            </el-table-column>
                            <el-table-column
                                :label="$t('cluster.guardColDomain')"
                                prop="domain"
                                min-width="140"
                                show-overflow-tooltip
                            >
                                <template #default="{ row }">{{ row.domain || '-' }}</template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.guardColHits')" prop="hits" width="70" align="right" />
                            <el-table-column :label="$t('cluster.guardColTime')" min-width="110">
                                <template #default="{ row }">{{ fmt(row.bannedAt) }}</template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.guardColExpire')" min-width="110">
                                <template #default="{ row }">
                                    {{ row.expireAt ? fmt(row.expireAt) : $t('cluster.guardForever') }}
                                </template>
                            </el-table-column>
                            <el-table-column width="80" fixed="right">
                                <template #default="{ row }">
                                    <el-button link type="primary" @click="unban([row.ip])">
                                        {{ $t('cluster.guardUnban') }}
                                    </el-button>
                                </template>
                            </el-table-column>
                        </el-table>
                    </el-card>
                </el-col>
            </el-row>
        </template>

        <el-dialog
            v-model="manualOpen"
            class="ls-dark"
            :title="$t('cluster.guardManualBan')"
            width="460px"
            append-to-body
        >
            <el-form label-position="top">
                <el-form-item label="IP">
                    <el-input
                        v-model="manualIPs"
                        type="textarea"
                        :rows="5"
                        :placeholder="$t('cluster.guardManualPlaceholder')"
                    />
                </el-form-item>
                <el-form-item>
                    <template #label>
                        {{ $t('cluster.guardBanTime') }}
                        <HelpTip :content="$t('cluster.guardBanForever')" />
                    </template>
                    <el-input-number v-model="manualMinutes" :min="0" :max="5256000" :step="60" />
                    <span class="guard-unit">{{ $t('cluster.guardMinutes') }}</span>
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
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue';
import { ElMessageBox } from 'element-plus';
import i18n from '@/lang';
import { MsgError, MsgSuccess } from '@/utils/message';
import { Website } from '@/api/interface/website';
import { banWebsiteGuard, getWebsiteGuard, unbanWebsiteGuard, updateWebsiteGuard } from '@/api/modules/website';
import HelpTip from '@/views/live-screen/help-tip.vue';

const props = defineProps<{ node: string; active: boolean }>();

const emptyConfig = (): Website.GuardConfig => ({
    enable: false,
    window: 600,
    maxProbe: 8,
    maxAttack: 3,
    maxRequests: 0,
    banMinutes: 1440,
    whitelist: [],
    keywords: [],
});

const loading = ref(false);
const saving = ref(false);
const unsupported = ref(false);
const info = ref<Website.GuardInfo>({
    config: emptyConfig(),
    bans: [],
    total: 0,
    bannedToday: 0,
    blockedToday: 0,
    sitesLogged: 0,
    applyError: '',
    appliedAt: 0,
});
const form = reactive<Website.GuardConfig>(emptyConfig());
const whitelistText = ref('');
const keywordsText = ref('');
const keyword = ref('');
const selected = ref<Website.GuardBan[]>([]);
const manualOpen = ref(false);
const manualIPs = ref('');
const manualMinutes = ref(1440);

const t = (k: string, args?: any[]) => i18n.global.t(k, args || []);
const isZh = computed(() => String(i18n.global.locale.value).startsWith('zh'));

const thresholds = computed(() => [
    { key: 'maxProbe', label: t('cluster.guardMaxProbe'), help: t('cluster.guardMaxProbeHelp'), max: 100000 },
    { key: 'maxAttack', label: t('cluster.guardMaxAttack'), help: t('cluster.guardMaxAttackHelp'), max: 100000 },
    {
        key: 'maxRequests',
        label: t('cluster.guardMaxRequests'),
        help: t('cluster.guardMaxRequestsHelp'),
        max: 10000000,
    },
]);

const stats = computed(() => [
    { key: 'total', label: t('cluster.guardStatTotal'), value: info.value.total, color: '#f56c6c' },
    { key: 'today', label: t('cluster.guardStatToday'), value: info.value.bannedToday, color: '#e6a23c' },
    { key: 'blocked', label: t('cluster.guardStatBlocked'), value: info.value.blockedToday, color: '#409eff' },
    { key: 'sites', label: t('cluster.guardStatSites'), value: info.value.sitesLogged, color: '#67c23a' },
]);

const filtered = computed(() => {
    const k = keyword.value.trim().toLowerCase();
    if (!k) return info.value.bans;
    return info.value.bans.filter((b) => b.ip.includes(k) || (b.domain || '').toLowerCase().includes(k));
});

const lines = (s: string) =>
    s
        .split(/[\n,，\s]+/)
        .map((x) => x.trim())
        .filter(Boolean);
const manualList = computed(() => lines(manualIPs.value));

const reasonType = (r: string) =>
    ({ attack: 'danger', probe: 'warning', notfound: 'info', flood: 'primary', manual: '' })[r] as any;

const pad = (n: number) => String(n).padStart(2, '0');
const fmt = (sec: number) => {
    const d = new Date(sec * 1000);
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(
        d.getMinutes(),
    )}:${pad(d.getSeconds())}`;
};

const fillForm = (cfg: Website.GuardConfig) => {
    // Agents not upgraded yet still have the 404 rule: saving turns it off.
    Object.assign(form, emptyConfig(), cfg, { maxNotFound: 0 });
    whitelistText.value = (cfg.whitelist || []).join('\n');
    keywordsText.value = (cfg.keywords || []).join('\n');
};

// The form shows what the server has saved. It is filled on the first load
// for a node (whatever triggered it) and after every save; periodic
// refreshes only touch the form while the user has no unsaved edits.
// Before this, the first open of the tab counted as a "silent" refresh, so
// the switch kept its default "off" and pressing Save wrote enable=false.
let formNode = '';
let dirty = false;
watch([form, whitelistText, keywordsText], () => (dirty = true), { deep: true });

let seq = 0;
const load = async (silent = false) => {
    const mySeq = ++seq;
    if (!silent) loading.value = true;
    try {
        const res = await getWebsiteGuard(props.node);
        if (mySeq !== seq) return;
        unsupported.value = false;
        info.value = res.data;
        if (!silent || formNode !== props.node || !dirty) {
            fillForm(res.data.config);
            formNode = props.node;
            // fillForm itself triggers the watcher above.
            await nextTick();
            dirty = false;
        }
    } catch (e: any) {
        if (mySeq !== seq) return;
        // Older agents answer 404 for the new route.
        if (e?.response?.status === 404 || e?.code === 404) unsupported.value = true;
    } finally {
        if (mySeq === seq) loading.value = false;
    }
};

const save = async (override?: Partial<Website.GuardConfig>) => {
    // Never save a form that was not loaded from this node: it would write
    // the defaults (enable=false) over the real rule.
    if (formNode !== props.node) {
        await load();
        return false;
    }
    saving.value = true;
    try {
        await updateWebsiteGuard(
            {
                ...form,
                ...(override || {}),
                whitelist: lines(whitelistText.value),
                keywords: lines(keywordsText.value),
            },
            props.node,
        );
        MsgSuccess(t('commons.msg.operationSuccess'));
        dirty = false;
        await load();
        return true;
    } catch (e: any) {
        if (e?.message) MsgError(e.message);
        return false;
    } finally {
        saving.value = false;
    }
};

// The switch flips only after the server accepted the change.
const beforeToggle = () => save({ enable: !form.enable });

const unban = (ips: string[]) => {
    if (!ips.length) return;
    ElMessageBox.confirm(t('cluster.guardUnbanConfirm', [ips.length]), t('cluster.guardUnban'), {
        confirmButtonText: t('commons.button.confirm'),
        cancelButtonText: t('commons.button.cancel'),
        type: 'warning',
    }).then(async () => {
        await unbanWebsiteGuard({ ips }, props.node);
        MsgSuccess(t('commons.msg.operationSuccess'));
        load(true);
    });
};

const manualBan = async () => {
    saving.value = true;
    try {
        await banWebsiteGuard({ ips: manualList.value, minutes: manualMinutes.value }, props.node);
        MsgSuccess(t('commons.msg.operationSuccess'));
        manualOpen.value = false;
        manualIPs.value = '';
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
    () => [props.active, props.node] as const,
    ([active], prev) => {
        stopTimer();
        if (!active) return;
        const nodeChanged = !prev || prev[1] !== props.node;
        if (nodeChanged) formNode = '';
        // Silent when the form already belongs to this node; load() fills
        // the form anyway on the first open.
        load(formNode === props.node);
        timer = setInterval(() => !document.hidden && load(true), 10000);
    },
    { immediate: true },
);
onBeforeUnmount(stopTimer);
</script>

<style scoped lang="scss">
.guard-stats {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: 12px;
    margin-bottom: 12px;
}
.guard-stat {
    position: relative;
    padding: 14px 16px;
    border-radius: 8px;
    border: 1px solid var(--el-border-color-lighter);
    background: var(--el-bg-color);
    overflow: hidden;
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
        margin-top: 6px;
        font-size: 26px;
        font-weight: 600;
        color: var(--c);
        font-variant-numeric: tabular-nums;
    }
}
.guard-card {
    margin-bottom: 12px;
    &__head {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        flex-wrap: wrap;
    }
}
.guard-tools {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
}
.guard-unit {
    margin-left: 8px;
    color: var(--el-text-color-secondary);
}
.guard-ip {
    font-family: var(--el-font-family-mono, ui-monospace, Menlo, Consolas, monospace);
}
.guard-samples {
    padding: 4px 16px 8px 48px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    &__title {
        font-size: 12px;
        color: var(--el-text-color-secondary);
    }
    code {
        font-size: 12px;
        padding: 2px 6px;
        border-radius: 4px;
        background: var(--el-fill-color-light);
        word-break: break-all;
    }
}
.w-full {
    width: 100%;
}
@media (max-width: 900px) {
    .guard-stats {
        grid-template-columns: repeat(2, minmax(0, 1fr));
    }
}
</style>
