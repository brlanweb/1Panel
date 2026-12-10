import { ElMessageBox } from 'element-plus';
import { Compute } from '@/api/interface/compute';
import { bindComputePool, deleteComputePool } from '@/api/modules/compute';
import { MsgSuccess } from '@/utils/message';
import { t } from '../helper';

// Shared by the pool list and the pool detail page.

export const bindPool = async (row: Compute.Pool) => {
    await ElMessageBox.confirm(t('compute.pool.bindConfirm', [row.name || row.servedName]), t('compute.pool.bind'), {
        type: 'info',
    });
    const res = await bindComputePool(row.id);
    return res.data;
};

// Confirm closes with "delete the model service too", cancel keeps it and
// closing the box aborts.
export const deletePool = async (row: Compute.Pool) => {
    let removeService = true;
    await ElMessageBox.confirm(
        t('compute.pool.deleteConfirm', [row.name || row.servedName]),
        t('commons.button.delete'),
        {
            type: 'warning',
            distinguishCancelAndClose: true,
            confirmButtonText: t('compute.pool.deleteWithService'),
            cancelButtonText: t('compute.pool.deleteKeepService'),
        },
    ).catch((action) => {
        if (action === 'cancel') {
            removeService = false;
            return;
        }
        throw action;
    });
    await deleteComputePool(row.id, removeService);
    MsgSuccess(t('commons.msg.deleteSuccess'));
};
