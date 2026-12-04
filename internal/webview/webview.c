#include "webview.h"

#include <gtk/gtk.h>
#include <gdk/gdkkeysyms.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
    GtkWidget *window;
    GtkWidget *header;
    GtkWidget *webview;
    WebKitUserContentManager *ucm;

    // Full-mode HeaderBar widgets
    GtkWidget *btn_back;
    GtkWidget *btn_forward;
    GtkWidget *btn_reload;
    GtkWidget *btn_home;
    GtkWidget *btn_pin;
    GtkWidget *btn_mini;
    GtkWidget *btn_hide;

    // Mini-mode HeaderBar widgets
    GtkWidget *mini_btn_prev;
    GtkWidget *mini_btn_play;
    GtkWidget *mini_btn_next;
    GtkWidget *mini_btn_expand;

    char *home_url;
    char *preload_js;
    char *inject_js;
    char *adblock_js;
    bool ad_block;
    bool close_to_tray;
    bool always_on_top;
    bool force_quit;
    bool visible;
    bool mini_mode;
    int saved_w;
    int saved_h;
    double zoom_level;
} ytm_state_t;

static ytm_state_t g_app = {0};

static const char *DARK_CSS =
    "headerbar.ytm-header {"
    "  background-color: #0b0b0b;"
    "  background-image: none;"
    "  color: #f1f1f1;"
    "  border-bottom: 1px solid #212121;"
    "  min-height: 36px;"
    "  padding: 2px 8px;"
    "  box-shadow: none;"
    "}"
    "headerbar.ytm-header.ytm-header-mini {"
    "  min-height: 30px;"
    "  padding: 1px 6px;"
    "}"
    "headerbar.ytm-header .title {"
    "  color: #ffffff;"
    "  font-weight: 600;"
    "  font-size: 13px;"
    "}"
    "headerbar.ytm-header .subtitle {"
    "  color: #aaaaaa;"
    "  font-size: 11px;"
    "}"
    "headerbar.ytm-header button {"
    "  background: transparent;"
    "  border: none;"
    "  border-radius: 6px;"
    "  color: #d4d4d4;"
    "  padding: 4px 7px;"
    "  box-shadow: none;"
    "}"
    "headerbar.ytm-header button:hover {"
    "  background-color: #212121;"
    "  color: #ffffff;"
    "}"
    "headerbar.ytm-header button:checked {"
    "  background-color: rgba(255, 0, 0, 0.22);"
    "  color: #ff4e4e;"
    "}"
    "window.ytm-window {"
    "  background-color: #030303;"
    "}";

static void apply_header_mode(bool mini) {
    GtkStyleContext *ctx = gtk_widget_get_style_context(g_app.header);
    if (mini) {
        gtk_style_context_add_class(ctx, "ytm-header-mini");
    } else {
        gtk_style_context_remove_class(ctx, "ytm-header-mini");
    }

    // Full-mode buttons
    gtk_widget_set_visible(g_app.btn_back, !mini);
    gtk_widget_set_visible(g_app.btn_forward, !mini);
    gtk_widget_set_visible(g_app.btn_reload, !mini);
    gtk_widget_set_visible(g_app.btn_home, !mini);
    gtk_widget_set_visible(g_app.btn_pin, !mini);
    gtk_widget_set_visible(g_app.btn_mini, !mini);

    // Mini-mode buttons
    gtk_widget_set_visible(g_app.mini_btn_prev, mini);
    gtk_widget_set_visible(g_app.mini_btn_play, mini);
    gtk_widget_set_visible(g_app.mini_btn_next, mini);
    gtk_widget_set_visible(g_app.mini_btn_expand, mini);
}

static void enter_mini_mode_on_main_thread(void) {
    if (!g_app.window) return;

    if (!g_app.mini_mode) {
        if (g_app.visible && gtk_widget_get_visible(g_app.window)) {
            int w = 0, h = 0;
            gtk_window_get_size(GTK_WINDOW(g_app.window), &w, &h);
            if (w >= 500 && h >= 400) {
                g_app.saved_w = w;
                g_app.saved_h = h;
            }
        }
        g_app.mini_mode = true;
    }

    gtk_window_unmaximize(GTK_WINDOW(g_app.window));
    gtk_window_set_keep_above(GTK_WINDOW(g_app.window), TRUE);
    gtk_widget_set_size_request(g_app.window, 340, 220);
    gtk_window_resize(GTK_WINDOW(g_app.window), 400, 260);

    // Show window and apply mini HeaderBar layout
    gtk_widget_show(g_app.webview);
    gtk_widget_show(g_app.header);
    gtk_widget_show(g_app.window);
    apply_header_mode(true);
    gtk_window_deiconify(GTK_WINDOW(g_app.window));
    gtk_window_present(GTK_WINDOW(g_app.window));

    if (g_app.webview) {
        webkit_web_view_evaluate_javascript(
            WEBKIT_WEB_VIEW(g_app.webview),
            "window.__ytmControl && window.__ytmControl.setMiniMode(true);",
            -1, NULL, NULL, NULL, NULL, NULL
        );
    }

    g_app.visible = true;
    goOnWindowVisibility(1);
    goOnMiniVisibility(1);
}

