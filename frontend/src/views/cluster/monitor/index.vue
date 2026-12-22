<template>
    <div>
        <LayoutContent :title="$t('menu.clusterMonitor')" v-loading="loading">
            <template #main>
                <el-card shadow="never" class="mb-4">
                    <el-form :inline="true">
                        <el-form-item :label="$t('cluster.nodeName')">
                            <el-select v-model="nodeName" class="p-w-200" filterable @change="onNodeChange">
                                <el-option :label="masterAlias" value="local" />
                                <el-option
                                    v-for="item in onlineNodes"
                                    :key="item.id"
                                    :label="item.name"
                                    :value="item.name"
                                />
                            </el-select>
                        </el-form-item>
                        <el-form-item :label="$t('menu.website')">
                            <el-select
                                v-model="websiteId"
                                class="p-w-300"
                                filterable
                                :placeholder="$t('cluster.selectWebsite')"
                                @change="loadSite"
                            >
                                <el-option
                                    v-for="item in websites"
                                    :key="item.id"
                                    :label="item.primaryDomain"
                                    :value="item.id"
                                />
                            </el-select>
                        </el-form-item>
                        <el-form-item>
                            <el-button type="primary" :disabled="!websiteId" @click="loadSite">
                                {{ $t('commons.button.refresh') }}
                            </el-button>
                        </el-form-item>
                    </el-form>
                    <el-alert
                        v-if="websiteId && !logEnabled"
                        type="warning"
                        :closable="false"
                        show-icon
                        :title="$t('cluster.monitorNotEnabled')"
                    >
                        <template #default>
                            <el-switch v-model="logEnabledSwitch" @change="onToggleLog" />
                            <span class="ml-2">{{ $t('cluster.monitorEnableNow') }}</span>
                        </template>
                    </el-alert>
                    <el-alert
                        v-if="loadError"
                        type="error"
                        :closable="false"
                        show-icon
                        :title="$t('cluster.monitorLoadErrorTitle')"
                        :description="loadError"
                    />
                    <el-text v-if="parsedLines" type="info" size="small">
                        {{ $t('cluster.monitorDataWindow', [parsedLines, totalLines]) }}
                    </el-text>
                </el-card>

                <el-alert class="mb-4" type="info" :closable="false" show-icon>
                    <template #title>
                        {{ $t('liveScreen.movedHint') }}
                        <el-link type="primary" class="ml-2" @click="router.push('/live-screen/index')">
                            {{ $t('liveScreen.openScreen') }}
                        </el-link>
                    </template>
                </el-alert>
                <el-tabs v-model="activeTab">
                    <el-tab-pane :label="$t('cluster.monitorOverview')" name="overview">
                        <el-row :gutter="12" class="mb-4">
                            <el-col :span="6" v-for="stat in todayStats" :key="stat.label">
                                <el-card shadow="hover">
                                    <el-statistic :title="stat.label" :value="stat.value" />
                                </el-card>
                            </el-col>
                        </el-row>
                        <el-row :gutter="12" class="mb-4">
                            <el-col :span="6">
                                <el-card shadow="hover">
                                    <el-statistic
                                        :title="$t('cluster.monitorRealtimeReqs')"
                                        :value="realtimeAgg.reqs"
                                    />
                                </el-card>
                            </el-col>
                            <el-col :span="6">
                                <el-card shadow="hover">
                                    <el-statistic
                                        :title="$t('cluster.monitorRealtimeTraffic')"
                                        :value="realtimeAgg.traffic"
                                    />
                                </el-card>
                            </el-col>
                            <el-col :span="12">
                                <el-card shadow="hover">
                                    <el-text type="info" size="small">
                                        {{ $t('cluster.monitorRealtimeNote') }}
                                    </el-text>
                                </el-card>
                            </el-col>
                        </el-row>
                        <el-card shadow="never" class="mb-4">
                            <template #header>
                                <div class="card-header-with-select">
                                    <span>{{ $t('cluster.visitorTrend') }}</span>
                                    <el-select v-model="trendRange" class="p-w-150" @change="loadTrend">
                                        <el-option :label="$t('cluster.today')" value="today" />
                                        <el-option :label="$t('cluster.last7Days')" value="7d" />
                                        <el-option :label="$t('cluster.last30Days')" value="30d" />
                                    </el-select>
                                </div>
                            </template>
                            <v-charts type="line" :option="trendOption" height="280px" v-loading="trendLoading" />
                        </el-card>
                    </el-tab-pane>

                    <el-tab-pane :label="$t('cluster.monitorVisits')" name="visits">
                        <el-row :gutter="12">
                            <el-col :span="8" v-for="card in rankCards" :key="card.title" class="mb-4">
                                <el-card shadow="never">
                                    <template #header>{{ card.title }}</template>
                                    <el-table :data="card.rows" size="small" max-height="320">
                                        <el-table-column :label="card.colLabel" prop="label" show-overflow-tooltip />
                                        <el-table-column
                                            :label="$t('cluster.monitorCount')"
                                            prop="count"
                                            width="80px"
                                            align="right"
                                        />
                                    </el-table>
                                    <el-empty v-if="!card.rows.length" :description="$t('commons.msg.noneData')" />
                                </el-card>
                            </el-col>
                        </el-row>
                    </el-tab-pane>

                    <el-tab-pane :label="$t('cluster.monitorTrends')" name="trends">
                        <el-card shadow="never" class="mb-4">
                            <template #header>
                                <div class="card-header-with-select">
                                    <span>{{ $t('cluster.visitorTrend') }}</span>
                                    <el-select v-model="trendRange" class="p-w-150" @change="loadTrend">
                                        <el-option :label="$t('cluster.today')" value="today" />
                                        <el-option :label="$t('cluster.last7Days')" value="7d" />
                                        <el-option :label="$t('cluster.last30Days')" value="30d" />
                                    </el-select>
                                </div>
                            </template>
                            <v-charts type="line" :option="trendOption" height="280px" v-loading="trendLoading" />
                        </el-card>
                        <el-table :data="trendRows" style="width: 100%" v-loading="trendLoading">
                            <el-table-column :label="$t('commons.table.date')" prop="label" width="160px" />
                            <el-table-column :label="$t('cluster.monitorPv')" prop="pv" align="right" />
                            <el-table-column :label="$t('cluster.monitorUv')" prop="uv" align="right" />
                            <el-table-column :label="$t('cluster.monitorIps')" prop="ips" align="right" />
                        </el-table>
                    </el-tab-pane>

                    <el-tab-pane :label="$t('cluster.monitorReqLog')" name="reqlog">
                        <el-row :gutter="12" class="mb-4">
                            <el-col :span="3" v-for="chip in reqChips" :key="chip.label">
                                <el-card shadow="hover">
                                    <el-statistic :title="chip.label" :value="chip.value" />
                                </el-card>
                            </el-col>
                        </el-row>
                        <el-form :inline="true" class="mb-4">
                            <el-form-item>
                                <el-date-picker
                                    v-model="logFilterRange"
                                    type="datetimerange"
                                    range-separator="→"
                                    :start-placeholder="$t('commons.table.date')"
                                    :end-placeholder="$t('commons.table.date')"
                                />
                            </el-form-item>
                            <el-form-item>
                                <el-select
                                    v-model="logFilterMethod"
                                    class="p-w-150"
                                    clearable
                                    :placeholder="$t('cluster.monitorMethod')"
                                >
                                    <el-option label="GET" value="GET" />
                                    <el-option label="POST" value="POST" />
                                    <el-option label="PUT" value="PUT" />
                                    <el-option label="DELETE" value="DELETE" />
                                    <el-option label="HEAD" value="HEAD" />
                                </el-select>
                            </el-form-item>
                            <el-form-item>
                                <el-select
                                    v-model="logFilterStatus"
                                    class="p-w-150"
                                    clearable
                                    :placeholder="$t('cluster.monitorStatus')"
                                >
                                    <el-option label="2xx" value="2" />
                                    <el-option label="3xx" value="3" />
                                    <el-option label="4xx" value="4" />
                                    <el-option label="5xx" value="5" />
                                </el-select>
                            </el-form-item>
                            <el-form-item>
                                <el-select
                                    v-model="logFilterSpider"
                                    class="p-w-150"
                                    clearable
                                    :placeholder="$t('cluster.monitorSpiders')"
                                >
                                    <el-option :label="$t('cluster.monitorSpiderOnly')" :value="true" />
                                    <el-option :label="$t('cluster.monitorNonSpider')" :value="false" />
                                </el-select>
                            </el-form-item>
                            <el-form-item>
                                <el-input
                                    v-model="logFilterUrl"
                                    class="p-w-200"
                                    clearable
                                    :placeholder="$t('cluster.monitorUrlSearch')"
                                />
                            </el-form-item>
                            <el-form-item>
                                <el-input v-model="logFilterIp" class="p-w-150" clearable placeholder="IP" />
                            </el-form-item>
                            <el-form-item>
                                <el-button @click="clearSiteLog">{{ $t('commons.button.clean') }}</el-button>
                                <el-button @click="exportLogCsv">{{ $t('commons.button.export') }}</el-button>
                            </el-form-item>
                        </el-form>
                        <el-table :data="filteredReqRows" style="width: 100%" max-height="560">
                            <el-table-column label="IP" prop="ip" width="140px" />
                            <el-table-column :label="$t('website.domain')" prop="domain" width="170px" />
                            <el-table-column label="URL" prop="url" min-width="220px" show-overflow-tooltip />
                            <el-table-column :label="$t('cluster.monitorTraffic')" width="110px" align="right">
                                <template #default="{ row }">{{ formatBytes(row.bytes) }}</template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.monitorRespTime')" width="110px" align="right">
                                <template #default>—</template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.monitorMethod')" prop="method" width="80px" />
                            <el-table-column :label="$t('cluster.monitorStatus')" prop="status" width="80px" />
                            <el-table-column :label="$t('commons.table.date')" prop="timeLabel" width="170px" />
                        </el-table>
                        <el-empty v-if="!filteredReqRows.length" :description="$t('commons.msg.noneData')" />
                    </el-tab-pane>

                    <el-tab-pane :label="$t('cluster.monitorSites')" name="sites">
                        <div class="sites-toolbar mb-4">
                            <el-input
                                v-model="siteKeyword"
                                class="p-w-200"
                                clearable
                                :placeholder="$t('commons.button.search')"
                            />
                            <el-button :loading="sitesLoading" @click="loadSiteRows">
                                {{ $t('commons.button.refresh') }}
                            </el-button>
                            <el-text v-if="failedSiteCount" type="danger" size="small">
                                {{ $t('cluster.monitorSitesFailed', [failedSiteCount]) }}
                            </el-text>
                        </div>
                        <el-table :data="pagedSiteRows" style="width: 100%" v-loading="sitesLoading">
                            <el-table-column :label="$t('menu.website')" prop="domain" min-width="180px">
                                <template #default="{ row }">
                                    <span>{{ row.domain }}</span>
                                    <el-tag v-if="row.state === 'disabled'" size="small" type="info" class="ml-2">
                                        {{ $t('cluster.monitorLogOff') }}
                                    </el-tag>
                                    <el-tooltip v-else-if="row.state === 'failed'" :content="row.error" placement="top">
                                        <el-tag size="small" type="danger" class="ml-2">
                                            {{ $t('cluster.fetchError') }}
                                        </el-tag>
                                    </el-tooltip>
                                </template>
                            </el-table-column>
                            <el-table-column :label="$t('cluster.monitorPv')" prop="pv" sortable align="right" />
                            <el-table-column :label="$t('cluster.monitorUv')" prop="uv" sortable align="right" />
                            <el-table-column :label="$t('cluster.monitorIps')" prop="ips" sortable align="right" />
                            <el-table-column :label="$t('cluster.monitorTraffic')" sortable align="right">
                                <template #default="{ row }">{{ formatBytes(row.trafficBytes) }}</template>
                            </el-table-column>
                            <el-table-column
                                :label="$t('cluster.monitorSpiders')"
                                prop="spiders"
                                sortable
                                align="right"
                            />
                            <el-table-column :label="$t('cluster.monitorReqs')" prop="reqs" sortable align="right" />
                            <el-table-column :label="$t('cluster.monitor4xx')" prop="e4xx" sortable align="right" />
                            <el-table-column :label="$t('cluster.monitor5xx')" prop="e5xx" sortable align="right" />
                            <el-table-column :label="$t('commons.table.operate')" width="140px" align="center">
                                <template #default="{ row }">
                                    <el-button link type="primary" @click="selectSite(row.id)">
                                        {{ $t('cluster.monitorViewSite') }}
                                    </el-button>
                                    <el-button
                                        v-if="row.state === 'failed' || row.state === 'loading'"
                                        link
                                        type="primary"
                                        :loading="row.state === 'loading'"
                                        @click="retrySiteRow(row.id)"
                                    >
                                        {{ $t('commons.button.retry') }}
                                    </el-button>
                                </template>
                            </el-table-column>
                        </el-table>
                        <el-empty
                            v-if="!filteredSiteRows.length && !sitesLoading"
                            :description="$t('commons.msg.noneData')"
                        />
                        <el-pagination
                            v-if="filteredSiteRows.length > sitePageSize"
                            v-model:current-page="sitePage"
                            v-model:page-size="sitePageSize"
                            class="mt-2"
                            layout="total, sizes, prev, pager, next"
                            :page-sizes="[20, 50, 100]"
                            :total="filteredSiteRows.length"
                        />
                    </el-tab-pane>

                    <el-tab-pane :label="$t('cluster.monitorSettings')" name="settings">
                        <el-card shadow="never">
                            <el-form label-width="180px">
                                <el-form-item :label="$t('cluster.monitorAccessLog')">
                                    <el-switch v-model="logEnabledSwitch" @change="onToggleLog" />
                                    <el-text type="info" size="small" class="ml-2">
                                        {{ $t('cluster.monitorAccessLogHelper') }}
                                    </el-text>
                                </el-form-item>
                                <el-form-item :label="$t('cluster.monitorErrorLog')">
                                    <el-switch v-model="errorLogSwitch" @change="onToggleErrorLog" />
                                </el-form-item>
                                <el-form-item>
                                    <el-button @click="clearSiteLog">{{ $t('commons.button.clean') }}</el-button>
                                </el-form-item>
                            </el-form>
                            <el-alert type="info" :closable="false" :title="$t('cluster.monitorSettingsNote')" />
                        </el-card>
                    </el-tab-pane>

                    <el-tab-pane :label="$t('liveScreen.tabWebGuard')" name="webGuard" lazy>
                        <WebGuard :node="nodeName" :active="activeTab === 'webGuard'" />
                    </el-tab-pane>
                    <el-tab-pane :label="$t('liveScreen.tabAiGuard')" name="aiGuard" lazy>
                        <el-alert class="mb-4" type="info" :closable="false" :title="$t('liveScreen.aiMasterOnly')" />
                        <AiGuard :active="activeTab === 'aiGuard'" />
                    </el-tab-pane>
                </el-tabs>
            </template>
        </LayoutContent>
    </div>
