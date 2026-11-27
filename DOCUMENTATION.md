# Documentação Técnica — YouTube Music para Linux 📘

Este documento descreve em profundidade a arquitetura, o funcionamento interno e as decisões de engenharia do **YouTube Music para Linux**.

---

## 1. Visão Geral da Arquitetura

O aplicativo foi projetado para entregar a experiência completa do **YouTube Music** como um programa nativo do Linux, evitando o alto consumo de memória e disco de soluções baseadas em Electron. Para isso, combina:

- **Go** para toda a lógica de orquestração, persistência de configurações, IPC de instância única, renderização vetorial do ícone e protocolos **D-Bus** (System Tray, MPRIS2 e Notificações);
- **CGO + GTK3 + WebKit2GTK 4.1** para a janela nativa em tema escuro e renderização web acelerada por hardware;
- **Scripts JavaScript embutidos via `go:embed`** (`adblock.js` e `inject.js`) para remoção de anúncios, extração de metadados em tempo real e modo miniatura fluido em 60 FPS.

```mermaid
flowchart TD
    CLI["CLI / Atalho .desktop"] --> Main["cmd/youtube-music/main.go"]
    Main --> Inst["internal/instance<br/>(Unix Socket IPC)"]
    Main --> Cfg["internal/config<br/>(JSON + XDG Autostart)"]
    Main --> WV["internal/webview<br/>(CGO + GTK3 + WebKit2GTK 4.1)"]
    Main --> Tray["internal/tray<br/>(D-Bus StatusNotifierItem + DBusMenu)"]
    Main --> MPRIS["internal/mpris<br/>(D-Bus MPRIS2)"]
    Main --> Notify["internal/notify<br/>(D-Bus Notifications)"]

    WV --> AdBlock["adblock.js (DOCUMENT_START)"]
    WV --> Inject["inject.js (DOCUMENT_END)"]
    Inject -- "webkit.messageHandlers.ytm" --> WV
    WV -- "goOnTrackMessage()" --> Main
    Main --> MPRIS
    Main --> Tray
    Main --> Notify
    Tray -- "g_idle_add()" --> WV
    MPRIS -- "g_idle_add()" --> WV
```

---

## 2. Detalhamento dos Módulos

### 2.1. Janela Nativa e WebKit2GTK (`internal/webview/`)

Arquivos: `webview.go`, `webview.h`, `webview.c`, `inject.js`, `adblock.js`.

- **Identidade nativa no Wayland e X11:**
  - Define `g_set_prgname("youtube-music-linux")`, `g_set_application_name("YouTube Music")` e `gdk_set_program_class("youtube-music-linux")` antes de criar a janela, garantindo que o Dock do Ubuntu/GNOME associe a janela ao arquivo `youtube-music-linux.desktop` (`StartupWMClass=youtube-music-linux`) separadamente do Google Chrome.
- **Tema escuro sem flash branco:**
  - Ativa `gtk-application-prefer-dark-theme = TRUE`, aplica CSS customizado no `GtkHeaderBar` (`#0B0B0B`) e define a cor de fundo do `WebKitWebView` como `#030303` antes do carregamento inicial da página.
- **Persistência de Sessão e Reconhecimento Automático de Conta Premium:**
  - Cria um `WebKitWebsiteDataManager` dedicado (`~/.local/share/youtube-music-linux` e `~/.cache/youtube-music-linux`) com `WebKitCookieManager` em modo SQLite (`cookies.sqlite`) e política `WEBKIT_COOKIE_POLICY_ACCEPT_ALWAYS`.
  - **Desativa ITP** (`webkit_website_data_manager_set_itp_enabled(data_mgr, FALSE)`): no WebKit2GTK moderno, o *Intelligent Tracking Prevention* bloqueia ou particiona cookies entre subdomínios (`accounts.google.com`, `youtube.com` e `music.youtube.com`), o que fazia o YouTube Music não reconhecer o status Premium. Com ITP desativado, a sessão Google é compartilhada corretamente e o status Premium/Free é reconhecido de forma automática.
  - Popups de autenticação Google (`create` signal) abrem em uma janela filha vinculada (`webkit_web_view_new_with_related_view`) preservando `window.opener` e cookies; links externos de terceiros abrem no navegador padrão via `gtk_show_uri_on_window`.
