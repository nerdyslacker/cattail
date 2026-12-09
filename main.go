package main

import (
	"cattail/backend/consts"
	"cattail/backend/services"
	"crypto/sha256"
	"embed"
	"log"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var icon []byte

var version = "0.0.0"

const applicationID = "com.cattail.Cattail"

func main() {
	tailSvc := services.TailScaleService()
	sysSvc := services.System()
	prefSvc := services.Preferences()
	prefSvc.SetAppVersion(version)
	width, height, maximised, nativeTitlebar, startMinimized := prefSvc.GetWindowSize()
	startState := application.WindowStateNormal
	if maximised {
		startState = application.WindowStateMaximised
	}

	if runtime.GOOS == "linux" {
		_ = os.Setenv("GDK_BACKEND", "x11")
	}
	macTitleBar := application.MacTitleBarHiddenInset
	if nativeTitlebar {
		macTitleBar = application.MacTitleBarDefault
	}

	app := application.New(application.Options{
		Name:        "Cattail",
		Description: "Tailscale desktop client",
		Icon:        icon,
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Services: []application.Service{
			application.NewService(sysSvc),
			application.NewService(prefSvc),
			application.NewService(tailSvc),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:      applicationID,
			EncryptionKey: sha256.Sum256([]byte(applicationID)),
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				services.HandleSecondInstance(tailSvc, data)
			},
		},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		Linux: application.LinuxOptions{
			DisableQuitOnLastWindowClosed: true,
			ProgramName:                   "Cattail",
			ApplicationID:                 applicationID,
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Cattail",
		Width:            width,
		Height:           height,
		MinWidth:         consts.DEFAULT_WINDOW_WIDTH,
		MinHeight:        consts.DEFAULT_WINDOW_HEIGHT,
		StartState:       startState,
		Frameless:        !nativeTitlebar && runtime.GOOS != "darwin",
		Hidden:           startMinimized,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(27, 38, 54, 0),
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionMicrophone:    application.PermissionDeny,
			application.PermissionCamera:        application.PermissionDeny,
			application.PermissionGeolocation:   application.PermissionDeny,
			application.PermissionNotifications: application.PermissionDeny,
			application.PermissionClipboardRead: application.PermissionDeny,
		},
		Mac: application.MacWindow{
			TitleBar: macTitleBar,
			Backdrop: application.MacBackdropTranslucent,
		},
		Windows: application.WindowsWindow{DisableFramelessWindowDecorations: false},
		Linux: application.LinuxWindow{
			Icon:                icon,
			WebviewGpuPolicy:    application.WebviewGpuPolicyOnDemand,
			WindowIsTranslucent: true,
		},
	})

	services.ConfigurePreferences(prefSvc, window)
	services.StartSystem(sysSvc, app, window, version)
	services.ConfigureTailScale(tailSvc, app, window)
	x, y := prefSvc.GetWindowPosition()
	window.SetPosition(x, y)
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		x, y := window.Position()
		prefSvc.SaveWindowPosition(x, y)
		if !prefSvc.IsTrayVisible() {
			app.Quit()
			return
		}
		window.Hide()
		event.Cancel()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