static void exit_mini_mode_and_show_on_main_thread(void) {
    if (!g_app.window) return;

    bool was_mini = g_app.mini_mode;
    g_app.mini_mode = false;

    gtk_window_set_keep_above(GTK_WINDOW(g_app.window), g_app.always_on_top);
    gtk_widget_set_size_request(g_app.window, -1, -1);

    if (was_mini) {
        int w = g_app.saved_w >= 500 ? g_app.saved_w : 1220;
        int h = g_app.saved_h >= 400 ? g_app.saved_h : 800;
        gtk_window_resize(GTK_WINDOW(g_app.window), w, h);
    }

    gtk_widget_show(g_app.webview);
    gtk_widget_show(g_app.header);
    gtk_widget_show(g_app.window);
    apply_header_mode(false);
    gtk_window_deiconify(GTK_WINDOW(g_app.window));
    gtk_window_present(GTK_WINDOW(g_app.window));

    if (g_app.webview) {
        webkit_web_view_evaluate_javascript(
            WEBKIT_WEB_VIEW(g_app.webview),
            "window.__ytmControl && window.__ytmControl.setMiniMode(false);",
            -1, NULL, NULL, NULL, NULL, NULL
        );
    }

    g_app.visible = true;
    goOnWindowVisibility(1);
    goOnMiniVisibility(0);
}

static void update_nav_buttons(void) {
    if (!g_app.webview) return;
    WebKitWebView *wv = WEBKIT_WEB_VIEW(g_app.webview);
    if (g_app.btn_back) {
        gtk_widget_set_sensitive(g_app.btn_back, webkit_web_view_can_go_back(wv));
    }
    if (g_app.btn_forward) {
        gtk_widget_set_sensitive(g_app.btn_forward, webkit_web_view_can_go_forward(wv));
    }
}

static void on_back_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    if (g_app.webview && webkit_web_view_can_go_back(WEBKIT_WEB_VIEW(g_app.webview))) {
        webkit_web_view_go_back(WEBKIT_WEB_VIEW(g_app.webview));
    }
}

static void on_forward_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    if (g_app.webview && webkit_web_view_can_go_forward(WEBKIT_WEB_VIEW(g_app.webview))) {
        webkit_web_view_go_forward(WEBKIT_WEB_VIEW(g_app.webview));
    }
}

static void on_reload_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    if (g_app.webview) {
        webkit_web_view_reload(WEBKIT_WEB_VIEW(g_app.webview));
    }
}

static void on_home_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    if (g_app.webview && g_app.home_url) {
        webkit_web_view_load_uri(WEBKIT_WEB_VIEW(g_app.webview), g_app.home_url);
    }
}

static void on_hide_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    if (g_app.window) {
        gtk_widget_hide(g_app.window);
        g_app.visible = false;
        goOnWindowVisibility(0);
        goOnMiniVisibility(0);
    }
}

static void on_open_mini_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    enter_mini_mode_on_main_thread();
}

static void on_expand_mini_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    exit_mini_mode_and_show_on_main_thread();
}

static void on_mini_prev_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    ytm_eval_js("window.__ytmControl && window.__ytmControl.previous();");
}

static void on_mini_play_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    ytm_eval_js("window.__ytmControl && window.__ytmControl.playPause();");
}

static void on_mini_next_clicked(GtkButton *btn, gpointer data) {
    (void)btn; (void)data;
    ytm_eval_js("window.__ytmControl && window.__ytmControl.next();");
}

static void on_pin_toggled(GtkToggleButton *btn, gpointer data) {
    (void)data;
    bool active = gtk_toggle_button_get_active(btn);
    g_app.always_on_top = active;
    if (g_app.window && !g_app.mini_mode) {
        gtk_window_set_keep_above(GTK_WINDOW(g_app.window), active);
    }
    goOnAlwaysOnTopChanged(active ? 1 : 0);
}

static void set_zoom(double z) {
    if (z < 0.5) z = 0.5;
    if (z > 2.5) z = 2.5;
    g_app.zoom_level = z;
    if (g_app.webview) {
        webkit_web_view_set_zoom_level(WEBKIT_WEB_VIEW(g_app.webview), z);
    }
    goOnZoomChanged(z);
}

