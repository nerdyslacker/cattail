package services

import (
	_ "embed"
	"runtime"
	"sync"

	"cattail/backend/utils/trayicons"
	"github.com/wailsapp/wails/v3/pkg/application"
	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
)

var (
	//go:embed trayicons/active.png
	iconActive []byte

	//go:embed trayicons/inactive.png
	iconInactive []byte

	//go:embed trayicons/exit-node.png
	iconExitNode []byte
)

type trayService struct {
	mu           sync.Mutex
	tray         *application.SystemTray
	statusItem   *application.MenuItem
	exitNodeItem *application.MenuItem
	addressItem  *application.MenuItem
	profileItem  *application.MenuItem
	profileMenu  *application.Menu
	profileItems []*application.MenuItem
	state        trayState
	switching    bool
	callbacks    trayCallbacks
}

type trayCallbacks struct {
	setOnline     func(bool) error
	setExitNode   func(bool) error
	copyAddress   func(string) error
	switchProfile func(ipn.ProfileID, string) error
	refresh       func()
}

type trayIconState uint8

const (
	trayIconInactive trayIconState = iota
	trayIconActive
	trayIconExitNode
)

type trayProfile struct {
	id     ipn.ProfileID
	name   string
	active bool
}

type trayState struct {
	online         bool
	address        string
	exitNodeActive bool
	profiles       []trayProfile
}

func deriveTrayState(status *ipnstate.Status, current ipn.LoginProfile, profiles []ipn.LoginProfile) trayState {
	state := trayState{profiles: make([]trayProfile, len(profiles))}
	state.online = status != nil && status.BackendState == ipn.Running.String()
	if state.online && len(status.TailscaleIPs) > 0 {
		state.address = status.TailscaleIPs[0].String()
	}
	state.exitNodeActive = state.online && status.ExitNodeStatus != nil
	for i, profile := range profiles {
		state.profiles[i] = trayProfile{id: profile.ID, name: profile.Name, active: profile.ID == current.ID}
	}
	return state
}

func (s trayState) connectionLabel() string {
	if s.online {
		return "Disconnect"
	}
	return "Connect"
}

func (s trayState) exitNodeLabel() string {
	if s.exitNodeActive {
		return "Disable exit node"
	}
	return "Enable exit node"
}

func (s trayState) iconState() trayIconState {
	if !s.online {
		return trayIconInactive
	}
	if s.exitNodeActive {
		return trayIconExitNode
	}
	return trayIconActive
}

func TrayService(app *application.App, window *application.WebviewWindow, state trayState, callbacks trayCallbacks) *trayService {
	tray := app.SystemTray.New()
	menu := application.NewMenu()
	menu.Add("Show").OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
	})
	menu.AddSeparator()
	status := menu.AddCheckbox("", state.online)
	exitNode := menu.AddCheckbox("", state.exitNodeActive)
	address := menu.Add("")
	profiles := menu.AddSubmenu("Profiles")
	profileItem := menu.FindByLabel("Profiles")
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })
	service := &trayService{
		tray:         tray,
		statusItem:   status,
		exitNodeItem: exitNode,
		addressItem:  address,
		profileItem:  profileItem,
		profileMenu:  profiles,
		callbacks:    callbacks,
	}
	status.OnClick(func(*application.Context) {
		enabled := status.Checked()
		service.run(func() error { return callbacks.setOnline(enabled) })
	})
	exitNode.OnClick(func(*application.Context) {
		enabled := exitNode.Checked()
		service.run(func() error { return callbacks.setExitNode(enabled) })
	})
	address.OnClick(func(*application.Context) {
		service.mu.Lock()
		value := service.state.address
		service.mu.Unlock()
		if value != "" {
			service.run(func() error { return callbacks.copyAddress(value) })
		}
	})
	tray.SetLabel("Cattail")
	tray.SetTooltip("Cattail")
	tray.SetMenu(menu)
	tray.OnClick(func() {
		if window.IsVisible() {
			window.Hide()
		} else {
			window.Show()
			window.Focus()
		}
	})
	tray.Run()
	service.Update(state)
	return service
}

func (ts *trayService) run(action func() error) {
	go func() {
		if err := action(); err != nil {
			Notify("Tray action failed: %v", err)
		}
		if ts.callbacks.refresh != nil {
			ts.callbacks.refresh()
		}
	}()
}

func (ts *trayService) Update(state trayState) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if !sameTrayProfiles(ts.state.profiles, state.profiles) {
		ts.rebuildProfiles(state.profiles)
	}
	ts.state = state
	ts.applyState()
}

func (ts *trayService) Destroy() {
	ts.tray.Destroy()
}

func sameTrayProfiles(a, b []trayProfile) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (ts *trayService) rebuildProfiles(profiles []trayProfile) {
	ts.profileMenu.Clear()
	ts.profileItems = ts.profileItems[:0]
	for _, profile := range profiles {
		profile := profile
		item := ts.profileMenu.AddRadio(profile.name, profile.active)
		item.OnClick(func(*application.Context) {
			ts.switchProfile(profile)
		})
		ts.profileItems = append(ts.profileItems, item)
	}
	ts.profileMenu.Update()
}

func (ts *trayService) switchProfile(profile trayProfile) {
	ts.mu.Lock()
	if ts.switching || profile.active {
		ts.mu.Unlock()
		return
	}
	ts.switching = true
	ts.applyState()
	ts.mu.Unlock()
	ts.run(func() error {
		defer func() {
			ts.mu.Lock()
			ts.switching = false
			ts.applyState()
			ts.mu.Unlock()
		}()
		return ts.callbacks.switchProfile(profile.id, profile.name)
	})
}

func (ts *trayService) applyState() {
	enabled := !ts.switching
	ts.statusItem.SetLabel(ts.state.connectionLabel()).SetChecked(ts.state.online).SetEnabled(enabled)
	ts.exitNodeItem.SetLabel(ts.state.exitNodeLabel()).SetChecked(ts.state.exitNodeActive).SetEnabled(enabled && ts.state.online)
	address := "This machine: Not connected"
	if ts.state.address != "" {
		address = "This machine: " + ts.state.address
	}
	ts.addressItem.SetLabel(address).SetEnabled(enabled && ts.state.address != "")
	ts.profileItem.SetEnabled(enabled && len(ts.state.profiles) > 0)
	for _, item := range ts.profileItems {
		item.SetEnabled(enabled)
	}
	icon := trayIcon(ts.state.iconState())
	ts.tray.SetIcon(icon)
	ts.tray.SetTemplateIcon(icon)
}

func trayIcon(state trayIconState) []byte {
	if runtime.GOOS == "windows" {
		iconActive = trayicons.Active
		iconInactive = trayicons.Inactive
	}
	switch state {
	case trayIconActive:
		return iconActive
	case trayIconExitNode:
		return iconExitNode
	default:
		return iconInactive
	}
}
