<template>
    <div v-loading="loading">
        <LayoutContent :title="$t('setting.panel')" :divider="true">
            <template #main>
                <NodeScopeTip />
                <el-form :model="form" :label-position="isMobile ? 'top' : 'left'" label-width="150px">
                    <el-row>
                        <el-col :span="1"><br /></el-col>
                        <el-col :xs="24" :sm="20" :md="15" :lg="12" :xl="12">
                            <el-form-item :label="$t('setting.theme')" prop="theme">
                                <div class="flex justify-center items-center sm:gap-6 gap-2">
                                    <div class="sm:contents hidden">
                                        <el-radio-group @change="onSave('Theme', form.theme)" v-model="form.theme">
                                            <el-radio-button value="light">
                                                <span>{{ $t('setting.light') }}</span>
                                            </el-radio-button>
                                            <el-radio-button value="dark">
                                                <span>{{ $t('setting.dark') }}</span>
                                            </el-radio-button>
                                            <el-radio-button value="auto">
                                                <span>{{ $t('setting.auto') }}</span>
                                            </el-radio-button>
                                        </el-radio-group>
                                    </div>
                                    <div class="sm:hidden block w-32 !h-[33.5px]">
                                        <el-select @change="onSave('Theme', form.theme)" v-model="form.theme">
                                            <el-option key="light" value="light" :label="$t('setting.light')">
                                                {{ $t('setting.light') }}
                                            </el-option>
                                            <el-option key="dark" value="dark" :label="$t('setting.dark')">
                                                {{ $t('setting.dark') }}
                                            </el-option>
                                            <el-option key="auto" value="auto" :label="$t('setting.auto')">
                                                {{ $t('setting.auto') }}
                                            </el-option>
                                        </el-select>
                                    </div>
                                    <div>
                                        <el-button
                                            v-if="isXpackOrEE"
                                            @click="onChangeThemeColor"
                                            icon="Setting"
                                            class="!h-[32px] sm:!h-[33.5px]"
                                        >
                                            <span>{{ $t('container.custom') }}</span>
                                        </el-button>
                                    </div>
                                </div>
                            </el-form-item>

                            <el-form-item :label="$t('setting.colorScheme')">
                                <div class="color-scheme-list">
                                    <div
                                        v-for="item in COLOR_SCHEMES"
                                        :key="item.value"
                                        class="color-scheme-item"
                                        :class="{ 'is-active': colorScheme === item.value }"
                                        @click="onChangeColorScheme(item.value)"
                                    >
                                        <span class="color-scheme-swatch">
                                            <span
                                                v-for="color in item.swatch"
                                                :key="color"
                                                :style="{ background: color }"
                                            />
                                        </span>
                                        <span>{{ $t('setting.colorSchemes.' + item.value) }}</span>
                                    </div>
                                </div>
                                <span class="input-help">{{ $t('setting.colorSchemeHelper') }}</span>
                            </el-form-item>

                            <el-form-item :label="$t('setting.menuTabs')" prop="menuTabs">
                                <el-radio-group @change="onSave('MenuTabs', form.menuTabs)" v-model="form.menuTabs">
                                    <el-radio-button value="Enable">
                                        <span>{{ $t('commons.button.enable') }}</span>
                                    </el-radio-button>
                                    <el-radio-button value="Disable">
                                        <span>{{ $t('commons.button.disable') }}</span>
                                    </el-radio-button>
                                </el-radio-group>
                                <span class="input-help">{{ $t('setting.menuTabsHelper') }}</span>
                            </el-form-item>

                            <el-form-item :label="$t('setting.watermark')" v-if="isXpackOrEE" prop="watermark">
                                <el-radio-group class="w-full" @change="onChangeWatermark" v-model="form.watermarkShow">
                                    <el-radio-button value="Enable">
                                        <span>{{ $t('commons.button.enable') }}</span>
                                    </el-radio-button>
                                    <el-radio-button value="Disable">
                                        <span>{{ $t('commons.button.disable') }}</span>
                                    </el-radio-button>
                                </el-radio-group>
                                <div v-if="form.watermarkShow === 'Enable'">
                                    <div>
                                        <el-button link type="primary" @click="onChangeWatermark">
                                            {{ $t('commons.button.view') }}
                                        </el-button>
                                    </div>
                                </div>
                            </el-form-item>

                            <el-form-item :label="$t('setting.title')" prop="panelName">
                                <el-input disabled v-model="form.panelName">
                                    <template #append>
                                        <el-button icon="Setting" @click="onChangeTitle">
                                            {{ $t('commons.button.set') }}
                                        </el-button>
                                    </template>
                                </el-input>
                            </el-form-item>

                            <el-form-item :label="$t('setting.language')" prop="language">
                                <el-select
                                    class="sm:!w-1/2 !w-full"
                                    @change="onSave('Language', form.language)"
                                    v-model="form.language"
                                >
                                    <el-option
                                        v-for="option in languageOptions"
                                        :key="option.value"
                                        :value="option.value"
                                        :label="option.label"
                                    >
                                        {{ option.label }}
                                    </el-option>
                                </el-select>
                            </el-form-item>

                            <el-form-item :label="$t('setting.sessionTimeout')" prop="sessionTimeout">
                                <el-input disabled v-model.number="form.sessionTimeout">
                                    <template #append>
                                        <el-button @click="onChangeTimeout" icon="Setting">
                                            {{ $t('commons.button.set') }}
                                        </el-button>
                                    </template>
                                </el-input>
                                <span class="input-help">
                                    {{ $t('setting.sessionTimeoutHelper', [form.sessionTimeout]) }}
                                </span>
                            </el-form-item>

                            <el-form-item :label="$t('setting.systemIP')" prop="systemIP">
                                <el-input disabled v-if="form.systemIP" v-model="form.systemIP">
                                    <template #append>
                                        <el-button @click="onChangeSystemIP" icon="Setting">
                                            {{ $t('commons.button.set') }}
                                        </el-button>
                                    </template>
                                </el-input>
                                <el-input disabled v-if="!form.systemIP" v-model="unset">
                                    <template #append>
                                        <el-button @click="onChangeSystemIP" icon="Setting">
                                            {{ $t('commons.button.set') }}
                                        </el-button>
                                    </template>
                                </el-input>
                                <span class="input-help">{{ $t('setting.systemIPHelper') }}</span>
                            </el-form-item>

                            <el-form-item :label="$t('setting.proxy')" prop="proxyShow">
                                <el-input disabled v-model="form.proxyShow">
                                    <template #append>
                                        <el-button @click="onChangeProxy" icon="Setting">
                                            {{ $t('commons.button.set') }}
                                        </el-button>
                                    </template>
                                </el-input>
                            </el-form-item>

                            <el-form-item
                                v-if="!isEnterprise"
                                :label="$t('setting.developerMode')"
                                prop="developerMode"
                            >
                                <el-radio-group
                                    @change="onSave('DeveloperMode', form.developerMode)"
                                    v-model="form.developerMode"
                                >
                                    <el-radio-button value="Enable">
                                        <span>{{ $t('commons.button.enable') }}</span>
                                    </el-radio-button>
                                    <el-radio-button value="Disable">
                                        <span>{{ $t('commons.button.disable') }}</span>
                                    </el-radio-button>
                                </el-radio-group>
                                <span class="input-help">{{ $t('setting.developerModeHelper') }}</span>
                            </el-form-item>

                            <el-form-item :label="$t('setting.menuSetting')">
                                <el-button v-show="!show" @click="onChangeHideMenus" icon="Setting">
                                    {{ $t('commons.button.set') }}
                                </el-button>
                            </el-form-item>

                            <el-form-item :label="$t('setting.panelCache.title')">
                                <el-button v-show="!show" @click="cacheRef.acceptParams()" icon="Setting">
                                    {{ $t('commons.button.set') }}
                                </el-button>
                            </el-form-item>

                            <el-form-item :label="$t('setting.runtimeEnv')" prop="edition">
                                <el-button icon="Setting" @click="onChangeRegion">
                                    {{ runtimeEnvLabel() }}
                                </el-button>
                            </el-form-item>
                        </el-col>
                    </el-row>
                </el-form>
            </template>
        </LayoutContent>

        <PanelName ref="panelNameRef" @search="search()" />
        <SystemIP ref="systemIPRef" @search="search()" />
        <Proxy ref="proxyRef" @search="search()" />
        <Timeout ref="timeoutRef" @search="search()" />
        <HideMenu ref="hideMenuRef" @search="search()" />
        <CacheSettings ref="cacheRef" />
        <ThemeColor ref="themeColorRef" />
        <Watermark ref="watermarkRef" @search="search()" />
        <Edition ref="editionRef" @search="search()" />
    </div>
