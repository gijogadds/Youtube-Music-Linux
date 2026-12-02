(function () {
  if (window.__ytmLinuxInjected) return;
  window.__ytmLinuxInjected = true;

  // 1. Dark scrollbar polish + true 60 FPS fluid Mini-Player CSS mode
  const style = document.createElement('style');
  style.textContent = `
    html, body {
      background-color: #030303 !important;
    }
    ::-webkit-scrollbar {
      width: 8px;
      height: 8px;
    }
    ::-webkit-scrollbar-track {
      background: #030303;
    }
    ::-webkit-scrollbar-thumb {
      background: #2b2b2b;
      border-radius: 4px;
    }
    ::-webkit-scrollbar-thumb:hover {
      background: #484848;
    }

    /* True fluid Mini-Player mode: renders the real live <video> / album art at full 60 FPS */
    html.ytm-mini-mode,
    html.ytm-mini-mode body {
      overflow: hidden !important;
      background: #000000 !important;
    }
    html.ytm-mini-mode ytmusic-nav-bar,
    html.ytm-mini-mode #guide,
    html.ytm-mini-mode #mini-guide,
    html.ytm-mini-mode #guide-wrapper,
    html.ytm-mini-mode tp-yt-app-drawer,
    html.ytm-mini-mode #browse-page,
    html.ytm-mini-mode ytmusic-browse-response,
    html.ytm-mini-mode #side-panel,
    html.ytm-mini-mode ytmusic-player-bar,
    html.ytm-mini-mode #player-bar-background,
    html.ytm-mini-mode .av-toggle,
    html.ytm-mini-mode .top-row-buttons,
    html.ytm-mini-mode .player-minimize-button {
      display: none !important;
      visibility: hidden !important;
    }
    html.ytm-mini-mode ytmusic-player-page {
      display: block !important;
      visibility: visible !important;
      position: fixed !important;
      inset: 0 !important;
      width: 100vw !important;
      height: 100vh !important;
      padding: 0 !important;
      margin: 0 !important;
      z-index: 9999 !important;
      background: #000000 !important;
    }
    html.ytm-mini-mode ytmusic-player-page #main-panel {
      display: flex !important;
      align-items: center !important;
      justify-content: center !important;
      position: fixed !important;
      inset: 0 !important;
      width: 100vw !important;
      height: 100vh !important;
      margin: 0 !important;
      padding: 0 !important;
      background: #000000 !important;
    }
    html.ytm-mini-mode ytmusic-player#player {
      position: fixed !important;
      inset: 0 !important;
      width: 100vw !important;
      height: 100vh !important;
      max-width: 100vw !important;
      max-height: 100vh !important;
      margin: 0 !important;
      padding: 0 !important;
      transform: none !important;
      z-index: 10000 !important;
      background: #000000 !important;
    }
    html.ytm-mini-mode #song-video,
    html.ytm-mini-mode #movie_player,
    html.ytm-mini-mode .html5-video-player,
    html.ytm-mini-mode .html5-video-container {
      width: 100vw !important;
      height: 100vh !important;
      left: 0 !important;
      top: 0 !important;
      background: #000000 !important;
    }
    html.ytm-mini-mode video.video-stream,
    html.ytm-mini-mode #song-video video {
      width: 100vw !important;
      height: 100vh !important;
      left: 0 !important;
      top: 0 !important;
      object-fit: contain !important;
    }
    html.ytm-mini-mode #song-image,
    html.ytm-mini-mode #song-image yt-img-shadow,
    html.ytm-mini-mode #song-image img {
      width: 100% !important;
      height: 100% !important;
      max-width: 100vw !important;
      max-height: 100vh !important;
      object-fit: contain !important;
    }
  `;
  (document.head || document.documentElement).appendChild(style);

  // 2. Playback & Mini-Mode controls exposed to Go
  function getVideo() {
    return (
      document.querySelector('video.video-stream') ||
      document.querySelector('#movie_player video') ||
      document.querySelector('video')
    );
  }

  function getMoviePlayer() {
    return document.querySelector('#movie_player');
  }

  function getMediaSessionHandler(action) {
    const h = navigator.mediaSession && navigator.mediaSession.__ytmHandlers;
    return h && typeof h[action] === 'function' ? h[action] : null;
  }

  function clickSelector(selectors) {
    for (const sel of selectors) {
      const el = document.querySelector(sel);
      if (el) {
        el.click();
        return true;
      }
    }
    return false;
  }

  let userPaused = false;
  let expectAutoAdvance = false;
  let endedAt = 0;

  function scheduleEmit() {
    emitState();
    setTimeout(emitState, 150);
  }

  function doPlay() {
    userPaused = false;
    const p = getMoviePlayer();
    const v = getVideo();

    if (p && typeof p.playVideo === 'function') {
      try { p.playVideo(); } catch (_) {}
    }
    if (v && v.paused) {
      const msPlay = getMediaSessionHandler('play');
      if (msPlay) {
        try { msPlay(); } catch (_) {}
      }
    }
    if (v && v.paused) {
      try {
        const res = v.play();
        if (res && typeof res.catch === 'function') {
          res.catch(function () {
            clickSelector(['#play-pause-button', 'tp-yt-paper-icon-button.play-pause-button', '.play-pause-button']);
          });
        }
      } catch (_) {
        clickSelector(['#play-pause-button', 'tp-yt-paper-icon-button.play-pause-button', '.play-pause-button']);
      }
    } else if (!v) {
      clickSelector(['#play-pause-button', 'tp-yt-paper-icon-button.play-pause-button', '.play-pause-button']);
    }
    scheduleEmit();
  }

  function doPause() {
    userPaused = true;
    expectAutoAdvance = false;
    const p = getMoviePlayer();
    const v = getVideo();

    if (p && typeof p.pauseVideo === 'function') {
      try { p.pauseVideo(); } catch (_) {}
    }
    if (v && !v.paused) {
      const msPause = getMediaSessionHandler('pause');
      if (msPause) {
        try { msPause(); } catch (_) {}
      }
    }
    if (v && !v.paused) {
      try { v.pause(); } catch (_) {}
    }
    if (v && !v.paused) {
      clickSelector(['#play-pause-button', 'tp-yt-paper-icon-button.play-pause-button', '.play-pause-button']);
    }
    scheduleEmit();
  }

  window.__ytmControl = {
    playPause: function () {
      const v = getVideo();
      if (v) {
        if (v.paused || v.ended) {
          doPlay();
        } else {
          doPause();
        }
        return;
      }
      clickSelector(['#play-pause-button', 'tp-yt-paper-icon-button.play-pause-button', '.play-pause-button']);
      scheduleEmit();
    },
    play: function () {
      doPlay();
    },
    pause: function () {
      doPause();
    },
    stop: function () {
      doPause();
    },
    next: function () {
      userPaused = false;
      expectAutoAdvance = true;
      endedAt = Date.now();
      if (!clickSelector(['.next-button', 'tp-yt-paper-icon-button.next-button', '[aria-label="Next"], [aria-label="Próxima"]'])) {
        const msNext = getMediaSessionHandler('nexttrack');
        if (msNext) {
          try { msNext(); } catch (_) {}
        } else {
          const p = getMoviePlayer();
          if (p && typeof p.nextVideo === 'function') {
            try { p.nextVideo(); } catch (_) {}
          }
        }
      }
      scheduleEmit();
    },
    previous: function () {
      userPaused = false;
      expectAutoAdvance = true;
      endedAt = Date.now();
      if (!clickSelector(['.previous-button', 'tp-yt-paper-icon-button.previous-button', '[aria-label="Previous"], [aria-label="Anterior"]'])) {
        const msPrev = getMediaSessionHandler('previoustrack');
        if (msPrev) {
          try { msPrev(); } catch (_) {}
        } else {
          const p = getMoviePlayer();
          if (p && typeof p.previousVideo === 'function') {
            try { p.previousVideo(); } catch (_) {}
          }
        }
      }
      scheduleEmit();
    },
    seek: function (offsetSec) {
      const v = getVideo();
      if (v && Number.isFinite(v.duration)) {
        v.currentTime = Math.max(0, Math.min(v.duration, v.currentTime + offsetSec));
        scheduleEmit();
      }
    },
    setPosition: function (posSec) {
      const v = getVideo();
      if (v && Number.isFinite(v.duration)) {
        v.currentTime = Math.max(0, Math.min(v.duration, posSec));
        scheduleEmit();
      }
    },
    setVolume: function (vol) {
      const v = getVideo();
      if (v) {
        v.volume = Math.max(0, Math.min(1, vol));
        scheduleEmit();
      }
    },
    setMiniMode: function (active) {
      document.documentElement.classList.toggle('ytm-mini-mode', !!active);
      window.dispatchEvent(new Event('resize'));
      setTimeout(function () {
        window.dispatchEvent(new Event('resize'));
      }, 150);
    }
  };

  // Track intentional user clicks on play/pause so our continuity guard never
  // fights an explicit user pause.
  document.addEventListener('click', function (ev) {
    const t = ev.target;
    if (!t || !t.closest) return;
    if (t.closest('#play-pause-button, .play-pause-button')) {
      const v = getVideo();
      if (v) {
        // Before click toggles it: if currently playing, user is pausing.
        userPaused = !v.paused;
        if (userPaused) expectAutoAdvance = false;
      }
    }
  }, true);

  // Dismiss "Are you still listening?" (ytmusic-you-there-renderer) if it ever appears
  function dismissYouTherePrompt() {
    const prompt = document.querySelector('ytmusic-you-there-renderer');
    if (prompt) {
      const btn = prompt.querySelector('button, tp-yt-paper-button, yt-button-renderer');
      if (btn) {
        try { btn.click(); } catch (_) {}
      }
    }
  }

  // Ensure continuous playback across track transitions if a new track loads paused
  function ensureContinuousPlayback() {
    dismissYouTherePrompt();
    if (!expectAutoAdvance || userPaused) return;
    if (Date.now() - endedAt > 12000) {
      expectAutoAdvance = false;
      return;
    }
    const v = getVideo();
    if (v && v.paused && !v.ended && v.readyState >= 1 && v.currentTime < 2) {
      const p = getMoviePlayer();
      if (p && typeof p.playVideo === 'function') {
        try { p.playVideo(); } catch (_) {}
      }
      if (v.paused) {
        try {
          const res = v.play();
          if (res && typeof res.catch === 'function') res.catch(function () {});
        } catch (_) {}
      }
    }
  }

  // 3. Extract current track & playback state and bridge to Go
  let lastPayload = '';

  function readTrackState() {
    let title = '';
    let artist = '';
    let album = '';
    let artwork = '';

    const ms = navigator.mediaSession && navigator.mediaSession.metadata;
    if (ms) {
      title = ms.title || '';
      artist = ms.artist || '';
      album = ms.album || '';
      if (Array.isArray(ms.artwork) && ms.artwork.length > 0) {
        artwork = ms.artwork[ms.artwork.length - 1].src || '';
      }
    }

    if (!title) {
      const titleEl = document.querySelector('ytmusic-player-bar .title');
      if (titleEl) title = (titleEl.textContent || '').trim();
    }
    if (!artist) {
      const bylineEl = document.querySelector('ytmusic-player-bar .byline');
      if (bylineEl) {
        const parts = (bylineEl.textContent || '').split('•').map(s => s.trim()).filter(Boolean);
        if (parts.length > 0) artist = parts[0];
        if (!album && parts.length > 1) album = parts[1];
      }
    }
    if (!artwork) {
      const imgEl = document.querySelector('ytmusic-player-bar .image');
      if (imgEl && imgEl.src) artwork = imgEl.src;
    }

    const v = getVideo();
    const playing = v ? (!v.paused && !v.ended) : false;
    const position = v && Number.isFinite(v.currentTime) ? v.currentTime : 0;
    const duration = v && Number.isFinite(v.duration) ? v.duration : 0;
    const volume = v && Number.isFinite(v.volume) ? v.volume : 1;

    return {
      title,
      artist,
      album,
      artwork,
      url: window.location.href,
      playing,
      position: Math.floor(position),
      duration: Math.floor(duration),
      volume: Math.round(volume * 100) / 100
    };
  }

  function emitState() {
    try {
      const handler = window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.ytm;
      if (!handler) return;
      const st = readTrackState();
      const json = JSON.stringify(st);
      if (json !== lastPayload) {
        lastPayload = json;
        handler.postMessage(json);
      }
    } catch (_) {}
  }

  setInterval(function () {
    ensureContinuousPlayback();
    emitState();
  }, 1000);

  document.addEventListener('play', function () {
    userPaused = false;
    expectAutoAdvance = false;
    emitState();
  }, true);
  document.addEventListener('playing', function () {
    userPaused = false;
    expectAutoAdvance = false;
    emitState();
  }, true);
  document.addEventListener('pause', emitState, true);
  document.addEventListener('ended', function () {
    if (!userPaused) {
      expectAutoAdvance = true;
      endedAt = Date.now();
    }
    emitState();
  }, true);
  document.addEventListener('loadedmetadata', function () {
    ensureContinuousPlayback();
    emitState();
  }, true);
  document.addEventListener('canplay', function () {
    ensureContinuousPlayback();
    emitState();
  }, true);
  document.addEventListener('durationchange', emitState, true);
})();
