<script setup>
import { computed, ref, watch } from 'vue'
import { Window } from '@wailsio/runtime'
import { useMessage } from 'naive-ui'
import usePreferencesStore from '@/stores/preferences.js'
import useTailScaleStore from '@/stores/tailscale.js'
import { isMacOS } from '@/utils/platform.js'
import { themePresets } from '@/utils/theme.js'

const props = defineProps({
  show: Boolean,
  tailscaleOnline: Boolean,
  tailscaleBusy: Boolean,
})

const emit = defineEmits(['update:show', 'toggle-tailscale'])
const prefStore = usePreferencesStore()
const tailScaleStore = useTailScaleStore()
const message = useMessage()
const saving = ref(false)
const controlURL = ref('')
const controlURLDirty = ref(false)
const exitNodeSelection = ref('previous')
const taildropDirectory = ref('')
const theme = ref('auto')
const themePreset = ref('default')
const font = ref('')
const fontSize = ref(14)
const nativeTitlebar = ref(false)
const refreshInterval = ref(30)
const startMinimized = ref(false)
const trayVisible = ref(true)

const visible = computed({
  get: () => props.show,
  set: value => emit('update:show', value),
})

const fontOptions = [
  { label: 'System UI', value: '' },
  ...['Arial', 'Cantarell', 'Inter', 'Noto Sans', 'Roboto', 'Ubuntu', 'serif', 'monospace']
    .map(value => ({ label: value, value })),
]

watch(() => props.show, show => {
  if (!show) return
  controlURL.value = ''
  controlURLDirty.value = false
  exitNodeSelection.value = prefStore.general.exitNodeSelection || 'previous'
  taildropDirectory.value = prefStore.general.taildropDirectory || ''
  theme.value = prefStore.general.theme
  themePreset.value = prefStore.general.themePreset || 'default'
  font.value = prefStore.general.font || ''
  fontSize.value = prefStore.general.fontSize || 14
  nativeTitlebar.value = prefStore.behavior.nativeTitlebar === true
  refreshInterval.value = prefStore.behavior.refreshInterval || 30
  startMinimized.value = prefStore.behavior.trayAvailable && prefStore.behavior.startMinimized === true
  trayVisible.value = prefStore.behavior.trayAvailable && prefStore.behavior.trayVisible === true
})

const setStartMinimized = value => {
  startMinimized.value = value
  if (value) trayVisible.value = true
}

const save = async () => {
  saving.value = true
  const size = Math.min(24, Math.max(10, Math.round(fontSize.value || 14)))
  prefStore.general.theme = theme.value
  prefStore.general.exitNodeSelection = exitNodeSelection.value
  prefStore.general.taildropDirectory = taildropDirectory.value.trim()
  prefStore.general.themePreset = themePreset.value
  prefStore.general.font = font.value
  prefStore.general.fontSize = size
  prefStore.behavior.nativeTitlebar = nativeTitlebar.value
  prefStore.behavior.refreshInterval = Math.min(30, Math.max(1, Math.round(refreshInterval.value || 30)))
  prefStore.behavior.startMinimized = prefStore.behavior.trayAvailable && startMinimized.value
  prefStore.behavior.trayVisible = prefStore.behavior.trayAvailable
    && (prefStore.behavior.startMinimized || trayVisible.value)
  try {
    if (!await prefStore.savePreferences()) {
      await prefStore.loadPreferences()
      message.error('Could not save settings')
      return
    }
    if (controlURLDirty.value) {
      await tailScaleStore.setControlURL(controlURL.value.trim())
      controlURLDirty.value = false
    }
    await tailScaleStore.setTrayVisible(prefStore.behavior.trayVisible)
    if (isMacOS()) {
      message.info('Restart Cattail to apply the title bar setting')
    } else {
      await Window.SetFrameless(!nativeTitlebar.value)
    }
    visible.value = false
    message.success('Settings saved')
  } catch (error) {
    message.error('Could not apply settings: ' + error)
  } finally {
    saving.value = false
  }
}

const browseTaildropDirectory = async () => {
  const directory = await tailScaleStore.selectDirectory()
  if (directory) taildropDirectory.value = directory
}
</script>

