// Command govr shows a rigged human model inside SteamVR.
//
// It renders both eyes into OpenGL textures and submits them to the SteamVR
// compositor; when no headset is available (or -desktop is passed) it falls
// back to an orbitable desktop preview of the same scene.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"math"
	"os"
	"runtime"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/gfx"
	"govr/internal/gl"
	"govr/internal/model"
	"govr/internal/vr"
)

type app struct {
	win      *glfw.Window
	renderer *gfx.Renderer
	model    *model.Model

	cam       gfx.OrbitCamera
	scroll    float64
	lastX     float64
	lastY     float64
	hasCursor bool

	vrActive bool
	loggedVR bool
	eyeShot  string
	eyeDone  bool
	eyes     [2]*gl.RenderTarget

	anim      *model.Animation
	animTime  float32
	animSpeed float32
	paused    bool
	palette   []mgl32.Mat4
	lastTime  float64
	spaceDown bool

	// Model placement driven by the VR thumbsticks (desktop keeps defaults).
	modelDist  float32
	modelYaw   float32
	modelScale float32
	heightM    float32
}

func main() {
	runtime.LockOSThread()

	modelPath := flag.String("model", "assets/CesiumMan.glb", "glTF/GLB model to display")
	desktop := flag.Bool("desktop", false, "skip VR and open the desktop preview only")
	width := flag.Int("width", 1280, "window width")
	height := flag.Int("height", 800, "window height")
	shotPath := flag.String("screenshot", "", "render a few frames, write this PNG, then exit")
	eyeShot := flag.String("eye-shot", "", "write the first rendered eye textures to <prefix>-eye0.png/-eye1.png")
	shotFrames := flag.Int("frames", 40, "frames to render before -screenshot")
	heightM := flag.Float64("model-height", 1.75, "displayed model height in metres")
	playAnim := flag.Bool("anim", true, "play the model's animation clip")
	animSpeed := flag.Float64("speed", 1.0, "animation playback speed")
	flag.Parse()

	// The binding ships GLFW 3.3 statically, which only knows the X11 backend.
	// That is also what SteamVR needs, so the window lands on XWayland.
	if err := glfw.Init(); err != nil {
		log.Fatalf("glfw.Init: %v", err)
	}
	defer glfw.Terminate()

	glfw.WindowHint(glfw.ContextVersionMajor, 4)
	glfw.WindowHint(glfw.ContextVersionMinor, 1)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.Resizable, glfw.True)
	glfw.WindowHint(glfw.Samples, 4)

	win, err := glfw.CreateWindow(*width, *height, "govr — human model in SteamVR", nil, nil)
	if err != nil {
		log.Fatalf("create window: %v", err)
	}
	win.MakeContextCurrent()

	log.Printf("glfw %s", glfw.GetVersionString())
	if err := gl.Init(); err != nil {
		log.Fatalf("gl.Init: %v", err)
	}
	log.Printf("GL: %s", gl.Version())

	m, err := model.Load(*modelPath)
	if err != nil {
		log.Fatalf("load model: %v", err)
	}
	verts := 0
	for _, p := range m.Primitives {
		verts += len(p.Vertices)
	}
	log.Printf("model %s: %d primitive(s), %d verts, %.2fm tall, texture=%v",
		*modelPath, len(m.Primitives), verts, m.Height(), m.Texture != nil)

	renderer, err := gfx.New(m, m.Texture)
	if err != nil {
		log.Fatalf("renderer: %v", err)
	}

	a := &app{
		win:        win,
		renderer:   renderer,
		model:      m,
		cam:        gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0},
		modelDist:  2.0,
		modelScale: 1.0,
		heightM:    float32(*heightM),
		animSpeed:  float32(*animSpeed),
		lastTime:   glfw.GetTime(),
	}

	if *playAnim && len(m.Animations) > 0 {
		a.anim = &m.Animations[0]
		log.Printf("animation %q: %.2fs, %d nodes animated, speed x%.2f",
			a.anim.Name, a.anim.Duration, len(a.anim.Tracks), *animSpeed)
	}

	win.SetScrollCallback(func(_ *glfw.Window, _ float64, yoff float64) {
		a.scroll += yoff
	})

	if !*desktop {
		if !vr.Present() {
			log.Printf("SteamVR reports no headset — running the desktop preview")
		} else if err := vr.Init(); err != nil {
			log.Printf("OpenVR init failed: %v — running the desktop preview", err)
		} else {
			defer vr.Shutdown()
			a.vrActive = true
			ew, eh := vr.RenderTargetSize()
			for eye := 0; eye < 2; eye++ {
				rt, err := gl.NewRenderTarget(ew, eh)
				if err != nil {
					log.Fatalf("eye render target: %v", err)
				}
				a.eyes[eye] = rt
			}
			log.Printf("VR active: %dx%d per eye, tracking=standing", ew, eh)
		}
	} else {
		log.Printf("desktop preview requested")
	}

	if a.vrActive {
		glfw.SwapInterval(0)
	} else {
		glfw.SwapInterval(1)
	}

	if e := gl.Error(); e != 0 {
		log.Printf("GL error after setup: 0x%x", e)
	}

	frame := 0
	lastLog := 0.0
	shotFramesDone := 0
	a.eyeShot = *eyeShot
	for !win.ShouldClose() {
		glfw.PollEvents()
		a.handleInput()
		a.advanceAnimation()

		if a.vrActive {
			if vr.QuitRequested() {
				log.Printf("SteamVR requested shutdown")
				break
			}
			if err := vr.WaitPoses(); err != nil {
				log.Printf("WaitGetPoses: %v", err)
			}
			if !a.loggedVR {
				a.loggedVR = true
				a.logVRTracking()
			}
			a.updateFromController(float32(1.0 / 90.0))
			a.renderEyes()
		}

		a.renderWindow()

		if *shotPath != "" {
			shotFramesDone++
			if shotFramesDone >= *shotFrames {
				if err := a.writePNG(*shotPath); err != nil {
					log.Printf("screenshot: %v", err)
				} else {
					log.Printf("wrote %s", *shotPath)
				}
				break
			}
		}

		win.SwapBuffers()
		frame++
		if t := glfw.GetTime(); t-lastLog > 5 {
			lastLog = t
			win.SetTitle(fmt.Sprintf("govr — %.0f fps (vr=%v)", float64(frame)/t, a.vrActive))
		}
	}
}

