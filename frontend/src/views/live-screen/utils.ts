// Helpers shared by the realtime screens.
import { computed } from 'vue';
import i18n from '@/lang';

export interface MapServer {
    ip: string;
    name: string;
    lat: number;
    lon: number;
    located: boolean;
}
export interface MapMark {
    name: string;
    lat: number;
    lon: number;
    located: boolean;
    count?: number;
    lines?: string[]; // extra tooltip lines, plain text
}
export interface MapEvent {
    lat: number;
    lon: number;
    located: boolean;
    err: boolean;
}

export const COLOR = {
    req: '#38bdf8',
    resp: '#34d399',
    err: '#fb7185',
    server: '#fbbf24',
    client: '#c084fc',
    ban: '#f43f5e',
    token: '#a78bfa',
};

export const tooltipBase = {
    backgroundColor: 'rgba(6, 18, 36, 0.94)',
    borderColor: 'rgba(56, 189, 248, 0.35)',
    borderWidth: 1,
    padding: [8, 12],
    textStyle: { color: '#e2e8f0', fontSize: 12 },
    extraCssText: 'box-shadow: 0 8px 24px rgba(0,0,0,.45); border-radius: 8px;',
};

export const t = (key: string, args?: unknown[]) => (args ? i18n.global.t(key, args as any) : i18n.global.t(key));
export const isZh = computed(() => String(i18n.global.locale.value || '').startsWith('zh'));

export const fmtInt = (n: number) => Math.round(n || 0).toLocaleString();
export const fmtCompact = (n: number) =>
    new Intl.NumberFormat(isZh.value ? 'zh-CN' : 'en', { notation: 'compact', maximumFractionDigits: 1 }).format(
        n || 0,
    );
export const barPct = (v: number, max: number) => `${max ? Math.max(3, (v / max) * 100) : 0}%`;

export const pad = (n: number) => String(n).padStart(2, '0');
export const clockOf = (ms: number) => {
    const d = new Date(ms);
    return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
};
export const sinceText = (sec: number) => {
    const d = Math.max(0, Math.floor(Date.now() / 1000 - sec));
    if (d < 60) return t('cluster.screenAgoSec', [d]);
    if (d < 3600) return t('cluster.screenAgoMin', [Math.floor(d / 60)]);
    if (d < 86400) return t('cluster.screenAgoHour', [Math.floor(d / 3600)]);
    return t('cluster.screenAgoDay', [Math.floor(d / 86400)]);
};

export const escapeHtml = (s: string) =>
    String(s ?? '').replace(
        /[&<>"']/g,
        (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c] as string,
    );

export const visible = (el?: HTMLElement) => !!el && el.clientWidth > 0 && el.clientHeight > 0;
