import { ref, reactive, shallowReactive, markRaw, nextTick } from 'vue';
import { defineStore } from 'pinia';
import { newUUID } from '@/utils/id';
import { searchTerminalSessions } from '@/api/modules/terminal';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { getOperateNodeOverride } from '@/utils/operate-node';
import i18n from '@/lang';

export interface TerminalSessionEntry {
    key: string;
    title: string;
    wsID: number;
    // Panel node this session belongs to: 'local' for the master, otherwise a
    // registered cluster node name. It is the authoritative node identity for
    // the whole lifecycle (create, open, manual/expired reconnect, restore):
    // args must never be parsed for it, because the Terminal component always
    // overwrites operateNode with the node passed to acceptParams.
    nodeName: string;
    endpoint: string;
    args: string;
    sessionId: string;
    status: 'online' | 'closed';
    latency: number;
    refresh: number;
}

const localEndpoint = '/api/v2/hosts/terminal/local';
const sshEndpoint = '/api/v2/hosts/terminal/ssh';

const createTerminalSessionState = (persistent: boolean) => {
    const entries = ref<TerminalSessionEntry[]>([]);
    const instances = reactive<Record<string, any>>({});
    const slots = shallowReactive<Record<string, HTMLElement | undefined>>({});

    const find = (key: string) => entries.value.find((e) => e.key === key);

    const instanceOf = async (key: string) => {
        for (let i = 0; i < 5 && !instances[key]; i++) {
            await nextTick();
        }
        return instances[key];
    };

    const add = (init: {
        title: string;
        wsID: number;
        nodeName?: string;
        args?: string;
        status?: 'online' | 'closed';
    }) => {
        const key = newUUID();
        const q = `title=${encodeURIComponent(init.title)}`;
        entries.value.push({
            key,
            title: init.title,
            wsID: init.wsID,
            // Unspecified means the master: the connection menu only omits
            // nodeName for master-local connections (SSH hosts are tested and
            // opened against the master through postLocalNode).
            nodeName: init.nodeName || 'local',
            endpoint: init.wsID === 0 ? localEndpoint : sshEndpoint,
            args: [
                persistent ? 'terminalPersistent=true' : '',
                init.wsID === 0 ? '' : `id=${init.wsID}`,
                init.args || '',
                q,
            ]
                .filter(Boolean)
                .join('&'),
            sessionId: '',
            status: init.status || 'online',
            latency: 0,
            refresh: 0,
        });
        return key;
    };

    const open = async (init: { title: string; wsID: number; nodeName?: string; initCmd?: string; error?: string }) => {
        const key = add({ ...init, status: init.error ? 'closed' : 'online' });
        const e = find(key)!;
        const inst = await instanceOf(key);
        inst?.acceptParams({
            endpoint: e.endpoint,
            args: e.args,
            node: e.nodeName,
            initCmd: init.initCmd || '',
            error: init.error || '',
        });
        return key;
    };

    const reconnect = async (key: string, error = '', initCmd = '') => {
        const e = find(key);
        if (!e) return;
        e.refresh++;
        await nextTick();
        const inst = await instanceOf(key);
        inst?.acceptParams({
            endpoint: e.endpoint,
            args: e.args,
            node: e.nodeName,
            initCmd,
            sessionId: e.sessionId,
            error,
        });
    };

    const restore = async () => {
        if (!persistent) return;
        const { currentNode } = useGlobalStore();
        // TerminalSession carries no node, so the node has to come from the
        // query that returned it. Query explicitly instead of relying on the
        // ambient header (operate-node override first, then currentNode).
        const effectiveNode = getOperateNodeOverride() || currentNode.value || 'local';
        const nodes = effectiveNode === 'local' ? [effectiveNode] : [effectiveNode, 'local'];
        const results = await Promise.allSettled(nodes.map((node) => searchTerminalSessions(node)));
        results.forEach((r, i) => {
            if (r.status !== 'fulfilled') return;
            const nodeName = nodes[i];
            for (const s of r.value.data || []) {
                if (s.kind !== 'local' && s.kind !== 'ssh') continue;
                if (!s.persistent) continue;
                if (s.attached || entries.value.some((e) => e.sessionId === s.id)) continue;
                // SSH hosts of this store live on the master panel, a host id
                // from another node cannot be reopened with testByID.
                if (s.hostId > 0 && nodeName !== 'local') continue;
                const key = add({
                    title: s.title || i18n.global.t('terminal.localhost'),
                    wsID: s.hostId,
                    nodeName,
                });
                find(key)!.sessionId = s.id;
            }
        });
        for (const e of entries.value) {
            if (e.sessionId) await reconnect(e.key);
        }
    };

    const removeWhere = (match: (e: TerminalSessionEntry) => boolean) => {
        for (const e of entries.value.filter(match)) {
            delete instances[e.key];
            delete slots[e.key];
        }
        entries.value = entries.value.filter((e) => !match(e));
    };
    const remove = (key: string) => removeWhere((e) => e.key === key);
    const closeAll = () => removeWhere(() => true);

    const setSessionId = (key: string, id: string) => {
        const e = find(key);
        if (!e) return;
        e.sessionId = id;
        e.status = 'online';
    };

    const onExpired = (key: string) => {
        const e = find(key);
        if (!e) return;
        e.sessionId = '';
        e.status = 'closed';
    };

    const setInstance = (key: string, inst: any) => {
        if (inst) {
            instances[key] = markRaw(inst);
        } else {
            delete instances[key];
        }
    };

    const setSlot = (key: string, el: HTMLElement | null) => {
        slots[key] = el || undefined;
    };

    const sync = () => {
        for (const e of entries.value) {
            const inst = instances[e.key];
            if (!inst) continue;
            e.status = inst.isWsOpen() ? 'online' : 'closed';
            e.latency = inst.getLatency();
        }
    };

    return {
        entries,
        instances,
        slots,
        find,
        open,
        reconnect,
        restore,
        remove,
        closeAll,
        setSessionId,
        onExpired,
        setInstance,
        setSlot,
        sync,
    };
};

const TerminalSessionStore = defineStore('TerminalSessionStore', () => createTerminalSessionState(false));
export const TerminalDockSessionStore = defineStore('TerminalDockSessionStore', () => createTerminalSessionState(true));

export default TerminalSessionStore;
