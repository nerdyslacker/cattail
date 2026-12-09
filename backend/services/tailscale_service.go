package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"cattail/backend/types"
	tsutils "cattail/backend/utils/ts"

	"github.com/dgrr/tl"
	"github.com/gen2brain/beeep"
	"github.com/wailsapp/wails/v3/pkg/application"
	"tailscale.com/client/local"
	"tailscale.com/client/tailscale/apitype"
	"tailscale.com/cmd/tailscale/cli"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/net/netcheck"
	"tailscale.com/net/netmon"
	"tailscale.com/net/tsaddr"
	"tailscale.com/tailcfg"
	"tailscale.com/types/key"
	"tailscale.com/types/logger"
	"tailscale.com/types/opt"
	"tailscale.com/types/preftype"
)

type tailScaleService struct {
	ctx         context.Context
	app         *application.App
	window      *application.WebviewWindow
	client      local.Client
	fileMod     chan struct{}
	traySvc     *trayService
	sshSessions map[string]*sshSession
	sshMu       sync.Mutex
	netcheckMu  sync.Mutex
	trayMu      sync.Mutex
	statusMu    sync.Mutex
	peerTracker peerChangeTracker
}

type exitNodeClient interface {
	SetUseExitNode(context.Context, bool) error
	SuggestExitNode(context.Context) (apitype.ExitNodeSuggestionResponse, error)
	EditPrefs(context.Context, *ipn.MaskedPrefs) (*ipn.Prefs, error)
}

type peerPinger interface {
	Ping(context.Context, netip.Addr, tailcfg.PingType) (*ipnstate.PingResult, error)
}

func (tailSvc *tailScaleService) AdvancedPreferences() (types.TailscalePreferences, error) {
	prefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)
	if err != nil {
		return types.TailscalePreferences{}, fmt.Errorf("get preferences: %w", err)
	}
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return types.TailscalePreferences{}, fmt.Errorf("get status: %w", err)
	}
	return advancedPreferences(prefs, status, runtime.GOOS), nil
}

func (tailSvc *tailScaleService) SetAdvancedPreferences(edit types.TailscalePreferencesEdit) error {
	current, err := tailSvc.client.GetPrefs(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get preferences: %w", err)
	}
	edits, err := advancedPreferenceEdits(current, edit, runtime.GOOS)
	if err != nil {
		return err
	}
	if edits.IsEmpty() {
		return nil
	}
	if _, err := tailSvc.client.EditPrefs(tailSvc.ctx, edits); err != nil {
		return fmt.Errorf("edit preferences: %w", err)
	}
	return nil
}

func advancedPreferences(prefs *ipn.Prefs, status *ipnstate.Status, goos string) types.TailscalePreferences {
	if prefs == nil {
		prefs = &ipn.Prefs{}
	}
	linux := goos == "linux"
	result := types.TailscalePreferences{
		Hostname:                  prefs.Hostname,
		ShieldsUp:                 prefs.ShieldsUp,
		StatefulFiltering:         !prefs.NoStatefulFiltering.EqualBool(true),
		NetfilterMode:             int(prefs.NetfilterMode),
		PostureChecking:           prefs.PostureChecking,
		RunWebClient:              prefs.RunWebClient,
		SupportsStatefulFiltering: linux,
		SupportsNetfilterMode:     linux,
	}
	if status != nil && status.Self != nil && len(status.Self.TailscaleIPs) > 0 {
		result.ManagementURL = "http://" + net.JoinHostPort(status.Self.TailscaleIPs[0].String(), "5252")
	}
	return result
}

func advancedPreferenceEdits(current *ipn.Prefs, edit types.TailscalePreferencesEdit, goos string) (*ipn.MaskedPrefs, error) {
	if current == nil {
		current = &ipn.Prefs{}
	}
	if goos != "linux" && (edit.StatefulFiltering != nil || edit.NetfilterMode != nil) {
		return nil, fmt.Errorf("firewall preferences are unsupported on %s", goos)
	}
	if edit.NetfilterMode != nil && (*edit.NetfilterMode < int(preftype.NetfilterOff) || *edit.NetfilterMode > int(preftype.NetfilterOn)) {
		return nil, fmt.Errorf("invalid netfilter mode %d", *edit.NetfilterMode)
	}

	edits := &ipn.MaskedPrefs{}
	if edit.Hostname != nil && *edit.Hostname != current.Hostname {
		edits.Hostname = *edit.Hostname
		edits.HostnameSet = true
	}
	if edit.ShieldsUp != nil && *edit.ShieldsUp != current.ShieldsUp {
		edits.ShieldsUp = *edit.ShieldsUp
		edits.ShieldsUpSet = true
	}
	if edit.StatefulFiltering != nil && *edit.StatefulFiltering != !current.NoStatefulFiltering.EqualBool(true) {
		edits.NoStatefulFiltering = opt.NewBool(!*edit.StatefulFiltering)
		edits.NoStatefulFilteringSet = true
	}
	if edit.NetfilterMode != nil && *edit.NetfilterMode != int(current.NetfilterMode) {
		edits.NetfilterMode = preftype.NetfilterMode(*edit.NetfilterMode)
		edits.NetfilterModeSet = true
	}
	if edit.PostureChecking != nil && *edit.PostureChecking != current.PostureChecking {
		edits.PostureChecking = *edit.PostureChecking
		edits.PostureCheckingSet = true
	}
	if edit.RunWebClient != nil && *edit.RunWebClient != current.RunWebClient {
		edits.RunWebClient = *edit.RunWebClient
		edits.RunWebClientSet = true
	}
	return edits, nil
}

