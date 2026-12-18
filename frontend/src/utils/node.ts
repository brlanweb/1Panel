import { Setting } from '@/api/interface/setting';
import { listNodeOptions } from '@/api/modules/setting';
import { listClusterNodeOptions } from '@/api/modules/cluster';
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
    const globalStore = GlobalStore();
    if (!globalStore.isXpackOrEE) {
        return listClusterPanelNodes();
    }
    try {
        const res = await listNodeOptions(type);
        return res.data || [];
    } catch (error) {
        return [];
    }
}

// Without the commercial multi-node module /core/nodes/list does not exist
// (the request fails and every node dropdown came up empty). Nodes are then
// the master panel plus the panel nodes registered under Cluster — the same
// list the bottom node switcher shows.
async function listClusterPanelNodes(): Promise<Array<Setting.NodeItem>> {
    const local: Setting.NodeItem = {
        id: 0,
        name: 'local',
        addr: '127.0.0.1',
        status: 'Healthy',
        version: '',
        isXpack: false,
        isBound: true,
    };
    try {
        const res = await listClusterNodeOptions();
        const clusterNodes = (res.data || []).map((item) => ({
            id: item.id,
            name: item.name,
            addr: item.addr,
            status: item.status,
            version: item.version,
            isXpack: false,
            isBound: item.isBound,
            groupID: item.groupID,
            groupBelong: item.groupBelong,
        }));
        return [local, ...clusterNodes];
    } catch (error) {
        return [local];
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
