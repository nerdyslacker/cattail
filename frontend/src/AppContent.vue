<script setup>
import ContentPane from './components/content/ContentPane.vue'
import BrowserPane from './components/sidebar/BrowserPane.vue'
import { computed, onMounted, reactive, ref, watchEffect } from 'vue'
import { debounce } from 'lodash'
import { useMessage, useThemeVars } from 'naive-ui'
import usePreferencesStore from './stores/preferences.js'
import useTailScaleStore from './stores/tailscale.js'
import ToolbarControlWidget from '@/components/common/ToolbarControlWidget.vue'
import SettingsDialog from '@/components/SettingsDialog.vue'
import { Events, Window } from '@wailsio/runtime'
import { isMacOS } from '@/utils/platform.js'
import iconUrl from '@/assets/images/icon.png'
import ResizeableWrapper from '@/components/common/ResizeableWrapper.vue'
import { extraTheme } from '@/utils/extra_theme.js'
import { Cog, FrownOpenRegular } from '@vicons/fa'

const themeVars = useThemeVars()
const message = useMessage()

const props = defineProps({
    loading: Boolean,
})

const data = reactive({
    navMenuWidth: 50,
    toolbarHeight: 38,
})

const prefStore = usePreferencesStore()
const exThemeVars = computed(() => {
    return extraTheme(prefStore.isDark, prefStore.general.themePreset)
})
// const preferences = ref({})
// provide('preferences', preferences)

const saveSidebarWidth = debounce(prefStore.savePreferences, 1000, { trailing: true })
const handleResize = () => {
    saveSidebarWidth()
}

const logoWrapperWidth = computed(() => {
    return `${data.navMenuWidth + prefStore.behavior.asideWidth - 4}px`
})

const logoPaddingLeft = ref(10)
const maximised = ref(false)
const hideRadius = ref(false)
const customChrome = computed(() => prefStore.behavior.nativeTitlebar !== true)
const wrapperStyle = computed(() => {
    return hideRadius.value || !customChrome.value
        ? {}
        : {
              border: `1px solid ${themeVars.value.borderColor}`,
              borderRadius: '10px',
          }
})
const spinStyle = computed(() => {
    return hideRadius.value || !customChrome.value
        ? {
              backgroundColor: themeVars.value.bodyColor,
          }
        : {
              backgroundColor: themeVars.value.bodyColor,
              borderRadius: '10px',
              overflow: 'hidden',
          }
})

const onToggleFullscreen = (fullscreen) => {
    hideRadius.value = fullscreen
    if (fullscreen) {
        logoPaddingLeft.value = 10
    } else {
        logoPaddingLeft.value = isMacOS() ? 70 : 10
    }
}

const onToggleMaximize = (isMaximised) => {
    if (isMaximised) {
        maximised.value = true
        if (!isMacOS()) {
            hideRadius.value = true
        }
    } else {
        maximised.value = false
        if (!isMacOS()) {
            hideRadius.value = false
        }
    }
}

const tailScaleStore = useTailScaleStore()
const isOnline = ref(false)
const togglingTailscale = ref(false)
const showSettings = ref(false)
const updateStatus = async () => {
  const prevOnline = isOnline.value
  isOnline.value = await tailScaleStore.updateStatus(prevOnline)
}

const onToggleTailScale = async (checked) => {
  togglingTailscale.value = true
  try {
    if (checked) {
      await tailScaleStore.start()
    } else {
      await tailScaleStore.stop()
    }
    await updateStatus()
  } catch (error) {
    message.error('Could not change Tailscale state: ' + error)
  } finally {
    togglingTailscale.value = false
  }
}

watchEffect(async () => {
  await updateStatus()
})

Events.On('tailscale:status-changed', ({ data }) => {
    isOnline.value = data;
})

Events.On('window_changed', ({ data: info }) => {
    const { fullscreen, maximised } = info
    onToggleFullscreen(fullscreen === true)
    onToggleMaximize(maximised)
})

onMounted(async () => {
    const fullscreen = await Window.IsFullscreen()
    onToggleFullscreen(fullscreen === true)
    const maximised = await Window.IsMaximised()
    onToggleMaximize(maximised)
})
</script>