func TailScaleService() *tailScaleService {
	svc := &tailScaleService{}
	return svc
}

var iconPath = func() string {
	_, err := os.Stat("../../frontend/src/assets/images/icon.png")
	if err == nil {
		return "../../frontend/src/assets/images/icon.png"
	} else {
		home, _ := os.UserHomeDir()
		alterPath := filepath.Join(home, ".local", "share", "icons", "hicolor", "256x256", "apps", "com.cattail.png")

		_, err := os.Stat(alterPath)
		if err == nil {
			return alterPath
		}

		return ""
	}
}()

func Notify(format string, args ...interface{}) {
	beeep.Notify("Cattail", fmt.Sprintf(format, args...), iconPath)
}

func ConfigureTailScale(tailSvc *tailScaleService, app *application.App, window *application.WebviewWindow) {
	tailSvc.app = app
	tailSvc.window = window
}

func (tailSvc *tailScaleService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	tailSvc.ctx = ctx
	tailSvc.fileMod = make(chan struct{}, 1)
	tailSvc.sshSessions = make(map[string]*sshSession)

	Notify("Tailscale started")

	go tailSvc.watchFiles()
	go tailSvc.watchIPN()
	if types.TrayAvailable() && Preferences().pref.GetPreferences().Behavior.TrayVisible {
		tailSvc.initTray()
	}

	// Refresh status
	tailSvc.Refresh()
	return nil
}

func HandleSecondInstance(tailSvc *tailScaleService, secondInstanceData application.SecondInstanceData) {
	secondInstanceArgs := secondInstanceData.Args

	tailSvc.window.Restore()
	tailSvc.window.Show()
	tailSvc.window.Focus()
	tailSvc.app.Event.Emit("launchArgs", secondInstanceArgs)
}

func (tailSvc *tailScaleService) initTray() {
	tailSvc.trayMu.Lock()
	defer tailSvc.trayMu.Unlock()
	tailSvc.initTrayLocked()
}

func (tailSvc *tailScaleService) initTrayLocked() {
	if tailSvc.traySvc == nil {
		state := tailSvc.currentTrayState()
		tailSvc.traySvc = TrayService(tailSvc.app, tailSvc.window, state, trayCallbacks{
			setOnline: func(enabled bool) error {
				if enabled {
					return tailSvc.Start()
				}
				return tailSvc.Stop()
			},
			setExitNode:   tailSvc.setUseExitNode,
			copyAddress:   tailSvc.CopyClipboard,
			switchProfile: tailSvc.switchProfile,
			refresh:       tailSvc.refreshTray,
		})
	}
}

func (tailSvc *tailScaleService) PingPeer(address string) types.PeerPingResult {
	ctx, cancel := context.WithTimeout(tailSvc.ctx, 5*time.Second)
	defer cancel()
	return pingPeer(ctx, &tailSvc.client, address)
}

func pingPeer(ctx context.Context, client peerPinger, address string) types.PeerPingResult {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return types.PeerPingResult{Error: "Invalid peer address"}
	}

	result, err := client.Ping(ctx, ip, tailcfg.PingDisco)
	if errors.Is(err, context.DeadlineExceeded) {
		return types.PeerPingResult{Error: "Ping timed out"}
	}
	if errors.Is(err, context.Canceled) {
		return types.PeerPingResult{Error: "Ping canceled"}
	}
	if err != nil {
		return types.PeerPingResult{Error: err.Error()}
	}
	if result == nil {
		return types.PeerPingResult{Error: "Ping returned no result"}
	}
	if result.Err != "" {
		return types.PeerPingResult{Error: result.Err}
	}

	path := "Direct"
	if result.PeerRelay != "" {
		path = "Peer relay"
	} else if result.DERPRegionID != 0 {
		path = "DERP"
		if result.DERPRegionCode != "" {
			path += " (" + result.DERPRegionCode + ")"
		}
	}

	return types.PeerPingResult{
		Success:   true,
		LatencyMS: result.LatencySeconds * 1000,
		Path:      path,
	}
}