</template>

<script lang="ts" setup>
import { applyPanelCacheSettings } from '@/utils/panel-cache';
import { ref, reactive } from 'vue';
import { useNodeScopedReload } from '@/composables/useNodeScopedReload';
import NodeScopeTip from '@/views/setting/components/node-scope-tip.vue';
import { ElForm, ElMessageBox } from 'element-plus';
import { getSettingInfo, updateSetting, getSystemAvailable, getAgentSettingInfo } from '@/api/modules/setting';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { useTheme } from '@/global/use-theme';
import { MsgSuccess } from '@/utils/message';
import ThemeColor from '@/views/setting/panel/theme-color/index.vue';
import Watermark from '@/views/setting/panel/watermark/index.vue';
import Edition from '@/views/setting/panel/edition/index.vue';
import Timeout from '@/views/setting/panel/timeout/index.vue';
import PanelName from '@/views/setting/panel/name/index.vue';
import SystemIP from '@/views/setting/panel/systemip/index.vue';
import Proxy from '@/views/setting/panel/proxy/index.vue';
import CacheSettings from '@/views/setting/panel/cache/index.vue';
import HideMenu from '@/views/setting/panel/hidemenu/index.vue';
import { getXpackProxyDocker } from '@/extensions/xpack';
import { loadProxyNodeStatus } from '@/api/modules/proxy-node';
import { getXpackSetting, updateXpackSettingByKey } from '@/utils/xpack';
import { setPrimaryColor } from '@/utils/theme';
import { COLOR_SCHEMES, ColorScheme, loadColorScheme, saveColorScheme } from '@/utils/market-theme';
import { codeEditorThemeStorageKey } from '@/utils/code-editor-theme';
import i18n from '@/lang';
import { isRemotePanelNode } from '@/utils/node';