static gboolean on_delete_event(GtkWidget *widget, GdkEvent *event, gpointer data) {
    (void)event; (void)data;
    if (!g_app.mini_mode) {
        int w = 0, h = 0;
        gtk_window_get_size(GTK_WINDOW(widget), &w, &h);
        if (w >= 500 && h >= 400) {
            g_app.saved_w = w;
            g_app.saved_h = h;
            goOnWindowResize(w, h);
        }
    }
    if (g_app.close_to_tray && !g_app.force_quit) {
        gtk_widget_hide(widget);
        g_app.visible = false;
        goOnWindowVisibility(0);
        goOnMiniVisibility(0);
        return TRUE; // Keep alive in tray
    }
    gtk_main_quit();
    return FALSE;
}

static gboolean on_key_press(GtkWidget *widget, GdkEventKey *event, gpointer data) {
    (void)widget; (void)data;
    bool ctrl = (event->state & GDK_CONTROL_MASK) != 0;
    bool alt = (event->state & GDK_MOD1_MASK) != 0;

    if (event->keyval == GDK_KEY_F5 || (ctrl && (event->keyval == GDK_KEY_r || event->keyval == GDK_KEY_R))) {
        webkit_web_view_reload(WEBKIT_WEB_VIEW(g_app.webview));
        return TRUE;
    }
    if (alt && event->keyval == GDK_KEY_Left) {
        on_back_clicked(NULL, NULL);
        return TRUE;
    }
    if (alt && event->keyval == GDK_KEY_Right) {
        on_forward_clicked(NULL, NULL);
        return TRUE;
    }
    if (ctrl && (event->keyval == GDK_KEY_plus || event->keyval == GDK_KEY_equal || event->keyval == GDK_KEY_KP_Add)) {
        set_zoom(g_app.zoom_level + 0.1);
        return TRUE;
    }
    if (ctrl && (event->keyval == GDK_KEY_minus || event->keyval == GDK_KEY_KP_Subtract)) {
        set_zoom(g_app.zoom_level - 0.1);
        return TRUE;
    }
    if (ctrl && (event->keyval == GDK_KEY_0 || event->keyval == GDK_KEY_KP_0)) {
        set_zoom(1.0);
        return TRUE;
    }
    if (ctrl && (event->keyval == GDK_KEY_m || event->keyval == GDK_KEY_M)) {
        if (g_app.mini_mode) {
            exit_mini_mode_and_show_on_main_thread();
        } else {
            enter_mini_mode_on_main_thread();
        }
        return TRUE;
    }
    if (ctrl && (event->keyval == GDK_KEY_w || event->keyval == GDK_KEY_W)) {
        if (g_app.close_to_tray) {
            on_hide_clicked(NULL, NULL);
            return TRUE;
        }
    }
    if (ctrl && (event->keyval == GDK_KEY_q || event->keyval == GDK_KEY_Q)) {
        g_app.force_quit = true;
        gtk_main_quit();
        return TRUE;
    }
    // Hardware / headset media keys when the window is focused
    if (event->keyval == GDK_KEY_AudioPlay) {
        ytm_eval_js("window.__ytmControl && window.__ytmControl.playPause();");
        return TRUE;
    }
    if (event->keyval == GDK_KEY_AudioPause) {
        ytm_eval_js("window.__ytmControl && window.__ytmControl.pause();");
        return TRUE;
    }
    if (event->keyval == GDK_KEY_AudioStop) {
        ytm_eval_js("window.__ytmControl && window.__ytmControl.stop();");
        return TRUE;
    }
    if (event->keyval == GDK_KEY_AudioNext) {
        ytm_eval_js("window.__ytmControl && window.__ytmControl.next();");
        return TRUE;
    }
    if (event->keyval == GDK_KEY_AudioPrev) {
        ytm_eval_js("window.__ytmControl && window.__ytmControl.previous();");
        return TRUE;
    }
    return FALSE;
}

static void on_script_message(WebKitUserContentManager *manager, WebKitJavascriptResult *result, gpointer data) {
    (void)manager; (void)data;
    if (!result) return;
    JSCValue *val = webkit_javascript_result_get_js_value(result);
    if (val && jsc_value_is_string(val)) {
        char *str = jsc_value_to_string(val);
        if (str) {
            goOnTrackMessage(str);
            g_free(str);
        }
    }
}

static void on_load_changed(WebKitWebView *wv, WebKitLoadEvent load_event, gpointer data) {
    (void)data;
    update_nav_buttons();
    if (load_event == WEBKIT_LOAD_COMMITTED || load_event == WEBKIT_LOAD_FINISHED) {
        const char *uri = webkit_web_view_get_uri(wv);
        if (uri && strstr(uri, "music.youtube.com") != NULL) {
            goOnURLChanged((char *)uri);
        }
        if (load_event == WEBKIT_LOAD_FINISHED && g_app.mini_mode) {
            webkit_web_view_evaluate_javascript(
                wv,
                "window.__ytmControl && window.__ytmControl.setMiniMode(true);",
                -1, NULL, NULL, NULL, NULL, NULL
            );
        }
    }
}