func (tailSvc *tailScaleService) CurrentAccount() (string, error) {
	current, _, err := tailSvc.client.ProfileStatus(tailSvc.ctx)
	if err != nil {
		return "", fmt.Errorf("get current account: %w", err)
	}

	return current.Name, nil
}

func (tailSvc *tailScaleService) SetExitNode(dnsName string) error {
	defer tailSvc.app.Event.Emit("exit_node_connect")
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get status: %w", err)
	}

	peers := status.Peers()

	i := tl.SearchFn(peers, func(nodeKey key.NodePublic) bool {
		peer := status.Peer[nodeKey]
		return peer.DNSName == dnsName
	})
	if i == -1 {
		return fmt.Errorf("peer %q not found", dnsName)
	}

	peer := status.Peer[peers[i]]

	prefs := &ipn.MaskedPrefs{
		Prefs:         ipn.Prefs{},
		ExitNodeIPSet: true,
		ExitNodeIDSet: true,
	}

	if !peer.ExitNode {
		success := false
		ipsToTry := []string{
			peer.DNSName,
			peer.HostName,
		}

		for _, ip := range peer.TailscaleIPs {
			ipsToTry = append(ipsToTry, ip.String())
		}

		for _, host := range ipsToTry {
			log.Printf("Exit node as %s\n", host)

			err = prefs.SetExitNodeIP(host, status)
			if err != nil {
				log.Printf("Setting exit node as %s: %s\n", host, err)
				continue
			}

			success = true
			break
		}

		if !success {
			return fmt.Errorf("set %q as exit node", dnsName)
		}
	}

	_, err = tailSvc.client.EditPrefs(tailSvc.ctx, prefs)
	if err != nil {
		return fmt.Errorf("edit exit-node preference: %w", err)
	}

	if peer.ExitNode {
		Notify("Removed exit node %s", peer.DNSName)
	} else {
		Notify("Using %s as exit node", peer.DNSName)
	}
	return nil
}

func (tailSvc *tailScaleService) MullvadNodes() ([]types.MullvadNode, error) {
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return nil, fmt.Errorf("get status: %w", err)
	}
	return mullvadNodes(status), nil
}

func (tailSvc *tailScaleService) SetMullvadExitNode(nodeID string) error {
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get status: %w", err)
	}
	if err := setMullvadExitNode(tailSvc.ctx, &tailSvc.client, status, nodeID); err != nil {
		return err
	}
	if nodeID == "" {
		Notify("Removed exit node")
	} else {
		Notify("Using Mullvad exit node %s", nodeID)
	}
	tailSvc.refreshTray()
	return nil
}

func mullvadNodes(status *ipnstate.Status) []types.MullvadNode {
	if status == nil || status.Self == nil || !status.Self.CapMap.Contains("mullvad") {
		return []types.MullvadNode{}
	}

	nodes := make([]types.MullvadNode, 0)
	for _, peer := range status.Peer {
		if !isMullvadPeer(peer) {
			continue
		}
		location := peer.Location
		if !isCompleteMullvadLocation(location) {
			continue
		}
		name := peer.HostName
		if name == "" {
			name, _ = splitPeerNamespace(peer.DNSName)
		}
		nodes = append(nodes, types.MullvadNode{
			ID:          string(peer.ID),
			Name:        name,
			Country:     location.Country,
			CountryCode: location.CountryCode,
			City:        location.City,
			CityCode:    location.CityCode,
			Active:      status.ExitNodeStatus != nil && status.ExitNodeStatus.ID == peer.ID,
		})
	}
	sort.Slice(nodes, func(i, j int) bool {
		left, right := nodes[i], nodes[j]
		return strings.Join([]string{left.Country, left.City, left.Name, left.ID}, "\x00") <
			strings.Join([]string{right.Country, right.City, right.Name, right.ID}, "\x00")
	})
	return nodes
}

func isMullvadPeer(peer *ipnstate.PeerStatus) bool {
	if peer == nil || peer.Tags == nil {
		return false
	}
	return slices.Contains(peer.Tags.AsSlice(), "tag:mullvad-exit-node")
}

func isCompleteMullvadLocation(location *tailcfg.Location) bool {
	return location != nil && location.Country != "" && location.CountryCode != "" && location.City != "" && location.CityCode != ""
}

