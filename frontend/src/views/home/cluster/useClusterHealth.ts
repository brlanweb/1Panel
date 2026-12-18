import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { loadClusterMonitorRealtime, loadClusterMonitorStatic } from '@/api/modules/cluster';
import { Cluster } from '@/api/interface/cluster';
import i18n from '@/lang';

// Shared cluster health state for the home page. The status card (cluster
// view) and the monitor card (health map) both read it; module-level state
// plus a subscriber count means one 30s poll no matter how many cards use it.
const REFRESH_MS = 30000;

const staticData = ref<Cluster.MonitorStaticRes | null>(null);
const realtime = ref<Record<number, Cluster.MonitorRealtime>>({});
const loaded = ref(false);
const loading = ref(false);
let subscribers = 0;
let timer: ReturnType<typeof setInterval> | undefined;

export type HealthLevel = 'healthy' | 'warning' | 'critical' | 'offline';

export interface HealthNode {
    nodeId: number;
    name: string;
    isMaster: boolean;
    ip: string;
    online: boolean;
    level: HealthLevel;
    cpu: number;
    mem: number;
    disk: number;
    gpu: number | null;
    cpuTemp: number;
    gpuTemp: number;
    risks: Cluster.MonitorRisk[];
    error: string;
}

const clamp = (v: number) => Math.max(0, Math.min(100, Number(v) || 0));

const load = async (force = false) => {
    if (document.hidden && !force) return;
    if (loading.value) return;
    loading.value = true;
    try {
        const [staticRes, realtimeRes] = await Promise.allSettled([
            loadClusterMonitorStatic(force, true),
            loadClusterMonitorRealtime(),
        ]);
        if (staticRes.status === 'fulfilled') {
            staticData.value = staticRes.value.data || null;
        }
        if (realtimeRes.status === 'fulfilled') {
            const map: Record<number, Cluster.MonitorRealtime> = {};
            for (const item of realtimeRes.value.data?.nodes || []) {
                map[item.nodeId] = item;
            }
            realtime.value = map;
        }
    } finally {
        loading.value = false;
        loaded.value = true;
    }
};

const onVisibilityChange = () => {
    if (!document.hidden) load();
};

// Same rules as the cluster resource page: the backend risk list, with
// CPU re-evaluated from the live sample and realtime offline detection.
const risks = computed<Cluster.MonitorRisk[]>(() => {
    const data = staticData.value;
    if (!data) return [];
    const warn = data.warnPercent || 80;
    const crit = data.criticalPercent || 90;
    const list = (data.risks || []).filter((r) => r.kind !== 'cpu');
    for (const node of data.nodes || []) {
        const rt = realtime.value[node.nodeId];
        if (rt?.online && rt.cpuUsedPercent >= warn) {
            list.push({
                nodeId: node.nodeId,
                name: node.name,
                kind: 'cpu',
                level: rt.cpuUsedPercent >= crit ? 'critical' : 'warning',
                value: rt.cpuUsedPercent,
                target: '',
                message: '',
            });
        }
        if (rt && !rt.online && node.online && !list.some((r) => r.nodeId === node.nodeId && r.kind === 'offline')) {
            list.push({
                nodeId: node.nodeId,
                name: node.name,
                kind: 'offline',
                level: 'critical',
                value: 0,
                target: '',
                message: rt.error,
            });
        }
    }
    return list.sort((a, b) => (a.level === b.level ? 0 : a.level === 'critical' ? -1 : 1));
});

const masterName = () => i18n.global.t('xpack.alert.clusterMasterNode');

