package app

// 儿童绘本模式 (Kids Mode)
// ---------------------------------------------------------------------------
// 一个给孩子看的受限播放器：只显示家长"关注"或"收藏"的作者/视频，其余一切
// （搜索、评论、直播、写操作、其它平台模式）在 UI 和数据两层都被挡住。
//
// 设计原则：
//   1. 默认关闭。打开需要 PIN；关闭、改设置、退出都要 PIN，孩子出不去。
//   2. PIN 只存 SHA-256 摘要，不存明文。
//   3. 白名单以"作者"为单位：抖音用 sec_uid，B 站用 mid。家长在正常的
//      MyDouyin 里关注/收藏好的账号，就是孩子的可见范围。
//   4. 数据层过滤是主防线，UI 裁剪是辅助。即使有快捷键或隐藏入口，
//      视频也要先过白名单才会进入播放列表。

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"douyin/internal/dy"
	"github.com/egoist/mygo/ui"
)

// kidSource 是白名单数据源。
type kidSource string

const (
	kidCollect kidSource = "collect" // 只看收藏的视频（默认，最干净）
	kidFollow  kidSource = "follow"  // 只看关注作者发的视频
)

// kidState 是儿童模式的运行时状态，不由 settings.json 直接反序列化。
type kidState struct {
	on       bool   // 儿童模式是否在生效
	pinHash  string // PIN 的 SHA-256 十六进制摘要
	source   kidSource
	unlocked bool // 本次会话家长是否已解锁（输对 PIN 后为 true）

	// 白名单作者集合。nil 表示还没建立；建立后只读。
	// 抖音: sec_uid；B 站: mid 的字符串形式。
	mu       sync.RWMutex
	dyAuthors   map[string]bool
	biliAuthors map[int64]bool

	// 家长锁弹窗状态
	dialog     bool
	pinInput   string
	pinErr     string
	pinPurpose string     // "exit" | "settings"
	pinBox     ui.Handle  // PIN 输入框句柄
	pinDraft   string     // 设置页里输入的新 PIN
	pinDone    func(bool) // PIN 校验完成后的回调
}

// normalizeKidPIN 只保留数字并限制 4-6 位。
func normalizeKidPIN(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	v := b.String()
	if len(v) > 6 {
		v = v[:6]
	}
	return v
}

// hashPIN 返回 PIN 的 SHA-256 摘要。空 PIN 返回空串（表示未设置）。
func hashPIN(pin string) string {
	if pin == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(pin))
	return hex.EncodeToString(sum[:])
}

// validPIN 校验 PIN 格式：4-6 位数字。
func validPIN(pin string) bool {
	return len(pin) >= 4 && len(pin) <= 6 && normalizeKidPIN(pin) == pin
}

// kidEnabled 报告儿童模式是否生效。
func (a *app) kidEnabled() bool {
	return a != nil && a.kid.on
}

// kidModeAllowed 报告 m 是不是儿童模式允许使用的界面。
// 只开放抖音和 B 站两个界面；其余界面在儿童模式一律不出现。
func kidModeAllowed(m appMode) bool {
	return m == modeDouyin || m == modeBili
}

// kidOtherMode 返回儿童模式下另一个可切换的界面。
func kidOtherMode(m appMode) appMode {
	if m == modeBili {
		return modeDouyin
	}
	return modeBili
}

// kidUnlocked 报告本次会话家长是否已解锁。
func (a *app) kidUnlocked() bool {
	return a.kid.on && a.kid.unlocked
}

// kidConfigure 由 loadSettings 调用，把持久化的配置装进运行时状态。
// 未设置 PIN 时儿童模式不生效——防止没有密码锁就被困住。
func (a *app) kidConfigure(on bool, pinHash, source string) {
	a.kid.pinHash = pinHash
	a.kid.source = kidSource(source)
	if a.kid.source != kidCollect && a.kid.source != kidFollow {
		a.kid.source = kidCollect
	}
	// 没有 PIN 就不能开儿童模式。
	a.kid.on = on && pinHash != ""
	if !a.kid.on {
		a.kid.unlocked = false
	}
}

