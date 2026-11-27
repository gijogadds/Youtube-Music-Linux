#!/usr/bin/env bash
set -euo pipefail

APP_ID="youtube-music-linux"
BIN_PATH="${HOME}/.local/bin/${APP_ID}"
DESKTOP_PATH="${HOME}/.local/share/applications/${APP_ID}.desktop"
AUTOSTART_PATH="${HOME}/.config/autostart/${APP_ID}.desktop"
ICON_PATH="${HOME}/.local/share/icons/hicolor/scalable/apps/${APP_ID}.svg"

# Encerra instância em execução, se houver
if [ -x "${BIN_PATH}" ]; then
    "${BIN_PATH}" --quit 2>/dev/null || true
fi

rm -f "${BIN_PATH}" "${DESKTOP_PATH}" "${AUTOSTART_PATH}" "${ICON_PATH}"

if command -v update-desktop-database >/dev/null 2>&1; then
    update-desktop-database "${HOME}/.local/share/applications" 2>/dev/null || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
    gtk-update-icon-cache -f -t "${HOME}/.local/share/icons/hicolor" 2>/dev/null || true
fi

echo "✔ YouTube Music Linux removido."
echo "Nota: sua sessão/cookies em ~/.local/share/${APP_ID} e config em ~/.config/${APP_ID} foram preservados."
echo "Para remover tudo, execute: rm -rf ~/.config/${APP_ID} ~/.local/share/${APP_ID} ~/.cache/${APP_ID}"
