# zerotools

[English](README.md) | [简体中文](README.zh-CN.md) | [繁體中文](README.zh-TW.md) | [日本語](README.ja.md) | **한국어**

[![QC](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml/badge.svg)](https://github.com/MinimaxFlora/zerotools/actions/workflows/qc.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

ZeroWrt 터미널 설정 마법사: LuCI를 열지 않고 ZeroWrt 라우터를 처음
설정할 수 있는 대화형 전체 화면 TUI입니다. 터미널에서 `zerowrt`(또는
`ZeroWrt`)를 실행하면 기본 설정, 네트워크, 플러그인, 다운로드 가속 소스,
마법사 자체, 그리고 외관까지 모든 설정 변경을 `uci`를 통해 할 수 있습니다.
v1.0.0부터 UI는 같은 작성자(MinimaxFlora)의 다른 프로젝트인 EasySB의 UI
구성 요소와 스타일을 사용합니다.

## 기능

메인 메뉴는 설정 순서대로 네 항목입니다: **네트워크 설정**,
**플러그인 마켓**, **기본 설정**, **외관**.

### 기본 설정

- **언어** — LuCI 시스템 메뉴처럼 첫 항목. "LuCI 따르기(자동)"와
  LuCI 43개 언어 전체(자칭 이름 표시). 전환은 즉시 반영되고 저장되며,
  기본값은 `uci luci.main.lang`을 따릅니다.
- **가속 소스 선택**, **스크립트 업데이트** — 아래 참조.
- **진단 정보** — 마스킹된 보고서를 `/tmp/zerotools-diagnostics.txt`에 생성.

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
  게이트웨이는 LAN 주소와 같은 서브넷이어야 하고, `/0`과 `/32` 접두사는
  거부되며, 바꾸지 않으면 기존 접두사가 유지됩니다.
- **포트 할당** — 어떤 물리 포트를 WAN으로 쓸지(사이드 라우터는 `none`)
  고르고, 나머지는 `br-lan` 브리지에 참여합니다. LAN 포트는 항상 최소
  하나가 남습니다. DSA 이름(`lan1`–`lan4`, `wan`, `sfp-lan` 등)과
  `eth*`/`en*` 이름을 인식하고, VLAN, 브리지, 그 밖의 가상 인터페이스는
  제외합니다. `br-lan` 브리지 장치를 찾을 수 없거나 `bridge-vlan`
  토폴로지가 있으면, 추측하지 않고 이유를 밝히며 중단합니다.
- **WAN 모드** — DHCP, PPPoE(전화 접속 회선에서 IPv6가 동작하도록
  `@wan` 위의 `wan6`를 명시적으로 설정), 또는 사이드 라우터/게이트웨이
  모드. DHCP, PPPoE, 사이드 라우터 사이를 전환하면 이전 모드의 잔여 설정이
  정리됩니다. PPPoE 비밀번호는 오류 메시지에 나타나지 않으며, `uci`
  쓰기가 실패하면 스테이징된 변경이 되돌려집니다.
- **사이드 라우터 세부 사항** — LAN 게이트웨이 + DNS, WAN 없음, 그리고
  로컬 DHCPv4/DHCPv6/RA/NDP와 `ip6assign`을 완전히 꺼서 메인 라우터만
  주소 배포자가 됩니다. 이때 클라이언트의 게이트웨이와 DNS는 사이드
  라우터 IP를 가리켜야 합니다 — 클라이언트에서 설정하거나 메인 라우터의
  DHCP로 배포하세요. 대신 이 기기 자체의 DHCP 서비스를 남기면, 그 서비스는
  이 기기를 클라이언트의 게이트웨이와 DNS로 배포합니다. 이때는 충돌을
  피하기 위해 메인 라우터의 DHCP를 꺼야 합니다.
- **IPv6 켜기/끄기** — `wan6` DHCPv6, LAN 프리픽스 할당 길이(`ip6assign`),
  RA/DHCPv6 서버, DNS AAAA 필터를 함께 전환합니다.
- **네트워크 진단** — 게이트웨이, 외부 IP, DNS, HTTPS를 확인합니다.

모든 설정은 **즉시 적용**되며 롤백 타이머는 없습니다. 정확성은 쓰기 전에
보장됩니다. 매개변수, 서브넷, 포트를 완전히 검증하고, 요약 확인 화면에
변경 내용과 재연결 주소를 명시하며, 쓰기 실패 시 스테이징된 변경을
되돌려 절반만 적용되는 일이 없습니다. 설정을 망쳤다면 **기본 네트워크
설정 복원**으로 `network`/`dhcp`/`firewall`를 OpenWrt 공식 기본 구조
(LAN은 ZeroWrt 공장 기본값 `10.0.0.1/24`, 기본 포트 바인딩, WAN DHCP,
WAN6 DHCPv6, LAN DHCP/DHCPv6/RA 켜짐, fw4 기본 영역과 포워딩)로
되돌립니다. 공장 초기화가 아닙니다. '지난 설정 복원'은 없습니다. 이전
상태 자체가 깨져 있을 수 있기 때문입니다. **포트 바인딩**은 네트워크 설정
첫 항목인 독립 편집 페이지로, 물리 포트마다 링크 상태/속도와
[LAN]/[WAN] 역할을 보여주며 ←/→/Enter로 포트별로 전환합니다(변경
행은 `*` 표시). 저장/취소가 명시적이고 저장 전 검증(LAN 최소 1개,
WAN 최대 1개, 전체 LAN 가능, 단일 포트는 LAN만)과 변경 요약 확인을
거칩니다. 네트워크 가이드는 바인딩된 WAN 포트를 사용합니다.

### 플러그인 마켓

- **AdGuardHome** — DNS 광고 필터링.
- **OpenClash** — Clash 프록시 클라이언트.
- **Nikki** — Mihomo 프록시 클라이언트.
- **PassWall** — 다중 프로토콜 프록시 클라이언트.
- **PassWall2** — PassWall 2세대.
- **고급 제거** — 플러그인과 잔여물을 깊이 제거합니다.
- **iStore** — 앱 스토어(모든 아키텍처).
- **QuickStart** — 홈 대시보드(x86_64 전용, 다른 아키텍처에서는 표시만 되고 설치 불가).

모든 플러그인은 이 저장소의 고정 `package` 릴리스에서 `.run` 설치 프로그램과
대응하는 `.sha256` 파일을 선택한 가속 소스를 통해 다운로드합니다. 설치
프로그램은 SHA-256 체크섬 검증을 통과한 뒤에만 실행됩니다. 다운로드 전에 overlay 여유 공간이 플러그인 예상 필요량(설치 프로그램의 약 3배)에 충분한지 확인하고, 부족하면 다운로드하지 않고 필요/여유 MiB를 표시합니다. 다운로드는 진행 막대(퍼센트, 크기, 속도) 하나로 표시되고 설치는 상태만
표시됩니다. 실패 시 오류 줄을 추출해 보여주며 Esc로 취소할 수 있습니다.

### 가속 소스 선택(기본 설정 안)

GitHub 다운로드 경로를 고를 수 있습니다: GitHub 직접 연결, 또는 아홉 가지
가속 소스 중 하나 — `gh-proxy.com`, `git.yylx.win`, `gh.acmsz.top`,
`gh.jjj.gv.uy`, `g.blfrp.cn`, `github.chenc.dev`, `g.z321.cc.cd`,
`xsadwsd.kdns.fr`, `777.z321.cc.cd`. 이 목록은 OpenClash에 포함된 CDN
목록에서 왔고, 각 항목은 실제 다운로드로 검증했습니다. 선택은 `uci`를 통해
`/etc/config/zerotools`에 영구 저장되며 플러그인 다운로드와 스크립트
업데이트에 적용됩니다. 어떤 소스를 골라도 SHA-256 검증은変わ지 않습니다.

### 스크립트 업데이트(기본 설정 안)

이 저장소의 최신 GitHub 릴리스를 확인하고, 선택한 가속 소스를 통해
아키텍처에 맞는 새 바이너리(`zerotools-x86_64` 또는 `zerotools-arm64`)를
다운로드해 대응하는 `.sha256` 파일로 검증합니다(필수 — 체크섬이 없거나
일치하지 않으면 업데이트 중단). 이전 버전은 `apk`로 남고,
바이너리는 원자적으로 교체됩니다.

### 외관

네 가지 스킨 — `jade`(기본값), `aurora`, `ember`, `graphite`와 아이콘
세트 `symbols` / `ascii`를 외관 메뉴에서 바꿉니다. 다크/라이트는
터미널을 따르는 것이 기본이며 하단 안내의 `d` 키로 전환합니다(외관
메뉴에 중복 항목 없음). 스킨·명암·아이콘·언어 선택은 `zerotools` UCI
설정에 저장됩니다.

## 요구 사항

- `apk` 패키지 관리를 사용하는 ZeroWrt / OpenWrt 25.12
- `ca-bundle`(패키지 의존성으로 선언됨). Go 바이너리라 셸 런타임이 필요 없습니다
- root 셸 접근 권한
- `x86_64` 또는 `aarch64`(Go 바이너리는 아키텍처별로 빌드)

## 설치

OpenWrt 패키지로 설치하는 방법(권장): 이 저장소를 빌드 트리에 추가하고
`menuconfig`에서 **Utilities → zerotools**를 선택하거나 직접 빌드합니다.

```sh
git clone https://github.com/MinimaxFlora/zerotools.git package/zerotools
make package/zerotools/compile V=s
```

패키지는 `/usr/bin/zerowrt`와 `/usr/bin/ZeroWrt` 심볼릭 링크를 설치합니다.

최신 릴리스에서 수동으로 설치할 수도 있습니다(`aarch64`에서는 대신
`zerotools-arm64`를 다운로드해 그 파일을 설치하세요).

```sh
curl -fLO https://github.com/MinimaxFlora/zerotools/releases/latest/download/zerotools_1.0.0-r1_x86_64.apk
apk add --allow-untrusted zerotools_1.0.0-r1_x86_64.apk
```

## 사용법

```sh
zerowrt            # 대화형 마법사(ZeroWrt도 가능)
zerowrt status     # 펌웨어, LAN, WAN, 아키텍처, 마법사 버전
zerowrt version    # 마법사 버전
zerowrt arch       # 릴리스 아키텍처 태그: x64 또는 arm64
zerowrt help       # 사용법
```

마법사에서는 `↑`/`↓`(또는 `j`/`k`)로 이동하고 Enter로 확정, `q`로
돌아갑니다. 숫자 키를 직접 눌러도 됩니다. TTY가 없으면 전체 화면 UI를
시작하지 않고 상태를 일반 텍스트로 출력하며 사용할 하위 명령을 안내합니다.

외관은 시작할 때도 지정할 수 있습니다.

```sh
zerowrt --skin aurora --theme dark --icons ascii
SETUP_WIZARD_SKIN=ember SETUP_WIZARD_THEME=light SETUP_WIZARD_ICONS=symbols zerowrt
NO_COLOR=1 zerowrt   # 색상 끄기
```

`--skin`은 `jade`/`aurora`/`ember`/`graphite`, `--theme`은
`dark`/`light`(기본값은 터미널을 따름), `--icons`는 `symbols`/`ascii`를
받습니다. 대응하는 환경 변수는 `SETUP_WIZARD_SKIN`, `SETUP_WIZARD_THEME`,
`SETUP_WIZARD_ICONS`, `NO_COLOR`입니다. 레이아웃 확인에는
`zerowrt --render --width 100 --height 36`으로 한 프레임만 렌더링하고
종료할 수 있습니다.

> [!WARNING]
> LAN, 포트, WAN 변경을 적용하면 연결이 끊기고 즉시 적용됩니다. 자동
> 롤백은 없습니다. 요약 확인 화면을 보고 표시된 LAN 주소로 다시
> 연결하세요. 잘못됐다면 **기본 네트워크 설정 복원**(LAN `10.0.0.1`)으로
> 복구할 수 있습니다.

## 개발

```sh
gofmt -l cmd internal
go vet ./...
staticcheck ./...
go test -race ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=vendor -trimpath -o /tmp/zerotools-x86_64 ./cmd/zerowrt
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -mod=vendor -trimpath -o /tmp/zerotools-arm64 ./cmd/zerowrt
go mod tidy && go mod vendor && git diff --exit-code -- go.mod go.sum vendor
```

CI에서는 추가로 `Makefile` 패키지 버전과 코드 속 버전이 일치하는지도
확인합니다. 아키텍처, 각 메뉴 항목 뒤의 `uci` 변경, 네트워크 적용 방식,
업데이트 흐름은 [docs/design.md](docs/design.md)를 참조하세요. 기여를
환영합니다 — 먼저 [CONTRIBUTING.md](CONTRIBUTING.md)를 읽어 주세요.

## 라이선스

[MIT](LICENSE) © MinimaxFlora. UI 코드는 같은 작성자(MinimaxFlora)의
EasySB에서 가져와 수정한 것으로, 작성자가 이 프로젝트에서 MIT 라이선스로
사용하는 것을 허가했습니다. 두 프로젝트 모두 유지관리자 본인의 것이며,
이는 유지관리자의 확정된 라이선스 결정입니다.

이 프로젝트가 도움이 되었다면 [Ko-fi](https://ko-fi.com/minimaxflora)에서
후원을 고려해 주세요.
