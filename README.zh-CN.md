# setup-wizard

[English](README.md) | **简体中文** | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 终端设置向导：一个交互式菜单驱动的 Shell 工具，用于 ZeroWrt
路由器的首次配置，无需打开 LuCI。在终端运行 `zerowrt`（或 `ZeroWrt`），
即可配置基本设置、网络、插件以及向导本身——所有修改都通过 `uci` 完成。

## 功能

### 基本设置

- **重置 Root 密码**——输入两次，输入过程不回显。
- **恢复出厂设置**——两次确认后执行 `firstboot -y` 并重启；LAN 地址恢复
  为 `10.0.0.1`。
- **检测固件更新**——调用 ZeroWrt 的 OTA 工具（`/usr/bin/ota`）：检测、
  下载，然后保留配置刷写。
- **恢复插件源**——重写 ZeroWrt 的 `apk` 软件源（按当前内核版本匹配的
  `kmod.tatalvpai.vip`、`opkg.tatalvpai.vip`、`package.tatalvpai.vip`），
  保留上游软件源行，重复运行结果一致（幂等），并刷新软件包索引。

### 网络设置

- **LAN 设置**——IP 地址、子网掩码和可选网关（主路由模式留空）。地址按
  OpenWrt 25.12 要求的 CIDR 列表形式写入。
- **网口划分**——指定哪个物理网口是 WAN（旁路由填 `none`），其余网口
  加入 `br-lan` 网桥。始终至少保留一个 LAN 网口。
- **WAN 上网方式**——DHCP、PPPoE（显式配置 `@wan` 上的 `wan6`，保证
  拨号链路的 IPv6 正常），或旁路由（网关）模式（LAN 网关 + DNS、关闭
  LAN DHCP、可选防火墙地址伪装 masq）。
- **IPv6 开关**——`wan6` DHCPv6 与 LAN 的 RA/DHCPv6 服务，一键开启或关闭。
- **连通性检测**——网关、外网 IP、DNS 与 HTTPS。
- **网络测速**——存在 `luci-app-netspeedtest` 的 Ookla 测速程序时使用它测速。

网络修改有 **120 秒自动回滚**保护：应用前先备份 `network`、`dhcp`、
`firewall` 三份配置；若未在时限内确认新配置——在向导里确认，或重连后
运行 `zerowrt keep`——将自动恢复旧配置并重启相关服务。因此 SSH 断开
也不会把你永久锁在路由器外面。

### 插件市场

- **OpenBox**——从 [liandu2024/Open-Box](https://github.com/liandu2024/Open-Box)
  下载最新的 `x64`/`arm64` `.apk`，发布提供校验文件时验证 SHA-256，并
  安装依赖 `kmod-tun`（可用时一并安装 `kmod-nft-queue`）。
- **AdGuardHome**——从插件源安装 `luci-app-adguardhome`。
- **高级卸载**——下载并运行本仓库最新发布中的 `luci-app-uninstall.run`
  安装包。

### 脚本更新

检测本仓库最新的 GitHub 发布，下载新版 `zerowrt` 脚本，用发布中的
`zerowrt.sha256` 校验（强制校验，不匹配即中止更新），旧版保留为
`zerowrt.bak`，并原子替换脚本。

## 环境要求

- 使用 `apk` 包管理的 ZeroWrt / OpenWrt 25.12
- `bash`、`curl` 与 `ca-bundle`（已声明为包依赖）
- Root Shell 权限
- OpenBox 入口需要 `x86_64` 或 `aarch64`；向导本身与架构无关
  （`PKGARCH:=all`）

## 安装

作为 OpenWrt 软件包安装（推荐）：把本仓库加入构建树，在 `menuconfig`
中选择 **Utilities → setup-wizard**，或直接编译：

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

软件包安装 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 软链接。

也可以从最新发布手动安装脚本：

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt
install -m 0755 zerowrt /usr/bin/zerowrt
ln -sf zerowrt /usr/bin/ZeroWrt
```

## 使用

```sh
zerowrt            # 交互向导（ZeroWrt 也可以）
zerowrt status     # 固件、LAN、WAN、架构、向导版本
zerowrt version    # 向导版本
zerowrt arch       # 发布架构标签：x64 或 arm64
zerowrt keep       # 保留新网络配置，取消回滚
zerowrt help       # 用法说明
```

在向导中用 `↑`/`↓`（或 `j`/`k`）移动，回车确认，`q` 返回，也可以直接
按数字键选择。没有 TTY 时自动回退为数字输入。设置 `NO_COLOR=1` 可禁用颜色。

> [!WARNING]
> 应用 LAN、网口或 WAN 修改会中断当前连接。请在 120 秒内用新地址重连
> 并确认，否则向导会自动回滚网络配置。

## 开发

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh
bash tests/run.sh
```

架构、各菜单项背后的 `uci` 修改、回滚机制与更新流程见
[docs/design.md](docs/design.md)。欢迎贡献——请先阅读
[CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[MIT](LICENSE) © MinimaxFlora

如果这个项目对你有帮助，欢迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
