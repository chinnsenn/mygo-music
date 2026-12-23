#!/usr/bin/env bash
# Clears what the app keeps about the listener, so it opens as on first use:
# its settings, where playback was left, its window, its local library and its
# plugins' data. Cached songs stay unless --songs is given. This also prevents
# Versebay from importing MyGo Music data for the selected edition.
#
#   scripts/reset.sh              the development build (mygo dev)
#   scripts/reset.sh --release    the installed build (mygo build)
#   scripts/reset.sh --songs      also clears the cached songs
#
# The app saves its settings and session as it quits, so a running one is
# quit first.
set -euo pipefail

name="Versebay"
id="com.chinnsenn.versebay"
release=0 songs=0
for arg in "$@"; do
	case "$arg" in
	--release) release=1 ;;
	--songs) songs=1 ;;
	-h | --help)
		sed -n '2,12p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*)
		echo "unknown option: $arg" >&2
		exit 2
		;;
	esac
done
if [[ $release == 0 ]]; then
	name+=" Dev"
	id+=".dev"
fi

if [[ $(uname) != Darwin ]]; then
	echo "only macOS for now" >&2
	exit 1
fi
data="$HOME/Library/Application Support/$name"
cache="$HOME/Library/Caches/$name"
marker="$data/.legacy-imported"

if [[ -L $data || -L $marker || ( -e $marker && ! -f $marker ) || ( $songs == 1 && -L $cache ) ]]; then
	echo "refusing to reset redirected or invalid Versebay paths" >&2
	exit 1
fi

app_path="/$name[.]app/Contents/MacOS/$name( |$)"
if pgrep -f "$app_path" >/dev/null; then
	echo "quitting $name…"
	osascript -e "tell application id \"$id\" to quit" >/dev/null 2>&1 || true
	for _ in $(seq 50); do
		pgrep -f "$app_path" >/dev/null || break
		sleep 0.1
	done
	if pgrep -f "$app_path" >/dev/null; then
		echo "$name is still running: quit it and try again" >&2
		exit 1
	fi
fi

# Record the deliberate reset before touching any data, even before first launch.
mkdir -p "$data"
if [[ ! -f $marker ]]; then
	(umask 077; set -o noclobber; : > "$marker")
fi

shopt -s dotglob nullglob
for f in "$data"/*; do
	[[ $f == "$marker" ]] && continue
	rm -rf -- "$f"
	echo "removed ${f/#$HOME/~}"
done

if [[ $songs == 1 ]]; then
	rm -rf -- "$cache/songs"
fi
echo "$name will open as on first use"
