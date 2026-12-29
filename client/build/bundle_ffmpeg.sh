#!/bin/sh

set -eu

target_goos="${1:-}"
target_goarch="${2:-}"
target_release_dir="${3:-}"

if [ -z "$target_goos" ] || [ -z "$target_goarch" ] || [ -z "$target_release_dir" ]; then
  echo "usage: $0 <goos> <goarch> <target-release-dir>" >&2
  exit 2
fi

version="b6.1.1"
release_url="https://github.com/eugeneware/ffmpeg-static/releases/download/$version"
case "$target_goos/$target_goarch" in
  darwin/amd64)
    asset_platform="darwin-x64"
    binary_sha256="929b375c1182d956c51f7ac25e0b2b0411fb01f6f407aa15c9758efeb4242106"
    license_sha256="2e1d16c72fd74e12063776371da757322f8b77589386532f4fd8634bde7de1af"
    ;;
  darwin/arm64)
    asset_platform="darwin-arm64"
    binary_sha256="8923876afa8db5585022d7860ec7e589af192f441c56793971276d450ed3bbfa"
    license_sha256="cb48bf09a11f5fb576cddb0431c8f5ed0a60157a9ec942adffc13907cbe083f2"
    ;;
  linux/amd64)
    asset_platform="linux-x64"
    binary_sha256="bfe8a8fc511530457b528c48d77b5737527b504a3797a9bc4866aeca69c2dffa"
    license_sha256="8ceb4b9ee5adedde47b31e975c1d90c73ad27b6b165a1dcd80c7c545eb65b903"
    ;;
  linux/arm64)
    asset_platform="linux-arm64"
    binary_sha256="754a678672298bc68156adff58aa7385a592c2b30b1d0ae8750c45c915c4bac0"
    license_sha256="8ceb4b9ee5adedde47b31e975c1d90c73ad27b6b165a1dcd80c7c545eb65b903"
    ;;
  windows/amd64)
    asset_platform="win32-x64"
    binary_sha256="8883a3dffbd0a16cf4ef95206ea05283f78908dbfb118f73c83f4951dcc06d77"
    license_sha256="8ceb4b9ee5adedde47b31e975c1d90c73ad27b6b165a1dcd80c7c545eb65b903"
    ;;
  *)
    echo "unsupported bundled FFmpeg target: $target_goos/$target_goarch" >&2
    exit 1
    ;;
esac

if ! command -v curl >/dev/null 2>&1 || ! command -v gzip >/dev/null 2>&1; then
  echo "curl and gzip are required to fetch bundled FFmpeg" >&2
  exit 1
fi

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "sha256sum or shasum is required to verify bundled FFmpeg" >&2
    exit 1
  fi
}

temporary_dir=$(mktemp -d "${TMPDIR:-/tmp}/deepright-ffmpeg.XXXXXX")
trap 'rm -rf "$temporary_dir"' EXIT HUP INT TERM

curl --fail --location --silent --show-error --retry 3 \
  "$release_url/ffmpeg-$asset_platform.gz" \
  -o "$temporary_dir/ffmpeg.gz"
actual_binary_sha256=$(sha256_file "$temporary_dir/ffmpeg.gz")
if [ "$actual_binary_sha256" != "$binary_sha256" ]; then
  echo "bundled FFmpeg checksum mismatch for $asset_platform" >&2
  exit 1
fi
gzip -dc "$temporary_dir/ffmpeg.gz" > "$temporary_dir/ffmpeg"
if [ ! -s "$temporary_dir/ffmpeg" ]; then
  echo "bundled FFmpeg binary is empty for $asset_platform" >&2
  exit 1
fi

curl --fail --location --silent --show-error --retry 3 \
  "$release_url/$asset_platform.LICENSE" \
  -o "$temporary_dir/LICENSE.txt"
actual_license_sha256=$(sha256_file "$temporary_dir/LICENSE.txt")
if [ "$actual_license_sha256" != "$license_sha256" ]; then
  echo "bundled FFmpeg license checksum mismatch for $asset_platform" >&2
  exit 1
fi

output_dir="$target_release_dir/ffmpeg/$target_goos-$target_goarch"
mkdir -p "$output_dir"
binary_name="ffmpeg"
if [ "$target_goos" = "windows" ]; then
  binary_name="ffmpeg.exe"
fi
install -m 755 "$temporary_dir/ffmpeg" "$output_dir/$binary_name"
cp "$temporary_dir/LICENSE.txt" "$output_dir/LICENSE.txt"
cat > "$output_dir/UPSTREAM.txt" <<EOF
FFmpeg 6.1.1 static binary
Upstream project: https://github.com/eugeneware/ffmpeg-static
Release: https://github.com/eugeneware/ffmpeg-static/releases/tag/$version
Platform asset: ffmpeg-$asset_platform
Source and binary license details are in LICENSE.txt and the upstream release.
EOF

echo "-> bundled FFmpeg $version ($target_goos/$target_goarch)"
