import { onActivated, onMounted, watch } from 'vue';
import { GlobalStore } from '@/store';

// useNodeScopedReload reloads a page whose data follows node switching
// (panel / safe settings are forwarded to the selected cluster node).
// It reloads on mount, when the page is re-activated from the tab cache and
// whenever the bottom switcher points at a different node, so the form never
// keeps showing the previous node's (usually the master's) values.
export const useNodeScopedReload = (load: () => unknown) => {
    const globalStore = GlobalStore();
    let loadedNode = '';
    const run = () => {
        loadedNode = globalStore.currentNode;
        return load();
    };
    onMounted(run);
    onActivated(() => {
        if (loadedNode !== globalStore.currentNode) {
            run();
        }
    });
    watch(
        () => globalStore.currentNode,
        (node, prev) => {
            if (node !== prev) {
                run();
            }
        },
    );
};
