import { loadShanghaiComposite } from '@/api/modules/setting';

// Panel color schemes. Four fixed schemes plus "market", which follows the
// Shanghai Composite: green when it is up, red when it is down or flat.
// The market index is read once per page load (login and entering the
// panel both reload the page), never on a timer.

interface MarketPalette {
    // Accent used for buttons, menus, links, favicon.
    accent: string;
    // Line chart series colors, first one is always the accent.
    chart: string[];
}

export type ColorScheme = 'market' | 'ginkgo' | 'ocean' | 'jade' | 'violet';
type PaletteKey = Exclude<ColorScheme, 'market'> | 'rise' | 'fall';

// Kept for callers that referenced the old constants.
export const MARKET_THEME_GINKGO = '#b07d12';
export const MARKET_THEME_RED = '#e11d48';
export const MARKET_THEME_GREEN = '#16a34a';

const PALETTES: Record<PaletteKey, { light: MarketPalette; dark: MarketPalette }> = {
    // Ginkgo: autumn leaf gold with ink blue / bark brown / slate.
    ginkgo: {
        light: { accent: MARKET_THEME_GINKGO, chart: [MARKET_THEME_GINKGO, '#2f6fb0', '#8c5a2b', '#7a8899'] },
        dark: { accent: '#e3b341', chart: ['#e3b341', '#6aa5e8', '#c99567', '#9aa7b6'] },
    },
    // Ocean: calm blue with teal / amber / slate.
    ocean: {
        light: { accent: '#2563eb', chart: ['#2563eb', '#0d9488', '#f59e0b', '#64748b'] },
        dark: { accent: '#60a5fa', chart: ['#60a5fa', '#2dd4bf', '#fbbf24', '#94a3b8'] },
    },
    // Jade: deep teal-green with indigo / coral / slate.
    jade: {
        light: { accent: '#0f766e', chart: ['#0f766e', '#4f46e5', '#f97316', '#64748b'] },
        dark: { accent: '#2dd4bf', chart: ['#2dd4bf', '#818cf8', '#fb923c', '#94a3b8'] },
    },
    // Violet: purple with cyan / pink / slate.
    violet: {
        light: { accent: '#7c3aed', chart: ['#7c3aed', '#0891b2', '#db2777', '#64748b'] },
        dark: { accent: '#a78bfa', chart: ['#a78bfa', '#22d3ee', '#f472b6', '#94a3b8'] },
    },
    // Market up: green with sky / amber / slate.
    rise: {
        light: { accent: MARKET_THEME_GREEN, chart: [MARKET_THEME_GREEN, '#0284c7', '#d97706', '#64748b'] },
        dark: { accent: '#4ade80', chart: ['#4ade80', '#38bdf8', '#fbbf24', '#94a3b8'] },
    },
    // Market down: crimson with amber / indigo / slate.
    fall: {
        light: { accent: MARKET_THEME_RED, chart: [MARKET_THEME_RED, '#f59e0b', '#6366f1', '#64748b'] },
        dark: { accent: '#fb7185', chart: ['#fb7185', '#fbbf24', '#818cf8', '#94a3b8'] },
    },
};

export const COLOR_SCHEMES: Array<{ value: ColorScheme; swatch: string[] }> = [
    { value: 'market', swatch: [PALETTES.rise.light.accent, PALETTES.fall.light.accent] },
    { value: 'ginkgo', swatch: [PALETTES.ginkgo.light.accent] },
    { value: 'ocean', swatch: [PALETTES.ocean.light.accent] },
    { value: 'jade', swatch: [PALETTES.jade.light.accent] },
    { value: 'violet', swatch: [PALETTES.violet.light.accent] },
];

const SCHEME_STORAGE_KEY = 'panel-color-scheme';

export const loadColorScheme = (): ColorScheme => {
    const value = localStorage.getItem(SCHEME_STORAGE_KEY) as ColorScheme | null;
    return COLOR_SCHEMES.some((item) => item.value === value) ? (value as ColorScheme) : 'market';
};

const parseHex = (value: string) => {
    const normalized = value.replace('#', '');
    return [0, 2, 4].map((index) => parseInt(normalized.slice(index, index + 2), 16));
};

export const hexToRgba = (hex: string, alpha: number) => {
    const [r, g, b] = parseHex(hex);
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
};

const mix = (hex: string, target: string, weight: number) => {
    const [r1, g1, b1] = parseHex(hex);
    const [r2, g2, b2] = parseHex(target);
    const channel = (from: number, to: number) => Math.round(from + (to - from) * weight);
    return [channel(r1, r2), channel(g1, g2), channel(b1, b2)]
        .map((item) => item.toString(16).padStart(2, '0'))
        .join('');
};

