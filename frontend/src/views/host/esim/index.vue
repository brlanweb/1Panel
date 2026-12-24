<template>
    <div>
        <LayoutContent v-loading="loading" :title="$t('menu.esim')">
            <template #leftToolBar>
                <el-button type="primary" @click="openForm()">{{ $t('esim.add') }}</el-button>
                <el-button :disabled="!accounts.length" :loading="refreshingAll" @click="refreshAll">
                    {{ $t('esim.refreshAll') }}
                </el-button>
            </template>
            <template #main>
                <el-empty v-if="!loading && !accounts.length" :description="$t('esim.empty')" />
                <div v-else class="esim-grid">
                    <EsimCard
                        v-for="item in accounts"
                        :key="item.id"
                        :account="item"
                        :refreshing="refreshing.has(item.id)"
                        :error="errors[item.id]"
                        @login="openLogin(item)"
                        @refresh="refresh(item)"
                        @edit="openForm(item)"
                        @delete="remove(item)"
                    />
                </div>
            </template>
        </LayoutContent>

        <DialogPro v-model="formVisible" :title="form.id ? $t('esim.edit') : $t('esim.add')" size="small">
            <el-form ref="formRef" :model="form" :rules="formRules" label-position="top" @submit.prevent>
                <el-form-item :label="$t('esim.name')" prop="name">
                    <el-input v-model.trim="form.name" maxlength="64" />
                </el-form-item>
                <el-form-item :label="$t('esim.mobile')" prop="mobile">
                    <el-input v-model.trim="form.mobile" maxlength="12" autocomplete="off" />
                </el-form-item>
                <el-form-item :label="$t('esim.password')" prop="password">
                    <el-input
                        v-model="form.password"
                        type="password"
                        show-password
                        autocomplete="new-password"
                        :placeholder="form.id ? $t('esim.passwordKeep') : ''"
                    />
                    <span class="input-help">{{ $t('esim.passwordHelper') }}</span>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="formVisible = false">{{ $t('commons.button.cancel') }}</el-button>
                <el-button type="primary" :loading="saving" @click="save">{{ $t('commons.button.save') }}</el-button>
            </template>
        </DialogPro>

        <DialogPro v-model="loginVisible" :title="$t('esim.loginTitle', [loginAccount?.name])" size="mini">
            <el-form label-position="top" @submit.prevent>
                <el-form-item :label="$t('esim.captcha')" :error="loginError">
                    <div class="captcha-row">
                        <el-input
                            ref="codeRef"
                            v-model.trim="verifyCode"
                            maxlength="8"
                            autocomplete="off"
                            @keyup.enter="submitLogin"
                        />
                        <div class="captcha-image" v-loading="captchaLoading" @click="loadCaptcha">
                            <img v-if="captchaImage" :src="captchaImage" :alt="$t('esim.captcha')" />
                            <span v-else>{{ $t(captchaLoading ? 'esim.captchaLoading' : 'esim.captchaRetry') }}</span>
                        </div>
                    </div>
                    <span class="input-help">{{ $t('esim.captchaHelper') }}</span>
                </el-form-item>
            </el-form>
            <template #footer>
                <el-button @click="loginVisible = false">{{ $t('commons.button.cancel') }}</el-button>
                <el-button type="primary" :loading="loggingIn" :disabled="!captchaImage" @click="submitLogin">
                    {{ $t('esim.login') }}
                </el-button>
            </template>
        </DialogPro>
    </div>
</template>

<script lang="ts" setup>
import { computed, nextTick, onMounted, reactive, ref } from 'vue';
import { ElMessageBox } from 'element-plus';
import type { FormInstance } from 'element-plus';
import i18n from '@/lang';
import { Rules } from '@/global/form-rules';
import { MsgSuccess } from '@/utils/message';
import {
    createEsim,
    deleteEsim,
    Esim,
    listEsim,
    loadEsimCaptcha,
    loginEsim,
    refreshEsim,
    updateEsim,
} from '@/api/modules/esim';
import EsimCard from './card.vue';

defineOptions({ name: 'Esim' });

const loading = ref(false);
const accounts = ref<Esim.Info[]>([]);
const refreshing = reactive(new Set<number>());
const refreshingAll = ref(false);
const errors = reactive<Record<number, string>>({});

const formVisible = ref(false);
const saving = ref(false);
const formRef = ref<FormInstance>();
const form = reactive<Esim.Form>({ id: undefined, name: '', mobile: '', password: '' });
const formRules = computed(() => ({
    name: [Rules.requiredInput],
    mobile: [Rules.requiredInput],
    password: form.id ? [] : [Rules.requiredInput],
}));

const loginVisible = ref(false);
const loginAccount = ref<Esim.Info>();
const verifyCode = ref('');
const captchaImage = ref('');
const captchaLoading = ref(false);
const loggingIn = ref(false);
const loginError = ref('');
const codeRef = ref();

const reasonText = (result: Esim.Result) => {
    const key = {
        expired: 'esim.reasonExpired',
        rejected: 'esim.reasonRejected',
        network: 'esim.reasonNetwork',
        captchaExpired: 'esim.reasonCaptchaExpired',
        changePassword: 'esim.reasonChangePassword',
        wrongPassword: 'esim.reasonWrongPassword',
    }[result.reason as string];
    const text = key ? i18n.global.t(key) : '';
    return result.message ? `${text}: ${result.message}` : text;
};

