# zerotools

[English](README.md) | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | **日本語** | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt ターミナル設定ウィザード：ZeroWrt ルーターの初回設定を行う、
対話型のフルスクリーン TUI です。LuCI を開く必要はありません。ターミナルで
`zerowrt`（または `ZeroWrt`）を実行すると、基本設定、ネットワーク、
プラグイン、ダウンロード加速ソース、ウィザード自体の更新、そして外観まで、
すべての設定変更を `uci` 経由で行えます。v1.0.0 から、UI は同じ作者
（MinimaxFlora）の別プロジェクト EasySB の UI コンポーネントとスタイルを
使っています。

## 機能

メインメニューは設定順に 4 項目です：**ネットワーク設定**、
**プラグインマーケット**、**基本設定**、**外観**。

### 基本設定

- **言語**——LuCI のシステムメニューと同じく先頭。「LuCI に従う
  （自動）」と LuCI の全 43 言語（自称名表示）。切り替えは即時反映
  され保存されます。既定では `uci luci.main.lang` に従います。
- **加速ソース選択**、**スクリプト更新**——後述。
- **診断情報**——マスク済みレポートを `/tmp/zerotools-diagnostics.txt` に生成。

- **root パスワードのリセット** — 2 回入力し、入力内容は表示されません。
- **工場出荷時リセット** — 2 回確認したうえで `firstboot -y` を実行して
  再起動します。LAN アドレスは `10.0.0.1` に戻ります。
- **ファームウェア更新の確認** — ZeroWrt の OTA ツール（`/usr/bin/ota`）に
  委譲します。確認、ダウンロード、そして設定を保持したまま書き込みます。
- **プラグインリポジトリの復元** — ZeroWrt の `apk` リポジトリ
  （実行中のカーネルバージョンに対応する `kmod.tatalvpai.vip`、
  `opkg.tatalvpai.vip`、`package.tatalvpai.vip`）を書き直します。上流の
  リポジトリ行は保持され、何度実行しても結果は同じ（冪等）で、パッケージ
  インデックスも更新されます。

### ネットワーク設定

- **LAN** — IP アドレス、ネットマスク、任意のゲートウェイ（メインルーター
  モードでは空欄）。アドレスは OpenWrt 25.12 が要求する CIDR リスト形式で
  書き込まれます。ゲートウェイは LAN アドレスと同じサブネットでなければ
  ならず、`/0` と `/32` のプレフィックスは拒否されます。変更しない場合は
  既存のプレフィックスが保持されます。
- **ポート割り当て** — どの物理ポートを WAN にするか（サイドルーターの
  場合は `none`）を選び、残りは `br-lan` ブリッジに参加します。LAN ポートは
  常に最低 1 つ残ります。DSA 命名（`lan1`–`lan4`、`wan`、`sfp-lan` など）と
  `eth*`/`en*` 命名に対応し、VLAN、ブリッジ、その他の仮想インターフェースは
  除外されます。`br-lan` ブリッジデバイスが見つからない場合や
  `bridge-vlan` トポロジが存在する場合は、推測せず、理由を示して中止します。
- **WAN モード** — DHCP、PPPoE（ダイヤルアップ回線で IPv6 が使えるよう、
  `@wan` 上の `wan6` を明示的に設定）、またはサイドルーター／ゲートウェイ
  モード。DHCP、PPPoE、サイドルーター間を切り替えると、前のモードの残りが
  片付けられます。PPPoE パスワードがエラーメッセージに現れることはなく、
  `uci` 書き込みに失敗した場合はステージ済みの変更が取り消されます。
- **サイドルーターの詳細** — LAN ゲートウェイ + DNS、WAN なし、そして
  ローカルの DHCPv4/DHCPv6/RA/NDP と `ip6assign` を完全に無効化し、
  メインルーターだけがアドレス配布者になります。この場合、クライアントの
  ゲートウェイと DNS はサイドルーターの IP を指す必要があります——
  クライアント側で設定するか、メインルーターの DHCP で配布してください。
  代わりにこの機器自身の DHCP サービスを残す場合、それはこの機器を
  クライアントのゲートウェイと DNS として配布します。その際は競合を避ける
  ため、メインルーターの DHCP を無効化しなければなりません。
