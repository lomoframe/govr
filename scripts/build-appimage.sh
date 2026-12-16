#!/bin/sh
# Builds a self-contained AppImage for govr.
#
# Usage: scripts/build-appimage.sh <amd64|arm64> [binary] [output]
#
# arm64 (Steam Frame headset): the AppImage carries the one library a SteamOS
# host does not ship next to the program (OpenAL, copied off the device into
# ~/.local/frame-libs). GLEW, GL, X11, libstdc++ and glibc stay on the host so
# its own graphics driver and C++ runtime are used. The OpenVR client is NOT
# bundled: it must match the running SteamVR, and the binary carries RUNPATH
# $ORIGIN:/opt/steamvr/bin/linuxarm64, where the headset's SteamVR keeps it.
#
# amd64 (desktops): additionally bundles the OpenVR client under
# usr/lib/openvr as a fallback for machines without SteamVR -- AppRun only
# selects it when the host has no system copy, because a mismatched client can
# start but report no headset.
#
# Needs mksquashfs (squashfs-tools). The runtime is cached under
# ~/.cache/govr-appimage and downloaded from AppImage/type2-runtime on first
# use. That runtime is statically linked (squashfuse and FUSE included), so
# the host needs no libfuse at all: SteamOS only ships FUSE 3, and the old
# AppImageKit runtime died on the missing libfuse.so.2.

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
	extra_libdir=
	frame_libdir=
	glibc_ceiling=
	libs="libopenal.so.1 libGLEW.so.2.3 libjsoncpp.so.27 libstdc++.so.6 libgcc_s.so.1"
	bundle_openvr=true
	;;
arm64)
	runtime_arch=aarch64
	default_bin=bin/govr-frame
	libdir=${SYS_ARM64:-$HOME/.local/aarch64-sysroot}/usr/lib
	extra_libdir=$(dirname "$(readlink -f "$(aarch64-linux-gnu-g++ -print-file-name=libstdc++.so.6)")")
	# The headset ships libGLEW.so.2.3 and the game links that SONAME, so GLEW
	# stays on the host. libstdc++/libgcc_s are left to the host too: SteamOS
	# carries them and the toolchain's copies are built against a newer glibc
	# than the device has. FRAME_LIBDIR holds libraries copied off the headset
	# itself, so their glibc requirements always match it (the sysroot's
	# libopenal needs GLIBC_2.43).
	libs="libopenal.so.1"
	glibc_ceiling=2.39
	frame_libdir=${FRAME_LIBDIR:-$HOME/.local/frame-libs}
	bundle_openvr=false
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
runtime=$runtime_dir/type2-runtime-$runtime_arch
if [ ! -f "$runtime" ]; then
	mkdir -p "$runtime_dir"
	echo "downloading type2-runtime-$runtime_arch" >&2
	curl -L --fail --retry 3 -o "$runtime" \
		"https://github.com/AppImage/type2-runtime/releases/download/continuous/runtime-$runtime_arch"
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
	src=
	for dir in "$frame_libdir" "$libdir" "$extra_libdir"; do
		if [ -n "$dir" ] && [ -e "$dir/$lib" ]; then
			src=$dir/$lib
			break
		fi
	done
	if [ -z "$src" ]; then
		echo "missing library: $lib (looked in $frame_libdir $libdir $extra_libdir)" >&2
		exit 1
	fi
	cp -L "$src" "$appdir/usr/lib/$lib"
	if [ -n "$glibc_ceiling" ]; then
		newer=$(aarch64-linux-gnu-objdump -T "$appdir/usr/lib/$lib" 2>/dev/null |
			grep -o 'GLIBC_2\.[0-9]*' | sort -Vu | tail -1)
		if [ -n "$newer" ] && [ "$newer" != "GLIBC_$glibc_ceiling" ] &&
			[ "$(printf '%s\n%s\n' "GLIBC_$glibc_ceiling" "$newer" | sort -V | tail -1)" != "GLIBC_$glibc_ceiling" ]; then
			echo "$lib needs $newer but the headset has glibc $glibc_ceiling; copy it off the device into $frame_libdir" >&2
			exit 1
		fi
	fi
done

if [ "$bundle_openvr" = true ]; then
	mkdir -p "$appdir/usr/lib/openvr"
	openvr=
	for dir in "$libdir" "$extra_libdir"; do
		if [ -n "$dir" ] && [ -e "$dir/libopenvr_api.so" ]; then
			openvr=$dir/libopenvr_api.so
			break
		fi
	done
	if [ -z "$openvr" ]; then
		echo "missing library: libopenvr_api.so (looked in $libdir $extra_libdir)" >&2
		exit 1
	fi
	cp -L "$openvr" "$appdir/usr/lib/openvr/libopenvr_api.so"
fi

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

if [ "$bundle_openvr" = true ]; then
	cat > "$appdir/AppRun" <<'EOF'
#!/bin/sh
HERE=$(dirname "$(readlink -f "$0")")
export LD_LIBRARY_PATH="$HERE/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
# Prefer SteamVR's own client library when the host has it; the bundled copy is
# only a fallback for machines without SteamVR. A mismatched client can start
# but report no headset.
have_openvr=false
if command -v ldconfig >/dev/null 2>&1 && ldconfig -p 2>/dev/null | grep -q 'libopenvr_api\.so'; then
	have_openvr=true
fi
for dir in /usr/lib /usr/lib64 /lib /lib64; do
	if [ -e "$dir/libopenvr_api.so" ]; then
		have_openvr=true
	fi
done
if [ "$have_openvr" = false ]; then
	export LD_LIBRARY_PATH="$HERE/usr/lib/openvr:$LD_LIBRARY_PATH"
fi
exec "$HERE/usr/bin/govr" "$@"
EOF
else
	cat > "$appdir/AppRun" <<'EOF'
#!/bin/sh
# Bundled libraries first; GL, X11 and glibc still come from the host. The
# OpenVR client is found through the binary's RUNPATH ($ORIGIN plus the
# headset's SteamVR bin directory), so it always matches the running SteamVR.
HERE=$(dirname "$(readlink -f "$0")")
export LD_LIBRARY_PATH="$HERE/usr/lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
exec "$HERE/usr/bin/govr" "$@"
EOF
fi
chmod 0755 "$appdir/AppRun"

if command -v desktop-file-validate >/dev/null 2>&1; then
	desktop-file-validate "$appdir/govr.desktop"
fi

mkdir -p "$(dirname "$out")"
rm -f "$out"
# Pin every timestamp so the same inputs produce the same bytes.
: "${SOURCE_DATE_EPOCH:=0}"
export SOURCE_DATE_EPOCH
mksquashfs "$appdir" "$squashfs" -root-owned -noappend -quiet -no-progress
cat "$runtime" "$squashfs" > "$out"
chmod 0755 "$out"

printf 'wrote %s (%s bytes)\n' "$out" "$(stat -c %s "$out")"
sha256sum "$out"