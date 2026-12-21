import { Layout } from '@/routers/constant';

// Realtime screen: a top-level entry next to Websites (website traffic map,
// AI model calls and the protection of both).
const liveScreenRouter = {
    sort: 4.1,
    path: '/live-screen',
    name: 'LiveScreen-Menu',
    component: Layout,
    redirect: '/live-screen/index',
    meta: {
        icon: 'p-monitor-menu',
        title: 'menu.liveScreen',
    },
    children: [
        {
            path: '/live-screen/index',
            name: 'LiveScreen',
            component: () => import('@/views/live-screen/index.vue'),
            meta: {
                title: 'menu.liveScreen',
                activeMenu: '/live-screen',
                permission: 'cluster_node_view',
            },
        },
    ],
};

export default liveScreenRouter;