static bool is_internal_url(const char *uri) {
    if (!uri) return true;
    return strstr(uri, "music.youtube.com") != NULL ||
           strstr(uri, "youtube.com") != NULL ||
           strstr(uri, "youtu.be") != NULL ||
           strstr(uri, "accounts.google.com") != NULL ||
           strstr(uri, "myaccount.google.com") != NULL ||
           strstr(uri, "consent.google.com") != NULL ||
           strstr(uri, "google.com") != NULL ||
           strstr(uri, "gstatic.com") != NULL ||
           strstr(uri, "googleapis.com") != NULL ||
           strstr(uri, "googleusercontent.com") != NULL;
}

static void on_popup_close(WebKitWebView *wv, GtkWidget *popup_win) {
    (void)wv;
    if (popup_win) {
        gtk_widget_destroy(popup_win);
    }
}

static GtkWidget *on_create_webview(WebKitWebView *parent, WebKitNavigationAction *action, gpointer data) {
    (void)data;
    WebKitURIRequest *req = webkit_navigation_action_get_request(action);
    const char *uri = req ? webkit_uri_request_get_uri(req) : NULL;

    if (uri && uri[0] != '\0' && strncmp(uri, "about:", 6) != 0 && !is_internal_url(uri)) {
        gtk_show_uri_on_window(GTK_WINDOW(g_app.window), uri, GDK_CURRENT_TIME, NULL);
        return NULL;
    }

    GtkWidget *popup_win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(popup_win), "YouTube Music — Conta Google");
    gtk_window_set_default_size(GTK_WINDOW(popup_win), 520, 680);
    gtk_window_set_transient_for(GTK_WINDOW(popup_win), GTK_WINDOW(g_app.window));

    GtkWidget *popup_wv = webkit_web_view_new_with_related_view(parent);
    g_signal_connect(popup_wv, "close", G_CALLBACK(on_popup_close), popup_win);

    gtk_container_add(GTK_CONTAINER(popup_win), popup_wv);
    gtk_widget_show_all(popup_win);
    return popup_wv;
}

static gboolean on_permission_request(WebKitWebView *wv, WebKitPermissionRequest *req, gpointer data) {
    (void)wv; (void)data;
    if (WEBKIT_IS_MEDIA_KEY_SYSTEM_PERMISSION_REQUEST(req)) {
        webkit_permission_request_allow(req);
        return TRUE;
    }
    return FALSE;
}

// --- Idle dispatchers (all execute safely on GTK main thread) ---

static gboolean idle_show(gpointer data) {
    (void)data;
    exit_mini_mode_and_show_on_main_thread();
    return G_SOURCE_REMOVE;
}

static gboolean idle_hide(gpointer data) {
    (void)data;
    if (g_app.window) {
        gtk_widget_hide(g_app.window);
        g_app.visible = false;
        goOnWindowVisibility(0);
        goOnMiniVisibility(0);
    }
    return G_SOURCE_REMOVE;
}

static gboolean idle_toggle(gpointer data) {
    (void)data;
    if (!g_app.window) return G_SOURCE_REMOVE;
    if (g_app.visible && gtk_widget_get_visible(g_app.window) && !g_app.mini_mode) {
        return idle_hide(NULL);
    }
    return idle_show(NULL);
}

static gboolean idle_mini_show(gpointer data) {
    (void)data;
    enter_mini_mode_on_main_thread();
    return G_SOURCE_REMOVE;
}

static gboolean idle_mini_hide(gpointer data) {
    (void)data;
    if (g_app.window && g_app.mini_mode) {
        gtk_widget_hide(g_app.window);
        g_app.visible = false;
        goOnWindowVisibility(0);
        goOnMiniVisibility(0);
    }
    return G_SOURCE_REMOVE;
}

static gboolean idle_mini_toggle(gpointer data) {
    (void)data;
    if (g_app.visible && g_app.mini_mode && g_app.window && gtk_widget_get_visible(g_app.window)) {
        return idle_mini_hide(NULL);
    }
    return idle_mini_show(NULL);
}

static gboolean idle_quit(gpointer data) {
    (void)data;
    if (g_app.window && !g_app.mini_mode) {
        int w = 0, h = 0;
        gtk_window_get_size(GTK_WINDOW(g_app.window), &w, &h);
        if (w >= 500 && h >= 400) {
            goOnWindowResize(w, h);
        }
    }
    g_app.force_quit = true;
    gtk_main_quit();
    return G_SOURCE_REMOVE;
}

static gboolean idle_eval_js(gpointer data) {
    char *script = (char *)data;
    if (g_app.webview && script) {
        webkit_web_view_evaluate_javascript(
            WEBKIT_WEB_VIEW(g_app.webview),
            script, -1, NULL, NULL, NULL, NULL, NULL
        );
    }
    g_free(script);
    return G_SOURCE_REMOVE;
}

