<template>
    <div>
        <div class="flex flex-wrap items-center">
            <div class="flex flex-wrap items-center">
                <!-- Cluster fork: the upstream edition link (社区版 / 专业版 →
                     1panel.cn) is removed; this build is released and
                     updated only from the fork's own GitHub Releases. -->
                <el-link underline="never" type="primary" @click="toForkRepo">brlanweb/1Panel</el-link>
                <el-link underline="never" class="version" type="primary" @click="getVersionLog()">
                    {{ version }}
                </el-link>
                <el-badge
                    is-dot
                    v-if="isAdmin && !isOffline && !isEE"
                    class="-mt-0.5"
                    :hidden="version === 'Waiting' || !hasNewVersion"
                >
                    <el-link class="ml-2" underline="never" type="primary" @click="onLoadUpgradeInfo">
                        {{ $t('commons.button.update') }}
                    </el-link>
                </el-badge>
                <el-tag v-if="version === 'Waiting'" round class="ml-2.5">{{ $t('setting.upgrading') }}</el-tag>
            </div>
        </div>

        <Upgrade ref="upgradeRef" @search="search" />
        <Releases ref="releasesRef" />
    </div>
</template>

<script setup lang="ts">
import { getSettingBaseInfo } from '@/api/modules/setting';
import Upgrade from '@/components/system-upgrade/upgrade/index.vue';
import Releases from '@/components/system-upgrade/releases/index.vue';
import i18n from '@/lang';
import { MsgError, MsgSuccess } from '@/utils/message';
import { onMounted, ref, watch } from 'vue';
import { useGlobalStore } from '@/composables/useGlobalStore';

const { isOffline, isEE, isAdmin, hasNewVersion, currentNode, globalStore } = useGlobalStore();
const upgradeRef = ref();
const releasesRef = ref();

const version = ref<string>('');

const search = async () => {
    const node = currentNode.value;
    const res = await getSettingBaseInfo();
    if (node !== currentNode.value) return;
    version.value = res.data.systemVersion;
};

// The footer lives in the layout and is never remounted: re-read the
// version (and with it the update entry) of the node switched to.
watch(currentNode, () => {
    version.value = '';
    search();
});

const getVersionLog = () => {
    if (isOffline.value) {
        return;
    }
    releasesRef.value.acceptParams();
};

const toForkRepo = () => {
    window.open('https://github.com/brlanweb/1Panel/releases', '_blank', 'noopener,noreferrer');
};

const onLoadUpgradeInfo = async () => {
    const result = await globalStore.checkForUpgrade();
    if (!result) {
        return;
    }
    const { checkError, latestVersion, testVersion } = result.upgradeInfo;
    if (checkError && !latestVersion && !testVersion) {
        MsgError(i18n.global.t('setting.upgradeCheckFailed', [checkError]));
        return;
    }
    if (!result.upgradeVersion) {
        MsgSuccess(i18n.global.t('setting.noUpgrade'));
        return;
    }
    await upgradeRef.value?.acceptParams(result);
};

onMounted(() => {
    search();
});
</script>

<style lang="scss" scoped>
.line-height {
    line-height: 25px;
}
:deep(.el-link__inner) {
    font-weight: 400;
}
.version {
    margin-left: 8px;
    font-size: 14px;
    color: var(--panel-color-primary-light-4);
    text-decoration: none;
    letter-spacing: 0.5px;
    cursor: pointer;
    font-family: auto;
}
</style>