</template>

<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';
import i18n from '@/lang';
import { searchClusterNodes } from '@/api/modules/cluster';
import { searchWebsites, getWebsiteLog, getWebsiteLogTrend, opWebsiteLog } from '@/api/modules/website';
import { readByLine } from '@/api/modules/files';
import { Website } from '@/api/interface/website';
import { Cluster } from '@/api/interface/cluster';
import { MsgError, MsgSuccess } from '@/utils/message';
import { ElMessageBox } from 'element-plus';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { useRoute, useRouter } from 'vue-router';
import WebGuard from './guard.vue';
import AiGuard from '@/views/live-screen/ai-guard.vue';

const router = useRouter();
const route = useRoute();
const MONITOR_TABS = ['overview', 'visits', 'trends', 'reqlog', 'sites', 'settings', 'webGuard', 'aiGuard'];
const tabFromQuery = () => {
    const q = String(route.query.tab || '');
    return MONITOR_TABS.includes(q) ? q : '';
};
const { globalStore } = useGlobalStore();
const masterAlias = globalStore.getMasterAlias();

// --- Access-log parsing (nginx combined format) ---
// 1.2.3.4 - - [20/Nov/2026:10:11:12 +0800] "GET /path HTTP/1.1" 200 1234 "https://ref" "UA"
const LOG_RE = /^(\S+) \S+ \S+ \[([^\]]+)\] "(\S+) ([^"]*) \S*" (\d{3}) (\d+|-) "([^"]*)" "([^"]*)"/;
const MONTHS: Record<string, number> = {
    Jan: 0,
    Feb: 1,
    Mar: 2,
    Apr: 3,
    May: 4,
    Jun: 5,
    Jul: 6,
    Aug: 7,
    Sep: 8,
    Oct: 9,
    Nov: 10,
    Dec: 11,
};
const SPIDER_RE = /bot|spider|crawl|slurp|baidu|googlebot|bingbot|sogou|360spider|yandex|duckduck/i;

