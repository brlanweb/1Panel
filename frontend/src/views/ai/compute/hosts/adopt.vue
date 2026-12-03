<template>
    <DialogPro v-model="visible" :title="$t('compute.inst.adopt')" size="small" @close="visible = false">
        <el-alert type="info" :closable="false" show-icon class="mb-3" :title="$t('compute.inst.adoptHelper')" />
        <el-form v-loading="loading" :model="form" label-position="top">
            <el-form-item :label="$t('compute.inst.name')">
                <el-input v-model="form.name" />
            </el-form-item>
            <el-form-item :label="$t('compute.inst.pool')">
                <el-select v-model="form.poolId" clearable filterable class="w-full" @change="onPoolChange">
                    <el-option v-for="p in pools" :key="p.id" :label="`${p.name} (${p.servedName})`" :value="p.id" />
                </el-select>
                <span class="input-help">{{ $t('compute.inst.poolHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('compute.servedName')">
                <el-input v-model="form.servedName" :disabled="!!form.poolId" />
                <span class="input-help">{{ $t('compute.inst.servedHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('compute.inst.upstreamModel')">
                <el-input v-model="form.upstreamModel" :placeholder="form.servedName" clearable />
                <span class="input-help">{{ $t('compute.inst.upstreamModelHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('compute.inst.workers')">
                <el-select v-model="form.workerHostIds" multiple clearable class="w-full">
                    <el-option v-for="h in others" :key="h.id" :label="h.name" :value="h.id" />
                </el-select>
                <span class="input-help">{{ $t('compute.inst.workersHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('compute.inst.apiKey')">
                <el-input v-model="form.apiKey" type="password" show-password />
                <span class="input-help">{{ $t('compute.inst.apiKeyHelper') }}</span>
            </el-form-item>
        </el-form>
        <template #footer>
            <el-button @click="visible = false">{{ $t('commons.button.cancel') }}</el-button>
            <el-button type="primary" :disabled="loading || !form.servedName" @click="onSubmit">
                {{ $t('commons.button.confirm') }}
            </el-button>
        </template>
    </DialogPro>
</template>

<script lang="ts" setup>
import { computed, reactive, ref } from 'vue';
import { Compute } from '@/api/interface/compute';
import { adoptComputeInstance, listComputePools } from '@/api/modules/compute';
import { MsgSuccess } from '@/utils/message';
import { t } from '../helper';

const emit = defineEmits(['saved']);
const visible = ref(false);
const loading = ref(false);
const hosts = ref<Compute.Host[]>([]);
const pools = ref<Compute.Pool[]>([]);
// Model the discovered process serves (its --served-model-name).
const procModel = ref('');
const form = reactive({
    hostId: 0,
    port: 0,
    name: '',
    poolId: undefined as number | undefined,
    servedName: '',
    upstreamModel: '',
    apiKey: '',
    workerHostIds: [] as number[],
});
const others = computed(() => hosts.value.filter((h) => h.id !== form.hostId));

// Joining a pool: callers use the pool model, the router forwards to the
// model the engine really serves. Leaving the pool restores the original.
const onPoolChange = (id?: number) => {
    const pool = pools.value.find((p) => p.id === id);
    if (pool) {
        form.servedName = pool.servedName;
        if (!form.upstreamModel) form.upstreamModel = procModel.value;
    } else {
        form.servedName = procModel.value;
        if (form.upstreamModel === procModel.value) form.upstreamModel = '';
    }
};

const open = async (host: Compute.Host, proc: Compute.Process, all: Compute.Host[]) => {
    hosts.value = all;
    procModel.value = proc.servedName || '';
    Object.assign(form, {
        hostId: host.id,
        port: proc.port,
        name: `${host.name}-${proc.port}`,
        poolId: undefined,
        servedName: proc.servedName,
        upstreamModel: '',
        apiKey: '',
        workerHostIds: [],
    });
    visible.value = true;
    loading.value = true;
    try {
        const res = await listComputePools();
        pools.value = res.data || [];
        // Preselect the pool whose model matches the process, if any.
        const same = pools.value.find((p) => p.servedName === proc.servedName);
        if (same) form.poolId = same.id;
    } finally {
        loading.value = false;
    }
};

const onSubmit = async () => {
    loading.value = true;
    try {
        await adoptComputeInstance({ ...form, poolId: form.poolId || 0 });
        MsgSuccess(t('commons.msg.operationSuccess'));
        visible.value = false;
        emit('saved');
    } finally {
        loading.value = false;
    }
};

defineExpose({ open });
</script>

<style scoped src="../style.css"></style>
<style scoped>
.w-full {
    width: 100%;
}
</style>
