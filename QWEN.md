# QWEN.md

本文件为在此仓库中工作的 AI 助手提供指导上下文。

## 项目概述

**govr** 是一个用 Go 编写的 SteamVR 小游戏：玩家从程序化生成的「奇幻王城广场」出发，穿过六段各有机制的空中关卡（跳跃 → 蹦床 → 二段跳 → 冲刺长跳 → 滑翔下降 → 加速环），通关后解锁南门的玻璃过山车；草地上还有可驾驶的摩托车和可骑乘的马匹。没有头显时自动回退到桌面预览模式，方便开发与截图。

核心特点：

- **单一可执行文件**：SteamVR action manifest、手柄绑定、中文字体子集全部 `go:embed` 内嵌，运行时无任何外部资源文件。
- **零第三方美术资源**：场景（广场、城墙、山谷、六关、过山车、车辆、马匹、动物）全部由代码生成几何；音效由代码合成 PCM（OpenAL）；天边山水是启动时用代码画的等距柱状全景贴图。
- **双渲染路径**：同一套渲染代码，VR 下每眼渲染到独立 OpenGL 纹理并提交给 SteamVR compositor；桌面下输出到 GLFW 窗口（跟随玩家视角或 `-orbit` 环绕相机）。

技术栈：

- Go 1.27+（go.mod 声明 `go 1.27.3`），模块名 `govr`
- 依赖：`github.com/go-gl/glfw/v3.3/glfw`（窗口/输入）、`github.com/go-gl/mathgl/mgl32`（数学）、`golang.org/x/image`（字体栅格化）
- OpenVR（`libopenvr_api.so` + `/usr/include/openvr/`）经 cgo C++ shim 封装
- OpenGL 4.1 core，经 `internal/gl` 薄 cgo 封装（GLEW），着色器内联在 Go 源码里
- OpenAL（`libopenal` + `AL/al.h`）程序化音效；打不开设备时自动静音运行
- 无外部图形框架、无游戏引擎

## 构建与运行

### 系统依赖

```bash
# Debian/Ubuntu 参考
sudo apt install libglew-dev libgl1-mesa-dev libx11-dev libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev libopenal-dev
# 另需 openvr（Arch 的 openvr 包，头文件在 /usr/include/openvr/）
```

### 常用命令（Makefile）

```bash
make build        # go build -o bin/govr ./cmd/govr（带体积优化 flags）
make run          # 构建并运行（有头显进 VR，否则桌面预览）
make desktop      # 强制桌面预览模式
make shot         # -orbit 渲染 40 帧写出 docs/overview.png
make test         # go test ./...
make vet          # go vet ./...
make tidy         # go mod tidy
make clean        # rm -rf bin
make font         # 改了招牌文案后重新生成字体子集（需 python3-fonttools）
make frame        # Steam Frame（ARM64 SteamOS）交叉编译 → bin/govr-frame
make appimage     # 打 Linux amd64/arm64 AppImage → dist/（需 mksquashfs）
```

直接构建：`go build -o bin/govr ./cmd/govr`。

### 常用调试参数

| 参数 | 说明 |
| --- | --- |
| `-desktop` | 跳过 VR，只用桌面窗口 |
| `-level N` (1–6) | 直接从第 N 关开始并解锁对应技能，单关调试用 |
| `-scene plaza\|void` | 广场背景或网格虚空 |
| `-orbit` | 桌面环绕预览相机（不跟随玩家） |
| `-screenshot <path>` / `-frames N` | 渲染 N 帧后写 PNG 退出 |
| `-eye-shot <prefix>` | 写出首帧左右眼纹理，无头盔时检查 VR 画面 |
| `-eye-scale` / `-msaa` / `-win-msaa` | 眼纹理缩放、每眼 MSAA、窗口帧缓冲 MSAA |
| `-vr-debug` | 每秒打印手柄原始输入 |
| `-coaster` / `-coaster-at N` / `-bike` / `-horse` | 各载具的直接出生点调试 |

### ARM64 / AppImage / 部署

