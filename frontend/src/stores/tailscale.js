import { defineStore } from 'pinia'
// import { endsWith, get, isEmpty, map, now, size } from 'lodash'
import { Events } from '@wailsio/runtime'
import {
    Accounts,
    CopyClipboard,
    RemoveFile,
    SelectDirectory,
    AcceptFile,
    CurrentAccount,
    Namespaces,
    Files,
    Self,
    SetExitNode,
    SwitchTo,
    UploadFile,
    AdvertiseExitNode,
    AdvertiseRoutes,
    AllowLANAccess,
    AcceptRoutes,
    AcceptDNS,
    RunSSH,
    NetworkCheck,
    SetControlURL,
    ConnectTailscaleSSH,
    ConnectDirectSSH,
    CloseSSHSession,
    Start,
    Stop,
    GetStatus,
    UpdateStatus,
    SetTrayVisible,
    PingPeer,
    MullvadNodes,
    SetMullvadExitNode,
    AdvancedPreferences,
    SetAdvancedPreferences,
} from 'bindings/tailscaleservice.js'
// import humanizeDuration from 'humanize-duration'

const useTailScaleStore = defineStore('tailScaleStore', {
    state: () => ({
        account: '',
        otherAccounts: [],
        files: [],
        namespaces: null,
        self: {},
        selectedPeer: null,
        peerSelectionVersion: 0,
        appRunning: true,
        timer: null,
        sshSessions: [],
        networkCheck: null,
        networkCheckRunning: false,
        mullvadNodes: [],
        advancedPreferences: null,
    }),
    getters: {
        activeMullvadNode: state => state.mullvadNodes.find(node => node.active) ?? null,
    },
    actions: {
        selectPeer(peer) {
            this.selectedPeer = peer
            this.peerSelectionVersion++
        },
        async load() {
            if (!this.appRunning) {
                return
            }

            this.account = await CurrentAccount()
            this.otherAccounts = await Accounts()
            this.files = await Files()
            this.namespaces = await Namespaces()
            this.self = await Self()
            this.mullvadNodes = await MullvadNodes()
            if (this.selectedPeer === null) {
                this.selectedPeer = this.self
            } else {
                this.namespaces.forEach((namespace) => {
                    namespace.peers.forEach((peer) => {
                        if (peer.dns_name === this.selectedPeer.dns_name) {
                            this.selectedPeer = peer
                        }
                    })
                })
            }
        },
        async start() {
            await Start()
        },
        async stop() {
            await Stop()
        },     
        async getStatus() {
            return await GetStatus()
        },
        async updateStatus(prevOnline) {
            return await UpdateStatus(prevOnline)
        },
        async setTrayVisible(visible) {
            await SetTrayVisible(visible)
        },
        async switchAccount(name) {
            await SwitchTo(name)
        },
        async setExitNode(event) {
            event.target.disabled = true
            Events.Once('exit_node_connect', () => {
                event.target.disabled = false
            })
            await SetExitNode(this.selectedPeer.dns_name)
        },
        async advertiseExitNode(event) {
            event.target.disabled = true
            Events.Once('advertise_exit_node_done', async () => {
                event.target.disabled = false
                this.self = await Self()
            })
            await AdvertiseExitNode(this.selectedPeer.dns_name)
        },
        async advertiseRoutes(routes) {
            await AdvertiseRoutes(routes)
        }, 
        async allowLANAccess(allow) {
            await AllowLANAccess(allow)
        },
        async acceptRoutes(accept) {
            await AcceptRoutes(accept)
        },
        async acceptDNS(accept) {
            await AcceptDNS(accept)
        },
        async runSSH(run) {
            await RunSSH(run)
        },
        async runNetworkCheck() {
            if (this.networkCheckRunning) {
                return
            }
            this.networkCheckRunning = true
            try {
                this.networkCheck = await NetworkCheck()
            } finally {
                this.networkCheckRunning = false
            }
        },
        pingPeer(address) {
            return PingPeer(address)
        },
        async setMullvadExitNode(nodeID) {
            await SetMullvadExitNode(nodeID)
            await this.load()
            this.selectPeer(this.self)
        },
        async loadAdvancedPreferences() {
            this.advancedPreferences = await AdvancedPreferences()
            return this.advancedPreferences
        },
        async setAdvancedPreferences(edits) {
            await SetAdvancedPreferences(edits)
            return await this.loadAdvancedPreferences()
        },
        async setControlURL(controlURL) {
            await SetControlURL(controlURL)
        },
        async acceptFile(profileID, name) {
            await AcceptFile(profileID, name)
        },
        async rejectFile(profileID, name) {
            await RemoveFile(profileID, name)
        },
        async selectDirectory() {
            return await SelectDirectory()
        },
        async copyClipboard(name) {
            await CopyClipboard(name)
        },
        async sendFile(name) {
            await UploadFile(name)
        },
        dateDiff(ref) {
            const date = new Date(ref)
            const now = new Date()
            const res = (now - date) / 1000
            // const res = Math.round(now - date)
            // return humanizeDuration(res, { units: ["d"], round: true}) + ' ago'
            if (res < 3600) {
                return Math.round(res / 60) + ' minutes ago'
            } else if (res < 86400) {
                return Math.round(res / 3600) + ' hours ago'
            } else {
                return Math.round(res / 86400) + ' days ago'
            }
        },
        humanFileSize(bytes, si = false, dp = 1) {
            const thresh = si ? 1000 : 1024

            if (Math.abs(bytes) < thresh) {
                return bytes + ' B'
            }

            const units = si
                ? ['kB', 'MB', 'GB', 'TB', 'PB', 'EB', 'ZB', 'YB']
                : ['KiB', 'MiB', 'GiB', 'TiB', 'PiB', 'EiB', 'ZiB', 'YiB']
            let u = -1
            const r = 10 ** dp

            do {
                bytes /= thresh
                ++u
            } while (Math.round(Math.abs(bytes) * r) / r >= thresh && u < units.length - 1)

            return bytes.toFixed(dp) + ' ' + units[u]
        },
        async connectTailscaleSSH(peerName) {
            const sessionId = await ConnectTailscaleSSH(peerName)
            this.sshSessions.push({ id: sessionId, peerName })
            return sessionId
        },
        async connectDirectSSH(host, port, username, password, keyPath, trustUnknownHost) {
            const sessionId = await ConnectDirectSSH(host, port, username, password, keyPath, trustUnknownHost)
            this.sshSessions.push({ id: sessionId, peerName: host })
            return sessionId
        },
        async closeSSHSession(sessionId) {
            await CloseSSHSession(sessionId)
            this.sshSessions = this.sshSessions.filter(s => s.id !== sessionId)
        },
    },
})

export default useTailScaleStore
