# zerotools

[English](README.md) | **简体中文** | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 终端设置向导：一个交互式全屏 TUI，用于 ZeroWrt 路由器的首次
配置，无需打开 LuCI。在终端运行 `zerowrt`（或 `ZeroWrt`），即可配置
网络、插件与外观——所有配置修改都通过 `uci` 完成。v1.0.0 界面采用
同作者（MinimaxFlora）另一项目 EasySB 的 UI 组件与样式，并支持 LuCI
的全部 43 种界面语言，默认自动跟随 LuCI 的语言设置。

## 功能

主菜单共四项，按设置顺序排列：**网络设置**、**插件市场**、**基本
设置**、**外观**。

### 基本设置

- **语言**——第一项，对齐 LuCI 系统设置的位置。「跟随 LuCI（自动）」
  加全部 43 种 LuCI 语言（以各语言自称名显示），切换立即刷新并持久化；
  默认跟随 `uci luci.main.lang`。
- **加速源选择**、**脚本更新**——见下文。
- **诊断信息**——生成脱敏报告到 `/tmp/zerotools-diagnostics.txt`。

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
- **IPv6 开关**——`wan6` DHCPv6、LAN 前缀分配长度（`ip6assign`）、RA/DHCPv6 服务与 DNS 的 AAAA 过滤，一键联动开启或关闭。
- **网络诊断**——WAN 模式、网关、外网、DNS、HTTPS 与 IPv6 状态，框内输出并给修复建议。
- **软件源配置**——切换 apk 官方源镜像（官方/上交/中科大/清华/阿里，`apk update` 验证、失败自动恢复），或恢复 ZeroWrt 插件源。
- **抓取日志**——脱敏的系统/网络日志保存到 `/tmp/zerotools-logs.txt` 供反馈。
- **ttyd 终端**——开关与端口；**HTTPS 证书**——从 `/tmp/cert.zip` 导入证书+私钥给 LuCI（校验配对、备份原证书）。

所有设置**立即生效**，没有任何回滚计时。正确性靠写前把关：参数、网段、
网口全部校验完整，汇总确认页写清将改成什么、用哪个地址重连；写入中途
失败则撤销未提交的暂存修改，不会写一半。配置改毁了，用**恢复默认网络
配置**把 `network`/`dhcp`/`firewall` 恢复到 OpenWrt 官方默认结构
（LAN 为 ZeroWrt 出厂 `10.0.0.1/24`、默认网口绑定、WAN DHCP、
WAN6 DHCPv6、LAN DHCP/DHCPv6/RA 开启、fw4 默认区域与转发），不重置
整机；没有「恢复上次配置」，因为上次配置也可能是坏的。**网口绑定**是网络设置第一项、独立编辑页（像爱快那样逐口指定）：每
个物理口一行，显示链路状态/速率与 [LAN]/[WAN] 角色，←/→/回车逐口
切换（改动行标 `*`），有明确的保存/取消，保存前校验（至少一个 LAN、
WAN 至多一个、可全 LAN、单口只能 LAN）并汇总确认。网络向导使用已
绑定的 WAN 口，不再询问网口。

### 插件市场

- **AdGuardHome**——DNS 广告过滤。
- **OpenClash**——Clash 代理客户端。
- **Nikki**——Mihomo 代理客户端。
- **PassWall**——多协议代理客户端。
- **PassWall2**——PassWall 第二代。
- **高级卸载**——深度卸载插件与残留。
- **iStore 商店**——软件商店（通用架构）。
- **QuickStart**——首页仪表盘（仅 x86_64；其他架构显示但不可安装）。

所有插件都从本仓库固定的 `package` 发布下载 `.run` 安装包及对应的
`.sha256` 文件，经所选加速源下载；SHA-256 校验通过后才运行安装包。
下载前先检查 overlay 可用空间是否够插件估算占用（约安装包 3 倍），不够则不下载并提示需/可用 MiB。下载显示一条进度条（百分比、大小、速度），安装只显示状态，全程不退出
界面往终端裸打；失败时提取报错行显示，Esc 可取消并终止安装进程。

### 加速源选择（在基本设置里）

选择 GitHub 下载的走法：直连 GitHub，或九个加速源之一——
`gh-proxy.com`、`git.yylx.win`、`gh.acmsz.top`、`gh.jjj.gv.uy`、
`g.blfrp.cn`、`github.chenc.dev`、`g.z321.cc.cd`、`xsadwsd.kdns.fr`、
`777.z321.cc.cd`。列表源自 OpenClash 自带 CDN 清单，并经实测。选择通过
`uci` 持久化到 `/etc/config/zerotools`，应用于插件下载与脚本更新；无论
选哪个源，SHA-256 校验都不变。

### 脚本更新（在基本设置里）

检测本仓库最新的 GitHub 发布，经所选加速源下载对应架构的新版二进制
（`zerotools-x86_64` 或 `zerotools-arm64`），用对应的 `.sha256` 文件校验
（强制校验，校验文件缺失或不匹配即中止更新），旧版保留为
`apk`，并原子替换。

### 外观

四套皮肤——`jade`（默认）、`aurora`、`ember`、`graphite`，图标集
`symbols` 与 `ascii` 两套，在外观菜单里切换。深浅色默认跟随终端，
用底部提示里的 `d` 键切换（外观菜单里没有深浅项，避免重复）。皮肤、
深浅、图标与语言选择会持久化到 `zerotools` UCI 配置。

## 环境要求

- 使用 `apk` 包管理的 ZeroWrt / OpenWrt 25.12
- `ca-bundle`（已声明为包依赖）；Go 二进制，无需 shell 运行时
- Root Shell 权限
- `x86_64` 或 `aarch64`（Go 二进制按架构构建）

## 安装

作为 OpenWrt 软件包安装（推荐）：把本仓库加入构建树，在 `menuconfig`
中选择 **Utilities → zerotools**，或直接编译：

```sh
git clone https://github.com/MinimaxFlora/zerotools.git package/zerotools
make package/zerotools/compile V=s
```

软件包安装 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 软链接。

也可以从最新发布手动安装（`aarch64` 设备改为下载 `zerotools-arm64` 并
安装该文件）：

```sh
curl -fLO https://github.com/MinimaxFlora/zerotools/releases/latest/download/zerotools_1.0.0-r1_x86_64.apk
apk add --allow-untrusted zerotools_1.0.0-r1_x86_64.apk
```

## 使用

```sh
zerowrt            # 交互向导（ZeroWrt 也可以）
zerowrt status     # 固件、LAN、WAN、架构、向导版本
zerowrt version    # 向导版本
zerowrt arch       # 发布架构标签：x64 或 arm64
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
> 应用 LAN、网口或 WAN 修改会中断当前连接并立即生效，没有自动回滚。
> 请先看清汇总确认页，再用它显示的 LAN 地址重连；改错了用
> **一键恢复默认设置（恢复原状）**（LAN `10.0.0.1`）恢复。

## 开发

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerotools-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerotools-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
```

CI 还会检查 `Makefile` 的包版本与代码中的版本一致。架构、各菜单项背后
的 `uci` 修改、网络应用路径与更新流程见 [docs/design.md](docs/design.md)。
欢迎贡献——请先阅读 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 许可证

[MIT](LICENSE) © MinimaxFlora。UI 代码改编自同作者（MinimaxFlora）的 EasySB 项目，作者授权在本项目中按 MIT 许可证使用；两个项目均为维护者本人所有，此为维护者已定的许可证决定。

如果这个项目对你有帮助，欢迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