// kidPINSet 报告是否已设置 PIN。
func (a *app) kidPINSet() bool {
	return a.kid.pinHash != ""
}

// kidCheckPIN 校验输入的 PIN 是否匹配。
func (a *app) kidCheckPIN(pin string) bool {
	return a.kid.pinHash != "" && hashPIN(normalizeKidPIN(pin)) == a.kid.pinHash
}

// kidSetPIN 设置新 PIN（存摘要）。
func (a *app) kidSetPIN(pin string) error {
	p := normalizeKidPIN(pin)
	if !validPIN(p) {
		return fmt.Errorf("PIN 需要 4-6 位数字")
	}
	a.kid.pinHash = hashPIN(p)
	return nil
}

// kidBuildAuthors 从当前登录账号的关注/收藏建立白名单作者集合。
// 抖音: 关注列表 a.follows 的 SecUID；收藏列表需逐个视频取 AuthorID。
// 这里先建关注集合；收藏的作者集合在视频进入时增量补充。
func (a *app) kidBuildAuthors() {
	a.kid.mu.Lock()
	defer a.kid.mu.Unlock()
	a.kid.dyAuthors = map[string]bool{}
	for _, u := range a.follows {
		if u.ID != "" { // User.ID is the sec_uid
			a.kid.dyAuthors[u.ID] = true
		}
	}
}

// kidAllowDY 报告一个抖音作者是否在白名单。
// 关注模式下只认关注集合；收藏模式下，收藏流里的视频本身就是白名单，
// 由 kidWrapCollected 直接放行，这里只用于关注流的二次确认。
func (a *app) kidAllowDY(secUID string) bool {
	if !a.kidEnabled() || secUID == "" {
		return false
	}
	a.kid.mu.RLock()
	defer a.kid.mu.RUnlock()
	return a.kid.dyAuthors[secUID]
}

// kidAddDYAuthor 把一个作者加入白名单（收藏流里出现的作者）。
func (a *app) kidAddDYAuthor(secUID string) {
	if secUID == "" {
		return
	}
	a.kid.mu.Lock()
	defer a.kid.mu.Unlock()
	if a.kid.dyAuthors == nil {
		a.kid.dyAuthors = map[string]bool{}
	}
	a.kid.dyAuthors[secUID] = true
}

// kidAllowBili 报告一个 B 站 UP 主是否在白名单。
func (a *app) kidAllowBili(mid int64) bool {
	if !a.kidEnabled() || mid == 0 {
		return false
	}
	a.kid.mu.RLock()
	defer a.kid.mu.RUnlock()
	return a.kid.biliAuthors[mid]
}

// kidAddBiliAuthor 把一个 UP 主加入白名单。
func (a *app) kidAddBiliAuthor(mid int64) {
	if mid == 0 {
		return
	}
	a.kid.mu.Lock()
	defer a.kid.mu.Unlock()
	if a.kid.biliAuthors == nil {
		a.kid.biliAuthors = map[int64]bool{}
	}
	a.kid.biliAuthors[mid] = true
}

// kidWrapFeed 包装抖音的 Pager，在儿童模式下只放行白名单作者的非直播视频。
// 源是关注流时按关注白名单过滤；源是收藏流时收藏本身即白名单，直接放行
// （同时把作者记进白名单，供作者页等二次入口判定）。
func (a *app) kidWrapFeed(src dy.Pager[dy.Video], fromFollow bool) dy.Pager[dy.Video] {
	if !a.kidEnabled() {
		return src
	}
	return func() ([]dy.Video, error) {
		for {
			vs, err := src()
			if err != nil || len(vs) == 0 {
				return nil, err
			}
			out := make([]dy.Video, 0, len(vs))
			for _, v := range vs {
				if v.Live != nil || v.Ad { // 直播和广告永远不给孩子看
					continue
				}
				if a.kid.source == kidFollow {
					if a.kidAllowDY(v.AuthorID) || a.kidAllowDY(v.AuthorUID) {
						out = append(out, v)
					}
				} else {
					// 收藏流：视频在收藏里就是家长挑过的；顺带记住作者。
					a.kidAddDYAuthor(v.AuthorID)
					a.kidAddDYAuthor(v.AuthorUID)
					out = append(out, v)
				}
			}
			if len(out) > 0 {
				return out, nil
			}
			// 整页都被过滤掉，继续读下一页，避免空页被当成结束。
		}
	}
}