func setMullvadExitNode(ctx context.Context, client exitNodeClient, status *ipnstate.Status, nodeID string) error {
	if nodeID == "" {
		return client.SetUseExitNode(ctx, false)
	}
	if status == nil || status.Self == nil || !status.Self.CapMap.Contains("mullvad") {
		return fmt.Errorf("Mullvad exit nodes are unavailable")
	}
	stableID := tailcfg.StableNodeID(nodeID)
	found := false
	for _, peer := range status.Peer {
		if peer.ID == stableID && isMullvadPeer(peer) && isCompleteMullvadLocation(peer.Location) {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("Mullvad exit node %q not found", nodeID)
	}
	_, err := client.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:         ipn.Prefs{ExitNodeID: stableID},
		ExitNodeIDSet: true,
	})
	if err != nil {
		return fmt.Errorf("set Mullvad exit node: %w", err)
	}
	return nil
}

func exitNodeRoutes() []netip.Prefix {
	return []netip.Prefix{tsaddr.AllIPv4(), tsaddr.AllIPv6()}
}

func (tailSvc *tailScaleService) AdvertiseExitNode(dnsName string) error {
	defer tailSvc.app.Event.Emit("advertise_exit_node_done")
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get status: %w", err)
	}

	if status.Self == nil || status.Self.DNSName != dnsName {
		return fmt.Errorf("local peer %q not found", dnsName)
	}

	curPrefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get preferences: %w", err)
	}

	isAdvertise := curPrefs.AdvertisesExitNode()

	prefs := &ipn.MaskedPrefs{
		Prefs: ipn.Prefs{
			AdvertiseRoutes: exitNodeRoutes(),
		},
		AdvertiseRoutesSet: true,
	}

	prefs.SetAdvertiseExitNode(!isAdvertise)

	// if current settings is advertise, then remove
	if isAdvertise {
		prefs.Prefs.AdvertiseRoutes = nil
	}

	_, err = tailSvc.client.EditPrefs(tailSvc.ctx, prefs)
	if err != nil {
		return fmt.Errorf("edit exit-node advertisement: %w", err)
	}

	if isAdvertise {
		Notify("Removed advertising node")
	} else {
		Notify("Advertising as exit node")
	}
	return nil
}

func (tailSvc *tailScaleService) AdvertiseRoutes(routes string) error {
	curPrefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)

	if err != nil {
		return fmt.Errorf("get preferences: %w", err)
	}

	exit := curPrefs.AdvertisesExitNode()

	if strings.TrimSpace(routes) == "" {
		curPrefs.AdvertiseRoutes = nil
	} else {
		ipStrings := strings.Split(routes, ",")
		var prefixes []netip.Prefix
		for _, ipStr := range ipStrings {
			ipStr = strings.TrimSpace(ipStr)
			prefix, err := netip.ParsePrefix(ipStr)
			if err != nil {
				return fmt.Errorf("parse route %q: %w", ipStr, err)
			}
			prefixes = append(prefixes, prefix)
		}

		curPrefs.AdvertiseRoutes = prefixes
	}

	curPrefs.SetAdvertiseExitNode(exit)

	_, err = tailSvc.client.EditPrefs(tailSvc.ctx, &ipn.MaskedPrefs{
		Prefs:              *curPrefs,
		AdvertiseRoutesSet: true,
	})

	if err != nil {
		return fmt.Errorf("edit advertised routes: %w", err)
	}

	return nil
}

func (tailSvc *tailScaleService) AllowLANAccess(allow bool) error {
	prefs := ipn.Prefs{
		ExitNodeAllowLANAccess: allow,
	}

	_, err := tailSvc.client.EditPrefs(tailSvc.ctx, &ipn.MaskedPrefs{
		Prefs:                     prefs,
		ExitNodeAllowLANAccessSet: true,
	})

	if err != nil {
		return fmt.Errorf("edit LAN access preference: %w", err)
	}

	if allow {
		Notify("LAN access has been granted.")
	} else {
		Notify("LAN access has been restricted.")
	}

	return nil
}

func (tailSvc *tailScaleService) AcceptRoutes(accept bool) error {
	prefs := ipn.Prefs{
		RouteAll: accept,
	}

	_, err := tailSvc.client.EditPrefs(tailSvc.ctx, &ipn.MaskedPrefs{
		Prefs:       prefs,
		RouteAllSet: true,
	})

	if err != nil {
		return fmt.Errorf("edit route preference: %w", err)
	}

	if accept {
		Notify("All routes acceptance is enabled.")
	} else {
		Notify("All routes acceptance is disabled.")
	}

	return nil
}

