#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
APP_ID="youtube-music-linux"
BIN_DIR="${HOME}/.local/bin"
APPS_DIR="${HOME}/.local/share/applications"
ICON_DIR="${HOME}/.local/share/icons/hicolor/scalable/apps"

echo "==> Verificando dependências de compilação..."
for dep in go gcc pkg-config; do
    if ! command -v "$dep" >/dev/null 2>&1; then
        echo "Erro: '$dep' não encontrado. Instale com:"
        echo "  sudo apt install golang-go gcc pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev"
        exit 1
    fi
done

if ! pkg-config --exists gtk+-3.0 webkit2gtk-4.1; then
    echo "Erro: bibliotecas GTK3 / WebKit2GTK 4.1 não encontradas. Instale com:"
    echo "  sudo apt install libgtk-3-dev libwebkit2gtk-4.1-dev"
    exit 1
fi

echo "==> Compilando ${APP_ID} (Go + GTK3 + WebKit2GTK 4.1)..."
mkdir -p "${PROJECT_DIR}/build"
(cd "${PROJECT_DIR}" && go build -ldflags="-s -w" -o "build/${APP_ID}" ./cmd/youtube-music)

echo "==> Instalando binário em ${BIN_DIR}/${APP_ID}..."
mkdir -p "${BIN_DIR}" "${APPS_DIR}" "${ICON_DIR}"
install -m 755 "${PROJECT_DIR}/build/${APP_ID}" "${BIN_DIR}/${APP_ID}"

echo "==> Instalando ícone em ${ICON_DIR}/${APP_ID}.svg..."
install -m 644 "${PROJECT_DIR}/assets/icons/youtube-music.svg" "${ICON_DIR}/${APP_ID}.svg"

echo "==> Instalando atalho .desktop em ${APPS_DIR}/${APP_ID}.desktop..."
sed "s|^Exec=.*|Exec=${BIN_DIR}/${APP_ID} %U|" \
    "${PROJECT_DIR}/assets/desktop/${APP_ID}.desktop" \
    > "${APPS_DIR}/${APP_ID}.desktop"
chmod 644 "${APPS_DIR}/${APP_ID}.desktop"

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "${APPS_DIR}" 2>/dev/null || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -f -t "${HOME}/.local/share/icons/hicolor" 2>/dev/null || true
fi

echo ""
echo "✔ YouTube Music Linux instalado com sucesso!"
echo "  • Binário:  ${BIN_DIR}/${APP_ID}"
echo "  • Atalho:   ${APPS_DIR}/${APP_ID}.desktop"
echo "  • Ícone:    ${ICON_DIR}/${APP_ID}.svg"
echo ""
echo "Você já pode abrir pelo menu de aplicativos do Ubuntu ('YouTube Music') ou rodar:"
echo "  ${BIN_DIR}/${APP_ID}"
