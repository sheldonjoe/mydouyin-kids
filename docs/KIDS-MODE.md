# 儿童绘本模式 · 技术说明

> 目标：让孩子只能看到家长审核过的内容，且**无法自行退出或绕开**。
> 设计口径：数据层过滤是主防线，界面裁剪是辅助，PIN 是最后一道门。

## 1. 数据模型

设置项（`internal/app/settings.go`、`internal/core/settings.go`，两端同名同义）：

| 字段 | JSON 键 | 说明 |
| --- | --- | --- |
| `KidMode` | `kidMode` | 是否开启儿童模式 |
| `KidPIN` | `kidPin` | PIN 的 SHA-256 十六进制摘要，**不存明文** |
| `KidSource` | `kidSource` | 白名单来源：`collect`（默认）或 `follow` |

判定函数 `kidOn(s)`（core）与 `kidEnabled()`（app）等价于
`KidMode && KidPIN != ""`——只开开关不设 PIN 不生效，避免误开锁死。

PIN 规则：`normalizeKidPIN` 只保留数字并限制 4~6 位；`hashPIN` 输出
`sha256.hex(input)`；校验只比对摘要（`kidCheckPIN`）。桌面端解锁状态存在
`kidState.unlocked`，只在当前会话有效，重启归零。

## 2. 白名单

作者标识：抖音 `sec_uid`（兼容 `AuthorID` / `AuthorUID`），B 站 `mid`（int64）。

构建来源：

- `follow`：家长关注列表（抖音 `Following(selfID)` 全量翻页；B 站关注 UP 主）；
- `collect`：家长收藏的视频作者（抖音 `Collected()`；B 站收藏夹）。

抖音内核侧把两者合并成一个 `map[string]bool`，由
`kidAllowedAuthorsCached()` 提供，TTL 5 分钟（`kidAllowedMu` / `kidAllowedAt`）。
理由：构建集合要翻完关注列表和收藏列表，逐页重建代价太高；5 分钟内关注变化
可容忍。

## 3. 过滤管线

```
入口 ──► 频道裁剪（Channels）──► Feed/Search ──► kidFilterAuthors ──► 播放列表
                                        └─ 非白名单作者 / 直播 / 广告 → 跳过
                                        └─ 整页被过滤空 → 继续翻页
```

- `kidFilterAuthors(src dy.Pager[dy.Video], allowed map[string]bool)`：
  逐条判断 `allowed[v.AuthorID] || allowed[v.AuthorUID]`，同时跳过 `v.Live != nil`
  与 `v.Ad`；若某页过滤后为空且仍有下一页，则继续拉取，直到拿到内容或翻完。
  这样孩子不会看到空白页，也不会因为"翻页"而多一次机会。
- 抖音 `Feed`：`""` / `recommend` / `follow` 三个分支套过滤；
  `Search` 同样套过滤，且**不写回**白名单。
- 哔哩哔哩 `biliKidChannels`：仅保留 `dynamic`、`mine`；
  `Feed` 对 `home` / `hot` / `pgc` / `live` 直接 `errNotFound`，
  即使旧界面或直接调接口也拿不到内容。

## 4. 界面规则

桌面端（`internal/app/kidmode.go`）：

- `dockKids`：侧栏仅「绘本 / 历史 / 下载列表 / 本地」。
- `kidBrandMenu`：品牌菜单仅「切换 MY抖音 ⇄ MY哔哩」「家长设置」「退出」。
- `kidBlockedAction`：白名单式放行——只有 `actPlayPause`、`actSeek*`、`actVolume*`、
  `actSpeed*`、`actAutoNext`、`actDanmaku`、`actRotate*`、`actResetRotation`、
  `actClear`、`actFullscreen`、`actTheater`、`actBoss` 放行，其余（点赞、评论、
  发布、关注、切换源等）一律拦截。
- 进设置、退出应用均触发 `kidBeginUnlock`，弹 PIN 框。
- `kidSwitchMode`：只允许在抖音与哔哩哔哩之间切换。

安卓端（`tv/android/.../ui`）：

- `Rail.kt`：儿童模式隐藏「搜索」「手机扫码助手」「桌面伴侣」；模式胶囊保留，
  可双向切换。
- `AppRoot.kt` 的 `ModePickerOverlay`：儿童模式下只列 `Mode.DOUYIN`、`Mode.BILI`。
- `KidPinDialog.kt`：`Dialog` + TV 主题的 `PillButton` 数字键盘，供遥控器与触屏共用。
- `AppViewModel.kt`：`kidEnabled()`、`kidAskPin()`、进设置前的 PIN 校验。

## 5. 威胁模型（明确不防什么）

防：

- 孩子按返回键 / 点图标逃出儿童模式 → 退出与进设置都要 PIN；
- 孩子用搜索找新内容 → 搜索本身被白名单过滤，且不扩充白名单；
- 孩子点赞、评论、发布、关注 → 写操作被拦截；
- 孩子切到红果 / YouTube / TVBox → 模式切换器只列两个源。

不防：

- 家长自己解锁后忘记关；
- 卸载重装（会清空 PIN，但也会清空登录态，需要家长重新配置）；
- 系统级投屏、录屏、其它 App；
- 内容本身的适宜性——白名单只保证"是家长选的人"，不保证"每条都适合孩子"。
  这是刻意取舍：引入审核模型会误伤正常绘本。

## 6. 测试

| 测试 | 覆盖 |
| --- | --- |
| `TestBiliKidChannels` | 频道裁剪只留 dynamic + mine |
| `TestKidFilterAuthors` | 白名单过滤、直播/广告跳过、整页空继续翻页 |
| `TestBiliChannelsHideNonKidEntries` | 端到端：PUT settings 开儿童模式 → GET `/modes/bili/channels` 只剩两项 |
| `internal/app/kidmode_test.go` | 桌面端状态机：PIN 设置/校验、开关、模式切换 |

运行：

```bash
go test ./internal/core/ -run 'Kid|Bili' -v
go test ./internal/app/ -run 'Kid' -v
```

## 7. 已知限制

- 白名单只增不减：新关注自动生效，移除需取消关注 / 取消收藏。
- 依赖登录态；cookie 过期后白名单为空，需家长重新登录。
- B 站内容来自家长账号关注的 UP 主；未登录时只剩「我的」里的历史。
- 「历史 / 继续观看」保留（可再收紧）。
- 不做时长管控、不做内容审核模型。
