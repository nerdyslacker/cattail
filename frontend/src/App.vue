<script setup>
import AppContent from './AppContent.vue'
import { onMounted, ref, watch } from 'vue'
import usePreferencesStore from './stores/preferences.js'
import useTailScaleStore from './stores/tailscale.js'
import { useI18n } from 'vue-i18n'
import { darkTheme } from 'naive-ui'
import { Events } from '@wailsio/runtime'
import { darkThemeOverrides, themeOverrides } from '@/utils/theme.js'
import { Info } from 'bindings/systemservice.js'
import { Files } from 'bindings/tailscaleservice.js'

const prefStore = usePreferencesStore()
const tailScaleStore = useTailScaleStore()
const i18n = useI18n()
const initializing = ref(true)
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

        tailScaleStore.timer = setInterval(() => {
            // Force update (In Vue 3, it might not be necessary if reactive state is used correctly)
        }, 30_000);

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
        :theme-overrides="prefStore.isDark ? darkThemeOverrides : themeOverrides"
        class="fill-height">
        <n-dialog-provider>
            <n-message-provider>
                <app-content :loading="initializing" />
            </n-message-provider>
        </n-dialog-provider>
    </n-config-provider>
</template>

<style lang="scss"></style>