// logVRTracking reports the first tracked frame so a headset that is present
// but not tracking is easy to spot in the log.
func (a *app) logVRTracking() {
	if head, ok := vr.Pose(0); ok {
		log.Printf("HMD pose ok: x=%.2f y=%.2f z=%.2f", head[12], head[13], head[14])
	} else {
		log.Printf("HMD pose not valid yet")
	}
	ldev, _, lok := vr.Controller(vr.LeftHand)
	rdev, _, rok := vr.Controller(vr.RightHand)
	log.Printf("controllers: left=%v(%d) right=%v(%d)", lok, ldev, rok, rdev)
}

// advanceAnimation integrates the clip clock and rebuilds the joint palette.
func (a *app) advanceAnimation() {
	now := glfw.GetTime()
	dt := float32(now - a.lastTime)
	a.lastTime = now
	if dt < 0 {
		dt = 0
	}
	if dt > 0.1 {
		dt = 0.1 // avoid a huge jump after a stall
	}

	if a.anim != nil && !a.paused {
		a.animTime += dt * a.animSpeed
		if d := a.anim.Duration; d > 0 {
			for a.animTime >= d {
				a.animTime -= d
			}
		}
	}
	a.palette = a.model.Palette(a.anim, a.animTime)
}

func (a *app) handleInput() {
	if a.win.GetKey(glfw.KeyEscape) == glfw.Press {
		a.win.SetShouldClose(true)
	}
	if a.win.GetKey(glfw.KeySpace) == glfw.Press {
		if !a.spaceDown {
			a.spaceDown = true
			a.paused = !a.paused
			log.Printf("animation paused=%v (t=%.2fs)", a.paused, a.animTime)
		}
	} else {
		a.spaceDown = false
	}
	if a.win.GetKey(glfw.KeyR) == glfw.Press {
		a.cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0}
	}

	x, y := a.win.GetCursorPos()
	if !a.hasCursor {
		a.lastX, a.lastY = x, y
		a.hasCursor = true
	}
	dx := float32(x - a.lastX)
	dy := float32(y - a.lastY)
	a.lastX, a.lastY = x, y

	left := a.win.GetMouseButton(glfw.MouseButton1) == glfw.Press
	right := a.win.GetMouseButton(glfw.MouseButton2) == glfw.Press

	switch {
	case left:
		a.cam.Yaw -= dx * 0.008
		a.cam.Pitch = clamp(a.cam.Pitch+dy*0.008, -1.35, 1.35)
	case right:
		// Pan the orbit target in the camera's screen plane.
		rightDir := mgl32.Vec3{
			float32(math.Cos(float64(a.cam.Yaw))), 0, -float32(math.Sin(float64(a.cam.Yaw))),
		}
		upDir := mgl32.Vec3{0, 1, 0}
		scale := a.cam.Dist * 0.0012
		a.cam.Target = a.cam.Target.Add(rightDir.Mul(-dx * scale)).Add(upDir.Mul(dy * scale))
	}

	if a.scroll != 0 {
		a.cam.Dist = clamp(a.cam.Dist*float32(math.Exp(-a.scroll*0.12)), 1.1, 9)
		a.scroll = 0
	}
}