<template>
  <n-modal
    v-model:show="visible"
    preset="card"
    title="Settings"
    class="settings-dialog"
    style="width: min(520px, calc(100vw - 32px))"
    :bordered="false">
    <n-tabs type="line" animated>
      <n-tab-pane name="general" tab="General">
        <div class="settings-row">
          <div>
            <div class="settings-label">Tailscale</div>
            <div class="settings-help">Connect or disconnect using the same control as the title bar.</div>
          </div>
          <n-switch
            :value="tailscaleOnline"
            :loading="tailscaleBusy"
            :disabled="tailscaleBusy"
            aria-label="Turn Tailscale on or off"
            @update:value="emit('toggle-tailscale', $event)" />
        </div>
        <div class="settings-row settings-row-inline">
          <div>
            <div class="settings-label">Start minimized</div>
            <div class="settings-help">Open Cattail in the system tray.</div>
          </div>
          <n-switch
            :value="startMinimized"
            :disabled="!prefStore.behavior.trayAvailable"
            aria-label="Start Cattail minimized"
            @update:value="setStartMinimized" />
        </div>
        <div class="settings-row settings-row-inline">
          <div>
            <div class="settings-label">Tray icon</div>
            <div class="settings-help">
              {{ startMinimized ? 'Required when starting minimized.' : 'Show Cattail in the system tray.' }}
            </div>
          </div>
          <n-switch
            v-model:value="trayVisible"
            :disabled="startMinimized || !prefStore.behavior.trayAvailable"
            aria-label="Show tray icon" />
        </div>
        <div class="settings-row settings-row-inline">
          <div>
            <div class="settings-label">Refresh interval</div>
            <div class="settings-help">How often peer status is refreshed.</div>
          </div>
          <n-input-number
            v-model:value="refreshInterval"
            class="refresh-interval"
            :min="1"
            :max="30"
            :step="1"
            aria-label="Refresh interval in seconds">
            <template #suffix>seconds</template>
          </n-input-number>
        </div>
        <n-divider />
        <div class="settings-label">Exit node selection</div>
        <div class="settings-help control-url-help">Choose which exit node the tray enables.</div>
        <n-select
          v-model:value="exitNodeSelection"
          :options="[
            { label: 'Previous exit node', value: 'previous' },
            { label: 'Recommended exit node', value: 'recommended' },
          ]" />
        <n-divider />
        <div class="settings-label">Control URL</div>
        <div class="settings-help control-url-help">Use a Headscale or alternate Tailscale control server.</div>
        <n-input
          v-model:value="controlURL"
          type="url"
          placeholder="https://headscale.example.com"
          clearable
          aria-label="Control URL"
          @update:value="controlURLDirty = true" />
        <n-divider />
        <div class="settings-label">Taildrop auto-save</div>
        <div class="settings-help control-url-help">Leave empty to accept incoming files manually.</div>
        <n-input-group>
          <n-input
            v-model:value="taildropDirectory"
            placeholder="Select a directory"
            clearable
            aria-label="Taildrop auto-save directory" />
          <n-button @click="browseTaildropDirectory">Browse</n-button>
        </n-input-group>
      </n-tab-pane>
      <n-tab-pane name="appearance" tab="Appearance">
        <n-form label-placement="left" label-width="100" size="small">
          <n-form-item label="Color mode">
            <n-select v-model:value="theme" :options="prefStore.themeOption.map(option => ({
              value: option.value,
              label: option.value === 'auto' ? 'System' : option.value[0].toUpperCase() + option.value.slice(1),
            }))" />
          </n-form-item>
          <n-form-item label="Theme">
            <n-select v-model:value="themePreset" :options="themePresets" />
          </n-form-item>
          <n-form-item label="Font">
            <n-select v-model:value="font" :options="fontOptions" filterable tag placeholder="System UI" />
          </n-form-item>
          <n-form-item label="Font size">
            <n-input-number v-model:value="fontSize" :min="10" :max="24" :step="1" />
          </n-form-item>
        </n-form>
        <div class="font-preview" :style="{
          fontFamily: font ? `${JSON.stringify(font)}, system-ui, sans-serif` : 'system-ui, sans-serif',
          fontSize: `${Math.min(24, Math.max(10, fontSize || 14))}px`,
        }">
          The quick brown fox jumps over the lazy dog.
        </div>
        <n-divider />
        <div class="settings-row settings-row-inline">
          <div>
            <div class="settings-label">Native title bar</div>
            <div class="settings-help">Use your desktop's window frame and controls.</div>
          </div>
          <n-switch v-model:value="nativeTitlebar" aria-label="Use native title bar" />
        </div>
      </n-tab-pane>
    </n-tabs>
    <template #footer>
      <n-flex justify="end">
        <n-button :disabled="saving" @click="visible = false">Cancel</n-button>
        <n-button type="primary" :loading="saving" @click="save">Save</n-button>
      </n-flex>
    </template>
  </n-modal>
</template>

<style lang="scss" scoped>
.settings-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  min-height: 44px;
}

.settings-row-inline {
  width: 100%;
}

.settings-label {
  font-weight: 600;
}

.settings-help {
  margin-top: 2px;
  font-size: 12px;
  opacity: 0.68;
}

.control-url-help {
  margin-bottom: 8px;
}

.font-preview {
  margin-top: 4px;
  padding: 10px 12px;
  border: 1px solid v-bind('prefStore.isDark ? "#ffffff24" : "#0000001f"');
  border-radius: 4px;
}

.refresh-interval {
  width: 150px;
}
</style>
