# govr — 在 SteamVR 里跑的天空关卡

Go 写的 SteamVR 小游戏：广场出发，穿过六段各有机制的空中关卡（跳跃、蹦床、二段跳、冲刺、滑翔、加速环）；没有头显时自动退回桌面预览模式。

![overview](docs/overview.png)

## 特性

- **真 VR 渲染**：通过 OpenVR（`libopenvr_api.so`）每眼渲染到独立 OpenGL 纹理，`WaitGetPoses` 取位姿后用 `IVRCompositor::Submit` 提交，追踪空间为 `Standing`；眼纹理带 4x MSAA（多重采样 FBO → blit 解析，`-msaa` 可调）。
- **程序化广场场景**：白金石材广场、垛口城墙、四座蓝顶塔楼、中央喷泉、蓝色旗帜与灯柱，配渐变天空与太阳光；全部是代码生成的几何，不依赖任何第三方美术资源（`-scene void` 可切回原来的网格虚空）。
- **北门天桥关卡**：穿过广场北门后是一条断裂石桥与六块悬空石板，按手柄 A / 桌面 Space 起跳，掉下去会回到桥头；落到终点金盘上放烟花（离开金盘或 10 秒后停止发射，空中已打出去的礼花会放完消失）。
- **第二关蹦床天梯**：看完第一关烟花后自动传送到更北面的蹦床关卡——石台起点、六块逐级升高的青色蹦床和一座高空金盘，踩上蹦床自动弹起（约 4.4 米），空中用摇杆控制方向。
- **第三关石阶（二段跳）**：看完第二关烟花后传送到最后一段石阶关卡——五块悬空石板每块都高 1 米、间隙 2 米左右，一次跳跃跨不过去，必须在最高点再按一次跳跃（二段跳）才能落到下一块。
- **第四关冲刺长跳（二段跳 + 前冲）**：通关第三关后传送到西面更远处的长跳关卡——空档 4 米左右，二段跳也够不到，必须在空中再按 X（桌面 Shift）向前冲一段才能落到下一块。
- **第五关滑翔下降（按住 B）**：倒数第二段是向下走的滑翔关卡——每块平台下沉 4 米、空档 16.5 米，二段跳加冲刺也够不到，必须在空中按住 B（桌面 Ctrl）滑翔过去。
- **第六关加速环**：最后一段没有任何平台——滑翔穿过四个金色加速环，环半径只有 1.4 米、间隔 36 米且左右轻微交错，每穿一环获得一次强前冲（约多飞 14 米）并把下落托住，最后落到下方金盘。
- **终点霓虹**：通关金盘中央的柱子和金球已去掉，只保留四角火盆；玩家站到金盘上时，四角火盆尖端会亮起脉动的青色霓虹（渲染器在 `DrawGoalNeon` 里按火盆环半径画四颗发光球，发光强度随时间呼吸）。
- **程序化音效**：基于 OpenAL，全部在启动时用代码合成（无音频资源）——烟花每炸一朵一声闷响、落地按冲击速度出闷响、穿过加速环有上扬的呼啸、滑翔时有循环风声，风声的音量与音高跟着滑翔速度走。
- **桌面镜像 / 回退**：同一套渲染代码输出到窗口；`-desktop` 强制桌面模式，头显未连接时也会自动回退，方便开发与截图。窗口默认跟随玩家视角（有头显时镜像头显位姿，无头显时第一人称 WASD 移动），`-orbit` 可切回环绕广场的预览相机。
- **近距离观察**：`-orbit` 桌面预览下鼠标左键环绕、滚轮缩放、右键平移；默认跟随视角可直接用 WASD 走遍广场与关卡。
- **无外部图形框架**：GLFW 建窗口取输入，OpenGL 调用由 `internal/gl` 薄 cgo 封装（GLEW），着色器内联在源码里。

## 依赖

- Go 1.21+（本机验证于 1.27）
- `libopenvr_api.so` + `openvr.h`（SteamVR / openvr SDK）
  - Arch: `openvr` 包，头文件在 `/usr/include/openvr/`
- `libGLEW`、`libGL`、`libglfw`（Go 绑定自带 GLFW 源码，仍需 X11 开发库）
- `libopenal` + `AL/al.h`（音效；打不开设备时自动静音运行）
- `libfreetype`（提示牌文字用；中文字体已内置——见下方「单一可执行文件」）
- 运行期：SteamVR（Linux 下为 XWayland 上的 X11 程序）