// updateFromController lets the sticks move/scale the model in VR so it can be
// inspected up close without walking into it.
func (a *app) updateFromController(dt float32) {
	if _, st, ok := vr.Controller(vr.LeftHand); ok {
		a.modelYaw += st.AxisX * dt * 2.0
		a.modelDist = clamp(a.modelDist-st.AxisY*dt*1.6, 0.55, 5.0)
	}
	if _, st, ok := vr.Controller(vr.RightHand); ok {
		if st.AxisY != 0 {
			a.modelScale = clamp(a.modelScale*float32(math.Exp(float64(-st.AxisY*dt*0.9))), 0.4, 2.5)
		}
		if st.Trigger {
			a.modelDist, a.modelYaw, a.modelScale = 2.0, 0, 1.0
		}
	}
}

func (a *app) placement() mgl32.Mat4 {
	scale := a.heightM / a.model.Height() * a.modelScale
	orient := mgl32.Ident4()
	if a.model.ZUp {
		orient = mgl32.HomogRotate3DX(float32(-math.Pi / 2))
	}
	return mgl32.Translate3D(0, 0, -a.modelDist).
		Mul4(mgl32.HomogRotate3DY(a.modelYaw)).
		Mul4(orient).
		Mul4(mgl32.Scale3D(scale, scale, scale))
}

var bg = [3]float32{0.035, 0.042, 0.058}

func (a *app) renderEyes() {
	head, ok := vr.Pose(0)
	if !ok {
		head = mgl32.Ident4()
	}
	plc := a.placement()

	for eye := 0; eye < 2; eye++ {
		proj := vr.Projection(eye, 0.05, 60)
		headToEye := head.Mul4(vr.EyeToHead(eye))
		view := headToEye.Inv()
		camPos := headToEye.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()

		rt := a.eyes[eye]
		rt.Bind()
		gl.Viewport(0, 0, rt.W, rt.H)
		a.renderer.Draw(view, proj, plc, a.palette, camPos, bg)
		a.captureEye(eye, rt)
		gl.Flush()
		rt.Unbind()

		if err := vr.Submit(eye, rt.Tex); err != nil {
			log.Printf("submit eye %d: %v", eye, err)
		}
	}
}

func (a *app) renderWindow() {
	w, h := a.win.GetFramebufferSize()
	if w == 0 || h == 0 {
		return
	}
	gl.BindFramebuffer(0)
	gl.Viewport(0, 0, int32(w), int32(h))
	aspect := float32(w) / float32(h)
	proj := mgl32.Perspective(float32(55*math.Pi/180), aspect, 0.05, 100)
	a.renderer.Draw(a.cam.View(), proj, a.placement(), a.palette, a.cam.Eye(), bg)
}

// captureEye dumps an eye texture once so the VR content can be inspected
// without wearing the headset.
func (a *app) captureEye(eye int, rt *gl.RenderTarget) {
	if a.eyeShot == "" || a.eyeDone {
		return
	}
	gl.PixelStore(gl.PackAlignment, 1)
	buf := make([]byte, int(rt.W)*int(rt.H)*4)
	gl.ReadPixels(0, 0, rt.W, rt.H, buf)
	path := fmt.Sprintf("%s-eye%d.png", a.eyeShot, eye)
	if err := writeRGBA(path, int(rt.W), int(rt.H), buf); err != nil {
		log.Printf("eye capture: %v", err)
	}
	if eye == 1 {
		a.eyeDone = true
		log.Printf("wrote %s-eye0.png / -eye1.png", a.eyeShot)
	}
}

func writeRGBA(path string, w, h int, buf []byte) error {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	row := w * 4
	for y := 0; y < h; y++ {
		copy(img.Pix[y*img.Stride:(y+1)*img.Stride], buf[(h-1-y)*row:(h-y)*row])
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (a *app) writePNG(path string) error {
	w, h := a.win.GetFramebufferSize()
	gl.BindFramebuffer(0)
	gl.PixelStore(gl.PackAlignment, 1)
	buf := make([]byte, w*h*4)
	gl.ReadPixels(0, 0, int32(w), int32(h), buf)
	return writeRGBA(path, w, h, buf)
}

func clamp(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
