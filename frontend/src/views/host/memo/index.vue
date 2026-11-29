<template>
    <div>
        <LayoutContent v-loading="loading" :title="$t('home.memo')">
            <template #leftToolBar>
                <template v-if="!editing">
                    <el-button type="primary" @click="startEdit">
                        {{ $t('commons.button.edit') }}
                    </el-button>
                </template>
                <template v-else>
                    <el-button type="primary" :loading="saving" @click="save">
                        {{ $t('commons.button.save') }}
                    </el-button>
                    <el-button @click="cancelEdit">{{ $t('commons.button.cancel') }}</el-button>
                </template>
            </template>
            <template #main>
                <el-input
                    v-if="editing"
                    v-model="editContent"
                    type="textarea"
                    :rows="20"
                    :maxlength="500"
                    :placeholder="$t('home.memoPlaceholder')"
                    show-word-limit
                />
                <div v-else class="memo-content">
                    <MarkDownEditor v-if="content" :content="content" />
                    <span v-else class="memo-placeholder">{{ $t('home.memoPlaceholder') }}</span>
                </div>
            </template>
        </LayoutContent>
    </div>
</template>

<script lang="ts" setup>
import { onActivated, onMounted, ref, watch } from 'vue';
import MarkDownEditor from '@/components/mkdown-editor/index.vue';
import { getMemo, updateMemo } from '@/api/modules/setting';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { MsgSuccess } from '@/utils/message';
import i18n from '@/lang';

// The memo is a per-panel setting (/core/settings/memo): with a cluster node
// selected it is read from and saved to that node, like the home card.
const { currentNode } = useGlobalStore();

const loading = ref(false);
const saving = ref(false);
const editing = ref(false);
const content = ref('');
const editContent = ref('');
let loadedNode = '';

const search = async () => {
    const node = currentNode.value;
    loadedNode = node;
    loading.value = true;
    try {
        const res = await getMemo();
        if (node !== currentNode.value) return;
        content.value = res.data || '';
    } catch {
        if (node === currentNode.value) content.value = '';
    } finally {
        loading.value = false;
    }
};

const startEdit = () => {
    editContent.value = content.value;
    editing.value = true;
};

const cancelEdit = () => {
    editing.value = false;
    editContent.value = '';
};

const save = async () => {
    saving.value = true;
    try {
        await updateMemo(editContent.value);
        content.value = editContent.value;
        editing.value = false;
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
    } finally {
        saving.value = false;
    }
};

watch(currentNode, () => {
    cancelEdit();
    search();
});

onMounted(() => {
    search();
});

// Cached tab revisited: pick up edits made on the home card or another node.
onActivated(() => {
    if (!editing.value && loadedNode) {
        search();
    }
});
</script>

<style scoped lang="scss">
.memo-content {
    min-height: 300px;
    overflow-wrap: anywhere;
}

.memo-placeholder {
    color: var(--el-text-color-placeholder);
    font-size: 13px;
}
</style>
