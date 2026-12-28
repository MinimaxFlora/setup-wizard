# setup-wizard

[English](README.md) | **简体中文** | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 终端设置向导：一个交互式全屏 TUI，用于 ZeroWrt 路由器的首次
配置，无需打开 LuCI。在终端运行 `zerowrt`（或 `ZeroWrt`），即可配置
基本设置、网络、插件、下载加速源、向导本身与外观——所有配置修改都通过
`uci` 完成。v2.1.0 起界面采用同作者（MinimaxFlora）另一项目 EasySB 的
UI 组件与样式。

## 功能

主菜单共六项：**基本设置**、**网络设置**、**插件市场**、**加速源
选择**、**脚本更新**、**外观**。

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
  OpenWrt 25.12 要求的 CIDR 列表形式写入。网关必须与 LAN 地址在同一
  网段；拒绝 `/0`、`/32` 前缀；不修改时保留现有前缀。
- **网口划分**——指定哪个物理网口是 WAN（旁路由填 `none`），其余网口
  加入 `br-lan` 网桥。始终至少保留一个 LAN 网口。支持 DSA 命名
  （`lan1`–`lan4`、`wan`、`sfp-lan` 等）与 `eth*`/`en*` 命名，排除
  VLAN、桥与虚拟接口。找不到 `br-lan` 桥设备，或存在 `bridge-vlan`
  拓扑时，向导会明确中止并说明原因，不会猜测。
- **WAN 上网方式**——DHCP、PPPoE（显式配置 `@wan` 上的 `wan6`，保证
  拨号链路的 IPv6 正常），或旁路由（网关）模式。DHCP、PPPoE、旁路由
  互相切换时会清理上一模式的残留设置；PPPoE 密码不会出现在错误信息中；
  `uci` 写入失败时会撤销已暂存的修改。
- **旁路由细节**——LAN 网关 + DNS、无 WAN，并完整关闭本机
  DHCPv4/DHCPv6/RA/NDP 与 `ip6assign`，让主路由成为唯一的地址下发者。
  此时客户端的网关与 DNS 需指向旁路由 IP——在客户端上设置，或由主路由
  DHCP 下发。若改为保留本机 DHCP 服务，它会把本机下发为客户端的网关与
  DNS，此时必须关闭主路由 DHCP，防止两边冲突。
- **IPv6 开关**——`wan6` DHCPv6 与 LAN 的 RA/DHCPv6 服务，一键开启或关闭。
- **连通性检测**——网关、外网 IP、DNS 与 HTTPS。
- **网络测速**——存在 `luci-app-netspeedtest` 的 Ookla 测速程序时使用它测速。

所有设置**立即生效**，普通设置（加速源、外观、IPv6、插件）没有任何计时。
只有会直接断掉当前 ttyd/SSH 连接的三类改动——改 LAN IP、网口绑定、
主/旁路由模式——带一个窄范围安全网，原理与 LuCI 的 apply 回滚相同：
改动立即生效，90 秒内确认保留（在向导里确认，或用新地址重连后运行
`zerowrt keep`），未确认则自动恢复旧的 `network`/`dhcp`/`firewall`
配置，防止改错把无显示器的软路由锁死。确认入口只在确有待确认改动时
出现，没有常驻菜单项。每次网络改动前还会把旧配置存为可恢复的
「上次配置」（**恢复上次配置**一键回到改动前），**恢复默认网络配置**
则把 LAN 恢复为 `10.0.0.1/24`、默认网口绑定、WAN DHCP，不重置整机。
**网口绑定**是独立菜单项：列出全部物理口及当前 LAN/WAN 归属与链路
状态，选 WAN 口其余为 LAN，也可全部作 LAN。

### 插件市场

- **AdGuardHome**——DNS 广告过滤。
- **OpenClash**——Clash 代理客户端。
- **Nikki**——Mihomo 代理客户端。
- **PassWall**——多协议代理客户端。
- **PassWall2**——PassWall 第二代。
- **高级卸载**——深度卸载插件与残留。

