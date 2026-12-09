<script setup>
import { h, computed, nextTick, onBeforeUnmount, ref, reactive, watch } from 'vue'
import { useThemeVars, NButton, useMessage } from 'naive-ui'
const themeVars = useThemeVars()
const message = useMessage()
import useTailScaleStore from '../../stores/tailscale.js'
import { Cog, CopyRegular, FileUpload, Plus, TrashAlt, Terminal, Times } from '@vicons/fa'
const tailScaleStore = useTailScaleStore()
import SSHCredentialsDialog from './SSHCredentialsDialog.vue'
import SSHTerminal from './SSHTerminal.vue'
import IconButton from '@/components/common/IconButton.vue'
import { nextSSHSessionId } from '@/utils/sshSessions.js'
import { appendPingSample, createPeerPingLoop } from '@/utils/peerPing.js'

const emit = defineEmits(['open-settings'])

const accountOptions = computed(() => tailScaleStore.otherAccounts.map(acc => {
  return {
    label: acc,
    key: acc
  }
}));

const handleAccountSelect = (key) => {
  tailScaleStore.switchAccount(key)
}

const files = computed(() => tailScaleStore.files && tailScaleStore.files.map(file => {
  return {
    filename: file.name,
    size: tailScaleStore.humanFileSize(file.size),
    profileID: file.profile_id,
  }
}));

const columns = [
  {
    title: 'Filename',
    key: 'filename',
    sorter: 'default'
  },
  {
    title: 'Size',
    key: 'size'
  },
  {
    title: 'Actions',
    key: 'actions',
    render(row) {
      return [h(
        NButton,
        {
          strong: true,
          tertiary: true,
          size: 'small',
          type: 'success',
          style: {
            marginRight: '6px'
          },
          onClick: () => tailScaleStore.acceptFile(row.profileID, row.filename)
        },
        { default: () => 'Accept' }
      ), h(
        NButton,
        {
          strong: true,
          tertiary: true,
          size: 'small',
          type: 'error',
          onClick: () => tailScaleStore.rejectFile(row.profileID, row.filename)
        },
        { default: () => 'Reject' }
      )]
    }
  }
]

const data = ref(files)
const dataTableInstRef = ref(null)
 
const selected_peer = computed(() => tailScaleStore.selectedPeer)
const detailsCard = ref(null)
const detailsColumns = ref(2)
let detailsObserver

watch(detailsCard, card => {
  detailsObserver?.disconnect()
  if (!card) return
  detailsObserver = new ResizeObserver(([entry]) => {
    detailsColumns.value = entry.contentRect.width < 640 ? 1 : 2
  })
  detailsObserver.observe(card.$el || card)
})

onBeforeUnmount(() => detailsObserver?.disconnect())

const formatTimestamp = value => {
  const date = new Date(value)
  return value && !Number.isNaN(date.getTime()) && date.getUTCFullYear() > 1
    ? tailScaleStore.dateDiff(value)
    : 'Unknown'
}

const formatBytes = value => value == null ? 'Unknown' : tailScaleStore.humanFileSize(value)
const networkCheck = computed(() => tailScaleStore.networkCheck)
const formatCheck = value => value == null ? 'Unknown' : value ? 'Yes' : 'No'
const formatIPCheck = (available, address) => available ? address || 'Available' : 'Unavailable'

const runNetworkCheck = async () => {
  try {
    await tailScaleStore.runNetworkCheck()
  } catch (e) {
    message.error('Network check failed: ' + e)
  }
}

const onToggleSetExitNode = async (event) => {
  await tailScaleStore.setExitNode(event);
  selected_peer.value.exit_node = !selected_peer.value.exit_node;
}

const onToggleAdvertiseExitNode = async (event) => {
  await tailScaleStore.advertiseExitNode(event);
  selected_peer.value.exit_node_option = !selected_peer.value.exit_node_option;
}

const onToggleAllowLANAccess = async (checked) => {
  await tailScaleStore.allowLANAccess(checked);
  selected_peer.value.allow_lan_access = checked;
}

const onToggleAcceptRoutes = async (checked) => {
  await tailScaleStore.acceptRoutes(checked);
  selected_peer.value.accept_routes = checked;
}