const lightScale = (hex: string) => ({
    '--panel-color-primary': hex,
    '--panel-color-primary-light-8': `#${mix(hex, 'ffffff', 0.15)}`,
    '--panel-color-primary-light-1': `#${mix(hex, 'ffffff', 0.15)}`,
    '--panel-color-primary-light-2': `#${mix(hex, 'ffffff', 0.3)}`,
    '--panel-color-primary-light-3': `#${mix(hex, 'ffffff', 0.42)}`,
    '--panel-color-primary-light-4': `#${mix(hex, 'ffffff', 0.55)}`,
    '--panel-color-primary-light-5': `#${mix(hex, 'ffffff', 0.68)}`,
    '--panel-color-primary-light-6': `#${mix(hex, 'ffffff', 0.78)}`,
    '--panel-color-primary-light-7': `#${mix(hex, 'ffffff', 0.86)}`,
    '--panel-color-primary-light-9': `#${mix(hex, 'ffffff', 0.94)}`,
});

const darkScale = (hex: string) => ({
    '--panel-color-primary': hex,
    '--panel-color-primary-light-8': `#${mix(hex, '0f172a', 0.15)}`,
    '--panel-color-primary-light-1': `#${mix(hex, 'ffffff', 0.35)}`,
    '--panel-color-primary-light-2': `#${mix(hex, '0f172a', 0.25)}`,
    '--panel-color-primary-light-3': `#${mix(hex, '0f172a', 0.38)}`,
    '--panel-color-primary-light-4': `#${mix(hex, '0f172a', 0.5)}`,
    '--panel-color-primary-light-5': `#${mix(hex, '0f172a', 0.68)}`,
    '--panel-color-primary-light-6': `#${mix(hex, '0f172a', 0.58)}`,
    '--panel-color-primary-light-7': `#${mix(hex, '0f172a', 0.72)}`,
    '--panel-color-primary-light-9': `#${mix(hex, '0f172a', 0.84)}`,
});

const applyScale = (scale: Record<string, string>, palette: MarketPalette) => {
    const root = document.documentElement;
    const accent = palette.accent;
    Object.entries(scale).forEach(([name, value]) => root.style.setProperty(name, value));
    const [r, g, b] = parseHex(accent);
    root.style.setProperty('--panel-accent-rgb', `${r}, ${g}, ${b}`);
    root.style.setProperty('--el-box-shadow-light', `0px 0px 4px rgba(${r}, ${g}, ${b}, 0.1)`);
    root.style.setProperty('--panel-menu-bg-color', `rgba(${r}, ${g}, ${b}, 0.1)`);
    root.style.setProperty('--panel-alert-bg-color', `rgba(${r}, ${g}, ${b}, 0.03)`);
    root.style.setProperty('--panel-chart-colors', palette.chart.join(','));
    root.style.setProperty('--market-accent', accent);
};

const applyPalette = (key: PaletteKey) => {
    const dark = document.documentElement.classList.contains('dark');
    const palette = PALETTES[key][dark ? 'dark' : 'light'];
    applyScale(dark ? darkScale(palette.accent) : lightScale(palette.accent), palette);
    document.documentElement.dataset.colorScheme = key;
    window.dispatchEvent(new CustomEvent('panel-color-scheme-change', { detail: key }));
};

// Last market reading of this page load; null = not read yet.
let marketRising: boolean | null = null;

// Kept for the existing callers: applies the market scheme directly.
export const applyMarketTheme = (rising: boolean) => {
    marketRising = rising;
    applyPalette(rising ? 'rise' : 'fall');
};

// Applies `scheme` (default: the stored one). The market index is fetched
// only for the market scheme and only once per page load.
export const applyColorScheme = async (scheme: ColorScheme = loadColorScheme()) => {
    if (scheme !== 'market') {
        applyPalette(scheme);
        return;
    }
    if (marketRising === null) {
        marketRising = await loadShanghaiCompositeRising();
    }
    applyPalette(marketRising ? 'rise' : 'fall');
};

export const saveColorScheme = async (scheme: ColorScheme) => {
    localStorage.setItem(SCHEME_STORAGE_KEY, scheme);
    await applyColorScheme(scheme);
};

// Chart series colors of the active scheme. Read at render time so charts
// follow the theme even when they mounted before it was applied.
export const loadChartPalette = (): string[] => {
    const value = getComputedStyle(document.documentElement).getPropertyValue('--panel-chart-colors').trim();
    const colors = value
        .split(',')
        .map((item) => item.trim())
        .filter((item) => /^#[0-9a-fA-F]{6}$/.test(item));
    return colors.length ? colors : PALETTES.ginkgo.light.chart;
};

// Rising only when today's close/last price is above yesterday's close.
// A failed request counts as not rising instead of guessing.
export const loadShanghaiCompositeRising = async (): Promise<boolean> => {
    try {
        const res = await loadShanghaiComposite();
        return res.data?.rising === true;
    } catch {
        return false;
    }
};