func acceptDNSPrefs(accept bool) *ipn.MaskedPrefs {
	return &ipn.MaskedPrefs{
		Prefs: ipn.Prefs{
			CorpDNS: accept,
		},
		CorpDNSSet: true,
	}
}

func (tailSvc *tailScaleService) AcceptDNS(accept bool) error {
	_, err := tailSvc.client.EditPrefs(tailSvc.ctx, acceptDNSPrefs(accept))
	if err != nil {
		return fmt.Errorf("edit DNS preference: %w", err)
	}

	if accept {
		Notify("Tailscale DNS acceptance is enabled.")
	} else {
		Notify("Tailscale DNS acceptance is disabled.")
	}

	return nil
}

func optionalBool(value opt.Bool) *bool {
	result, ok := value.Get()
	if !ok {
		return nil
	}
	return &result
}

func derpRegionName(derpMap *tailcfg.DERPMap, id tailcfg.DERPRegionID) string {
	if derpMap != nil {
		if region := derpMap.Regions[id]; region != nil {
			return region.RegionName
		}
	}
	return fmt.Sprintf("DERP %d", id)
}

func networkCheckResult(report *netcheck.Report, derpMap *tailcfg.DERPMap) types.NetworkCheck {
	if report == nil {
		return types.NetworkCheck{}
	}

	type regionLatency struct {
		id      tailcfg.DERPRegionID
		latency time.Duration
	}
	latencies := make([]regionLatency, 0, len(report.RegionLatency))
	for id, latency := range report.RegionLatency {
		latencies = append(latencies, regionLatency{id: id, latency: latency})
	}
	sort.Slice(latencies, func(i, j int) bool {
		if latencies[i].latency == latencies[j].latency {
			return latencies[i].id < latencies[j].id
		}
		return latencies[i].latency < latencies[j].latency
	})

	result := types.NetworkCheck{
		RanAt:         report.Now,
		UDP:           report.UDP,
		IPv4:          report.IPv4,
		IPv6:          report.IPv6,
		UPnP:          optionalBool(report.UPnP),
		PMP:           optionalBool(report.PMP),
		PCP:           optionalBool(report.PCP),
		CaptivePortal: optionalBool(report.CaptivePortal),
		PreferredDERP: derpRegionName(derpMap, report.PreferredDERP),
		DERPLatencies: make([]types.NetworkCheckLatency, 0, len(latencies)),
	}
	if report.GlobalV4.IsValid() {
		result.IPv4Address = report.GlobalV4.String()
	}
	if report.GlobalV6.IsValid() {
		result.IPv6Address = report.GlobalV6.String()
	}
	for _, latency := range latencies {
		result.DERPLatencies = append(result.DERPLatencies, types.NetworkCheckLatency{
			Region:  derpRegionName(derpMap, latency.id),
			Latency: latency.latency.String(),
		})
	}
	return result
}

func (tailSvc *tailScaleService) NetworkCheck() (types.NetworkCheck, error) {
	if !tailSvc.netcheckMu.TryLock() {
		return types.NetworkCheck{}, fmt.Errorf("network check already running")
	}
	defer tailSvc.netcheckMu.Unlock()

	ctx, cancel := context.WithTimeout(tailSvc.ctx, 10*time.Second)
	defer cancel()

	client := netcheck.Client{NetMon: netmon.NewStatic(), Logf: logger.Discard}
	if err := client.Standalone(ctx, ""); err != nil {
		return types.NetworkCheck{}, fmt.Errorf("start network check: %w", err)
	}
	derpMap, err := tailSvc.client.CurrentDERPMap(ctx)
	if err != nil {
		return types.NetworkCheck{}, fmt.Errorf("get DERP map: %w", err)
	}
	client.MakeNextReportFull()
	report, err := client.GetReport(ctx, derpMap, nil)
	if err != nil {
		return types.NetworkCheck{}, fmt.Errorf("run network check: %w", err)
	}
	return networkCheckResult(report, derpMap), nil
}

func (tailSvc *tailScaleService) RunSSH(run bool) error {
	prefs := ipn.Prefs{
		RunSSH: run,
	}

	_, err := tailSvc.client.EditPrefs(tailSvc.ctx, &ipn.MaskedPrefs{
		Prefs:     prefs,
		RunSSHSet: true,
	})

	if err != nil {
		return fmt.Errorf("edit SSH preference: %w", err)
	}

	if run {
		Notify("SSH access has been enabled.")
	} else {
		Notify("SSH access has been disabled.")
	}

	return nil
}