static gboolean idle_load_url(gpointer data) {
    char *url = (char *)data;
    if (g_app.webview && url) {
        webkit_web_view_load_uri(WEBKIT_WEB_VIEW(g_app.webview), url);
    }
    g_free(url);
    return G_SOURCE_REMOVE;
}

static gboolean idle_reload(gpointer data) {
    (void)data;
    if (g_app.webview) {
        webkit_web_view_reload_bypass_cache(WEBKIT_WEB_VIEW(g_app.webview));
    }
    return G_SOURCE_REMOVE;
}

typedef struct {
    char *title;
    char *subtitle;
} title_update_t;

static gboolean idle_set_title(gpointer data) {
    title_update_t *tu = (title_update_t *)data;
    if (tu) {
        if (g_app.header) {
            gtk_header_bar_set_title(GTK_HEADER_BAR(g_app.header), tu->title ? tu->title : "YouTube Music");
            gtk_header_bar_set_subtitle(GTK_HEADER_BAR(g_app.header), tu->subtitle ? tu->subtitle : "");
        }
        if (g_app.window && tu->title) {
            gtk_window_set_title(GTK_WINDOW(g_app.window), tu->title);
        }
        g_free(tu->title);
        g_free(tu->subtitle);
        g_free(tu);
    }
    return G_SOURCE_REMOVE;
}

static gboolean idle_set_playing(gpointer data) {
    bool playing = GPOINTER_TO_INT(data) != 0;
    if (g_app.mini_btn_play) {
        const char *icon = playing ? "media-playback-pause-symbolic" : "media-playback-start-symbolic";
        gtk_button_set_image(GTK_BUTTON(g_app.mini_btn_play), gtk_image_new_from_icon_name(icon, GTK_ICON_SIZE_BUTTON));
    }
    return G_SOURCE_REMOVE;
}

static gboolean idle_set_close_to_tray(gpointer data) {
    g_app.close_to_tray = GPOINTER_TO_INT(data) != 0;
    return G_SOURCE_REMOVE;
}

static void apply_user_scripts(void) {
    if (!g_app.ucm) return;
    webkit_user_content_manager_remove_all_scripts(g_app.ucm);

    if (g_app.preload_js && g_app.preload_js[0] != '\0') {
        WebKitUserScript *preload_script = webkit_user_script_new(
            g_app.preload_js,
            WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
            WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START,
            NULL,
            NULL
        );
        webkit_user_content_manager_add_script(g_app.ucm, preload_script);
        webkit_user_script_unref(preload_script);
    }

    if (g_app.ad_block && g_app.adblock_js && g_app.adblock_js[0] != '\0') {
        WebKitUserScript *ad_script = webkit_user_script_new(
            g_app.adblock_js,
            WEBKIT_USER_CONTENT_INJECT_ALL_FRAMES,
            WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START,
            NULL,
            NULL
        );
        webkit_user_content_manager_add_script(g_app.ucm, ad_script);
        webkit_user_script_unref(ad_script);
    }

    if (g_app.inject_js && g_app.inject_js[0] != '\0') {
        WebKitUserScript *script = webkit_user_script_new(
            g_app.inject_js,
            WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
            WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_END,
            NULL,
            NULL
        );
        webkit_user_content_manager_add_script(g_app.ucm, script);
        webkit_user_script_unref(script);
    }
}

static gboolean idle_set_always_on_top(gpointer data) {
    bool enabled = GPOINTER_TO_INT(data) != 0;
    g_app.always_on_top = enabled;
    if (g_app.window && !g_app.mini_mode) {
        gtk_window_set_keep_above(GTK_WINDOW(g_app.window), enabled);
    }
    if (g_app.btn_pin) {
        g_signal_handlers_block_by_func(g_app.btn_pin, G_CALLBACK(on_pin_toggled), NULL);
        gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(g_app.btn_pin), enabled);
        g_signal_handlers_unblock_by_func(g_app.btn_pin, G_CALLBACK(on_pin_toggled), NULL);
    }
    return G_SOURCE_REMOVE;
}

static gboolean idle_set_ad_block(gpointer data) {
    g_app.ad_block = GPOINTER_TO_INT(data) != 0;
    apply_user_scripts();
    return G_SOURCE_REMOVE;
}

void ytm_show(void) { g_idle_add(idle_show, NULL); }
void ytm_hide(void) { g_idle_add(idle_hide, NULL); }
void ytm_toggle(void) { g_idle_add(idle_toggle, NULL); }
void ytm_quit(void) { g_idle_add(idle_quit, NULL); }
void ytm_reload(void) { g_idle_add(idle_reload, NULL); }
void ytm_mini_show(void) { g_idle_add(idle_mini_show, NULL); }
void ytm_mini_hide(void) { g_idle_add(idle_mini_hide, NULL); }
void ytm_mini_toggle(void) { g_idle_add(idle_mini_toggle, NULL); }

void ytm_eval_js(const char *script) {
    if (!script) return;
    g_idle_add(idle_eval_js, g_strdup(script));
}

