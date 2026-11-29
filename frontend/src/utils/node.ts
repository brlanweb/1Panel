import { Setting } from '@/api/interface/setting';
import { listNodeOptions } from '@/api/modules/setting';
import { GlobalStore } from '@/store';

export const changeToLocal = async () => {
    const globalStore = GlobalStore();
    let nodes = await listNodes('all');
    if (nodes.length === 0) {
        setDefaultNodeInfo();
        return;
    }
    if (globalStore.isAdmin) {
        for (const item of nodes) {
            if (item.name === 'local') {
                globalStore.currentNode = 'local';
                globalStore.currentNodeAddr = item.addr;
                return;
            }
        }
    }
    globalStore.currentNode = nodes[0].name;
    globalStore.currentNodeAddr = nodes[0].addr;
};

export async function listNodes(type: string): Promise<Array<Setting.NodeItem>> {
    try {
        const res = await listNodeOptions(type);
        return res.data || [];
    } catch (error) {
        return [];
    }
}

export const setDefaultNodeInfo = () => {
    const globalStore = GlobalStore();
    globalStore.currentNode = 'local';
    globalStore.currentNodeAddr = '127.0.0.1';
};

// isRemotePanelNode reports whether the bottom switcher currently points at
// a registered cluster panel node (URL + API Key). For such a node the
// master forwards the panel-scoped core APIs (/core/settings, /core/logs,
// /core/backups, ...) to it, so pages built on them describe the remote
// panel: their side effects (login state, security entrance, redirects,
// theme / menu / title of the browser UI) must not be applied to the
// master's own UI shell. Commercial multi-node mode lists only its own
// nodes, whose core APIs stay on the master.
export const isRemotePanelNode = () => {
    const globalStore = GlobalStore();
    return !!globalStore.currentNode && globalStore.currentNode !== 'local' && !globalStore.isXpackOrEE;
};