func (tailSvc *tailScaleService) SetControlURL(controlURL string) error {
	curPrefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)

	if err != nil {
		return fmt.Errorf("get preferences: %w", err)
	}

	curPrefs.ControlURL = controlURL

	err = tailSvc.client.Start(tailSvc.ctx, ipn.Options{
		UpdatePrefs: curPrefs,
	})

	if err != nil {
		return fmt.Errorf("set control URL: %w", err)
	}

	return nil
}

func (tailSvc *tailScaleService) CopyClipboard(s string) error {
	if !tailSvc.app.Clipboard.SetText(s) {
		return fmt.Errorf("copy to clipboard")
	}
	log.Printf("Copying \"%s\" to the clipboard\n", s)
	return nil
}

func (tailSvc *tailScaleService) Accounts() ([]string, error) {
	current, all, err := tailSvc.client.ProfileStatus(tailSvc.ctx)
	if err != nil {
		return nil, fmt.Errorf("get accounts: %w", err)
	}

	names := tl.Filter(
		tl.Map(all, func(profile ipn.LoginProfile) string {
			return profile.Name
		}),
		func(name string) bool {
			return name != current.Name
		},
	)

	return names, nil
}

func (tailSvc *tailScaleService) Self() (types.Peer, error) {
	log.Printf("Requesting self")

	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return types.Peer{}, fmt.Errorf("get status: %w", err)
	}

	curPrefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)
	if err != nil {
		return types.Peer{}, fmt.Errorf("get preferences: %w", err)
	}
	if status.Self == nil {
		return types.Peer{}, fmt.Errorf("local peer not found")
	}

	self := status.Self
	peer := convertPeer(self, curPrefs)

	peer.ExitNodeOption = curPrefs.AdvertisesExitNode()
	peer.AllowLANAccess = curPrefs.ExitNodeAllowLANAccess
	peer.AcceptRoutes = curPrefs.RouteAll
	peer.AcceptDNS = curPrefs.CorpDNS
	peer.RunSSH = curPrefs.RunSSH

	return peer, nil
}

func (tailSvc *tailScaleService) Namespaces() ([]types.Namespace, error) {
	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		return nil, fmt.Errorf("get status: %w", err)
	}

	curPrefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)

	if err != nil {
		return nil, fmt.Errorf("get preferences: %w", err)
	}

	res := make([]types.Namespace, 0)

	for _, nodeKey := range status.Peers() {
		tsPeer := status.Peer[nodeKey]
		_, namespace := splitPeerNamespace(tsPeer.DNSName)

		peer := convertPeer(tsPeer, curPrefs)

		i := tl.SearchFn(res, func(a types.Namespace) bool {
			return namespace == a.Name
		})
		if i == -1 {
			res = append(res, types.Namespace{
				Name: namespace,
				Peers: []types.Peer{
					peer,
				},
			})
		} else {
			res[i].Peers = append(res[i].Peers, peer)
		}
	}

	return res, nil
}

func (tailSvc *tailScaleService) SwitchTo(account string) error {
	current, all, err := tailSvc.client.ProfileStatus(tailSvc.ctx)
	if err != nil {
		return fmt.Errorf("get accounts: %w", err)
	}

	if account == current.Name {
		return nil
	}

	all = tl.Filter(all, func(profile ipn.LoginProfile) bool {
		return profile.Name == account
	})
	if len(all) == 0 {
		return fmt.Errorf("account %q not found", account)
	}

	return tailSvc.switchProfile(all[0].ID, all[0].Name)
}

func (tailSvc *tailScaleService) switchProfile(id ipn.ProfileID, name string) error {
	log.Printf("Profile %s", id)
	if err := tailSvc.client.SwitchProfile(tailSvc.ctx, id); err != nil {
		return fmt.Errorf("switch account: %w", err)
	}
	Notify("Switched to account: %s", name)
	return nil
}

func (tailSvc *tailScaleService) setUseExitNode(enabled bool) error {
	selection := Preferences().pref.GetPreferences().General.ExitNodeSelection
	if err := setUseExitNodeWithSelection(tailSvc.ctx, &tailSvc.client, enabled, selection); err != nil {
		return fmt.Errorf("set exit-node use: %w", err)
	}
	return nil
}

func setUseExitNodeWithSelection(ctx context.Context, client exitNodeClient, enabled bool, selection string) error {
	if !enabled || selection != types.ExitNodeSelectionRecommended {
		return client.SetUseExitNode(ctx, enabled)
	}
	suggestion, err := client.SuggestExitNode(ctx)
	if err != nil {
		return fmt.Errorf("recommend exit node: %w", err)
	}
	if suggestion.ID == "" {
		return fmt.Errorf("recommend exit node: no exit node available")
	}
	_, err = client.EditPrefs(ctx, &ipn.MaskedPrefs{
		Prefs:           ipn.Prefs{ExitNodeID: suggestion.ID},
		ExitNodeIDSet:   true,
		ExitNodeIPSet:   true,
		AutoExitNodeSet: true,
	})
	if err != nil {
		return fmt.Errorf("use recommended exit node: %w", err)
	}
	return nil
}

