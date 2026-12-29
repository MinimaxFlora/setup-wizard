#!/bin/sh
# Build .apk/.ipk packages from dist/ binaries. Usage: build-packages.sh VERSION
set -eu
VERSION="${1:?usage: build-packages.sh VERSION}"
RELEASE=1
OUT=dist/packages
mkdir -p "$OUT"

# goarch:openwrt-arch pairs; aarch64_generic covers rockchip targets.
for pair in amd64:x86_64 arm64:aarch64_generic arm64:aarch64_cortex-a53; do
	goarch=${pair%%:*}
	arch=${pair##*:}
	bin="dist/zerotools-x86_64"
	[ "$goarch" = arm64 ] && bin=dist/zerotools-arm64
	root=$(mktemp -d)
	mkdir -p "$root/usr/bin"
	install -m 0755 "$bin" "$root/usr/bin/zerowrt"
	ln -s zerowrt "$root/usr/bin/ZeroWrt"
	ln -s zerowrt "$root/usr/bin/z"

	apk_file="$OUT/zerotools_${VERSION}-r${RELEASE}_${arch}.apk"
	if command -v apk >/dev/null 2>&1; then
		apk mkpkg \
			--info "name:zerotools" \
			--info "version:${VERSION}-r${RELEASE}" \
			--info "arch:${arch}" \
			--info "description:ZeroWrt terminal setup wizard" \
			--info "license:MIT" \
			--info "maintainer:MinimaxFlora <MinimaxFlora@users.noreply.github.com>" \
			--info "url:https://github.com/MinimaxFlora/zerotools" \
			--info "depends:ca-bundle" \
			--files "$root" \
			--output "$apk_file"
	else
		# apk mkpkg needs apk-tools v3; Alpine edge ships it.
		docker run --rm -v "$PWD:/work" -v "$root:/rootfs:ro" -w /work alpine:edge \
			apk mkpkg \
			--info "name:zerotools" \
			--info "version:${VERSION}-r${RELEASE}" \
			--info "arch:${arch}" \
			--info "description:ZeroWrt terminal setup wizard" \
			--info "license:MIT" \
			--info "maintainer:MinimaxFlora <MinimaxFlora@users.noreply.github.com>" \
			--info "url:https://github.com/MinimaxFlora/zerotools" \
			--info "depends:ca-bundle" \
			--files /rootfs \
			--output "$apk_file"
	fi

	ctl=$(mktemp -d)
	cat >"$ctl/control" <<EOF
Package: zerotools
Version: ${VERSION}-r${RELEASE}
Architecture: ${arch}
Maintainer: MinimaxFlora <MinimaxFlora@users.noreply.github.com>
Section: utils
Depends: ca-bundle
Description: ZeroWrt terminal setup wizard
EOF
	ipk_file="$OUT/zerotools_${VERSION}-r${RELEASE}_${arch}.ipk"
	work=$(mktemp -d)
	printf '2.0\n' >"$work/debian-binary"
	tar -czf "$work/control.tar.gz" -C "$ctl" ./control
	tar -czf "$work/data.tar.gz" -C "$root" ./usr
	tar -czf "$ipk_file" -C "$work" ./debian-binary ./control.tar.gz ./data.tar.gz
	rm -rf "$root" "$ctl" "$work"
	echo "built $apk_file $ipk_file"
done
