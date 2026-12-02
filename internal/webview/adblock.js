(function () {
  if (window.__ytmAdBlockInjected) return;
  window.__ytmAdBlockInjected = true;

  const AD_KEYS = [
    'adPlacements',
    'playerAds',
    'adSlots',
    'adBreakHeartbeatParams',
    'adBreakParams',
    'adSafetyReason'
  ];

  function stripAdsFromObject(obj) {
    if (!obj || typeof obj !== 'object') return obj;
    for (let i = 0; i < AD_KEYS.length; i++) {
      if (AD_KEYS[i] in obj) {
        delete obj[AD_KEYS[i]];
      }
    }
    if (obj.playerResponse && typeof obj.playerResponse === 'object') {
      stripAdsFromObject(obj.playerResponse);
    }
    return obj;
  }

  // 1. Intercept JSON.parse for YouTube Music player payloads
  const origJSONParse = JSON.parse;
  JSON.parse = function (text, reviver) {
    const data = origJSONParse.call(this, text, reviver);
    if (data && typeof data === 'object') {
      if ('adPlacements' in data || 'playerAds' in data || 'adSlots' in data || 'playerResponse' in data) {
        stripAdsFromObject(data);
      }
    }
    return data;
  };

  // 2. Intercept fetch() for /youtubei/v1/player, /next, /browse and block ad endpoints
  const origFetch = window.fetch;
  if (typeof origFetch === 'function') {
    window.fetch = function (input, init) {
      const url = typeof input === 'string' ? input : (input && input.url) || '';
      if (
        url.includes('doubleclick.net') ||
        url.includes('googlesyndication.com') ||
        url.includes('googleadservices.com') ||
        url.includes('/pagead/') ||
        url.includes('/api/stats/ads') ||
        url.includes('/ptracking')
      ) {
        return Promise.resolve(new Response('', { status: 204 }));
      }
      if (url.includes('/youtubei/v1/player') || url.includes('/youtubei/v1/next')) {
        return origFetch.apply(this, arguments).then(function (resp) {
          const ct = resp.headers.get('content-type') || '';
          if (!ct.includes('application/json')) return resp;
          return resp.clone().json().then(function (json) {
            stripAdsFromObject(json);
            const headers = new Headers(resp.headers);
            headers.delete('content-length');
            headers.delete('content-encoding');
            const cleanResp = new Response(JSON.stringify(json), {
              status: resp.status,
              statusText: resp.statusText,
              headers: headers
            });
            try {
              Object.defineProperty(cleanResp, 'url', { value: resp.url });
            } catch (_) {}
            return cleanResp;
          }).catch(function () {
            return resp;
          });
        });
      }
      return origFetch.apply(this, arguments);
    };
  }

  // 3. Intercept XMLHttpRequest to block ad pings
  const origXHROpen = XMLHttpRequest.prototype.open;
  XMLHttpRequest.prototype.open = function (method, url) {
    this.__ytmBlockedAd = typeof url === 'string' && (
      url.includes('doubleclick.net') ||
      url.includes('googlesyndication.com') ||
      url.includes('googleadservices.com') ||
      url.includes('/pagead/') ||
      url.includes('/api/stats/ads')
    );
    return origXHROpen.apply(this, arguments);
  };
  const origXHRSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.send = function () {
    if (this.__ytmBlockedAd) {
      return;
    }
    return origXHRSend.apply(this, arguments);
  };

  // 4. CSS hiding for banners, overlays, and upgrade-to-premium nags
  function injectAdCSS() {
    if (document.getElementById('ytm-adblock-style')) return;
    const style = document.createElement('style');
    style.id = 'ytm-adblock-style';
    style.textContent = `
      ytmusic-mealbar-promo-renderer,
      ytmusic-statement-banner-renderer,
      ytmusic-you-there-renderer,
      ytd-ad-slot-renderer,
      ytd-in-feed-ad-layout-renderer,
      .ytp-ad-module,
      .ytp-ad-overlay-container,
      .ytp-ad-player-overlay,
      .ytp-ad-player-overlay-layout,
      .ytp-ad-image-overlay,
      .ytp-ad-text-overlay,
      #masthead-ad,
      tp-yt-paper-dialog:has(ytmusic-mealbar-promo-renderer) {
        display: none !important;
        visibility: hidden !important;
      }
    `;
    (document.head || document.documentElement).appendChild(style);
  }

  // 5. Fallback player guard: if an ad ever slips through, mute + skip immediately
  let mutedByAdblock = false;
  function skipActiveAd() {
    const player = document.querySelector('#movie_player');
    const adActive = player && (player.classList.contains('ad-showing') || player.classList.contains('ad-interrupting'));
    const video = document.querySelector('video');
    if (adActive) {
      if (video) {
        if (!video.muted) {
          video.muted = true;
          mutedByAdblock = true;
        }
        if (Number.isFinite(video.duration) && video.duration > 0) {
          video.currentTime = video.duration;
        }
      }
      const skipSelectors = [
        '.ytp-ad-skip-button',
        '.ytp-ad-skip-button-modern',
        '.ytp-skip-ad-button',
        'button.ytp-ad-skip-button-modern'
      ];
      for (const sel of skipSelectors) {
        const btn = document.querySelector(sel);
        if (btn) btn.click();
      }
    } else if (mutedByAdblock && video) {
      video.muted = false;
      mutedByAdblock = false;
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', injectAdCSS, { once: true });
  } else {
    injectAdCSS();
  }
  setInterval(skipActiveAd, 400);
})();
