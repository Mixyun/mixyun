package tui

import (
	"encoding/json"
	"strings"

	"github.com/fzn0x/mixmusic"
)

// Messages holds localized UI text for a single locale ("en" or "zh-Hans"),
// reading shared labels from locales/*.json without importing MyGo.
type Messages struct {
	locale string
	raw    map[string]string
	en     map[string]string
}

// NewMessages loads localized messages for tag ("zh-Hans" or "en").
func NewMessages(tag string) *Messages {
	m := &Messages{
		locale: "en",
		en:     loadLocaleJSON("locales/en.json"),
	}
	if strings.HasPrefix(strings.ToLower(tag), "zh") {
		m.locale = "zh-Hans"
		m.raw = loadLocaleJSON("locales/zh-Hans.json")
	} else {
		m.raw = m.en
	}
	return m
}

func loadLocaleJSON(name string) map[string]string {
	out := map[string]string{}
	b, err := mixmusic.LocalesFS.ReadFile(name)
	if err != nil {
		return out
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return out
	}
	for k, v := range all {
		if strings.HasPrefix(k, "@") {
			continue
		}
		var s string
		if json.Unmarshal(v, &s) == nil {
			out[k] = s
		}
	}
	return out
}

// Locale returns the active locale tag ("en" or "zh-Hans").
func (m *Messages) Locale() string { return m.locale }

// FromCatalog looks up a key in locales/*.json, falling back to English then fallback.
func (m *Messages) FromCatalog(key, fallback string) string {
	if s, ok := m.raw[key]; ok && s != "" {
		return s
	}
	if s, ok := m.en[key]; ok && s != "" {
		return s
	}
	return fallback
}

// T returns the localized string for a TUI key.
func (m *Messages) T(key string) string {
	if m.locale == "zh-Hans" {
		if s, ok := tuiStringsZH[key]; ok {
			return s
		}
	}
	if s, ok := tuiStringsEN[key]; ok {
		return s
	}
	return key
}