const apply = (account: Esim.Info) => {
    const index = accounts.value.findIndex((item) => item.id === account.id);
    if (index >= 0) {
        accounts.value[index] = account;
    }
};

const loadList = async () => {
    const res = await listEsim();
    accounts.value = res.data || [];
};

const refresh = async (item: Esim.Info) => {
    if (refreshing.has(item.id)) return;
    refreshing.add(item.id);
    delete errors[item.id];
    try {
        const { data } = await refreshEsim(item.id);
        apply(data.account);
        // An expired login is already shown by the card's status.
        if (!data.success && data.reason !== 'expired') {
            errors[item.id] = reasonText(data);
        }
    } catch (error: any) {
        errors[item.id] = error?.message || i18n.global.t('esim.reasonNetwork');
    } finally {
        refreshing.delete(item.id);
    }
};

// One number after another, and only those with a saved login: numbers that
// need a captcha wait for the user to click their own card.
const refreshAll = async () => {
    if (refreshingAll.value) return;
    refreshingAll.value = true;
    try {
        for (const item of accounts.value.filter((account) => account.status === 'online')) {
            await refresh(item);
        }
    } finally {
        refreshingAll.value = false;
    }
};

const openForm = (item?: Esim.Info) => {
    Object.assign(form, { id: item?.id, name: item?.name || '', mobile: item?.mobile || '', password: '' });
    formVisible.value = true;
    nextTick(() => formRef.value?.clearValidate());
};

const save = async () => {
    if (!(await formRef.value?.validate().catch(() => false))) return;
    saving.value = true;
    try {
        if (form.id) {
            await updateEsim({ ...form });
            formVisible.value = false;
            MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
            await loadList();
        } else {
            const { data } = await createEsim({ ...form });
            formVisible.value = false;
            await loadList();
            openLogin(data);
        }
    } catch {
        // The request layer has shown the error.
    } finally {
        saving.value = false;
    }
};

const loadCaptcha = async () => {
    const id = loginAccount.value?.id;
    if (!id || captchaLoading.value || loggingIn.value) return;
    captchaLoading.value = true;
    captchaImage.value = '';
    verifyCode.value = '';
    let image = '';
    try {
        image = (await loadEsimCaptcha(id)).data.image;
    } catch {
        // The picture area offers a retry.
    } finally {
        captchaLoading.value = false;
    }
    if (loginAccount.value?.id !== id) {
        // Another card was opened meanwhile; its own picture is still missing.
        if (loginVisible.value) loadCaptcha();
        return;
    }
    captchaImage.value = image;
    nextTick(() => codeRef.value?.focus());
};

const openLogin = (item: Esim.Info) => {
    loginAccount.value = item;
    loginError.value = '';
    captchaImage.value = '';
    loginVisible.value = true;
    loadCaptcha();
};

const submitLogin = async () => {
    const account = loginAccount.value;
    if (!account || loggingIn.value || !captchaImage.value) return;
    if (!verifyCode.value) {
        loginError.value = i18n.global.t('esim.captchaRequired');
        return;
    }
    loggingIn.value = true;
    loginError.value = '';
    let result: Esim.Result | undefined;
    try {
        result = (await loginEsim(account.id, verifyCode.value)).data;
    } catch {
        // The request layer has shown the error.
    } finally {
        loggingIn.value = false;
    }
    if (result) {
        apply(result.account);
        delete errors[account.id];
        // Logged in, even if the first query failed: the card can refresh.
        if (result.success || result.account.status === 'online') {
            if (loginAccount.value?.id === account.id) loginVisible.value = false;
            if (result.success) {
                MsgSuccess(i18n.global.t('esim.loginSuccess'));
            } else {
                errors[account.id] = reasonText(result);
            }
            return;
        }
        loginError.value = reasonText(result);
    }
    // The site accepts each picture once.
    loadCaptcha();
};

const remove = async (item: Esim.Info) => {
    try {
        await ElMessageBox.confirm(
            i18n.global.t('esim.deleteConfirm', [item.name]),
            i18n.global.t('commons.button.delete'),
            {
                confirmButtonText: i18n.global.t('commons.button.confirm'),
                cancelButtonText: i18n.global.t('commons.button.cancel'),
                type: 'warning',
            },
        );
        await deleteEsim(item.id);
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        await loadList();
    } catch {
        // Cancelled, or the request layer has shown the error.
    }
};

onMounted(async () => {
    loading.value = true;
    try {
        await loadList();
    } catch {
        return;
    } finally {
        loading.value = false;
    }
    refreshAll();
});
</script>

<style lang="scss" scoped>
.esim-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
    gap: 16px;
}

.captcha-row {
    display: flex;
    gap: 12px;
    width: 100%;
}

.captcha-image {
    display: flex;
    flex: 0 0 110px;
    align-items: center;
    justify-content: center;
    height: 32px;
    overflow: hidden;
    font-size: 12px;
    line-height: 1.2;
    text-align: center;
    color: var(--el-text-color-secondary);
    cursor: pointer;
    border: 1px solid var(--el-border-color);
    border-radius: 4px;

    img {
        height: 100%;
    }
}
</style>