```bash
# Debian/Ubuntu 参考
sudo apt install libglew-dev libgl1-mesa-dev libx11-dev libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev libopenal-dev libfreetype-dev fonts-noto-cjk
```

## 构建与运行

```bash
go build -o bin/govr ./cmd/govr

./bin/govr              # 有头显进 VR，否则桌面预览
./bin/govr -desktop     # 强制桌面预览
make desktop            # 同上
make shot               # 渲染 40 帧并写出 docs/overview.png
make frame              # Steam Frame（ARM64 SteamOS）交叉编译
```

**单一可执行文件。** `go build` 出来的 `bin/govr` 就是完整游戏：SteamVR 的 action manifest 与手柄绑定用 `go:embed` 内嵌进二进制（`config/embed.go`），启动时解包到临时目录再交给 `SetActionManifestPath`（该 API 要求磁盘上的绝对路径）；提示牌用的中文字体同样内置（`internal/font/SourceHanSansCN-Signs.otf`，思源黑体的 14 KB 子集，只含招牌用到的字，OFL-1.1，见同目录许可说明）。因此运行时不需要任何配套文件，拷一个二进制就能跑。

改了招牌文案后要重新生成字体子集（需要 `python3-fonttools`）：

```bash
make font
```

`make frame` 走交叉编译，产出 `bin/govr-frame`（ELF aarch64，约 2.7 MB）。Arch 主机上的做法：

**工具链**：`sudo pacman -S --needed aarch64-linux-gnu-gcc`，装好后有 `aarch64-linux-gnu-gcc` / `g++`，glibc 头文件与 `libstdc++.so` 随包提供。

**ARM64 用户空间 sysroot**（Arch 官方仓库没有 ARM64 包，用 Arch Linux ARM 的包解到用户目录，不需要 root）：

- 需要 `glew`、`libglvnd`（`GL/*.h` 在这里，`mesa` 不必装——GL 头文件已由 libglvnd 提供，运行时用设备上的）、`openal`、`freetype2`（连同 `libpng`、`brotli`、`bzip2`、`zlib`、`expat`），以及 GLFW 后端链接的 `xorgproto`、`libx11`、`libxrandr`、`libxinerama`、`libxcursor`、`libxi`、`libxext`、`libxxf86vm`（带 `libxcb`、`libxau`、`libxdmcp` 传递依赖）。
- 从 `http://mirror.archlinuxarm.org/aarch64/extra/`（少数在 `core/`）下载对应的 `.pkg.tar.xz`，逐个 `tar -xf <包> -C ~/.local/aarch64-sysroot`。`zlib` 的文件名带 epoch 冒号，要加 `--force-local`，否则 tar 会当成远程主机。
- `libopenvr_api.so` 需要自己编（ALARM 没有这个包），用与 `internal/vr` 头文件相同版本的 OpenVR SDK：

```bash
git clone --depth 1 --branch v2.15.6 https://github.com/ValveSoftware/openvr ~/.cache/openvr
cd ~/.cache/openvr
aarch64-linux-gnu-g++ -shared -fPIC -O2 -std=c++17 -DPOSIX -DLINUX -DLINUX64 -DVRCORE_NO_PLATFORM \
  -Iheaders -Isrc -Isrc/vrcore -o libopenvr_api.so \
  src/openvr_api_public.cpp src/jsoncpp.cpp src/vrcore/*.cpp -ldl -lpthread
cp libopenvr_api.so ~/.local/aarch64-sysroot/usr/lib/
cp headers/openvr.h headers/openvr_capi.h headers/openvr_driver.h \
  ~/.local/aarch64-sysroot/usr/include/openvr/   # 目录要先建好
```

**构建**：`make frame` 会调 `scripts/frame-env.sh` 指到 `$(SYS_ARM64)`（默认 `~/.local/aarch64-sysroot`，换位置就 `make frame SYS_ARM64=/path`）。这个脚本设置 `CGO_CFLAGS` / `CGO_CXXFLAGS` / `CGO_LDFLAGS` / `PKG_CONFIG_SYSROOT_DIR`，并给二进制加 `$ORIGIN` 的 RUNPATH。其中 `-Wl,--allow-shlib-undefined` 是给 SDK 版 `libopenvr_api.so` 留的：它把 `vr::CleanupInternalInterfaces` 留给 SteamVR 运行时提供。

