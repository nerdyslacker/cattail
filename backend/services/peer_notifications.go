package services

import (
	"sort"

	"tailscale.com/ipn/ipnstate"
)

type peerSnapshot map[string]string

type peerChange struct {
	ID   string
	Name string
}

type peerChangeTracker struct {
	scope string
	peers peerSnapshot
}

func (tracker *peerChangeTracker) update(scope string, current peerSnapshot) ([]peerChange, []peerChange) {
	if tracker.peers == nil || tracker.scope != scope {
		tracker.scope = scope
		tracker.peers = clonePeerSnapshot(current)
		return nil, nil
	}

	added := make([]peerChange, 0)
	removed := make([]peerChange, 0)
	for id, name := range current {
		if _, ok := tracker.peers[id]; !ok {
			added = append(added, peerChange{ID: id, Name: name})
		}
	}
	for id, name := range tracker.peers {
		if _, ok := current[id]; !ok {
			removed = append(removed, peerChange{ID: id, Name: name})
		}
	}
	sort.Slice(added, func(i, j int) bool { return added[i].ID < added[j].ID })
	sort.Slice(removed, func(i, j int) bool { return removed[i].ID < removed[j].ID })
	tracker.peers = clonePeerSnapshot(current)
	return added, removed
}

func clonePeerSnapshot(peers peerSnapshot) peerSnapshot {
	clone := make(peerSnapshot, len(peers))
	for id, name := range peers {
		clone[id] = name
	}
	return clone
}

func peerSnapshotFromStatus(status *ipnstate.Status) peerSnapshot {
	peers := make(peerSnapshot, len(status.Peer))
	for _, peer := range status.Peer {
		if peer == nil || peer.ID == "" {
			continue
		}
		name, _ := splitPeerNamespace(peer.DNSName)
		if name == "" {
			name = peer.HostName
		}
		if name == "" {
			name = string(peer.ID)
		}
		peers[string(peer.ID)] = name
	}
	return peers
}

func (tailSvc *tailScaleService) notifyPeerChanges(profileID string, status *ipnstate.Status) {
	if status.CurrentTailnet == nil {
		return
	}
	scope := profileID + ":" + string(status.CurrentTailnet.StableID) + ":" + status.BackendState
	added, removed := tailSvc.peerTracker.update(scope, peerSnapshotFromStatus(status))

	for _, peer := range added {
		Notify("Peer added: %s (%s)", peer.Name, peer.ID)
	}
	for _, peer := range removed {
		Notify("Peer removed: %s (%s)", peer.Name, peer.ID)
	}
}
