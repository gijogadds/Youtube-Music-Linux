(function () {
  if (window.__ytmPreloadInjected) return;
  window.__ytmPreloadInjected = true;

  // 1. Keep page visibility always "visible" even when minimized to the system tray
  //    so YouTube Music never pauses, throttles, or blocks track-to-track autoplay.
  try {
    Object.defineProperty(Document.prototype, 'hidden', {
      configurable: true,
      get: function () { return false; }
    });
    Object.defineProperty(Document.prototype, 'visibilityState', {
      configurable: true,
      get: function () { return 'visible'; }
    });
    const origDocAddEventListener = Document.prototype.addEventListener;
    Document.prototype.addEventListener = function (type, listener, options) {
      if (type === 'visibilitychange' || type === 'webkitvisibilitychange') {
        return;
      }
      return origDocAddEventListener.call(this, type, listener, options);
    };
  } catch (_) {}

  // 2. Shim navigator.mediaSession before YouTube Music loads so WebKitGTK does
  //    not register a second, conflicting org.mpris.MediaPlayer2.org.webkit.*
  //    D-Bus player alongside our Go MPRIS2 server (org.mpris.MediaPlayer2.youtubemusic).
  //    Metadata and action handlers are preserved in JS for inject.js.
  try {
    const handlers = Object.create(null);
    const shim = {
      metadata: null,
      playbackState: 'none',
      setActionHandler: function (action, handler) {
        if (typeof action === 'string') {
          if (typeof handler === 'function') {
            handlers[action] = handler;
          } else {
            delete handlers[action];
          }
        }
      },
      setPositionState: function () {},
      setMicrophoneActive: function () {},
      setCameraActive: function () {},
      __ytmHandlers: handlers
    };

    if (typeof window.MediaMetadata !== 'function') {
      window.MediaMetadata = function MediaMetadata(init) {
        init = init || {};
        this.title = init.title || '';
        this.artist = init.artist || '';
        this.album = init.album || '';
        this.artwork = Array.isArray(init.artwork) ? init.artwork : [];
      };
    }

    Object.defineProperty(navigator, 'mediaSession', {
      configurable: true,
      enumerable: true,
      get: function () { return shim; }
    });
  } catch (_) {}
})();