// kidReset 关闭儿童模式时清空白名单与解锁态。
func (a *app) kidReset() {
	a.kid.on = false
	a.kid.unlocked = false
	a.kid.dialog = false
	a.kid.mu.Lock()
	a.kid.dyAuthors = nil
	a.kid.biliAuthors = nil
	a.kid.mu.Unlock()
}

// kidInit 在 loadSettings 之后、页面组装之前调用。儿童模式生效时：
//   - 把关注页换成经过白名单过滤的 feed；
//   - 建立收藏根页（收藏本身即白名单）；
//   - 预建关注作者白名单（登录态在 Run 里稍后才 fully load，这里尽力而为，
//     refreshFollows 后会在 platform.go 再补一次）。
func (a *app) kidInit() {
	if !a.kidEnabled() {
		return
	}
	a.kidBuildAuthors()

	// 关注流：只放行白名单作者。
	if a.follow != nil {
		a.follow = a.followPage(func() dy.Pager[dy.Video] {
			return a.kidWrapFeed(a.c.FollowFeed(), true)
		})
	}

	// 收藏根页：收藏里的视频都是家长挑过的。
	a.kidRoot = &page{
		title:   "绘本",
		grid:    true,
		next:    a.kidWrapFeed(a.c.Collected(), false),
		restart: func() dy.Pager[dy.Video] { return a.kidWrapFeed(a.c.Collected(), false) },
		covers:  portraitCovers,
	}

	// 默认数据源决定启动根页。
	if a.kid.source == kidFollow && a.follow != nil {
		a.kidRoot = a.follow
		a.kidRoot.title = "绘本"
	}
}

// kidLaunchRoot 返回儿童模式的启动根页。
func (a *app) kidLaunchRoot() *page {
	if a.kidEnabled() && a.kidRoot != nil {
		return a.kidRoot
	}
	return nil
}

// kidRefreshAuthors 在关注列表刷新后重建白名单（由 platform.go 调用）。
func (a *app) kidRefreshAuthors() {
	if a.kidEnabled() {
		a.kidBuildAuthors()
	}
}

// kidEnable 打开儿童模式：重建根页并留在当前界面。
// 在 MyDouyin 打开就留在抖音，在 MyBili 打开就留在 B 站；
// 之后仍可用品牌菜单在两者之间来回切换。
func (a *app) kidEnable() {
	if !a.kidPINSet() {
		a.toast = "请先设置 PIN"
		return
	}
	a.kid.on = true
	a.kid.unlocked = true // 刚开启时家长在场
	a.kidInit()
	if !kidModeAllowed(a.mode) {
		a.switchMode(modeDouyin)
	}
	a.kidRefreshRoot()
	a.toast = "儿童模式已开启"
	a.saveSettings()
}

// kidDisable 关闭儿童模式（须先通过 PIN）。
func (a *app) kidDisable() {
	a.kidReset()
	a.refresh(a.cur())
	a.toast = "儿童模式已关闭"
	a.saveSettings()
}

// kidRefreshRoot 把当前界面回到儿童模式的安全根页：
// 抖音回绘本（白名单 feed），B 站回动态（只看关注 UP 主）。
func (a *app) kidRefreshRoot() {
	if !a.kidEnabled() {
		return
	}
	switch a.mode {
	case modeDouyin:
		if p := a.kidLaunchRoot(); p != nil {
			a.root(p)
		}
	case modeBili:
		a.biliSelectRoot(biliRootDynamic)
	}
}

