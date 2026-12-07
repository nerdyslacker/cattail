package services

import (
	_ "embed"
	"runtime"

	"cattail/backend/utils/trayicons"
	"github.com/wailsapp/wails/v3/pkg/application"
)

var (
	//go:embed trayicons/active.png
	iconActive []byte

	//go:embed trayicons/inactive.png
	iconInactive []byte
)

type trayService struct {
	tray       *application.SystemTray
	statusItem *application.MenuItem
}

func TrayService(app *application.App, window *application.WebviewWindow, isOnline bool, start, stop func() error) *trayService {
	tray := app.SystemTray.New()
	menu := application.NewMenu()
	menu.Add("Show").OnClick(func(*application.Context) {
		window.Show()
		window.Focus()
	})
	menu.AddSeparator()
	status := menu.AddCheckbox("", isOnline)
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })
	service := &trayService{tray: tray, statusItem: status}
	status.OnClick(func(*application.Context) {
		if status.Checked() {
			_ = start()
		} else {
			_ = stop()
		}
		service.ToggleStatusItem(status.Checked())
	})
	tray.SetIcon(trayIcon(isOnline))
	tray.SetTemplateIcon(trayIcon(isOnline))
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
	service.ToggleStatusItem(isOnline)
	return service
}

func (ts *trayService) ToggleStatusItem(enabled bool) {
	ts.statusItem.SetChecked(enabled)
	if enabled {
		ts.statusItem.SetLabel("Stop")
	} else {
		ts.statusItem.SetLabel("Start")
	}
}

func (ts *trayService) setStatus(isOnline bool) {
	ts.tray.SetIcon(trayIcon(isOnline))
	ts.tray.SetTemplateIcon(trayIcon(isOnline))
}

func trayIcon(isOnline bool) []byte {
	if runtime.GOOS == "windows" {
		iconActive = trayicons.Active
		iconInactive = trayicons.Inactive
	}
	if isOnline {
		return iconActive
	}
	return iconInactive
}
