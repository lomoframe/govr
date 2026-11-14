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
	"govr/internal/scene"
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

	hasScene bool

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

	// The model is fixed in the world; locomotion moves the player rig.
	rigPos       mgl32.Vec3
	rigYaw       float32
	teleportHeld bool
	markerPos    mgl32.Vec3
	markerValid  bool
	aimDownDeg   float32
	aimDist      float32
	vrDebug      bool
	lastDebug    float64
	heightM      float32
}

func main() {
	runtime.LockOSThread()

	modelPath := flag.String("model", "assets/RiggedFigure.glb", "glTF/GLB model to display")
	desktop := flag.Bool("desktop", false, "skip VR and open the desktop preview only")
	width := flag.Int("width", 1280, "window width")
	height := flag.Int("height", 800, "window height")
	shotPath := flag.String("screenshot", "", "render a few frames, write this PNG, then exit")
	eyeShot := flag.String("eye-shot", "", "write the first rendered eye textures to <prefix>-eye0.png/-eye1.png")
	shotFrames := flag.Int("frames", 40, "frames to render before -screenshot")
	heightM := flag.Float64("model-height", 1.75, "displayed model height in metres")
	sceneName := flag.String("scene", "plaza", "backdrop scene: plaza or void")
	playAnim := flag.Bool("anim", true, "play the model's animation clip")
	animSpeed := flag.Float64("speed", 1.0, "animation playback speed")
	eyeScale := flag.Float64("eye-scale", 1.0, "per-eye texture scale relative to SteamVR's recommendation")
	vrDebug := flag.Bool("vr-debug", false, "log controller input and teleport aiming once per second")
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

	var backdrop *scene.Scene
	switch *sceneName {
	case "plaza":
		backdrop = scene.Plaza()
	case "void", "":
	default:
		log.Fatalf("unknown -scene %q (want plaza or void)", *sceneName)
	}
	if backdrop != nil {
		log.Printf("scene %q: %d parts", backdrop.Name, len(backdrop.Parts))
		bg = [3]float32{backdrop.FogColor[0], backdrop.FogColor[1], backdrop.FogColor[2]}
	}

	renderer, err := gfx.New(m, m.Texture, backdrop)
	if err != nil {
		log.Fatalf("renderer: %v", err)
	}

	cam := gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0}
	if backdrop != nil {
		cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.05, -3.0}, Yaw: 0.20, Pitch: 0.14, Dist: 6.0}
	}

	a := &app{
		win:       win,
		renderer:  renderer,
		model:     m,
		cam:       cam,
		hasScene:  backdrop != nil,
		vrDebug:   *vrDebug,
		rigPos:    mgl32.Vec3{0, 0, 0},
		heightM:   float32(*heightM),
		animSpeed: float32(*animSpeed),
		lastTime:  glfw.GetTime(),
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
			if *eyeScale > 0 && *eyeScale != 1 {
				ew = int32(float32(ew) * float32(*eyeScale))
				eh = int32(float32(eh) * float32(*eyeScale))
				if ew < 64 {
					ew = 64
				}
				if eh < 64 {
					eh = 64
				}
			}
			for eye := 0; eye < 2; eye++ {
				rt, err := gl.NewRenderTarget(ew, eh)
				if err != nil {
					log.Fatalf("eye render target: %v", err)
				}
				a.eyes[eye] = rt
			}
			log.Printf("VR active: %dx%d per eye (scale %.2f), tracking=standing", ew, eh, *eyeScale)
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
		if a.hasScene {
			a.cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.05, -3.0}, Yaw: 0.20, Pitch: 0.14, Dist: 6.0}
		} else {
			a.cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0}
		}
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
		a.cam.Dist = clamp(a.cam.Dist*float32(math.Exp(-a.scroll*0.12)), 1.1, 16)
		a.scroll = 0
	}
}

const (
	walkSpeed = 2.2 // metres per second on the left stick
	turnSpeed = 1.9 // radians per second on the right stick
)

// updateFromController drives the player rig: left stick walks, right stick
// turns, right trigger teleports to the pointed floor position.
func (a *app) debugControllers() {
	if !a.vrDebug {
		return
	}
	now := glfw.GetTime()
	if now-a.lastDebug < 1 {
		return
	}
	a.lastDebug = now
	for _, hand := range []int{vr.LeftHand, vr.RightHand} {
		dev, st, ok := vr.Controller(hand)
		if !ok {
			log.Printf("dbg hand=%d: no controller", hand)
			continue
		}
		_, poseOK := vr.Pose(int(dev))
		log.Printf("dbg hand=%d dev=%d pose=%v raw=0x%x axis=(%.2f,%.2f) trigAxis=%.2f trigger=%v grip=%v",
			hand, dev, poseOK, st.Raw, st.AxisX, st.AxisY, st.TriggerAxis, st.Trigger, st.Grip)
	}
}