所有插件都从本仓库固定的 `package` 发布下载 `.run` 安装包及对应的
`.sha256` 文件，经所选加速源下载；SHA-256 校验通过后才运行安装包。

### 加速源选择

选择 GitHub 下载的走法：直连 GitHub，或九个加速源之一——
`gh-proxy.com`、`git.yylx.win`、`gh.acmsz.top`、`gh.jjj.gv.uy`、
`g.blfrp.cn`、`github.chenc.dev`、`g.z321.cc.cd`、`xsadwsd.kdns.fr`、
`777.z321.cc.cd`。列表源自 OpenClash 自带 CDN 清单，并经实测。选择通过
`uci` 持久化到 `/etc/config/zerowrt`，应用于插件下载与脚本更新；无论
选哪个源，SHA-256 校验都不变。

### 脚本更新

检测本仓库最新的 GitHub 发布，经所选加速源下载对应架构的新版二进制
（`zerowrt-x86_64` 或 `zerowrt-arm64`），用对应的 `.sha256` 文件校验
（强制校验，校验文件缺失或不匹配即中止更新），旧版保留为
`zerowrt.bak`，并原子替换。

### 外观

四套皮肤——`jade`（默认）、`aurora`、`ember`、`graphite`；深浅色跟随
终端；图标集 `symbols` 与 `ascii` 两套。可在外观菜单里切换皮肤、明暗与
图标，也可在启动时用 flags 或环境变量指定（见“使用”）。菜单里按 `d` 可随时切换深浅色；皮肤、深浅、图标选择会持久化到 `zerowrt` UCI 配置。

## 环境要求

- 使用 `apk` 包管理的 ZeroWrt / OpenWrt 25.12
- `ca-bundle`（已声明为包依赖）；Go 二进制，无需 shell 运行时
- Root Shell 权限
- `x86_64` 或 `aarch64`（Go 二进制按架构构建）

## 安装

作为 OpenWrt 软件包安装（推荐）：把本仓库加入构建树，在 `menuconfig`
中选择 **Utilities → setup-wizard**，或直接编译：

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

软件包安装 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 软链接。

也可以从最新发布手动安装（`aarch64` 设备改为下载 `zerowrt-arm64` 并
安装该文件）：

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt-x86_64
install -m 0755 zerowrt-x86_64 /usr/bin/zerowrt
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
按数字键选择。没有 TTY 时不启动全屏界面，自动输出状态文本与子命令提示。

外观也可在启动时指定：

```sh
zerowrt --skin aurora --theme dark --icons ascii
SETUP_WIZARD_SKIN=ember SETUP_WIZARD_THEME=light SETUP_WIZARD_ICONS=symbols zerowrt
NO_COLOR=1 zerowrt   # 禁用颜色
```

`--skin` 取值 `jade`/`aurora`/`ember`/`graphite`，`--theme` 取值
`dark`/`light`（默认跟随终端），`--icons` 取值 `symbols`/`ascii`；
对应环境变量为 `SETUP_WIZARD_SKIN`、`SETUP_WIZARD_THEME`、
`SETUP_WIZARD_ICONS` 与 `NO_COLOR`。布局检查可用
`zerowrt --render --width 100 --height 36`，渲染一帧后退出。

> [!WARNING]
> 应用 LAN、网口或 WAN 修改会中断当前连接。请在 90 秒内用新地址重连
> 并确认，否则向导会自动回滚网络配置。

## 开发

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerowrt-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerowrt-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
shellcheck scripts/*.sh
```

CI 还会检查 `Makefile` 的包版本与代码中的版本一致。架构、各菜单项背后
的 `uci` 修改、回滚机制与更新流程见 [docs/design.md](docs/design.md)。
欢迎贡献——请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[MIT](LICENSE) © MinimaxFlora。UI 代码改编自同作者的 EasySB 项目。

如果这个项目对你有帮助，欢迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