var tuiStringsEN = map[string]string{
	"search.failed":       "Search failed · R Retry",
	"search.retry":        "R Retry",
	"search.allSources":   "All",
	"key.retry":           "Retry failed source",
	"key.filterSource":    "Filter search source",
	"app.title":           "Mixyun",
	"app.remote":          "Remote",
	"tab.lyrics":          "Lyrics",
	"tab.queue":           "Queue",
	"tab.library":         "Library",
	"tab.search":          "Search",
	"tab.accounts":        "Sign in",
	"tab.help":            "Help",
	"np.nothing":          "Nothing playing",
	"np.loading":          "Loading...",
	"np.live":             "LIVE",
	"np.muted":            "Muted",
	"np.vol":              "Vol",
	"np.shuffle":          "SHF",
	"np.repeat.all":       "RPT",
	"np.repeat.one":       "RPT1",
	"lyrics.empty":        "Play a track to see lyrics",
	"lyrics.loading":      "Loading lyrics...",
	"lyrics.instrumental": "Instrumental",
	"lyrics.none":         "No lyrics found",
	"lyrics.remote":       "Lyrics follow the playing track",
	"queue.empty":         "Queue is empty",
	"queue.hint":          "Enter play  K/J reorder  d remove  c clear upcoming  l like",
	"library.liked":       "Liked",
	"library.mixes":       "Playlists",
	"library.services":    "Services",
	"library.history":     "History",
	"library.empty":       "Nothing here yet",
	"library.loading":     "Loading...",
	"library.remote":      "Library browsing is available in standalone mode",
	"library.hint":        "Tab section  Enter play/open  a enqueue  l like  Esc back",
	"search.prompt":       "Search: ",
	"search.songs":        "Songs",
	"search.albums":       "Albums",
	"search.artists":      "Artists",
	"search.playlists":    "Playlists",
	"search.empty":        "Press / to search your music",
	"search.searching":    "Searching...",
	"search.none":         "No results",
	"search.remote":       "Search is available in standalone mode",
	"search.hint":         "Enter Play/open  P From part  Tab Category  / Edit  a Queue  l Like  [ ] Page",
	"accounts.title":      "Accounts",
	"accounts.signedIn":   "Signed in",
	"accounts.signedOut":  "Not signed in",
	"accounts.desktop":    "Sign in from the Mixyun desktop app for now",
	"accounts.neteaseTip": "Press Enter to sign in with NetEase QR code",
	"accounts.qrScan":     "Scan with NetEase Cloud Music app (Esc to cancel)",
	"accounts.qrConfirm":  "Scanned — confirm on your phone",
	"accounts.qrExpired":  "QR expired — press Enter to retry",
	"accounts.qrSuccess":  "Signed in to NetEase Cloud Music",
	"accounts.remote":     "Sign-in is managed by the running desktop app",
	"help.title":          "Keyboard shortcuts",
	"key.playPause":       "Play / Pause",
	"key.next":            "Next track",
	"key.prev":            "Previous track",
	"key.mute":            "Mute / Unmute",
	"key.shuffle":         "Toggle shuffle",
	"key.repeat":          "Cycle repeat",
	"key.like":            "Like / Unlike track",
	"key.enqueue":         "Add selected to queue",
	"key.playPart":        "Play Bilibili video from this part on",
	"key.search":          "Open search",
	"key.viewLyrics":      "Lyrics view",
	"key.viewQueue":       "Queue view",
	"key.viewLibrary":     "Library view",
	"key.viewSearch":      "Search view",
	"key.viewAccounts":    "Sign-in view",
	"key.move":            "Navigate list",
	"key.reorder":         "Move upcoming track",
	"key.remove":          "Remove upcoming track",
	"key.clearQueue":      "Clear upcoming queue",
	"key.help":            "Toggle this help",
	"key.quit":            "Quit and save",
	"footer.hint":         "Space Play/Pause  n/p Next/Prev  ←/→ ±5s  +/- Vol  / Search  ? Help  q Quit",
	"part.remote":         "Bilibili parts play in standalone mode",
	"part.select":         "Select a Bilibili part first",
	"toast.parts":         "Playing from this part on",
	"toast.liked":         "Liked",
	"toast.unliked":       "Removed from Liked",
	"toast.enqueued":      "Added to queue",
	"toast.remoteLost":    "Disconnected from Mixyun desktop",

	"help.close":            "Esc Close",
	"queue.upcoming":        "Only upcoming tracks can be moved or removed",
	"lyrics.start":          "/ Search   3 Library",
	"key.seek":              "Seek ±5 s",
	"key.volume":            "Adjust volume",
	"key.page":              "Page up / down",
	"key.ends":              "First / last row",
	"key.tabs":              "Change category",
	"key.open":              "Play / open",
	"key.back":              "Back / cancel",
	"search.edit":           "Enter Search   Esc Cancel   Ctrl+U Clear",
	"search.edit.short":     "Enter Search  Esc Cancel",
	"search.editKeys":       "← → Move cursor   Home / End Start / end   Del Delete",
	"search.editKeys.short": "← → Move   Ctrl+U Clear",
	"search.hint.short":     "Enter Open  Tab Filter  / Edit",
	"library.hint.short":    "Enter Open  Tab  Esc Back",
	"queue.hint.short":      "Enter Play  K/J Move  d Remove",
	"footer.hint.short":     "Space Play  / Find  ?  q Quit",
}

