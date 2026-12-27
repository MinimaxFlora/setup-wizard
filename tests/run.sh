#!/bin/bash
# SPDX-License-Identifier: MIT
# shellcheck disable=SC2016
set -u
cd "$(dirname "$0")/.." || exit 1
fail=0
check() {
	if eval "$2"; then echo "ok - $1"; else
		echo "FAIL - $1"
		fail=1
	fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/root/etc/apk/repositories.d" "$tmp/root/etc/config" "$tmp/bin" "$tmp/state"
echo "x86_64" >"$tmp/root/etc/apk/arch"
printf 'kernel=7.4~abc123-r1\n' >"$tmp/root/etc/apk/world"
cat >"$tmp/root/etc/openwrt_release" <<'EOF'
DISTRIB_RELEASE='25.12.7'
DISTRIB_ARCH='x86_64'
EOF
cat >"$tmp/root/etc/apk/repositories.d/distfeeds.list" <<'EOF'
https://mirror.sjtu.edu.cn/openwrt/releases/25.12.7/packages/x86_64/base/packages.adb
https://kmod.tatalvpai.vip/old/packages.adb
EOF
for f in network dhcp firewall; do echo "config x" >"$tmp/root/etc/config/$f"; done

cat >"$tmp/bin/uci" <<'EOF'
#!/bin/bash
echo "uci $*" >>"$ZW_LOG"
case "$*" in
*get\ network.lan.ipaddr*) echo "10.0.0.1/24" ;;
*get\ network.wan.proto*) echo "dhcp" ;;
*get\ network.wan.device*) echo "eth1" ;;
*get\ network.lan.gateway*) ;;
*get\ network.wan6.proto*) echo "dhcpv6" ;;
*show\ network*) printf "network.@device[0].name='br-lan'\n" ;;
*show\ firewall*) printf "firewall.@zone[0].name='lan'\n" ;;
esac
exit 0
EOF
cat >"$tmp/bin/apk" <<'EOF'
#!/bin/bash
echo "apk $*" >>"$ZW_LOG"
[[ "$1" == "--print-arch" ]] && echo "x86_64"
exit 0
EOF
chmod +x "$tmp/bin/uci" "$tmp/bin/apk"
export ZW_LOG="$tmp/log" ZW_ROOT="$tmp/root" ZW_STATE_DIR="$tmp/state"
export ZW_UCI="$tmp/bin/uci" ZW_APK="$tmp/bin/apk" ZW_NO_ROLLBACK=1 NO_COLOR=1
: >"$ZW_LOG"

check "version" 'bash files/zerowrt version | grep -q "1.0.0"'
check "arch maps x86_64 to x64" '[[ "$(bash files/zerowrt arch)" == x64 ]]'
check "status shows lan" 'bash files/zerowrt status | grep -q "10.0.0.1"'
check "keep cancels rollback" 'bash files/zerowrt keep >/dev/null && [[ -f "$tmp/state/keep-network" ]]'

# Menu drive: main -> basic -> restore feeds -> back -> exit (numbered, no tty)
printf '1\n4\n\n0\n5\n' | bash files/zerowrt >/dev/null 2>&1
check "feeds restored idempotent lines" 'grep -c tatalvpai "$tmp/root/etc/apk/repositories.d/distfeeds.list" | grep -qx 3'
check "kmod feed uses kernel version" 'grep -q "kmod.tatalvpai.vip/7.4~abc123-r1" "$tmp/root/etc/apk/repositories.d/distfeeds.list"'
check "upstream feed kept" 'grep -q sjtu "$tmp/root/etc/apk/repositories.d/distfeeds.list"'
printf '1\n4\n\n0\n5\n' | bash files/zerowrt >/dev/null 2>&1
check "feeds restore twice still 3 lines" 'grep -c tatalvpai "$tmp/root/etc/apk/repositories.d/distfeeds.list" | grep -qx 3'

# LAN set: main -> network -> LAN -> ip/mask/gateway -> confirm -> keep -> pause -> back -> exit
: >"$ZW_LOG"
printf '2\n1\n192.168.5.1\n255.255.255.0\n\ny\ny\n\n0\n5\n' | bash files/zerowrt >/dev/null 2>&1
check "lan cidr list form" 'grep -q "add_list network.lan.ipaddr=192.168.5.1/24" "$ZW_LOG"'
check "lan commit" 'grep -q "commit network" "$ZW_LOG"'

# WAN PPPoE: network -> wan mode -> pppoe -> user/pass -> keep -> pause -> back -> exit
: >"$ZW_LOG"
printf '2\n3\n2\nuser1\npass1\ny\n\n0\n5\n' | bash files/zerowrt >/dev/null 2>&1
check "pppoe proto" 'grep -q "set network.wan.proto=pppoe" "$ZW_LOG"'
check "pppoe wan6 explicit" 'grep -q "set network.wan6.device=@wan" "$ZW_LOG"'

# Invalid IP rejected
: >"$ZW_LOG"
printf '2\n1\n999.1.1.1\n\n0\n5\n' | bash files/zerowrt >/dev/null 2>&1
check "invalid ip no uci write" '! grep -q "add_list network.lan" "$ZW_LOG"'

check "shellcheck" 'shellcheck -s bash files/zerowrt tests/run.sh'
check "shfmt" 'shfmt -d -i 0 files/zerowrt >/dev/null'
check "makefile installs both names" 'grep -q "usr/bin/ZeroWrt" Makefile && grep -q "usr/bin/zerowrt" Makefile'

exit "$fail"
