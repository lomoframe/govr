# govr — 在 SteamVR 里看一个人体模型

Go 写的 SteamVR demo：把 glTF 人体模型渲染进 VR，可走近观察；没有头显时自动退回桌面预览模式。

![overview](docs/overview.png)

## 特性

- **真 VR 渲染**：通过 OpenVR（`libopenvr_api.so`）每眼渲染到独立 OpenGL 纹理，`WaitGetPoses` 取位姿后用 `IVRCompositor::Submit` 提交，追踪空间为 `Standing`。
- **桌面镜像 / 回退**：同一套渲染代码输出到窗口；`-desktop` 强制桌面模式，头显未连接时也会自动回退，方便开发与截图。
- **骨骼与动画**：读取 glTF 的 skin（关节 + 逆绑定矩阵）与 animation（平移/旋转/缩放通道），每帧采样并上传关节调色板，着色器里做线性混合蒙皮；动画自动循环。
- **glTF/GLB 加载**：解析场景图、烘焙节点变换、读取 baseColor 贴图（`qmuntal/gltf`）。
- **近距离观察**：鼠标左键环绕、滚轮缩放、右键平移；VR 内摇杆旋转/推远/缩放模型，可直接走位贴近。
- **无外部图形框架**：GLFW 建窗口取输入，OpenGL 调用由 `internal/gl` 薄 cgo 封装（GLEW），着色器内联在源码里。

## 依赖

- Go 1.21+（本机验证于 1.27）
- `libopenvr_api.so` + `openvr.h`（SteamVR / openvr SDK）
  - Arch: `openvr` 包，头文件在 `/usr/include/openvr/`
- `libGLEW`、`libGL`、`libglfw`（Go 绑定自带 GLFW 源码，仍需 X11 开发库）
- 运行期：SteamVR（Linux 下为 XWayland 上的 X11 程序）

```bash
# Debian/Ubuntu 参考
sudo apt install libglew-dev libgl1-mesa-dev libx11-dev libxrandr-dev libxinerama-dev libxcursor-dev libxi-dev
```

## 构建与运行

```bash
go build -o bin/govr ./cmd/govr

./bin/govr              # 有头显进 VR，否则桌面预览
./bin/govr -desktop     # 强制桌面预览
make desktop            # 同上
make shot               # 渲染 40 帧并写出 docs/overview.png
```

参数：

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `-model` | `assets/CesiumMan.glb` | glTF/GLB 模型路径 |
| `-desktop` | `false` | 跳过 VR，只用桌面窗口 |
| `-width` / `-height` | `1280` / `800` | 窗口尺寸 |
| `-screenshot` | 空 | 渲染若干帧后写 PNG 并退出 |
| `-eye-shot` | 空 | 把首帧的左右眼纹理写成 `<prefix>-eye0.png` / `-eye1.png`，用于无头盔时检查 VR 画面 |
| `-frames` | `40` | 截图前渲染的帧数 |
| `-model-height` | `1.75` | 模型在场景中的身高（米） |
| `-anim` | `true` | 是否播放模型自带的动画 |
| `-speed` | `1.0` | 动画播放倍速（`0` 可定格首帧） |

## 交互

| 场景 | 操作 | 效果 |
| --- | --- | --- |
| 桌面/镜像窗口 | 左键拖动 | 环绕模型 |
| | 滚轮 | 拉近/拉远 |
| | 右键拖动 | 平移观察点 |
| | `R` | 重置视角 |
| | `Space` | 暂停/继续动画 |
| | `Esc` | 退出 |
| VR | 左摇杆 X / Y | 旋转模型 / 推近拉远 |
| | 右摇杆 Y | 缩放模型 |
| | 右扳机 | 重置模型位置与缩放 |

## 代码结构

```
cmd/govr/          程序入口：窗口、主循环、VR/桌面两条渲染路径
internal/vr/       OpenVR C++ shim + Go 包装（初始化、位姿、投影、提交、手柄）
internal/gfx/      渲染器：模型着色器、地面网格、轨道相机
internal/gl/       OpenGL 4.1 core 的薄 cgo 封装（GLEW）
internal/model/    glTF 加载：场景图、蒙皮网格、骨骼、动画轨道、材质贴图
assets/            示例模型与许可说明
tools/glbinfo/     模型结构检查工具：go run ./tools/glbinfo <model.glb>
```

## VR 说明

- 启动顺序：探测到 HMD → `VR_IsHmdPresent()` → `VR_Init(scene)` → 取推荐分辨率建双眼 FBO → 每帧 `WaitGetPoses` → 渲染 → `Submit`。
- 头显连接异常（例如无线串流未连上）时 `VR_Init` 会失败，程序打印原因并退回桌面预览，不会崩。
- 眼镜纹理使用 `TextureType_OpenGL` + `ColorSpace_Gamma`，提交前 `glFlush()`。
- 若 SteamVR 没有运行，OpenVR 会尝试启动它；失败时同样回退桌面模式。

## 已知限制

- 动画支持 `LINEAR` 与 `STEP` 插值；`CUBICSPLINE` 通道会被跳过（该节点保持默认姿势）。只播放动画列表里的第一段，没有状态机/混合。
- 没有手柄/手部模型，控制器只用于移动和缩放模型。
- 单眼睛纹理尺寸取 SteamVR 推荐值，运行期不跟随分辨率变化重建。

## 排障

| 现象 | 原因与处理 |
| --- | --- |
| `OpenVR init failed: ... (117)` | SteamVR 正在启动别的 scene app（常见于 Home 崩溃后无限重试）。关掉 SteamVR Home：`steamvr.vrsettings` 里 `steamvr.enableHomeApp = false`，重启 SteamVR。 |
| `... (215)` | 无线头显（VRLink/Steam Link）还没连上，在头显里重新进入串流即可；程序会自动回退桌面模式。 |
| 头盔里有 SteamVR 环境但没有模型 | 确认程序是 scene app（日志有 `VR active` 与 `HMD pose ok`），并检查 `-eye-shot` 抓出的单眼画面。 |
| 单眼纹理全黑 | 先看 `HmdMatrix44_t` 是否被当成列主序使用——OpenVR 返回行主序，必须转置后再给 OpenGL。 |

## 资产许可

示例模型 `assets/CesiumMan.glb` © 2017 Cesium，CC BY 4.0，详见 [assets/ATTRIBUTION.md](assets/ATTRIBUTION.md)。
