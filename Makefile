# SPDX-License-Identifier: MIT
include $(TOPDIR)/rules.mk

PKG_NAME:=zerotools
PKG_VERSION:=1.0.0
PKG_RELEASE:=1
PKG_LICENSE:=MIT
PKG_MAINTAINER:=MinimaxFlora <MinimaxFlora@users.noreply.github.com>

PKG_BUILD_DEPENDS:=golang1.27/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=github.com/MinimaxFlora/zerotools
GO_PKG_BUILD_PKG:=$(GO_PKG)/cmd/zerowrt

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/zerotools
  SECTION:=utils
  CATEGORY:=Utilities
  TITLE:=ZeroWrt terminal setup wizard
  URL:=https://github.com/MinimaxFlora/zerotools
  DEPENDS:=$(GO_ARCH_DEPENDS) +ca-bundle
endef

define Package/zerotools/description
  Interactive terminal setup wizard for ZeroWrt. Run "zerowrt" or
  "ZeroWrt" in the shell for basic settings, network configuration,
  plugin installation and self update, all through uci.
endef

# vendor/ keeps the OpenWrt build offline and reproducible.
define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
	$(CP) ./cmd ./internal ./go.mod ./go.sum ./vendor $(PKG_BUILD_DIR)/
endef

define Build/Compile
	cd $(PKG_BUILD_DIR) && $(GO_PKG_VARS) $(GO_BIN_PATH)go build \
		-mod=vendor -trimpath -ldflags="-s -w" \
		-o $(PKG_BUILD_DIR)/zerowrt ./cmd/zerowrt
endef

define Package/zerotools/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/zerowrt $(1)/usr/bin/zerowrt
	$(LN) zerowrt $(1)/usr/bin/ZeroWrt
	$(LN) zerowrt $(1)/usr/bin/z
endef

$(eval $(call BuildPackage,zerotools))