- **IPv6 のオン／オフ** — `wan6` の DHCPv6、LAN のプレフィックス割当長
  （`ip6assign`）、RA/DHCPv6 サーバー、DNS の AAAA フィルターをまとめて切り替えます。
- **ネットワーク診断** — ゲートウェイ、外部 IP、DNS、HTTPS を確認します。

すべての設定は**即座に反映**され、ロールバックタイマーはありません。
正しさは書き込み前に保証されます。パラメータ、サブネット、ポートを
完全に検証し、確認画面に変更内容と再接続先アドレスを明示し、書き込み
失敗時はステージ済みの変更を取り消して中途半端な状態にしません。設定を
壊した場合は**既定のネットワーク設定に戻す**で
`network`/`dhcp`/`firewall` を OpenWrt 公式の既定構造（LAN は ZeroWrt
出荷時の `10.0.0.1/24`、既定のポート割り当て、WAN DHCP、WAN6 DHCPv6、
LAN DHCP/DHCPv6/RA 有効、fw4 の既定ゾーンと転送）に戻します。工場出荷
リセットではありません。「前回の設定を復元」はありません。前の状態
自体が壊れている可能性があるためです。**ポート割り当て**は
ネットワーク設定の先頭にある独立した編集ページで、物理ポートごとに
リンク状態/速度と [LAN]/[WAN] 役割を表示し、←/→/Enter で 1 ポート
ずつ切り替えます（変更行は `*` 表示）。保存/キャンセルは明示的で、
保存前に検証（LAN 最低 1 つ、WAN 最大 1 つ、全 LAN 可、単一ポートは
LAN のみ）と変更サマリー確認を行います。ネットワークガイドは
バインド済み WAN ポートを使い、ポートを聞きません。

### プラグインマーケット

- **AdGuardHome** — DNS 広告フィルタリング。
- **OpenClash** — Clash プロキシクライアント。
- **Nikki** — Mihomo プロキシクライアント。
- **PassWall** — マルチプロトコルプロキシクライアント。
- **PassWall2** — PassWall の第 2 世代。
- **高度なアンインストール** — プラグインとその残りを深く削除します。
- **iStore** — アプリストア（全アーキテクチャ）。
- **QuickStart** — ホームダッシュボード（x86_64 のみ。他のアーキテクチャでは表示のみでインストール不可）。

すべてのプラグインは、このリポジトリの固定 `package` リリースから `.run`
インストーラーと対応する `.sha256` ファイルを、選択した加速ソース経由で
ダウンロードします。インストーラーは SHA-256 チェックサムの検証に合格した
場合にのみ実行されます。ダウンロード前に overlay の空き容量がプラグインの推定必要量（インストーラーの約3倍）に足りるか確認し、不足ならダウンロードせず必要/空き MiB を表示します。ダウンロードは進捗バー（パーセント、サイズ、速度）1本で表示され、
インストールはステータスのみ表示されます。失敗時はエラー行を抽出して
表示し、Esc でキャンセルできます。

### 加速ソース選択（基本設定内）

GitHub ダウンロードの経路を選べます：GitHub への直接接続、または 9 つの
加速ソースのいずれか——`gh-proxy.com`、`git.yylx.win`、`gh.acmsz.top`、
`gh.jjj.gv.uy`、`g.blfrp.cn`、`github.chenc.dev`、`g.z321.cc.cd`、
`xsadwsd.kdns.fr`、`777.z321.cc.cd`。このリストは OpenClash 同梱の CDN
リスト由来で、各項目は実際のダウンロードで検証済みです。選択は `uci` 経由で
`/etc/config/zerotools` に永続化され、プラグインのダウンロードとスクリプト
更新に適用されます。どのソースを選んでも SHA-256 検証は変わりません。

### スクリプト更新（基本設定内）

このリポジトリの最新 GitHub リリースを確認し、選択した加速ソース経由で
アーキテクチャに合った新しいバイナリ（`zerotools-x86_64` または
`zerotools-arm64`）をダウンロードして、対応する `.sha256` ファイルで
検証します（必須——チェックサムがない場合や不一致の場合は更新を中止）。
旧バージョンは `apk` として残り、バイナリはアトミックに
置き換えられます。

### 外観

