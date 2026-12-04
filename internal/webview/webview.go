package webview

/*
#cgo pkg-config: gtk+-3.0 webkit2gtk-4.1
#include "webview.h"
#include <stdlib.h>
*/
import "C"

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
	"unsafe"

	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
)

//go:embed preload.js
var preloadJS string

//go:embed inject.js
var injectJS string

//go:embed adblock.js
var adblockJS string

// Callbacks receives UI and WebView events on Go's side.
type Callbacks struct {
	OnTrackState       func(state.TrackState)
	OnWindowVisibility func(visible bool)
	OnMiniVisibility   func(visible bool)
	OnWindowResize     func(width, height int)
	OnAlwaysOnTop      func(enabled bool)
	OnZoomChanged      func(zoom float64)
	OnURLChanged       func(url string)
}

// Options configures the native GTK3 + WebKit2GTK window.
type Options struct {
	AppID          string
	AppName        string
	StartURL       string
	HomeURL        string
	DataDir        string
	CacheDir       string
	UserAgent      string
	Width          int
	Height         int
	ZoomLevel      float64
	StartMinimized bool
	CloseToTray    bool
	AlwaysOnTop    bool
	AdBlock        bool
	ResumePosition float64
	ResumeAutoPlay bool
	IconRGBA       []byte
	IconSize       int
	Callbacks      Callbacks
}

var (
	cbMu      sync.RWMutex
	cb        Callbacks
	trackCh   chan state.TrackState
	trackOnce sync.Once
)

func initTrackWorker() {
	trackOnce.Do(func() {
		trackCh = make(chan state.TrackState, 64)
		go func() {
			for st := range trackCh {
				cbMu.RLock()
				fn := cb.OnTrackState
				cbMu.RUnlock()
				if fn != nil {
					fn(st)
				}
			}
		}()
	})
}

// Run starts the GTK3 main loop and blocks until the application quits.
func Run(opts Options) {
	initTrackWorker()
	cbMu.Lock()
	cb = opts.Callbacks
	cbMu.Unlock()

	resumeBootstrap := ""
	if opts.ResumePosition > 0 || opts.ResumeAutoPlay {
		resumeBootstrap = fmt.Sprintf(
			"window.__ytmResume = { position: %.2f, autoPlay: %t };\n",
			opts.ResumePosition,
			opts.ResumeAutoPlay,
		)
	}

	cAppID := C.CString(opts.AppID)
	cAppName := C.CString(opts.AppName)
	cStartURL := C.CString(opts.StartURL)
	cHomeURL := C.CString(opts.HomeURL)
	cDataDir := C.CString(opts.DataDir)
	cCacheDir := C.CString(opts.CacheDir)
	cUserAgent := C.CString(opts.UserAgent)
	cPreloadJS := C.CString(preloadJS)
	cInjectJS := C.CString(resumeBootstrap + injectJS)
	cAdblockJS := C.CString(adblockJS)

	defer func() {
		C.free(unsafe.Pointer(cAppID))
		C.free(unsafe.Pointer(cAppName))
		C.free(unsafe.Pointer(cStartURL))
		C.free(unsafe.Pointer(cHomeURL))
		C.free(unsafe.Pointer(cDataDir))
		C.free(unsafe.Pointer(cCacheDir))
		C.free(unsafe.Pointer(cUserAgent))
		C.free(unsafe.Pointer(cPreloadJS))
		C.free(unsafe.Pointer(cInjectJS))
		C.free(unsafe.Pointer(cAdblockJS))
	}()

	var iconPtr *C.uint8_t
	var cIconBuf unsafe.Pointer
	if len(opts.IconRGBA) > 0 && opts.IconSize > 0 {
		cIconBuf = C.CBytes(opts.IconRGBA)
		defer C.free(cIconBuf)
		iconPtr = (*C.uint8_t)(cIconBuf)
	}

	cOpts := C.ytm_options_t{
		app_id:          cAppID,
		app_name:        cAppName,
		start_url:       cStartURL,
		home_url:        cHomeURL,
		data_dir:        cDataDir,
		cache_dir:       cCacheDir,
		user_agent:      cUserAgent,
		preload_js:      cPreloadJS,
		inject_js:       cInjectJS,
		adblock_js:      cAdblockJS,
		width:           C.int(opts.Width),
		height:          C.int(opts.Height),
		zoom_level:      C.double(opts.ZoomLevel),
		start_minimized: C.bool(opts.StartMinimized),
		close_to_tray:   C.bool(opts.CloseToTray),
		always_on_top:   C.bool(opts.AlwaysOnTop),
		ad_block:        C.bool(opts.AdBlock),
		icon_rgba:       iconPtr,
		icon_size:       C.int(opts.IconSize),
	}

	C.ytm_run(&cOpts)
}

// Show brings the full window to the foreground.
func Show() { C.ytm_show() }

// Hide hides the window to the system tray.
func Hide() { C.ytm_hide() }

// Toggle switches between full window and minimized-to-tray.
func Toggle() { C.ytm_toggle() }

