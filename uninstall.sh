#!/usr/bin/env bash

set -euo pipefail

if [ -t 1 ]; then
  BOLD=$'\033[1m'; RED=$'\033[31m'; GREEN=$'\033[32m'
  YELLOW=$'\033[33m'; BLUE=$'\033[34m'; RESET=$'\033[0m'
else
  BOLD=""; RED=""; GREEN=""; YELLOW=""; BLUE=""; RESET=""
fi

info()    { printf '%s==>%s %s\n' "$BLUE"   "$RESET" "$*"; }
success() { printf '%s ✓%s  %s\n' "$GREEN"  "$RESET" "$*"; }
warn()    { printf '%s !%s  %s\n' "$YELLOW" "$RESET" "$*"; }
err()     { printf '%s ✗%s  %s\n' "$RED"    "$RESET" "$*" >&2; }

YES=false
KEEP_DOWNLOADS=false
KEEP_USER_DATA=false

for arg in "$@"; do
  case "$arg" in
    -y|--yes)      YES=true ;;
    --keep-downloads) KEEP_DOWNLOADS=true ;;
    --keep-user-data) KEEP_USER_DATA=true ;;
  esac
done

ask() {
  local question=$1 default_yes=$2 answer
  if [ "$YES" = true ]; then
    return 0
  fi
  local prompt
  if [ "$default_yes" = true ]; then
    prompt="$question [Y/n] "
  else
    prompt="$question [y/N] "
  fi
  read -r -p "$prompt" answer < /dev/tty || true
  case "${answer,,}" in
    n|no)  return 1 ;;
    "")    [ "$default_yes" = true ] && return 0 || return 1 ;;
    *)     return 0 ;;
  esac
}

BINARY="ytmgo"
BIN_PATH=""

rm_f() {
  [ -e "$1" ] || return 1
  if rm -f "$1" 2>/dev/null; then
    return 0
  fi
  command -v sudo >/dev/null 2>&1 && sudo rm -f "$1"
}

if ask "Remove the ytmgo binary?" true; then
  if command -v "$BINARY" >/dev/null 2>&1; then
    BIN_PATH=$(command -v "$BINARY")
    info "Removing binary: $BIN_PATH"
    rm -f "$BIN_PATH"
    success "Removed binary"
  else
    warn "Binary not found on PATH — checking default locations…"
    for p in "$HOME/.local/bin/$BINARY" "/usr/local/bin/$BINARY"; do
      if [ -f "$p" ]; then
        info "Removing binary: $p"
        rm -f "$p"
        success "Removed binary"
        BIN_PATH="$p"
      fi
    done
    if [ -z "$BIN_PATH" ]; then
      warn "No ytmgo binary found — nothing to remove."
    fi
  fi
else
  warn "Skipping binary removal."
fi

if [ -n "$BIN_PATH" ]; then
  OUR_YTDLP="${BIN_PATH%/*}/yt-dlp"
  if [ -f "$OUR_YTDLP" ] && ask "Remove the yt-dlp installed with ytmgo ($OUR_YTDLP)?" true; then
    if rm_f "$OUR_YTDLP"; then
      success "Removed yt-dlp"
    else
      warn "Could not remove $OUR_YTDLP"
    fi
  fi
fi

if ask "Remove the desktop entry and icon?" true; then
  removed=false
  for d in "${XDG_DATA_HOME:-$HOME/.local/share}" /usr/local/share; do
    for f in "$d/applications/ytmgo.desktop" \
             "$d/icons/hicolor/256x256/apps/ytmgo.png"; do
      if [ -f "$f" ] && rm_f "$f"; then
        info "Removed $f"
        removed=true
      fi
    done
    command -v update-desktop-database >/dev/null 2>&1 &&
      update-desktop-database "$d/applications" >/dev/null 2>&1 || true
  done
  if [ "$removed" = true ]; then
    success "Removed desktop entry"
  else
    warn "No desktop entry found"
  fi
fi

DATA_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/ytmgo"
LEGACY_DIR="$HOME/.config/ytmgo"

if [ "$KEEP_USER_DATA" = true ]; then
  warn "Skipping user data removal (--keep-user-data was passed)."
elif [ -f "$DATA_DIR/ytmgo.db" ] || [ -d "$LEGACY_DIR" ]; then
  if ask "Remove user data — settings, favorites, play history?" false; then
    for f in "$DATA_DIR/ytmgo.db" "$DATA_DIR/ytmgo.db-wal" "$DATA_DIR/ytmgo.db-shm" "$DATA_DIR/ytmgo.log"; do
      [ -e "$f" ] && info "Removing $f" && rm -f "$f"
    done
    if [ -d "$LEGACY_DIR" ]; then
      info "Removing pre-v1 data: $LEGACY_DIR"
      rm -rf "$LEGACY_DIR"
    fi
    success "Removed user data (settings, favorites, play history)"
  else
    warn "Skipping user data removal."
  fi
else
  warn "No user data found."
fi

REMOVE_DOWNLOADS=false

if [ "$KEEP_DOWNLOADS" = true ]; then
  warn "Skipping download removal (--keep-downloads was passed)."
elif [ -d "$HOME/.local/share/ytmgo/downloads" ] || { [ -n "${XDG_DATA_HOME:-}" ] && [ -d "$XDG_DATA_HOME/ytmgo/downloads" ]; }; then
  if ask "Remove downloaded audio files?" false; then
    REMOVE_DOWNLOADS=true
  else
    warn "Skipping download removal."
  fi
else
  warn "No downloads directory found."
fi

if [ "$REMOVE_DOWNLOADS" = true ]; then
  for d in \
    "$HOME/.local/share/ytmgo/downloads" \
    "${XDG_DATA_HOME:+$XDG_DATA_HOME/ytmgo/downloads}"
  do
    [ -n "$d" ] || continue
    if [ -d "$d" ]; then
      info "Removing downloads: $d"
      rm -rf "$d"
      success "Removed downloaded tracks"
    fi
  done
fi

for d in \
  "$HOME/.local/share/ytmgo" \
  "${XDG_DATA_HOME:+$XDG_DATA_HOME/ytmgo}"
do
  [ -n "$d" ] && [ -d "$d" ] && rmdir "$d" 2>/dev/null || true
done

echo ""
success "ytmgo has been uninstalled."

if [ -n "$BIN_PATH" ]; then
  case ":$PATH:" in
    *":${BIN_PATH%/*}:"*) ;;
    *)
      echo ""
      warn "The install directory '${BIN_PATH%/*}' is still on your PATH."
      warn "Remove it from ~/.bashrc / ~/.zshrc if it was only added for ytmgo."
      ;;
  esac
fi

echo ""
info "System dependencies (mpv, ffmpeg, cava) were left untouched."
info "Remove them manually if not needed:"
echo "  apt:   sudo apt remove mpv ffmpeg cava"
echo "  dnf:   sudo dnf remove mpv ffmpeg cava"
