#ifndef GOVR_VR_H
#define GOVR_VR_H

#ifdef __cplusplus
extern "C" {
#endif

/* Returns 1 when a headset is known to SteamVR. */
int govr_vr_present(void);

/* Initialises OpenVR in scene mode. Returns 0 on success, keeps a human
 * readable reason in err otherwise. */
int govr_vr_init(char *err, int errlen);
void govr_vr_shutdown(void);

/* Loads the SteamVR action manifest that binds app actions to buttons the
 * legacy button enum does not expose (the right-hand X). Returns 1 on success
 * and leaves a reason in err otherwise. */
int govr_vr_init_actions(const char *manifest_path, char *err, int errlen);
/* Reads the action set: stick/turn axes, trigger pull and the jump/dash
 * buttons. Returns 1 when actions are live, 0 when the app should fall back to
 * legacy controller state. */
int govr_vr_actions(float *move_x, float *move_y, float *turn_x, float *trigger, int *jump, int *dash,
                    int *glide);

void govr_vr_render_size(int *w, int *h);

/* Column-major 4x4 matrices, directly usable by OpenGL. */
void govr_vr_projection(int eye, float near_z, float far_z, float *out16);
void govr_vr_eye_to_head(int eye, float *out16);

/* Blocks until the compositor has new poses for this frame. */
int govr_vr_wait_poses(void);

/* Fills out16 with the device-to-standing matrix. Returns 0 when the pose is
 * not valid this frame. */
int govr_vr_pose(int device, float *out16);

int govr_vr_submit(int eye, unsigned int texture);

/* Returns 1 and fills event_type when an event was pending. */
int govr_vr_poll_event(int *event_type);
/* Returns 1 when the event type means "application should exit". */
int govr_vr_is_quit_event(int event_type);

/* Aim pose of a controller (device -Z points where the user aims).
 * Returns 0 when the pose is not valid yet. */
int govr_vr_controller_aim(unsigned int device, float *out16);

/* hand: 0 = left, 1 = right. Returns 0 and fills device when present. */
int govr_vr_controller(int hand, unsigned int *device);
/* Semantic button bits: 1 trigger, 2 grip, 4 A, 8 menu, 16 stick click. */
int govr_vr_controller_state(unsigned int device, float *axis_x, float *axis_y, float *trigger_axis,
                             unsigned long long *raw_buttons, unsigned int *buttons);

/* Copies count raw rAxis x/y pairs into out2 (2 floats per axis, up to 5). */
int govr_vr_controller_axes(unsigned int device, float *out2, int count);

#ifdef __cplusplus
}
#endif

#endif
