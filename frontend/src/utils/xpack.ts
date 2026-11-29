import { applyPanelCacheSettings } from '@/utils/panel-cache';
import { getLocalSettingBaseInfo } from '@/api/modules/setting';
import { useTheme } from '@/global/use-theme';
import {
    searchXpackSetting,
    updateXpackSettingByKey as updateXpackSettingByKeyFromExtension,
} from '@/extensions/xpack';
import { GlobalStore } from '@/store';
import faviconUrl from '@/assets/images/favicon.svg';
import { applyMarketTheme, loadShanghaiCompositeRising } from '@/utils/market-theme';

let switchThemeFn: (() => void) | undefined;

const switchTheme = () => {
    if (!switchThemeFn) {
        switchThemeFn = useTheme().switchTheme;
    }
    switchThemeFn();
};

export function resetXSetting() {
    const globalStore = GlobalStore();
    globalStore.themeConfig.title = '';
    globalStore.themeConfig.logo = '';
    globalStore.themeConfig.logoWithText = '';
    globalStore.themeConfig.favicon = '';
    globalStore.watermark = null;
    globalStore.watermarkShow = false;
    globalStore.masterAlias = '';
}

async function getColoredFavicon(url: string, color: string) {
    const res = await fetch(url);
    let svgText = await res.text();
    svgText = svgText.replace(/fill=(["'])(.*?)\1/g, `fill="${color}"`);
    return `data:image/svg+xml,${encodeURIComponent(svgText)}`;
}

export function applyDocumentTitle(panelName?: string) {
    const globalStore = GlobalStore();
    const title = panelName || globalStore.themeConfig.panelName || '';
    const node = globalStore.currentNode;
    const nodeName = !node || node === 'local' ? globalStore.getMasterAlias?.() || '' : node;
    document.title = nodeName && nodeName !== title ? `${nodeName} · ${title}` : title;
}

export async function initFavicon() {
    const globalStore = GlobalStore();
    applyDocumentTitle(globalStore.themeConfig.panelName);
    const favicon = globalStore.themeConfig.favicon;
    const themeColor = getComputedStyle(document.documentElement).getPropertyValue('--market-accent').trim();
    const customFaviconUrl = `/api/v2/images/favicon?t=${Date.now()}`;
    const fallbackSvg = themeColor ? await getColoredFavicon(faviconUrl, themeColor) : '/public/favicon.png';
    const setLink = (href: string) => {
        let link = document.querySelector("link[rel*='icon']") as HTMLLinkElement;
        if (!link) {
            link = document.createElement('link');
            link.rel = 'shortcut icon';
            link.type = 'image/x-icon';
            document.head.appendChild(link);
        }
        link.href = href;
    };

    if (favicon) {
        const testImg = new Image();
        testImg.onload = () => setLink(customFaviconUrl);
        testImg.onerror = () => setLink(fallbackSvg);
        testImg.src = customFaviconUrl;
    } else {
        setLink(fallbackSvg);
    }
}

export async function getXpackSetting() {
    const res = await searchXpackSetting();
    if (!res) {
        initFavicon();
        resetXSetting();
        return;
    }
    initFavicon();
    return res;
}

const loadDataFromDB = async () => {
    const globalStore = GlobalStore();
    const res = await getLocalSettingBaseInfo();
    applyDocumentTitle(res.data.panelName);
    globalStore.entrance = res.data.securityEntrance;
    globalStore.openMenuTabs = res.data.menuTabs === 'Enable';
    globalStore.menuAccordion = res.data.menuAccordion === 'Enable';
    applyPanelCacheSettings(res.data.panelCache);
};

// License management has been removed from this build: there is no paid
// edition to unlock, so the product-pro flags always stay off.
export async function loadProductProFromDB() {
    const globalStore = GlobalStore();
    globalStore.isEnterpriseLicenseLoaded = true;
    globalStore.isEnterpriseLicensed = false;
    globalStore.isProductPro = false;
    globalStore.productProExpires = 0;
}

export async function loadMasterProductProFromDB() {
    const globalStore = GlobalStore();
    globalStore.isEnterpriseLicenseLoaded = true;
    globalStore.isMasterProductPro = false;
    switchTheme();
    applyMarketTheme(await loadShanghaiCompositeRising());
    initFavicon();
    loadDataFromDB();
}

export async function getXpackSettingForTheme() {
    const globalStore = GlobalStore();
    const res2 = await searchXpackSetting();
    if (res2) {
        globalStore.themeConfig.title = res2.data?.title;
        globalStore.themeConfig.logo = res2.data?.logo;
        globalStore.themeConfig.logoWithText = res2.data?.logoWithText;
        globalStore.themeConfig.favicon = res2.data?.favicon;
        globalStore.themeConfig.loginImage = res2.data?.loginImage;
        globalStore.themeConfig.loginBgType = res2.data?.loginBgType;
        globalStore.themeConfig.loginBackground = res2.data?.loginBackground;
        globalStore.themeConfig.loginBtnLinkColor = res2.data?.loginBtnLinkColor;
        globalStore.themeConfig.themeColor = res2.data?.themeColor;
        globalStore.masterAlias = res2.data.masterAlias;
        if (res2.data?.theme) {
            globalStore.themeConfig.theme = res2.data.theme;
        }
        globalStore.watermarkShow = res2.data.watermarkShow === 'Enable';
        try {
            globalStore.watermark = JSON.parse(res2.data.watermark);
        } catch {
            globalStore.watermark = null;
        }
    } else {
        resetXSetting();
    }
    switchTheme();
    applyMarketTheme(await loadShanghaiCompositeRising());
    initFavicon();
}

export async function updateXpackSettingByKey(key: string, value: string) {
    return updateXpackSettingByKeyFromExtension(key, value);
}
