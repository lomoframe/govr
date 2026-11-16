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
static ALuint g_buf_firework, g_buf_landing, g_buf_boost, g_buf_wind;
static ALuint g_src_wind;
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

// Firework: a soft pop, a shimmering sparkle and a warm two-tone chime, so it
// reads as a celebration rather than an explosion.
static ALuint render_firework(void) {
    int n = (int)(SR * 1.3f);
    float *pcm = (float *)calloc((size_t)n, sizeof(float));
    if (pcm == NULL) {
        return 0;
    }
    float lp = 0.0f;
    for (int i = 0; i < n; i++) {
        float t = (float)i / (float)SR;
        float noise = rnd();

        // Ignition: a short airy pop with a little body.
        lp += 0.30f * (noise - lp);
        float pop = (lp * 0.9f + sinf(TWO_PI * 190.0f * t) * 0.45f) * expf(-26.0f * t);

        // Sparks: bright noise gated in random grains, fading over a second.
        float grain = 0.45f + 0.55f * rnd();
        float shimmer = (noise - lp) * 0.15f * grain * expf(-2.4f * t);

        // Chime comes in just after the pop: a fifth, gently decaying.
        float tc = t - 0.07f;
        float chime = 0.0f;
        if (tc > 0.0f) {
            float attack = tc < 0.03f ? tc / 0.03f : 1.0f;
            chime = (sinf(TWO_PI * 660.0f * tc) * 0.55f + sinf(TWO_PI * 990.0f * tc) * 0.30f) *
                    expf(-3.2f * tc) * attack;
        }
        pcm[i] = 0.5f * pop + 0.5f * shimmer + 0.42f * chime;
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

    alGenSources(8, g_src_oneshot);
    for (int i = 0; i < 8; i++) {
        alSourcei(g_src_oneshot[i], AL_SOURCE_RELATIVE, AL_TRUE);
    }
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
    ALuint bufs[4] = {g_buf_firework, g_buf_landing, g_buf_boost, g_buf_wind};
    alDeleteBuffers(4, bufs);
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