// Minimal UA parsing for the visits rankings (browser / OS / device). The
// default access-log format carries no response-time field, so request-log
// latency is shown as — by design, not as 0.
const parseUA = (ua: string): { browser: string; os: string; device: string } => {
    const lower = ua.toLowerCase();
    let browser = 'Other';
    if (lower.includes('edg/')) browser = 'Edge';
    else if (lower.includes('opr/') || lower.includes('opera')) browser = 'Opera';
    else if (lower.includes('chrome/')) browser = 'Chrome';
    else if (lower.includes('firefox/')) browser = 'Firefox';
    else if (lower.includes('safari/')) browser = 'Safari';
    else if (lower.includes('msie') || lower.includes('trident/')) browser = 'IE';
    let os = 'Other';
    if (lower.includes('windows')) os = 'Windows';
    else if (lower.includes('mac os')) os = 'macOS';
    else if (lower.includes('android')) os = 'Android';
    else if (lower.includes('iphone') || lower.includes('ipad')) os = 'iOS';
    else if (lower.includes('linux')) os = 'Linux';
    const device = /mobile|android|iphone|ipad/i.test(ua) ? 'Mobile' : 'Desktop';
    return { browser, os, device };
};

interface ReqRow {
    ip: string;
    domain: string;
    url: string;
    method: string;
    status: number;
    bytes: number;
    referer: string;
    ua: string;
    browser: string;
    os: string;
    device: string;
    spider: boolean;
    time: number;
    timeLabel: string;
    dateKey: string;
}

