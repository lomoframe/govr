// Package audio plays the game's procedurally synthesised sounds: fireworks,
// landing thuds, boost whooshes, a looping glide wind and the applause that
// celebrates clearing a course.
package audio

/*
#cgo LDFLAGS: -lopenal
#include <stdlib.h>
#include "audio.h"
*/
import "C"

import "fmt"

// Clip identifies a one-shot sound.
type Clip int

const (
	Firework Clip = C.GOVR_CLIP_FIREWORK
	Landing  Clip = C.GOVR_CLIP_LANDING
	Boost    Clip = C.GOVR_CLIP_BOOST
	Cheer    Clip = C.GOVR_CLIP_CHEER
)

var ready bool

// Init opens the audio device and synthesises every clip. It is best effort:
// on failure the game keeps running silently.
func Init() error {
	buf := C.malloc(256)
	defer C.free(buf)
	if C.govr_audio_init((*C.char)(buf), 256) != 1 {
		return fmt.Errorf("%s", C.GoString((*C.char)(buf)))
	}
	ready = true
	return nil
}

// Close releases the device and every buffer.
func Close() {
	if ready {
		C.govr_audio_shutdown()
		ready = false
	}
}

// Play starts a one-shot clip; gain above 1 is clamped by the backend.
func Play(clip Clip, gain float32) {
	if !ready || gain <= 0 {
		return
	}
	C.govr_audio_play(C.int(clip), C.float(gain))
}

// Wind drives the looping wind loop: gain 0 is silent, pitch scales its speed.
func Wind(gain, pitch float32) {
	if !ready {
		return
	}
	C.govr_audio_wind(C.float(gain), C.float(pitch))
}
