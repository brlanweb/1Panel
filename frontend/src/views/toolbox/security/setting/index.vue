<template>
    <DrawerPro v-model="visible" :header="$t('commons.button.set')" size="small" @close="visible = false">
        <el-form v-loading="loading" label-position="top" :model="form" @submit.prevent>
            <el-form-item :label="$t('toolbox.security.modelAccount')">
                <el-select v-model="form.accountId" clearable filterable class="w-full">
                    <el-option v-for="item in accounts" :key="item.id" :label="item.name" :value="item.id" />
                </el-select>
                <span class="input-help">{{ $t('toolbox.security.modelAccountHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('toolbox.security.autoAnalyze')">
                <el-switch v-model="form.autoAnalyze" :disabled="!form.accountId" />
                <span class="input-help">{{ $t('toolbox.security.autoAnalyzeHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('toolbox.security.autoActions')">
                <el-checkbox-group v-model="form.autoActions" :disabled="!form.accountId">
                    <el-checkbox v-for="item in autoActions" :key="item" :value="item">
                        {{ $t('toolbox.security.' + item) }}
                    </el-checkbox>
                </el-checkbox-group>
                <span class="input-help">{{ $t('toolbox.security.autoActionsHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('toolbox.security.trustedIPs')">
                <el-input
                    v-model="form.trustedIPs"
                    type="textarea"
                    :rows="4"
                    placeholder="203.0.113.10&#10;198.51.100.0/24"
                />
                <span class="input-help">{{ $t('toolbox.security.trustedIPsHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('toolbox.security.scanInterval')">
                <el-select v-model="form.scanInterval" class="w-full">
                    <el-option :label="$t('toolbox.security.scanOff')" :value="0" />
                    <el-option
                        v-for="item in [1, 6, 12, 24, 168]"
                        :key="item"
                        :label="$t('toolbox.security.everyHours', [item])"
                        :value="item"
                    />
                </el-select>
            </el-form-item>
            <el-form-item :label="$t('toolbox.security.alertMethod')">
                <el-select v-model="form.alertMethods" multiple clearable class="w-full">
                    <el-option
                        v-for="item in alertConfigs"
                        :key="item.id"
                        :label="alertConfigText(item)"
                        :value="String(item.id)"
                    />
                </el-select>
                <span class="input-help">{{ $t('toolbox.security.alertMethodHelper') }}</span>
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button @click="visible = false">{{ $t('commons.button.cancel') }}</el-button>
            <el-button v-permission v-node-admin type="primary" :disabled="loading || !loaded" @click="onSave">
                {{ $t('commons.button.confirm') }}
            </el-button>
        </template>
    </DrawerPro>
</template>

<script lang="ts" setup>
import { reactive, ref } from 'vue';
import i18n from '@/lang';
import { AI } from '@/api/interface/ai';
import { Alert } from '@/api/interface/alert';
import { pageAgentAccounts } from '@/api/modules/ai';
import { ListAlertConfigs } from '@/api/modules/alert';
import { getSecurityConfig, updateSecurityConfig } from '@/api/modules/toolbox';
import { MsgSuccess } from '@/utils/message';
import { getAlertConfigDisplayName } from '@/views/setting/alert/setting/drawer/secret-field';

const autoActions = ['block_ip', 'stop_container', 'quarantine_file'];
const visible = ref(false);
const loading = ref(false);
const loaded = ref(false);
const accounts = ref<AI.AgentAccountItem[]>([]);
const alertConfigs = ref<Alert.AlertConfigInfo[]>([]);
const form = reactive({
    accountId: undefined as number | undefined,
    autoAnalyze: false,
    autoActions: [] as string[],
    trustedIPs: '',
    scanInterval: 0,
    alertMethods: [] as string[],
});

// The stored title is a translation key, so the label is built like on the
// alert pages: the channel's own name, if it has one, and its type.
const alertConfigText = (item: Alert.AlertConfigInfo) => {
    const type = i18n.global.t(`xpack.alert.${item.type === 'email' ? 'mail' : item.type}`);
    try {
        const name = getAlertConfigDisplayName(item.type, JSON.parse(item.config || '{}'));
        return name ? `${name} (${type})` : type;
    } catch {
        return type;
    }
};

const acceptParams = async () => {
    visible.value = true;
    loading.value = true;
    loaded.value = false;
    try {
        const [config, accountPage, alerts] = await Promise.all([
            getSecurityConfig(),
            pageAgentAccounts({ page: 1, pageSize: 500, provider: '', name: '', textOnly: true }),
            ListAlertConfigs({ excludeTypes: ['common'] }),
        ]);
        accounts.value = accountPage.data.items || [];
        alertConfigs.value = alerts.data || [];
        form.accountId = config.data.accountId || undefined;
        form.autoAnalyze = config.data.autoAnalyze;
        form.autoActions = config.data.autoActions || [];
        form.trustedIPs = (config.data.trustedIps || []).join('\n');
        form.scanInterval = config.data.scanInterval;
        form.alertMethods = config.data.alertMethod ? config.data.alertMethod.split(',') : [];
        loaded.value = true;
    } finally {
        loading.value = false;
    }
};

const onSave = async () => {
    loading.value = true;
    try {
        await updateSecurityConfig({
            accountId: form.accountId || 0,
            autoAnalyze: !!form.accountId && form.autoAnalyze,
            autoActions: form.accountId ? form.autoActions : [],
            trustedIps: form.trustedIPs.split(/[\s,]+/).filter(Boolean),
            scanInterval: form.scanInterval,
            alertMethod: form.alertMethods.join(','),
            language: i18n.global.locale.value,
        });
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        visible.value = false;
    } finally {
        loading.value = false;
    }
};

defineExpose({ acceptParams });
</script>
