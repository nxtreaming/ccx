package main

import "github.com/BenedictKing/ccx/desktop/internal/uipreferences"

// trayText 托盘菜单与 tooltip 的界面文案，跟随桌面语言偏好切换。
type trayText struct {
	running           string
	stopped           string
	starting          string
	openWebUI         string
	showStatus        string
	showAgent         string
	startService      string
	stopService       string
	restartService    string
	openInBrowser     string
	copyWebURL        string
	copyProxyKey      string
	autostart         string
	updateViaStore    string
	updateViaRelease  string
	updateUnavailable string
	checkForUpdates   string
	quit              string
	// actionFailed 为 "<操作> 失败: <错误>" 的格式串，依次接收操作名与错误。
	actionFailed      string
	copyFailed        string
	readKeyFailed     string
	autostartFailed   string
	checkUpdateFailed string
}

var trayTextZH = trayText{
	running:           "运行中",
	stopped:           "已停止",
	starting:          "启动中",
	openWebUI:         "打开 CCX Web UI",
	showStatus:        "显示状态页",
	showAgent:         "显示 Agent 配置",
	startService:      "启动服务",
	stopService:       "停止服务",
	restartService:    "重启服务",
	openInBrowser:     "在浏览器中打开",
	copyWebURL:        "复制 Web UI 地址",
	copyProxyKey:      "复制 PROXY_ACCESS_KEY",
	autostart:         "开机自启",
	updateViaStore:    "由 Microsoft Store 更新",
	updateViaRelease:  "请从发布页更新",
	updateUnavailable: "更新不可用",
	checkForUpdates:   "检查更新…",
	quit:              "退出",
	actionFailed:      "%s 失败: %v",
	copyFailed:        "复制失败: %v",
	readKeyFailed:     "获取密钥失败: %v",
	autostartFailed:   "切换开机自启失败: %v",
	checkUpdateFailed: "检查更新失败: %v",
}

var trayTextEN = trayText{
	running:           "Running",
	stopped:           "Stopped",
	starting:          "Starting",
	openWebUI:         "Open CCX Web UI",
	showStatus:        "Show Status",
	showAgent:         "Show Agent Config",
	startService:      "Start Service",
	stopService:       "Stop Service",
	restartService:    "Restart Service",
	openInBrowser:     "Open in Browser",
	copyWebURL:        "Copy Web UI Address",
	copyProxyKey:      "Copy PROXY_ACCESS_KEY",
	autostart:         "Launch at Login",
	updateViaStore:    "Updated by Microsoft Store",
	updateViaRelease:  "Update from the Release Page",
	updateUnavailable: "Updates Unavailable",
	checkForUpdates:   "Check for Updates…",
	quit:              "Quit",
	actionFailed:      "%s failed: %v",
	copyFailed:        "Copy failed: %v",
	readKeyFailed:     "Failed to read key: %v",
	autostartFailed:   "Failed to toggle launch at login: %v",
	checkUpdateFailed: "Update check failed: %v",
}

// trayTextFor 按已规范化的语言返回托盘文案；中文以外一律使用英文，与 NormalizeLocale 的兜底一致。
func trayTextFor(locale string) trayText {
	if locale == uipreferences.LocaleChinese {
		return trayTextZH
	}
	return trayTextEN
}
