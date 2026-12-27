# setup-wizard

[English](README.md) | [简体中文](README.zh-CN.md) | **繁體中文** | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 終端機設定精靈：一個互動式選單驅動的 Shell 工具，用於 ZeroWrt
路由器的首次設定，無需開啟 LuCI。在終端機執行 `zerowrt`（或
`ZeroWrt`），即可設定基本設定、網路、插件以及精靈本身——所有修改都
透過 `uci` 完成。

## 功能

### 基本設定

- **重設 Root 密碼**——輸入兩次，輸入過程不回顯。
- **恢復原廠設定**——兩次確認後執行 `firstboot -y` 並重新啟動；LAN 位址
  恢復為 `10.0.0.1`。
- **檢查韌體更新**——呼叫 ZeroWrt 的 OTA 工具（`/usr/bin/ota`）：檢查、
  下載，然後保留設定刷寫。
- **恢復插件來源**——重寫 ZeroWrt 的 `apk` 軟體來源（依目前核心版本
  對應的 `kmod.tatalvpai.vip`、`opkg.tatalvpai.vip`、
  `package.tatalvpai.vip`），保留上游軟體來源行，重複執行結果一致
  （冪等），並重新整理套件索引。

### 網路設定

- **LAN 設定**——IP 位址、子網路遮罩與可選閘道（主路由器模式留空）。
  位址依 OpenWrt 25.12 要求的 CIDR 清單形式寫入。
- **網路埠劃分**——指定哪個實體網路埠是 WAN（旁路由填 `none`），其餘
  網路埠加入 `br-lan` 橋接器。始終至少保留一個 LAN 網路埠。
- **WAN 上網方式**——DHCP、PPPoE（明確設定 `@wan` 上的 `wan6`，確保
  撥號鏈路的 IPv6 正常），或旁路由（閘道）模式（LAN 閘道 + DNS、關閉
  LAN DHCP、可選防火牆位址偽裝 masq）。
- **IPv6 開關**——`wan6` DHCPv6 與 LAN 的 RA/DHCPv6 服務，一鍵開啟或關閉。
- **連通性檢查**——閘道、外網 IP、DNS 與 HTTPS。
- **網路測速**——存在 `luci-app-netspeedtest` 的 Ookla 測速程式時使用它測速。

網路修改有 **120 秒自動回復**保護：套用前先備份 `network`、`dhcp`、
`firewall` 三份設定；若未在時限內確認新設定——在精靈裡確認，或重新
連線後執行 `zerowrt keep`——將自動恢復舊設定並重新啟動相關服務。因此
SSH 中斷也不會把你永久鎖在路由器外面。

### 插件市集

- **OpenBox**——從 [liandu2024/Open-Box](https://github.com/liandu2024/Open-Box)
  下載最新的 `x64`/`arm64` `.apk`，發布提供校驗檔時驗證 SHA-256，並
  安裝相依套件 `kmod-tun`（可用時一併安裝 `kmod-nft-queue`）。
- **AdGuardHome**——從插件來源安裝 `luci-app-adguardhome`。
- **進階解除安裝**——下載並執行本倉庫最新發布中的
  `luci-app-uninstall.run` 安裝包。

### 腳本更新

檢查本倉庫最新的 GitHub 發布，下載新版 `zerowrt` 腳本，用發布中的
`zerowrt.sha256` 校驗（強制校驗，不相符即中止更新），舊版保留為
`zerowrt.bak`，並以原子方式取代腳本。

## 系統需求

- 使用 `apk` 套件管理的 ZeroWrt / OpenWrt 25.12
- `bash`、`curl` 與 `ca-bundle`（已宣告為套件相依性）
- Root Shell 權限
- OpenBox 入口需要 `x86_64` 或 `aarch64`；精靈本身與架構無關
  （`PKGARCH:=all`）

## 安裝

作為 OpenWrt 套件安裝（推薦）：把本倉庫加入建置樹，在 `menuconfig`
中選擇 **Utilities → setup-wizard**，或直接編譯：

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

套件安裝 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 符號連結。

也可以從最新發布手動安裝腳本：

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt
install -m 0755 zerowrt /usr/bin/zerowrt
ln -sf zerowrt /usr/bin/ZeroWrt
```

## 使用方式

```sh
zerowrt            # 互動精靈（ZeroWrt 也可以）
zerowrt status     # 韌體、LAN、WAN、架構、精靈版本
zerowrt version    # 精靈版本
zerowrt arch       # 發布架構標籤：x64 或 arm64
zerowrt keep       # 保留新網路設定，取消回復
zerowrt help       # 用法說明
```

在精靈中用 `↑`/`↓`（或 `j`/`k`）移動，Enter 確認，`q` 返回，也可以
直接按數字鍵選擇。沒有 TTY 時自動改為數字輸入。設定 `NO_COLOR=1` 可
停用顏色。

> [!WARNING]
> 套用 LAN、網路埠或 WAN 修改會中斷目前連線。請在 120 秒內以新位址
> 重新連線並確認，否則精靈會自動回復網路設定。

## 開發

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh
bash tests/run.sh
```

架構、各選單項目背後的 `uci` 修改、回復機制與更新流程見
[docs/design.md](docs/design.md)。歡迎貢獻——請先閱讀
[CONTRIBUTING.md](CONTRIBUTING.md)。

## 授權條款

[MIT](LICENSE) © MinimaxFlora

如果這個專案對你有幫助，歡迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