**拷到设备**：把 `bin/govr-frame` 和 sysroot 里的 `usr/lib/libopenvr_api.so` 放进同一个目录——RUNPATH 是 `$ORIGIN`，这样不用设 `LD_LIBRARY_PATH`。二进制的 glibc 符号上限是 `GLIBC_2.38`，SteamOS 满足。

注意：已在 Steam Frame 真机上跑通（该机 GLX 是 zink on Turnip/Adreno，`glxinfo` 显示 `zink Vulkan 1.4(Turnip Adreno)`），VR 以 1728×1728/眼、4x MSAA 正常提交。真机上唯一踩到的坑是桌面窗口的默认帧缓冲 MSAA：ARM64 上默认关掉（`-win-msaa 0`），否则 `glfwSwapBuffers` 会在驱动里 SIGSEGV。

Steam Frame（SteamOS）上的运行前提：SteamVR 提供 `libopenvr_api.so` 与 compositor；本程序是 X11 + OpenGL 应用，通过 XWayland 运行；系统需有 `libGL`、`libGLEW`、`libopenal`、`libfreetype`（提示牌的字体已内置，无需系统装中文字体）。

参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-desktop` | `false` | 跳过 VR，只用桌面窗口 |
| `-width` / `-height` | `1280` / `800` | 窗口尺寸 |
| `-screenshot` | 空 | 渲染若干帧后写 PNG 并退出 |
| `-eye-shot` | 空 | 把首帧的左右眼纹理写成 `<prefix>-eye0.png` / `-eye1.png`，用于无头盔时检查 VR 画面 |
| `-eye-scale` | `1.0` | 眼纹理相对 SteamVR 推荐分辨率的缩放（无线串流掉帧/崩溃时可降到 0.6–0.75） |
| `-msaa` | `4` | 每眼 MSAA 采样数（`0` 关闭）；眼纹理用多重采样 FBO 渲染后 blit 解析，桌面的 `glfw.Samples` 不会作用到 VR 纹理 |
| `-win-msaa` | `4`（arm64 上 `0`） | 桌面窗口默认帧缓冲的 MSAA 采样数（`0` 关闭）。Steam Frame 的 GLX 走 zink，默认帧缓冲带 MSAA 时会在 `SwapBuffers` 里崩（SIGSEGV），所以 arm64 默认关掉 |
| `-vr-debug` | `false` | 每秒打印手柄原始输入与传送瞄准射线，排查输入问题用 |
| `-orbit` | `false` | 桌面模式回到环绕预览相机（不跟随玩家）；`make shot` 用它生成总览图 |
| `-frames` | `40` | 截图前渲染的帧数 |
| `-scene` | `plaza` | 背景场景：`plaza`（广场）或 `void`（网格虚空） |
| `-level` | `1` | 直接从第 N 关开始（1 天桥 / 2 蹦床 / 3 石阶 / 4 冲刺长跳 / 5 滑翔下降 / 6 加速环），跳过前面关卡，方便单关调试 |

## 技能解锁顺序

技能随关卡逐步解锁，前面关卡用不了还没学到的动作。每关起点旁都插着一块 Minecraft 风格的小牌子（木桩 + 木板），牌面文字在启动时用 FreeType 从系统思源黑体渲染成位图，再转成面片贴上去，所以中文不需要额外贴图资源；第 1 关讲跳跃、第 3 关讲二段跳、第 4 关讲前冲、第 5 关讲滑翔、第 6 关讲加速环，第六关终点金盘上插着「全部通关」牌。

| 关卡 | 新增技能 | 说明 |
| --- | --- | --- |
| 第 1 关 | 跳跃（`A` / `Space`） | 基础能力，天桥关卡就用它 |
| 第 2 关 | — | 蹦床自动弹起，不需要新按键 |
| 第 3 关 | 二段跳（空中再按一次） | 石阶关卡的纵向间隙靠它 |
| 第 4 关 | 前冲（`X` / 左`Shift`） | 冲刺长跳关卡靠它跨 4 米空档 |
| 第 5 关 | 滑翔（按住 `B` / 左`Ctrl`） | 滑翔下降与加速环关卡用 |
| 第 6 关 | — | 靠滑翔 + 加速环 |

实现上写玩家当前所在关卡号（`app.course`），`hasAirJump` / `hasDash` / `hasGlide` 分别要求 `course >= 3 / 4 / 5`；传送进下一关时同时打印 `level N unlocks: …`。用 `-level N` 调试时会直接从该关解锁到对应能力。

## 广场场景

场景以“经典奇幻王城广场”为风格参照（白石砌体、蓝色尖顶、金饰、喷泉），全部由 `internal/scene` 用代码拼几何体：16 边形城墙 + 四座城门（除北门外，门后都有远景墙避免“漏天”）、城垛、四座塔楼、中央喷泉、八面蓝金旗帜、四盏发光灯柱，外加顶点色渐变的天空穹顶。颜色、光照、雾参数都在 `scene.Scene` 里，改起来不用碰渲染代码。

### 北门天桥关卡

广场正北（初始朝向的正前方，喷泉后面）的城门是关卡入口：门外是一条石桥，接着是六块悬空石板，最后是带四个火盆与中央金球的终点金盘。

- 石板之间有 1–1.5 米的空档和高低差，必须跳跃通过：VR 按手柄 `A`，桌面按 `Space`。
- 起跳高度约 1.4 米、滞空约 1 秒，按住摇杆 / WASD 可以在空中继续前进。
- 掉进虚空会在石桥起点重生；落到终点金盘上会触发持续烟花（`internal/gfx/fireworks.go` 的粒子系统）。
- 石板与石桥的碰撞数据由 `scene.Platforms` 提供，和渲染几何用同一组尺寸生成，改关卡只需要改 `internal/scene/level.go` 里的 `slabs`。

### 第二关：蹦床天梯

落到第一关终点金盘后，烟花先放约 6 秒，随后玩家被传送到北面更远处的第二关起点；重生点也随之切到本关起点。场景几何在 `internal/scene/trampoline.go`。

- 起点是一座浮空石台，台前缘紧贴第一块蹦床：踩上去（或落上去）立即自动弹起，不需要按 `A`。
- 六块蹦床中心间距 3.6 米、每块比上一块高 0.6 米，最后落到最高的金盘上再次触发烟花。
- 蹦床由青色发光弹性面、金色钢圈、四根弹簧和下方石锥组成；碰撞半尺寸是 1.05 米，与看到的弹性面一致。
- 弹起初速 9.85 m/s（顶点约 4.4 米）；一次弹跳的水平航程刚好等于下一块的中心间距，所以「一直朝前推摇杆」就能一块接一块地弹上去；想保守可以中途松杆落回当前蹦床再弹。
- 掉进虚空会回到第二关起点（`updateWarp` 里把 respawn 从桥头换成了本关石台）。

### 第三关：石阶（二段跳）

看完第二关烟花后传送到更北面的石阶关卡（场景几何在 `internal/scene/steps.go`）。

- 起点石台前缘接五块悬空石板，每块比上一块高 1 米，块间空档约 2 米。
- 一次跳跃的水平射程只有 1.7 米左右，跨不过 2 米的间隙：必须在上升最高点**再按一次跳跃**（`A` / `Space`）补一段上冲，才能落到下一块。
- 每次离地只有一次空中跳：落地、踩蹦床、传送或被弹起都会把这次机会还回来；从平台边缘走下去也算离地，同样保留二段跳。
- 掉进虚空回到本关起点，落到终点金盘再次触发烟花。
- 终点金盘比前两关小（半径 1.7 米），否则最后一段会被金盘自身的半径“搭桥”而绕过二段跳。

### 第四关：冲刺长跳（二段跳 + 前冲）

通关第三关金盘后传送到广场西面很远处（`x ≈ -34` 起向西）的长跳关卡，几何在 `internal/scene/longjump.go`。

- 起点台前是五块悬空石板，空档 3.98–4.20 米、每块抬高 0.7 米。
- 三档射程：单跳 1.92 米、二段跳 3.62 米、二段跳 + 前冲 5.74 米，所以每段都必须「跳 → 最高点二段跳 → 空中前冲」。
- 前冲是 0.16 秒、9 m/s 的水平冲刺（约 1.4 米），结束时保留 60% 速度并按 8/s 指数衰减（再滑约 0.7 米，收尾有惯性不是急停）；方向在按下瞬间锁定为当时的视线朝向，与摇杆移动叠加；冷却 0.7 秒。
- 地面也能冲；掉进虚空回本关起点，落到终点小金盘触发烟花（离开金盘或 10 秒后停）。
- 朝西是有意的：太阳光来自 +X，朝西走时玩家看到的是石板的受光面，不会一片发黑。

### 第五关：滑翔下降（按住 B）

通关第四关金盘后传送到广场东北的高空起点（`x = 40`、`y = 26`），场景几何在 `internal/scene/glide.go`。

- 四块平台依次下沉 4 米、空档 16-17 米（平台宽 4.4 米），并且左右交替错开 ±6 米，滑翔途中要跟着转向；终点小金盘在下方 20 米处。
- 三档射程：二段跳 + 冲刺 6.81 米 < 空档 16.5 米 < 跳 + 滑翔 19.2 米，所以每段都必须滑翔。
- 滑翔是**按住**（不是按一下）：下降段重力降到 1/4、下落速度封顶 1.5 m/s，空中水平速度从 2.2 提到 5.0 m/s；上升段不受影响，避免用 B 跳得更高。
- 滑翔结束（松手或落地）时保留 70% 速度、按 4/s 指数衰减（约再滑 0.9 米），和冲刺一样是收尾惯性不是急停。
- 掉进虚空回本关起点，落到小金盘触发烟花。
- 平台之间立着四座漂浮石塔（半宽 1.1 米的实心柱，塔顶在航线上方），都偏在直线上方一侧，滑翔时横向漂过头就会撞上去；掉下去前按住 B 也能滑，只是从静止起步的滑翔距离不够跨过 16 米。

### 第六关：加速环

通关第五关金盘后传送到广场西北的高空起点（`x = -40`、`y = 40`、`z = 20`）。这一关**没有平台**，只有起点台、四个加速环和终点金盘（几何在 `internal/scene/rings.go`）。

- 起跳后按住 B 滑翔并朝前飞，依次穿过四个半径 1.4 米的发光环，环间隔 36 米；环只在 ±2.5 米范围内左右交替，走线接近直线但要小幅修正。
- 穿环时前冲 14 m/s（按 1.0/s 衰减，约多飞 14 米）并把垂直速度清零，等于重新托住你一次，所以每穿一环都能继续飞很远。
- 环心高度按「一直按住滑翔并朝下一环转向」的自然轨迹摆放（31.8 / 25.3 / 18.0 / 9.9 米）；终点金盘在 `(-40, 6.0, -138)`、半径 3.5 米，留了约 2 米的高度容差。
- 错过环不会立刻失败，但会掉得更快；掉进虚空回本关起点；落到终点金盘后烟花最多放 10 秒。

## 交互

| 场景 | 操作 | 效果 |
| --- | --- | --- |
| 桌面/镜像窗口（默认跟随视角） | 左键拖动 | 转头（同时改变玩家朝向） |
| | `W` `A` `S` `D` / 方向键 | 前后左右移动 |
| | `Space` / 左`Shift` / 左`Ctrl` | 跳跃（第 3 关起空中再按 = 二段跳）/ 向前冲刺（第 4 关起）/ 按住滑翔（第 5 关起） |
| | `R` | 重置视角（朝向、俯仰） |
| | `Esc` | 退出 |
| 桌面（`-orbit` 预览） | 左键拖动 / 滚轮 / 右键拖动 | 环绕广场 / 拉近拉远 / 平移观察点 |
| | `R` | 重置环绕相机 |
| | `Esc` | 退出 |
| VR | 左摇杆 | 前后平移 / 左右横移（相对头显朝向：推前就走视线前方） |
| | 右摇杆左右 | 原地转身 |
| | 手柄 `A` / `X` / `B` | 跳跃（第 3 关起二段跳）/ 前冲（第 4 关起）/ 滑翔（第 5 关起）；`X`、`B` 走 action manifest |
| | 右扳机 | 按住瞄准：俯仰角决定距离（真机标定：85°≈0.8 米、59°≈3 米、18°≈11 米，无 3 米下限），落点会贴到瞄准位置下方最高的可站立面（广场地面、石桥、悬空石板），地面/石板上显示金色落点环，松手传送；瞄准虚空时不显示落点环 |

跳跃手感：按住方向起跳时会带一小段前冲（3.2 m/s 的短促冲量、18/s 衰减，约多飞 0.18 米），跑跳更连贯；原地起跳则是纯垂直跳，不会自己往前飘。

## 代码结构

```
cmd/govr/          程序入口：窗口、主循环、玩家物理、VR/桌面两条渲染路径
internal/vr/       OpenVR C++ shim + Go 包装（初始化、位姿、投影、提交、手柄）
internal/gfx/      渲染器：场景着色器、地面网格、轨道相机、烟花粒子
internal/gl/       OpenGL 4.1 core 的薄 cgo 封装（GLEW）
internal/scene/    程序化场景几何（广场、天空穹顶、天桥/蹦床/石阶/冲刺/滑翔/加速环六关、光照参数）
config/            SteamVR action manifest 与手柄绑定（输入依赖，勿删）
```

## VR 说明

- 启动顺序：探测到 HMD → `VR_IsHmdPresent()` → `VR_Init(scene)` → 取推荐分辨率建双眼 FBO → 每帧 `WaitGetPoses` → 渲染 → `Submit`。
- 头显连接异常（例如无线串流未连上）时 `VR_Init` 会失败，程序打印原因并退回桌面预览，不会崩。
- 眼镜纹理使用 `TextureType_OpenGL` + `ColorSpace_Gamma`，提交前 `glFlush()`。
- 若 SteamVR 没有运行，OpenVR 会尝试启动它；失败时同样回退桌面模式。

## 已知限制

- 动画支持 `LINEAR` 与 `STEP` 插值；`CUBICSPLINE` 通道会被跳过（该节点保持默认姿势）。只播放动画列表里的第一段，没有状态机/混合。
- 场景是风格化致敬，全部为代码生成的几何，不含任何第三方美术资源。
- 没有手柄/手部模型，也没有弓形传送轨迹线，只有地面落点环；传送距离按俯仰角分段线性映射（0.8–11 米，标定锚点 85°/59°/18°），不受真实手表高度影响。
- 传送落点不再限制在广场内：会贴到瞄准点下方最高的可站立面，广场、石桥和关卡石板都能直接传送；只有瞄准虚空时才没有落点环。
- 传送距离仍按俯仰角标定（0.8–11 米），石板上更高的目标只要在水平射程内就能传上去。
- 跳跃/冲刺参数（`jumpSpeed` 5.6、`bounceSpeed` 9.85、`dashSpeed` 9、`dashDuration` 0.16、`dashKeep` 0.6、`dashDrag` 8、`glideFallSpeed` 1.5、`glideGravity` 0.25、`glideSpeed` 5.0、`glideKeep` 0.7、`glideDrag` 4、`ringBoost` 14、`ringDrag` 1、`gravity` 11、`walkSpeed` 2.2，以及二段跳的一次空中跳）是 `cmd/govr/main.go` 里的常量；`cmd/govr/level_test.go` 会检查天桥每段间隙是否仍在一次跳跃射程内、蹦床每段是否在一次弹跳射程内、石阶每段是否「单跳够不到、二段跳够得到」、冲刺关每段是否「二段跳够不到、二段跳+冲刺够得到」、滑翔关每段是否「二段跳+冲刺够不到、滑翔够得到」，加速环关是否能把四环全串起来并落到终点，并模拟整条路线（含二段跳、冲刺、滑翔与穿环时机），改关卡或改这些参数后跑 `go test ./cmd/govr`。
- 移动的是玩家（rig），关卡几何固定在世界坐标里。
- 单眼睛纹理尺寸取 SteamVR 推荐值，运行期不跟随分辨率变化重建。

## 排障

| 现象 | 原因与处理 |
| --- | --- |
| `OpenVR init failed: ... (117)` | SteamVR 正在启动别的 scene app（常见于 Home 崩溃后无限重试）。关掉 SteamVR Home：`steamvr.vrsettings` 里 `steamvr.enableHomeApp = false`，重启 SteamVR。 |
| `... (215)` | 无线头显（VRLink/Steam Link）还没连上，在头显里重新进入串流即可；程序会自动回退桌面模式。 |
| 头盔里一片黑但桌面窗口正常 | 确认程序是 scene app（日志有 `VR active` 与 `HMD pose ok`），并检查 `-eye-shot` 抓出的单眼画面。 |
| 单眼纹理全黑 | 先看 `HmdMatrix44_t` 是否被当成列主序使用——OpenVR 返回行主序，必须转置后再给 OpenGL。 |

## 资产许可

