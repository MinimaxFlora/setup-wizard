# SPDX-License-Identifier: MIT
include $(TOPDIR)/rules.mk

PKG_NAME:=setup-wizard
PKG_VERSION:=2.1.0
PKG_RELEASE:=1
PKG_LICENSE:=MIT
PKG_MAINTAINER:=MinimaxFlora <MinimaxFlora@users.noreply.github.com>

PKG_BUILD_DEPENDS:=golang1.27/host
PKG_BUILD_PARALLEL:=1
PKG_BUILD_FLAGS:=no-mips16

GO_PKG:=github.com/MinimaxFlora/setup-wizard
GO_PKG_BUILD_PKG:=$(GO_PKG)/cmd/zerowrt

include $(INCLUDE_DIR)/package.mk
include $(TOPDIR)/feeds/packages/lang/golang/golang-package.mk

define Package/setup-wizard
  SECTION:=utils
  CATEGORY:=Utilities
  TITLE:=ZeroWrt terminal setup wizard
  URL:=https://github.com/MinimaxFlora/setup-wizard
  DEPENDS:=$(GO_ARCH_DEPENDS) +ca-bundle
endef

define Package/setup-wizard/description
  Interactive terminal setup wizard for ZeroWrt. Run "zerowrt" or
  "ZeroWrt" in the shell for basic settings, network configuration,
  plugin installation and self update, all through uci.
endef

# The repository itself is the package source; vendor/ keeps the build
# offline and reproducible inside the OpenWrt build tree.
define Build/Prepare
	mkdir -p $(PKG_BUILD_DIR)
	$(CP) ./cmd ./internal ./go.mod ./go.sum ./vendor $(PKG_BUILD_DIR)/
endef

define Build/Compile
	cd $(PKG_BUILD_DIR) && $(GO_PKG_VARS) $(GO_BIN_PATH)go build \
		-mod=vendor -trimpath -ldflags="-s -w" \
		-o $(PKG_BUILD_DIR)/zerowrt ./cmd/zerowrt
endef

define Package/setup-wizard/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(PKG_BUILD_DIR)/zerowrt $(1)/usr/bin/zerowrt
	$(LN) zerowrt $(1)/usr/bin/ZeroWrt
endef

$(eval $(call BuildPackage,setup-wizard))