const parseLine = (line: string, domain: string): ReqRow | null => {
    const m = LOG_RE.exec(line);
    if (!m) return null;
    // [20/Nov/2026:10:11:12 +0800]
    const parts = m[2].split(/[/: ]/).filter(Boolean);
    if (parts.length < 7) return null;
    const month = MONTHS[parts[1]];
    if (month === undefined) return null;
    const day = Number(parts[0]);
    const year = Number(parts[2]);
    const hh = Number(parts[3]);
    const mm = Number(parts[4]);
    const ss = Number(parts[5]);
    const tz = parts[6]; // +0800
    const tzSign = tz.startsWith('-') ? -1 : 1;
    const tzMin = Number(tz.slice(1, 3)) * 60 + Number(tz.slice(3, 5));
    const time = Date.UTC(year, month, day, hh, mm, ss) - tzSign * tzMin * 60000;
    const status = Number(m[5]);
    const ua = m[8];
    const { browser, os, device } = parseUA(ua);
    return {
        ip: m[1],
        domain,
        url: m[4],
        method: m[3],
        status,
        bytes: m[6] === '-' ? 0 : Number(m[6]),
        referer: m[7],
        ua,
        browser,
        os,
        device,
        spider: SPIDER_RE.test(ua),
        time,
        timeLabel: new Date(time).toLocaleString(),
        dateKey: `${year}-${String(month + 1).padStart(2, '0')}-${String(day).padStart(2, '0')}`,
    };
};

const formatBytes = (bytes: number) => {
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
};