<template>
    <!-- app content-->
    <n-spin :show="props.loading" :style="spinStyle" :theme-overrides="{ opacitySpinning: 0 }">
        <div id="app-content-wrapper" :style="[wrapperStyle, prefStore.generalFont]" class="flex-box-v">
            <!-- title bar -->
            <div
                v-if="customChrome"
                id="app-toolbar"
                class="flex-box-h"
                :style="{
                    height: data.toolbarHeight + 'px',
                    '--wails-draggable': customChrome ? 'drag' : 'none',
                }"
                @dblclick="Window.ToggleMaximise">
                <!-- title -->
                <div
                    id="app-toolbar-title"
                    :style="{
                        width: logoWrapperWidth,
                        minWidth: logoWrapperWidth,
                        paddingLeft: `${logoPaddingLeft}px`,
                    }">
                    <n-space :size="3" :wrap="false" :wrap-item="false" align="center">
                        <n-avatar :size="32" :src="iconUrl" color="#0000" style="min-width: 32px" />
                        <div style="min-width: 68px; font-weight: 800">Cattail</div>
                        <transition name="fade">
                            <n-switch size="medium" :loading="togglingTailscale" :disabled="togglingTailscale"
                                aria-label="Turn Tailscale on or off" @update:value="onToggleTailScale" :value="isOnline" />
                        </transition>
                    </n-space>
                </div>
                <!-- browser tabs -->
                <div v-show="true" class="app-toolbar-tab flex-item-expand">
                    <content-value-tab />
                </div>
                <div class="flex-item-expand"></div>
                <!-- simulate window control buttons -->
                <toolbar-control-widget
                    v-if="customChrome && !isMacOS()"
                    :maximised="maximised"
                    :size="data.toolbarHeight"
                    style="align-self: flex-start" />
            </div>
            <!-- content -->
            <div v-if="isOnline"
                id="app-content"
                class="flex-box-h flex-item-expand"
                style="--wails-draggable: none">
                <!-- browser page -->
                <div v-show="true" class="content-area flex-box-h flex-item-expand">
                    <resizeable-wrapper
                        v-model:size="prefStore.behavior.asideWidth"
                        :min-size="400"
                        :max-size="400"
                        :offset="data.navMenuWidth"
                        class="flex-item"
                        @update:size="handleResize">
                        <browser-pane class="app-side flex-item-expand" />
                    </resizeable-wrapper>
                    <content-pane class="flex-item-expand" @open-settings="showSettings = true" />
                </div>
            </div>
            <n-space v-else class="content-area flex-box-h flex-item-expand" align="center" justify="center">
                <n-empty size="large" description="No Connection">
                    <template #icon>
                        <n-icon :component="FrownOpenRegular"></n-icon>
                    </template>
                    <template #extra>
                        <n-flex vertical align="center">
                            <n-tag type="warning" size="large">
                                TAILSCALE IS NOT CONNECTED
                            </n-tag>
                            <n-button @click="showSettings = true">
                                <template #icon><n-icon :component="Cog" /></template>
                                Settings
                            </n-button>
                        </n-flex>
                    </template>
                </n-empty>
            </n-space>
        </div>
        <settings-dialog
            v-model:show="showSettings"
            :tailscale-online="isOnline"
            :tailscale-busy="togglingTailscale"
            @toggle-tailscale="onToggleTailScale" />
    </n-spin>
</template>

<style lang="scss" scoped>
#app-content-wrapper {
    width: 100vw;
    height: 100vh;
    overflow: hidden;
    box-sizing: border-box;
    background-color: v-bind('themeVars.bodyColor');
    color: v-bind('themeVars.textColorBase');

    #app-toolbar {
        background-color: v-bind('exThemeVars.titleColor');
        border-bottom: 1px solid v-bind('exThemeVars.splitColor');

        &-title {
            padding-left: 10px;
            padding-right: 10px;
            box-sizing: border-box;
            align-self: center;
            align-items: baseline;
        }
    }

    .app-toolbar-tab {
        align-self: flex-end;
        margin-bottom: -1px;
        margin-left: 3px;
    }

    #app-content {
        flex: 1 1 0;
        min-height: 0;

        .content-area {
            overflow: hidden;
        }
    }

    .app-side {
        overflow: hidden;
        height: 100%;
        background-color: v-bind('exThemeVars.sidebarColor');
        border-right: 1px solid v-bind('exThemeVars.splitColor');
    }
}

.fade-enter-from,
.fade-leave-to {
    opacity: 0;
}

.fade-enter-active,
.fade-leave-active {
    transition: opacity 0.3s ease;
}
</style>
