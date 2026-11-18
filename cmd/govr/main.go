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
	"math/rand"
	"os"
	"runtime"

	"github.com/go-gl/glfw/v3.3/glfw"
	"github.com/go-gl/mathgl/mgl32"

	"govr/internal/audio"
	"govr/internal/gfx"
	"govr/internal/gl"
	"govr/internal/scene"
	"govr/internal/vr"
)

type app struct {
	win      *glfw.Window
	renderer *gfx.Renderer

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

	lastTime float64
	dt       float32

	// The model is fixed in the world; locomotion moves the player rig.
	rigPos      mgl32.Vec3
	rigYaw      float32
	rigY        float32
	vy          float32
	grounded    bool
	turnArmed   bool
	jumpHeld    bool
	viewPitch   float32
	orbit       bool
	platforms   []scene.Platform
	fireworks   *gfx.Fireworks
	cleared     [7]bool
	warpAt      float64
	warpLevel   int
	respawnPos  mgl32.Vec3
	respawnY    float32
	airJumps    int
	dashT       float32
	dashCd      float32
	dashDir     mgl32.Vec3
	jumpBuffer  float32
	dashBuffer  float32
	stepTimer   float32
	stepSide    bool
	carryVel    mgl32.Vec3
	carryDrag   float32
	glideVel    mgl32.Vec3
	glideHeld   bool
	glideOn     bool
	gliderYaw   float32
	course      int
	rings       []scene.Ring
	ringsHit    int
	prevZ       float32
	inputDir    mgl32.Vec3
	lastBoom    int
	lastActions vr.Actions
	actionsOK   bool
	windGain    float32
	windPitch   float32
	showGoal    scene.Platform
	showUntil   float64
	goalNeon    scene.Platform
	onGoal      bool
	animals     []animal
	balloons    []balloon
	// Glass coaster: unlocked after clearing course 6, boarded at the south gate.
	coasterPath     *scene.CoasterPath
	coasterCar      int
	gliderMesh      int
	coasterUnlocked bool

	// Motorcycle: parked on the meadow below the east gate.
	bikeMesh      int
	bikePos       mgl32.Vec3
	bikeYaw       float32
	bikeSpeed     float32
	bikeSteer     float32
	bikeLean      float32
	bikeThrottle  float32
	bikeRiding    bool
	bikeWet       bool
	bikeFallen    bool
	bikeFallRoll  float32
	bikeFallYaw   float32
	bikeRightAt   float64
	bikeCd        float64
	bikeJumpHeld  bool
	bikePrevThr   float32
	bikePrevBrake float32
	bikeSplashT   float32
	bikeStartedAt float64
	bikeKnock     mgl32.Vec3
	bikeVY        float32
	bikeSpin      float32
	// bikeNeedLeave keeps the bike from re-boarding itself the moment the rider
	// jumps off next to it: the player has to step away first.
	bikeNeedLeave bool
	// Y's destination state machine: the last start platform (plaza or a course
	// start) the player stood on.
	returnPos  mgl32.Vec3
	returnYaw  float32
	returnName string
	// Horses: a free-running herd; the rider can glide onto a back and ride.
	horses        []horse
	horseMesh     int
	horseRiding   int
	horseJumpHeld bool
	horsePitch    float32
	horseBob      float32
	bikeSplash    *gfx.Splash
	obstacles     []scene.Obstacle
	startleCd     float64
	// Crash camera: a full roll while the rider is thrown off the bike.
	viewRoll     float32
	viewTilt     float32
	crashFlipT   float32
	crashFlipDir float32
	riding       bool
	rideS, rideV float32
	rideT        float32
	rideThrottle float32
	rideBraking  bool
	rideStopped  bool
	rideStopAt   float64
	rideModel    mgl32.Mat4
	rideJumpHeld bool
	coasterCd    float64
	finished     bool
	rng          *rand.Rand
	dashHeld     bool
	backHeld     bool
	vrDebug      bool
	lastDebug    float64
	dbgStick     [2]float32
	dbgMove      mgl32.Vec3
	dbgYawStart  float32
}

// defaultWindowMSAA keeps the desktop window antialiased, except on arm64:
// Steam Frame's GLX runs through zink, where swapping a multisampled default
// framebuffer segfaults inside the driver.
func defaultWindowMSAA() int {
	if runtime.GOARCH == "arm64" {
		return 0
	}
	return 4
}