const {
    docWithRegion,
    globalStore,
    isEnterprise,
    isIntl,
    isMobile,
    isXpackOrEE,
    menuAccordion,
    openMenuTabs,
    themeConfig,
    watermark,
    watermarkShow,
} = useGlobalStore();

const loading = ref(false);

const { switchTheme } = useTheme();

interface ThemeColor {
    light: string;
    dark: string;
    themePredefineColors: {
        light: string[];
        dark: string[];
    };
}

const form = reactive({
    panelName: '',
    theme: '',
    watermark: '',
    watermarkShow: '',
    themeColor: {} as ThemeColor,
    menuTabs: '',
    menuAccordion: '',
    language: '',
    sessionTimeout: 0,
    docSource: 'withByRegion',
    edition: '',
    developerMode: '',
    systemIP: '',

    proxyShow: '',
    proxyUrl: '',
    proxyType: '',
    proxyPort: '',
    proxyUser: '',
    proxyPasswd: '',
    proxyPasswdKeep: '',
    proxyDocker: '',

    hideMenu: '',
});

const show = ref();

const panelNameRef = ref();
const systemIPRef = ref();
const proxyRef = ref();
const timeoutRef = ref();
const hideMenuRef = ref();
const cacheRef = ref();
const watermarkRef = ref();
const themeColorRef = ref();
// Panel color scheme (per browser): four fixed schemes or market-follow.
const colorScheme = ref<ColorScheme>(loadColorScheme());
const onChangeColorScheme = async (value: ColorScheme) => {
    if (colorScheme.value === value) return;
    colorScheme.value = value;
    await saveColorScheme(value);
    MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
};
const editionRef = ref();
const unset = ref(i18n.global.t('setting.unSetting'));

const languageOptions = ref([
    { value: 'zh', label: '中文(简体)' },
    { value: 'zh-Hant', label: '中文(繁體)' },
    ...(!isIntl.value ? [{ value: 'en', label: 'English' }] : []),
    { value: 'ja', label: '日本語' },
    { value: 'pt-BR', label: 'Português (Brasil)' },
    { value: 'ko', label: '한국어' },
    { value: 'ru', label: 'Русский' },
    { value: 'ms', label: 'Bahasa Melayu' },
    { value: 'tr', label: 'Turkish' },
    { value: 'es-ES', label: 'España - Español' },
    { value: 'fa', label: 'فارسی' },
    { value: 'lo', label: 'ພາສາລາວ' },
]);

