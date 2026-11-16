// Procedural game audio on top of OpenAL: every clip is synthesised at start
// up, so the demo needs no audio assets.
#include "audio.h"

#include <AL/al.h>
#include <AL/alc.h>

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define SR 22050
#define TWO_PI 6.28318530718f

static ALCdevice *g_dev;
static ALCcontext *g_ctx;
static ALuint g_buf_firework, g_buf_landing, g_buf_boost, g_buf_wind, g_buf_cheer;
static ALuint g_src_wind;
// The cheer is three seconds long, so it gets its own source instead of the
// rotating one-shot pool that the firework pops keep reusing.
static ALuint g_src_cheer;
static ALuint g_src_oneshot[8];
static int g_next_oneshot;
static unsigned int g_seed = 22222u;

static float rnd(void) {
    g_seed = g_seed * 1664525u + 1013904223u;
    return (float)((g_seed >> 8) & 0xffffff) / 8388608.0f - 1.0f;
}

static ALuint make_buffer(const float *pcm, int n) {
    short *out = (short *)malloc(sizeof(short) * (size_t)n);
    if (out == NULL) {
        return 0;
    }
    for (int i = 0; i < n; i++) {
        float v = pcm[i];
        if (v > 1.0f) {
            v = 1.0f;
        } else if (v < -1.0f) {
            v = -1.0f;
        }
        out[i] = (short)(v * 32000.0f);
    }
    ALuint buf = 0;
    alGenBuffers(1, &buf);
    alBufferData(buf, AL_FORMAT_MONO16, out, (ALsizei)(n * (int)sizeof(short)), SR);
    free(out);
    return buf;
}

// loopify cross-fades the tail into the head so the buffer loops without a click.
static void loopify(float *buf, int n, int fade) {
    for (int i = 0; i < fade; i++) {
        float a = (float)i / (float)fade;
        buf[n - fade + i] = buf[n - fade + i] * (1.0f - a) + buf[i] * a;
    }
}

// Firework: a real shell going off — a bright crack, a deep boom that drops in
// pitch, a low rumble and a tail of spark crackle. No chime: this one is meant
// to sound like the real thing.
static ALuint render_firework(void) {
    const float dur = 1.6f;
    int n = (int)(SR * dur);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }

    // Body of the burst: falling-pitch boom, low-passed noise punch and a sub
    // rumble underneath.
    float lp = 0.0f, lp2 = 0.0f;
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;

        // The crack right at the flash: a very short bright burst.
        float crack = rnd() * expf(-110.0f * t) * 0.55f;

        // Boom: 130 Hz falling to ~50 Hz, quick attack, long decay.
        float f = 50.0f + 80.0f * expf(-9.0f * t);
        float boom = sinf(TWO_PI * f * t) * expf(-3.4f * t) * 0.85f;

        // Punch: low-passed noise gives the "thump" weight.
        lp += 0.13f * (rnd() - lp);
        float punch = lp * 2.6f * expf(-5.0f * t);

        // Rumble: sub-bass that hangs around after the hit.
        float rumble = sinf(TWO_PI * 46.0f * t) * expf(-2.2f * t) * 0.34f;

        // Ash tail: bright noise fading slowly, the sound of sparks falling.
        lp2 += 0.55f * (rnd() - lp2);
        float ash = (rnd() - lp2) * 0.16f * expf(-1.8f * t);

        pcm[i] = crack + boom + punch + rumble + ash;
    }

    // Spark crackle: tiny bright clicks scattered through the tail, denser just
    // after the burst and thinning out as the sparks die.
    for (int c = 0; c < 46; c++) {
        float u = 0.5f * (rnd() + 1.0f);
        float start = 0.10f + dur * u * u * 0.55f;
        int s0 = (int)(start * SR);
        int len = (int)(SR * 0.006f);
        if (len < 2) {
            len = 2;
        }
        float amp = 0.25f + 0.75f * 0.5f * (rnd() + 1.0f);
        float hp = 0.0f;
        for (int k = 0; k < len && s0 + k < n; k++) {
            float e = expf(-6.0f * (float)k / (float)len);
            float x = rnd();
            hp = 0.35f * hp + 0.65f * x;
            pcm[s0 + k] += (x - hp) * e * amp * 0.55f;
        }
    }

    // A little outdoor space so the boom does not stop dead.
    {
        int d = (int)(SR * 0.09f);
        for (int i = n - 1; i >= d; i--) {
            pcm[i] += 0.22f * pcm[i - d];
        }
    }

    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        if (t > dur - 0.25f) {
            pcm[i] *= (dur - t) / 0.25f;
        }
    }
    float peak = 0.0f;
    for (int i = 0; i < n; i++) {
        float a = fabsf(pcm[i]);
        if (a > peak) {
            peak = a;
        }
    }
    if (peak > 0.0f) {
        float scale = 0.85f / peak;
        for (int i = 0; i < n; i++) {
            pcm[i] *= scale;
        }
    }

    ALuint buf = make_buffer(pcm, n);
    free(pcm);
    return buf;
}

