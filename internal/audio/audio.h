#ifndef GOVR_AUDIO_H
#define GOVR_AUDIO_H

#ifdef __cplusplus
extern "C" {
#endif

/* Clip ids shared with the Go side. */
#define GOVR_CLIP_FIREWORK 0
#define GOVR_CLIP_LANDING 1
#define GOVR_CLIP_BOOST 2
#define GOVR_CLIP_CHEER 3

/* Opens the default OpenAL device and synthesises every clip. Returns 1 on
 * success and leaves a reason in err otherwise. */
int govr_audio_init(char *err, int errlen);
void govr_audio_shutdown(void);

/* Plays a one-shot clip (GOVR_CLIP_*) at the given gain. */
void govr_audio_play(int clip, float gain);

/* Drives the looping wind source: gain 0 silences it. pitch scales the loop. */
void govr_audio_wind(float gain, float pitch);

#ifdef __cplusplus
}
#endif

#endif