if (isIntl.value) {
    languageOptions.value.unshift({ value: 'en', label: 'English' });
}

const search = async () => {
    const agentRes = await getAgentSettingInfo();
    form.systemIP = agentRes.data.systemIP;

    const res = await getSettingInfo();
    // On a remote panel node these values describe that node; the browser
    // UI (menu, cache, docs, theme) keeps following the master.
    const applyToUI = !isRemotePanelNode();
    form.theme = res.data.theme;
    form.menuTabs = res.data.menuTabs;
    form.menuAccordion = res.data.menuAccordion || 'Disable';
    form.panelName = res.data.panelName;
    form.language = res.data.language;
    form.sessionTimeout = Number(res.data.sessionTimeout || 0);
    form.docSource = res.data.docSource || 'withByRegion';
    form.edition = res.data.edition;
    if (applyToUI) {
        menuAccordion.value = form.menuAccordion === 'Enable';
        applyPanelCacheSettings(res.data.panelCache);
        docWithRegion.value = form.docSource === 'withByRegion';
        isIntl.value = form.edition === 'intl';
    }

    form.proxyUrl = res.data.proxyUrl;
    form.proxyType = res.data.proxyType;
    form.proxyPort = res.data.proxyPort;
    form.proxyShow = form.proxyUrl ? form.proxyUrl + ':' + form.proxyPort : unset.value;
    if (!form.proxyUrl) {
        loadSubscriptionProxyShow();
    }
    form.proxyUser = res.data.proxyUser;
    form.proxyPasswd = res.data.proxyPasswd;
    form.proxyPasswdKeep = res.data.proxyPasswdKeep;

    form.developerMode = res.data.developerMode;
    form.hideMenu = res.data.hideMenu;

    if (isXpackOrEE.value) {
        const [xpackRes, proxyDockerRes] = await Promise.all([
            getXpackSetting(),
            getXpackProxyDocker().catch(() => null),
        ]);
        if (xpackRes) {
            form.theme = xpackRes.data.theme || themeConfig.value.theme || 'light';
            form.themeColor = JSON.parse(xpackRes.data.themeColor || '{"light":"#b07d12","dark":"#e3b341"}');
            themeConfig.value.themeColor = xpackRes.data.themeColor
                ? xpackRes.data.themeColor
                : '{"light":"#b07d12","dark":"#e3b341"}';
            themeConfig.value.theme = form.theme;
            form.watermark = xpackRes.data.watermark;
            form.watermarkShow = xpackRes.data.watermarkShow;
            try {
                watermark.value = JSON.parse(xpackRes.data.watermark);
            } catch {
                watermark.value = null;
            }
        }
        form.proxyDocker = proxyDockerRes?.data?.proxyDocker || '';
    } else if (applyToUI) {
        themeConfig.value.theme = form.theme;
    }
};

const onChangeTitle = () => {
    panelNameRef.value.acceptParams({ panelName: form.panelName });
};
const onChangeTimeout = () => {
    timeoutRef.value.acceptParams({ sessionTimeout: form.sessionTimeout });
};
const onChangeSystemIP = () => {
    systemIPRef.value.acceptParams({ systemIP: form.systemIP });
};
// A subscription (Clash) proxy is stored separately from the global proxy
// settings, so the global ProxyUrl stays empty; show the subscription state
// instead of "unset" when one is configured.
const loadSubscriptionProxyShow = async () => {
    try {
        const res = await loadProxyNodeStatus();
        const data = res?.data;
        if (!data || !data.subscriptionUrl || form.proxyUrl) {
            return;
        }
        const state = data.running ? i18n.global.t('proxyNode.running') : i18n.global.t('proxyNode.stopped');
        const node = data.selected ? ' / ' + data.selected : '';
        form.proxyShow = `${i18n.global.t('proxyNode.subscriptionType')}${node} (${state})`;
    } catch {
        // keep "unset"
    }
};

const onChangeProxy = () => {
    proxyRef.value.acceptParams({
        url: form.proxyUrl,
        type: form.proxyType,
        port: form.proxyPort,
        user: form.proxyUser,
        passwd: form.proxyPasswd,
        passwdKeep: form.proxyPasswdKeep,
        proxyDocker: form.proxyDocker,
        subscription: !form.proxyUrl,
    });
};

