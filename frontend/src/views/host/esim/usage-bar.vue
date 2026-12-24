<template>
    <div>
        <div class="usage-label">
            <span>{{ usage.key ? $t('esim.usage.' + usage.key) : usage.name }}</span>
            <span>
                <strong>{{ $t('esim.remain', [formatAmount(usage)]) }}</strong>
                <span v-if="hasTotal" class="usage-total">
                    {{ $t('esim.total', [formatAmount({ ...usage, remain: usage.total })]) }}
                </span>
            </span>
        </div>
        <el-progress v-if="hasTotal" :percentage="percent" :status="status" :stroke-width="8" :show-text="false" />
    </div>
</template>

<script lang="ts" setup>
import { computed } from 'vue';
import type { Esim } from '@/api/modules/esim';
import { formatAmount } from './format';

const props = defineProps<{ usage: Esim.Usage }>();

const hasTotal = computed(() => !props.usage.unlimited && props.usage.total > 0);
const percent = computed(() => Math.min(100, Math.max(0, (props.usage.remain / props.usage.total) * 100)));
const status = computed(() => {
    if (percent.value <= 10) return 'exception';
    return percent.value <= 30 ? 'warning' : 'success';
});
</script>

<style lang="scss" scoped>
.usage-label {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 8px;
    justify-content: space-between;
    margin-bottom: 6px;
    font-size: 13px;
}

.usage-total {
    margin-left: 4px;
    font-size: 12px;
    color: var(--el-text-color-secondary);
}
</style>