- **Segurança entre Threads (Thread Safety):**
  - O GTK3 exige que todas as operações de interface ocorram na thread principal (`runtime.LockOSThread()` no `init()` do `main.go`).
  - Todas as chamadas vindas de goroutines (D-Bus MPRIS2, System Tray, Unix Socket, timers) são despachadas para o loop principal do GTK via `g_idle_add()` em C (`ytm_show`, `ytm_hide`, `ytm_mini_show`, `ytm_eval_js`, `ytm_set_title`, `ytm_set_playing`, `ytm_quit`).

---

### 2.2. Modo Miniatura Fluido em 60 FPS (Mini-Player)

Em vez de capturar snapshots periódicos do vídeo em um `<canvas>` (o que gera efeito de slideshow e consome CPU), o modo miniatura transforma **a própria janela real do WebKit2GTK**:

1. Ao acionar `ytm_mini_show()` (pela bandeja, pelo botão da barra superior, pelo atalho `Ctrl+M` ou por `--mini`):
   - A geometria da janela completa (`saved_w`, `saved_h`) é preservada em memória sem sobrescrever o `config.json`.
   - A janela é redimensionada para `400×260` (redimensionável pelo usuário) e fixada acima das demais (`gtk_window_set_keep_above(..., TRUE)`).
   - O `GtkHeaderBar` alterna instantaneamente para controles compactos (**Anterior**, **Reproduzir/Pausar**, **Próxima**, **Expandir** e **Minimizar para a bandeja**).
   - O `inject.js` aplica a classe CSS `html.ytm-mini-mode`, ocultando barra de navegação, sidebar e fila, e expandindo o elemento real `ytmusic-player#player` / `<video>` (ou `#song-image` no modo áudio) para ocupar `100vw × 100vh` com `object-fit: contain`.
   - Dispara `window.dispatchEvent(new Event('resize'))` para o player HTML5 do YouTube ajustar o viewport instantaneamente.
2. Ao voltar para a janela completa (`ytm_show()`):
   - Remove `html.ytm-mini-mode`, restaura a barra superior completa e a dimensão original da janela — tudo sem recarregar a página e sem interromper o áudio ou vídeo.

---

### 2.3. Bloqueador de Anúncios em 3 Camadas (`internal/webview/adblock.js`)

Injetado com `WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START` (antes dos scripts do YouTube Music executarem):

1. **Poda de payloads JSON (`JSON.parse` e `window.fetch`):** intercepta respostas de `/youtubei/v1/player` e `/youtubei/v1/next` removendo chaves de anúncio (`adPlacements`, `playerAds`, `adSlots`, `adBreakHeartbeatParams`, `adBreakParams`, `adSafetyReason`) antes de chegarem ao player.
2. **Bloqueio de endpoints de rastreamento/anúncios (`fetch` e `XMLHttpRequest`):** retorna `204 No Content` imediato para domínios/rotas como `doubleclick.net`, `googlesyndication.com`, `googleadservices.com`, `/pagead/` e `/api/stats/ads`.
3. **Ocultação DOM/CSS e guarda de fallback:** oculta banners promocionais (`ytmusic-mealbar-promo-renderer`, `ytmusic-statement-banner-renderer`, `.ytp-ad-module`, `.ytp-ad-overlay-container`) e monitora `.ad-showing` / `.ad-interrupting` no `#movie_player` para silenciar, avançar até o fim e acionar o botão de pular automaticamente caso algum anúncio passe.

---

### 2.4. System Tray em Go Puro (`internal/tray/tray.go`)