func (tailSvc *tailScaleService) currentTrayState() trayState {
	tailSvc.statusMu.Lock()
	defer tailSvc.statusMu.Unlock()

	status, err := tailSvc.client.Status(tailSvc.ctx)
	if err != nil {
		log.Printf("get tray status: %v", err)
		return trayState{}
	}
	current, profiles, err := tailSvc.client.ProfileStatus(tailSvc.ctx)
	if err != nil {
		log.Printf("get tray profiles: %v", err)
		return deriveTrayState(status, ipn.LoginProfile{}, nil)
	}
	tailSvc.notifyPeerChanges(string(current.ID), status)
	return deriveTrayState(status, current, profiles)
}

func (tailSvc *tailScaleService) refreshTray() {
	state := tailSvc.currentTrayState()
	tailSvc.trayMu.Lock()
	if tailSvc.traySvc != nil {
		tailSvc.traySvc.Update(state)
	}
	tailSvc.trayMu.Unlock()
	tailSvc.app.Event.Emit("tailscale:status-changed", state.online)
}

func (tailSvc *tailScaleService) GetStatus() bool {
	st, err := tailSvc.client.Status(tailSvc.ctx)

	if err != nil {
		return false
	}

	status := &tsutils.Status{
		Status: st,
	}
	online := status.Online()

	return online
}

func (tailSvc *tailScaleService) UpdateStatus(previousOnlineStatus bool) bool {
	if tailSvc == nil {
		return false
	}

	state := tailSvc.currentTrayState()
	online := state.online

	if online != previousOnlineStatus {
		tailSvc.app.Event.Emit("tailscale:status-changed", online)
	}

	tailSvc.trayMu.Lock()
	if tailSvc.traySvc != nil {
		tailSvc.traySvc.Update(state)
	}
	tailSvc.trayMu.Unlock()

	return online
}

func (tailSvc *tailScaleService) SetTrayVisible(visible bool) {
	prefs := Preferences().pref.GetPreferences()
	visible = types.TrayAvailable() && (visible || prefs.Behavior.StartMinimized)
	tailSvc.trayMu.Lock()
	defer tailSvc.trayMu.Unlock()
	if visible {
		tailSvc.initTrayLocked()
	} else if tailSvc.traySvc != nil {
		tailSvc.traySvc.Destroy()
		tailSvc.traySvc = nil
	}
}

func (tailSvc *tailScaleService) Start() error {
	st, err := tailSvc.client.Status(tailSvc.ctx)

	if err != nil {
		return err
	}

	status := &tsutils.Status{
		Status: st,
	}

	if status.NeedsLogin() {
		prefs, err := tailSvc.client.GetPrefs(tailSvc.ctx)
		if err != nil {
			return fmt.Errorf("get preferences: %w", err)
		}
		status.Prefs = prefs
		if !status.OperatorIsCurrent() {
			tailSvc.app.Dialog.Error().SetTitle("Tailscale Operator Required").SetMessage("Run sudo tailscale set --operator=$USER, then try again.").AttachToWindow(tailSvc.window).Show()
			return nil
		}
		confirmed := false
		dialog := tailSvc.app.Dialog.Question().SetTitle("Login Required").SetMessage("Open a browser to authenticate with Tailscale?").AttachToWindow(tailSvc.window)
		dialog.AddButton("Yes").SetAsDefault().OnClick(func() { confirmed = true })
		dialog.AddButton("No").SetAsCancel()
		dialog.Show()
		if confirmed {
			return tailSvc.handleTailscaleLogin()
		}

		return nil
	}

	if err := cli.Run([]string{"up"}); err != nil {
		return err
	}
	Notify("Tailscale started")
	return nil
}

func (tailSvc *tailScaleService) Stop() error {
	if err := cli.Run([]string{"down"}); err != nil {
		return err
	}
	Notify("Tailscale stopped")
	return nil
}

func (tailSvc *tailScaleService) Refresh() {
	var previousStatus bool

	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				currentStatus := tailSvc.UpdateStatus(previousStatus)
				previousStatus = currentStatus
			case <-tailSvc.ctx.Done():
				return
			}
		}
	}()
}

