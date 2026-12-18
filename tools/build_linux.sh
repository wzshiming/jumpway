#!/bin/sh

set -e

mkdir -p release
for ARCH in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH=$ARCH go build -o "release/JumpWay_linux_$ARCH" ./cmd/jumpway
done

# An AppImage of each binary above, made by appimagetool with the AppImage runtime of its arch. Both are pinned,
# downloaded once into tmp/appimage and checked against the SHA-256 digests below.
APPIMAGETOOL=1.9.1
RUNTIME=20251108
TOOLS=tmp/appimage

# digest prints the SHA-256 digest of the asset $2 of the release $1.
digest() {
	case $1/$2 in
	1.9.1/appimagetool-x86_64.AppImage) echo ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0 ;;
	1.9.1/appimagetool-aarch64.AppImage) echo f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158 ;;
	20251108/runtime-x86_64) echo 2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d ;;
	20251108/runtime-aarch64) echo 00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444 ;;
	esac
}

# fetch downloads the asset $3 of the release $2 of github.com/AppImage/$1 into $TOOLS, unless it is there already,
# and prints its path.
fetch() {
	file="$TOOLS/$1-$2/$3"
	if ! echo "$(digest "$2" "$3")  $file" | sha256sum -c --status 2>/dev/null; then
		mkdir -p "$(dirname "$file")"
		curl -fsSL -o "$file.part" "https://github.com/AppImage/$1/releases/download/$2/$3"
		if ! echo "$(digest "$2" "$3")  $file.part" | sha256sum -c --status; then
			echo "$1 $2 $3: unexpected SHA-256 digest" >&2
			rm -f "$file.part"
			exit 1
		fi
		chmod +x "$file.part"
		mv "$file.part" "$file"
	fi
	echo "$file"
}

# appimage_arch prints the AppImage name of the arch $1, of Go or of uname -m.
appimage_arch() {
	case $1 in
	amd64 | x86_64) echo x86_64 ;;
	arm64 | aarch64) echo aarch64 ;;
	*)
		echo "no AppImage tools for $1" >&2
		exit 1
		;;
	esac
}

# appimagetool is an AppImage itself: extracted once, it runs without FUSE.
IMAGE=$(fetch appimagetool "$APPIMAGETOOL" "appimagetool-$(appimage_arch "$(uname -m)").AppImage")
TOOL=${IMAGE%.AppImage}
if [ ! -x "$TOOL/AppRun" ]; then
	rm -rf "$TOOL" "$(dirname "$IMAGE")/squashfs-root"
	(cd "$(dirname "$IMAGE")" && "./$(basename "$IMAGE")" --appimage-extract >/dev/null)
	mv "$(dirname "$IMAGE")/squashfs-root" "$TOOL"
fi

BUILD=$(mktemp -d)
trap 'rm -rf "$BUILD"' EXIT
for ARCH in amd64 arm64; do
	APPARCH=$(appimage_arch "$ARCH")
	APPDIR="$BUILD/$ARCH/JumpWay.AppDir"
	mkdir -p "$APPDIR/usr/bin"
	cp "release/JumpWay_linux_$ARCH" "$APPDIR/usr/bin/jumpway"
	ln -s usr/bin/jumpway "$APPDIR/AppRun"
	cp tools/linux/jumpway.desktop "$APPDIR/"
	cp icon/icon_black.png "$APPDIR/jumpway.png"
	# appimagetool takes the arch of the AppImage from ARCH in its environment.
	env ARCH="$APPARCH" "$TOOL/AppRun" --no-appstream --runtime-file "$(fetch type2-runtime "$RUNTIME" "runtime-$APPARCH")" \
		"$APPDIR" "release/JumpWay_linux_$ARCH.AppImage"
done
