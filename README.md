# YouTube Music para Linux 🎵

Aplicativo desktop **nativo, independente, ultraleve e rápido** para o **YouTube Music** (`https://music.youtube.com/`) no Linux (Ubuntu, GNOME, KDE e outras distribuições), desenvolvido em **Go + GTK3 + WebKit2GTK 4.1** com **System Tray**, **Modo Miniatura fluido em 60 FPS**, **MPRIS2** e **AdBlock integrado** — sem Electron e sem depender do Google Chrome.

> 📘 **Documentação Técnica Completa:** consulte [**DOCUMENTATION.md**](DOCUMENTATION.md) para detalhes aprofundados de arquitetura, decisões de engenharia, fluxo D-Bus, CGO/GTK3, ponte JavaScript e bloqueio de anúncios.

---

## 📑 Sumário

1. [Por que este aplicativo?](#1-por-que-este-aplicativo)
2. [Principais Recursos](#2-principais-recursos)
3. [Como Funciona](#3-como-funciona)
4. [Como Foi Feito (Resumo Técnico)](#4-como-foi-feito-resumo-técnico)
5. [Guia de Instalação](#5-guia-de-instalação)
6. [Como Usar (Atalhos, Bandeja e CLI)](#6-como-usar-atalhos-bandeja-e-cli)
7. [Configurações Persistentes](#7-configurações-persistentes)
8. [Testes e Desenvolvimento](#8-testes-e-desenvolvimento)
9. [Desinstalação](#9-desinstalação)
10. [Licença](#10-licença)

---

## 1. Por que este aplicativo?

| Característica | Aba no Google Chrome | Apps em Electron | **YouTube Music Linux (Go + WebKit2GTK)** |
| :--- | :---: | :---: | :---: |
| **Tamanho do binário** | Depende do Chrome | ~150–250 MB | **~4.7 MB** |
| **Janela e ícone independentes no Dock** | Não (mistura com abas) | Sim | **Sim (`StartupWMClass`)** |
| **Execução na bandeja (System Tray)** | Não | Parcial | **Nativo (D-Bus puro)** |
| **Modo Miniatura fluido (60 FPS)** | PiP limitado | Raro | **Sim (vídeo real 60 FPS)** |
| **Teclas de mídia & tela de bloqueio (MPRIS2)** | Parcial | Sim | **Sim (D-Bus nativo)** |
| **AdBlock integrado** | Extensão externa | Plugin | **Sim (nativo, 3 camadas)** |
| **Sessão isolada com suporte a Premium** | Compartilhada | Sim | **Sim (ITP desativado)** |

---

## 2. Principais Recursos

- **🚀 Ultraleve e independente (~4.7 MB):** binário nativo em Go utilizando a engine `WebKit2GTK 4.1` já presente no Linux, sem empacotar um Chromium inteiro.
- **🎨 Visual Dark Nativo:** barra superior GTK3 escura (`#0B0B0B`) integrada ao tema `#030303` do YouTube Music, sem flash branco ao iniciar e scrollbars discretas.
- **📥 Execução na Bandeja do Sistema (System Tray):**
  - Fechar a janela minimiza o app para a bandeja, mantendo a música tocando em segundo plano.
  - Menu completo com miniatura da capa da faixa atual, **Modo Miniatura**, **Reproduzir/Pausar**, **Próxima**, **Anterior**, **Bloquear anúncios**, **Sempre no topo**, **Notificar troca de música**, **Manter na bandeja ao fechar**, **Iniciar com o sistema (`autostart`)** e **Sair**.
- **🎬 Modo Miniatura Fluido (Mini-Player em 60 FPS):**
  - Transforma a própria janela do WebKit2GTK em um mini-player flutuante compacto (`400×260`, sempre no topo e redimensionável), exibindo o **vídeo real em 60 FPS** (ou a capa do álbum no modo áudio) sem recarregar nem cortar o som.
  - Barra superior compacta com controles de mídia, botão para voltar à janela completa e botão para minimizar para a bandeja.
- **🎧 Integração Nativa com GNOME / KDE (MPRIS2):**
  - Teclas multimídia do teclado e fones Bluetooth (Play/Pause, Próxima, Anterior) funcionam globalmente.
  - Controle de mídia nativo na barra superior e na tela de bloqueio do Ubuntu/GNOME com título, artista e capa.
- **🛡️ Bloqueador de Anúncios Integrado (AdBlock):**
  - Remove anúncios de áudio/vídeo, overlays e banners promocionais diretamente antes de chegarem ao player, ativado por padrão e alternável pelo menu da bandeja.
- **👑 Reconhecimento Automático de Conta Premium:**
  - Sessão e cookies SQLite persistentes em `~/.local/share/youtube-music-linux` com ITP desativado para preservar cookies entre `accounts.google.com`, `youtube.com` e `music.youtube.com`, reconhecendo automaticamente contas Google Premium ou gratuitas.
- **⚡ Instância Única + Controle via CLI:**
  - Abrir o aplicativo novamente apenas foca a janela já aberta; aceita comandos via terminal ou atalhos globais do sistema.

---

## 3. Como Funciona

1. **Inicialização e Instância Única:** ao abrir `youtube-music-linux`, o processo verifica o socket Unix em `~/.cache/youtube-music-linux/instance.sock`. Se já houver uma instância rodando, envia o comando (`SHOW`, `MINI`, `PLAY_PAUSE`, `NEXT`, `PREV`, `QUIT`) para ela e encerra imediatamente.
2. **Janela GTK3 + WebKit2GTK:** o binário cria uma janela GTK3 em tema escuro com `GtkHeaderBar` customizado e embute o `WebKitWebView` apontando para `https://music.youtube.com/`, com cookies SQLite e dados web persistidos isoladamente.
3. **Ponte JavaScript ↔ Go:** um script embutido (`inject.js`) observa a `MediaSession API` e o elemento `<video>` da página e envia o estado atual (título, artista, álbum, capa, posição, duração e volume) ao Go via `window.webkit.messageHandlers.ytm`.
4. **Sincronização com o Sistema Operacional:** ao receber atualizações de faixa, o Go atualiza simultaneamente:
   - O título/subtítulo da janela GTK3;
   - O serviço **MPRIS2** (`org.mpris.MediaPlayer2.youtubemusic`) no D-Bus;
   - O ícone/tooltip/menu da **bandeja do sistema** (`org.kde.StatusNotifierItem` + `com.canonical.dbusmenu`);
   - As **notificações desktop** (`org.freedesktop.Notifications`).

---

## 4. Como Foi Feito (Resumo Técnico)

O projeto foi arquitetado em **Go** com apenas **uma dependência externa** (`github.com/godbus/dbus/v5`) e bindings diretos em **CGO** para `gtk+-3.0` e `webkit2gtk-4.1`:

```text
Youtube-Music-Linux/
├── cmd/youtube-music/main.go        # Entrypoint, flags CLI e orquestração geral
├── internal/
│   ├── config/config.go             # Preferências JSON (~/.config/youtube-music-linux/) e autostart XDG
│   ├── icon/icon.go                 # Renderizador vetorial anti-aliased (4x4 SSAA) em Go puro (RGBA/ARGB32)
│   ├── instance/instance.go         # Lock de instância única e IPC via Unix domain socket
│   ├── mpris/mpris.go               # Servidor MPRIS2 D-Bus puro (teclas de mídia + GNOME/KDE)
│   ├── notify/notify.go             # Notificações desktop via org.freedesktop.Notifications
│   ├── state/state.go               # Modelo compartilhado de metadados e reprodução
│   ├── tray/tray.go                 # System Tray D-Bus puro (StatusNotifierItem + DBusMenu)
│   └── webview/
│       ├── webview.go               # Wrapper Go/CGO com scripts embutidos (go:embed)
│       ├── webview.h / webview.c    # Janela GTK3 Dark, WebKit2GTK 4.1, Cookies SQLite e Mini-Player 60 FPS
│       ├── adblock.js               # Remoção de anúncios em 3 camadas (DOCUMENT_START)
│       └── inject.js                # Ponte JS <-> Go, controles de mídia e CSS do Mini-Player
├── assets/
│   ├── icons/youtube-music.svg      # Ícone SVG em alta resolução para Dock e menu de aplicativos
│   └── desktop/youtube-music-linux.desktop
├── install.sh                       # Script de compilação e instalação local (sem sudo)
├── uninstall.sh                     # Script de remoção limpa
├── Makefile                         # Atalhos build, run, install, test, clean
├── DOCUMENTATION.md                 # Documentação técnica completa
└── LICENSE                          # Licença MIT
```

Para uma explicação detalhada de cada módulo, diagramas e decisões técnicas, leia [**DOCUMENTATION.md**](DOCUMENTATION.md).

---

## 5. Guia de Instalação

### Passo 1 — Instalar dependências do sistema

#### Ubuntu / Debian / Pop!_OS / Linux Mint
```bash
sudo apt update
sudo apt install -y golang-go gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev
```

#### Fedora
```bash
sudo dnf install -y golang gcc pkg-config gtk3-devel webkit2gtk4.1-devel
```

#### Arch Linux / Manjaro
```bash
sudo pacman -S --needed go gcc pkgconf gtk3 webkit2gtk-4.1
```

> **Nota sobre áudio:** certifique-se de ter os plugins GStreamer padrão instalados (`gstreamer1.0-plugins-good`, `gstreamer1.0-plugins-ugly`, `gstreamer1.0-libav` no Ubuntu/Debian) para decodificação completa de áudio/vídeo no WebKit2GTK.

### Passo 2 — Clonar o repositório e instalar

```bash
git clone https://github.com/gijogadds/Youtube-Music-Linux.git
cd Youtube-Music-Linux
./install.sh
```

O script `install.sh` compila o binário otimizado (`-ldflags="-s -w"`) e instala tudo no espaço do usuário (**sem precisar de `sudo`**):
- **Binário:** `~/.local/bin/youtube-music-linux`
- **Atalho do menu / Dock:** `~/.local/share/applications/youtube-music-linux.desktop`
- **Ícone SVG:** `~/.local/share/icons/hicolor/scalable/apps/youtube-music-linux.svg`

Após instalar, basta procurar por **YouTube Music** no menu de aplicativos do sistema ou executar:
```bash
~/.local/bin/youtube-music-linux
```

---

## 6. Como Usar (Atalhos, Bandeja e CLI)

### Atalhos de teclado na janela
| Atalho | Ação |
| :--- | :--- |
| `Ctrl + M` | Alternar **Modo Miniatura (Mini-player 60 FPS)** / Janela completa |
| `Ctrl + W` | Minimizar para a bandeja do sistema |
| `Ctrl + Q` | Encerrar completamente o aplicativo |
| `Ctrl + R` ou `F5` | Recarregar página |
| `Alt + ←` / `Alt + →` | Voltar / Avançar no histórico |
| `Ctrl + +` / `Ctrl + -` / `Ctrl + 0` | Aumentar / Diminuir / Resetar zoom |

### Comandos CLI (ideais para atalhos globais do GNOME/KDE)
```bash
youtube-music-linux               # Abre o app (ou traz para frente se já estiver aberto)
youtube-music-linux --minimized   # Inicia direto na bandeja do sistema
youtube-music-linux --mini        # Abre/oculta o modo miniatura flutuante (60 FPS)
youtube-music-linux --toggle      # Mostra/oculta a janela completa
youtube-music-linux --play-pause  # Alterna reproduzir/pausar
youtube-music-linux --next        # Avança para a próxima faixa
youtube-music-linux --prev        # Volta para a faixa anterior
youtube-music-linux --quit        # Encerra a instância ativa
youtube-music-linux --version     # Exibe a versão instalada
```

---

## 7. Configurações Persistentes

As preferências são salvas automaticamente em `~/.config/youtube-music-linux/config.json`:

```json
{
  "width": 1220,
  "height": 800,
  "close_to_tray": true,
  "start_minimized": false,
  "track_notifications": true,
  "always_on_top": false,
  "ad_block": true,
  "zoom_level": 1.0,
  "user_agent": "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36",
  "last_url": "https://music.youtube.com/"
}
```

- **Cookies e sessão Google:** `~/.local/share/youtube-music-linux/cookies.sqlite`
- **Cache web e socket de instância única:** `~/.cache/youtube-music-linux/`
- **Autostart (quando ativado na bandeja):** `~/.config/autostart/youtube-music-linux.desktop`

---

## 8. Testes e Desenvolvimento

```bash
# Rodar suíte de testes unitários
make test

# Compilar em build/youtube-music-linux
make build

# Compilar e executar localmente
make run

# Limpar arquivos de build
make clean
```

---

## 9. Desinstalação

```bash
./uninstall.sh
```

O script encerra a instância ativa e remove o binário, o atalho `.desktop`, o ícone e o autostart. Seus cookies e configurações em `~/.local/share/youtube-music-linux` e `~/.config/youtube-music-linux` são preservados por segurança (com instrução exibida no terminal caso deseje removê-los também).

---

## 10. Licença

Distribuído sob a licença **MIT**. Veja o arquivo [LICENSE](LICENSE) para mais detalhes.
