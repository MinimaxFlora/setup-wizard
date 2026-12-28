// SPDX-License-Identifier: MIT
package i18n

// Languages is the wizard's language list, aligned with LuCI: the 42
// languages LuCI ships luci-i18n-base packages for on OpenWrt 25.12
// plus built-in English. Codes are the LuCI package-suffix form
// (zh-cn); Normalize also accepts the UCI underscore form (zh_cn).
// ml and ur exist as LuCI po directories but have no language
// package, so they are deliberately not offered. Order puts the
// maintainer's core languages first, then the rest by code; the
// picker shows native names so users can find their language even
// when they cannot read the current one.
var Languages = []Language{
	{Code: "en", Name: "English", Native: "English"},
	{Code: "zh-cn", Name: "Simplified Chinese", Native: "简体中文"},
	{Code: "zh-tw", Name: "Traditional Chinese", Native: "正體中文"},
	{Code: "ar", Name: "Arabic", Native: "العربية", RTL: true},
	{Code: "bg", Name: "Bulgarian", Native: "български"},
	{Code: "bn", Name: "Bengali", Native: "বাংলা"},
	{Code: "ca", Name: "Catalan", Native: "Català"},
	{Code: "cs", Name: "Czech", Native: "Čeština"},
	{Code: "da", Name: "Danish", Native: "Dansk"},
	{Code: "de", Name: "German", Native: "Deutsch"},
	{Code: "el", Name: "Greek", Native: "Ελληνικά"},
	{Code: "es", Name: "Spanish", Native: "Español"},
	{Code: "fa", Name: "Persian", Native: "Farsi", RTL: true},
	{Code: "fi", Name: "Finnish", Native: "Suomi"},
	{Code: "fil", Name: "Philippinic", Native: "Filipino"},
	{Code: "fr", Name: "French", Native: "Français"},
	{Code: "ga", Name: "Irish", Native: "Gaeilge"},
	{Code: "he", Name: "Hebrew", Native: "עִבְרִית", RTL: true},
	{Code: "hi", Name: "Hindi", Native: "हिंदी"},
	{Code: "hu", Name: "Hungarian", Native: "Magyar"},
	{Code: "it", Name: "Italian", Native: "Italiano"},
	{Code: "ja", Name: "Japanese", Native: "日本語"},
	{Code: "ka", Name: "Georgian", Native: "ქართული ენა"},
	{Code: "ko", Name: "Korean", Native: "한국어"},
	{Code: "lo", Name: "Lao", Native: "ພາສາລາວ"},
	{Code: "lt", Name: "Lithuanian", Native: "Lietuvių"},
	{Code: "lv", Name: "Latvian", Native: "Latviešu"},
	{Code: "mr", Name: "Marathi", Native: "Marāṭhī"},
	{Code: "ms", Name: "Malay", Native: "Bahasa Melayu"},
	{Code: "no", Name: "Norwegian", Native: "Norsk"},
	{Code: "nl", Name: "Dutch", Native: "Nederlands"},
	{Code: "pl", Name: "Polish", Native: "Polski"},
	{Code: "pt", Name: "Portuguese", Native: "Português"},
	{Code: "pt-br", Name: "Brazilian Portuguese", Native: "Português do Brasil"},
	{Code: "ro", Name: "Romanian", Native: "Română"},
	{Code: "ru", Name: "Russian", Native: "Русский"},
	{Code: "sk", Name: "Slovak", Native: "Slovenčina"},
	{Code: "sv", Name: "Swedish", Native: "Svenska"},
	{Code: "ta", Name: "Tamil", Native: "Tamil"},
	{Code: "tr", Name: "Turkish", Native: "Türkçe"},
	{Code: "uk", Name: "Ukrainian", Native: "Українська"},
	{Code: "vi", Name: "Vietnamese", Native: "Tiếng Việt"},
	{Code: "yua", Name: "Yucatec Maya", Native: "Yucateco"},
}
