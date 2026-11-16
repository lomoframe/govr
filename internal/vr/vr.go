// Package vr wraps the SteamVR/OpenVR runtime through a small C++ shim.
package vr

/*
#cgo CXXFLAGS: -I/usr/include/openvr
#cgo LDFLAGS: -lopenvr_api -lstdc++
#include <stdlib.h>
#include "vr.h"
*/
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/go-gl/mathgl/mgl32"
)

const (
	LeftHand  = 0
	RightHand = 1
)

// Present reports whether SteamVR sees a headset at all.
func Present() bool { return C.govr_vr_present() == 1 }

// Init brings up SteamVR in scene mode.
func Init() error {
	buf := C.malloc(512)
	defer C.free(buf)
	if code := C.govr_vr_init((*C.char)(buf), 512); code != 0 {
		return fmt.Errorf("%s", C.GoString((*C.char)(buf)))
	}
	return nil
}

func Shutdown() { C.govr_vr_shutdown() }

// InitActions loads the SteamVR action manifest that binds app actions such
// as the dash button, which the legacy button enum cannot express.
func InitActions(manifest string) error {
	path := C.CString(manifest)
	defer C.free(unsafe.Pointer(path))
	buf := C.malloc(256)
	defer C.free(buf)
	if code := C.govr_vr_init_actions(path, (*C.char)(buf), 256); code != 1 {
		return fmt.Errorf("%s", C.GoString((*C.char)(buf)))
	}
	return nil
}

// Actions is the game input read through the SteamVR action manifest: the
// legacy controller state is not served once a manifest is loaded.
type Actions struct {
	MoveX, MoveY float32
	TurnX        float32
	Trigger      float32
	Jump, Dash   bool
	Glide        bool
}

// ReadActions samples the action set. ok is false when the manifest is not
// loaded (or the action set is not active), in which case callers fall back to
// Controller().
func ReadActions() (Actions, bool) {
	var moveX, moveY, turnX, trigger C.float
	var jump, dash, glide C.int
	if C.govr_vr_actions(&moveX, &moveY, &turnX, &trigger, &jump, &dash, &glide) != 1 {
		return Actions{}, false
	}
	return Actions{
		MoveX:   float32(moveX),
		MoveY:   float32(moveY),
		TurnX:   float32(turnX),
		Trigger: float32(trigger),
		Jump:    jump != 0,
		Dash:    dash != 0,
		Glide:   glide != 0,
	}, true
}

// RenderTargetSize returns SteamVR's recommended per-eye texture size.
func RenderTargetSize() (int32, int32) {
	var w, h C.int
	C.govr_vr_render_size(&w, &h)
	return int32(w), int32(h)
}

// Projection returns the eye projection matrix (OpenGL convention).
func Projection(eye int, near, far float32) mgl32.Mat4 {
	var m [16]float32
	C.govr_vr_projection(C.int(eye), C.float(near), C.float(far), (*C.float)(unsafe.Pointer(&m[0])))
	return mgl32.Mat4(m)
}

// EyeToHead is the fixed offset of the eye from the headset origin.
func EyeToHead(eye int) mgl32.Mat4 {
	var m [16]float32
	C.govr_vr_eye_to_head(C.int(eye), (*C.float)(unsafe.Pointer(&m[0])))
	return mgl32.Mat4(m)
}

// WaitPoses blocks until the compositor has poses for this frame.
func WaitPoses() error {
	if code := C.govr_vr_wait_poses(); code != 0 {
		return fmt.Errorf("WaitGetPoses failed (code %d)", int(code))
	}
	return nil
}

// Pose returns the device-to-standing matrix for a tracked device.
func Pose(device int) (mgl32.Mat4, bool) {
	var m [16]float32
	if C.govr_vr_pose(C.int(device), (*C.float)(unsafe.Pointer(&m[0]))) != 1 {
		return mgl32.Ident4(), false
	}
	return mgl32.Mat4(m), true
}

// Submit hands an eye texture to the compositor.
func Submit(eye int, texture uint32) error {
	if code := C.govr_vr_submit(C.int(eye), C.uint(texture)); code != 0 {
		return fmt.Errorf("Submit failed (code %d)", int(code))
	}
	return nil
}

// QuitRequested drains runtime events and reports whether SteamVR asked us to exit.
func QuitRequested() bool {
	for {
		var t C.int
		if C.govr_vr_poll_event(&t) == 0 {
			return false
		}
		if C.govr_vr_is_quit_event(t) == 1 {
			return true
		}
	}
}

// ControllerState is the subset of controller input govr uses.
type ControllerState struct {
	AxisX, AxisY     float32
	TriggerAxis      float32
	Raw              uint64
	Trigger, Grip, A bool
	Menu, Stick      bool
}

// ControllerAim returns the pose whose -Z axis points at the aim target.
func ControllerAim(device int) (mgl32.Mat4, bool) {
	var m [16]float32
	if C.govr_vr_controller_aim(C.uint(device), (*C.float)(unsafe.Pointer(&m[0]))) != 1 {
		return mgl32.Ident4(), false
	}
	return mgl32.Mat4(m), true
}

// ControllerAxes returns the raw rAxis x/y pairs (up to 5) for a device.
func ControllerAxes(device uint32) ([5][2]float32, bool) {
	var out [10]float32
	if C.govr_vr_controller_axes(C.uint(device), (*C.float)(unsafe.Pointer(&out[0])), 5) != 1 {
		return [5][2]float32{}, false
	}
	var axes [5][2]float32
	for i := range axes {
		axes[i][0] = out[i*2]
		axes[i][1] = out[i*2+1]
	}
	return axes, true
}

// Controller resolves a hand role to a device and reads its current state.
func Controller(hand int) (uint32, ControllerState, bool) {
	var dev C.uint
	if C.govr_vr_controller(C.int(hand), &dev) != 0 {
		return 0, ControllerState{}, false
	}
	var ax, ay, trig C.float
	var raw C.ulonglong
	var bits C.uint
	if C.govr_vr_controller_state(dev, &ax, &ay, &trig, &raw, &bits) == 0 {
		return 0, ControllerState{}, false
	}
	return uint32(dev), ControllerState{
		AxisX:       float32(ax),
		AxisY:       float32(ay),
		TriggerAxis: float32(trig),
		Raw:         uint64(raw),
		Trigger:     bits&1 != 0,
		Grip:        bits&2 != 0,
		A:           bits&4 != 0,
		Menu:        bits&8 != 0,
		Stick:       bits&16 != 0,
	}, true
}
