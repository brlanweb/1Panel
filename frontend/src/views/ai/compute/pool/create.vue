<template>
    <DrawerPro v-model="visible" :header="$t('compute.pool.create')" size="normal" @close="visible = false">
        <el-alert type="info" :closable="false" show-icon class="mb-3" :title="$t('compute.pool.createHelper')" />
        <el-form v-loading="loading" label-position="top" :model="form">
            <el-form-item :label="$t('compute.pool.model')" required>
                <el-select
                    v-model="form.servedName"
                    filterable
                    allow-create
                    class="w-full"
                    :placeholder="$t('compute.pool.modelPlaceholder')"
                    @change="onModel"
                >
                    <el-option v-for="m in modelOptions" :key="m.name" :label="m.name" :value="m.name">
                        <span>{{ m.name }}</span>
                        <span class="sub ml-2">{{ m.hint }}</span>
                    </el-option>
                </el-select>
                <span class="input-help">{{ $t('compute.pool.modelHelper') }}</span>
            </el-form-item>
            <el-form-item :label="$t('compute.pool.serviceName')" required>
                <el-input v-model="form.name" :placeholder="form.servedName" />
                <span class="input-help">{{ $t('compute.pool.serviceNameHelper') }}</span>
            </el-form-item>
            <el-alert
                v-if="form.servedName && !running"
                type="info"
                :closable="false"
                show-icon
                class="mb-3"
                :title="$t('compute.pool.noRunning')"
            >
                <el-button link type="primary" @click="gotoCluster">{{ $t('compute.pool.gotoCluster') }}</el-button>
            </el-alert>
        </el-form>
        <template #footer>
            <el-button @click="visible = false">{{ $t('commons.button.cancel') }}</el-button>
            <el-button type="primary" :loading="loading" :disabled="!form.servedName" @click="onSubmit">
                {{ $t('commons.button.confirm') }}
            </el-button>
        </template>
    </DrawerPro>
</template>

<script lang="ts" setup>
import { computed, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';
import { Compute } from '@/api/interface/compute';
import { createComputePool, listComputeInstances, listComputePools, listComputeProfiles } from '@/api/modules/compute';
import { t } from '../helper';

// A pool only names a model and publishes it as a model service; replicas
// are deployed by hand in vLLM → cluster deployment (or adopted).
const emit = defineEmits(['created']);
const router = useRouter();
const visible = ref(false);
const loading = ref(false);
const profiles = ref<Compute.Profile[]>([]);
const instances = ref<Compute.Instance[]>([]);
const taken = ref<string[]>([]);
const form = reactive<Compute.PoolReq>({ name: '', servedName: '' });

const modelOptions = computed(() => {
    const names = new Map<string, string>();
    for (const i of instances.value) if (!names.has(i.servedName)) names.set(i.servedName, i.name);
    for (const p of profiles.value)
        if (!names.has(p.servedName)) names.set(p.servedName, t('compute.pool.hintPlan', [p.name]));
    return [...names.entries()]
        .filter(([n]) => !taken.value.includes(n))
        .map(([name, hint]) => ({ name, hint }))
        .sort((a, b) => a.name.localeCompare(b.name));
});
const running = computed(() => instances.value.some((i) => i.servedName === form.servedName));

const onModel = () => {
    if (!form.name) form.name = form.servedName;
};

const open = async () => {
    Object.assign(form, { name: '', servedName: '' });
    visible.value = true;
    loading.value = true;
    try {
        const [p, i, pools] = await Promise.all([listComputeProfiles(), listComputeInstances(), listComputePools()]);
        profiles.value = p.data || [];
        instances.value = i.data || [];
        taken.value = (pools.data || []).map((x) => x.servedName);
    } finally {
        loading.value = false;
    }
};

const gotoCluster = () => {
    visible.value = false;
    router.push('/ai/vllm/cluster');
};

const onSubmit = async () => {
    if (!form.name) form.name = form.servedName;
    loading.value = true;
    try {
        const res = await createComputePool({ ...form });
        visible.value = false;
        emit('created', res.data, { ...form });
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