func (tailSvc *tailScaleService) watchIPN() {
	for {
		watcher, err := tailSvc.client.WatchIPNBus(tailSvc.ctx, 0)
		if err != nil {
			log.Printf("loading IPN bus watcher: %s\n", err)
			time.Sleep(time.Second)
			continue
		}

		for {
			not, err := watcher.Next()
			if err != nil {
				log.Printf("Watching IPN Bus: %s\n", err)
				break
			}

			if not.FilesWaiting != nil {
				tailSvc.fileMod <- struct{}{}
			}

			if not.State != nil {
				if *not.State == ipn.Running {
					tailSvc.app.Event.Emit("app_running")
				} else {
					tailSvc.app.Event.Emit("app_not_running")
				}
			}

			tailSvc.app.Event.Emit("update_all")

			log.Printf("IPN bus update: %v\n", not)
		}
	}
}

func (tailSvc *tailScaleService) handleTailscaleLogin() error {
	// Use a channel to coordinate login and URL retrieval
	authURLChan := make(chan string, 1)
	errChan := make(chan error, 1)

	go func() {
		err := cli.Run([]string{"login"})
		if err != nil {
			errChan <- err
			return
		}
	}()

	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		timeout := time.After(30 * time.Second)

		for {
			select {
			case <-timeout:
				errChan <- fmt.Errorf("tailscale login timeout")
				return
			case <-ticker.C:
				st, err := tailSvc.client.Status(tailSvc.ctx)
				if err != nil {
					errChan <- err
					return
				}

				if st.AuthURL != "" {
					authURLChan <- st.AuthURL
					return
				}
			}
		}
	}()

	select {
	case authURL := <-authURLChan:
		tailSvc.app.Browser.OpenURL(authURL)
		return nil
	case err := <-errChan:
		return err
	}
}

func convertPeer(status *ipnstate.PeerStatus, prefs *ipn.Prefs) types.Peer {
	peerName, _ := splitPeerNamespace(status.DNSName)
	publicKey := ""
	if !status.PublicKey.IsZero() {
		publicKey = status.PublicKey.String()
	}
	var tags []string
	if status.Tags != nil {
		tags = tl.Map(status.Tags.AsSlice(), func(tag string) string {
			return strings.TrimPrefix(tag, "tag:")
		})
	}
	var location *types.PeerLocation
	if status.Location != nil && (status.Location.Country != "" || status.Location.CountryCode != "" || status.Location.City != "" || status.Location.CityCode != "") {
		location = &types.PeerLocation{
			Country:     status.Location.Country,
			CountryCode: status.Location.CountryCode,
			City:        status.Location.City,
			CityCode:    status.Location.CityCode,
		}
	}
	var lastHandshake *time.Time
	var rxBytes, txBytes *int64
	if !status.LastHandshake.IsZero() {
		lastHandshake = &status.LastHandshake
	}
	if status.RxBytes > 0 {
		rxBytes = &status.RxBytes
	}
	if status.TxBytes > 0 {
		txBytes = &status.TxBytes
	}
	return types.Peer{
		ID:             string(status.ID),
		PublicKey:      publicKey,
		DNSName:        status.DNSName,
		Name:           peerName,
		Tags:           tags,
		Location:       location,
		ExitNode:       status.ExitNode,
		ExitNodeOption: status.ExitNodeOption,
		Online:         status.Online,
		OS:             status.OS,
		Addrs:          status.Addrs,
		Created:        status.Created,
		LastSeen:       status.LastSeen,
		LastWrite:      status.LastWrite,
		LastHandshake:  lastHandshake,
		RxBytes:        rxBytes,
		TxBytes:        txBytes,
		Routes: func() []string {
			if status.PrimaryRoutes == nil {
				return nil
			}

			return tl.Map(status.PrimaryRoutes.AsSlice(), func(prefix netip.Prefix) string {
				return prefix.String()
			})
		}(),
		IPs: tl.Map(status.TailscaleIPs, func(ip netip.Addr) string {
			return ip.String()
		}),
		AllowedIPs: func() []string {
			if status.AllowedIPs == nil {
				return nil
			}

			return tl.Map(status.AllowedIPs.AsSlice(), func(prefix netip.Prefix) string {
				return prefix.String()
			})
		}(),
		AdvertisedRoutes: func() []string {
			if prefs.AdvertiseRoutes == nil {
				return nil
			}

			return tl.Map(prefs.AdvertiseRoutes, func(prefix netip.Prefix) string {
				return prefix.String()
			})
		}(),
	}
}

func splitPeerNamespace(dnsName string) (peerName, namespace string) {
	names := strings.Split(dnsName, ".")
	namespace = strings.Join(names[1:], ".")
	peerName = names[0]
	return peerName, namespace
}