const aggregateRows = (rows: ReqRow[]) => {
    const ips = new Set<string>();
    const uvs = new Set<string>();
    let pv = 0;
    let trafficBytes = 0;
    let spiders = 0;
    let e4xx = 0;
    let e5xx = 0;
    for (const row of rows) {
        pv += 1;
        ips.add(row.ip);
        uvs.add(`${row.ip}|${row.ua}`);
        trafficBytes += row.bytes;
        if (row.spider) spiders += 1;
        if (row.status >= 400 && row.status < 500) e4xx += 1;
        if (row.status >= 500) e5xx += 1;
    }
    return { pv, uv: uvs.size, ips: ips.size, trafficBytes, spiders, reqs: rows.length, e4xx, e5xx };
};

const loading = ref(false);
const sitesLoading = ref(false);
// Set when a fetch actually fails (node unreachable, API error, log read
// error). Shown as an alert; distinct from "log not enabled" (banner) and
// from "enabled but no rows yet" (empty state).
const loadError = ref('');
const activeTab = ref(tabFromQuery() || 'overview');
// Links from the realtime screen open a protection tab directly (the page is
// kept alive, so the query is followed on later visits too).
watch(
    () => route.query.tab,
    () => {
        const q = tabFromQuery();
        if (q && route.path === '/cluster/monitor') activeTab.value = q;
    },
);
const nodeName = ref('local');
const onlineNodes = ref<Cluster.NodeInfo[]>([]);
const websites = ref<Website.WebsiteRes[]>([]);
const websiteId = ref<number | undefined>(undefined);
const logEnabled = ref(false);
const logEnabledSwitch = ref(false);
const errorLogSwitch = ref(false);
const parsedLines = ref(0);
const totalLines = ref(0);
const reqRows = ref<ReqRow[]>([]);
const trendRange = ref<'today' | '7d' | '30d'>('today');
const trendOption = ref<any>({});
const logFilterStatus = ref('');
const logFilterSpider = ref<boolean | undefined>(undefined);
const logFilterUrl = ref('');
const logFilterIp = ref('');
const logFilterMethod = ref('');
const logFilterRange = ref<[Date, Date] | null>(null);
// state: ok / disabled (access log off) / failed (request error) / loading
const siteRows = ref<
    Array<{ id: number; domain: string; state: string; error: string } & ReturnType<typeof aggregateRows>>
>([]);

const selectedWebsite = computed(() => websites.value.find((item) => item.id === websiteId.value));
const todayKey = computed(() => {
    const now = new Date();
    return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
});
const todayRows = computed(() => reqRows.value.filter((row) => row.dateKey === todayKey.value));
const todayAgg = computed(() => aggregateRows(todayRows.value));
const todayStats = computed(() => [
    { label: i18n.global.t('cluster.monitorPv'), value: todayAgg.value.pv },
    { label: i18n.global.t('cluster.monitorUv'), value: todayAgg.value.uv },
    { label: i18n.global.t('cluster.monitorIps'), value: todayAgg.value.ips },
    { label: i18n.global.t('cluster.monitorTraffic'), value: formatBytes(todayAgg.value.trafficBytes) },
    { label: i18n.global.t('cluster.monitorSpiders'), value: todayAgg.value.spiders },
    { label: i18n.global.t('cluster.monitorReqs'), value: todayAgg.value.reqs },
    { label: i18n.global.t('cluster.monitor4xx'), value: todayAgg.value.e4xx },
    { label: i18n.global.t('cluster.monitor5xx'), value: todayAgg.value.e5xx },
]);
// --- Rankings for the visits tab (top 10 each) ---
const topBy = (key: (row: ReqRow) => string, rows: ReqRow[], limit = 10) => {
    const counts = new Map<string, number>();
    for (const row of rows) {
        const k = key(row);
        counts.set(k, (counts.get(k) || 0) + 1);
    }
    return [...counts.entries()]
        .map(([label, count]) => ({ label, count }))
        .sort((a, b) => b.count - a.count)
        .slice(0, limit);
};
const rankings = computed(() => ({
    urls: topBy((r) => r.url, reqRows.value),
    referers: topBy((r) => (r.referer && r.referer !== '-' ? r.referer : '—'), reqRows.value),
    ips: topBy((r) => r.ip, reqRows.value),
    browsers: topBy((r) => r.browser, reqRows.value),
    os: topBy((r) => r.os, reqRows.value),
    devices: topBy((r) => r.device, reqRows.value),
    statuses: topBy((r) => String(r.status), reqRows.value),
}));
const rankCards = computed(() => {
    const t = (key: string) => i18n.global.t(key);
    const r = rankings.value;
    return [
        { title: t('cluster.monitorRankUrl'), colLabel: 'URL', rows: r.urls },
        { title: t('cluster.monitorRankReferer'), colLabel: t('cluster.monitorRankSource'), rows: r.referers },
        { title: t('cluster.monitorRankIp'), colLabel: 'IP', rows: r.ips },
        { title: t('cluster.monitorRankBrowser'), colLabel: t('cluster.monitorRankBrowser'), rows: r.browsers },
        { title: t('cluster.monitorRankOs'), colLabel: t('cluster.monitorRankOs'), rows: r.os },
        { title: t('cluster.monitorRankDevice'), colLabel: t('cluster.monitorRankDevice'), rows: r.devices },
        { title: t('cluster.monitorRankStatus'), colLabel: t('cluster.monitorStatus'), rows: r.statuses },
    ];
});
// --- Realtime (last 60 s) for the overview tab, from the parsed window ---
const realtimeAgg = computed(() => {
    const cutoff = Date.now() - 60 * 1000;
    const rows = reqRows.value.filter((row) => row.time >= cutoff);
    return { reqs: rows.length, traffic: formatBytes(rows.reduce((sum, r) => sum + r.bytes, 0)) };
});
// --- Request-log chips (whole parsed window) ---
const reqChips = computed(() => {
    const agg = aggregateRows(reqRows.value);
    const ok = reqRows.value.filter((r) => r.status >= 200 && r.status < 300).length;
    const errors = agg.e4xx + agg.e5xx;
    return [
        { label: i18n.global.t('cluster.monitorReqs'), value: agg.reqs },
        { label: '200', value: ok },
        { label: i18n.global.t('cluster.monitorErrors'), value: errors },
        { label: i18n.global.t('cluster.monitorIps'), value: agg.ips },
        { label: i18n.global.t('cluster.monitorSpiders'), value: agg.spiders },
        { label: i18n.global.t('cluster.monitorTraffic'), value: formatBytes(agg.trafficBytes) },
        { label: i18n.global.t('cluster.monitorAvgResp'), value: '—' },
    ];
});
const filteredReqRows = computed(() => {
    return reqRows.value
        .filter((row) => {
            if (logFilterStatus.value && String(row.status)[0] !== logFilterStatus.value) return false;
            if (logFilterSpider.value !== undefined && row.spider !== logFilterSpider.value) return false;
            if (logFilterUrl.value && !row.url.includes(logFilterUrl.value)) return false;
            if (logFilterIp.value && !row.ip.includes(logFilterIp.value)) return false;
            if (logFilterMethod.value && row.method !== logFilterMethod.value) return false;
            if (logFilterRange.value) {
                const [start, end] = logFilterRange.value;
                if (row.time < start.getTime() || row.time > end.getTime()) return false;
            }
            return true;
        })
        .slice(0, 500);
});