// Landing: a short low thud with a soft noise edge.
static ALuint render_landing(void) {
    int n = (int)(SR * 0.28f);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }
    float lp = 0.0f;
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        float f = 105.0f - 45.0f * (t / 0.28f);
        float body = sinf(TWO_PI * f * t) * expf(-14.0f * t);
        lp += 0.25f * (rnd() - lp);
        float edge = lp * 1.4f * expf(-40.0f * t);
        pcm[i] = 0.85f * body + 0.3f * edge;
    }
    ALuint buf = make_buffer(pcm, n);
    free(pcm);
    return buf;
}

// Boost: a rising whoosh, like air rushing past a ring.
static ALuint render_boost(void) {
    int n = (int)(SR * 0.55f);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }
    float lp = 0.0f;
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        float u = t / 0.55f;
        float env = (u < 0.12f ? u / 0.12f : 1.0f) * expf(-3.0f * (u > 0.12f ? u - 0.12f : 0.0f));
        // Cutoff rises with the sweep, so the noise brightens as it passes.
        float cut = 0.04f + 0.22f * u;
        lp += cut * (rnd() - lp);
        float sweep = sinf(TWO_PI * (180.0f + 620.0f * u) * t) * 0.35f;
        pcm[i] = env * (lp * 2.2f + sweep);
    }
    ALuint buf = make_buffer(pcm, n);
    free(pcm);
    return buf;
}

// Wind: filtered noise with a slow swell, cross-faded into a seamless loop.
static ALuint render_wind(void) {
    int n = (int)(SR * 1.2f);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }
    float lp = 0.0f;
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        lp += 0.10f * (rnd() - lp);
        float swell = 0.72f + 0.28f * sinf(TWO_PI * 1.6f * t);
        pcm[i] = lp * 2.2f * swell;
    }
    loopify(pcm, n, (int)(SR * 0.08f));
    ALuint buf = make_buffer(pcm, n);
    free(pcm);
    return buf;
}

// Cheer: a three-second fanfare for the moment a course is cleared. Purely
// musical — a bell arpeggio blooming into a held chord over a low fifth, with a
// short echo. Crowd noise was tried first and reads as hiss, not applause.
static ALuint render_cheer(void) {
    const float dur = 3.0f;
    int n = (int)(SR * dur);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }

    // Fanfare: C5 E5 G5 C6, each note a soft bell (fundamental plus two
    // partials) that rings on after the next one starts.
    static const float arp[4] = {523.25f, 659.26f, 783.99f, 1046.50f};
    for (int note = 0; note < 4; note++) {
        float start = 0.04f + 0.15f * (float)note;
        int s0 = (int)(start * SR);
        int len = (int)(SR * 1.5f);
        float f = arp[note];
        for (int k = 0; k < len && s0 + k < n; k++) {
            float t = (float)k / (float)SR;
            float attack = t < 0.012f ? t / 0.012f : 1.0f;
            float env = attack * expf(-2.4f * t - 0.7f * t * t);
            float v = sinf(TWO_PI * f * t) + 0.30f * sinf(TWO_PI * 2.0f * f * t) +
                      0.12f * sinf(TWO_PI * 3.0f * f * t);
            pcm[s0 + k] += v * env * 0.17f;
        }
    }

    // Chord bloom: the arpeggio lands on a held C major, so the second half of
    // the cue has body instead of fading into the pad alone.
    for (int note = 0; note < 4; note++) {
        float f = arp[note];
        int s0 = (int)(0.62f * SR);
        int len = (int)(SR * 2.2f);
        for (int k = 0; k < len && s0 + k < n; k++) {
            float t = (float)k / (float)SR;
            float attack = t < 0.06f ? t / 0.06f : 1.0f;
            float env = attack * expf(-1.1f * t);
            float v = sinf(TWO_PI * f * t) + 0.22f * sinf(TWO_PI * 2.0f * f * t);
            pcm[s0 + k] += v * env * 0.085f;
        }
    }

    // Warm bed: G3 and D4 a fifth apart, swelling in under the bells.
    {
        float f[2] = {196.00f, 293.66f};
        for (int v = 0; v < 2; v++) {
            for (int i = 0; i < n; i++) {
                float t = (float)i / (float)SR;
                float env = (t < 0.25f ? t / 0.25f : 1.0f) * (t > dur - 0.9f ? (dur - t) / 0.9f : 1.0f);
                if (env < 0.0f) {
                    env = 0.0f;
                }
                pcm[i] += sinf(TWO_PI * f[v] * t) * env * 0.055f;
            }
        }
    }

    // A touch of room: one short delayed copy, so the bells do not stop dead.
    {
        int d = (int)(SR * 0.075f);
        for (int i = n - 1; i >= d; i--) {
            pcm[i] += 0.24f * pcm[i - d];
        }
    }

    // Fade in and out, then normalise so nothing clips.
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        if (t < 0.05f) {
            pcm[i] *= t / 0.05f;
        }
        if (t > dur - 0.55f) {
            pcm[i] *= (dur - t) / 0.55f;
        }
    }
    float peak = 0.0f;
    for (int i = 0; i < n; i++) {
        float a = fabsf(pcm[i]);
        if (a > peak) {
            peak = a;
        }
    }
    if (peak > 0.0f) {
        float scale = 0.80f / peak;
        for (int i = 0; i < n; i++) {
            pcm[i] *= scale;
        }
    }

    ALuint buf = make_buffer(pcm, n);
    free(pcm);
    return buf;
}