- `make frame` 需要 `aarch64-linux-gnu-gcc` 工具链和用户态 sysroot（默认 `~/.local/aarch64-sysroot`，`make frame SYS_ARM64=/path` 可换）。sysroot 的搭建步骤（Arch Linux ARM 包 + 自编译 `libopenvr_api.so`）见 README「构建与运行」一节。
- `scripts/frame-env.sh` 负责设置 cgo 的 include/lib/pkg-config 路径，并给二进制加 RUNPATH `$ORIGIN:/opt/steamvr/bin/linuxarm64`——头显上 SteamVR 自带的 OpenVR 客户端从后者找到，无需随二进制附带客户端库。
- `make release` 产出 `dist/govr-linux-arm64`（纯二进制）+ `dist/govr-linux-arm64.AppImage`。arm64 包只内嵌 `libopenal.so.1`（取自 `~/.local/frame-libs`，即从设备拷出的库；构建脚本用 objdump 校验其 glibc 符号不超过设备的 `GLIBC_2.39`），GLEW/libstdc++/GL/X11 用主机的，OpenVR 客户端不内嵌。amd64 桌面包仍内嵌 OpenVR 客户端作无 SteamVR 环境的回退（AppRun 优先系统版本）。
- AppImage runtime 用 AppImage type2-runtime（静态打包 squashfuse/FUSE，缓存在 `~/.cache/govr-appimage`），在只有 FUSE 3 的 SteamOS 上原生挂载，不再需要 `--appimage-extract-and-run`；`SOURCE_DATE_EPOCH` 固定时间戳保证可复现构建。
- `make deploy` 把 AppImage 以发布名上传到 Steam Frame 头显（`FRAME_HOST` 默认 `frame`、`FRAME_DIR` 默认 `Games/govr`），先停掉运行中的副本，再装 hicolor 图标与 `~/.local/share/applications/govr.desktop`，最后两端 sha256 核对。**它会覆盖头显文件并杀掉运行中的进程——只在用户明确要求部署时执行。**
- arm64 上桌面窗口默认帧缓冲 MSAA 为 0（`defaultWindowMSAA()`）：Steam Frame 的 GLX 走 zink，MSAA 开启时 `glfwSwapBuffers` 会 SIGSEGV。

## 代码结构

```
cmd/govr/          程序入口：窗口、主循环、玩家物理、关卡状态机、VR/桌面两条渲染路径
  main.go          ~2550 行：app 结构体、主循环、玩家运动（跳跃/二段跳/冲刺/滑翔）、关卡传送状态机
  bike.go          摩托车驾驶（上车、转向侧倾、撞击人车分离、涉水）
  horse.go         马群 AI（吃草/漫游/小跑/休息）与骑乘
  actions.go       VR action 读取封装
  level_test.go    关卡可通关性的物理仿真测试（~1450 行，见下文）
internal/vr/       OpenVR C++ shim（vr.h/vr.cpp）+ Go 包装：初始化、位姿、投影、提交、手柄
internal/audio/    程序化音效：Go 合成 PCM（synth.go），C 只做 OpenAL 设备/缓冲/声源（openal.c）
internal/font/     内嵌思源黑体子集的纯 Go 排版与栅格化（golang.org/x/image）
internal/gfx/      渲染器：场景着色器（renderer.go）、烟花粒子（fireworks.go）、水花（splash.go）
internal/gl/       OpenGL 4.1 core 的薄 cgo 封装（gl.go + glshim.c，GLEW）
internal/scene/    程序化场景几何：广场（plaza.go）、山谷地形（terrain.go）、全景天穹（panorama.go）、
                   六关（level.go/trampoline.go/steps.go/longjump.go/glide.go/rings.go）、
                   过山车（coaster.go）、马/动物/摩托车/旗帜等道具
config/            SteamVR action manifest 与手柄绑定（go:embed，运行期解包到临时目录）
scripts/           frame-env.sh（ARM64 交叉编译环境）、build-appimage.sh
docs/overview.png  README 总览图（make shot 生成）
packaging/         AppImage 打包资源
```

## 关键架构点

