<template>
    <el-alert
        v-if="isRemotePanelNode()"
        class="node-scope-tip"
        type="warning"
        :closable="false"
        show-icon
        :title="$t('cluster.nodeSettingScope', [currentNode])"
    />
</template>

<script setup lang="ts">
import { useGlobalStore } from '@/composables/useGlobalStore';
import { isRemotePanelNode } from '@/utils/node';

const { currentNode } = useGlobalStore();
</script>

<style scoped>
.node-scope-tip {
    margin-bottom: 16px;
}
</style>