// Visitor trend is aggregated by the agent over the whole range (current
// access.log plus cut-log archives); the 2000-line window used by the other
// cards cannot cover 7 / 30 days.
const trendData = ref<Website.WebSiteLogTrend | null>(null);
const trendLoading = ref(false);
let trendSeq = 0;
const trendRows = computed(() => {
    const d = trendData.value;
    if (!d) return [];
    return d.labels.map((label, i) => ({ label, pv: d.pv[i] || 0, uv: d.uv[i] || 0, ips: d.ips[i] || 0 })).reverse();
});

const buildTrend = () => {
    const d = trendData.value;
    trendOption.value = {
        xData: d?.labels || [],
        yData: [
            { name: i18n.global.t('cluster.monitorPv'), data: d?.pv || [] },
            { name: i18n.global.t('cluster.monitorUv'), data: d?.uv || [] },
            { name: i18n.global.t('cluster.monitorIps'), data: d?.ips || [] },
        ],
        grid: { left: '5%', right: '5%', bottom: '12%' },
        formatStr: '',
        yAxis: [{ type: 'value', minInterval: 1 }],
    };
};

const loadTrend = async () => {
    const site = selectedWebsite.value;
    const seq = ++trendSeq;
    if (!site || !logEnabled.value) {
        trendData.value = null;
        buildTrend();
        return;
    }
    trendLoading.value = true;
    try {
        const res = await getWebsiteLogTrend({ id: site.id, range: trendRange.value }, nodeName.value);
        if (seq !== trendSeq) return;
        trendData.value = res.data;
    } catch {
        if (seq !== trendSeq) return;
        trendData.value = null;
    } finally {
        if (seq === trendSeq) {
            trendLoading.value = false;
            buildTrend();
        }
    }
};

const loadNodes = async () => {
    try {
        const res = await searchClusterNodes({ page: 1, pageSize: 500 });
        // Only nodes whose last check failed are hidden; a freshly added
        // node is "unknown" until the first check and must still be usable.
        onlineNodes.value = (res.data.items || []).filter((item) => item.status !== 'offline');
    } catch {
        onlineNodes.value = [];
    }
};

const onNodeChange = async () => {
    websiteId.value = undefined;
    websites.value = [];
    reqRows.value = [];
    siteRows.value = [];
    // Drop any site-list load still running for the previous node.
    siteRowsSeq++;
    sitesLoading.value = false;
    sitePage.value = 1;
    parsedLines.value = 0;
    totalLines.value = 0;
    logEnabled.value = false;
    logEnabledSwitch.value = false;
    errorLogSwitch.value = false;
    loadError.value = '';
    trendData.value = null;
    await loadWebsites();
    buildTrend();
};

const loadWebsites = async () => {
    const param = nodeName.value;
    try {
        const res = await searchWebsites(
            { page: 1, pageSize: 500, name: '', orderBy: 'created_at', order: 'descending', websiteGroupId: 0 },
            param,
        );
        // The node was switched while this request was in flight.
        if (param !== nodeName.value) return;
        websites.value = res.data.items || [];
        loadError.value = websites.value.length ? '' : i18n.global.t('cluster.monitorNoWebsite');
        if (websites.value.length && !websiteId.value) {
            websiteId.value = websites.value[0].id;
            await loadSite();
        }
    } catch (e: any) {
        if (param !== nodeName.value) return;
        websites.value = [];
        loadError.value = e?.message || i18n.global.t('cluster.monitorLoadError');
    }
};

