# zerotools

[English](README.md) | [简体中文](README.zh-CN.md) | **繁體中文** | [日本語](README.ja.md) | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 終端機設定精靈：一個互動式全螢幕 TUI，用於 ZeroWrt 路由器的
首次設定，無需開啟 LuCI。在終端機執行 `zerowrt`（或 `ZeroWrt`），即可
設定基本設定、網路、插件、下載加速來源、精靈本身與外觀——所有設定修改
都透過 `uci` 完成。v1.0.0 起介面採用同作者（MinimaxFlora）另一專案
EasySB 的 UI 元件與樣式。

## 功能

主選單共四項，依設定順序排列：**網路設定**、**插件市集**、**基本
設定**、**外觀**。

### 基本設定

- **語言**——第一項，對齊 LuCI 系統設定位置。「跟隨 LuCI（自動）」
  加全部 43 種 LuCI 語言（以各語言自稱名顯示），切換立即重新整理並
  持久化；預設跟隨 `uci luci.main.lang`。
- **加速來源選擇**、**腳本更新**——見下文。
- **診斷資訊**——產生去敏報告到 `/tmp/zerotools-diagnostics.txt`。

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
- **IPv6 開關**——`wan6` DHCPv6、LAN 前綴分配長度（`ip6assign`）、RA/DHCPv6 服務與 DNS 的 AAAA 過濾，一鍵聯動開啟或關閉。
- **網路診斷**——閘道、外網 IP、DNS 與 HTTPS。

所有設定**立即生效**，沒有任何回復計時。正確性靠寫前把關：參數、網段、
網路埠全部校驗完整，彙總確認頁寫清將改成什麼、用哪個位址重連；寫入
中途失敗則撤銷未提交的暫存修改，不會寫一半。設定改壞了，用**回復預設
網路設定**把 `network`/`dhcp`/`firewall` 回復到 OpenWrt 官方預設結構
（LAN 為 ZeroWrt 出廠 `10.0.0.1/24`、預設網路埠綁定、WAN DHCP、
WAN6 DHCPv6、LAN DHCP/DHCPv6/RA 開啟、fw4 預設區域與轉發），不重設
整機；沒有「回復上次設定」，因為上次設定也可能是壞的。**網路埠綁定**是
網路設定第一項、獨立編輯頁（逐埠指定）：每個實體埠一行，顯示鏈路
狀態/速率與 [LAN]/[WAN] 角色，←/→/Enter 逐埠切換（改動行標 `*`），
有明確儲存/取消，儲存前校驗（至少一個 LAN、WAN 至多一個、可全 LAN、
單埠只能 LAN）並彙總確認。網路精靈使用已綁定的 WAN 埠，不再問埠。

### 插件市集

- **AdGuardHome**——DNS 廣告過濾。
- **OpenClash**——Clash 代理用戶端。
- **Nikki**——Mihomo 代理用戶端。
- **PassWall**——多協定代理用戶端。
- **PassWall2**——PassWall 第二代。
- **進階解除安裝**——深度解除安裝插件與殘留。
- **iStore 商店**——軟體商店（通用架構）。
- **QuickStart**——首頁儀表板（僅 x86_64；其他架構顯示但不可安裝）。

所有插件都從本倉庫固定的 `package` 發布下載 `.run` 安裝包及對應的
`.sha256` 檔案，經所選加速來源下載；SHA-256 校驗通過後才執行安裝包。
下載前先檢查 overlay 可用空間是否夠外掛估算佔用（約安裝包 3 倍），不夠則不下載並提示需/可用 MiB。下載顯示一條進度條（百分比、大小、速度），安裝只顯示狀態，不退出介面；
失敗時提取報錯行顯示，Esc 可取消並終止安裝程序。

### 加速來源選擇（在基本設定裡）

選擇 GitHub 下載的走法：直連 GitHub，或九個加速來源之一——
`gh-proxy.com`、`git.yylx.win`、`gh.acmsz.top`、`gh.jjj.gv.uy`、
`g.blfrp.cn`、`github.chenc.dev`、`g.z321.cc.cd`、`xsadwsd.kdns.fr`、
`777.z321.cc.cd`。清單源自 OpenClash 自帶 CDN 清單，並經實測。選擇透過
`uci` 持久化到 `/etc/config/zerotools`，應用於插件下載與腳本更新；無論
選哪個來源，SHA-256 校驗都不變。

### 腳本更新（在基本設定裡）

檢查本倉庫最新的 GitHub 發布，經所選加速來源下載對應架構的新版二進位
（`zerotools-x86_64` 或 `zerotools-arm64`），用對應的 `.sha256` 檔案校驗
（強制校驗，校驗檔缺失或不相符即中止更新），舊版保留為
`apk`，並以原子方式取代。

### 外觀

四套皮膚——`jade`（預設）、`aurora`、`ember`、`graphite`，圖示集
`symbols` 與 `ascii` 兩套，在外觀選單裡切換。深淺色預設跟隨終端機，
用底部提示的 `d` 鍵切換（外觀選單裡沒有深淺項，避免重複）。皮膚、
深淺、圖示與語言選擇會持久化到 `zerotools` UCI 設定。

## 系統需求

- 使用 `apk` 套件管理的 ZeroWrt / OpenWrt 25.12
- `ca-bundle`（已宣告為套件相依性）；Go 二進位，無需 shell 執行環境
- Root Shell 權限
- `x86_64` 或 `aarch64`（Go 二進位依架構建置）

## 安裝

作為 OpenWrt 套件安裝（推薦）：把本倉庫加入建置樹，在 `menuconfig`
中選擇 **Utilities → zerotools**，或直接編譯：

```sh
git clone https://github.com/MinimaxFlora/zerotools.git package/zerotools
make package/zerotools/compile V=s
```

套件安裝 `/usr/bin/zerowrt` 及 `/usr/bin/ZeroWrt` 符號連結。

也可以從最新發布手動安裝（`aarch64` 裝置改為下載 `zerotools-arm64` 並
安裝該檔案）：

```sh
curl -fLO https://github.com/MinimaxFlora/zerotools/releases/latest/download/zerotools_1.0.0-r1_x86_64.apk
apk add --allow-untrusted zerotools_1.0.0-r1_x86_64.apk
```

## 使用方式

```sh
zerowrt            # 互動精靈（ZeroWrt 也可以）
zerowrt status     # 韌體、LAN、WAN、架構、精靈版本
zerowrt version    # 精靈版本
zerowrt arch       # 發布架構標籤：x64 或 arm64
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
> 套用 LAN、網路埠或 WAN 修改會中斷目前連線並立即生效，沒有自動回復。
> 請先看清彙總確認頁，再以它顯示的 LAN 位址重連；改錯了用
> **回復預設網路設定**（LAN `10.0.0.1`）回復。

## 開發

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerotools-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerotools-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
```

CI 還會檢查 `Makefile` 的套件版本與程式碼中的版本一致。架構、各選單
項目背後的 `uci` 修改、網路套用路徑與更新流程見
[docs/design.md](docs/design.md)。歡迎貢獻——請先閱讀
[CONTRIBUTING.md](CONTRIBUTING.md)。

## 授權條款

[MIT](LICENSE) © MinimaxFlora。UI 程式碼改編自同作者（MinimaxFlora）的 EasySB 專案，作者授權在本專案中按 MIT 授權使用；兩個專案均為維護者本人所有，此為維護者已定的授權決定。

如果這個專案對你有幫助，歡迎在 [Ko-fi](https://ko-fi.com/minimaxflora)
上支持一下。
