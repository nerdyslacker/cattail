package services

import (
	"cattail/backend/consts"
	"cattail/backend/types"
	"github.com/wailsapp/wails/v3/pkg/application"
	runtime2 "runtime"
	"sync"
	"time"
)

type systemService struct {
	app        *application.App
	window     *application.WebviewWindow
	appVersion string
}

var system *systemService
var onceSystem sync.Once

func System() *systemService {
	if system == nil {
		onceSystem.Do(func() {
			system = &systemService{
				appVersion: "0.0.0",
			}
			go system.loopWindowEvent()
		})
	}
	return system
}

func StartSystem(s *systemService, app *application.App, window *application.WebviewWindow, version string) {
	s.app = app
	s.window = window
	s.appVersion = version

	if screen, err := window.GetScreen(); err == nil && screen != nil {
		if screen.WorkArea.Width < consts.MIN_WINDOW_WIDTH || screen.WorkArea.Height < consts.MIN_WINDOW_HEIGHT {
			window.Maximise()
		}
	}
}

func (s *systemService) Info() (resp types.JSResp) {
	resp.Success = true
	resp.Data = struct {
		OS      string `json:"os"`
		Arch    string `json:"arch"`
		Version string `json:"version"`
	}{
		OS:      runtime2.GOOS,
		Arch:    runtime2.GOARCH,
		Version: s.appVersion,
	}
	return
}

func (s *systemService) loopWindowEvent() {
	var fullscreen, maximised, minimised, normal bool
	var width, height int
	var dirty bool
	for {
		time.Sleep(300 * time.Millisecond)
		if s.window == nil {
			continue
		}

		dirty = false
		if f := s.window.IsFullscreen(); f != fullscreen {
			// full-screen switched
			fullscreen = f
			dirty = true
		}

		if w, h := s.window.Size(); w != width || h != height {
			// window size changed
			width, height = w, h
			dirty = true
		}

		if m := s.window.IsMaximised(); m != maximised {
			maximised = m
			dirty = true
		}

		if m := s.window.IsMinimised(); m != minimised {
			minimised = m
			dirty = true
		}

		if n := !fullscreen && !maximised && !minimised; n != normal {
			normal = n
			dirty = true
		}

		if dirty {
			s.app.Event.Emit("window_changed", map[string]any{
				"fullscreen": fullscreen,
				"width":      width,
				"height":     height,
				"maximised":  maximised,
				"minimised":  minimised,
				"normal":     normal,
			})

			if !fullscreen && !minimised {
				// save window size and position
				Preferences().SaveWindowSize(width, height, maximised)
			}
		}
	}
}
