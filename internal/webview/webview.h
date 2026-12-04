#ifndef YTM_WEBVIEW_H
#define YTM_WEBVIEW_H

#include <stdbool.h>
#include <stdint.h>

typedef struct {
    const char *app_id;
    const char *app_name;
    const char *start_url;
    const char *home_url;
    const char *data_dir;
    const char *cache_dir;
    const char *user_agent;
    const char *preload_js;
    const char *inject_js;
    const char *adblock_js;
    int width;
    int height;
    double zoom_level;
    bool start_minimized;
    bool close_to_tray;
    bool always_on_top;
    bool ad_block;
    const uint8_t *icon_rgba;
    int icon_size;
} ytm_options_t;

void ytm_run(const ytm_options_t *opts);

// Thread-safe operations (dispatched via g_idle_add onto the GTK main thread)
void ytm_show(void);
void ytm_hide(void);
void ytm_toggle(void);
void ytm_quit(void);
void ytm_eval_js(const char *script);
void ytm_load_url(const char *url);
void ytm_reload(void);
void ytm_set_title(const char *title, const char *subtitle);
void ytm_set_playing(bool playing);
void ytm_set_close_to_tray(bool enabled);
void ytm_set_always_on_top(bool enabled);
void ytm_set_ad_block(bool enabled);

// Fluid 60 FPS Mini-Player mode on the live WebView window
void ytm_mini_show(void);
void ytm_mini_hide(void);
void ytm_mini_toggle(void);

// Go callbacks implemented in webview.go
extern void goOnTrackMessage(char *json);
extern void goOnWindowVisibility(int visible);
extern void goOnMiniVisibility(int visible);
extern void goOnWindowResize(int width, int height);
extern void goOnAlwaysOnTopChanged(int enabled);
extern void goOnZoomChanged(double zoom);
extern void goOnURLChanged(char *url);

#endif
