#!/bin/sh
# Builds a self-contained AppImage for govr.
#
# Usage: scripts/build-appimage.sh <amd64|arm64> [binary] [output]
#
# The AppImage bundles the libraries that are not part of a desktop system
# (OpenAL, GLEW, the OpenVR client and its jsoncpp dependency for amd64). GL and
# X11 stay on the host so the target's graphics driver is used.
#
# Needs mksquashfs (squashfs-tools). The small AppImage runtime is cached under
# ~/.cache/govr-appimage and downloaded from AppImageKit on first use.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

if [ $# -lt 1 ]; then
	echo "usage: $0 <amd64|arm64> [binary] [output]" >&2
	exit 2
fi

arch=$1
case "$arch" in
amd64)
	runtime_arch=x86_64
	default_bin=bin/govr
	libdir=/usr/lib
	libs="libopenal.so.1 libGLEW.so.2.3 libopenvr_api.so libjsoncpp.so.27"
	;;
arm64)
	runtime_arch=aarch64
	default_bin=bin/govr-frame
	libdir=${SYS_ARM64:-$HOME/.local/aarch64-sysroot}/usr/lib
	libs="libopenal.so.1 libGLEW.so.2.3 libopenvr_api.so"
	;;
*)
	echo "unsupported architecture: $arch" >&2
	exit 2
	;;
esac

bin=${2:-$default_bin}
out=${3:-dist/govr-linux-$arch.AppImage}
icon=${APPIMAGE_ICON:-packaging/govr-icon.png}

command -v mksquashfs >/dev/null 2>&1 || {
	echo "mksquashfs not found; install squashfs-tools" >&2
	exit 1
}
[ -x "$bin" ] || {
	echo "missing executable: $bin" >&2
	exit 1
}
[ -f "$icon" ] || {
	echo "missing icon: $icon" >&2
	exit 1
}

runtime_dir=${APPIMAGE_RUNTIME_DIR:-$HOME/.cache/govr-appimage}
runtime=$runtime_dir/runtime-$runtime_arch
if [ ! -f "$runtime" ]; then
	mkdir -p "$runtime_dir"
	echo "downloading AppImage runtime-$runtime_arch" >&2
	curl -L --fail --retry 3 -o "$runtime" \
		"https://github.com/AppImage/AppImageKit/releases/download/continuous/runtime-$runtime_arch"
	chmod 0755 "$runtime"
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/govr-appimage.XXXXXX")
trap 'rm -rf "$tmp"' EXIT INT TERM
appdir=$tmp/AppDir
squashfs=$tmp/govr.squashfs

mkdir -p "$appdir/usr/bin" "$appdir/usr/lib" \
	"$appdir/usr/share/applications" \
	"$appdir/usr/share/icons/hicolor/512x512/apps"

install -m 0755 "$bin" "$appdir/usr/bin/govr"
for lib in $libs; do
	src=$libdir/$lib
	if [ ! -e "$src" ]; then
		echo "missing library: $src" >&2
		exit 1
	fi
	cp -L "$src" "$appdir/usr/lib/$lib"
done

install -m 0644 "$icon" "$appdir/govr.png"
install -m 0644 "$icon" "$appdir/usr/share/icons/hicolor/512x512/apps/govr.png"
cp "$icon" "$appdir/.DirIcon"

cat > "$appdir/govr.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=govr
GenericName=Platforming Game
Comment=Valley platforming game with SteamVR support
Exec=govr
Icon=govr
Terminal=false
Categories=Game;
Keywords=game;vr;platformer;valley;
StartupWMClass=govr
EOF
install -m 0644 "$appdir/govr.desktop" "$appdir/usr/share/applications/govr.desktop"
ln -sf govr.desktop "$appdir/.desktop"

cat > "$appdir/AppRun" <<'EOF'
#!/bin/sh
HERE=$(dirname "$(readlink -f "$0")")
export LD_LIBRARY_PATH="$HERE/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
exec "$HERE/usr/bin/govr" "$@"
EOF
chmod 0755 "$appdir/AppRun"

if command -v desktop-file-validate >/dev/null 2>&1; then
	desktop-file-validate "$appdir/govr.desktop"
fi

# The AppImageKit runtime supports xz/zlib, not zstd; xz keeps this compact.
mksquashfs "$appdir" "$squashfs" -noappend -all-root -comp xz -Xdict-size 100% -quiet
mkdir -p "$(dirname "$out")"
cat "$runtime" "$squashfs" > "$out"
chmod 0755 "$out"

printf 'wrote %s (%s bytes)\n' "$out" "$(stat -c %s "$out")"
sha256sum "$out"