func (a *app) updateFromController(dt float32) {
	a.debugControllers()
	if _, st, ok := vr.Controller(vr.LeftHand); ok && (st.AxisX != 0 || st.AxisY != 0) {
		forward := mgl32.Vec3{-float32(math.Sin(float64(a.rigYaw))), 0, -float32(math.Cos(float64(a.rigYaw)))}
		right := mgl32.Vec3{float32(math.Cos(float64(a.rigYaw))), 0, -float32(math.Sin(float64(a.rigYaw)))}
		// Axis signs are inverted on this device: pushing forward/left reads as
		// negative on both axes, so the movement vector is negated.
		move := forward.Mul(-st.AxisY * dt * walkSpeed).Add(right.Mul(-st.AxisX * dt * walkSpeed))
		a.rigPos = clampToPlaza(a.rigPos.Add(move))
	}
	if _, st, ok := vr.Controller(vr.RightHand); ok {
		if st.AxisX != 0 {
			a.rigYaw -= st.AxisX * dt * turnSpeed
		}
		if st.TriggerAxis > 0.3 || st.Trigger {
			// Aim while held, move on release.
			if target, ok := a.aimFloor(); ok {
				a.markerPos, a.markerValid = target, true
				if a.vrDebug {
					log.Printf("dbg aim hit=(%.2f %.2f) trigger=%.2f", target[0], target[2], st.TriggerAxis)
				}
			} else {
				a.markerValid = false
				if a.vrDebug {
					log.Printf("dbg aim miss trigger=%.2f", st.TriggerAxis)
				}
			}
			a.teleportHeld = true
		} else {
			if a.teleportHeld && a.markerValid {
				a.rigPos = a.markerPos
				log.Printf("teleport down=%.1f° request=%.2fm to (%.2f, %.2f)",
					a.aimDownDeg, a.aimDist, a.rigPos[0], a.rigPos[2])
			}
			a.teleportHeld = false
			a.markerValid = false
		}
	}
}

// aimDirection picks the controller axis that points at the floor in front of
// the player. Controller pose conventions differ between runtimes, so the axis
// is chosen from the six signed basis vectors rather than hard-coded.
func (a *app) aimDirection(world mgl32.Mat4) mgl32.Vec3 {
	axes := [6]mgl32.Vec3{
		{world[0], world[1], world[2]},
		{-world[0], -world[1], -world[2]},
		{world[4], world[5], world[6]},
		{-world[4], -world[5], -world[6]},
		{world[8], world[9], world[10]},
		{-world[8], -world[9], -world[10]},
	}

	forward := mgl32.Vec3{0, 0, -1}
	if head, ok := vr.Pose(0); ok {
		hw := a.player().Mul4(head)
		forward = hw.Mul4x1(mgl32.Vec4{0, 0, -1, 0}).Vec3()
	}
	forward[1] = 0
	if forward.Len() < 0.01 {
		forward = mgl32.Vec3{0, 0, -1}
	}
	forward = forward.Normalize()

	best := mgl32.Vec3{0, 0, -1}
	bestScore := float32(-10)
	for _, axis := range axes {
		v := axis.Normalize()
		if v[1] > 0.15 {
			continue // pointing up; not an aim candidate
		}
		horizontal := mgl32.Vec3{v[0], 0, v[2]}
		if horizontal.Len() < 0.05 {
			continue
		}
		horizontal = horizontal.Normalize()
		// Prefer axes aligned with the head's forward direction, then the ones
		// pointing most steeply at the floor.
		score := horizontal.Dot(forward) - 0.4*v[1]
		if score > bestScore {
			best, bestScore = v, score
		}
	}
	return best
}