const loadSite = async () => {
    const site = selectedWebsite.value;
    if (!site) return;
    loading.value = true;
    logFilterStatus.value = '';
    logFilterSpider.value = undefined;
    logFilterUrl.value = '';
    logFilterIp.value = '';
    logFilterMethod.value = '';
    logFilterRange.value = null;
    reqRows.value = [];
    parsedLines.value = 0;
    totalLines.value = 0;
    loadError.value = '';
    try {
        const param = nodeName.value;
        logEnabled.value = await isAccessLogEnabled(site, param);
        logEnabledSwitch.value = logEnabled.value;
        if (typeof site.errorLog === 'boolean') {
            errorLogSwitch.value = site.errorLog;
        } else {
            try {
                const errMeta = await getWebsiteLog({ id: site.id, logType: 'error.log', page: 1, pageSize: 1 }, param);
                errorLogSwitch.value = !!errMeta.data?.enable;
            } catch {
                errorLogSwitch.value = false;
            }
        }
        if (!logEnabled.value) {
            return;
        }
        // Newest lines, capped: stats cover only this window.
        const recent = await readRecentAccessLog(site, 2000, param);
        if (param !== nodeName.value || site.id !== websiteId.value) return;
        const lines: string[] = recent.lines;
        totalLines.value = recent.totalLines;
        const rows: ReqRow[] = [];
        for (const line of lines) {
            const row = parseLine(line, site.primaryDomain);
            if (row) rows.push(row);
        }
        // readByLine latest mode returns newest-first; keep chronological
        // order for tables (newest first is what the log tab shows).
        rows.sort((a, b) => b.time - a.time);
        reqRows.value = rows;
        parsedLines.value = lines.length;
    } catch (e: any) {
        reqRows.value = [];
        loadError.value = e?.message || i18n.global.t('cluster.monitorLoadError');
    } finally {
        loading.value = false;
        loadTrend();
        // Switching the selected site does not change the per-site list;
        // only fill it when it has not been loaded for this node yet.
        if (activeTab.value === 'sites' && !siteRows.value.length) {
            loadSiteRows();
        }
    }
};

const selectSite = async (id: number) => {
    websiteId.value = id;
    activeTab.value = 'overview';
    await loadSite();
};

const onToggleLog = async () => {
    const site = selectedWebsite.value;
    if (!site) return;
    try {
        await opWebsiteLog(
            { id: site.id, operate: logEnabledSwitch.value ? 'enable' : 'disable', logType: 'access.log' },
            nodeName.value,
        );
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        await loadSite();
    } catch {
        logEnabledSwitch.value = logEnabled.value;
    }
};

const onToggleErrorLog = async () => {
    const site = selectedWebsite.value;
    if (!site) return;
    try {
        await opWebsiteLog(
            { id: site.id, operate: errorLogSwitch.value ? 'enable' : 'disable', logType: 'error.log' },
            nodeName.value,
        );
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
    } catch {
        errorLogSwitch.value = false;
    }
};

const clearSiteLog = async () => {
    const site = selectedWebsite.value;
    if (!site) return;
    // Deleting the access log is irreversible and wipes every statistic on
    // this page for the site: always confirm first.
    try {
        await ElMessageBox.confirm(
            i18n.global.t('cluster.monitorClearConfirm', [site.primaryDomain]),
            i18n.global.t('commons.button.clean'),
            { type: 'warning' },
        );
    } catch {
        return;
    }
    try {
        await opWebsiteLog({ id: site.id, operate: 'delete', logType: 'access.log' }, nodeName.value);
        MsgSuccess(i18n.global.t('commons.msg.operationSuccess'));
        await loadSite();
    } catch {
        MsgError(i18n.global.t('commons.msg.operationFailed'));
    }
};