// kidSwitchMode 在儿童模式下切换界面。只允许在抖音和 B 站之间切换，
// 其它界面一律忽略；切换后回到该界面的儿童安全根页。
func (a *app) kidSwitchMode(next appMode) {
	if !a.kidEnabled() || !kidModeAllowed(next) {
		return
	}
	if next != a.mode {
		a.switchMode(next)
	}
	a.kidRefreshRoot()
	switch next {
	case modeDouyin:
		a.toast = "已切换到 MyDouyin 绘本"
	case modeBili:
		a.toast = "已切换到 MyBili 动态"
	}
}

// kidBeginUnlock 弹出 PIN 校验框。purpose 用于提示文案，done 在校验后回调。
func (a *app) kidBeginUnlock(purpose string, done func(bool)) {
	a.kid.dialog = true
	a.kid.pinInput = ""
	a.kid.pinErr = ""
	a.kid.pinPurpose = purpose
	a.kid.pinDone = done
}

// kidSubmitPIN 校验弹窗里输入的 PIN，成功则解锁并回调。
func (a *app) kidSubmitPIN() {
	if !a.kidCheckPIN(a.kid.pinInput) {
		a.kid.pinErr = "PIN 不正确"
		return
	}
	a.kid.dialog = false
	a.kid.unlocked = true
	a.kid.pinErr = ""
	done := a.kid.pinDone
	a.kid.pinDone = nil
	if done != nil {
		done(true)
	}
}

// kidPinDialog 渲染家长锁 PIN 弹窗。在 view() 的覆盖层里调用。
func (a *app) kidPinDialog(c *ui.Context) {
	if !a.kid.dialog {
		return
	}
	_, winH := c.Size()
	title, tip := "家长验证", "退出儿童模式或进入设置需要输入 PIN"
	if a.kid.pinPurpose == "settings" {
		title, tip = "家长验证", "进入设置需要输入 PIN"
	}
	ui.DialogBase(c.Key("kid-pin-dialog"), &a.kid.dialog, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.55))
		panel.Width(360).MaxHeight(winH - 32).Radius(16).Padding(22).Gap(12).
			Background(pal.popover).Border(1, pal.popoverBd).Label(tl(title))
		ui.Text(c, tl(title)).FontSize(17).FontWeight(700).TextColor(pal.strong)
		ui.Text(c, tl(tip)).FontSize(12).TextColor(pal.muted)
		in := ui.TextInputBase(c.Key("kid-pin-input"), &a.kid.pinInput).Bind(&a.kid.pinBox).Grow(1).MinWidth(0).
			Height(38).FontSize(15).Password().Placeholder(tl("输入 PIN")).Label(tl("PIN"))
		if a.kid.pinErr != "" {
			ui.Text(c, tl(a.kid.pinErr)).FontSize(12).TextColor(pal.accent)
		}
		ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
			if ui.Button(c.Key("kid-pin-cancel"), tl("取消")).Clicked() {
				a.kid.dialog = false
				a.kid.pinDone = nil
			}
			if ok := ui.Button(c.Key("kid-pin-ok"), tl("确定")).Clicked(); ok || in.Submitted() {
				a.kidSubmitPIN()
			}
		})
	})
}

// dockKids 是儿童模式的侧栏：绘本 + 历史 + 下载列表 + 本地。
// 搜索、评论、直播、其它模式都不出现；这些入口只从家长账号自己的数据读。
func (a *app) dockKids(c *ui.Context, h float32, p *page) {
	rows, divs := 0, 0
	if p != nil {
		rows++
	}
	rows += 2 // 历史, 下载列表
	hasLocal := a.lv.page != nil
	if hasLocal {
		rows++
	}
	dock, look := a.dockFrame(c, "kid-dock", h, rows, divs)
	dock.Children(func() {
		root := a.pages[0]
		if p != nil && dockRow(c, "dock:kid", iconFollow, tl("绘本"), p == root, pal.strong, look, "") {
			if p != root {
				a.root(p)
			}
		}
		if dockRow(c, "dock:hist", iconHistory, tl("历史"), a.hubUI.open, pal.strong, look, "") {
			a.openHubHistory()
		}
		if dockRow(c, "dock:downloads", iconDownload, tl("下载列表"), a.dl.open, pal.strong, look, "") {
			a.dl.open = true
		}
		if hasLocal && dockRow(c, "dock:local", iconFolder, tl("本地"), a.lv.page == root, pal.strong, look, "") {
			a.root(a.lv.page)
		}
	})
}

