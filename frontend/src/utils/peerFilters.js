export function filterPeers(peers, search, showOffline, includedTags = [], excludedTags = []) {
    const query = search.trim().toLowerCase()
    const included = new Set(includedTags)
    const excluded = new Set(excludedTags)

    return peers.filter(peer => {
        if (!showOffline && !peer.online && !peer.exit_node && !peer.exit_node_option) {
            return false
        }

        const tags = peer.tags ?? []
        if (included.size && !tags.some(tag => included.has(tag))) {
            return false
        }
        if (tags.some(tag => excluded.has(tag))) {
            return false
        }

        return !query || [peer.name, peer.dns_name, ...(peer.ips ?? [])]
            .some(value => value?.toLowerCase().includes(query))
    })
}
