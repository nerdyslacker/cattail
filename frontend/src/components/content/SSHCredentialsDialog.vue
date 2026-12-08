<script setup>
import { ref, watch } from 'vue'
import { useMessage } from 'naive-ui'
import useTailScaleStore from '../../stores/tailscale.js'
import { BrowsePrivateKey } from 'bindings/tailscaleservice.js'
import { GetSSHCredential, SaveSSHCredential } from 'bindings/preferencesservice.js'

const props = defineProps({
  show: { type: Boolean, default: false },
  peerName: { type: String, required: true },
  peerDNSName: { type: String, default: '' },
})

const emit = defineEmits(['update:show', 'connected'])

const tailScaleStore = useTailScaleStore()
const message = useMessage()

const deviceKey = () => props.peerDNSName || props.peerName

const method = ref('tailscale')
const host = ref('')
const port = ref(22)
const username = ref('root')
const password = ref('')
const privateKeyPath = ref('')
const trustUnknownHost = ref(false)
const connecting = ref(false)
const connectionError = ref('')

watch([() => props.show, deviceKey], async ([isOpen, key]) => {
  if (!isOpen) return
  method.value = 'tailscale'
  host.value = ''
  port.value = 22
  username.value = 'root'
  password.value = ''
  privateKeyPath.value = ''
  trustUnknownHost.value = false
  connectionError.value = ''
  if (!key) return
  try {
    const resp = await GetSSHCredential(key)
    if (props.show && deviceKey() === key && resp.success && resp.data) {
      method.value = 'direct'
      host.value = resp.data.host || ''
      port.value = resp.data.port || 22
      username.value = resp.data.username || 'root'
      privateKeyPath.value = resp.data.keyPath || ''
    }
  } catch {}
})

const handleShow = (val) => {
  if (!val) {
    emit('update:show', false)
  }
}

const browseKeyFile = async () => {
  try {
    const path = await BrowsePrivateKey()
    if (path) privateKeyPath.value = path
  } catch {}
}

const handleConnect = async () => {
  connecting.value = true
  connectionError.value = ''
  try {
    let sessionId
    if (method.value === 'tailscale') {
      const target = props.peerDNSName.replace(/\.$/, '') || props.peerName
      sessionId = await tailScaleStore.connectTailscaleSSH(target)
    } else {
      const key = deviceKey()
      const directHost = host.value || props.peerDNSName || props.peerName
      sessionId = await tailScaleStore.connectDirectSSH(
        directHost,
        port.value,
        username.value,
        password.value,
        privateKeyPath.value,
        trustUnknownHost.value,
      )
      try {
        const saved = await SaveSSHCredential(key, {
          host: directHost,
          port: port.value,
          username: username.value,
          keyPath: privateKeyPath.value,
        })
        if (!saved.success) message.warning('Connected, but SSH settings could not be saved: ' + saved.msg)
      } catch (e) {
        message.warning('Connected, but SSH settings could not be saved: ' + e)
      }
    }
    emit('connected', sessionId)
    emit('update:show', false)
  } catch (e) {
    connectionError.value = e instanceof Error ? e.message : String(e)
  } finally {
    connecting.value = false
  }
}
</script>

<template>
  <n-modal
    :show="show"
    :on-update:show="handleShow"
    :mask-closable="false"
    preset="card"
    title="SSH Connection"
    style="width: 480px"
    role="dialog"
    :bordered="true"
    closable
  >
    <n-radio-group v-model:value="method">
      <n-space vertical>
        <n-radio value="tailscale">
          Tailscale SSH (no credentials needed)
          <div style="font-size: 12px; color: #888; margin-top: 2px; padding-left: 2px;">
            Make sure SSH is advertised on the target host (<code>tailscale up --ssh</code>)
          </div>
        </n-radio>
        <n-radio value="direct">Direct SSH (credentials)</n-radio>
      </n-space>
    </n-radio-group>

    <n-alert v-if="connectionError" type="error" style="margin-top: 16px;">
      {{ connectionError }}
    </n-alert>

    <template v-if="method === 'direct'">
      <n-divider />
      <n-form label-placement="top">
        <n-form-item label="Host">
          <n-input v-model:value="host" :placeholder="peerDNSName || peerName" />
        </n-form-item>
        <n-form-item label="Port">
          <n-input-number v-model:value="port" :min="1" :max="65535" />
        </n-form-item>
        <n-form-item label="Username">
          <n-input v-model:value="username" placeholder="root" />
        </n-form-item>
        <n-form-item label="Password">
          <n-input v-model:value="password" type="password" placeholder="(optional if using key)" />
        </n-form-item>
        <n-form-item label="SSH Private Key">
          <n-input-group>
            <n-input v-model:value="privateKeyPath" placeholder="Path to private key" />
            <n-button @click="browseKeyFile" secondary>Browse</n-button>
          </n-input-group>
        </n-form-item>
        <n-checkbox v-model:checked="trustUnknownHost">
          Trust and save this host key if it is new
        </n-checkbox>
      </n-form>
    </template>

    <template #footer>
      <n-space justify="end">
        <n-button @click="emit('update:show', false)">Cancel</n-button>
        <n-button type="primary" @click="handleConnect" :loading="connecting">
          Connect
        </n-button>
      </n-space>
    </template>
  </n-modal>
</template>