const healthNodes = computed<HealthNode[]>(() => {
    const data = staticData.value;
    if (!data) return [];
    const levelRank: Record<HealthLevel, number> = { offline: 0, critical: 1, warning: 2, healthy: 3 };
    return (data.nodes || [])
        .map((node) => {
            const rt = realtime.value[node.nodeId];
            const online = rt ? rt.online : node.online;
            const nodeRisks = risks.value.filter((r) => r.nodeId === node.nodeId);
            let level: HealthLevel = 'healthy';
            if (!online) level = 'offline';
            else if (nodeRisks.some((r) => r.level === 'critical')) level = 'critical';
            else if (nodeRisks.length) level = 'warning';
            const maxDisk = Math.max(node.diskUsedPercent || 0, ...(node.disks || []).map((d) => d.usedPercent || 0));
            return {
                nodeId: node.nodeId,
                name: node.nodeId === 0 ? masterName() : node.name,
                isMaster: node.nodeId === 0,
                ip: node.entryHost || node.publicIP || node.internalIPs?.[0] || '',
                online,
                level,
                cpu: clamp(rt?.cpuUsedPercent ?? 0),
                mem: clamp(node.memoryUsedPercent),
                disk: clamp(maxDisk),
                gpu: node.gpus?.length ? clamp(node.gpuUtilMax) : null,
                cpuTemp: node.cpuTemperature || 0,
                gpuTemp: node.gpuTempMax || 0,
                risks: nodeRisks,
                error: rt?.error || node.error || '',
            };
        })
        .sort((a, b) => {
            // Master first, then the worst nodes, then by name.
            if (a.isMaster !== b.isMaster) return a.isMaster ? -1 : 1;
            if (a.level !== b.level) return levelRank[a.level] - levelRank[b.level];
            return a.name.localeCompare(b.name);
        });
});

const summary = computed(() => {
    const list = healthNodes.value;
    const online = list.filter((n) => n.online);
    const avg = (pick: (n: HealthNode) => number) =>
        online.length ? online.reduce((sum, n) => sum + pick(n), 0) / online.length : 0;
    const total = list.length;
    const healthy = list.filter((n) => n.level === 'healthy').length;
    return {
        total,
        online: online.length,
        offline: total - online.length,
        healthy,
        warning: list.filter((n) => n.level === 'warning').length,
        critical: list.filter((n) => n.level === 'critical').length,
        riskCount: risks.value.length,
        // Share of nodes with no risk at all, 0-100.
        score: total ? Math.round((healthy / total) * 100) : 0,
        avgCpu: avg((n) => n.cpu),
        avgMem: avg((n) => n.mem),
        avgDisk: avg((n) => n.disk),
        master: list.find((n) => n.isMaster),
    };
});

export const useClusterHealth = (enabled: () => boolean = () => true) => {
    onMounted(() => {
        subscribers++;
        if (subscribers === 1) {
            if (enabled()) load();
            timer = setInterval(() => enabled() && load(), REFRESH_MS);
            document.addEventListener('visibilitychange', onVisibilityChange);
        } else if (!loaded.value && enabled()) {
            load();
        }
    });
    onBeforeUnmount(() => {
        subscribers--;
        if (subscribers <= 0) {
            subscribers = 0;
            if (timer) clearInterval(timer);
            timer = undefined;
            document.removeEventListener('visibilitychange', onVisibilityChange);
        }
    });
    return {
        loaded,
        loading,
        risks,
        healthNodes,
        summary,
        thresholds: computed(() => ({
            warn: staticData.value?.warnPercent || 80,
            crit: staticData.value?.criticalPercent || 90,
        })),
        refresh: () => load(true),
    };
};

export const riskText = (risk: Cluster.MonitorRisk) => {
    const t = (key: string) => i18n.global.t(key);
    switch (risk.kind) {
        case 'offline':
            return risk.message
                ? `${t('clusterResource.kindOffline')}: ${risk.message}`
                : t('clusterResource.kindOffline');
        case 'cpu':
            return `${t('clusterResource.kindCpu')} ${risk.value.toFixed(1)}%`;
        case 'memory':
            return `${t('clusterResource.kindMemory')} ${risk.value.toFixed(1)}%`;
        case 'disk':
            return `${t('clusterResource.kindDisk')} ${risk.target} ${risk.value.toFixed(1)}%`;
        case 'cpuTemp':
            return `${t('clusterResource.kindCpuTemp')} ${risk.value.toFixed(0)}°C`;
        case 'gpuTemp':
            return `${t('clusterResource.kindGpuTemp')} ${risk.target} ${risk.value.toFixed(0)}°C`;
    }
    return '';
};
