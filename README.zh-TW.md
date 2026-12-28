# setup-wizard

[English](README.md) | [简体中文](README.zh-CN.md) | **繁體中文** | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 終端機設定精靈：一個互動式全螢幕 TUI，用於 ZeroWrt 路由器的
首次設定，無需開啟 LuCI。在終端機執行 `zerowrt`（或 `ZeroWrt`），即可
設定基本設定、網路、插件、下載加速來源、精靈本身與外觀——所有設定修改
都透過 `uci` 完成。v2.1.0 起介面採用同作者（MinimaxFlora）另一專案
EasySB 的 UI 元件與樣式。

## 功能

主選單共六項：**基本設定**、**網路設定**、**插件市集**、**加速來源
選擇**、**腳本更新**、**外觀**。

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
  位址依 OpenWrt 25.12 要求的 CIDR 清單形式寫入。閘道必須與 LAN 位址在
  同一網段；拒絕 `/0`、`/32` 前綴；不修改時保留現有前綴。
- **網路埠劃分**——指定哪個實體網路埠是 WAN（旁路由填 `none`），其餘
  網路埠加入 `br-lan` 橋接器。始終至少保留一個 LAN 網路埠。支援 DSA
  命名（`lan1`–`lan4`、`wan`、`sfp-lan` 等）與 `eth*`/`en*` 命名，排除
  VLAN、橋與虛擬介面。找不到 `br-lan` 橋裝置，或存在 `bridge-vlan`
  拓撲時，精靈會明確中止並說明原因，不會猜測。
- **WAN 上網方式**——DHCP、PPPoE（明確設定 `@wan` 上的 `wan6`，確保
  撥號鏈路的 IPv6 正常），或旁路由（閘道）模式。DHCP、PPPoE、旁路由
  互相切換時會清理上一模式的殘留設定；PPPoE 密碼不會出現在錯誤訊息中；
  `uci` 寫入失敗時會撤銷已暫存的修改。
- **旁路由細節**——LAN 閘道 + DNS、無 WAN，並完整關閉本機
  DHCPv4/DHCPv6/RA/NDP 與 `ip6assign`，讓主路由器成為唯一的位址下發者。
  此時用戶端的閘道與 DNS 需指向旁路由 IP——在用戶端上設定，或由主
  路由器 DHCP 下發。若改為保留本機 DHCP 服務，它會把本機下發為用戶端的
  閘道與 DNS，此時必須關閉主路由器 DHCP，防止兩邊衝突。
- **IPv6 開關**——`wan6` DHCPv6 與 LAN 的 RA/DHCPv6 服務，一鍵開啟或關閉。
- **連通性檢查**——閘道、外網 IP、DNS 與 HTTPS。
- **網路測速**——存在 `luci-app-netspeedtest` 的 Ookla 測速程式時使用它測速。

網路修改有 **120 秒自動回復**保護：套用前先備份 `network`、`dhcp`、
`firewall` 三份設定（備份權限 `0600`）；若未在時限內確認新設定——在
精靈裡確認，或重新連線後執行 `zerowrt keep`——將自動恢復舊設定並重新
啟動相關服務。回復 watcher 是獨立的 `setsid` 背景程序，精靈結束或 SSH
中斷後仍會生效；多次套用以代次區分，舊的確認不會誤取消新一次回復。因此
SSH 中斷也不會把你永久鎖在路由器外面。

### 插件市集

- **AdGuardHome**——DNS 廣告過濾。
- **OpenClash**——Clash 代理用戶端。
- **Nikki**——Mihomo 代理用戶端。
- **PassWall**——多協定代理用戶端。
- **PassWall2**——PassWall 第二代。
- **進階解除安裝**——深度解除安裝插件與殘留。

所有插件都從本倉庫固定的 `package` 發布下載 `.run` 安裝包及對應的
`.sha256` 檔案，經所選加速來源下載；SHA-256 校驗通過後才執行安裝包。

### 加速來源選擇

選擇 GitHub 下載的走法：直連 GitHub，或九個加速來源之一——
`gh-proxy.com`、`git.yylx.win`、`gh.acmsz.top`、`gh.jjj.gv.uy`、
`g.blfrp.cn`、`github.chenc.dev`、`g.z321.cc.cd`、`xsadwsd.kdns.fr`、
`777.z321.cc.cd`。清單源自 OpenClash 自帶 CDN 清單，並經實測。選擇透過
`uci` 持久化到 `/etc/config/zerowrt`，應用於插件下載與腳本更新；無論
選哪個來源，SHA-256 校驗都不變。

### 腳本更新

檢查本倉庫最新的 GitHub 發布，經所選加速來源下載對應架構的新版二進位
（`zerowrt-x86_64` 或 `zerowrt-arm64`），用對應的 `.sha256` 檔案校驗
（強制校驗，校驗檔缺失或不相符即中止更新），舊版保留為
`zerowrt.bak`，並以原子方式取代。

### 外觀

四套皮膚——`jade`（預設）、`aurora`、`ember`、`graphite`；深淺色跟隨
終端機；圖示集 `symbols` 與 `ascii` 兩套。可在外觀選單裡切換皮膚、明暗
與圖示，也可在啟動時用 flags 或環境變數指定（見「使用方式」）。

## 系統需求

- 使用 `apk` 套件管理的 ZeroWrt / OpenWrt 25.12
- `ca-bundle`（已宣告為套件相依性）；Go 二進位，無需 shell 執行環境
- Root Shell 權限
- `x86_64` 或 `aarch64`（Go 二進位依架構建置）

## 安裝

作為 OpenWrt 套件安裝（推薦）：把本倉庫加入建置樹，在 `menuconfig`
中選擇 **Utilities → setup-wizard**，或直接編譯：

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

套件安裝 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 符號連結。

也可以從最新發布手動安裝（`aarch64` 裝置改為下載 `zerowrt-arm64` 並
安裝該檔案）：

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt-x86_64
install -m 0755 zerowrt-x86_64 /usr/bin/zerowrt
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
直接按數字鍵選擇。沒有 TTY 時不啟動全螢幕介面，自動輸出狀態文字與子
命令提示。

外觀也可在啟動時指定：

```sh
zerowrt --skin aurora --theme dark --icons ascii
SETUP_WIZARD_SKIN=ember SETUP_WIZARD_THEME=light SETUP_WIZARD_ICONS=symbols zerowrt
NO_COLOR=1 zerowrt   # 停用顏色
```

`--skin` 取值 `jade`/`aurora`/`ember`/`graphite`，`--theme` 取值
`dark`/`light`（預設跟隨終端機），`--icons` 取值 `symbols`/`ascii`；
對應環境變數為 `SETUP_WIZARD_SKIN`、`SETUP_WIZARD_THEME`、
`SETUP_WIZARD_ICONS` 與 `NO_COLOR`。版面檢查可用
`zerowrt --render --width 100 --height 36`，渲染一幀後結束。

> [!WARNING]
> 套用 LAN、網路埠或 WAN 修改會中斷目前連線。請在 120 秒內以新位址
> 重新連線並確認，否則精靈會自動回復網路設定。

## 開發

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

CI 還會檢查 `Makefile` 的套件版本與程式碼中的版本一致。架構、各選單
項目背後的 `uci` 修改、回復機制與更新流程見
[docs/design.md](docs/design.md)。歡迎貢獻——請先閱讀
[CONTRIBUTING.md](CONTRIBUTING.md)。

## 授權條款

[MIT](LICENSE) © MinimaxFlora。UI 程式碼改編自同作者的 EasySB 專案。

如果這個專案對你有幫助，歡迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
