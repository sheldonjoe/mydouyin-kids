package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// kidTestApp 是开着儿童模式、但不去拉真实 feed 的测试应用。
func kidTestApp(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a, tt := allModesApp(t)
	a.kid.on = true
	a.kid.pinHash = hashPIN("1234")
	a.kid.source = kidCollect
	a.kid.unlocked = true
	a.kidRoot = stub("绘本", 1)
	return a, tt
}

// 儿童模式下只允许抖音和 B 站；切换时留在当前界面、切到另一界面回安全根页。
func TestKidModeSwitchBetweenDouyinAndBili(t *testing.T) {
	a, tt := kidTestApp(t)
	if !a.kidEnabled() {
		t.Fatal("kids mode should be on")
	}

	// 从抖音切到 B 站：开着儿童模式仍可切换。
	tt.Frame()
	if err := tt.Click("切换模式"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("切换到 MyBili"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode != modeBili {
		t.Fatalf("mode after 切换到 MyBili = %v, want modeBili", a.mode)
	}
	if a.bili == nil {
		t.Fatal("B 站 should be initialized")
	}
	if a.bili.root != biliRootDynamic {
		t.Fatalf("B 站 kids root = %v, want 动态", a.bili.root)
	}

	// 儿童模式品牌菜单只给另一个可用界面（此时是抖音），没有其它模式。
	if err := tt.Click("切换模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("切换到 MyDouyin"); !ok {
		t.Fatal("kids brand menu should offer 切换到 MyDouyin")
	}
	for _, other := range []string{"切换到 MyHongguo", "切换到 MyYouTube", "切换到 MyTV"} {
		if _, ok := tt.Find(other); ok {
			t.Fatalf("kids brand menu should not offer %s", other)
		}
	}
	if err := tt.Click("切换到 MyDouyin"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode != modeDouyin {
		t.Fatalf("mode after 切换到 MyDouyin = %v, want modeDouyin", a.mode)
	}
}

func TestKidModeBiliDockOnlyHistoryDynamicMine(t *testing.T) {
	a, _ := kidTestApp(t)
	a.switchMode(modeBili)
	tt := newTester(a)
	tt.Frame()

	for _, want := range []string{"历史", "动态", "我的"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("B 站 kids dock should show %s", want)
		}
	}
	for _, gone := range []string{"首页", "热门", "排行榜", "番剧", "直播"} {
		if _, ok := tt.Find(gone); ok {
			t.Fatalf("B 站 kids dock should not show %s", gone)
		}
	}
}

func TestKidModeModeSwitchRejectsOtherModes(t *testing.T) {
	a, tt := kidTestApp(t)
	for _, m := range []appMode{modeHongguo, modeTikTok, modeYouTube, modeRenren, modeTVBox, modeFanqie} {
		a.kidSwitchMode(m)
		if a.mode != modeDouyin {
			t.Fatalf("kidSwitchMode(%v) changed mode to %v", m, a.mode)
		}
	}
	tt.Frame()
	if err := tt.Click("切换模式"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("切换到 MyBili"); !ok {
		t.Fatal("kids brand menu should offer 切换到 MyBili from Douyin")
	}
	if _, ok := tt.Find("切换到 MyDouyin"); ok {
		t.Fatal("kids brand menu from Douyin should not offer self")
	}
}