// Quit terminates the GTK main loop cleanly.
func Quit() { C.ytm_quit() }

// Reload reloads the page bypassing cache.
func Reload() { C.ytm_reload() }

// MiniShow displays the fluid 60 FPS floating mini-player mode.
func MiniShow() { C.ytm_mini_show() }

// MiniHide hides the mini-player back to tray.
func MiniHide() { C.ytm_mini_hide() }

// MiniToggle toggles the fluid 60 FPS floating mini-player mode.
func MiniToggle() { C.ytm_mini_toggle() }

// EvalJS runs JavaScript inside the YouTube Music page.
func EvalJS(script string) {
	cScript := C.CString(script)
	defer C.free(unsafe.Pointer(cScript))
	C.ytm_eval_js(cScript)
}

// LoadURL navigates the WebView to the specified URL.
func LoadURL(u string) {
	cURL := C.CString(u)
	defer C.free(unsafe.Pointer(cURL))
	C.ytm_load_url(cURL)
}

// SetTitle updates the GTK HeaderBar title and subtitle.
func SetTitle(title, subtitle string) {
	cTitle := C.CString(title)
	cSub := C.CString(subtitle)
	defer C.free(unsafe.Pointer(cTitle))
	defer C.free(unsafe.Pointer(cSub))
	C.ytm_set_title(cTitle, cSub)
}

// SetPlaying updates the Play/Pause icon in the mini-mode HeaderBar.
func SetPlaying(playing bool) {
	C.ytm_set_playing(C.bool(playing))
}

// SetCloseToTray updates whether closing the window hides it to the tray.
func SetCloseToTray(enabled bool) {
	C.ytm_set_close_to_tray(C.bool(enabled))
}

// SetAlwaysOnTop updates whether the window stays above other windows.
func SetAlwaysOnTop(enabled bool) {
	C.ytm_set_always_on_top(C.bool(enabled))
}

// SetAdBlock updates whether the AdBlock script is injected on page loads.
func SetAdBlock(enabled bool) {
	C.ytm_set_ad_block(C.bool(enabled))
}

// Playback helper commands
func PlayPause()              { EvalJS("window.__ytmControl && window.__ytmControl.playPause();") }
func Play()                   { EvalJS("window.__ytmControl && window.__ytmControl.play();") }
func Pause()                  { EvalJS("window.__ytmControl && window.__ytmControl.pause();") }
func Stop()                   { EvalJS("window.__ytmControl && window.__ytmControl.stop();") }
func Next()                   { EvalJS("window.__ytmControl && window.__ytmControl.next();") }
func Previous()               { EvalJS("window.__ytmControl && window.__ytmControl.previous();") }
func Seek(offsetSec float64)  { EvalJS(fmt.Sprintf("window.__ytmControl && window.__ytmControl.seek(%f);", offsetSec)) }
func SetPosition(sec float64) { EvalJS(fmt.Sprintf("window.__ytmControl && window.__ytmControl.setPosition(%f);", sec)) }
func SetVolume(vol float64)   { EvalJS(fmt.Sprintf("window.__ytmControl && window.__ytmControl.setVolume(%f);", vol)) }

//export goOnTrackMessage
func goOnTrackMessage(cJSON *C.char) {
	raw := C.GoString(cJSON)
	var st state.TrackState
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return
	}
	if trackCh != nil {
		select {
		case trackCh <- st:
		default:
			// Drop oldest queued state if full to keep the latest state ordered
			select {
			case <-trackCh:
			default:
			}
			select {
			case trackCh <- st:
			default:
			}
		}
	}
}

//export goOnWindowVisibility
func goOnWindowVisibility(visible C.int) {
	cbMu.RLock()
	fn := cb.OnWindowVisibility
	cbMu.RUnlock()
	if fn != nil {
		go fn(visible != 0)
	}
}

//export goOnMiniVisibility
func goOnMiniVisibility(visible C.int) {
	cbMu.RLock()
	fn := cb.OnMiniVisibility
	cbMu.RUnlock()
	if fn != nil {
		go fn(visible != 0)
	}
}

//export goOnWindowResize
func goOnWindowResize(width, height C.int) {
	cbMu.RLock()
	fn := cb.OnWindowResize
	cbMu.RUnlock()
	if fn != nil {
		go fn(int(width), int(height))
	}
}

//export goOnAlwaysOnTopChanged
func goOnAlwaysOnTopChanged(enabled C.int) {
	cbMu.RLock()
	fn := cb.OnAlwaysOnTop
	cbMu.RUnlock()
	if fn != nil {
		go fn(enabled != 0)
	}
}

//export goOnZoomChanged
func goOnZoomChanged(zoom C.double) {
	cbMu.RLock()
	fn := cb.OnZoomChanged
	cbMu.RUnlock()
	if fn != nil {
		go fn(float64(zoom))
	}
}

//export goOnURLChanged
func goOnURLChanged(cURL *C.char) {
	u := C.GoString(cURL)
	cbMu.RLock()
	fn := cb.OnURLChanged
	cbMu.RUnlock()
	if fn != nil {
		go fn(u)
	}
}