- **玩家即 rig**：场景/关卡几何固定在世界坐标里，移动的是玩家（`app.rigPos` 等）。关卡几何与碰撞数据由 `internal/scene` 的同一组尺寸生成（`scene.Platforms`），改关卡尺寸时渲染和碰撞自动一致。
- **关卡状态机**：`app.course` 记录当前关卡号；技能解锁靠 `hasAirJump` / `hasDash` / `hasGlide` 检查 `course >= 3 / 4 / 5`。六关按顺序传送（`updateWarp`），通关第六关解锁玻璃过山车。
- **关卡摆放**：各关在原点朝北编写，由 `courseFrame`（yaw + 平移）旋转摆到广场四周。第 2 关朝东、第 3 关朝南等，见 `internal/scene/level.go` 的 `plazaLevel`。
- **OpenVR 矩阵**：OpenVR 返回行主序矩阵，必须转置/展开成列主序才能给 OpenGL/mgl32（`mat34`、`transpose4`）。这是排障表里「单眼纹理全黑」的常见原因。
- **VR 输入**：action API 同时读组合态与左右手状态按 OR 合并，每帧只在 `updateFromController` 采样一次；右摇杆是 snap turn（每推 30°，回中才能转下一格）。
- **字体**：招牌文字用 `make font` 从思源黑体切子集内嵌；**改了招牌文案必须重新 `make font`**，否则新字不在子集里渲染不出来。
- **确定性**：随机数用固定种子（`rand.New(rand.NewSource(20261116))`），地形/植被/全景按固定种子程序化生成，保证每次运行一致、测试可复现。
- **地形站立**：`scene.ValleyTop(x, z)` 暴露谷地高度给 `app.groundAt`，掉出平台会落在草地上；Y 键返回最近站过的起点（`tryReturnToPlaza`）。

## 测试约定

- 只用标准库 `testing`，无第三方测试框架；表驱动为主。
- **`cmd/govr/level_test.go` 是关卡设计的守护测试**：它检查每关的空档是否「该关技能刚好够到、前一级技能够不到」（单跳 / 二段跳 / 冲刺 / 滑翔三档射程），并仿真整条路线（含二段跳、冲刺、滑翔与穿环时机）。**改关卡几何（`internal/scene/*.go`）或运动参数（`cmd/govr/main.go` 常量）后必须跑 `go test ./cmd/govr`。**
- `internal/scene/*_test.go` 守场景不变量（谷地低于广场、小路贴地形、全景不透明、云高度、过山车轨道净空、马/动物/摩托车布局等）。
- 测试命名直白描述行为，如 `TestLevelGapsAreJumpable`、`TestEverySlabIsReachableByJumping`。

## 开发约定

- **语言**：代码注释与标识符用英文；README、提交信息、QWEN.md 等文档用中文。
- **提交信息**：conventional commits 风格，中文描述，如 `fix(game): 骑马遇水改朝远离湖心转向并后退脱困`、`style(scene): 马匹改成偏白配色`。scope 常见 `game` / `scene`。
- **常量调参**：跳跃/冲刺/滑翔/重力等物理常量集中在 `cmd/govr/main.go`（`jumpSpeed`、`dashSpeed`、`glideGravity`、`walkSpeed`、`airSpeed` 等）；雾/光照/配色在 `internal/scene/scene.go` 的 `Scene` 与 `levelColors`。改这些常量会破坏关卡可通关性——先跑测试。
- **注释风格**：解释「为什么」而非「做什么」，常写明物理数值依据（如射程标定、防眩晕的 snap turn、zink 崩溃规避）。
- **不要引入第三方图形框架或美术资源**：本项目的卖点是全程序化生成、单一二进制。新几何用 `internal/scene` 的 `builder`（box/cone/cylinder/sphere/quad/disc），新音效在 `internal/audio/synth.go` 合成。
- 二进制体积优化 flags 在 Makefile（`-ffunction-sections` + `--gc-sections` + strip），不改运行时行为。
- 渲染相关改动注意两个批次：受光几何与全景天穹（`Part.Panorama`，unlit 不写深度）走不同 shader；谷地/植被有自己的雾距覆盖（`Part.FogNear/FogFar`）。

## 已知限制

- 动画只支持 `LINEAR` 与 `STEP` 插值，`CUBICSPLINE` 通道被跳过；无动画状态机/混合。
- 移动的是玩家（rig），关卡几何固定在世界坐标。
- 眼纹理尺寸取 SteamVR 推荐值，运行期不跟随分辨率变化重建。
- VR 追踪空间为 `Standing`；GLFW 3.3 静态编译只带 X11 后端（这也正是 SteamVR 需要的，窗口落在 XWayland）。