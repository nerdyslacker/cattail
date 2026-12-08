<script setup>
import { useThemeVars } from 'naive-ui'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import useTailScaleStore from '../../stores/tailscale.js'
import OsIcon from '@/components/common/OsIcon.vue'
import { filterPeers } from '@/utils/peerFilters.js'

const props = defineProps({

})

const themeVars = useThemeVars()
const tailScaleStore = useTailScaleStore()
const search = ref('')
const searchInput = ref(null)
const showOffline = ref(true)

const focusSearch = event => {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'f') {
        event.preventDefault()
        searchInput.value?.focus()
    }
}

// Ensure the data is loaded
onMounted(async () => {
    window.addEventListener('keydown', focusSearch)
    if (!tailScaleStore.namespaces) {
        await tailScaleStore.load();
    }
});

onBeforeUnmount(() => window.removeEventListener('keydown', focusSearch))

// Access namespaces from the store
const namespaces = computed(() => {
    return (tailScaleStore.namespaces ?? []).map(namespace => {
        const sortedPeers = [...namespace.peers].sort((a, b) => {
            if (a.online === b.online) {
                // If both peers have the same online status, sort by last_seen
                return new Date(b.last_seen) - new Date(a.last_seen)
            }
            // Otherwise, sort by online status (online first)
            return b.online - a.online
        })
        return {
            ...namespace,
            peers: filterPeers(sortedPeers, search.value, showOffline.value)
        }
    }).filter(namespace => namespace.peers.length)
});

</script>

<template>
    <div class="nav-pane-container flex-box-v">
        <div class="nav-pane-inner flex-box-v">
            <div class="peer-controls">
                <n-input
                    ref="searchInput"
                    v-model:value="search"
                    class="peer-search"
                    aria-label="Search peers"
                    clearable
                    placeholder="Search peers"
                />
                <n-flex class="offline-filter" align="center" :wrap="false">
                    <span>Show all</span>
                    <n-switch v-model:value="showOffline" aria-label="Show all peers" />
                </n-flex>
            </div>

            <n-list v-if="tailScaleStore.self != null" hoverable clickable>
                <n-list-item @click="tailScaleStore.selectedPeer = tailScaleStore.self">
                    <template #prefix>
                        <n-tag :bordered="false" type="info">
                            <os-icon :name="tailScaleStore.self.os" size="16" />
                        </n-tag>
                    </template>
                    <n-thing>
                        <n-flex>
                            {{ tailScaleStore.self.name }}
                            <n-tag size="small" round>
                                This machine
                            </n-tag>
                        </n-flex>
                    </n-thing>
                </n-list-item>
            </n-list>

            <n-scrollbar class="nav-pane-scroll flex-item-expand">
                <n-empty v-if="namespaces.length === 0" description="No matching peers" />
                <div v-for="namespace in namespaces" :key="namespace.name">
                    <n-divider title-placement="left">
                        {{ namespace.name }}
                    </n-divider>
                    <n-list hoverable clickable>
                        <n-list-item
                            v-for="peer in namespace.peers"
                            :key="peer.id"
                            role="button"
                            tabindex="0"
                            @click="tailScaleStore.selectedPeer = peer"
                            @keydown.enter="tailScaleStore.selectedPeer = peer"
                            @keydown.space.prevent="tailScaleStore.selectedPeer = peer"
                        >
                            <template #prefix>
                                <n-tag :bordered="false" type="info">
                                    <os-icon :name="peer.os" size="16" />
                                </n-tag>
                            </template>
                            <template #suffix>
                                <n-tag v-if="peer.online" :bordered="false" type="success">
                                    Online
                                </n-tag>
                                <n-tag v-else :bordered="false">
                                    {{ tailScaleStore.dateDiff(peer.last_seen) }}
                                </n-tag>
                            </template>
                            <n-thing>
                                <n-flex>
                                    <n-ellipsis style="max-width: 200px">
                                        {{ peer.name }}
                                    </n-ellipsis>
                                    <n-tag v-if="peer.exit_node" size="small" round type="error">
                                        Exit node
                                    </n-tag>
                                    <n-tag v-else-if="peer.exit_node_option" size="small" round type="warning">
                                        Exit node
                                    </n-tag>
                                </n-flex>
                            </n-thing>
                        </n-list-item>
                    </n-list>
                </div>
            </n-scrollbar>
        </div>
        <!-- bottom function bar -->
        <!-- <div class="nav-pane-bottom flex-box-v">
            <transition mode="out-in" name="fade">
                <div class="flex-box-h nav-pane-func" style="text-align: center;">
                    © {{ new Date().getFullYear() }} <img src="" height="25" alt="">
                </div>
            </transition>
        </div> -->
    </div>
</template>

<style lang="scss" scoped>
@import '@/styles/style';

:deep(.toggle-btn) {
    border-style: solid;
    border-width: 1px;
    border-radius: 3px;
    padding: 4px;
}

:deep(.toggle-on) {
    border-color: v-bind('themeVars.iconColorDisabled');
    background-color: v-bind('themeVars.iconColorDisabled');
}

:deep(.toggle-off) {
    border-color: #0000;
}

.nav-pane-container {
    height: 100%;
    min-height: 0;
}

.nav-pane-inner {
    height: 100%;
    min-height: 0;
    overflow: hidden;
}

.nav-pane-scroll {
    min-height: 0;
}

.nav-pane-inner :deep(.n-list),
.nav-pane-inner :deep(.n-list-item),
.nav-pane-inner :deep(.n-list-item:hover) {
    border-radius: 0 !important;
}

.peer-controls {
    display: flex;
    flex-shrink: 0;
    align-items: center;
    gap: 8px;
    height: 49px;
    padding: 8px 12px;
    box-sizing: border-box;
    border-bottom: 1px solid v-bind('themeVars.dividerColor');
}

.peer-search {
    flex: 1;
    min-width: 0;
}

.offline-filter {
    flex-shrink: 0;
    white-space: nowrap;
}

.nav-pane-top {
    //@include bottom-shadow(0.1);
    color: v-bind('themeVars.iconColor');
    border-bottom: v-bind('themeVars.borderColor') 1px solid;
}

.nav-pane-bottom {
    @include top-shadow(0.1);
    color: v-bind('themeVars.iconColor');
    border-top: v-bind('themeVars.borderColor') 1px solid;
}
</style>