var tuiStringsZH = map[string]string{
	"search.failed":       "搜索失败 · R 重试",
	"search.retry":        "R 重试",
	"search.allSources":   "全部",
	"key.retry":           "重试失败的音源",
	"key.filterSource":    "筛选搜索音源",
	"app.title":           "Mixyun",
	"app.remote":          "远程控制",
	"tab.lyrics":          "歌词",
	"tab.queue":           "播放队列",
	"tab.library":         "音乐库",
	"tab.search":          "搜索",
	"tab.accounts":        "账号登录",
	"tab.help":            "帮助",
	"np.nothing":          "未在播放",
	"np.loading":          "加载中...",
	"np.live":             "直播",
	"np.muted":            "静音",
	"np.vol":              "音量",
	"np.shuffle":          "随机",
	"np.repeat.all":       "循环",
	"np.repeat.one":       "单曲",
	"lyrics.empty":        "播放歌曲以查看歌词",
	"lyrics.loading":      "正在加载歌词...",
	"lyrics.instrumental": "纯音乐，请欣赏",
	"lyrics.none":         "暂无歌词",
	"lyrics.remote":       "歌词跟随当前播放曲目",
	"queue.empty":         "播放队列为空",
	"queue.hint":          "Enter 播放  K/J 移动  d 移除  c 清空待播  l 喜欢",
	"library.liked":       "喜欢",
	"library.mixes":       "歌单",
	"library.services":    "服务歌单",
	"library.history":     "播放历史",
	"library.empty":       "暂无内容",
	"library.loading":     "加载中...",
	"library.remote":      "独立播放模式下可浏览音乐库",
	"library.hint":        "Tab 切换分类  Enter 播放/进入  a 加入队列  l 喜欢  Esc 返回",
	"search.prompt":       "搜索: ",
	"search.songs":        "单曲",
	"search.albums":       "专辑",
	"search.artists":      "歌手",
	"search.playlists":    "歌单",
	"search.empty":        "按 / 开始搜索",
	"search.searching":    "正在搜索...",
	"search.none":         "没有找到结果",
	"search.remote":       "独立播放模式下可搜索曲库",
	"search.hint":         "Enter 播放/进入  P 分P连播  Tab 分类  / 编辑  a 加入队列  l 喜欢  [ ] 翻页",
	"accounts.title":      "账号登录",
	"accounts.signedIn":   "已登录",
	"accounts.signedOut":  "未登录",
	"accounts.desktop":    "暂请在 Mixyun 桌面端登录",
	"accounts.neteaseTip": "按 Enter 显示网易云音乐登录二维码",
	"accounts.qrScan":     "请使用网易云音乐 App 扫码（Esc 取消）",
	"accounts.qrConfirm":  "已扫码，请在手机上确认",
	"accounts.qrExpired":  "二维码已过期，按 Enter 重新获取",
	"accounts.qrSuccess":  "网易云音乐登录成功",
	"accounts.remote":     "账号由正在运行的桌面端管理",
	"help.title":          "快捷键",
	"key.playPause":       "播放 / 暂停",
	"key.next":            "下一首",
	"key.prev":            "上一首",
	"key.mute":            "静音 / 取消静音",
	"key.shuffle":         "切换随机播放",
	"key.repeat":          "切换循环模式",
	"key.like":            "喜欢 / 取消喜欢",
	"key.enqueue":         "添加到播放队列",
	"key.playPart":        "从所选 B 站分 P 起连播",
	"key.search":          "打开搜索",
	"key.viewLyrics":      "歌词视图",
	"key.viewQueue":       "队列视图",
	"key.viewLibrary":     "音乐库视图",
	"key.viewSearch":      "搜索视图",
	"key.viewAccounts":    "登录视图",
	"key.move":            "上下移动光标",
	"key.reorder":         "移动待播曲目",
	"key.remove":          "移除待播曲目",
	"key.clearQueue":      "清空待播队列",
	"key.help":            "显示 / 隐藏帮助",
	"key.quit":            "保存并退出",
	"footer.hint":         "Space 播放/暂停  n/p 切歌  ←/→ ±5s  +/- 音量  / 搜索  ? 帮助  q 退出",
	"part.remote":         "B 站分 P 连播仅在独立模式下可用",
	"part.select":         "请先选择一个 B 站分 P",
	"toast.parts":         "从这一 P 起连播",
	"toast.liked":         "已添加到喜欢",
	"toast.unliked":       "已取消喜欢",
	"toast.enqueued":      "已加入播放队列",
	"toast.remoteLost":    "与 Mixyun 桌面端断开连接",

	"help.close":            "Esc 关闭",
	"queue.upcoming":        "只能移动或移除待播曲目",
	"lyrics.start":          "/ 搜索歌曲   3 音乐库",
	"key.seek":              "快退 / 快进 5 秒",
	"key.volume":            "调节音量",
	"key.page":              "向前 / 向后翻页",
	"key.ends":              "首行 / 末行",
	"key.tabs":              "切换分类",
	"key.open":              "播放 / 进入",
	"key.back":              "返回 / 取消",
	"search.edit":           "Enter 搜索   Esc 取消   Ctrl+U 清空",
	"search.edit.short":     "Enter 搜索  Esc 取消",
	"search.editKeys":       "← → 移动光标   Home / End 首尾   Del 删除",
	"search.editKeys.short": "← → 移动   Ctrl+U 清空",
	"search.hint.short":     "Enter 播放  Tab 分类  / 编辑",
	"library.hint.short":    "Enter 进入  Tab 分类  Esc 返回",
	"queue.hint.short":      "Enter 播放  K/J 移动  d 移除",
	"footer.hint.short":     "空格 播放  / 搜索  ?  q 退出",
}