const changingDNS = ref(false)

const onToggleAcceptDNS = async (checked) => {
  changingDNS.value = true
  try {
    await tailScaleStore.acceptDNS(checked)
    selected_peer.value.accept_dns = checked
  } catch (e) {
    message.error('Failed to update DNS preference: ' + e)
  } finally {
    changingDNS.value = false
  }
}

const onToggleRunSSH = async (checked) => {
  await tailScaleStore.runSSH(checked);
  selected_peer.value.run_ssh = checked;
}

const showModalRef = ref(false);
const showModal = showModalRef;
const routes = ref([...new Set(selected_peer?.value?.advertised_routes || [])]);
const routeValue = ref(null);

const onClickAdvertiseRoutes = async () => {
  if (routeValue.value) {
    const newRoutes = routeValue.value
      .split(',')
      .map((route) => route.trim())
      .filter((route) => route !== '');

    newRoutes.forEach((route) => {
      if (!routes.value.includes(route)) {
        routes.value.push(route);
      }
    });
  }
  
  await tailScaleStore.advertiseRoutes(routes.value.join(','));
  selected_peer.value.advertised_routes = [...new Set(routes.value)];

  showModalRef.value = false;
  routeValue.value = null;
}

const onClickRemoveRoute = async (route) => {
  routes.value = routes.value.filter((r) => r !== route);
  await tailScaleStore.advertiseRoutes(routes.value.join(','));
  selected_peer.value.advertised_routes = [...new Set(routes.value)];
}

const onModalCancel = () => {
  showModalRef.value = false
};

const showSSHDialog = ref(false)
const sshTargetPeer = ref(null)
const activeTab = ref('general')
const sshSubTab = ref(null)
const pingRunning = ref(false)
const pingLatest = ref(null)
const pingHistory = ref([])
let pingLoop = null

const isSelectedSelf = computed(() => selected_peer.value?.id === tailScaleStore.self?.id)
const pingAvailable = computed(() => !isSelectedSelf.value && selected_peer.value?.online && selected_peer.value?.ips?.length)
const pingMax = computed(() => Math.max(1, ...pingHistory.value.filter(value => value !== null)))
const pingBarHeight = value => value === null ? '0' : `${Math.max(6, value / pingMax.value * 100)}%`

const stopPing = () => {
  pingLoop?.stop()
  pingLoop = null
  pingRunning.value = false
}

const startPing = () => {
  if (!pingAvailable.value || pingRunning.value) return
  const address = selected_peer.value.ips[0]
  pingLoop = createPeerPingLoop({
    ping: () => tailScaleStore.pingPeer(address),
    onResult: result => {
      pingLatest.value = result
      pingHistory.value = appendPingSample(pingHistory.value, result.success ? result.latency_ms : null)
      if (!result.success) pingRunning.value = false
    },
    onError: error => {
      pingLatest.value = { success: false, error: String(error) }
      pingRunning.value = false
    },
  })
  pingRunning.value = true
  pingLoop.start()
}

const togglePing = () => pingRunning.value ? stopPing() : startPing()

const openSSHDialog = () => {
  sshTargetPeer.value = selected_peer.value
  showSSHDialog.value = true
}

const onSSHConnected = async (sessionId) => {
  activeTab.value = 'ssh-sessions'
  await nextTick()
  sshSubTab.value = sessionId
}

const closeSSHTab = async (sessionId) => {
  const nextSessionId = nextSSHSessionId(tailScaleStore.sshSessions, sessionId)
  await tailScaleStore.closeSSHSession(sessionId)
  if (sshSubTab.value === sessionId) {
    await nextTick()
    sshSubTab.value = nextSessionId
  }
}

watch(() => tailScaleStore.peerSelectionVersion, () => {
  activeTab.value = 'general'
})

watch(() => selected_peer.value?.id, () => {
  stopPing()
  pingLatest.value = null
  pingHistory.value = []
})

watch(activeTab, tab => {
  if (tab !== 'general') stopPing()
})

watch(pingAvailable, available => {
  if (!available) stopPing()
})

