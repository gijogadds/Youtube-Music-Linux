package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gijogadds/Youtube-Music-Linux/internal/config"
	"github.com/gijogadds/Youtube-Music-Linux/internal/icon"
	"github.com/gijogadds/Youtube-Music-Linux/internal/instance"
	"github.com/gijogadds/Youtube-Music-Linux/internal/mpris"
	"github.com/gijogadds/Youtube-Music-Linux/internal/notify"
	"github.com/gijogadds/Youtube-Music-Linux/internal/state"
	"github.com/gijogadds/Youtube-Music-Linux/internal/tray"
	"github.com/gijogadds/Youtube-Music-Linux/internal/webview"
)

func init() {
	// GTK3 requires running on the main OS thread.
	runtime.LockOSThread()
}

var httpClient = &http.Client{Timeout: 5 * time.Second}

func downloadImage(u string) []byte {
	if u == "" || (!strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://")) {
		return nil
	}
	resp, err := httpClient.Get(u)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20)) // max 2 MB
	if err != nil || len(data) == 0 {
		return nil
	}
	return data
}

func main() {
	var (
		flagMinimized = flag.Bool("minimized", false, "Iniciar minimizado na bandeja do sistema")
		flagPlayPause = flag.Bool("play-pause", false, "Alternar reproduzir/pausar na instância ativa")
		flagNext      = flag.Bool("next", false, "Avançar para a próxima faixa na instância ativa")
		flagPrev      = flag.Bool("prev", false, "Voltar para a faixa anterior na instância ativa")
		flagToggle    = flag.Bool("toggle", false, "Mostrar/ocultar a janela da instância ativa")
		flagMini      = flag.Bool("mini", false, "Mostrar/ocultar o modo miniatura (Mini-player fluido)")
		flagQuit      = flag.Bool("quit", false, "Encerrar a instância ativa")
		flagVersion   = flag.Bool("version", false, "Exibir versão e sair")
	)
	flag.Parse()

	if *flagVersion {
		fmt.Printf("%s v%s\n", config.AppName, config.Version)
		return
	}

	remoteCmd := "SHOW"
	switch {
	case *flagPlayPause:
		remoteCmd = "PLAY_PAUSE"
	case *flagNext:
		remoteCmd = "NEXT"
	case *flagPrev:
		remoteCmd = "PREV"
	case *flagToggle:
		remoteCmd = "TOGGLE"
	case *flagMini:
		remoteCmd = "MINI"
	case *flagQuit:
		remoteCmd = "QUIT"
	}

	cfgMgr, err := config.Load()
	if err != nil {
		log.Fatalf("erro ao carregar configuração: %v", err)
	}
	cfg := cfgMgr.Get()

	var (
		stateMu           sync.Mutex
		currentTrack      state.TrackState
		lastNotifKey      string
		notifTimer        *time.Timer
		lastSavedTrackURL string
		lastSavedAt       time.Time
		lastArtURL        string
		cachedArtBytes    []byte
		windowVisible     = !(cfg.StartMinimized || *flagMinimized)
		miniPlayerVisible = false
		trayIcon          *tray.Tray
		mprisSrv          *mpris.Server
		notifier          = notify.New()
	)
	defer notifier.Close()

	savePlaybackState := func(st state.TrackState) {
		watchURL := st.WatchURL
		if watchURL == "" && strings.HasPrefix(st.URL, "https://music.youtube.com/watch?v=") {
			watchURL = st.URL
		}
		if watchURL == "" || st.Title == "" {
			return
		}
		_ = cfgMgr.Update(func(c *config.Config) {
			c.LastTrackURL = watchURL
			c.LastTrackTitle = st.Title
			c.LastPosition = st.PositionSec
			c.LastWasPlaying = st.Playing
			if strings.HasPrefix(st.URL, "https://music.youtube.com/") {
				c.LastURL = st.URL
			}
		})
	}

	refreshTray := func() {
		if trayIcon == nil {
			return
		}
		c := cfgMgr.Get()
		stateMu.Lock()
		tr := currentTrack
		vis := windowVisible
		miniVis := miniPlayerVisible
		thumb := cachedArtBytes
		stateMu.Unlock()

		trayIcon.Update(tray.MenuState{
			Track:              tr,
			ThumbBytes:         thumb,
			WindowVisible:      vis,
			MiniPlayerVisible:  miniVis,
			AdBlock:            c.AdBlock,
			AlwaysOnTop:        c.AlwaysOnTop,
			TrackNotifications: c.TrackNotifications,
			CloseToTray:        c.CloseToTray,
			Autostart:          config.IsAutostartEnabled(),
		})
	}

	handleRemoteCommand := func(cmd string) {
		switch cmd {
		case "SHOW":
			webview.Show()
		case "TOGGLE":
			webview.Toggle()
		case "MINI":
			webview.MiniToggle()
		case "PLAY_PAUSE":
			webview.PlayPause()
		case "NEXT":
			webview.Next()
		case "PREV":
			webview.Previous()
		case "QUIT":
			webview.Quit()
		}
	}

	guard, alreadyRunning, err := instance.Acquire(config.CacheDir(), remoteCmd, handleRemoteCommand)
	if err != nil {
		log.Printf("aviso: single-instance desativado (%v)", err)
	}
	if alreadyRunning {
		return
	}
	defer guard.Close()

	// Start MPRIS2 D-Bus server for GNOME media controls & hardware media keys.
	mprisSrv, err = mpris.Start(mpris.Handlers{
		Raise:       webview.Show,
		Quit:        webview.Quit,
		Play:        webview.Play,
		Pause:       webview.Pause,
		PlayPause:   webview.PlayPause,
		Next:        webview.Next,
		Previous:    webview.Previous,
		Stop:        webview.Stop,
		Seek:        webview.Seek,
		SetPosition: webview.SetPosition,
		SetVolume:   webview.SetVolume,
	})
	if err != nil {
		log.Printf("aviso: MPRIS2 indisponível (%v)", err)
	} else {
		defer mprisSrv.Close()
	}

	// Start pure-Go D-Bus System Tray (StatusNotifierItem + DBusMenu).
	trayIcon, err = tray.Start(tray.MenuState{
		WindowVisible:      windowVisible,
		MiniPlayerVisible:  miniPlayerVisible,
		AdBlock:            cfg.AdBlock,
		AlwaysOnTop:        cfg.AlwaysOnTop,
		TrackNotifications: cfg.TrackNotifications,
		CloseToTray:        cfg.CloseToTray,
		Autostart:          config.IsAutostartEnabled(),
	}, tray.Callbacks{
		OnToggleWindow:     webview.Toggle,
		OnToggleMiniPlayer: webview.MiniToggle,
		OnPlayPause:        webview.PlayPause,
		OnNext:             webview.Next,
		OnPrevious:         webview.Previous,
		OnToggleAdBlock: func() {
			var next bool
			_ = cfgMgr.Update(func(c *config.Config) {
				c.AdBlock = !c.AdBlock
				next = c.AdBlock
			})
			webview.SetAdBlock(next)
			refreshTray()
			webview.Reload()
		},
		OnToggleAlwaysOnTop: func() {
			var next bool
			_ = cfgMgr.Update(func(c *config.Config) {
				c.AlwaysOnTop = !c.AlwaysOnTop
				next = c.AlwaysOnTop
			})
			webview.SetAlwaysOnTop(next)
			refreshTray()
		},
		OnToggleTrackNotify: func() {
			_ = cfgMgr.Update(func(c *config.Config) {
				c.TrackNotifications = !c.TrackNotifications
			})
			refreshTray()
		},
		OnToggleCloseToTray: func() {
			var next bool
			_ = cfgMgr.Update(func(c *config.Config) {
				c.CloseToTray = !c.CloseToTray
				next = c.CloseToTray
			})
			webview.SetCloseToTray(next)
			refreshTray()
		},
		OnToggleAutostart: func() {
			_ = config.SetAutostart(!config.IsAutostartEnabled())
			refreshTray()
		},
		OnQuit: webview.Quit,
	})
	if err != nil {
		log.Printf("aviso: bandeja do sistema indisponível (%v)", err)
	} else {
		defer trayIcon.Close()
	}

	// Graceful exit on SIGINT / SIGTERM (persist latest playback position before quitting)
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		stateMu.Lock()
		tr := currentTrack
		stateMu.Unlock()
		savePlaybackState(tr)
		webview.Quit()
	}()

	startURL := cfg.LastURL
	var resumePos float64
	var resumeAutoPlay bool
	if strings.HasPrefix(cfg.LastTrackURL, "https://music.youtube.com/watch?v=") {
		startURL = cfg.LastTrackURL
		resumePos = cfg.LastPosition
		resumeAutoPlay = cfg.LastWasPlaying
	}
	if startURL == "" {
		startURL = config.HomeURL
	}

	// Launch native GTK3 + WebKit2GTK window (blocks until quit).
	webview.Run(webview.Options{
		AppID:          config.AppID,
		AppName:        config.AppName,
		StartURL:       startURL,
		HomeURL:        config.HomeURL,
		DataDir:        config.DataDir(),
		CacheDir:       config.CacheDir(),
		UserAgent:      cfg.UserAgent,
		Width:          cfg.Width,
		Height:         cfg.Height,
		ZoomLevel:      cfg.ZoomLevel,
		StartMinimized: cfg.StartMinimized || *flagMinimized,
		CloseToTray:    cfg.CloseToTray,
		AlwaysOnTop:    cfg.AlwaysOnTop,
		AdBlock:        cfg.AdBlock,
		ResumePosition: resumePos,
		ResumeAutoPlay: resumeAutoPlay,
		IconRGBA:       icon.RenderRGBA(128),
		IconSize:       128,
		Callbacks: webview.Callbacks{
			OnTrackState: func(st state.TrackState) {
				stateMu.Lock()
				prev := currentTrack
				currentTrack = st
				notifKey := st.Title + "|" + st.Artist
				shouldScheduleNotify := st.Playing && st.Title != "" && notifKey != lastNotifKey
				if shouldScheduleNotify {
					if notifTimer != nil {
						notifTimer.Stop()
					}
					pendingKey := notifKey
					pendingTitle := st.Title
					pendingArtist := st.Artist
					pendingAlbum := st.Album
					notifTimer = time.AfterFunc(800*time.Millisecond, func() {
						stateMu.Lock()
						if currentTrack.Title != pendingTitle || !currentTrack.Playing || pendingKey == lastNotifKey {
							stateMu.Unlock()
							return
						}
						lastNotifKey = pendingKey
						stateMu.Unlock()

						if cfgMgr.Get().TrackNotifications {
							body := pendingArtist
							if pendingAlbum != "" && pendingAlbum != pendingArtist {
								body += " — " + pendingAlbum
							}
							notifier.ShowTrack(pendingTitle, body)
						}
					})
				}
				artChanged := st.ArtworkURL != "" && st.ArtworkURL != lastArtURL
				if artChanged {
					lastArtURL = st.ArtworkURL
				}

				watchURL := st.WatchURL
				if watchURL == "" && strings.HasPrefix(st.URL, "https://music.youtube.com/watch?v=") {
					watchURL = st.URL
				}
				shouldSaveProgress := watchURL != "" && st.Title != "" && (watchURL != lastSavedTrackURL ||
					st.Playing != prev.Playing ||
					time.Since(lastSavedAt) >= 5*time.Second)
				if shouldSaveProgress {
					lastSavedTrackURL = watchURL
					lastSavedAt = time.Now()
				}
				stateMu.Unlock()

				if shouldSaveProgress {
					savePlaybackState(st)
				}

				if mprisSrv != nil {
					mprisSrv.Update(st)
				}

				if st.Playing != prev.Playing {
					webview.SetPlaying(st.Playing)
				}

				// Download & cache album artwork for the tray menu thumbnail icon
				if artChanged {
					go func(artURL string) {
						imgBytes := downloadImage(artURL)
						if len(imgBytes) == 0 {
							return
						}
						stateMu.Lock()
						if lastArtURL == artURL {
							cachedArtBytes = imgBytes
						}
						stateMu.Unlock()
						refreshTray()
					}(st.ArtworkURL)
				}

				if st.Title != prev.Title || st.Artist != prev.Artist || st.Playing != prev.Playing {
					if st.Title != "" {
						sub := "Pausado"
						if st.Playing {
							sub = "Reproduzindo"
						}
						if st.Artist != "" {
							sub = st.Artist + " • " + sub
						}
						webview.SetTitle(st.Title, sub)
					} else {
						webview.SetTitle(config.AppName, "music.youtube.com")
					}
					refreshTray()
				}
			},
			OnWindowVisibility: func(visible bool) {
				stateMu.Lock()
				windowVisible = visible
				stateMu.Unlock()
				refreshTray()
			},
			OnMiniVisibility: func(visible bool) {
				stateMu.Lock()
				miniPlayerVisible = visible
				stateMu.Unlock()
				refreshTray()
			},
			OnWindowResize: func(w, h int) {
				_ = cfgMgr.Update(func(c *config.Config) {
					c.Width = w
					c.Height = h
				})
			},
			OnAlwaysOnTop: func(enabled bool) {
				_ = cfgMgr.Update(func(c *config.Config) {
					c.AlwaysOnTop = enabled
				})
				refreshTray()
			},
			OnZoomChanged: func(zoom float64) {
				_ = cfgMgr.Update(func(c *config.Config) {
					c.ZoomLevel = zoom
				})
			},
			OnURLChanged: func(u string) {
				_ = cfgMgr.Update(func(c *config.Config) {
					c.LastURL = u
				})
			},
		},
	})

	stateMu.Lock()
	if notifTimer != nil {
		notifTimer.Stop()
	}
	finalTrack := currentTrack
	stateMu.Unlock()
	savePlaybackState(finalTrack)
}
