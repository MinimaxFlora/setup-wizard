# setup-wizard

[English](README.md) | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | **日本語** | [한국어](README.ko.md)

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt ターミナル設定ウィザード：ZeroWrt ルーターの初回設定を行う、
メニュー駆動の対話型シェルツールです。LuCI を開く必要はありません。
シェルで `zerowrt`（または `ZeroWrt`）を実行すると、基本設定、ネットワーク、
プラグイン、そしてウィザード自体の更新まで、すべて `uci` 経由で設定できます。

## 機能

### 基本設定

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
  書き込まれます。
- **ポート割り当て** — どの物理ポートを WAN にするか（サイドルーターの
  場合は `none`）を選び、残りは `br-lan` ブリッジに参加します。LAN ポートは
  常に最低 1 つ残ります。
- **WAN モード** — DHCP、PPPoE（ダイヤルアップ回線で IPv6 が使えるよう、
  `@wan` 上の `wan6` を明示的に設定）、またはサイドルーター／ゲートウェイ
  モード（LAN ゲートウェイ + DNS、LAN の DHCP 無効化、任意のファイア
  ウォール masq）。
- **IPv6 のオン／オフ** — `wan6` の DHCPv6 と LAN の RA/DHCPv6 サーバーを
  まとめて切り替えます。
- **接続確認** — ゲートウェイ、外部 IP、DNS、HTTPS を確認します。
- **速度テスト** — `luci-app-netspeedtest` の Ookla バイナリがあれば
  それを使います。

ネットワーク変更は **120 秒の自動ロールバック**で保護されます。適用前に
`network`、`dhcp`、`firewall` の設定がバックアップされ、時間内に新しい設定を
確認しない場合——ウィザード内での確認、または再接続後に `zerowrt keep` を
実行——以前の設定が復元され、サービスが再起動します。そのため SSH が
切れても、ルーターから永久に締め出されることはありません。

### プラグインマーケット

- **OpenBox** — [liandu2024/Open-Box](https://github.com/liandu2024/Open-Box)
  から最新の `x64`/`arm64` `.apk` をダウンロードし、リリースにチェックサムが
  あれば SHA-256 を検証して、依存関係の `kmod-tun`（利用可能なら
  `kmod-nft-queue` も）をインストールします。
- **AdGuardHome** — プラグインリポジトリから `luci-app-adguardhome` を
  インストールします。
- **高度なアンインストール** — このリポジトリの最新リリースから
  `luci-app-uninstall.run` インストーラーをダウンロードして実行します。

### スクリプト更新

このリポジトリの最新 GitHub リリースを確認し、新しい `zerowrt` スクリプトを
ダウンロードして、リリースの `zerowrt.sha256` で検証します（必須——不一致の
場合は更新を中止）。旧バージョンは `zerowrt.bak` として残り、スクリプトは
アトミックに置き換えられます。

## 動作要件

- `apk` パッケージ管理を使う ZeroWrt / OpenWrt 25.12
- `bash`、`curl`、`ca-bundle`（パッケージの依存関係として宣言済み）
- root シェルへのアクセス
- OpenBox の項目には `x86_64` または `aarch64` が必要です。ウィザード自体は
  アーキテクチャに依存しません（`PKGARCH:=all`）

## インストール

OpenWrt パッケージとしてインストールする方法（推奨）：このリポジトリを
ビルドツリーに追加し、`menuconfig` で **Utilities → setup-wizard** を選ぶか、
直接ビルドします。

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

パッケージは `/usr/bin/zerowrt` と `/usr/bin/ZeroWrt` シンボリックリンクを
インストールします。

最新リリースからスクリプトを手動でインストールすることもできます。

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt
install -m 0755 zerowrt /usr/bin/zerowrt
ln -sf zerowrt /usr/bin/ZeroWrt
```

## 使い方

```sh
zerowrt            # 対話型ウィザード（ZeroWrt でも可）
zerowrt status     # ファームウェア、LAN、WAN、アーキテクチャ、バージョン
zerowrt version    # ウィザードのバージョン
zerowrt arch       # リリース用アーキテクチャタグ：x64 または arm64
zerowrt keep       # 新しいネットワーク設定を保持し、ロールバックを取消
zerowrt help       # 使い方
```

ウィザードでは `↑`/`↓`（または `j`/`k`）で移動し、Enter で確定、`q` で
戻ります。数字キーを直接押すこともできます。TTY がない場合は番号入力に
フォールバックします。`NO_COLOR=1` で色を無効化できます。

> [!WARNING]
> LAN、ポート、WAN の変更を適用すると接続が切れます。120 秒以内に新しい
> アドレスで再接続して確認してください。確認しない場合、ウィザードは
> ネットワーク設定を自動的にロールバックします。

## 開発

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh
bash tests/run.sh
```

アーキテクチャ、各メニュー項目の背後にある `uci` の変更、ロールバックの
仕組み、更新フローについては [docs/design.md](docs/design.md) を参照して
ください。コントリビューション歓迎です。まず
[CONTRIBUTING.md](CONTRIBUTING.md) をお読みください。

## ライセンス

[MIT](LICENSE) © MinimaxFlora

このプロジェクトが役に立ったら、[Ko-fi](https://ko-fi.com/minimaxflora)
でのサポートをご検討ください。
