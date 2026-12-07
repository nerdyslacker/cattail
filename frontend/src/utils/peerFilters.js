export function filterPeers(peers, search, showOffline) {
    const query = search.trim().toLowerCase()

    return peers.filter(peer => {
        if (!showOffline && !peer.online && !peer.exit_node && !peer.exit_node_option) {
            return false
        }

        return !query || [peer.name, peer.dns_name, ...(peer.ips ?? [])]
            .some(value => value?.toLowerCase().includes(query))
    })
}