const onChangeHideMenus = () => {
    hideMenuRef.value.acceptParams({
        hideMenu: form.hideMenu,
        menuAccordion: form.menuAccordion,
    });
};

const onChangeRegion = () => {
    editionRef.value.acceptParams({ edition: form.edition, docSource: form.docSource });
};

const runtimeEnvLabel = () => {
    const editionLabel = form.edition === 'cn' ? i18n.global.t('setting.cn') : i18n.global.t('setting.intl');
    const docSourceLabel = i18n.global.t(`setting.${form.docSource || 'withByRegion'}`);
    return `${editionLabel} / ${docSourceLabel}`;
};

const onChangeThemeColor = () => {
    const themeColor: ThemeColor = JSON.parse(themeConfig.value.themeColor);
    themeColorRef.value.acceptParams({ themeColor: themeColor, theme: themeConfig.value.theme });
};

const onChangeWatermark = async () => {
    if (form.watermarkShow === 'Enable') {
        watermarkRef.value.acceptParams(form.watermark);
        return;
    }
    ElMessageBox.confirm(i18n.global.t('setting.watermarkCloseHelper'), i18n.global.t('setting.watermark'), {
        confirmButtonText: i18n.global.t('commons.button.confirm'),
        cancelButtonText: i18n.global.t('commons.button.cancel'),
    })
        .then(async () => {
            loading.value = true;
            await updateXpackSettingByKey('WatermarkShow', 'Disable')
                .then(() => {
                    loading.value = false;
                    watermark.value = null;
                    watermarkShow.value = false;
                    search();
                    MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
                })
                .catch(() => {
                    loading.value = false;
                });
        })
        .catch(() => {
            form.watermarkShow = 'Enable';
        });
};

const handleThemeChange = async (val: string) => {
    localStorage.removeItem(codeEditorThemeStorageKey);
    themeConfig.value.theme = val;
    switchTheme();
    if (isXpackOrEE.value) {
        await updateXpackSettingByKey('Theme', val);
        let color: string;
        const themeColor: ThemeColor = JSON.parse(themeConfig.value.themeColor);
        if (val === 'auto') {
            const prefersDark = window.matchMedia('(prefers-color-scheme: dark)');
            color = prefersDark.matches ? themeColor.dark : themeColor.light;
        } else {
            color = val === 'dark' ? themeColor.dark : themeColor.light;
        }
        themeConfig.value.primary = color;
        setPrimaryColor(color);
    }
};
const onSave = async (key: string, val: any) => {
    loading.value = true;
    let param = {
        key: key,
        value: val + '',
    };
    try {
        await updateSetting(param);
        switch (isRemotePanelNode() ? '' : key) {
            case 'Theme':
                handleThemeChange(val);
                break;
            case 'MenuTabs':
                openMenuTabs.value = val === 'Enable';
                break;
            case 'MenuAccordion':
                menuAccordion.value = val === 'Enable';
                break;
            case 'Language':
                await globalStore.updateLanguage(val);
                location.reload();
                break;
        }
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        search();
    } catch (error) {
        loading.value = false;
        return false;
    }
    loading.value = false;
    return true;
};

// Panel settings follow node switching: reload whenever the selected node
// changes (or the cached page is re-activated on another node).
useNodeScopedReload(() => {
    search();
    getSystemAvailable();
});
</script>

<style scoped lang="scss">
:deep(.el-radio-group) {
    min-width: max-content;
}

.color-scheme-list {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
}

.color-scheme-item {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 32px;
    padding: 0 12px;
    border: 1px solid var(--el-border-color);
    border-radius: 6px;
    font-size: 13px;
    cursor: pointer;
    transition: border-color 0.15s ease;

    &:hover {
        border-color: var(--el-color-primary-light-5);
    }

    &.is-active {
        border-color: var(--el-color-primary);
        color: var(--el-color-primary);
        box-shadow: 0 0 0 1px var(--el-color-primary);
    }
}

.color-scheme-swatch {
    display: inline-flex;
    overflow: hidden;
    width: 16px;
    height: 16px;
    border-radius: 50%;

    span {
        flex: 1;
    }
}
</style>