// aimFloor intersects the right controller's pointing ray with the floor.
func (a *app) aimFloor() (mgl32.Vec3, bool) {
	dev, _, ok := vr.Controller(vr.RightHand)
	if !ok {
		return mgl32.Vec3{}, false
	}
	pose, ok := vr.ControllerAim(int(dev))
	if !ok {
		// Fall back to the grip pose when the aim pose is not ready yet.
		if pose, ok = vr.Pose(int(dev)); !ok {
			return mgl32.Vec3{}, false
		}
	}
	world := a.player().Mul4(pose)
	dir := a.aimDirection(world)

	// Two-point calibration measured on device, with no 3 m floor:
	//   85 deg below level -> 0.8 m (steepest, closest)
	//   59 deg            -> 3 m   (earlier three-sample calibration)
	//   17.6 deg          -> 11 m  (three samples: 15.9, 15.8, 21.1)
	const (
		nearPitch = 85.0
		nearDist  = 0.8
		midPitch  = 59.0
		midDist   = 3.0
		farPitch  = 17.6
		farDist   = 11.0
	)
	down := clamp(-dir[1], 0, 1)
	depression := float32(math.Asin(float64(down)))
	pitchDeg := depression * 180 / math.Pi
	var dist float32
	if pitchDeg >= midPitch {
		t := clamp((pitchDeg-midPitch)/(nearPitch-midPitch), 0, 1)
		dist = midDist + (nearDist-midDist)*t
	} else {
		t := clamp((midPitch-pitchDeg)/(midPitch-farPitch), 0, 1)
		dist = midDist + (farDist-midDist)*t
	}

	horizontal := mgl32.Vec3{dir[0], 0, dir[2]}
	if horizontal.Len() < 0.2 {
		if head, ok := vr.Pose(0); ok {
			hw := a.player().Mul4(head)
			horizontal = hw.Mul4x1(mgl32.Vec4{0, 0, -1, 0}).Vec3()
		}
	}
	horizontal[1] = 0
	if horizontal.Len() < 0.01 {
		horizontal = mgl32.Vec3{0, 0, -1}
	}
	horizontal = horizontal.Normalize()

	target := mgl32.Vec3{
		a.rigPos[0] + horizontal[0]*dist,
		0,
		a.rigPos[2] + horizontal[2]*dist,
	}
	target = clampToPlaza(target)

	a.aimDownDeg = depression * 180 / math.Pi
	a.aimDist = dist
	if a.vrDebug {
		log.Printf("dbg aim dir=(%.2f %.2f %.2f) down=%.0f° dist=%.2f target=(%.2f %.2f)",
			dir[0], dir[1], dir[2], depression*180/math.Pi, dist, target[0], target[2])
	}
	return target, true
}

// modelPos is where the character stands in the plaza. It never moves.
var modelPos = mgl32.Vec3{0, 0, -3.0}

func (a *app) placement() mgl32.Mat4 {
	scale := a.heightM / a.model.Height()
	orient := mgl32.Ident4()
	if a.model.ZUp {
		orient = mgl32.HomogRotate3DX(float32(-math.Pi / 2))
	}
	return mgl32.Translate3D(modelPos[0], modelPos[1], modelPos[2]).
		Mul4(orient).
		Mul4(mgl32.Scale3D(scale, scale, scale))
}

// player is the rig transform applied to the tracked head pose.
func (a *app) player() mgl32.Mat4 {
	return mgl32.Translate3D(a.rigPos[0], 0, a.rigPos[2]).Mul4(mgl32.HomogRotate3DY(a.rigYaw))
}

// plazaCentre and plazaRadius keep the player inside the walls.
var plazaCentre = mgl32.Vec3{0, 0, -8}

const plazaRadius = 12.0

func clampToPlaza(p mgl32.Vec3) mgl32.Vec3 {
	d := mgl32.Vec3{p[0] - plazaCentre[0], 0, p[2] - plazaCentre[2]}
	if l := d.Len(); l > plazaRadius {
		d = d.Mul(plazaRadius / l)
	}
	return mgl32.Vec3{plazaCentre[0] + d[0], 0, plazaCentre[2] + d[2]}
}

var bg = [3]float32{0.035, 0.042, 0.058}

func (a *app) renderEyes() {
	head, ok := vr.Pose(0)
	if !ok {
		// Before the first valid pose the runtime hands out nothing useful;
		// stand the virtual camera at eye height instead of at the floor.
		head = mgl32.Translate3D(0, 1.6, 0)
	}
	plc := a.placement()

	player := a.player()
	for eye := 0; eye < 2; eye++ {
		proj := vr.Projection(eye, 0.05, 400)
		headToEye := player.Mul4(head).Mul4(vr.EyeToHead(eye))
		view := headToEye.Inv()
		camPos := headToEye.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()

		rt := a.eyes[eye]
		rt.Bind()
		gl.Viewport(0, 0, rt.W, rt.H)
		a.renderer.Draw(view, proj, plc, a.palette, camPos, bg)
		a.captureEye(eye, rt)
		gl.Flush()
		a.renderer.DrawMarker(view, proj, a.markerPos, a.markerValid)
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
	proj := mgl32.Perspective(float32(55*math.Pi/180), aspect, 0.05, 400)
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
