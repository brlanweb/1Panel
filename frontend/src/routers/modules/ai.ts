import { Layout } from '@/routers/constant';
import { GlobalStore } from '@/store';

const aiRouter = {
    sort: 3,
    path: '/ai',
    name: 'AI-Menu',
    component: Layout,
    redirect: '/ai/model-services',
    meta: {
        icon: 'p-jiqiren2',
        title: 'menu.aiTools',
    },
    children: [
        {
            path: '/ai/gpu/groups',
            name: 'GPUGroups',
            component: () => import('@/views/ai/gpu/groups/index.vue'),
            hidden: true,
            meta: { title: 'website.groupSetting', activeMenu: '/ai/gpu/current', permission: 'ai_gpu_view' },
        },
        {
            path: '/ai/gpu/current',
            name: 'GPU',
            component: () => import('@/views/ai/gpu/current/index.vue'),
            meta: {
                icon: 'p-gpu-menu',
                title: 'aiTools.gpu.gpu',
                activeMenu: '/ai/gpu/current',
                permission: 'ai_gpu_view',
            },
        },
        {
            path: '/ai/ollama',
            name: 'OllamaModels',
            component: () => import('@/views/ai/ollama/index.vue'),
            meta: {
                icon: 'p-moxing-menu',
                title: 'aiTools.model.ollamaManagement',
                permission: 'ai_model_view',
            },
        },
        {
            path: '/ai/vllm',
            name: 'AIModel',
            redirect: '/ai/vllm/models',
            meta: {
                icon: 'p-moxing-menu',
                title: 'aiTools.model.vllmManagement',
                permission: 'ai_model_view',
            },
        },
        {
            path: '/ai/vllm/models',
            name: 'VllmModels',
            hidden: true,
            component: () => import('@/views/ai/vllm/models/index.vue'),
            meta: {
                title: 'vllm.modelPrepare',
                activeMenu: '/ai/vllm',
                permission: 'ai_model_view',
            },
        },
        {
            path: '/ai/vllm/deployments',
            name: 'VllmDeployments',
            hidden: true,
            component: () => import('@/views/ai/vllm/deployments/index.vue'),
            meta: {
                title: 'vllm.deployment',
                activeMenu: '/ai/vllm',
                permission: 'ai_model_view',
            },
        },
        {
            path: '/ai/model-services',
            name: 'ModelServices',
            component: () => import('@/views/ai/model/index.vue'),
            meta: {
                icon: 'p-moxing-menu',
                title: 'aiTools.model.services',
                activeMenu: '/ai/model-services',
                permission: 'ai_model_view',
            },
        },
        // Compute scheduling is folded into the AI pages (master panel only):
        // pools under Model Services, scheduling hosts under GPU, cluster
        // deployments and plans under vLLM. Old paths redirect there.
        {
            path: '/ai/model-services/pools',
            name: 'ComputePools',
            component: () => import('@/views/ai/compute/pool/index.vue'),
            hidden: true,
            meta: { title: 'compute.pool.title', activeMenu: '/ai/model-services', permission: 'ai_model_view' },
        },
        {
            path: '/ai/model-services/pools/cluster',
            name: 'ComputePoolCluster',
            component: () => import('@/views/ai/compute/pool/cluster.vue'),
            hidden: true,
            meta: { title: 'compute.pool.cluster', activeMenu: '/ai/model-services', permission: 'ai_model_view' },
        },
        {
            path: '/ai/model-services/pools/router',
            name: 'ComputePoolRouter',
            component: () => import('@/views/ai/compute/pool/router.vue'),
            hidden: true,
            meta: {
                title: 'compute.pool.routerSetting',
                activeMenu: '/ai/model-services',
                permission: 'ai_model_view',
            },
        },
        {
            path: '/ai/model-services/pools/:id(\\d+)',
            name: 'ComputePoolDetail',
            component: () => import('@/views/ai/compute/pool/detail.vue'),
            hidden: true,
            meta: { title: 'compute.pool.detail', activeMenu: '/ai/model-services', permission: 'ai_model_view' },
        },
        {
            path: '/ai/model-services/analytics',
            name: 'ComputeAnalytics',
            component: () => import('@/views/ai/compute/analytics/index.vue'),
            hidden: true,
            meta: { title: 'compute.ana.title', activeMenu: '/ai/model-services', permission: 'ai_model_view' },
        },
        {
            path: '/ai/gpu/scheduling',
            name: 'ComputeHosts',
            component: () => import('@/views/ai/compute/hosts/page.vue'),
            hidden: true,
            meta: { title: 'compute.host.pageTitle', activeMenu: '/ai/gpu/current', permission: 'ai_gpu_view' },
        },
        {
            path: '/ai/vllm/cluster',
            name: 'ComputeCluster',
            component: () => import('@/views/ai/compute/instances/page.vue'),
            hidden: true,
            meta: { title: 'compute.inst.pageTitle', activeMenu: '/ai/vllm', permission: 'ai_model_view' },
        },
        {
            path: '/ai/compute',
            redirect: '/ai/model-services/pools',
            hidden: true,
        },
        {
            path: '/cluster/compute',
            redirect: '/ai/model-services/pools',
            hidden: true,
        },
        {
            path: '/ai/agents/agent',
            name: 'Agents',
            component: () => import('@/views/ai/agents/agent/index.vue'),
            meta: {
                icon: 'p-jiqiren2',
                title: 'aiTools.agents.agent',
                permission: 'ai_agent_view',
            },
        },
        {
            path: '/ai/mcp',
            name: 'MCPServer',
            redirect: () => (GlobalStore().hasPermission('mcp_access_view') ? '/ai/mcp/1panel' : '/ai/mcp/server'),
            meta: {
                icon: 'p-mcp-menu',
                title: 'menu.mcp',
                permission: ['ai_mcp_view', 'mcp_access_view'],
            },
        },
        {
            path: '/ai/mcp/server',
            name: 'MCPServerList',
            hidden: true,
            component: () => import('@/views/ai/mcp/server/index.vue'),
            meta: {
                title: 'panelMCP.servicesTitle',
                activeMenu: '/ai/mcp',
                permission: 'ai_mcp_view',
            },
        },
        {
            path: '/ai/mcp/1panel',
            name: 'PanelMCP',
            hidden: true,
            component: () => import('@/views/ai/mcp/panel/index.vue'),
            meta: {
                title: 'panelMCP.accessTitle',
                activeMenu: '/ai/mcp',
                permission: 'mcp_access_view',
            },
        },
        {
            path: '/ai/gpu/history',
            name: 'GPUHistory',
            component: () => import('@/views/ai/gpu/history/index.vue'),
            hidden: true,
            meta: {
                title: 'aiTools.gpu.history',
                activeMenu: '/ai/gpu/current',
                permission: 'ai_gpu_view',
            },
        },
    ],
};

export default aiRouter;