void ytm_load_url(const char *url) {
    if (!url) return;
    g_idle_add(idle_load_url, g_strdup(url));
}

void ytm_set_title(const char *title, const char *subtitle) {
    title_update_t *tu = g_new0(title_update_t, 1);
    tu->title = g_strdup(title ? title : "YouTube Music");
    tu->subtitle = g_strdup(subtitle ? subtitle : "");
    g_idle_add(idle_set_title, tu);
}

void ytm_set_playing(bool playing) {
    g_idle_add(idle_set_playing, GINT_TO_POINTER(playing ? 1 : 0));
}

void ytm_set_close_to_tray(bool enabled) {
    g_idle_add(idle_set_close_to_tray, GINT_TO_POINTER(enabled ? 1 : 0));
}

void ytm_set_always_on_top(bool enabled) {
    g_idle_add(idle_set_always_on_top, GINT_TO_POINTER(enabled ? 1 : 0));
}

void ytm_set_ad_block(bool enabled) {
    g_idle_add(idle_set_ad_block, GINT_TO_POINTER(enabled ? 1 : 0));
}

static GtkWidget *make_icon_button(const char *icon_name, const char *tooltip) {
    GtkWidget *btn = gtk_button_new_from_icon_name(icon_name, GTK_ICON_SIZE_BUTTON);
    gtk_widget_set_tooltip_text(btn, tooltip);
    gtk_button_set_relief(GTK_BUTTON(btn), GTK_RELIEF_NONE);
    return btn;
}