4 つのスキン——`jade`（デフォルト）、`aurora`、`ember`、`graphite` と
アイコンセット `symbols` / `ascii` を外観メニューで切り替えます。
ダーク／ライトはターミナル追従が既定で、フッターの `d` キーで切り替え
ます（外観メニューに重複項目はありません）。スキン・明暗・アイコン・
言語の選択は `zerotools` UCI 設定に保存されます。

## 動作要件

- `apk` パッケージ管理を使う ZeroWrt / OpenWrt 25.12
- `ca-bundle`（パッケージの依存関係として宣言済み）。Go バイナリのためシェルは不要です
- root シェルへのアクセス
- `x86_64` または `aarch64`（Go バイナリはアーキテクチャごとにビルド）

## インストール

OpenWrt パッケージとしてインストールする方法（推奨）：このリポジトリを
ビルドツリーに追加し、`menuconfig` で **Utilities → zerotools** を選ぶか、
直接ビルドします。

```sh
git clone https://github.com/MinimaxFlora/zerotools.git package/zerotools
make package/zerotools/compile V=s
```

パッケージは `/usr/bin/zerowrt` と `/usr/bin/ZeroWrt` シンボリックリンクを
インストールします。

最新リリースから手動でインストールすることもできます（`aarch64` の場合は
代わりに `zerotools-arm64` をダウンロードしてそのファイルをインストール
してください）。

```sh
curl -fLO https://github.com/MinimaxFlora/zerotools/releases/latest/download/zerotools_1.0.0-r1_x86_64.apk
apk add --allow-untrusted zerotools_1.0.0-r1_x86_64.apk
```

## 使い方

```sh
zerowrt            # 対話型ウィザード（ZeroWrt でも可）
zerowrt status     # ファームウェア、LAN、WAN、アーキテクチャ、バージョン
zerowrt version    # ウィザードのバージョン
zerowrt arch       # リリース用アーキテクチャタグ：x64 または arm64
zerowrt help       # 使い方
```

ウィザードでは `↑`/`↓`（または `j`/`k`）で移動し、Enter で確定、`q` で
戻ります。数字キーを直接押すこともできます。TTY がない場合はフルスクリーン
UI を起動せず、ステータスをプレーンテキストで表示し、使うべきサブコマンドを
案内します。

外観は起動時にも指定できます。

```sh
zerowrt --skin aurora --theme dark --icons ascii
SETUP_WIZARD_SKIN=ember SETUP_WIZARD_THEME=light SETUP_WIZARD_ICONS=symbols zerowrt
NO_COLOR=1 zerowrt   # 色を無効化
```

`--skin` は `jade`/`aurora`/`ember`/`graphite`、`--theme` は
`dark`/`light`（デフォルトはターミナルに追従）、`--icons` は
`symbols`/`ascii` を取ります。対応する環境変数は `SETUP_WIZARD_SKIN`、
`SETUP_WIZARD_THEME`、`SETUP_WIZARD_ICONS`、`NO_COLOR` です。レイアウト
確認には `zerowrt --render --width 100 --height 36` で 1 フレームだけ
描画して終了できます。

> [!WARNING]
> LAN、ポート、WAN の変更を適用すると接続が切れ、即座に有効になります。
> 自動ロールバックはありません。確認画面を見て、表示された LAN
> アドレスで再接続してください。間違えた場合は**既定のネットワーク設定に
> 戻す**（LAN `10.0.0.1`）で復旧できます。

## 開発

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerotools-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerotools-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
```

CI ではさらに、`Makefile` のパッケージバージョンとコード内のバージョンが
一致するかも確認します。アーキテクチャ、各メニュー項目の背後にある `uci`
の変更、ネットワーク適用の仕組み、更新フローについては
[docs/design.md](docs/design.md) を参照してください。コントリビューション
歓迎です。まず [CONTRIBUTING.md](CONTRIBUTING.md) をお読みください。

## ライセンス

[MIT](LICENSE) © MinimaxFlora。UI コードは、同じ作者（MinimaxFlora）の
EasySB から改変したもので、作者が本プロジェクトでの MIT ライセンス
による使用を許諾しています。両プロジェクトともメンテナー本人のもので、
これはメンテナーの確定したライセンス決定です。

このプロジェクトが役に立ったら、[Ko-fi](https://ko-fi.com/minimaxflora)
でのサポートをご検討ください。
