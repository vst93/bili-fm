# mygo 1.0 迁移清单归档（阶段 1 自动迁移输出）

生成时间：2026-12-13
基线：官方 `github.com/egoist/mygo v1.0.0-beta.12`（旧 fork replace 已移除）

## 文件

- `migrate-ui-report.txt`：`go tool mygo migrate-ui -write .` 的完整输出（1412 行）。
  含每个被改写文件的清单，以及无法自动处理、就地插入 `TODO(mygo 1.0)` 的说明。
- `vet-output.txt`：`go tool mygo vet .` 的输出（29 行，受 go vet 每包 10 条错误上限截断）。

## 自动迁移结果

- 自动改写：**179 个文件**
- 遗留人工 TODO：**1232 处**
- 迁移后编译错误：由 3914 行降至 673 行（`go build -gcflags=-e` 口径）

## TODO 类别（按出现次数粗略聚合）

| 类别 | 次数 | 处理方向 |
| --- | ---: | --- |
| 视图只运行一次（"runs once"），状态需信号化 | ~402 | `ui.NewSignal`/`ui.NewMemo`；条件/循环改 `ui.Show`/`ui.For`/`ui.Dynamic` |
| 链式样式方法 → 样式属性（"became an attribute"） | ~352 | `s.Padding(…)/s.Background(…)/s.BorderWidth(…)` 等传入 `.Style(…)` |
| 立即模式读取方法消失（`Hovered/Pressed/Clicked/Dragged/Changed/…`，"is gone"） | ~305 | `s.Hover(…)/s.Pressed(…)` 或 `.OnClick/.OnHover/…` 回调 |
| 条件渲染改 `ui.Show` | 50 | `ui.Show(cond, func(){…})` |
| 动画（"animated value"） | 30 | `ui.Animate`/`ui.AnimateTo`/`ui.Spring`，一次创建 |
| 状态改信号（"keep it in a signal" / "takes a signal"） | 31 | 组件参数从指针改为 `*ui.Signal` |
| `w.Invalidate()` 只重绘不重跑视图 | 4 | 状态写入信号，`c.Post`/`w.Update` 中更新 |

## 待处理文件 Top 10（按提示数）

| 文件 | 提示数 |
| --- | ---: |
| internal/view/drawer.go | 285 |
| internal/view/home.go | 121 |
| internal/view/playerbar_shared.go | 96 |
| internal/view/playerbar.go | 84 |
| internal/view/lyrics.go | 62 |
| internal/view/shell.go | 61 |
| internal/view/modal.go | 56 |
| internal/view/playlist.go | 55 |
| internal/view/mini.go | 50 |
| internal/view/appearance.go | 49 |

## 参考

- 官方迁移指南：`docs/ui/migration.md`（模块目录内，1430 行）
- 本项目迁移方案：`../MYGO_1.0_MIGRATION.md`
- 复查命令：`go tool mygo migrate-ui .`（无 `-write`，应无待处理项后即可删除本文件）