Para evitar dependências extras de headers C (`libayatana-appindicator3-dev`), a bandeja foi implementada em **Go puro sobre D-Bus** usando `github.com/godbus/dbus/v5`:

- **`org.kde.StatusNotifierItem`** em `/StatusNotifierItem`:
  - Exporta `IconPixmap` em formato **ARGB32** (48×48 e 24×24) renderizado matematicamente com anti-aliasing 4×4 (`internal/icon/icon.go`), garantindo ícone nítido mesmo antes da instalação no tema de ícones do sistema.
  - Atualiza `ToolTip` dinamicamente com a faixa em reprodução (`▶ Título — Artista`).
  - Registra-se automaticamente no `org.kde.StatusNotifierWatcher` (suportado nativamente pela extensão `ubuntu-appindicators` do GNOME e pelo KDE Plasma).
- **`com.canonical.dbusmenu`** em `/MenuBar`:
  - Exporta `GetLayout`, `GetGroupProperties`, `GetProperty`, `Event`, `EventGroup` e emite `LayoutUpdated` a cada mudança de estado.
  - Embute a miniatura da capa da música atual via propriedade `icon-data` no item de status do menu.

---

### 2.5. Integração MPRIS2 (`internal/mpris/mpris.go`)

Expõe o serviço `org.mpris.MediaPlayer2.youtubemusic` em `/org/mpris/MediaPlayer2`:

- Interfaces `org.mpris.MediaPlayer2` (`Raise`, `Quit`, `Identity`, `DesktopEntry`) e `org.mpris.MediaPlayer2.Player` (`Play`, `Pause`, `PlayPause`, `Stop`, `Next`, `Previous`, `Seek`, `SetPosition`, `Volume`, `PlaybackStatus`, `Metadata`, `Position`).
- Metadados preenchidos com `xesam:title`, `xesam:artist`, `xesam:album`, `mpris:artUrl`, `mpris:length` e `xesam:url`, integrando-se diretamente ao shell do GNOME/KDE e teclas físicas de mídia.

---

### 2.6. Instância Única e IPC (`internal/instance/instance.go`)

- Cria um listener em socket Unix (`~/.cache/youtube-music-linux/instance.sock`).
- Novas execuções tentam conectar ao socket (timeout de 350 ms). Se houver resposta, enviam o comando (`SHOW`, `MINI`, `TOGGLE`, `PLAY_PAUSE`, `NEXT`, `PREV`, `QUIT`) e encerram.
- Caso um socket órfão permaneça após encerramento abrupto, o arquivo antigo é removido automaticamente antes do novo `net.Listen`.

---

### 2.7. Renderização Vetorial do Ícone (`internal/icon/icon.go`)

- Gera o ícone circular vermelho com gradiente, anel interno branco e triângulo de play em Go puro usando **supersampling 4×4 (16 subamostras por pixel)** e un-premultiplication de canal alfa.
- Fornece tanto `RenderRGBA(128)` (para o ícone da janela GTK3 via `gdk_pixbuf_new_from_data`) quanto `RenderARGB32(48)` / `RenderARGB32(24)` (para o `IconPixmap` do System Tray).

---

## 3. Fluxo de Build e Instalação

O script [install.sh](install.sh) executa:
1. Verificação de dependências (`go`, `gcc`, `pkg-config`, `gtk+-3.0`, `webkit2gtk-4.1`);
2. Compilação otimizada (`go build -ldflags="-s -w" -o build/youtube-music-linux ./cmd/youtube-music`);
3. Instalação do binário em `~/.local/bin/youtube-music-linux`;
4. Instalação do ícone SVG em `~/.local/share/icons/hicolor/scalable/apps/youtube-music-linux.svg`;
5. Geração e instalação do atalho `.desktop` em `~/.local/share/applications/youtube-music-linux.desktop` com caminho absoluto no campo `Exec=`;
6. Atualização de caches (`update-desktop-database` e `gtk-update-icon-cache`).
