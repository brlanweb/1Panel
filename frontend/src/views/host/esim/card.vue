<template>
    <div class="esim-card" v-loading="refreshing">
        <div class="esim-head">
            <div class="esim-title">
                <div class="esim-name" :title="account.name">{{ account.name }}</div>
                <div class="esim-mobile">{{ account.mobile }}</div>
            </div>
            <el-tag :type="status.type" effect="light" round>{{ $t(status.text) }}</el-tag>
        </div>

        <div v-if="error" class="esim-error">{{ error }}</div>

        <div class="esim-body">
            <template v-if="snapshot">
                <div v-if="account.status !== 'online'" class="esim-hint">{{ $t('esim.staleData') }}</div>

                <div class="esim-balance">
                    <span>{{ $t('esim.balance') }}</span>
                    <strong v-if="snapshot.balance">{{ snapshot.balance }}</strong>
                    <el-tooltip v-else :content="$t('esim.balanceHelper')" placement="top">
                        <span class="esim-muted">{{ $t('esim.balanceNone') }}</span>
                    </el-tooltip>
                </div>

                <div v-if="!snapshot.bundles.length" class="esim-hint">{{ $t('esim.noBundle') }}</div>
                <div v-for="(bundle, index) in snapshot.bundles" :key="index" class="esim-bundle">
                    <div class="esim-bundle-name">{{ bundle.name || bundle.code }}</div>
                    <div class="esim-meta">
                        <span v-if="bundle.expireAt">{{ $t('esim.expireAt', [bundle.expireAt]) }}</span>
                        <span v-if="Number(bundle.total) > 1">
                            {{ $t('esim.cycles', [bundle.total, bundle.used, bundle.remain]) }}
                        </span>
                    </div>
                    <UsageBar v-for="item in bundle.data" :key="item.key" :usage="item" />
                    <div v-if="bundle.others.length" class="esim-others">
                        <div v-for="item in bundle.others" :key="item.key" class="esim-other">
                            <span class="esim-muted">{{ $t('esim.usage.' + item.key) }}</span>
                            <span>{{ formatAmount(item) }}</span>
                        </div>
                    </div>
                </div>

                <div v-if="snapshot.addons.length" class="esim-bundle">
                    <div class="esim-bundle-name">{{ $t('esim.addons') }}</div>
                    <div v-for="(addon, index) in snapshot.addons" :key="index" class="esim-addon">
                        <div class="esim-meta">
                            <span>{{ addon.name || $t('esim.addons') }}</span>
                            <span v-if="addon.expireAt">{{ $t('esim.expireAt', [addon.expireAt]) }}</span>
                        </div>
                        <UsageBar v-for="(item, i) in addon.items" :key="i" :usage="item" />
                    </div>
                </div>
            </template>
            <div v-else class="esim-placeholder">{{ $t('esim.noData') }}</div>
        </div>

        <div class="esim-foot">
            <span class="esim-muted">
                {{ account.lastSyncAt ? $t('esim.lastSync', [dateFormatSimpleWithSecond(account.lastSyncAt)]) : '' }}
            </span>
            <div class="esim-actions">
                <el-button v-if="account.status === 'online'" link type="primary" @click="emit('refresh')">
                    {{ $t('commons.button.refresh') }}
                </el-button>
                <el-button v-else link type="primary" @click="emit('login')">
                    {{ $t(account.status === 'new' ? 'esim.login' : 'esim.relogin') }}
                </el-button>
                <el-button link type="primary" @click="emit('edit')">{{ $t('commons.button.edit') }}</el-button>
                <el-button link type="danger" @click="emit('delete')">{{ $t('commons.button.delete') }}</el-button>
            </div>
        </div>
    </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { Esim } from '@/api/modules/esim';
import { dateFormatSimpleWithSecond } from '@/utils/date';
import UsageBar from './usage-bar.vue';
import { formatAmount } from './format';

const props = defineProps<{ account: Esim.Info; refreshing: boolean; error?: string }>();
const emit = defineEmits<{ login: []; refresh: []; edit: []; delete: [] }>();

const snapshot = computed(() => props.account.snapshot);
const status = computed(() => {
    switch (props.account.status) {
        case 'online':
            return { type: 'success' as const, text: 'esim.statusOnline' };
        case 'expired':
            return { type: 'warning' as const, text: 'esim.statusExpired' };
        default:
            return { type: 'info' as const, text: 'esim.statusNew' };
    }
});
</script>

<style lang="scss" scoped>
.esim-card {
    display: flex;
    flex-direction: column;
    padding: 18px;
    background: var(--el-bg-color);
    border: 1px solid var(--el-border-color-light);
    border-radius: 10px;
    transition: box-shadow 0.2s;

    &:hover {
        box-shadow: var(--el-box-shadow-light);
    }
}

.esim-head,
.esim-balance,
.esim-foot,
.esim-meta,
.esim-other {
    display: flex;
    gap: 8px;
    align-items: center;
    justify-content: space-between;
}

.esim-title {
    min-width: 0;
}

.esim-name {
    overflow: hidden;
    font-size: 16px;
    font-weight: 600;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.esim-mobile,
.esim-meta,
.esim-muted,
.esim-hint {
    font-size: 12px;
    color: var(--el-text-color-secondary);
}

.esim-meta {
    flex-wrap: wrap;
}

.esim-error {
    padding: 6px 10px;
    margin-top: 12px;
    font-size: 12px;
    color: var(--el-color-danger);
    word-break: break-word;
    background: var(--el-color-danger-light-9);
    border-radius: 6px;
}

.esim-body {
    display: flex;
    flex: 1;
    flex-direction: column;
    gap: 14px;
    margin: 16px 0;
}

.esim-balance {
    padding: 10px 12px;
    background: var(--el-fill-color-light);
    border-radius: 8px;

    strong {
        font-size: 18px;
    }
}

.esim-bundle {
    display: flex;
    flex-direction: column;
    gap: 10px;
}

.esim-bundle-name {
    font-weight: 600;
}

.esim-addon {
    display: flex;
    flex-direction: column;
    gap: 8px;
}

.esim-others {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
}

.esim-placeholder {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    min-height: 140px;
    font-size: 13px;
    color: var(--el-text-color-placeholder);
}

.esim-foot {
    flex-wrap: wrap;
    padding-top: 12px;
    border-top: 1px solid var(--el-border-color-lighter);
}

.esim-actions {
    margin-left: auto;
}
</style>