int govr_audio_init(char *err, int errlen) {
    if (err != NULL && errlen > 0) {
        err[0] = '\0';
    }
    g_dev = alcOpenDevice(NULL);
    if (g_dev == NULL) {
        snprintf(err, (size_t)errlen, "no audio device");
        return 0;
    }
    g_ctx = alcCreateContext(g_dev, NULL);
    if (g_ctx == NULL || alcMakeContextCurrent(g_ctx) == ALC_FALSE) {
        snprintf(err, (size_t)errlen, "no audio context");
        return 0;
    }

    g_buf_firework = render_firework();
    g_buf_landing = render_landing();
    g_buf_boost = render_boost();
    g_buf_wind = render_wind();
    g_buf_cheer = render_cheer();

    alGenSources(8, g_src_oneshot);
    for (int i = 0; i < 8; i++) {
        alSourcei(g_src_oneshot[i], AL_SOURCE_RELATIVE, AL_TRUE);
    }
    alGenSources(1, &g_src_cheer);
    alSourcei(g_src_cheer, AL_SOURCE_RELATIVE, AL_TRUE);
    alGenSources(1, &g_src_wind);
    alSourcei(g_src_wind, AL_SOURCE_RELATIVE, AL_TRUE);
    alSourcei(g_src_wind, AL_BUFFER, (ALint)g_buf_wind);
    alSourcei(g_src_wind, AL_LOOPING, AL_TRUE);
    alSourcef(g_src_wind, AL_GAIN, 0.0f);
    alSourcePlay(g_src_wind);
    return 1;
}

void govr_audio_shutdown(void) {
    if (g_ctx == NULL) {
        return;
    }
    alSourceStopv(8, g_src_oneshot);
    alDeleteSources(8, g_src_oneshot);
    alSourceStop(g_src_wind);
    alDeleteSources(1, &g_src_wind);
    alSourceStop(g_src_cheer);
    alDeleteSources(1, &g_src_cheer);
    ALuint bufs[5] = {g_buf_firework, g_buf_landing, g_buf_boost, g_buf_wind, g_buf_cheer};
    alDeleteBuffers(5, bufs);
    alcMakeContextCurrent(NULL);
    alcDestroyContext(g_ctx);
    alcCloseDevice(g_dev);
    g_ctx = NULL;
    g_dev = NULL;
}

void govr_audio_play(int clip, float gain) {
    if (g_ctx == NULL) {
        return;
    }
    ALuint buf = 0;
    if (clip == GOVR_CLIP_CHEER) {
        if (g_buf_cheer == 0 || g_src_cheer == 0) {
            return;
        }
        alSourceStop(g_src_cheer);
        alSourcei(g_src_cheer, AL_BUFFER, (ALint)g_buf_cheer);
        alSourcef(g_src_cheer, AL_GAIN, gain);
        alSourcePlay(g_src_cheer);
        return;
    }
    switch (clip) {
    case GOVR_CLIP_FIREWORK:
        buf = g_buf_firework;
        break;
    case GOVR_CLIP_LANDING:
        buf = g_buf_landing;
        break;
    case GOVR_CLIP_BOOST:
        buf = g_buf_boost;
        break;
    default:
        return;
    }
    if (buf == 0) {
        return;
    }
    ALuint src = g_src_oneshot[g_next_oneshot];
    g_next_oneshot = (g_next_oneshot + 1) % 8;
    alSourceStop(src);
    alSourcei(src, AL_BUFFER, (ALint)buf);
    alSourcef(src, AL_GAIN, gain);
    // Vary the pitch of bursts a little so a long show does not loop verbatim.
    alSourcef(src, AL_PITCH, clip == GOVR_CLIP_FIREWORK ? 0.9f + 0.2f * (0.5f + 0.5f * rnd()) : 1.0f);
    alSourcePlay(src);
}

void govr_audio_wind(float gain, float pitch) {
    if (g_ctx == NULL) {
        return;
    }
    if (gain < 0.0f) {
        gain = 0.0f;
    } else if (gain > 1.0f) {
        gain = 1.0f;
    }
    if (pitch < 0.5f) {
        pitch = 0.5f;
    } else if (pitch > 2.0f) {
        pitch = 2.0f;
    }
    alSourcef(g_src_wind, AL_GAIN, gain);
    alSourcef(g_src_wind, AL_PITCH, pitch);
    // Restart the loop if it somehow stopped (device underrun).
    ALint state = 0;
    alGetSourcei(g_src_wind, AL_SOURCE_STATE, &state);
    if (state != AL_PLAYING) {
        alSourcePlay(g_src_wind);
    }
}
