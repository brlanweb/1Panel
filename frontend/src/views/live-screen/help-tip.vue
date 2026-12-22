<template>
    <el-tooltip placement="top">
        <template #content>
            <div class="help-tip__text">{{ content }}</div>
        </template>
        <el-icon class="help-tip" tabindex="0"><QuestionFilled /></el-icon>
    </el-tooltip>
</template>

<script lang="ts" setup>
import { QuestionFilled } from '@element-plus/icons-vue';

defineOptions({ name: 'HelpTip' });
defineProps({ content: { type: String, required: true } });
</script>

<style scoped lang="scss">
.help-tip {
    margin-left: 4px;
    font-size: 14px;
    vertical-align: -2px;
    color: var(--el-text-color-secondary);
    cursor: help;
    outline: none;

    &:hover,
    &:focus-visible {
        color: var(--el-color-primary);
    }
}

.help-tip__text {
    max-width: 320px;
    line-height: 1.6;
}
</style>