const exportLogCsv = () => {
    const header = 'ip,domain,url,method,status,bytes,spider,time\n';
    const body = filteredReqRows.value
        .map((row) =>
            [
                row.ip,
                row.domain,
                `"${row.url.replace(/"/g, '""')}"`,
                row.method,
                row.status,
                row.bytes,
                row.spider,
                row.timeLabel,
            ].join(','),
        )
        .join('\n');
    const blob = new Blob([header + body], { type: 'text/csv;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `monitor-${selectedWebsite.value?.primaryDomain || 'site'}.csv`;
    a.click();
    URL.revokeObjectURL(url);
};

// Runs `worker` over `items` with at most `limit` requests in flight. Every
// site request goes through the cluster proxy and makes the node agent scan
// the whole access log; firing them all at once timed out on busy nodes.
const runLimited = async <T, R>(items: T[], limit: number, worker: (item: T) => Promise<R>): Promise<R[]> => {
    const results: R[] = new Array(items.length);
    let next = 0;
    const lanes = Array.from({ length: Math.min(limit, items.length) }, async () => {
        while (next < items.length) {
            const idx = next++;
            results[idx] = await worker(items[idx]);
        }
    });
    await Promise.all(lanes);
    return results;
};

// Whether the site's access log is on. Newer agents return the switch in
// the website list; older nodes need the (whole-file-scanning) log search.
const isAccessLogEnabled = async (site: Website.WebsiteRes, param: string) => {
    if (typeof site.accessLog === 'boolean') return site.accessLog;
    const meta = await getWebsiteLog({ id: site.id, logType: 'access.log', page: 1, pageSize: 1 }, param);
    return !!meta.data?.enable;
};

// Reads the newest `count` access-log lines. The agent's `latest` mode
// returns the LAST PAGE, which is only `totalLines % count` lines long
// (301 lines -> 1 line), so the previous full page is added when needed.
const readRecentAccessLog = async (site: Website.WebsiteRes, count: number, param: string) => {
    const base = { id: site.id, type: 'website', name: 'access.log', pageSize: count };
    const res = await readByLine({ ...base, page: 1, latest: true }, param);
    let lines: string[] = res.data?.lines || [];
    const pages = res.data?.total || 0;
    if (res.data?.scope !== 'tail' && lines.length < count && pages > 1) {
        const prev = await readByLine({ ...base, page: pages - 1, latest: false }, param);
        lines = [...(prev.data?.lines || []).slice(lines.length - count), ...lines];
    }
    return { lines, totalLines: res.data?.totalLines || lines.length };
};

let siteRowsSeq = 0;
const loadSiteRows = async () => {
    const param = nodeName.value;
    const seq = ++siteRowsSeq;
    sitesLoading.value = true;
    try {
        const results = await runLimited(websites.value, 4, async (site) => {
            const base = { id: site.id, domain: site.primaryDomain };
            try {
                if (!(await isAccessLogEnabled(site, param))) {
                    return { ...base, ...aggregateRows([]), state: 'disabled', error: '' };
                }
                const { lines } = await readRecentAccessLog(site, 300, param);
                const rows: ReqRow[] = [];
                for (const line of lines) {
                    const row = parseLine(line, site.primaryDomain);
                    if (row) rows.push(row);
                }
                const today = rows.filter((row) => row.dateKey === todayKey.value);
                return { ...base, ...aggregateRows(today), state: 'ok', error: '' };
            } catch (e: any) {
                const error = e?.message || i18n.global.t('cluster.monitorLoadError');
                return { ...base, ...aggregateRows([]), state: 'failed', error };
            }
        });
        // A newer load (node / tab switch, refresh) started meanwhile.
        if (seq !== siteRowsSeq) return;
        siteRows.value = results;
    } finally {
        if (seq === siteRowsSeq) sitesLoading.value = false;
    }
};

const retrySiteRow = async (id: number) => {
    const site = websites.value.find((item) => item.id === id);
    const idx = siteRows.value.findIndex((item) => item.id === id);
    if (!site || idx < 0) return;
    const param = nodeName.value;
    siteRows.value[idx] = { ...siteRows.value[idx], state: 'loading', error: '' };
    try {
        let row = { id, domain: site.primaryDomain, ...aggregateRows([]), state: 'disabled', error: '' };
        if (await isAccessLogEnabled(site, param)) {
            const { lines } = await readRecentAccessLog(site, 300, param);
            const parsed = lines.map((l) => parseLine(l, site.primaryDomain)).filter(Boolean) as ReqRow[];
            row = { ...row, ...aggregateRows(parsed.filter((r) => r.dateKey === todayKey.value)), state: 'ok' };
        }
        if (param === nodeName.value) siteRows.value[idx] = row;
    } catch (e: any) {
        if (param === nodeName.value) {
            siteRows.value[idx] = {
                ...siteRows.value[idx],
                state: 'failed',
                error: e?.message || i18n.global.t('cluster.monitorLoadError'),
            };
        }
    }
};

const failedSiteCount = computed(() => siteRows.value.filter((row) => row.state === 'failed').length);
const siteKeyword = ref('');
const sitePage = ref(1);
const sitePageSize = ref(20);
const filteredSiteRows = computed(() => {
    const kw = siteKeyword.value.trim().toLowerCase();
    return kw ? siteRows.value.filter((row) => row.domain.toLowerCase().includes(kw)) : siteRows.value;
});
const pagedSiteRows = computed(() => {
    const start = (sitePage.value - 1) * sitePageSize.value;
    return filteredSiteRows.value.slice(start, start + sitePageSize.value);
});
watch(siteKeyword, () => {
    sitePage.value = 1;
});

watch(activeTab, (tab) => {
    if (tab === 'sites' && websites.value.length && !siteRows.value.length && !sitesLoading.value) {
        loadSiteRows();
    }
    if (tab === 'overview' || tab === 'trends') {
        buildTrend();
    }
});

onMounted(async () => {
    await loadNodes();
    await loadWebsites();
});
</script>

<style scoped>
.mb-4 {
    margin-bottom: 16px;
}

.ml-2 {
    margin-left: 8px;
}

.mt-2 {
    margin-top: 8px;
}

.sites-toolbar {
    display: flex;
    align-items: center;
    gap: 8px;
}

.card-header-with-select {
    display: flex;
    justify-content: space-between;
    align-items: center;
}
</style>
