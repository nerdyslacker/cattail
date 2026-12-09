<script setup>
import { useThemeVars } from 'naive-ui'
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import useTailScaleStore from '../../stores/tailscale.js'
import OsIcon from '@/components/common/OsIcon.vue'
import { filterPeers } from '@/utils/peerFilters.js'
import { Filter } from '@vicons/fa'

const props = defineProps({

})

const themeVars = useThemeVars()
const tailScaleStore = useTailScaleStore()
const search = ref('')
const searchInput = ref(null)
const showOffline = ref(true)
const includedTags = ref([])
const excludedTags = ref([])

const tagOptions = computed(() => [...new Set(
    (tailScaleStore.namespaces ?? []).flatMap(namespace =>
        namespace.peers.flatMap(peer => peer.tags ?? [])
    )
)].sort((a, b) => a.localeCompare(b)).map(tag => ({ label: tag, value: tag })))

const activeTagFilterCount = computed(() => includedTags.value.length + excludedTags.value.length)

const updateIncludedTags = tags => {
    includedTags.value = tags ?? []
    excludedTags.value = excludedTags.value.filter(tag => !includedTags.value.includes(tag))
}

const updateExcludedTags = tags => {
    excludedTags.value = tags ?? []
    includedTags.value = includedTags.value.filter(tag => !excludedTags.value.includes(tag))
}

const clearTagFilters = () => {
    includedTags.value = []
    excludedTags.value = []
}

const selectPeer = peer => tailScaleStore.selectPeer(peer)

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
            peers: filterPeers(sortedPeers, search.value, showOffline.value, includedTags.value, excludedTags.value)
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
                <n-popover trigger="click" placement="bottom-end" :show-arrow="false">
                    <template #trigger>
                        <n-badge :value="activeTagFilterCount" :show="activeTagFilterCount > 0" :offset="[-3, 3]">
                            <n-button quaternary circle aria-label="Filter peers by tag">
                                <template #icon>
                                    <n-icon :component="Filter" />
                                </template>
                            </n-button>
                        </n-badge>
                    </template>
                    <div class="tag-filter-panel">
                        <span class="tag-filter-label">Include tags</span>
                        <n-select
                            :value="includedTags"
                            :options="tagOptions"
                            multiple
                            clearable
                            filterable
                            aria-label="Include tags"
                            placeholder="Any tag"
                            @update:value="updateIncludedTags"
                        />
                        <span class="tag-filter-label">Exclude tags</span>
                        <n-select
                            :value="excludedTags"
                            :options="tagOptions"
                            multiple
                            clearable
                            filterable
                            aria-label="Exclude tags"
                            placeholder="No exclusions"
                            @update:value="updateExcludedTags"
                        />
                        <n-button v-if="activeTagFilterCount" text size="small" @click="clearTagFilters">
                            Clear tag filters
                        </n-button>
                    </div>
                </n-popover>
                <n-flex class="offline-filter" align="center" :wrap="false">
                    <span>Show all</span>
                    <n-switch v-model:value="showOffline" aria-label="Show all peers" />
                </n-flex>
            </div>

            <n-list v-if="tailScaleStore.self != null" hoverable clickable>
                <n-list-item @click="selectPeer(tailScaleStore.self)">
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
                            @click="selectPeer(peer)"
                            @keydown.enter="selectPeer(peer)"
                            @keydown.space.prevent="selectPeer(peer)"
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
                                <n-flex v-if="peer.tags?.length" class="peer-tags" :size="4">
                                    <n-tag v-for="tag in peer.tags" :key="tag" size="small" :bordered="false">
                                        {{ tag }}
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

.tag-filter-panel {
    display: grid;
    gap: 8px;
    width: 260px;
}

.tag-filter-label {
    font-size: 12px;
    font-weight: 600;
}

.peer-tags {
    margin-top: 4px;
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
