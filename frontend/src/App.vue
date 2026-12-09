<script setup>
import AppContent from './AppContent.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import usePreferencesStore from './stores/preferences.js'
import useTailScaleStore from './stores/tailscale.js'
import { useI18n } from 'vue-i18n'
import { darkTheme } from 'naive-ui'
import { Events } from '@wailsio/runtime'
import { darkThemeOverrides, themeOverrides, themePresetOverrides } from '@/utils/theme.js'
import { Info } from 'bindings/systemservice.js'
import { Files } from 'bindings/tailscaleservice.js'
import { replaceRefreshTimer } from '@/utils/refreshTimer.js'

const prefStore = usePreferencesStore()
const tailScaleStore = useTailScaleStore()
const i18n = useI18n()
const initializing = ref(true)
watch(
    () => prefStore.behavior.refreshInterval,
    seconds => {
        tailScaleStore.timer = replaceRefreshTimer(
            tailScaleStore.timer,
            () => tailScaleStore.load(),
            seconds,
        )
    },
    { immediate: true },
)
onUnmounted(() => clearInterval(tailScaleStore.timer))
const activeThemeOverrides = computed(() => {
    const base = prefStore.isDark ? darkThemeOverrides : themeOverrides
    const preset = themePresetOverrides(prefStore.general.themePreset, prefStore.isDark)
    const size = Math.min(24, Math.max(10, prefStore.general.fontSize || 14))
    return {
        ...base,
        common: {
            ...base.common,
            ...preset.common,
            fontFamily: prefStore.generalFont.fontFamily,
            fontSize: `${size}px`,
            fontSizeMini: `${size - 3}px`,
            fontSizeTiny: `${size - 2}px`,
            fontSizeSmall: `${size - 1}px`,
            fontSizeMedium: `${size}px`,
            fontSizeLarge: `${size + 1}px`,
            fontSizeHuge: `${size + 2}px`,
        },
        Card: { ...base.Card, ...preset.Card },
    }
})
onMounted(async () => {
    try {
        initializing.value = true
        if (prefStore.autoCheckUpdate) {
            prefStore.checkForUpdate()
        }
        Info().then(({ data }) => {
            // const {os, arch, version} = data
        })

        await tailScaleStore.load();

        Events.On('update_all', async () => await tailScaleStore.load());
        Events.On('update_files', async () => {
            tailScaleStore.files = await Files();
        });
        Events.On('app_running', () => {
            tailScaleStore.appRunning = true;
        });
        Events.On('app_not_running', () => {
            tailScaleStore.selectedPeer = null;
            tailScaleStore.appRunning = false;
        });
    } finally {
        initializing.value = false
    }
})

// watch language and dynamically switch
watch(
    () => prefStore.general.language,
    (lang) => (i18n.locale.value = prefStore.currentLanguage),
)
</script>

<template>
    <n-config-provider
        :inline-theme-disabled="true"
        :locale="prefStore.themeLocale"
        :theme="prefStore.isDark ? darkTheme : undefined"
        :theme-overrides="activeThemeOverrides"
        class="fill-height">
        <n-dialog-provider>
            <n-message-provider>
                <app-content :loading="initializing" />
            </n-message-provider>
        </n-dialog-provider>
    </n-config-provider>
</template>

<style lang="scss"></style>
