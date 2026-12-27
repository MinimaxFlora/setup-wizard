# setup-wizard

[English](README.md) | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | **한국어**

[![QC](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/setup-wizard/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 터미널 설정 마법사: LuCI를 열지 않고 ZeroWrt 라우터를 처음
설정할 수 있는 메뉴 기반 대화형 셸 도구입니다. 셸에서 `zerowrt`(또는
`ZeroWrt`)를 실행하면 기본 설정, 네트워크, 플러그인, 그리고 마법사
자체까지 모두 `uci`를 통해 설정할 수 있습니다.

## 기능

### 기본 설정

- **root 비밀번호 재설정** — 두 번 입력하며 입력 내용은 화면에 표시되지
  않습니다.
- **공장 초기화** — 두 번 확인한 뒤 `firstboot -y`를 실행하고 재부팅합니다.
  LAN 주소는 `10.0.0.1`로 돌아갑니다.
- **펌웨어 업데이트 확인** — ZeroWrt OTA 도구(`/usr/bin/ota`)에 맡깁니다.
  확인, 다운로드, 설정을 유지한 채 플래싱까지 진행합니다.
- **플러그인 저장소 복원** — ZeroWrt `apk` 저장소(실행 중인 커널 버전에
  맞는 `kmod.tatalvpai.vip`, `opkg.tatalvpai.vip`,
  `package.tatalvpai.vip`)를 다시 씁니다. 업스트림 저장소 줄은 유지되고,
  여러 번 실행해도 결과가 같으며(멱등), 패키지 인덱스도 새로 고칩니다.

### 네트워크 설정

- **LAN** — IP 주소, 넷마스크, 선택적 게이트웨이(메인 라우터 모드에서는
  비워 둠). 주소는 OpenWrt 25.12가 요구하는 CIDR 목록 형식으로 기록됩니다.
- **포트 할당** — 어떤 물리 포트를 WAN으로 쓸지(사이드 라우터는 `none`)
  고르고, 나머지는 `br-lan` 브리지에 참여합니다. LAN 포트는 항상 최소
  하나가 남습니다.
- **WAN 모드** — DHCP, PPPoE(전화 접속 회선에서 IPv6가 동작하도록
  `@wan` 위의 `wan6`를 명시적으로 설정), 또는 사이드 라우터/게이트웨이
  모드(LAN 게이트웨이 + DNS, LAN DHCP 끄기, 선택적 방화벽 masq).
- **IPv6 켜기/끄기** — `wan6` DHCPv6와 LAN RA/DHCPv6 서버를 함께
  전환합니다.
- **연결 확인** — 게이트웨이, 외부 IP, DNS, HTTPS를 확인합니다.
- **속도 테스트** — `luci-app-netspeedtest`의 Ookla 바이너리가 있으면
  사용합니다.

네트워크 변경은 **120초 자동 롤백**으로 보호됩니다. 적용 전에 `network`,
`dhcp`, `firewall` 설정을 백업하고, 시간 안에 새 설정을 확인하지 않으면
— 마법사 안에서 확인하거나, 다시 연결한 뒤 `zerowrt keep` 실행 — 이전
설정이 복원되고 서비스가 재시작됩니다. 따라서 SSH가 끊겨도 라우터에서
영원히 잠기는 일은 없습니다.

### 플러그인 마켓

- **OpenBox** — [liandu2024/Open-Box](https://github.com/liandu2024/Open-Box)에서
  최신 `x64`/`arm64` `.apk`를 다운로드하고, 릴리스에 체크섬이 있으면
  SHA-256을 검증한 뒤 의존성인 `kmod-tun`(가능하면 `kmod-nft-queue`도)을
  설치합니다.
- **AdGuardHome** — 플러그인 저장소에서 `luci-app-adguardhome`을
  설치합니다.
- **고급 제거** — 이 저장소의 최신 릴리스에서 `luci-app-uninstall.run`
  설치 프로그램을 다운로드해 실행합니다.

### 스크립트 업데이트

이 저장소의 최신 GitHub 릴리스를 확인하고, 새 `zerowrt` 스크립트를
다운로드해 릴리스의 `zerowrt.sha256`으로 검증합니다(필수 — 일치하지
않으면 업데이트 중단). 이전 버전은 `zerowrt.bak`로 남고, 스크립트는
원자적으로 교체됩니다.

## 요구 사항

- `apk` 패키지 관리를 사용하는 ZeroWrt / OpenWrt 25.12
- `bash`, `curl`, `ca-bundle`(패키지 의존성으로 선언됨)
- root 셸 접근 권한
- OpenBox 항목은 `x86_64` 또는 `aarch64`가 필요합니다. 마법사 자체는
  아키텍처와 무관합니다(`PKGARCH:=all`)

## 설치

OpenWrt 패키지로 설치하는 방법(권장): 이 저장소를 빌드 트리에 추가하고
`menuconfig`에서 **Utilities → setup-wizard**를 선택하거나 직접 빌드합니다.

```sh
git clone https://github.com/MinimaxFlora/setup-wizard.git package/setup-wizard
make package/setup-wizard/compile V=s
```

패키지는 `/usr/bin/zerowrt`와 `/usr/bin/ZeroWrt` 심볼릭 링크를 설치합니다.

최신 릴리스에서 스크립트를 수동으로 설치할 수도 있습니다.

```sh
curl -fLO https://github.com/MinimaxFlora/setup-wizard/releases/latest/download/zerowrt
install -m 0755 zerowrt /usr/bin/zerowrt
ln -sf zerowrt /usr/bin/ZeroWrt
```

## 사용법

```sh
zerowrt            # 대화형 마법사(ZeroWrt도 가능)
zerowrt status     # 펌웨어, LAN, WAN, 아키텍처, 마법사 버전
zerowrt version    # 마법사 버전
zerowrt arch       # 릴리스 아키텍처 태그: x64 또는 arm64
zerowrt keep       # 새 네트워크 설정 유지, 롤백 취소
zerowrt help       # 사용법
```

마법사에서는 `↑`/`↓`(또는 `j`/`k`)로 이동하고 Enter로 확정, `q`로
돌아갑니다. 숫자 키를 직접 눌러도 됩니다. TTY가 없으면 번호 입력으로
대체됩니다. `NO_COLOR=1`로 색상을 끌 수 있습니다.

> [!WARNING]
> LAN, 포트, WAN 변경을 적용하면 연결이 끊깁니다. 120초 안에 새 주소로
> 다시 연결해 확인하세요. 확인하지 않으면 마법사가 네트워크 설정을
> 자동으로 롤백합니다.

## 개발

```sh
shellcheck -s bash files/zerowrt tests/run.sh
shfmt -d -i 0 files/zerowrt tests/run.sh
bash tests/run.sh
```

아키텍처, 각 메뉴 항목 뒤의 `uci` 변경, 롤백 메커니즘, 업데이트 흐름은
[docs/design.md](docs/design.md)를 참조하세요. 기여를 환영합니다 — 먼저
[CONTRIBUTING.md](CONTRIBUTING.md)를 읽어 주세요.

## 라이선스

[MIT](LICENSE) © MinimaxFlora

이 프로젝트가 도움이 되었다면 [Ko-fi](https://ko-fi.com/minimaxflora)에서
후원을 고려해 주세요.