func main() {
	runtime.LockOSThread()

	desktop := flag.Bool("desktop", false, "skip VR and open the desktop preview only")
	width := flag.Int("width", 1280, "window width")
	height := flag.Int("height", 800, "window height")
	shotPath := flag.String("screenshot", "", "render a few frames, write this PNG, then exit")
	eyeShot := flag.String("eye-shot", "", "write the first rendered eye textures to <prefix>-eye0.png/-eye1.png")
	shotFrames := flag.Int("frames", 40, "frames to render before -screenshot")
	sceneName := flag.String("scene", "plaza", "backdrop scene: plaza or void")
	startLevel := flag.Int("level", 1, "start on this course (1-6), skipping the earlier ones")
	eyeScale := flag.Float64("eye-scale", 1.0, "per-eye texture scale relative to SteamVR's recommendation")
	msaa := flag.Int("msaa", 4, "per-eye MSAA samples (0 disables multisampling)")
	winMSAA := flag.Int("win-msaa", defaultWindowMSAA(), "window framebuffer MSAA samples (0 disables)")
	vrDebug := flag.Bool("vr-debug", false, "log controller input and teleport aiming once per second")
	orbitCam := flag.Bool("orbit", false, "desktop only: use the orbit preview camera instead of following the player")
	coasterStart := flag.Bool("coaster", false, "debug: start at the south-gate coaster station with it unlocked")
	coasterAt := flag.Float64("coaster-at", 0, "debug: start the coaster ride at this track distance in metres")
	bikeStart := flag.Bool("bike", false, "debug: start on the meadow a few metres behind the motorcycle")
	horseStart := flag.Bool("horse", false, "debug: start gliding above the horse herd")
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
	glfw.WindowHint(glfw.Samples, *winMSAA)

	win, err := glfw.CreateWindow(*width, *height, "govr — sky courses in SteamVR", nil, nil)
	if err != nil {
		log.Fatalf("create window: %v", err)
	}
	win.MakeContextCurrent()

	log.Printf("glfw %s", glfw.GetVersionString())
	if err := gl.Init(); err != nil {
		log.Fatalf("gl.Init: %v", err)
	}
	log.Printf("GL: %s", gl.Version())

	var backdrop *scene.Scene
	var platforms []scene.Platform
	var rings []scene.Ring
	switch *sceneName {
	case "plaza":
		backdrop = scene.Plaza()
	case "void", "":
	default:
		log.Fatalf("unknown -scene %q (want plaza or void)", *sceneName)
	}
	if backdrop != nil {
		log.Printf("scene %q: %d parts, %d platforms, %d rings",
			backdrop.Name, len(backdrop.Parts), len(backdrop.Platforms), len(backdrop.Rings))
		bg = [3]float32{backdrop.FogColor[0], backdrop.FogColor[1], backdrop.FogColor[2]}
		platforms = backdrop.Platforms
		rings = backdrop.Rings
	}

	renderer, err := gfx.New(backdrop)
	if err != nil {
		log.Fatalf("renderer: %v", err)
	}
	fireworks, err := gfx.NewFireworks()
	if err != nil {
		log.Fatalf("fireworks: %v", err)
	}

	cam := gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0}
	if backdrop != nil {
		cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.05, -3.0}, Yaw: 0.20, Pitch: 0.14, Dist: 6.0}
	}

	a := &app{
		course:     *startLevel,
		win:        win,
		renderer:   renderer,
		cam:        cam,
		hasScene:   backdrop != nil,
		vrDebug:    *vrDebug,
		rigPos:     mgl32.Vec3{0, 0, 0},
		grounded:   true,
		turnArmed:  true,
		orbit:      *orbitCam,
		platforms:  platforms,
		rings:      rings,
		fireworks:  fireworks,
		respawnPos: mgl32.Vec3{0, 0, scene.RespawnZ},
		returnPos:  mgl32.Vec3{0, 0, 0},
		returnName: "plaza",
		lastTime:   glfw.GetTime(),
	}
	if a.orbit {
		log.Printf("orbit preview camera (player-follow camera disabled)")
	}
	a.rng = rand.New(rand.NewSource(20261116))
	a.spawnAnimals()
	a.spawnBalloons()
	a.coasterPath = scene.Coaster()
	a.coasterCar = -1
	a.gliderMesh = -1
	a.bikeMesh = -1
	a.horseMesh = -1
	a.horseRiding = -1
	if backdrop != nil {
		a.obstacles = backdrop.Obstacles
	}
	sx, sz, syaw := scene.MotorcycleSpawn()
	if top, ok := scene.ValleyTop(sx, sz); ok {
		a.bikePos = mgl32.Vec3{sx, top, sz}
	} else {
		a.bikePos = mgl32.Vec3{sx, 0, sz}
	}
	a.bikeYaw = syaw
	if a.renderer != nil {
		if car, err := a.renderer.AddProp(scene.CoasterCar()); err == nil {
			a.coasterCar = car
		} else {
			log.Printf("coaster car: %v", err)
		}
		if glider, err := a.renderer.AddProp(scene.GliderMesh()); err == nil {
			a.gliderMesh = glider
		} else {
			log.Printf("glider: %v", err)
		}
		if bike, err := a.renderer.AddProp(scene.MotorcycleMesh()); err == nil {
			a.bikeMesh = bike
		} else {
			log.Printf("motorcycle mesh: %v", err)
		}
	}
	if splash, err := gfx.NewSplash(); err == nil {
		a.bikeSplash = splash
	} else {
		log.Printf("splash particles: %v", err)
	}
	a.rideModel = mgl32.Ident4()
	if *coasterStart {
		a.coasterUnlocked = true
		a.finished = true
		a.course = 6
		a.rigPos = mgl32.Vec3{0, 0, 2}
		a.rigY = 0
		a.rigYaw = math.Pi
		a.respawnPos = a.rigPos
		a.respawnY = 0
		log.Printf("coaster debug start: walk south along the platform to board")
		if *coasterAt > 0 {
			a.startCoaster(float32(*coasterAt))
		}
	}

	if a.renderer != nil {
		a.renderer.SetCoasterVisible(a.coasterUnlocked)
	}

	if *bikeStart {
		// Three-quarters view from behind-left, so the bike's silhouette reads.
		a.rigPos = mgl32.Vec3{a.bikePos[0] - 2.6, a.bikePos[1], a.bikePos[2] + 2.4}
		a.rigY = a.bikePos[1]
		a.rigYaw = float32(math.Atan2(-2.6, 2.4))
		a.prevZ = a.rigPos[2]
		a.grounded = true
		a.respawnPos = a.rigPos
		a.respawnY = a.rigY
		log.Printf("bike debug start: motorcycle at (%.1f, %.1f)", a.bikePos[0], a.bikePos[2])
	}

	if *startLevel != 1 {
		if *startLevel < 1 || *startLevel >= len(courseSpawns) {
			log.Fatalf("unknown -level %d (want 1-%d)", *startLevel, len(courseSpawns)-1)
		}
		spawn := courseSpawns[*startLevel]
		a.rigPos = mgl32.Vec3{spawn.x, 0, spawn.z}
		a.rigY = spawn.top
		a.prevZ = spawn.z
		a.rigYaw = spawn.yaw
		a.respawnPos = a.rigPos
		a.respawnY = a.rigY
		log.Printf("starting on level %d: %s", *startLevel, spawn.name)
	}

	if *horseStart && len(a.horses) > 0 {
		h := a.horses[0]
		a.course = 6 // gliding unlocked, so the drop is gentle
		a.rigPos = mgl32.Vec3{h.pos[0], h.pos[1] + 6, h.pos[2]}
		a.rigY = h.pos[1] + 6
		a.vy = 0
		a.grounded = false
		log.Printf("horse debug start: above the herd at (%.1f, %.1f)", h.pos[0], h.pos[2])
	}

	a.updateReturnAnchor()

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
			// The right-hand X has no legacy button bit; the action manifest
			// binds it (and only it) to the dash action. SteamVR wants an
			// absolute manifest path.
			if manifest, err := unpackActions(); err != nil {
				log.Printf("dash action manifest: %v (dash falls back to grip)", err)
			} else if err := vr.InitActions(manifest); err != nil {
				log.Printf("dash action manifest: %v (dash falls back to grip)", err)
			} else {
				log.Printf("dash bound to right X via %s", manifest)
			}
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
				rt, err := gl.NewRenderTarget(ew, eh, int32(*msaa))
				if err != nil {
					log.Fatalf("eye render target: %v", err)
				}
				a.eyes[eye] = rt
			}
			log.Printf("VR active: %dx%d per eye (scale %.2f, msaa %dx), tracking=standing",
				ew, eh, *eyeScale, *msaa)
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

	if err := audio.Init(); err != nil {
		log.Printf("audio: %v — running silent", err)
	} else {
		defer audio.Close()
		log.Printf("audio: OpenAL ready (procedural clips)")
	}

	frame := 0
	lastLog := 0.0
	lastFrame := 0
	shotFramesDone := 0
	a.eyeShot = *eyeShot
	for !win.ShouldClose() {
		glfw.PollEvents()
		a.handleInput()
		a.advanceTime()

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
		}
		if a.riding {
			a.updateCoaster(a.dt)
		} else if a.bikeRiding {
			if a.updateBike(a.dt, glfw.GetTime()) {
				// The rider jumped off or crashed: fall with the thrown momentum.
				a.updatePhysics(a.dt)
			}
		} else if a.onHorse() {
			if a.horseJumpPressed() {
				a.dismountHorse()
				a.updatePhysics(a.dt)
			}
		} else {
			if a.vrActive {
				a.updateFromController(a.dt)
			} else {
				a.updateDesktop(a.dt)
			}
			a.updatePhysics(a.dt)
			a.checkHorseMount()
			a.updateReturnAnchor()
			a.checkGoal()
			a.updateWarp()
			a.checkCoasterBoard()
			a.checkBikeBoard(glfw.GetTime())
			a.updateBikeIdle(a.dt, glfw.GetTime())
		}
		a.updateHorses(a.dt)
		a.updateViewFlip(a.dt)
		a.updateFireworks(glfw.GetTime())
		a.updateGoalNeon()
		a.updateAudio(a.dt, glfw.GetTime())
		a.updateAnimals(a.dt)
		a.pushAnimals()
		a.pushProps(float32(glfw.GetTime()))
		if a.fireworks != nil {
			a.fireworks.Update(a.dt)
		}
		if a.bikeSplash != nil {
			a.bikeSplash.Update(a.dt)
		}

		if a.vrActive {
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
			if dt := t - lastLog; dt > 0 {
				log.Printf("fps: %.0f (vr=%v)", float64(frame-lastFrame)/dt, a.vrActive)
			}
			lastFrame = frame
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

// advanceTime integrates the frame clock.
func (a *app) advanceTime() {
	now := glfw.GetTime()
	dt := float32(now - a.lastTime)
	a.lastTime = now
	if dt < 0 {
		dt = 0
	}
	if dt > 0.1 {
		dt = 0.1 // avoid a huge jump after a stall
	}
	a.dt = dt
}

func (a *app) handleInput() {
	if a.win.GetKey(glfw.KeyEscape) == glfw.Press {
		a.win.SetShouldClose(true)
	}
	if a.win.GetKey(glfw.KeyR) == glfw.Press {
		if a.orbitCamera() {
			if a.hasScene {
				a.cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.05, -3.0}, Yaw: 0.20, Pitch: 0.14, Dist: 6.0}
			} else {
				a.cam = gfx.OrbitCamera{Target: mgl32.Vec3{0, 1.0, -2}, Yaw: 0.32, Pitch: 0.10, Dist: 3.0}
			}
		} else {
			a.rigYaw = 0
			a.viewPitch = 0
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

	orbit := a.orbitCamera()
	switch {
	case orbit && left:
		a.cam.Yaw -= dx * 0.008
		a.cam.Pitch = clamp(a.cam.Pitch+dy*0.008, -1.35, 1.35)
	case orbit && right:
		// Pan the orbit target in the camera's screen plane.
		rightDir := mgl32.Vec3{
			float32(math.Cos(float64(a.cam.Yaw))), 0, -float32(math.Sin(float64(a.cam.Yaw))),
		}
		upDir := mgl32.Vec3{0, 1, 0}
		scale := a.cam.Dist * 0.0012
		a.cam.Target = a.cam.Target.Add(rightDir.Mul(-dx * scale)).Add(upDir.Mul(dy * scale))
	case !orbit && left && !a.vrActive:
		// First-person look: yaw turns the rig, pitch only tilts the window view.
		a.rigYaw = wrapAngle(a.rigYaw - dx*0.005)
		a.viewPitch = clamp(a.viewPitch-dy*0.005, -1.3, 1.3)
	}

	if orbit && a.scroll != 0 {
		a.cam.Dist = clamp(a.cam.Dist*float32(math.Exp(-a.scroll*0.12)), 1.1, 16)
	}
	a.scroll = 0
}

// orbitCamera reports whether the desktop window uses the orbit preview
// instead of following the player. The mesh-only scene has no player space,
// so it always keeps the orbit rig.
func (a *app) orbitCamera() bool { return a.orbit || !a.hasScene }

const (
	// walkSpeed is the stick speed while standing on something. The player asked
	// for a brisker walk, so it is 50% up on the old 2.2 m/s.
	walkSpeed = 3.3 // metres per second on the left stick or WASD
	// airSpeed keeps the old pace in the air: every course gap is calibrated
	// against the air-step reach (cmd/govr/level_test.go), so raising this would
	// quietly let a single jump clear the stone steps.
	airSpeed = 2.2
	// snapTurn is how far one flick of the right stick turns. Continuous yaw in
	// first person is the classic comfort problem; snapping 30° at a time is what
	// most VR titles default to.
	snapTurn float32 = math.Pi / 6
	// turnOn is the stick deflection that triggers a snap; turnOff is how far it
	// has to fall back before the next one can fire, so one push = one step.
	turnOn    = 0.6
	turnOff   = 0.25
	gravity   = 11.0
	jumpSpeed = 5.6
	stepUp    = 0.35
	// bounceSpeed is the trampoline launch: an apex of about 4.4 m, which is
	// what makes the second course's 3.6 m deck spacing work.
	bounceSpeed = 9.85
	// The dash is a short forward burst that keeps dashKeep of its speed as
	// decaying inertia afterwards, so it slides out instead of stopping dead.
	// Burst plus slide covers about 2.1 m and is additive to stick movement.
	dashSpeed    = 9.0
	dashDuration = 0.16
	dashKeep     = 0.6
	dashDrag     = 8.0
	dashCooldown = 0.7
	// A press slightly before landing or before the cooldown ends is kept for
	// this long, so a valid input is not dropped just because it arrived one or
	// two frames early.
	jumpBufferTime = 0.12
	dashBufferTime = 0.18
	// A glide hands its speed over the same way, but with a longer slide so
	// landing out of a glide keeps you moving.
	glideKeep = 0.7
	glideDrag = 4.0
	// A boost ring shoves the player forward and stops the fall for a moment.
	ringBoost = 14.0
	ringDrag  = 1.0
	// Gliding caps the fall speed and lets the player drift faster than a walk
	// while holding B in the air.
	glideFallSpeed = 1.5
	glideGravity   = 0.25
	glideSpeed     = 5.0
	// A short forward lunge on takeoff, so a running jump feels like one move
	// instead of a pure vertical hop. Peak 3.2 m/s decaying at 18/s adds about
	// 0.18 m, which stays inside the level gaps' tuning.
	jumpBoost     = 3.2
	jumpBoostDrag = 18.0
	// warpDelay is how long the fireworks play before the next teleport.
	warpDelay = 6.0
	// showSeconds caps a clear show even if the player stays on the goal.
	showSeconds = 5.0
)

// updateDesktop drives the player rig from the keyboard when no headset is
// driving it: WASD walks, Space hops, the mouse looks around.
// animal is one critter grazing or wandering the meadow.
type animal struct {
	mesh     int
	pos      mgl32.Vec3
	yaw      float32
	speed    float32
	hop      bool    // rabbits bound instead of walking
	fly      bool    // butterflies and dragonflies hover instead of walking
	flap     float32 // wing roll for flyers
	flapRate float32
	head     float32 // nose-down pitch, 0 level and ~0.85 grazing
	grazing  bool
	timer    float32
	target   mgl32.Vec3
	phase    float32
	// flee counts down while the animal bolts away from a moving motorcycle.
	flee float32
	// Hit by the bike: it flies, tumbles, screams, then bolts away on landing.
	airborne bool
	vy       float32
	knock    mgl32.Vec3
	spin     float32
	hitCd    float32
}

// balloon is one runtime hot-air balloon drifting over the valley.
type balloon struct {
	mesh int
	spot scene.BalloonSpot
}

// spawnAnimals uploads the animal meshes and scatters the herd over the meadow.
func (a *app) spawnAnimals() {
	if a.renderer == nil {
		return
	}
	sheep, err := a.renderer.AddCritter(scene.SheepMesh())
	if err != nil {
		log.Printf("sheep mesh: %v", err)
		return
	}
	squirrel, err := a.renderer.AddCritter(scene.SquirrelMesh())
	if err != nil {
		log.Printf("squirrel mesh: %v", err)
		return
	}
	rabbit, err := a.renderer.AddCritter(scene.RabbitMesh())
	if err != nil {
		log.Printf("rabbit mesh: %v", err)
		return
	}
	scatter := func(mesh, count int, margin, speed float32, hop bool) {
		for placed := 0; placed < count; {
			x := (a.rng.Float32()*2 - 1) * 140
			z := (a.rng.Float32()*2 - 1) * 140
			top, ok := scene.ValleyTop(x, z)
			if !ok || !scene.ValleySpotFree(x, z, margin) {
				continue
			}
			a.animals = append(a.animals, animal{
				mesh:    mesh,
				pos:     mgl32.Vec3{x, top, z},
				yaw:     a.rng.Float32() * 2 * math.Pi,
				speed:   speed,
				hop:     hop,
				grazing: true,
				timer:   1 + a.rng.Float32()*4,
			})
			placed++
		}
	}
	scatter(sheep, 16, 5, 0.55, false)
	scatter(squirrel, 10, 3, 1.6, false)
	scatter(rabbit, 8, 2, 1.15, true)

	// Shore life: butterflies drift slowly, dragonflies dart.
	butterfly, err := a.renderer.AddCritter(scene.ButterflyMesh())
	if err != nil {
		log.Printf("butterfly mesh: %v", err)
		return
	}
	dragonfly, err := a.renderer.AddCritter(scene.DragonflyMesh())
	if err != nil {
		log.Printf("dragonfly mesh: %v", err)
		return
	}
	a.spawnFlyers(butterfly, 2, 0.8, 9.0)
	a.spawnFlyers(dragonfly, 2, 2.0, 20.0)
	a.spawnHorses()
}

// spawnBalloons uploads the hot-air balloons that drift over the valley.
func (a *app) spawnBalloons() {
	if a.renderer == nil {
		return
	}
	for _, spot := range scene.BalloonSpots() {
		mesh, err := a.renderer.AddProp(scene.BalloonMesh(spot))
		if err != nil {
			log.Printf("balloon mesh: %v", err)
			return
		}
		a.balloons = append(a.balloons, balloon{mesh: mesh, spot: spot})
	}
}

// shoreRadius maps t in [0,1) onto the outer part of the shore band, so the
// insects stay over the grass and reeds rather than the open water.
func shoreRadius(t, inner, outer float32) float32 {
	return inner + (outer-inner)*(0.35+0.65*t)
}

// spawnFlyers scatters hovering critters around the lake shore.
func (a *app) spawnFlyers(mesh, count int, speed, flapRate float32) {
	lx, lz := scene.LakeCentre()
	inner, outer := scene.LakeShore()
	for placed, tries := 0, 0; placed < count && tries < count*60; tries++ {
		ang := a.rng.Float32() * 2 * math.Pi
		dist := shoreRadius(a.rng.Float32(), inner, outer)
		x := lx + sinf(ang)*dist
		z := lz + cosf(ang)*dist
		top, ok := scene.ValleyTop(x, z)
		if !ok {
			continue
		}
		an := animal{
			mesh:     mesh,
			pos:      mgl32.Vec3{x, top + 0.45 + a.rng.Float32()*1.1, z},
			yaw:      a.rng.Float32() * 2 * math.Pi,
			speed:    speed,
			fly:      true,
			flapRate: flapRate * (0.85 + 0.3*a.rng.Float32()),
			timer:    1 + a.rng.Float32()*3,
		}
		a.hoverTarget(&an)
		a.animals = append(a.animals, an)
		placed++
	}
}

// hoverTarget picks the next spot for a flyer: a short arc along the shore band
// from where it is now, so it keeps drifting over the reeds in one corner of the
// lake rather than touring the whole bank.
func (a *app) hoverTarget(an *animal) {
	lx, lz := scene.LakeCentre()
	inner, outer := scene.LakeShore()
	curA := float32(math.Atan2(float64(an.pos[0]-lx), float64(an.pos[2]-lz)))
	for tries := 0; tries < 12; tries++ {
		ang := curA + (a.rng.Float32()*2-1)*1.0
		dist := shoreRadius(a.rng.Float32(), inner, outer)
		x := lx + sinf(ang)*dist
		z := lz + cosf(ang)*dist
		top, ok := scene.ValleyTop(x, z)
		if !ok {
			continue
		}
		an.target = mgl32.Vec3{x, top + 0.45 + a.rng.Float32()*1.3, z}
		an.timer = 2 + a.rng.Float32()*4
		return
	}
	an.timer = 2
}

// moveFlyer drifts a butterfly or dragonfly along the lake shore, flapping as it
// goes. It steers in polar coordinates around the lake: a straight line between
// two points on the bank cuts a chord across the open water.
func (a *app) moveFlyer(an *animal, dt float32) {
	an.phase += dt
	an.flap = 0.15 + 0.55*absf(sinf(an.phase*an.flapRate))

	lx, lz := scene.LakeCentre()
	cx, cz := an.pos[0]-lx, an.pos[2]-lz
	curR := float32(math.Sqrt(float64(cx*cx + cz*cz)))
	curA := float32(math.Atan2(float64(cx), float64(cz)))
	tx, tz := an.target[0]-lx, an.target[2]-lz
	tarR := float32(math.Sqrt(float64(tx*tx + tz*tz)))
	tarA := float32(math.Atan2(float64(tx), float64(tz)))

	an.timer -= dt
	dA := wrapAngle(tarA - curA)
	dR := tarR - curR
	dy := an.target[1] - an.pos[1]
	if (absf(dA) < 0.05 && absf(dR) < 0.3 && absf(dy) < 0.3) || an.timer <= 0 {
		a.hoverTarget(an)
		return
	}

	step := an.speed * dt
	// Both the arc and the radius move at most one step per frame, so the radius
	// only ever travels between two shore values and never sweeps over water.
	if curR > 0.5 {
		dA = maxf(-step/curR, minf(step/curR, dA))
	}
	dR = maxf(-step, minf(step, dR))
	curA += dA
	curR += dR
	an.pos[0] = lx + sinf(curA)*curR
	an.pos[2] = lz + cosf(curA)*curR
	an.pos[1] += maxf(-step, minf(step, dy))
	if top, ok := scene.ValleyTop(an.pos[0], an.pos[2]); ok && an.pos[1] < top+0.35 {
		an.pos[1] = top + 0.35
	}

	wantYaw := float32(math.Atan2(float64(-(an.target[0] - an.pos[0])), float64(-(an.target[2] - an.pos[2]))))
	an.yaw = wrapAngle(an.yaw + wrapAngle(wantYaw-an.yaw)*minf(1, 5*dt))
}

// updateAnimals walks the herd: graze for a few seconds, amble to a nearby patch
// of open grass, graze again. Everything stays on the terrain.
func (a *app) updateAnimals(dt float32) {
	const grazePitch float32 = 0.85
	for i := range a.animals {
		an := &a.animals[i]
		if an.fly {
			a.moveFlyer(an, dt)
			continue
		}
		if an.hitCd > 0 {
			an.hitCd -= dt
		}
		if a.stepAirborneAnimal(an, dt) {
			continue
		}
		a.scareFromBike(an, glfw.GetTime())
		if an.flee > 0 {
			a.stepFlee(an, dt)
			continue
		}
		want := float32(0)
		if an.grazing {
			want = grazePitch
		}
		an.head += (want - an.head) * minf(1, 6*dt)

		if an.grazing {
			an.timer -= dt
			if an.timer > 0 {
				continue
			}
			for tries := 0; tries < 10; tries++ {
				ang := a.rng.Float32() * 2 * math.Pi
				dist := 3 + a.rng.Float32()*7
				tx := an.pos[0] + sinf(ang)*dist
				tz := an.pos[2] + cosf(ang)*dist
				if scene.ValleySpotFree(tx, tz, 2) {
					an.target = mgl32.Vec3{tx, 0, tz}
					an.grazing = false
					break
				}
			}
			if an.grazing {
				an.timer = 1.5
			}
			continue
		}

		dx := an.target[0] - an.pos[0]
		dz := an.target[2] - an.pos[2]
		d := float32(math.Hypot(float64(dx), float64(dz)))
		if d < 0.35 {
			an.grazing = true
			an.timer = 2 + a.rng.Float32()*5
			continue
		}
		// Forward is (-sin yaw, -cos yaw), so this faces the target.
		wantYaw := float32(math.Atan2(float64(-dx), float64(-dz)))
		an.yaw = wrapAngle(an.yaw + wrapAngle(wantYaw-an.yaw)*minf(1, 4*dt))
		step := an.speed * dt
		an.pos[0] += dx / d * step
		an.pos[2] += dz / d * step
		an.phase += step * 7
		if top, ok := scene.ValleyTop(an.pos[0], an.pos[2]); ok {
			an.pos[1] = top
		}
	}
}

// pushAnimals hands the current herd poses to the renderer.
func (a *app) pushAnimals() {
	if a.renderer == nil || (len(a.animals) == 0 && len(a.horses) == 0) {
		return
	}
	draws := make([]gfx.CritterDraw, 0, len(a.animals)+len(a.horses))
	for _, an := range a.animals {
		y := an.pos[1]
		if !an.grazing {
			if an.hop {
				y += 0.16 * absf(sinf(an.phase*1.6))
			} else {
				y += 0.02 * sinf(an.phase)
			}
		}
		draws = append(draws, gfx.CritterDraw{
			Mesh: an.mesh,
			Pos:  mgl32.Vec3{an.pos[0], y, an.pos[2]},
			Yaw:  an.yaw,
			Head: an.head,
			Flap: an.flap,
		})
	}
	for _, h := range a.horses {
		draws = append(draws, gfx.CritterDraw{
			Mesh:    h.mesh,
			Pos:     h.pos,
			Yaw:     h.yaw,
			Head:    h.head,
			Gait:    h.gait,
			GaitAmp: h.gaitAmp,
		})
	}
	a.renderer.SetCritters(draws)
}

// pushProps hands the drifting balloons and the coaster car to the renderer.
func (a *app) pushProps(t float32) {
	if a.renderer == nil {
		return
	}
	draws := make([]gfx.PropDraw, 0, len(a.balloons)+2)
	if !a.gliding() {
		a.gliderYaw = a.facingYaw()
	}
	if a.gliderMesh >= 0 && a.gliding() {
		target := a.facingYaw()
		delta := wrapAngle(target - a.gliderYaw)
		blend := a.dt / 3
		if blend > 1 {
			blend = 1
		}
		a.gliderYaw = wrapAngle(a.gliderYaw + delta*blend)
		roll := -0.18*a.dbgStick[0] + 0.03*sinf(t*2.1)
		draws = append(draws, gfx.PropDraw{
			Mesh:        a.gliderMesh,
			Pos:         [3]float32{a.rigPos[0], a.rigY, a.rigPos[2]},
			Yaw:         a.gliderYaw,
			Roll:        roll,
			Pitch:       0.04 * cosf(t*1.7),
			DoubleSided: true,
		})
	}
	if a.coasterUnlocked && a.coasterCar >= 0 && a.coasterPath != nil {
		m := a.rideModel
		if !a.riding {
			m = coasterModel(a.coasterPath.At(0))
		}
		draws = append(draws, gfx.PropDraw{Mesh: a.coasterCar, Matrix: m, MatrixSet: true, Transparent: true, Alpha: 0.35})
	}
	if a.bikeMesh >= 0 {
		yaw, roll := a.bikeYaw, float32(0)
		if a.bikeFallen {
			yaw, roll = a.bikeFallYaw, a.bikeFallRoll
		} else if a.bikeRiding {
			roll = a.bikeLean
		}
		draws = append(draws, gfx.PropDraw{
			Mesh: a.bikeMesh,
			Pos:  [3]float32{a.bikePos[0], a.bikePos[1], a.bikePos[2]},
			Yaw:  yaw,
			Roll: roll,
		})
	}
	for _, b := range a.balloons {
		pos, yaw, roll, pitch := b.spot.At(t)
		draws = append(draws, gfx.PropDraw{
			Mesh:  b.mesh,
			Pos:   pos,
			Yaw:   yaw,
			Roll:  roll,
			Pitch: pitch,
		})
	}
	if len(draws) > 0 {
		a.renderer.SetProps(draws)
	}
}

// coasterModel turns a track pose into the car/seat frame: X right, Y up and
// Z backwards along the tangent (models are authored facing -Z).
func coasterModel(p scene.CoasterPose) mgl32.Mat4 {
	var m mgl32.Mat4
	m[0], m[1], m[2] = p.Right[0], p.Right[1], p.Right[2]
	m[4], m[5], m[6] = p.Up[0], p.Up[1], p.Up[2]
	m[8], m[9], m[10] = -p.Tangent[0], -p.Tangent[1], -p.Tangent[2]
	m[12] = p.Pos[0] + p.Up[0]*0.12
	m[13] = p.Pos[1] + p.Up[1]*0.12
	m[14] = p.Pos[2] + p.Up[2]*0.12
	m[15] = 1
	return m
}

// checkCoasterBoard starts a lap when an unlocked coaster and the player are
// both at the south-gate station.
func (a *app) checkCoasterBoard() {
	if a.riding || !a.coasterUnlocked || a.coasterPath == nil || !a.grounded {
		return
	}
	if glfw.GetTime() < a.coasterCd {
		return
	}
	p := scene.CoasterStationPoint()
	dx, dz := a.rigPos[0]-p[0], a.rigPos[2]-p[2]
	if dx*dx+dz*dz > 2.4*2.4 || absf(a.rigY) > 1.2 {
		return
	}
	a.startCoaster(0)
}

// startCoaster puts the player in the car at track distance s.
func (a *app) startCoaster(s float32) {
	if a.coasterPath == nil {
		return
	}
	a.riding = true
	a.rideS, a.rideV, a.rideT = s, 18, 0
	a.rideBraking, a.rideStopped, a.rideStopAt = false, false, 0
	a.rideJumpHeld = true
	pose := a.coasterPath.At(s)
	a.rideModel = coasterModel(pose)
	a.rigPos = mgl32.Vec3{pose.Pos[0], pose.Pos[1], pose.Pos[2]}
	a.rigY = pose.Pos[1]
	a.rigYaw = wrapAngle(float32(math.Atan2(float64(-pose.Tangent[0]), float64(-pose.Tangent[2]))))
	a.vy = 0
	a.grounded = true
	log.Printf("coaster: boarding at %.0f m of %.0f m glass track", s, a.coasterPath.Length())
}

// readRideInput reads the left stick's forward/back axis (or W/S on the
// desktop) and the jump button while riding. Positive throttle accelerates,
// negative brakes; jump dismounts.
func (a *app) readRideInput() (throttle float32, jump bool) {
	if a.vrActive {
		if act, ok := vr.ReadActions(); ok {
			return act.MoveY, act.Jump
		}
		if _, st, ok := vr.Controller(vr.LeftHand); ok {
			return st.AxisY, st.A
		}
		return 0, false
	}
	if a.win == nil {
		return 0, false
	}
	if a.win.GetKey(glfw.KeyW) == glfw.Press || a.win.GetKey(glfw.KeyUp) == glfw.Press {
		throttle++
	}
	if a.win.GetKey(glfw.KeyS) == glfw.Press || a.win.GetKey(glfw.KeyDown) == glfw.Press {
		throttle--
	}
	return throttle, a.win.GetKey(glfw.KeySpace) == glfw.Press
}

// updateCoaster advances the car along the track. Gravity along the slope
// speeds it up on descents and slows it on climbs; the stick's forward/back
// axis adds throttle, with no upper speed cap.
func (a *app) updateCoaster(dt float32) {
	if a.coasterPath == nil {
		return
	}
	throttle, jump := a.readRideInput()
	if jump && !a.rideJumpHeld {
		a.dismountCoaster()
		return
	}
	a.rideJumpHeld = jump
	if a.rideStopped {
		if glfw.GetTime() >= a.rideStopAt+0.8 {
			a.finishCoaster()
		}
		return
	}
	prevThrottle := a.rideThrottle
	a.rideThrottle = throttle
	if a.rideThrottle > 0.25 && prevThrottle <= 0.25 {
		audio.Play(audio.Accel, 0.7)
	}
	if a.rideThrottle < -0.25 && prevThrottle >= -0.25 {
		audio.Play(audio.Brake, 0.7)
	}
	pose := a.coasterPath.At(a.rideS)
	// Forced smooth braking for the final stretch: target = sqrt(2*a*remain),
	// so the car reaches zero exactly at the gate even from a high speed.
	const stopDecel = float32(2.2)
	remaining := a.coasterPath.Length() - a.rideS
	v := a.rideV
	braking := remaining < 100+a.rideV*a.rideV/(2*stopDecel)
	if braking {
		if !a.rideBraking {
			a.rideBraking = true
			audio.Play(audio.Brake, 0.8)
		}
		v = brakeSpeed(v, remaining, stopDecel)
	} else {
		a.rideBraking = false
		minV := float32(14)
		if a.rideS < 480 {
			minV = 18 // the climb out of the station is a lift, not a stall
		}
		v = advanceRideSpeed(a.rideV, pose.Tangent[1], a.rideThrottle, minV, dt)
	}
	next := a.rideS + v*dt
	if next >= a.coasterPath.Length() || (remaining < 0.2 && v < 0.6) {
		a.rideS = a.coasterPath.Length()
		a.rideV = 0
		a.rideStopped = true
		a.rideStopAt = glfw.GetTime()
		return
	}
	a.rideS = next
	a.rideV = v
	a.rideT += dt
	pose = a.coasterPath.At(next)
	a.rideModel = coasterModel(pose)
	a.rigPos = mgl32.Vec3{pose.Pos[0], pose.Pos[1], pose.Pos[2]}
	a.rigY = pose.Pos[1]
	a.rigYaw = wrapAngle(float32(math.Atan2(float64(-pose.Tangent[0]), float64(-pose.Tangent[2]))))
}

// advanceRideSpeed applies gravity along the slope, drag and the player's
// throttle. There is deliberately no upper clamp: holding forward keeps
// accelerating until drag matches the input.
func advanceRideSpeed(v, tangentY, throttle, minV, dt float32) float32 {
	v += (-tangentY*gravity*1.15 - 0.002*v*absf(v)) * dt
	if throttle > 0 {
		v += throttle * 18 * dt
	} else if throttle < 0 {
		v += throttle * 24 * dt
	}
	if v < minV {
		v = minV
	}
	return v
}

// brakeSpeed caps speed against the distance left so the car stops smoothly
// at the gate: target = sqrt(2*a*remaining).
func brakeSpeed(v, remaining, decel float32) float32 {
	if remaining <= 0 {
		return 0
	}
	target := float32(math.Sqrt(float64(2 * decel * remaining)))
	if v > target {
		return target
	}
	if v < 0 {
		return 0
	}
	return v
}

// dismountCoaster lets the player jump out of the car at any point. The car is
// reset to the station immediately; the player keeps the current position and
// falls or lands from there.
func (a *app) dismountCoaster() {
	pose := a.coasterPath.At(a.rideS)
	speed := a.rideV
	dist := a.rideS
	a.riding = false
	a.rideS, a.rideV, a.rideT = 0, 0, 0
	a.rideBraking, a.rideStopped, a.rideStopAt = false, false, 0
	a.rideJumpHeld = false
	a.rideModel = mgl32.Ident4()
	a.grounded = false
	a.vy = jumpSpeed
	if up := pose.Tangent[1] * speed; up > 0 {
		a.vy += up
	}
	// Keep the car's horizontal momentum in the shared carry channel; the
	// jump-off should feel like leaving the seat, not hitting an invisible wall.
	a.setCarry(mgl32.Vec3{pose.Tangent[0] * speed, 0, pose.Tangent[2] * speed}, 1.2)
	a.airJumps = 1
	a.jumpBuffer, a.dashBuffer = 0, 0
	a.jumpHeld = true // the same A press must not double-jump next frame
	a.prevZ = a.rigPos[2]
	a.coasterCd = glfw.GetTime() + 2
	log.Printf("coaster: jumped off at %.0f m with %.0f m/s carry; car reset to the station", dist, speed)
}

// finishCoaster puts the player back on the station deck.
func (a *app) finishCoaster() {
	a.riding = false
	a.rideS, a.rideV, a.rideT = 0, 0, 0
	a.rideBraking, a.rideStopped, a.rideStopAt = false, false, 0
	a.rideJumpHeld = false
	a.rideModel = mgl32.Ident4()
	// Step off a few metres north of the car, outside the boarding radius, so
	// the ride does not restart by itself while the player stands there.
	a.rigPos = mgl32.Vec3{0, 0, 2}
	a.rigY = 0
	a.rigYaw = 0 // face north, back towards the plaza
	a.prevZ = a.rigPos[2]
	a.vy = 0
	a.grounded = true
	a.airJumps = 1
	a.dashT, a.dashCd, a.carryVel, a.glideVel = 0, 0, mgl32.Vec3{}, mgl32.Vec3{}
	a.coasterCd = glfw.GetTime() + 3
	log.Printf("coaster: lap complete")
}

func (a *app) updateDesktop(dt float32) {
	if a.orbitCamera() {
		return
	}
	var forward, strafe float32
	if a.win.GetKey(glfw.KeyW) == glfw.Press || a.win.GetKey(glfw.KeyUp) == glfw.Press {
		forward += 1
	}
	if a.win.GetKey(glfw.KeyS) == glfw.Press || a.win.GetKey(glfw.KeyDown) == glfw.Press {
		forward -= 1
	}
	if a.win.GetKey(glfw.KeyD) == glfw.Press || a.win.GetKey(glfw.KeyRight) == glfw.Press {
		strafe += 1
	}
	if a.win.GetKey(glfw.KeyA) == glfw.Press || a.win.GetKey(glfw.KeyLeft) == glfw.Press {
		strafe -= 1
	}
	if forward != 0 || strafe != 0 {
		if l := float32(math.Sqrt(float64(forward*forward + strafe*strafe))); l > 1 {
			forward /= l
			strafe /= l
		}
		fwd := mgl32.Vec3{-float32(math.Sin(float64(a.rigYaw))), 0, -float32(math.Cos(float64(a.rigYaw)))}
		right := mgl32.Vec3{float32(math.Cos(float64(a.rigYaw))), 0, -float32(math.Sin(float64(a.rigYaw)))}
		speed := a.moveSpeed()
		move := fwd.Mul(forward * speed * dt).Add(right.Mul(strafe * speed * dt))
		a.inputDir = worldInput(fwd, right, forward, strafe)
		a.noteGlideMove(move, dt)
		a.moveRig(move)
	} else {
		a.inputDir = mgl32.Vec3{}
	}

	space := a.win.GetKey(glfw.KeySpace) == glfw.Press
	if space && !a.jumpHeld {
		a.tryJump()
	}
	a.jumpHeld = space

	dash := a.win.GetKey(glfw.KeyLeftShift) == glfw.Press ||
		a.win.GetKey(glfw.KeyRightShift) == glfw.Press
	if dash && !a.dashHeld {
		a.tryDash()
	}
	a.dashHeld = dash

	a.glideHeld = a.win.GetKey(glfw.KeyLeftControl) == glfw.Press ||
		a.win.GetKey(glfw.KeyRightControl) == glfw.Press

	// Y mirrors the controller's back button: return from the valley.
	back := a.win.GetKey(glfw.KeyY) == glfw.Press
	if back && !a.backHeld {
		a.tryReturnToPlaza()
	}
	a.backHeld = back
}

// updateFromController drives the player rig: left stick walks, right stick
// turns, A jumps and the right trigger teleports to the aimed surface.
func (a *app) debugControllers() {
	if !a.vrDebug {
		return
	}
	now := glfw.GetTime()
	if now-a.lastDebug < 1 {
		return
	}
	a.lastDebug = now

	ldev, _, lok := vr.Controller(vr.LeftHand)
	rdev, _, rok := vr.Controller(vr.RightHand)
	log.Printf("dbg controllers left=%v(%d) right=%v(%d)", lok, ldev, rok, rdev)

	if a.actionsOK {
		act := a.lastActions
		log.Printf("dbg actions move=(%.2f,%.2f) turn=%.2f trigger=%.2f jump=%v dash=%v back=%v",
			act.MoveX, act.MoveY, act.TurnX, act.Trigger, act.Jump, act.Dash, act.Back)
	} else {
		// The manifest is not live; the raw button bits are the useful detail.
		for _, hand := range []int{vr.LeftHand, vr.RightHand} {
			if dev, st, ok := vr.Controller(hand); ok {
				log.Printf("dbg hand=%d dev=%d raw=0x%x axis=(%.2f,%.2f) trigAxis=%.2f trigger=%v grip=%v",
					hand, dev, st.Raw, st.AxisX, st.AxisY, st.TriggerAxis, st.Trigger, st.Grip)
			}
		}
	}

	headYaw := float32(0)
	if head, ok := vr.Pose(0); ok {
		headYaw = float32(math.Atan2(float64(head[8]), float64(head[10])))
	}
	log.Printf("dbg rig yaw=%.1f° headYaw=%.1f° facing=%.1f° pos=(%.2f,%.2f) stick=(%.2f,%.2f) move=(%.3f,%.3f)",
		a.rigYaw*180/math.Pi, headYaw*180/math.Pi, a.facingYaw()*180/math.Pi, a.rigPos[0], a.rigPos[2],
		a.dbgStick[0], a.dbgStick[1], a.dbgMove[0], a.dbgMove[2])
}

// turnBy yaws the rig in place. The rotation pivots around the tracked head
// rather than the play-space origin: a player standing half a metre off centre
// would otherwise be swung through a metre-wide arc, which reads as sideways
// translation and is far more nauseating than the turn itself.
func (a *app) turnBy(delta float32) {
	a.turnByPivot(a.headOffset(), delta)
}

// headOffset is the tracked head's horizontal offset inside the play space.
func (a *app) headOffset() mgl32.Vec3 {
	if a.vrActive {
		if p, ok := vr.Pose(0); ok {
			return mgl32.Vec3{p[12], 0, p[14]}
		}
	}
	return mgl32.Vec3{}
}

// turnByPivot is turnBy with the pivot point passed in, so the comfort maths can
// be tested without a headset.
func (a *app) turnByPivot(head mgl32.Vec3, delta float32) {
	pivot := func() mgl32.Vec3 {
		return a.player().Mul4x1(mgl32.Vec4{head[0], 0, head[2], 1}).Vec3()
	}
	before := pivot()
	a.rigYaw = wrapAngle(a.rigYaw + delta)
	after := pivot()
	a.rigPos = a.rigPos.Add(mgl32.Vec3{before[0] - after[0], 0, before[2] - after[2]})
	a.prevZ = a.rigPos[2]
}

// facingYaw is where the player actually looks: the rig yaw plus the tracked
// head yaw. Locomotion uses it so "stick forward" always means "where my head
// points" instead of the standing-space axis the rig happens to sit on.
func (a *app) facingYaw() float32 {
	return a.rigYaw + a.headYaw()
}

// headYaw is the tracked head's yaw relative to the rig (0 on desktop).
func (a *app) headYaw() float32 {
	if a.vrActive {
		if head, ok := vr.Pose(0); ok {
			return float32(math.Atan2(float64(head[8]), float64(head[10])))
		}
	}
	return 0
}

func (a *app) updateFromController(dt float32) {
	a.debugControllers()

	var moveX, moveY, turnX float32
	jumpPressed, dashPressed, backPressed, glideHeld := false, false, false, false
	act, actionsOK := vr.ReadActions()
	a.actionsOK = actionsOK
	if actionsOK {
		a.lastActions = act
		moveX, moveY = act.MoveX, act.MoveY
		turnX = act.TurnX
		jumpPressed, dashPressed = act.Jump, act.Dash
		backPressed = act.Back
		glideHeld = act.Jump // holding jump glides; B is no longer bound
	} else {
		// The manifest did not load (or the action set is inactive): fall back
		// to legacy controller state, where X is not available at all.
		if _, st, ok := vr.Controller(vr.LeftHand); ok {
			moveX, moveY = st.AxisX, st.AxisY
			jumpPressed = jumpPressed || st.A
		}
		if _, st, ok := vr.Controller(vr.RightHand); ok {
			turnX = st.AxisX
			jumpPressed = jumpPressed || st.A
			dashPressed = st.Grip
		}
	}

	if moveX != 0 || moveY != 0 {
		yaw := a.facingYaw()
		forward := mgl32.Vec3{-float32(math.Sin(float64(yaw))), 0, -float32(math.Cos(float64(yaw)))}
		right := mgl32.Vec3{float32(math.Cos(float64(yaw))), 0, -float32(math.Sin(float64(yaw)))}
		speed := a.moveSpeed()
		move := forward.Mul(moveY * dt * speed).Add(right.Mul(moveX * dt * speed))
		a.dbgStick = [2]float32{moveX, moveY}
		a.dbgMove = move
		a.inputDir = worldInput(forward, right, moveY, moveX)
		a.noteGlideMove(move, dt)
		a.moveRig(move)
	} else {
		a.dbgMove = mgl32.Vec3{}
		a.inputDir = mgl32.Vec3{}
	}

	// Snap turn: one push rotates 30° and the stick must come back to neutral
	// before the next step, so holding the stick does not spin the view.
	switch {
	case a.turnArmed && absf(turnX) > turnOn:
		delta := snapTurn
		if turnX > 0 {
			delta = -snapTurn
		}
		a.turnBy(delta)
		a.turnArmed = false
	case !a.turnArmed && absf(turnX) < turnOff:
		a.turnArmed = true
	}

	if jumpPressed && !a.jumpHeld {
		a.tryJump()
	}
	a.jumpHeld = jumpPressed

	if dashPressed && !a.dashHeld {
		a.tryDash()
	}
	a.dashHeld = dashPressed

	if backPressed && !a.backHeld {
		a.tryReturnToPlaza()
	}
	a.backHeld = backPressed
	a.glideHeld = glideHeld
}

// plazaWallHeight is how tall the plaza stonework is: the collision circle only
// applies to a player standing inside that band.
const plazaWallHeight = 8.0

// bodyHeight is how far above the feet a surface still reads as a wall rather
// than a ceiling. Course slabs are about a metre thick, so anything higher than
// this is floating overhead and must not block movement below it.
const bodyHeight = 2.2

// plazaGates are the outward normals of the four gate openings. The wall is a
// 16-gon with a gate every fourth segment, so they sit on the cardinal axes.
var plazaGates = [4][2]float32{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}

const (
	// plazaWallRadius is where the 16-gon wall and its gates stand (plazaRadius
	// is the inner limit the stonework pushes the player back to).
	plazaWallRadius = 14.0
	// plazaGateHalf is half the clear width of a gate opening (the piers stand at
	// ±2.05 with a 1.6 m footprint).
	plazaGateHalf = 1.15
	// plazaGateSpan is how far either side of the wall the doorway still applies,
	// so the opening guides the player instead of just letting them through.
	plazaGateSpan = 2.5
)

// inPlazaGate reports whether (x, z) lies inside one of the gate openings and
// returns the position with its offset clamped within the door frame, so the
// piers still stop the player.
func inPlazaGate(x, z float32) (float32, float32, bool) {
	dx, dz := x-plazaCentre[0], z-plazaCentre[2]
	for _, n := range plazaGates {
		tx, tz := -n[1], n[0]
		along := dx*n[0] + dz*n[1]
		if absf(along-plazaWallRadius) > plazaGateSpan {
			continue
		}
		across := dx*tx + dz*tz
		if absf(across) > plazaGateHalf+0.25 {
			continue
		}
		across = clamp(across, -plazaGateHalf, plazaGateHalf)
		return plazaCentre[0] + n[0]*along + tx*across,
			plazaCentre[2] + n[1]*along + tz*across, true
	}
	return 0, 0, false
}

// moveRig applies a horizontal step, treating the plaza wall, the gate piers
// and the sides of higher platforms as obstacles.
func (a *app) moveRig(move mgl32.Vec3) {
	nx := a.rigPos[0] + move[0]
	nz := a.rigPos[2] + move[2]

	// The wall blocks the player everywhere except at the four gate openings, so
	// nothing invisible stops them: walk into a doorway and you go through, walk
	// into the stonework and you are held at the wall. The tolerance stops
	// floating point rounding from reporting "already outside" after a clamp.
	//
	// It only exists at plaza height: the stonework stands on the plaza floor, so
	// someone walking the valley floor 40 m below must not meet the same circle
	// as an invisible fence.
	if atWallHeight := a.rigY > -1.5 && a.rigY < plazaWallHeight; atWallHeight {
		if gx, gz, inGate := inPlazaGate(nx, nz); inGate {
			// Only the door frame constrains the player here.
			nx, nz = gx, gz
		} else {
			inside := plazaDistance(a.rigPos[0], a.rigPos[2]) <= plazaRadius+0.3
			if inside != (plazaDistance(nx, nz) <= plazaRadius) {
				d := mgl32.Vec3{nx - plazaCentre[0], 0, nz - plazaCentre[2]}
				if l := d.Len(); l > 0.0001 {
					s := plazaRadius / l
					nx = plazaCentre[0] + d[0]*s
					nz = plazaCentre[2] + d[2]*s
				}
			}
		}
	}

	// A platform side higher than a step blocks the move instead of letting
	// the player walk into the void underneath it. Only the part within a body
	// height of the feet counts as a wall: a course floating 40 m overhead must
	// not cast an invisible one down onto the grass.
	for _, p := range a.platforms {
		if p.Top <= a.rigY+stepUp || p.Top-a.rigY > bodyHeight {
			continue
		}
		if absf(nx-p.Center[0]) <= p.Half[0]+0.1 && absf(nz-p.Center[1]) <= p.Half[1]+0.1 {
			return
		}
	}

	a.rigPos[0], a.rigPos[2] = nx, nz
}

// tryJump hops off the ground, or spends the single air jump (the double
// jump) when the player is already airborne.
func (a *app) tryJump() {
	if a.grounded {
		a.vy = jumpSpeed
		a.grounded = false
		a.airJumps = 1
		a.jumpBuffer = 0
		// Lunge forward if the player is pushing a direction on takeoff.
		if l := a.inputDir.Len(); l > 0.5 {
			a.setCarry(a.inputDir.Mul(jumpBoost), jumpBoostDrag)
		}
		return
	}
	if !a.hasAirJump() || a.airJumps <= 0 {
		a.jumpBuffer = jumpBufferTime
		return
	}
	a.airJumps--
	a.vy = jumpSpeed
	a.jumpBuffer = 0
	if a.vrDebug {
		log.Printf("double jump at y=%.2f", a.rigY)
	}
}

// tryDash starts a short forward burst along the current facing. The direction
// is locked in so turning the head mid-dash does not curve it.
func (a *app) tryDash() {
	if !a.hasDash() || a.dashT > 0 || a.dashCd > 0 {
		if a.hasDash() {
			a.dashBuffer = dashBufferTime
		}
		return
	}
	yaw := a.facingYaw()
	a.dashDir = mgl32.Vec3{-float32(math.Sin(float64(yaw))), 0, -float32(math.Cos(float64(yaw)))}
	a.dashT = dashDuration
	a.dashCd = dashCooldown
	a.dashBuffer = 0
	if a.vrDebug {
		log.Printf("dash %.1f° at (%.2f, %.2f y=%.2f)", yaw*180/math.Pi, a.rigPos[0], a.rigPos[2], a.rigY)
	}
}

// setCarry hands a horizontal velocity over to the decaying momentum slide.
func (a *app) setCarry(v mgl32.Vec3, drag float32) {
	a.carryVel, a.carryDrag = v, drag
}

// noteGlideMove remembers the velocity a glide is travelling at so it can be
// handed over when the glide ends.
func (a *app) noteGlideMove(move mgl32.Vec3, dt float32) {
	if dt > 0 && a.gliding() {
		a.glideVel = move.Mul(1 / dt)
	}
}

// showShouldStop reports whether the clear show should end: it has run for
// showSeconds, or the player has left the goal platform (walked, fallen or
// teleported away). Jumping straight up keeps it going.
func showShouldStop(now, until float64, x, y, z float32, goal scene.Platform) (stop bool, why string) {
	if until > 0 && now > until {
		return true, "time is up"
	}
	if absf(x-goal.Center[0]) > goal.Half[0]+1.0 || absf(z-goal.Center[1]) > goal.Half[1]+1.0 {
		return true, "left the goal platform"
	}
	if y < goal.Top-1.5 {
		return true, "fell off the goal platform"
	}
	return false, ""
}

// updateGoalNeon remembers the goal platform the player stands on so the
// renderer can light its corner tips.
func (a *app) updateGoalNeon() {
	a.onGoal = false
	if !a.grounded {
		return
	}
	for _, p := range a.platforms {
		if p.Level == 0 || absf(a.rigY-p.Top) > 0.2 {
			continue
		}
		if absf(a.rigPos[0]-p.Center[0]) <= p.Half[0] && absf(a.rigPos[2]-p.Center[1]) <= p.Half[1] {
			a.goalNeon, a.onGoal = p, true
			return
		}
	}
}

// neonPulse makes the goal tips breathe while the player stands on the goal.
func (a *app) neonPulse() float32 {
	return 1.0 + 1.0*float32(0.5+0.5*math.Sin(glfw.GetTime()*7))
}

// updateFireworks ends the show once the player leaves the goal or time runs
// out, so the sky does not keep booming behind them.
func (a *app) updateFireworks(now float64) {
	if a.fireworks == nil || a.showUntil == 0 {
		return
	}
	if stop, why := showShouldStop(now, a.showUntil, a.rigPos[0], a.rigY, a.rigPos[2], a.showGoal); stop {
		a.fireworks.Stop()
		a.showUntil = 0
		log.Printf("fireworks: stopped (%s)", why)
	}
}

// updateAudio keeps the glide wind in step with the player and plays a boom
// for every firework burst.
func (a *app) updateAudio(dt float32, now float64) {
	if a.fireworks != nil {
		if n := a.fireworks.Explosions(); n != a.lastBoom {
			a.lastBoom = n
			// Denser show means more bursts at once; trim each one so the mix
			// stays readable instead of turning into one loud roar.
			audio.Play(audio.Firework, 0.62)
		}
	}

	target, pitch := float32(0), float32(1)
	if a.bikeRiding {
		// A little wind over the rider on top of the engine loop.
		target = 0.04 + 0.007*a.bikeSpeed
		if target > 0.22 {
			target = 0.22
		}
		pitch = 0.9 + 0.012*a.bikeSpeed
	} else if a.riding {
		target = 0.08 + 0.006*a.rideV
		if target > 0.30 {
			target = 0.30
		}
		pitch = 1.0 + 0.012*a.rideV
	} else if a.gliding() {
		speed := glideSpeed + a.carryVel.Len()
		target = 0.06 + 0.014*speed
		if target > 0.28 {
			target = 0.28
		}
		pitch = 0.85 + 0.02*speed
	}
	blend := dt * 6
	if blend > 1 {
		blend = 1
	}
	a.windGain += (target - a.windGain) * blend
	a.windPitch += (pitch - a.windPitch) * blend
	audio.Wind(a.windGain, a.windPitch)

	// Motorcycle: the engine loop carries the throttle and speed; the water loop
	// only speaks while the bike is actually on the lake.
	engineGain, enginePitch := float32(0), float32(1)
	waterGain, waterPitch := float32(0), float32(1)
	if a.bikeRiding {
		v := a.bikeSpeed
		if a.bikeWet {
			engineGain = minf(0.24, 0.10+0.014*v)
			enginePitch = 0.75 + 0.022*v
			waterGain = minf(0.34, 0.08+0.030*v)
			waterPitch = 0.80 + 0.030*v
		} else {
			// Engine roar: louder and higher-revving than a putter, so the ride
			// reads as a motorcycle even over the wind loop.
			engineGain = minf(0.52, 0.14+0.013*v+0.11*a.bikeThrottle)
			enginePitch = 0.78 + 0.028*v + 0.12*a.bikeThrottle
		}
		// The ignition clip runs for about a second; the loop fades in behind it
		// as the engine catches instead of idling over the starter.
		if age := now - a.bikeStartedAt; age < 1.05 {
			warm := float32(0)
			if age > 0.45 {
				warm = float32((age - 0.45) / 0.6)
			}
			engineGain *= warm
			waterGain *= warm
		}
	}
	audio.SetEngineLoop(engineGain, enginePitch)
	audio.SetWaterLoop(waterGain, waterPitch)

	if !a.riding && !a.bikeRiding && a.grounded && !a.gliding() && a.inputDir.Len() > 0.5 {
		a.stepTimer -= dt
		if a.stepTimer <= 0 {
			gain := float32(0.16)
			if a.stepSide {
				gain = 0.14
			}
			audio.Play(audio.Footstep, gain)
			a.stepSide = !a.stepSide
			a.stepTimer = 0.42
		}
	} else {
		a.stepTimer = 0
	}
}

// ringIntersectsPlayer reports whether the player's vertical body segment
// crosses the hoop. Using the feet alone rejected passes through the lower half
// of a ring whenever the feet dropped more than one radius below its centre.
func ringIntersectsPlayer(r scene.Ring, x, feetY float32) bool {
	dx := x - r.Center[0]
	if absf(dx) > r.Radius {
		return false
	}
	half := float32(math.Sqrt(float64(r.Radius*r.Radius - dx*dx)))
	return feetY <= r.Center[1]+half && feetY+bodyHeight >= r.Center[1]-half
}

// checkRings boosts the player when they fly through a ring this frame. The
// rings' planes face the course axis, so a Z crossing through the hoop counts.
func (a *app) checkRings() {
	prev, cur := a.prevZ, a.rigPos[2]
	a.prevZ = cur
	for _, r := range a.rings {
		if prev <= r.Center[2] || cur > r.Center[2] {
			continue
		}
		if !ringIntersectsPlayer(r, a.rigPos[0], a.rigY) {
			continue
		}
		a.ringsHit++
		a.vy = 0
		audio.Play(audio.Boost, 0.9)
		yaw := a.facingYaw()
		dir := mgl32.Vec3{-float32(math.Sin(float64(yaw))), 0, -float32(math.Cos(float64(yaw)))}
		a.setCarry(dir.Mul(ringBoost), ringDrag)
		if a.vrDebug {
			log.Printf("boost ring #%d at (%.1f, %.1f y=%.2f)", a.ringsHit, a.rigPos[0], a.rigPos[2], a.rigY)
		}
	}
}

// worldInput turns a stick (or WASD) reading into a unit direction on the
// ground plane, or the zero vector when the input is centred.
func worldInput(fwd, right mgl32.Vec3, forward, strafe float32) mgl32.Vec3 {
	dir := fwd.Mul(forward).Add(right.Mul(strafe))
	if l := dir.Len(); l > 0.15 {
		return dir.Mul(1 / l)
	}
	return mgl32.Vec3{}
}

// gliding reports whether the player is holding glide while airborne and
// already falling: holding it on the way up must not soften the jump.
func (a *app) gliding() bool {
	return a.hasGlide() && a.glideHeld && !a.grounded && a.vy <= 0
}

// Abilities unlock with the course that introduces them, so earlier courses
// cannot be cheated with moves the player has not learned yet.
func (a *app) hasAirJump() bool { return a.course >= 3 }
func (a *app) hasDash() bool    { return a.course >= 4 }
func (a *app) hasGlide() bool   { return a.course >= 5 }

// unlocksAt names what arriving on a course adds, for the log.
func unlocksAt(course int) string {
	switch course {
	case 3:
		return "double jump"
	case 4:
		return "dash"
	case 5:
		return "glide"
	default:
		return "nothing new"
	}
}

// moveSpeed is the horizontal speed cap; gliding drifts a little faster than
// walking so long gaps are coverable.
func (a *app) moveSpeed() float32 {
	if a.gliding() {
		return glideSpeed
	}
	if !a.grounded {
		return airSpeed
	}
	return walkSpeed
}

// stepDash advances an active dash and the inertia it leaves behind. Both are
// additive to stick movement, so a dash covers the same extra distance whether
// or not the player is walking.
func (a *app) stepDash(dt float32) {
	if a.dashCd > 0 {
		a.dashCd -= dt
	}
	if a.dashT <= 0 && a.dashCd <= 0 && a.dashBuffer > 0 {
		a.dashBuffer = 0
		a.tryDash()
	}

	// Carried momentum from a dash or a glide that already ended, decaying
	// exponentially with the drag of whichever handed it over.
	if speed := a.carryVel.Len(); speed > 0.05 {
		a.moveRig(a.carryVel.Mul(dt))
		drag := a.carryDrag
		if drag <= 0 {
			drag = dashDrag
		}
		a.carryVel = a.carryVel.Mul(float32(math.Exp(-float64(drag) * float64(dt))))
	} else if speed != 0 {
		a.carryVel = mgl32.Vec3{}
	}

	if a.dashT <= 0 {
		return
	}
	step := dt
	if step > a.dashT {
		step = a.dashT
	}
	a.dashT -= step
	a.moveRig(a.dashDir.Mul(dashSpeed * step))
	if a.dashT <= 0 {
		// Hand 60% of the burst over to the decaying inertia.
		a.setCarry(a.dashDir.Mul(dashSpeed*dashKeep), dashDrag)
	}
}

// groundAt returns the highest walkable top at (x, z) that is not above
// maxTop. The plaza floor, the level's platform slabs and the valley landscape
// are considered.
func (a *app) groundAt(x, z, maxTop float32) (float32, bool) {
	best, found := float32(-1000), false
	if plazaDistance(x, z) <= plazaFloorRadius && maxTop >= 0 {
		best, found = 0, true
	}
	for _, p := range a.platforms {
		if p.Top > maxTop {
			continue
		}
		if absf(x-p.Center[0]) <= p.Half[0]+0.14 && absf(z-p.Center[1]) <= p.Half[1]+0.14 {
			if !found || p.Top > best {
				best, found = p.Top, true
			}
		}
	}
	if top, ok := scene.ValleyTop(x, z); ok && top <= maxTop && (!found || top > best) {
		best, found = top, true
	}
	return best, found
}

// onValleyFloor reports whether the rig is standing on the landscape rather than
// on the plaza or a course slab.
func (a *app) onValleyFloor() bool {
	top, ok := scene.ValleyTop(a.rigPos[0], a.rigPos[2])
	return ok && absf(a.rigY-top) < 0.3
}

// respawnAtReturnAnchor puts the player back on the start platform recorded by
// Y's state machine. Falling off the map edge therefore returns them to the
// last start they stood on (the plaza by default), not to an unrelated course.
func (a *app) respawnAtReturnAnchor() {
	a.ensureReturnAnchor()
	target := a.returnPos
	a.rigPos = mgl32.Vec3{target[0], target[1], target[2]}
	a.rigY = target[1]
	a.rigYaw = wrapAngle(a.returnYaw - a.headYaw())
	a.viewPitch = 0
	a.prevZ = a.rigPos[2]
	a.vy = 0
	a.grounded = true
	a.airJumps = 1
	a.jumpBuffer, a.dashBuffer = 0, 0
	a.dashT, a.dashCd, a.carryVel, a.glideVel = 0, 0, mgl32.Vec3{}, mgl32.Vec3{}
	a.respawnPos = a.rigPos
	a.respawnY = a.rigY
}

// setReturnAnchor records where Y will take the player. It only logs when the
// destination changes, so simply walking around does not spam the log.
func (a *app) setReturnAnchor(pos mgl32.Vec3, yaw float32, name string) {
	if a.returnName == name {
		return
	}
	a.returnPos, a.returnYaw, a.returnName = pos, yaw, name
	log.Printf("return destination: %s at (%.1f, %.1f)", name, pos[0], pos[2])
}

// ensureReturnAnchor keeps plaza as the state machine's default: before the
// player has stood on any start platform, Y still has a sane destination.
func (a *app) ensureReturnAnchor() {
	if a.returnName == "" {
		a.returnName, a.returnPos, a.returnYaw = "plaza", mgl32.Vec3{}, 0
	}
}

// updateReturnAnchor runs Y's destination state machine: the last start
// platform the player actually stood on (the plaza, or the start of any
// course) becomes the destination. Walking the meadow or the lake leaves the
// destination alone, so someone who walked out of the plaza gate still returns
// to the plaza rather than to whatever course they had unlocked.
func (a *app) updateReturnAnchor() {
	a.ensureReturnAnchor()
	if a.riding || a.bikeRiding || a.onHorse() || !a.grounded {
		return
	}
	if plazaDistance(a.rigPos[0], a.rigPos[2]) <= plazaFloorRadius && absf(a.rigY) < 0.3 {
		a.setReturnAnchor(mgl32.Vec3{0, 0, 0}, 0, "plaza")
		return
	}
	// Course 1 starts on the bridge outside the north gate.
	if absf(a.rigPos[0]) <= 3 && absf(a.rigPos[2]-scene.RespawnZ) <= 3 && absf(a.rigY) < 0.5 {
		a.setReturnAnchor(mgl32.Vec3{0, 0, scene.RespawnZ}, 0, "level 1 start")
		return
	}
	for lvl := 2; lvl < len(courseSpawns); lvl++ {
		s := courseSpawns[lvl]
		dx, dz := a.rigPos[0]-s.x, a.rigPos[2]-s.z
		if dx*dx+dz*dz <= 3*3 && absf(a.rigY-s.top) < 0.5 {
			a.setReturnAnchor(mgl32.Vec3{s.x, s.top, s.z}, s.yaw,
				fmt.Sprintf("level %d start", lvl))
			return
		}
	}
}

// tryReturnToPlaza handles Y: while standing or walking on the valley floor or
// the lake surface it teleports to the recorded start platform. Mid-air and on
// a vehicle it does nothing.
func (a *app) tryReturnToPlaza() {
	a.ensureReturnAnchor()
	if a.riding || a.bikeRiding || a.onHorse() {
		if a.vrDebug {
			log.Printf("Y ignored: on a vehicle")
		}
		return
	}
	if !a.grounded || !a.onValleyFloor() {
		if a.vrDebug {
			log.Printf("Y ignored: not standing on the ground (grounded=%v y=%.1f)",
				a.grounded, a.rigY)
		}
		return
	}
	a.respawnAtReturnAnchor()
	log.Printf("returned to %s (Y)", a.returnName)
}

// tickInputBuffers ages the short press buffers once per physics step.
func (a *app) tickInputBuffers(dt float32) {
	if a.jumpBuffer > 0 {
		a.jumpBuffer -= dt
		if a.jumpBuffer < 0 {
			a.jumpBuffer = 0
		}
	}
	if a.dashBuffer > 0 {
		a.dashBuffer -= dt
		if a.dashBuffer < 0 {
			a.dashBuffer = 0
		}
	}
}

// consumeJumpBuffer turns a jump pressed just before landing into a jump on the
// landing frame instead of dropping it.
func (a *app) consumeJumpBuffer() {
	if a.grounded && a.jumpBuffer > 0 {
		a.jumpBuffer = 0
		a.tryJump()
	}
}

// updatePhysics keeps the rig on the ground, applies gravity while airborne
// and puts the player back at the start of the current course after a miss.
func (a *app) updatePhysics(dt float32) {
	a.tickInputBuffers(dt)
	a.stepDash(dt)
	a.checkRings()
	if a.grounded {
		if s, ok := a.groundAt(a.rigPos[0], a.rigPos[2], a.rigY+stepUp); ok && s >= a.rigY-0.3 {
			a.rigY = s
			a.airJumps = 1
			a.startBounce()
			return
		}
		a.grounded = false
		a.vy = 0
		a.airJumps = 1 // walking off a ledge still leaves the air jump
	}

	if g := a.gliding(); g != a.glideOn {
		a.glideOn = g
		if g {
			a.glideVel = a.glideVel.Mul(0)
		} else if speed := a.glideVel.Len(); speed > 0.1 {
			// Keep gliding's momentum after the player lets go or lands.
			a.setCarry(a.glideVel.Mul(glideKeep), glideDrag)
		}
		if a.vrDebug {
			log.Printf("glide %v at y=%.2f", g, a.rigY)
		}
	}

	prevY := a.rigY
	if a.gliding() {
		a.vy -= gravity * glideGravity * dt
		if a.vy < -glideFallSpeed {
			a.vy = -glideFallSpeed
		}
	} else {
		a.vy -= gravity * dt
	}
	a.rigY += a.vy * dt
	if a.vy <= 0 {
		if s, ok := a.groundAt(a.rigPos[0], a.rigPos[2], prevY+0.02); ok && a.rigY <= s {
			impact := -a.vy
			a.rigY = s
			a.vy = 0
			a.grounded = true
			a.airJumps = 1
			if impact > 4 {
				gain := impact / 14
				if gain > 1 {
					gain = 1
				} else if gain < 0.3 {
					gain = 0.3
				}
				audio.Play(audio.Landing, gain)
			}
			a.startBounce()
			a.consumeJumpBuffer()
			return
		}
	}

	if a.rigY < voidFloor {
		log.Printf("fell out of the world — back to %s", a.returnName)
		a.respawnAtReturnAnchor()
	}
}

// voidFloor is far below the deepest point of the valley; reaching it means the
// player left the landscape entirely, so there is nothing to stand on.
const voidFloor = -120.0

// startBounce launches the player off a trampoline deck. It is called wherever
// the rig touches the ground, so simply walking onto a deck bounces too.
func (a *app) startBounce() {
	if !a.onTrampoline(a.rigPos[0], a.rigPos[2], a.rigY) {
		return
	}
	a.vy = bounceSpeed
	a.grounded = false
	a.airJumps = 1
	if a.vrDebug {
		log.Printf("trampoline: bounce from y=%.2f", a.rigY)
	}
}

// onTrampoline reports whether (x, z) is over a trampoline deck at height y.
func (a *app) onTrampoline(x, z, y float32) bool {
	for _, p := range a.platforms {
		if !p.Trampoline || absf(p.Top-y) > 0.05 {
			continue
		}
		if absf(x-p.Center[0]) <= p.Half[0]+0.14 && absf(z-p.Center[1]) <= p.Half[1]+0.14 {
			return true
		}
	}
	return false
}

// checkGoal starts the fireworks when the player reaches a course's goal
// platform. Clearing level six also schedules the return to the plaza.
func (a *app) checkGoal() {
	a.checkGoalAt(glfw.GetTime())
}

func (a *app) checkGoalAt(now float64) {
	if a.fireworks == nil {
		return
	}
	for _, p := range a.platforms {
		if p.Level == 0 || a.onGoal || a.warpAt != 0 || !a.grounded || absf(a.rigY-p.Top) > 0.2 {
			continue
		}
		if absf(a.rigPos[0]-p.Center[0]) <= p.Half[0] &&
			absf(a.rigPos[2]-p.Center[1]) <= p.Half[1] {
			a.cleared[p.Level] = true
			a.fireworks.Start(mgl32.Vec3{p.Center[0], p.Top, p.Center[1]})
			// Three seconds of applause, whistles and whoops under the fireworks.
			audio.Play(audio.Cheer, 0.95)
			a.showGoal = p
			a.showUntil = now + showSeconds
			log.Printf("level %d clear: fireworks and applause over the goal platform", p.Level)
			if a.scheduleNext(p.Level) {
				a.warpAt = now + warpDelay
			}
			return
		}
	}
}

// scheduleNext decides what happens after a course is cleared: the next course
// opens, or the sixth goal sends the player back to the plaza and unlocks the
// glass coaster at the south gate.
func (a *app) scheduleNext(level int) bool {
	if level == 6 {
		a.finished = true
		a.coasterUnlocked = true
		if a.renderer != nil {
			a.renderer.SetCoasterVisible(true)
		}
		a.warpLevel = 0
		log.Printf("all courses cleared: glass coaster unlocked at the south gate; returning to the plaza")
		return true
	}
	if next := level + 1; next < len(courseSpawns) {
		a.warpLevel = next
		log.Printf("level %d opens in %.0fs", next, float64(warpDelay))
		return true
	}
	return false
}

// courseSpawns[N] is where course N begins. Course 1 starts on the plaza
// bridge, so only 2-6 are teleport targets.
var courseSpawns = [7]struct {
	x, z, top, yaw float32
	name           string
}{
	2: {scene.TrampolineStartX, scene.TrampolineStartZ, scene.TrampolineStartTop, -math.Pi / 2, "trampoline course"},
	3: {scene.StepsStartX, scene.StepsStartZ, scene.StepsStartTop, math.Pi, "stone steps"},
	4: {scene.LongJumpStartX, scene.LongJumpStartZ, scene.LongJumpStartTop, math.Pi / 2, "dash course"},
	5: {scene.GlideStartX, scene.GlideStartZ, scene.GlideStartTop, 0, "glide course"},
	6: {scene.RingStartX, scene.RingStartZ, scene.RingStartTop, 0, "boost rings"},
}

// updateWarp moves the player to the next course once the fireworks have had
// time to play.
func (a *app) updateWarp() {
	if a.warpAt == 0 || glfw.GetTime() < a.warpAt {
		return
	}
	a.warpAt = 0
	a.applyWarp()
}

// applyWarp moves the rig to the pending warp target (the plaza after the last
// course). It is separate from the timer so tests can call it directly.
func (a *app) applyWarp() {
	if a.warpLevel == 0 {
		// The sixth goal sends the player home to the plaza, where the glass
		// coaster waits just outside the south gate.
		a.rigPos = mgl32.Vec3{0, 0, 0}
		a.rigY = 0
		a.rigYaw = wrapAngle(math.Pi - a.headYaw())
		a.viewPitch = 0
		a.vy = 0
		a.grounded = true
		a.prevZ = a.rigPos[2]
		a.airJumps = 1
		a.dashT, a.dashCd, a.carryVel, a.glideVel = 0, 0, mgl32.Vec3{}, mgl32.Vec3{}
		a.course = 6
		a.respawnPos = a.rigPos
		a.respawnY = 0
		log.Printf("returned to the plaza: walk out the south gate to board the coaster")
		return
	}
	spawn := courseSpawns[a.warpLevel]
	a.course = a.warpLevel
	log.Printf("level %d unlocks: %s", a.course, unlocksAt(a.course))
	a.rigPos = mgl32.Vec3{spawn.x, 0, spawn.z}
	a.rigY = spawn.top
	a.vy = 0
	a.grounded = true
	a.prevZ = a.rigPos[2]
	a.airJumps = 1
	a.dashT, a.dashCd, a.carryVel, a.glideVel = 0, 0, mgl32.Vec3{}, mgl32.Vec3{}
	// Face along the course, whatever way the headset is turned.
	a.rigYaw = wrapAngle(spawn.yaw - a.headYaw())
	a.viewPitch = 0
	a.respawnPos = a.rigPos
	a.respawnY = a.rigY
	log.Printf("level %d: %s at (%.1f, %.1f)", a.warpLevel, spawn.name, a.rigPos[0], a.rigPos[2])
}

// plazaDistance is the horizontal distance from the plaza centre.
func plazaDistance(x, z float32) float32 {
	dx, dz := x-plazaCentre[0], z-plazaCentre[2]
	return float32(math.Sqrt(float64(dx*dx + dz*dz)))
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

// player is the rig transform applied to the tracked head pose.
func (a *app) player() mgl32.Mat4 {
	if a.riding {
		return a.rideModel
	}
	m := mgl32.Translate3D(a.rigPos[0], a.rigY, a.rigPos[2]).Mul4(mgl32.HomogRotate3DY(a.rigYaw))
	// Cornering lean and the crash tumble rotate the view around head height, so
	// the horizon tilts without the player's head being swung through space.
	if a.crashFlipT > 0 {
		// A crash tumbles the view in place around the rider's head.
		const headY float32 = 1.6
		m = m.Mul4(mgl32.Translate3D(0, headY, 0)).
			Mul4(mgl32.HomogRotate3DX(a.viewTilt)).
			Mul4(mgl32.HomogRotate3DZ(a.viewRoll)).
			Mul4(mgl32.Translate3D(0, -headY, 0))
	} else if a.viewRoll != 0 {
		// Cornering: bike and rider tip together about the tyre contact line, so
		// the head also shifts sideways with the bike instead of only rolling.
		m = m.Mul4(mgl32.HomogRotate3DZ(a.viewRoll))
	}
	if a.onHorse() && a.horsePitch != 0 {
		// The rider nods with the gallop.
		const headY float32 = 1.6
		m = m.Mul4(mgl32.Translate3D(0, headY, 0)).
			Mul4(mgl32.HomogRotate3DX(a.horsePitch)).
			Mul4(mgl32.Translate3D(0, -headY, 0))
	}
	return m
}

// plazaCentre and plazaRadius keep the player inside the walls.
var plazaCentre = mgl32.Vec3{0, 0, -8}

const (
	plazaRadius = 12.0
	// The paved floor reaches a little further than the wall clamp.
	plazaFloorRadius = 13.2
)

var bg = [3]float32{0.035, 0.042, 0.058}

func (a *app) renderEyes() {
	head, ok := vr.Pose(0)
	if !ok {
		// Before the first valid pose the runtime hands out nothing useful;
		// stand the virtual camera at eye height instead of at the floor.
		head = mgl32.Translate3D(0, 1.6, 0)
	}
	player := a.player()
	for eye := 0; eye < 2; eye++ {
		proj := vr.Projection(eye, 0.05, 1200)
		headToEye := player.Mul4(head).Mul4(vr.EyeToHead(eye))
		view := headToEye.Inv()
		camPos := headToEye.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()

		rt := a.eyes[eye]
		rt.Bind()
		gl.Viewport(0, 0, rt.W, rt.H)
		a.renderer.Draw(view, proj, camPos, bg)
		if a.onGoal {
			a.renderer.DrawGoalNeon(view, proj, a.goalNeon, camPos, a.neonPulse())
		}
		if a.fireworks != nil {
			a.fireworks.Draw(view, proj)
		}
		if a.bikeSplash != nil {
			a.bikeSplash.Draw(view, proj)
		}
		// MSAA targets have to be resolved into the texture the compositor
		// samples; with -msaa 0 this is a no-op.
		rt.Resolve()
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
	view, eye, fov := a.windowCamera()
	proj := mgl32.Perspective(fov, aspect, 0.05, 1200)
	a.renderer.Draw(view, proj, eye, bg)
	if a.onGoal {
		a.renderer.DrawGoalNeon(view, proj, a.goalNeon, eye, a.neonPulse())
	}
	if a.fireworks != nil {
		a.fireworks.Draw(view, proj)
	}
	if a.bikeSplash != nil {
		a.bikeSplash.Draw(view, proj)
	}
}

// windowCamera follows the player by default: with a headset it mirrors the
// tracked head pose, without one it stands at the rig's eye height using the
// desktop yaw/pitch. The -orbit flag keeps the old inspect-the-model camera.
func (a *app) windowCamera() (mgl32.Mat4, mgl32.Vec3, float32) {
	if a.orbitCamera() {
		return a.cam.View(), a.cam.Eye(), float32(55 * math.Pi / 180)
	}
	if a.riding {
		m := a.player().Mul4(mgl32.Translate3D(0, 1.65, 0))
		eye := m.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()
		return m.Inv(), eye, float32(75 * math.Pi / 180)
	}
	if a.vrActive {
		if head, ok := vr.Pose(0); ok {
			m := a.player().Mul4(head)
			eye := m.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()
			return m.Inv(), eye, float32(90 * math.Pi / 180)
		}
	}
	// Desktop first person: the rig transform already carries the yaw and the
	// lean/tumble roll, so only the look pitch and the eye height are added here.
	base := a.player().Mul4(mgl32.Translate3D(0, 1.65, 0))
	look := base.Mul4(mgl32.HomogRotate3DX(a.viewPitch))
	eye := base.Mul4x1(mgl32.Vec4{0, 0, 0, 1}).Vec3()
	return look.Inv(), eye, float32(70 * math.Pi / 180)
}

// captureEye dumps an eye texture once so the VR content can be inspected
// without wearing the headset.
func (a *app) captureEye(eye int, rt *gl.RenderTarget) {
	if a.eyeShot == "" || a.eyeDone {
		return
	}
	// Read from the resolved single-sample target: glReadPixels is invalid on
	// a multisampled framebuffer.
	gl.BindFramebuffer(rt.FBO)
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

// absf is the float32 absolute value; math.Abs works on float64.
func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// wrapAngle folds an angle into (-π, π] so the accumulated rig yaw stays
// readable in logs and never drifts into large values.
func sinf(x float32) float32 { return float32(math.Sin(float64(x))) }

func cosf(x float32) float32 { return float32(math.Cos(float64(x))) }

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func wrapAngle(a float32) float32 {
	return float32(math.Atan2(math.Sin(float64(a)), math.Cos(float64(a))))
}
