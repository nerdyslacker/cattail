package types

import (
	"cattail/backend/consts"
	"runtime"
)

const (
	ExitNodeSelectionPrevious    = "previous"
	ExitNodeSelectionRecommended = "recommended"
)

type Preferences struct {
	Behavior       PreferencesBehavior      `json:"behavior" yaml:"behavior"`
	General        PreferencesGeneral       `json:"general" yaml:"general"`
	Editor         PreferencesEditor        `json:"editor" yaml:"editor"`
	Cli            PreferencesCli           `json:"cli" yaml:"cli"`
	Decoder        []PreferencesDecoder     `json:"decoder" yaml:"decoder,omitempty"`
	SshCredentials map[string]SSHCredential `json:"sshCredentials" yaml:"ssh_credentials,omitempty"`
}

type SSHCredential struct {
	Host     string `json:"host" yaml:"host"`
	Port     int    `json:"port" yaml:"port"`
	Username string `json:"username" yaml:"username"`
	KeyPath  string `json:"keyPath" yaml:"key_path"`
}

func NewPreferences() Preferences {
	return Preferences{
		Behavior: PreferencesBehavior{
			AsideWidth:      consts.DEFAULT_ASIDE_WIDTH,
			WindowWidth:     consts.DEFAULT_WINDOW_WIDTH,
			WindowHeight:    consts.DEFAULT_WINDOW_HEIGHT,
			NativeTitlebar:  true,
			RefreshInterval: 30,
			TrayVisible:     true,
			TrayAvailable:   TrayAvailable(),
		},
		General: PreferencesGeneral{
			Theme:             "auto",
			ThemePreset:       "default",
			ExitNodeSelection: ExitNodeSelectionPrevious,
			Language:          "auto",
			FontSize:          consts.DEFAULT_FONT_SIZE,
			ScanSize:          consts.DEFAULT_SCAN_SIZE,
			KeyIconStyle:      0,
			CheckUpdate:       true,
		},
		Editor: PreferencesEditor{
			FontSize:    consts.DEFAULT_FONT_SIZE,
			ShowLineNum: true,
			ShowFolding: true,
			DropText:    true,
			Links:       true,
		},
		Cli: PreferencesCli{
			FontSize:    consts.DEFAULT_FONT_SIZE,
			CursorStyle: "block",
		},
		Decoder: []PreferencesDecoder{},
	}
}

func TrayAvailable() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows"
}

func (p *Preferences) Normalize(trayAvailable bool) {
	p.Behavior.RefreshInterval = min(30, max(1, p.Behavior.RefreshInterval))
	p.Behavior.TrayAvailable = trayAvailable
	if !trayAvailable {
		p.Behavior.StartMinimized = false
		p.Behavior.TrayVisible = false
	} else if p.Behavior.StartMinimized {
		p.Behavior.TrayVisible = true
	}
}

type PreferencesBehavior struct {
	AsideWidth      int  `json:"asideWidth" yaml:"aside_width"`
	WindowWidth     int  `json:"windowWidth" yaml:"window_width"`
	WindowHeight    int  `json:"windowHeight" yaml:"window_height"`
	WindowMaximised bool `json:"windowMaximised" yaml:"window_maximised"`
	WindowPosX      int  `json:"windowPosX" yaml:"window_pos_x"`
	WindowPosY      int  `json:"windowPosY" yaml:"window_pos_y"`
	NativeTitlebar  bool `json:"nativeTitlebar" yaml:"native_titlebar"`
	RefreshInterval int  `json:"refreshInterval" yaml:"refresh_interval"`
	StartMinimized  bool `json:"startMinimized" yaml:"start_minimized"`
	TrayVisible     bool `json:"trayVisible" yaml:"tray_visible"`
	TrayAvailable   bool `json:"trayAvailable" yaml:"-"`
}

type PreferencesGeneral struct {
	Theme             string   `json:"theme" yaml:"theme"`
	ThemePreset       string   `json:"themePreset" yaml:"theme_preset"`
	ExitNodeSelection string   `json:"exitNodeSelection" yaml:"exit_node_selection"`
	TaildropDirectory string   `json:"taildropDirectory" yaml:"taildrop_directory,omitempty"`
	Language          string   `json:"language" yaml:"language"`
	Font              string   `json:"font" yaml:"font,omitempty"`
	FontFamily        []string `json:"fontFamily" yaml:"font_family,omitempty"`
	FontSize          int      `json:"fontSize" yaml:"font_size"`
	ScanSize          int      `json:"scanSize" yaml:"scan_size"`
	KeyIconStyle      int      `json:"keyIconStyle" yaml:"key_icon_style"`
	UseSysProxy       bool     `json:"useSysProxy" yaml:"use_sys_proxy,omitempty"`
	UseSysProxyHttp   bool     `json:"useSysProxyHttp" yaml:"use_sys_proxy_http,omitempty"`
	CheckUpdate       bool     `json:"checkUpdate" yaml:"check_update"`
	SkipVersion       string   `json:"skipVersion" yaml:"skip_version,omitempty"`
}

type PreferencesEditor struct {
	Font        string   `json:"font" yaml:"font,omitempty"`
	FontFamily  []string `json:"fontFamily" yaml:"font_family,omitempty"`
	FontSize    int      `json:"fontSize" yaml:"font_size"`
	ShowLineNum bool     `json:"showLineNum" yaml:"show_line_num"`
	ShowFolding bool     `json:"showFolding" yaml:"show_folding"`
	DropText    bool     `json:"dropText" yaml:"drop_text"`
	Links       bool     `json:"links" yaml:"links"`
}

type PreferencesCli struct {
	FontFamily  []string `json:"fontFamily" yaml:"font_family,omitempty"`
	FontSize    int      `json:"fontSize" yaml:"font_size"`
	CursorStyle string   `json:"cursorStyle" yaml:"cursor_style,omitempty"`
}

type PreferencesDecoder struct {
	Name       string   `json:"name" yaml:"name"`
	Enable     bool     `json:"enable" yaml:"enable"`
	Auto       bool     `json:"auto" yaml:"auto"`
	DecodePath string   `json:"decodePath" yaml:"decode_path"`
	DecodeArgs []string `json:"decodeArgs" yaml:"decode_args,omitempty"`
	EncodePath string   `json:"encodePath" yaml:"encode_path"`
	EncodeArgs []string `json:"encodeArgs" yaml:"encode_args,omitempty"`
}
