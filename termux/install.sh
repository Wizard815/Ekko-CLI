#!/usr/bin/env bash
# Puts ekko-cli into Termux on an Android phone.
#
#   bash install.sh /sdcard/Download/ekko-cli-android-arm64
#   bash install.sh https://your-server/files/ekko-cli-android-arm64
#
# It copies the program to Termux's bin folder, and when the phone's own model
# (llama-server from the phone AI guide, 127.0.0.1:8081) answers and ekko-cli
# has no settings yet, it points ekko-cli at that model. Nothing else on the
# phone is changed. Run it again to update.
set -euo pipefail

say() { printf '%s\n' "$*"; }
die() { printf 'install: %s\n' "$*" >&2; exit 1; }

src="${1:-}"
[ -n "$src" ] || die "give the program's file or https address: bash install.sh /sdcard/Download/ekko-cli-android-arm64"
case "${PREFIX:-}" in
  */com.termux/*) ;;
  *) die "this is not Termux (PREFIX is '${PREFIX:-}'). Open the Termux app and run it there." ;;
esac
arch="$(uname -m)"
if [ "$arch" != "aarch64" ] && [ -z "${STUDIO_CLI_INSTALL_ANY_ARCH:-}" ]; then
  die "this phone is $arch; the build is for 64-bit ARM (aarch64)."
fi

need=""
for tool in git curl; do command -v "$tool" >/dev/null 2>&1 || need="$need $tool"; done
if [ -n "$need" ]; then
  say "Installing$need (ekko-cli's model uses them through bash)…"
  # shellcheck disable=SC2086
  pkg install -y $need
fi

bin="$PREFIX/bin/ekko-cli"
tmp="$(mktemp "$PREFIX/tmp/ekko-cli.XXXXXX")"
trap 'rm -f "$tmp"' EXIT
case "$src" in
  https://*) curl -fL --proto '=https' -o "$tmp" "$src" || die "could not download $src" ;;
  http://*) die "use an https address, or copy the file to the phone and give its path." ;;
  *) [ -f "$src" ] || die "no file $src. If it is in Downloads, run termux-setup-storage once and use /sdcard/Download/…"
     cp "$src" "$tmp" ;;
esac
chmod 755 "$tmp"
ver="$("$tmp" --version 2>/dev/null)" || die "that file does not run on this phone. Is it ekko-cli-android-arm64 (not the linux one)?"
mv "$tmp" "$bin"
trap - EXIT
say "Installed $ver at $bin"
# Where an old name is installed, it becomes a link to this program.
for name in ithaca studio-cli; do
  if [ -e "$PREFIX/bin/$name" ] || [ -L "$PREFIX/bin/$name" ]; then ln -sfn ekko-cli "$PREFIX/bin/$name"; fi
done

home="${STUDIO_CLI_HOME:-$HOME/.ekko-cli}"
# Settings from before a rename are still in the old folder; the program moves them.
if [ -z "${STUDIO_CLI_HOME:-}" ] && [ ! -e "$home" ]; then
  for old in "$HOME/.ithaca" "$HOME/.studio-cli"; do
    if [ -d "$old" ]; then home="$old"; break; fi
  done
fi
if [ ! -f "$home/config.json" ]; then
  if curl -fs -m 3 -o /dev/null http://127.0.0.1:8081/health 2>/dev/null; then
    mkdir -p "$home" && chmod 700 "$home"
    cat > "$home/config.json" <<'JSON'
{
  "provider": "phone",
  "providers": {
    "phone": { "base_url": "http://127.0.0.1:8081/v1", "model": "phone" }
  },
  "context_tokens": 8192,
  "mode": "ask",
  "compact_at": 70
}
JSON
    chmod 600 "$home/config.json"
    say "The phone's own model answers on 127.0.0.1:8081: ekko-cli is set to use it."
    say "If you started llama-server with a bigger context, raise context_tokens in $home/config.json."
  else
    say "No settings yet, and the phone's own model is not running (127.0.0.1:8081)."
    say "Start it (the Studio app: Omi and phone AI, Start phone AI) and run this again,"
    say "or run: ekko-cli setup   to use Argos or Ekko Studio over the network."
  fi
fi
say ""
say "Start it with: ekko-cli        (ekko-cli doctor checks the model first)"
say "To open it from the Studio app, Termux needs allow-external-apps = true in ~/.termux/termux.properties."