onBeforeUnmount(stopPing)

const handleTabClose = (tabName) => {
  if (tabName.startsWith('ssh-')) {
    const sessionId = tabName.substring(4)
    closeSSHTab(sessionId)
  }
}

</script>

<template>
  <div class="content-container flex-box-v">
    <n-tabs v-model:value="activeTab" default-value="general" type="line" placement="top" size="large"
      tab-style="padding-left: 10px; padding-right: 10px;" animated @close="handleTabClose">
      <n-tab-pane name="general" tab="General">
        <n-scrollbar>
          <n-space v-if="selected_peer != null" vertical :wrap-item="false" style="padding: 0 10px 25px 10px;">
            <n-card ref="detailsCard" title="Information" size="small">
              <template v-if="selected_peer.dns_name !== tailScaleStore.self.dns_name" #header-extra>
                <n-flex :size="6" :wrap="false">
                  <n-button size="small" @click="tailScaleStore.sendFile(selected_peer.dns_name)">
                    <template #icon><n-icon :component="FileUpload" /></template>
                    Send files
                  </n-button>
                  <n-button size="small" :disabled="!selected_peer.online" @click="openSSHDialog">
                    <template #icon><n-icon :component="Terminal" /></template>
                    SSH
                  </n-button>
                </n-flex>
              </template>
              <n-list :class="['peer-details', { 'peer-details--single': detailsColumns === 1 }]" hoverable>
                <n-list-item class="detail-wide">
                  <template #prefix><n-tag>Addresses</n-tag></template>
                  <n-flex class="detail-list" :size="6">
                    <n-button v-for="ip in selected_peer.ips" :key="ip" size="tiny" type="primary" ghost
                      @click="tailScaleStore.copyClipboard(ip)">
                      {{ ip }}
                    </n-button>
                  </n-flex>
                </n-list-item>
                <n-list-item class="detail-wide">
                  <template #prefix><n-tag>Tailscale ID</n-tag></template>
                  <template #suffix>
                    <n-button aria-label="Copy Tailscale ID" @click="tailScaleStore.copyClipboard(selected_peer.id)">
                      <n-icon :component="CopyRegular" size="16" />
                    </n-button>
                  </template>
                  <div class="detail-value">
                    <n-ellipsis class="detail-text">{{ selected_peer.id }}</n-ellipsis>
                  </div>
                </n-list-item>
                <n-list-item class="detail-wide">
                  <template #prefix><n-tag>DNS name</n-tag></template>
                  <template #suffix>
                    <n-button aria-label="Copy DNS name" @click="tailScaleStore.copyClipboard(selected_peer.dns_name)">
                      <n-icon :component="CopyRegular" size="16" />
                    </n-button>
                  </template>
                  <div class="detail-value">
                    <n-ellipsis class="detail-text">{{ selected_peer.dns_name }}</n-ellipsis>
                  </div>
                </n-list-item>
                <n-list-item v-if="selected_peer.public_key" class="detail-wide">
                  <template #prefix><n-tag>Public key</n-tag></template>
                  <template #suffix>
                    <n-button aria-label="Copy public key" @click="tailScaleStore.copyClipboard(selected_peer.public_key)">
                      <n-icon :component="CopyRegular" size="16" />
                    </n-button>
                  </template>
                  <div class="detail-value">
                    <n-ellipsis class="detail-text">{{ selected_peer.public_key }}</n-ellipsis>
                  </div>
                </n-list-item>
                <n-list-item v-if="isSelectedSelf && tailScaleStore.activeMullvadNode" class="detail-wide">
                  <template #prefix><n-tag>Exit node</n-tag></template>
                  <div class="detail-value">
                    {{ tailScaleStore.activeMullvadNode.city }}, {{ tailScaleStore.activeMullvadNode.country }} ·
                    {{ tailScaleStore.activeMullvadNode.name }}
                  </div>
                </n-list-item>
                <n-list-item class="detail-left">
                  <template #prefix><n-tag>Hostname</n-tag></template>
                  <template #suffix>
                    <n-button aria-label="Copy hostname" @click="tailScaleStore.copyClipboard(selected_peer.name)">
                      <n-icon :component="CopyRegular" size="16" />
                    </n-button>
                  </template>
                  <div class="detail-value">
                    <n-ellipsis class="detail-text">{{ selected_peer.name }}</n-ellipsis>
                  </div>
                </n-list-item>
                <n-list-item class="detail-right">
                  <template #prefix><n-tag>OS</n-tag></template>
                  <div class="detail-value">{{ selected_peer.os }}</div>
                </n-list-item>
                <n-list-item class="detail-left">
                  <template #prefix><n-tag>Created</n-tag></template>
                  <div class="detail-value">{{ formatTimestamp(selected_peer.created_at) }}</div>
                </n-list-item>
                <n-list-item class="detail-right">
                  <template #prefix><n-tag>Last seen</n-tag></template>
                  <div class="detail-value">
                    {{ selected_peer.dns_name === tailScaleStore.self.dns_name || selected_peer.online
                      ? 'now'
                      : formatTimestamp(selected_peer.last_seen) }}
                  </div>
                </n-list-item>
                <n-list-item class="detail-left">
                  <template #prefix><n-tag>Last update</n-tag></template>
                  <div class="detail-value">{{ formatTimestamp(selected_peer.last_write) }}</div>
                </n-list-item>
                <n-list-item class="detail-right">
                  <template #prefix><n-tag>Last handshake</n-tag></template>
                  <div class="detail-value">{{ formatTimestamp(selected_peer.last_handshake) }}</div>
                </n-list-item>
                <n-list-item class="detail-left">
                  <template #prefix><n-tag>Received</n-tag></template>
                  <div class="detail-value">{{ formatBytes(selected_peer.rx_bytes) }}</div>
                </n-list-item>
                <n-list-item class="detail-right detail-sent">
                  <template #prefix><n-tag>Sent</n-tag></template>
                  <div class="detail-value">{{ formatBytes(selected_peer.tx_bytes) }}</div>
                </n-list-item>
                <n-list-item v-if="selected_peer.location" class="detail-wide">
                  <template #prefix><n-tag>Location</n-tag></template>
                  <div class="detail-value">
                    {{ [selected_peer.location.city, selected_peer.location.country].filter(Boolean).join(', ') }}
                    <n-tag v-if="selected_peer.location.city_code" size="small">
                      {{ selected_peer.location.city_code }}
                    </n-tag>
                    <n-tag v-if="selected_peer.location.country_code" size="small">
                      {{ selected_peer.location.country_code }}
                    </n-tag>
                  </div>
                </n-list-item>
                <n-list-item v-if="selected_peer.tags?.length" class="detail-wide">
                  <template #prefix><n-tag>Tags</n-tag></template>
                  <n-flex class="detail-list" :size="6">
                    <n-tag v-for="tag in selected_peer.tags" :key="tag" size="small">
                      {{ tag }}
                    </n-tag>
                  </n-flex>
                </n-list-item>
              </n-list>
            </n-card>
            <n-card title="Options" size="small">
              <n-list hoverable>
                <n-list-item v-if="selected_peer.dns_name !== tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Use exit node</n-tag>
                  </template>
                  <n-thing style="text-align: right;">
                    <n-switch v-if="!selected_peer.online || !selected_peer.exit_node_option" size="large"
                    @click="onToggleSetExitNode" disabled />
                    <n-switch v-else size="large" @click="onToggleSetExitNode" :value="selected_peer.exit_node" />
                  </n-thing>
                </n-list-item>
                <n-list-item v-if="selected_peer.dns_name === tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Advertise exit node</n-tag>
                  </template>
                  <n-thing  style="text-align: right;">
                    <n-switch size="large" @click="onToggleAdvertiseExitNode"  :value="selected_peer.exit_node_option" />
                  </n-thing>
                </n-list-item>
                <n-list-item v-if="selected_peer.dns_name === tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Allow LAN access</n-tag>
                  </template>
                  <n-thing style="text-align: right;">
                    <n-switch size="large" @update:value="onToggleAllowLANAccess"  :value="selected_peer.allow_lan_access" />
                  </n-thing>
                </n-list-item>
                <n-list-item v-if="selected_peer.dns_name === tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Accept routes</n-tag>
                  </template>
                  <n-thing style="text-align: right;">
                    <n-switch size="large" @update:value="onToggleAcceptRoutes" :value="selected_peer.accept_routes" />
                  </n-thing>
                </n-list-item>
                <n-list-item v-if="selected_peer.dns_name === tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Accept DNS</n-tag>
                  </template>
                  <n-thing style="text-align: right;">
                    <n-switch size="large" :loading="changingDNS" :disabled="changingDNS"
                      @update:value="onToggleAcceptDNS" :value="selected_peer.accept_dns" />
                  </n-thing>
                </n-list-item>
                <n-list-item v-if="selected_peer.dns_name === tailScaleStore.self.dns_name">
                  <template #prefix>
                    <n-tag>Run SSH</n-tag>
                  </template>
                  <n-thing style="text-align: right;">
                    <n-switch size="large" @update:value="onToggleRunSSH" :value="selected_peer.run_ssh" />
                  </n-thing>
                </n-list-item>
              </n-list>
            </n-card>
            <n-card v-if="isSelectedSelf" title="Advertised Routes" size="small">
              <template #header-extra>
                <n-button @click="showModal = true">
                  <n-icon :component="Plus" size="16" :depth="1" />
                </n-button>
                <n-modal
                  v-model:show="showModal"
                  :mask-closable="false"
                  preset="dialog"
                  :show-icon="false"
                  title="Add IP"
                  positive-text="Add"
                  negative-text="Cancel"
                  @positive-click="onClickAdvertiseRoutes"
                  @negative-click="onModalCancel"
                >
                  <n-input v-model:value="routeValue" type="text" placeholder="IP prefix to advertise" />
                </n-modal>
              </template>
              <n-list hoverable>
                <n-list-item v-for="route in selected_peer.advertised_routes">
                  {{ route }}
                  <template #suffix>
                    <n-button @click="onClickRemoveRoute(route)">
                      <n-icon :component="TrashAlt" size="16" :depth="1" />
                    </n-button>
                  </template>
                </n-list-item>
                <n-list-item v-if="selected_peer.advertised_routes == null || selected_peer.advertised_routes?.length === 0">
                  <p style="text-align: center;">No advertised routes</p>
                </n-list-item>
              </n-list>
            </n-card>
            <n-card v-if="selected_peer.dns_name === tailScaleStore.self.dns_name" title="Network Check" size="small">
              <template #header-extra>
                <n-button size="small" :loading="tailScaleStore.networkCheckRunning"
                  :disabled="tailScaleStore.networkCheckRunning" @click="runNetworkCheck">
                  Run check
                </n-button>
              </template>
              <n-text v-if="networkCheck == null" depth="3">Not run yet</n-text>
              <n-descriptions v-else class="network-check" :column="detailsColumns" label-placement="left" bordered
                size="small">
                <n-descriptions-item label="Last run">
                  <div class="detail-value">{{ new Date(networkCheck.ran_at).toLocaleString() }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="UDP">
                  <div class="detail-value">{{ formatCheck(networkCheck.udp) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="IPv4">
                  <div class="detail-value">{{ formatIPCheck(networkCheck.ipv4, networkCheck.ipv4_address) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="IPv6">
                  <div class="detail-value">{{ formatIPCheck(networkCheck.ipv6, networkCheck.ipv6_address) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="UPnP">
                  <div class="detail-value">{{ formatCheck(networkCheck.upnp) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="PMP">
                  <div class="detail-value">{{ formatCheck(networkCheck.pmp) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="PCP">
                  <div class="detail-value">{{ formatCheck(networkCheck.pcp) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="Captive portal">
                  <div class="detail-value">{{ formatCheck(networkCheck.captive_portal) }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="Preferred DERP" :span="detailsColumns">
                  <div class="detail-value">{{ networkCheck.preferred_derp }}</div>
                </n-descriptions-item>
                <n-descriptions-item label="DERP latencies" :span="detailsColumns">
                  <n-flex class="latency-list" :size="6" justify="end">
                    <n-tag v-for="item in networkCheck.derp_latencies" :key="item.region" size="small">
                      {{ item.region }} · {{ item.latency }}
                    </n-tag>
                    <n-text v-if="networkCheck.derp_latencies.length === 0" depth="3">Unavailable</n-text>
                  </n-flex>
                </n-descriptions-item>
              </n-descriptions>
            </n-card>
            <n-card v-if="!isSelectedSelf" title="Ping" size="small">
              <template #header-extra>
                <n-button size="small" :type="pingRunning ? 'error' : 'primary'"
                  :disabled="!pingAvailable && !pingRunning" @click="togglePing">
                  {{ pingRunning ? 'Stop' : 'Start' }}
                </n-button>
              </template>
              <n-flex vertical :size="8">
                <n-flex justify="space-between" align="center" :wrap="false" aria-live="polite">
                  <n-text v-if="!selected_peer.online" depth="3">Peer is offline</n-text>
                  <n-text v-else-if="pingLatest?.success">
                    {{ pingLatest.latency_ms.toFixed(1) }} ms
                  </n-text>
                  <n-text v-else-if="pingLatest?.error" type="error">{{ pingLatest.error }}</n-text>
                  <n-text v-else depth="3">{{ pingRunning ? 'Pinging…' : 'Not pinged yet' }}</n-text>
                  <n-tag v-if="pingLatest?.success" size="small">{{ pingLatest.path }}</n-tag>
                </n-flex>
                <div v-if="pingHistory.length" class="ping-history" role="img"
                  :aria-label="`Latency history with ${pingHistory.length} samples`">
                  <span v-for="(sample, index) in pingHistory" :key="index" class="ping-sample"
                    :class="{ 'ping-sample--failed': sample === null }" :style="{ height: pingBarHeight(sample) }"
                    :title="sample === null ? 'No reply' : `${sample.toFixed(1)} ms`" />
                </div>
              </n-flex>
            </n-card>
          </n-space>
          <n-space v-else vertical>
            <n-skeleton height="40px" :repeat="5" style="margin-top: 8px;" :sharp="false" />
            <n-skeleton height="40px" width="66%" :sharp="false" />
          </n-space>
        </n-scrollbar>
      </n-tab-pane>
      <n-tab-pane name="files" :tab="`Files (${files && files.length})`">
        <n-scrollbar>
          <n-space vertical style="padding-left: 10px; padding-right: 10px;">
            <n-data-table ref="dataTableInstRef" :columns="columns" :data="data" />
          </n-space>
        </n-scrollbar>
      </n-tab-pane>
      <n-tab-pane name="ssh-sessions" tab="SSH Sessions" class="content-sub-tab-pane" display-directive="show">
        <div v-if="tailScaleStore.sshSessions.length === 0" class="ssh-empty">
          <n-empty description="No active SSH sessions" />
        </div>
        <n-tabs
          v-else
          v-model:value="sshSubTab"
          type="line"
          animated
          :default-value="tailScaleStore.sshSessions[0]?.id"
          class="ssh-sub-tabs"
        >
          <n-tab-pane
            v-for="session in tailScaleStore.sshSessions"
            :key="session.id"
            :name="session.id"
            display-directive="show"
          >
            <template #tab>
              <n-space align="center" :size="4" :wrap="false">
                <span>{{ session.peerName }}</span>
                <n-button text size="tiny" @click.stop="closeSSHTab(session.id)" style="padding: 0 4px">
                  <n-icon :component="Times" size="12" />
                </n-button>
              </n-space>
            </template>
            <div style="padding: 4px; height: 100%; box-sizing: border-box;">
              <SSHTerminal
                :session-id="session.id"
                :peer-name="session.peerName"
                :active="sshSubTab === session.id"
                @close="closeSSHTab(session.id)"
              />
            </div>
          </n-tab-pane>
        </n-tabs>
      </n-tab-pane>
      <template #suffix>
        <n-flex :size="6" align="center" :wrap="false" style="padding-right: 10px;">
          <n-dropdown trigger="click" :options="accountOptions" @select="handleAccountSelect">
            <n-tooltip trigger="hover" placement="bottom" :show-arrow="false">
              <template #trigger>
                <n-button>{{ tailScaleStore.account }}</n-button>
              </template>
              Click to switch accounts
            </n-tooltip>
          </n-dropdown>
          <icon-button :icon="Cog" tooltip="Settings" :size="17" @click="emit('open-settings')" />
        </n-flex>
      </template>
    </n-tabs>
    <SSHCredentialsDialog
      v-model:show="showSSHDialog"
      :peer-name="sshTargetPeer?.name || ''"
      :peer-dns-name="sshTargetPeer?.dns_name || ''"
      @connected="onSSHConnected"
    />
  </div>
</template>

<style lang="scss" scoped>
@import '@/styles/content';

.content-container {
  box-sizing: border-box;
  background-color: v-bind('themeVars.tabColor');

  :deep(.n-tabs) {
    display: flex;
    flex-direction: column;
    height: 100%;
  }

  :deep(.n-tabs-content) {
    flex: 1;
    min-height: 0;
  }

  :deep(.n-tabs-pane-wrapper) {
    flex: 1;
    min-height: 0;
  }

  :deep(.n-tab-pane) {
    height: 100%;
  }
}

.peer-details {
  display: grid;
  grid-auto-flow: row dense;
  grid-template-columns: repeat(2, minmax(0, 1fr));

  :deep(.detail-left) {
    grid-column: 1;
  }

  :deep(.detail-right) {
    grid-column: 2;
  }

  :deep(.detail-wide) {
    grid-column: 1 / -1;
  }

  :deep(.detail-sent .n-list-item__divider) {
    background-color: var(--n-merged-border-color);
  }

  :deep(.n-list-item__main) {
    min-width: 0;
  }

  &--single {
    display: block;
  }
}

.detail-value {
  display: flex;
  min-width: 0;
  align-items: center;
  justify-content: flex-start;
  gap: 6px;
  overflow: hidden;
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.detail-text {
  flex: 1;
  min-width: 0;
}

.detail-list {
  width: 100%;
}

.network-check {
  :deep(.n-descriptions-table-header) {
    width: 7.5rem;
  }
}

.latency-list {
  width: 100%;
}

.ping-history {
  display: flex;
  align-items: flex-end;
  gap: 2px;
  height: 72px;
}

.ping-sample {
  flex: 1 1 0;
  min-width: 2px;
  max-width: 12px;
  background: v-bind('themeVars.primaryColor');
}

.ping-sample--failed {
  height: 2px !important;
  background: v-bind('themeVars.errorColor');
}
</style>

<style lang="scss">
.content-sub-tab {
  background-color: v-bind('themeVars.tabColor');
  height: 100%;
}

.content-sub-tab-pane {
  padding: 0 !important;
  height: 100%;
  background-color: v-bind('themeVars.tabColor');
  overflow: hidden;
  display: flex;
  flex-direction: column;
}

.content-sub-tab-pane > div {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.ssh-empty {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.ssh-sub-tabs {
  height: 100%;
  display: flex;
  flex-direction: column;
}

.ssh-sub-tabs .n-tabs-nav {
  --tab-gap: 0px;
  gap: 0;
}

.ssh-sub-tabs .n-tabs-nav-scroll {
  overflow: visible;
  transform: none !important;
}

.ssh-sub-tabs .n-tabs-nav .n-tabs-tab {
  margin-right: 0;
  padding-left: 12px;
  padding-right: 12px;
}

.ssh-sub-tabs .n-tabs-tab-pad {
  display: none;
}

.ssh-sub-tabs .n-tabs-nav .n-tabs-tab:first-child {
  margin-left: 0;
}

.ssh-sub-tabs .n-tabs-pane-wrapper {
  flex: 1;
  min-height: 0;
}

.ssh-sub-tabs .n-tab-pane {
  height: 100%;
}

.n-tabs .n-tabs-bar {
  transition: none !important;
}

.n-upload-trigger+.n-upload-file-list {
  margin-top: 0 !important;
  margin-left: 5px;
}

.n-upload-file-list .n-upload-file .n-upload-file-info {
  padding-top: 3px !important;
  padding-bottom: 3px !important;
}
</style>