void ytm_run(const ytm_options_t *opts) {
    int argc = 0;
    char **argv = NULL;

    g_set_prgname(opts->app_id ? opts->app_id : "youtube-music-linux");
    g_set_application_name(opts->app_name ? opts->app_name : "YouTube Music");

    gtk_init(&argc, &argv);
    gdk_set_program_class(opts->app_id ? opts->app_id : "youtube-music-linux");

    GtkSettings *gtk_settings = gtk_settings_get_default();
    if (gtk_settings) {
        g_object_set(gtk_settings, "gtk-application-prefer-dark-theme", TRUE, NULL);
    }

    GtkCssProvider *css = gtk_css_provider_new();
    gtk_css_provider_load_from_data(css, DARK_CSS, -1, NULL);
    gtk_style_context_add_provider_for_screen(
        gdk_screen_get_default(),
        GTK_STYLE_PROVIDER(css),
        GTK_STYLE_PROVIDER_PRIORITY_APPLICATION
    );
    g_object_unref(css);

    g_app.home_url = g_strdup(opts->home_url ? opts->home_url : "https://music.youtube.com/");
    g_app.preload_js = g_strdup(opts->preload_js ? opts->preload_js : "");
    g_app.inject_js = g_strdup(opts->inject_js ? opts->inject_js : "");
    g_app.adblock_js = g_strdup(opts->adblock_js ? opts->adblock_js : "");
    g_app.ad_block = opts->ad_block;
    g_app.close_to_tray = opts->close_to_tray;
    g_app.always_on_top = opts->always_on_top;
    g_app.saved_w = opts->width > 0 ? opts->width : 1220;
    g_app.saved_h = opts->height > 0 ? opts->height : 800;
    g_app.zoom_level = opts->zoom_level > 0.1 ? opts->zoom_level : 1.0;

    GtkWidget *win = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    g_app.window = win;
    gtk_style_context_add_class(gtk_widget_get_style_context(win), "ytm-window");
    gtk_window_set_title(GTK_WINDOW(win), opts->app_name ? opts->app_name : "YouTube Music");
    gtk_window_set_default_size(GTK_WINDOW(win), g_app.saved_w, g_app.saved_h);
    gtk_window_set_position(GTK_WINDOW(win), GTK_WIN_POS_CENTER);
    gtk_window_set_keep_above(GTK_WINDOW(win), opts->always_on_top);

    if (opts->icon_rgba && opts->icon_size > 0) {
        gsize buf_len = (gsize)opts->icon_size * (gsize)opts->icon_size * 4;
        guchar *icon_copy = (guchar *)g_memdup2(opts->icon_rgba, buf_len);
        GdkPixbuf *pix = gdk_pixbuf_new_from_data(
            icon_copy,
            GDK_COLORSPACE_RGB,
            TRUE,
            8,
            opts->icon_size,
            opts->icon_size,
            opts->icon_size * 4,
            (GdkPixbufDestroyNotify)g_free,
            NULL
        );
        if (pix) {
            gtk_window_set_icon(GTK_WINDOW(win), pix);
            g_object_unref(pix);
        } else {
            g_free(icon_copy);
        }
    }

    // Native dark CSD HeaderBar (adapts seamlessly between Full and Fluid Mini-Player mode)
    GtkWidget *header = gtk_header_bar_new();
    g_app.header = header;
    gtk_style_context_add_class(gtk_widget_get_style_context(header), "ytm-header");
    gtk_header_bar_set_show_close_button(GTK_HEADER_BAR(header), TRUE);
    gtk_header_bar_set_title(GTK_HEADER_BAR(header), "YouTube Music");
    gtk_header_bar_set_subtitle(GTK_HEADER_BAR(header), "music.youtube.com");

    // Full-mode navigation buttons
    g_app.btn_back = make_icon_button("go-previous-symbolic", "Voltar (Alt+Left)");
    g_app.btn_forward = make_icon_button("go-next-symbolic", "Avançar (Alt+Right)");
    g_app.btn_reload = make_icon_button("view-refresh-symbolic", "Recarregar (Ctrl+R)");
    g_app.btn_home = make_icon_button("go-home-symbolic", "Início do YouTube Music");
    gtk_widget_set_sensitive(g_app.btn_back, FALSE);
    gtk_widget_set_sensitive(g_app.btn_forward, FALSE);

    g_signal_connect(g_app.btn_back, "clicked", G_CALLBACK(on_back_clicked), NULL);
    g_signal_connect(g_app.btn_forward, "clicked", G_CALLBACK(on_forward_clicked), NULL);
    g_signal_connect(g_app.btn_reload, "clicked", G_CALLBACK(on_reload_clicked), NULL);
    g_signal_connect(g_app.btn_home, "clicked", G_CALLBACK(on_home_clicked), NULL);

    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.btn_back);
    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.btn_forward);
    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.btn_reload);
    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.btn_home);

    // Mini-mode playback buttons (left side)
    g_app.mini_btn_prev = make_icon_button("media-skip-backward-symbolic", "Faixa anterior");
    g_app.mini_btn_play = make_icon_button("media-playback-start-symbolic", "Reproduzir / Pausar");
    g_app.mini_btn_next = make_icon_button("media-skip-forward-symbolic", "Próxima faixa");
    g_signal_connect(g_app.mini_btn_prev, "clicked", G_CALLBACK(on_mini_prev_clicked), NULL);
    g_signal_connect(g_app.mini_btn_play, "clicked", G_CALLBACK(on_mini_play_clicked), NULL);
    g_signal_connect(g_app.mini_btn_next, "clicked", G_CALLBACK(on_mini_next_clicked), NULL);

    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.mini_btn_prev);
    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.mini_btn_play);
    gtk_header_bar_pack_start(GTK_HEADER_BAR(header), g_app.mini_btn_next);

    // Right side buttons
    g_app.btn_hide = make_icon_button("go-down-symbolic", "Minimizar para a bandeja (Ctrl+W)");
    g_signal_connect(g_app.btn_hide, "clicked", G_CALLBACK(on_hide_clicked), NULL);

    g_app.btn_mini = make_icon_button("video-display-symbolic", "Modo miniatura flutuante (Ctrl+M)");
    g_signal_connect(g_app.btn_mini, "clicked", G_CALLBACK(on_open_mini_clicked), NULL);

    g_app.mini_btn_expand = make_icon_button("view-fullscreen-symbolic", "Voltar para janela completa (Ctrl+M)");
    g_signal_connect(g_app.mini_btn_expand, "clicked", G_CALLBACK(on_expand_mini_clicked), NULL);

    g_app.btn_pin = gtk_toggle_button_new();
    gtk_button_set_image(GTK_BUTTON(g_app.btn_pin), gtk_image_new_from_icon_name("view-pin-symbolic", GTK_ICON_SIZE_BUTTON));
    gtk_widget_set_tooltip_text(g_app.btn_pin, "Sempre no topo");
    gtk_button_set_relief(GTK_BUTTON(g_app.btn_pin), GTK_RELIEF_NONE);
    gtk_toggle_button_set_active(GTK_TOGGLE_BUTTON(g_app.btn_pin), opts->always_on_top);
    g_signal_connect(g_app.btn_pin, "toggled", G_CALLBACK(on_pin_toggled), NULL);

    gtk_header_bar_pack_end(GTK_HEADER_BAR(header), g_app.btn_hide);
    gtk_header_bar_pack_end(GTK_HEADER_BAR(header), g_app.btn_mini);
    gtk_header_bar_pack_end(GTK_HEADER_BAR(header), g_app.mini_btn_expand);
    gtk_header_bar_pack_end(GTK_HEADER_BAR(header), g_app.btn_pin);

    gtk_window_set_titlebar(GTK_WINDOW(win), header);

    // Persistent WebKit WebsiteDataManager & CookieManager
    WebKitWebsiteDataManager *data_mgr = webkit_website_data_manager_new(
        "base-data-directory", opts->data_dir,
        "base-cache-directory", opts->cache_dir,
        NULL
    );
    // Disable ITP so Google / YouTube Premium cookies across accounts.google.com <-> music.youtube.com
    // are always preserved and recognized automatically.
    webkit_website_data_manager_set_itp_enabled(data_mgr, FALSE);

    WebKitWebContext *ctx = webkit_web_context_new_with_website_data_manager(data_mgr);

    char *cookie_path = g_build_filename(opts->data_dir, "cookies.sqlite", NULL);
    WebKitCookieManager *cookie_mgr = webkit_web_context_get_cookie_manager(ctx);
    webkit_cookie_manager_set_persistent_storage(cookie_mgr, cookie_path, WEBKIT_COOKIE_PERSISTENT_STORAGE_SQLITE);
    webkit_cookie_manager_set_accept_policy(cookie_mgr, WEBKIT_COOKIE_POLICY_ACCEPT_ALWAYS);
    g_free(cookie_path);

    // UserContentManager for Preload/AdBlock (DOCUMENT_START) & JS bridge (DOCUMENT_END)
    WebKitUserContentManager *ucm = webkit_user_content_manager_new();
    g_app.ucm = ucm;
    webkit_user_content_manager_register_script_message_handler(ucm, "ytm");
    g_signal_connect(ucm, "script-message-received::ytm", G_CALLBACK(on_script_message), NULL);
    apply_user_scripts();

    // Explicitly allow autoplay with sound so track-to-track transitions and
    // MPRIS/headset Play commands are never blocked by WebKitGTK's default
    // WEBKIT_AUTOPLAY_ALLOW_WITHOUT_SOUND policy.
    WebKitWebsitePolicies *policies = webkit_website_policies_new_with_policies(
        "autoplay", WEBKIT_AUTOPLAY_ALLOW,
        NULL
    );

    GtkWidget *wv = GTK_WIDGET(g_object_new(
        WEBKIT_TYPE_WEB_VIEW,
        "web-context", ctx,
        "user-content-manager", ucm,
        "website-policies", policies,
        NULL
    ));
    g_object_unref(policies);
    g_app.webview = wv;

    GdkRGBA bg = { 0.012, 0.012, 0.012, 1.0 }; // #030303
    webkit_web_view_set_background_color(WEBKIT_WEB_VIEW(wv), &bg);

    WebKitSettings *settings = webkit_web_view_get_settings(WEBKIT_WEB_VIEW(wv));
    if (opts->user_agent && opts->user_agent[0] != '\0') {
        webkit_settings_set_user_agent(settings, opts->user_agent);
    }
    webkit_settings_set_enable_javascript(settings, TRUE);
    webkit_settings_set_enable_webgl(settings, TRUE);
    webkit_settings_set_enable_smooth_scrolling(settings, TRUE);
    webkit_settings_set_enable_mediasource(settings, TRUE);
    webkit_settings_set_enable_media_stream(settings, TRUE);
    webkit_settings_set_enable_encrypted_media(settings, TRUE);
    webkit_settings_set_enable_media_capabilities(settings, TRUE);
    webkit_settings_set_media_playback_requires_user_gesture(settings, FALSE);
    webkit_settings_set_media_playback_allows_inline(settings, TRUE);
    webkit_settings_set_javascript_can_open_windows_automatically(settings, TRUE);
    webkit_settings_set_enable_back_forward_navigation_gestures(settings, TRUE);

    webkit_web_view_set_zoom_level(WEBKIT_WEB_VIEW(wv), g_app.zoom_level);

    g_signal_connect(wv, "load-changed", G_CALLBACK(on_load_changed), NULL);
    g_signal_connect(wv, "create", G_CALLBACK(on_create_webview), NULL);
    g_signal_connect(wv, "permission-request", G_CALLBACK(on_permission_request), NULL);
    g_signal_connect(win, "delete-event", G_CALLBACK(on_delete_event), NULL);
    g_signal_connect(win, "key-press-event", G_CALLBACK(on_key_press), NULL);

    gtk_container_add(GTK_CONTAINER(win), wv);

    const char *load_url = (opts->start_url && opts->start_url[0] != '\0') ? opts->start_url : g_app.home_url;
    webkit_web_view_load_uri(WEBKIT_WEB_VIEW(wv), load_url);

    if (opts->start_minimized) {
        gtk_widget_realize(win);
        gtk_widget_show(wv);
        apply_header_mode(false);
        g_app.visible = false;
        goOnWindowVisibility(0);
    } else {
        gtk_widget_show_all(win);
        apply_header_mode(false);
        g_app.visible = true;
        goOnWindowVisibility(1);
    }

    gtk_main();

    g_app.window = NULL;
    g_app.header = NULL;
    g_app.webview = NULL;
    g_app.ucm = NULL;
    g_free(g_app.home_url);
    g_free(g_app.preload_js);
    g_free(g_app.inject_js);
    g_free(g_app.adblock_js);
    memset(&g_app, 0, sizeof(g_app));
    g_object_unref(ctx);
    g_object_unref(data_mgr);
    g_object_unref(ucm);
}