// kidBrandMenu 是儿童模式下左上角品牌菜单的精简版：
// 允许在 MyDouyin 与 MyBili 之间切换，另有家长设置和退出。
func (a *app) kidBrandMenu(c *ui.Context) {
	item := func(key, label, sub string, icon *ui.SVG, onClick func()) {
		b := ui.ButtonBase(c.Key(key)).Row().Padding(9, 10).Gap(10).Radius(10).
			AlignItems(ui.Center).FocusRing(false).Label(tl(label))
		if b.Hovered() {
			b.Background(pal.hover)
		}
		b.Children(func() {
			ui.Box(c).Size(28, 28).Center().Children(func() { ui.Icon(c, icon).Size(18, 18).TextColor(pal.text) })
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, tl(label)).FontSize(13).FontWeight(600).TextColor(pal.text).SingleLine()
				ui.Text(c, tl(sub)).FontSize(11.5).TextColor(pal.muted).SingleLine()
			})
		})
		if b.Clicked() {
			onClick()
		}
	}
	// 另一个可切换的界面：抖音 ↔ B 站。
	other := kidOtherMode(a.mode)
	switch other {
	case modeDouyin:
		item("kid-to-douyin", "切换到 MyDouyin", "看抖音绘本，只显示家长选好的视频", iconFollow, func() {
			a.brandMenuOpen = false
			a.kidSwitchMode(modeDouyin)
		})
	case modeBili:
		item("kid-to-bili", "切换到 MyBili", "看 B 站动态，只显示关注的 UP 主", iconCompass, func() {
			a.brandMenuOpen = false
			a.kidSwitchMode(modeBili)
		})
	}
	ui.Box(c).Height(1).Margin(2, 6).Background(pal.hairline)
	item("kid-settings", "家长设置", "需要 PIN，可设置可见范围和退出儿童模式", iconSettings, func() {
		a.brandMenuOpen = false
		a.requestSettings()
	})
	item("kid-quit", "退出", "关闭程序，需要 PIN", iconLogout, func() {
		a.brandMenuOpen = false
		a.quit()
	})
}

// kidBlockedAction 报告一个快捷键动作在儿童模式下是否要禁用。
// 播放控制保留；一切写操作、跳转、模式切换、下载都禁用。
func kidBlockedAction(id keyActionID) bool {
	switch id {
	case actPlayPause, actSeekBack, actSeekForward, actClear, actFullscreen, actTheater,
		actVolumeUp, actVolumeDown, actSpeedUp, actSpeedDown, actSpeedReset,
		actAutoNext, actDanmaku, actRotateVideo, actResetRotation, actBoss:
		return false
	default:
		return true
	}
}

// kidWrapSearch 包装搜索结果：只放行已在白名单里的作者，绝不把搜索到的
// 新作者加入白名单（否则孩子搜一下就能看任意视频）。
func (a *app) kidWrapSearch(src dy.Pager[dy.Video]) dy.Pager[dy.Video] {
	if !a.kidEnabled() {
		return src
	}
	return func() ([]dy.Video, error) {
		for {
			vs, err := src()
			if err != nil || len(vs) == 0 {
				return nil, err
			}
			out := make([]dy.Video, 0, len(vs))
			for _, v := range vs {
				if v.Live != nil || v.Ad {
					continue
				}
				if a.kidAllowDY(v.AuthorID) || a.kidAllowDY(v.AuthorUID) {
					out = append(out, v)
				}
			}
			if len(out) > 0 {
				return out, nil
			}
		}
	}
}
