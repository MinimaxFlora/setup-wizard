# SPDX-License-Identifier: MIT
include $(TOPDIR)/rules.mk

PKG_NAME:=setup-wizard
PKG_VERSION:=1.0.0
PKG_RELEASE:=1
PKG_LICENSE:=MIT
PKG_MAINTAINER:=MinimaxFlora <MinimaxFlora@users.noreply.github.com>

include $(INCLUDE_DIR)/package.mk

define Package/setup-wizard
  SECTION:=utils
  CATEGORY:=Utilities
  TITLE:=ZeroWrt terminal setup wizard
  URL:=https://github.com/MinimaxFlora/setup-wizard
  DEPENDS:=+bash +curl +ca-bundle
  PKGARCH:=all
endef

define Package/setup-wizard/description
  Interactive terminal setup wizard for ZeroWrt. Run "zerowrt" or
  "ZeroWrt" in the shell for basic settings, network configuration,
  plugin installation and self update, all through uci.
endef

define Build/Compile
endef

define Package/setup-wizard/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) ./files/zerowrt $(1)/usr/bin/zerowrt
	$(LN) zerowrt $(1)/usr/bin/ZeroWrt
endef

$(eval $(call BuildPackage,setup-wizard))
