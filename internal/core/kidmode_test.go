package core

import (
	"net/http"
	"testing"

	"douyin/internal/bili"
	"douyin/internal/dy"
)

// 儿童模式下 B 站只留 动态 + 我的：首页/热门/番剧/直播 必须全部消失，
// 否则孩子仍能从侧栏点进推荐、排行榜、追番和直播。
func TestBiliKidChannels(t *testing.T) {
	all := []ChannelTab{
		{ID: biliChHome, Title: "首页"},
		{ID: biliChDynamic, Title: "动态"},
		{ID: biliChHot, Title: "热门"},
		{ID: biliChPGC, Title: "番剧"},
		{ID: biliChLive, Title: "直播"},
		{ID: biliChMine, Title: "我的"},
	}
	got := biliKidChannels(all, true)
	want := []string{biliChDynamic, biliChMine}
	if len(got) != len(want) {
		t.Fatalf("kid channels = %v, want %v", ids(got), want)
	}
	for i := range want {
		if got[i].ID != want[i] {
			t.Fatalf("kid channels = %v, want %v", ids(got), want)
		}
	}
	if n := len(biliKidChannels(all, false)); n != len(all) {
		t.Fatalf("non-kid channels = %d, want %d", n, len(all))
	}
}

func ids(cs []ChannelTab) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

// 抖音关注流会混进推荐视频：只放行白名单作者，跳过直播和广告；
// 整页都被过滤掉时继续读下一页，不能把空页当成列表结束。
func TestKidFilterAuthors(t *testing.T) {
	allowed := map[string]bool{"a1": true, "uid1": true}
	pages := [][]dy.Video{
		{{ID: "x1", AuthorID: "stranger"}, {ID: "live", Live: &dy.Live{}}, {ID: "ad", AuthorID: "a1", Ad: true}},
		{{ID: "v1", AuthorID: "a1"}, {ID: "v2", AuthorUID: "uid1"}, {ID: "v3", AuthorID: "stranger2"}},
	}
	i := 0
	src := func() ([]dy.Video, error) {
		if i >= len(pages) {
			return nil, nil
		}
		p := pages[i]
		i++
		return p, nil
	}
	got, err := kidFilterAuthors(src, allowed)()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"v1", "v2"}
	if len(got) != len(want) {
		t.Fatalf("filtered = %v, want %v", videoIDs(got), want)
	}
	for j := range want {
		if got[j].ID != want[j] {
			t.Fatalf("filtered = %v, want %v", videoIDs(got), want)
		}
	}
}

func videoIDs(vs []dy.Video) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.ID)
	}
	return out
}

// 端到端：打开儿童模式后，/modes/bili/channels 只剩 动态 + 我的，
// 确保 Channels 真的接上了裁剪逻辑，而不是只有纯函数对。
func TestBiliChannelsHideNonKidEntries(t *testing.T) {
	swap(t, &newBiliService, func(bili.Config) tvBiliService { return &fakeBili{} })
	c := startCore(t, Config{})
	read := func() []ChannelTab {
		var out struct {
			Channels []ChannelTab `json:"channels"`
		}
		if code := call(t, c, "GET", "/api/v1/modes/bili/channels", nil, &out); code != http.StatusOK {
			t.Fatalf("channels: HTTP %d", code)
		}
		return out.Channels
	}

	if got := len(read()); got != 6 {
		t.Fatalf("before kid mode, bili channels = %d, want 6", got)
	}
	pin := hashKidPIN("1234")
	if code := call(t, c, "PUT", "/api/v1/settings", map[string]any{"kidMode": true, "kidPin": pin}, nil); code != http.StatusOK {
		t.Fatalf("settings: HTTP %d", code)
	}
	got := ids(read())
	want := []string{biliChDynamic, biliChMine}
	if len(got) != len(want) {
		t.Fatalf("kid mode bili channels = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("kid mode bili channels = %v, want %v", got, want)
		}
	}
}

