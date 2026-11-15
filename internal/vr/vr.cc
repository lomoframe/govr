// C++ translation unit: openvr.h is a C++ header, so the shim has to be C++
// with a plain C surface for cgo.
#include "vr.h"

#include <openvr.h>

#include <cstdint>
#include <cstdio>
#include <cstring>

namespace {

vr::IVRSystem *g_sys = nullptr;
vr::IVRCompositor *g_comp = nullptr;
vr::TrackedDevicePose_t g_poses[vr::k_unMaxTrackedDeviceCount];

// HmdMatrix34_t is row-major with the translation in the last column; the
// output is a column-major 4x4 as OpenGL wants it.
void mat34_to_mat4(const vr::HmdMatrix34_t &in, float *out) {
    out[0] = in.m[0][0];
    out[1] = in.m[1][0];
    out[2] = in.m[2][0];
    out[3] = 0.0f;
    out[4] = in.m[0][1];
    out[5] = in.m[1][1];
    out[6] = in.m[2][1];
    out[7] = 0.0f;
    out[8] = in.m[0][2];
    out[9] = in.m[1][2];
    out[10] = in.m[2][2];
    out[11] = 0.0f;
    out[12] = in.m[0][3];
    out[13] = in.m[1][3];
    out[14] = in.m[2][3];
    out[15] = 1.0f;
}

} // namespace

extern "C" {

int govr_vr_present(void) { return vr::VR_IsHmdPresent() ? 1 : 0; }

int govr_vr_init(char *err, int errlen) {
    if (err != nullptr && errlen > 0) {
        err[0] = '\0';
    }
    if (!vr::VR_IsHmdPresent()) {
        snprintf(err, static_cast<size_t>(errlen), "SteamVR reports no headset");
        return 1;
    }

    vr::EVRInitError e = vr::VRInitError_None;
    g_sys = vr::VR_Init(&e, vr::VRApplication_Scene);
    if (e != vr::VRInitError_None) {
        snprintf(err, static_cast<size_t>(errlen), "%s",
                 vr::VR_GetVRInitErrorAsEnglishDescription(e));
        g_sys = nullptr;
        return 2;
    }

    g_comp = vr::VRCompositor();
    if (g_comp == nullptr) {
        snprintf(err, static_cast<size_t>(errlen), "compositor unavailable");
        return 3;
    }

    g_comp->SetTrackingSpace(vr::TrackingUniverseStanding);
    memset(g_poses, 0, sizeof(g_poses));
    return 0;
}

void govr_vr_shutdown(void) {
    g_comp = nullptr;
    if (g_sys != nullptr) {
        vr::VR_Shutdown();
        g_sys = nullptr;
    }
}

void govr_vr_render_size(int *w, int *h) {
    uint32_t rw = 0;
    uint32_t rh = 0;
    if (g_sys != nullptr) {
        g_sys->GetRecommendedRenderTargetSize(&rw, &rh);
    }
    *w = static_cast<int>(rw);
    *h = static_cast<int>(rh);
}

void govr_vr_projection(int eye, float near_z, float far_z, float *out16) {
    memset(out16, 0, sizeof(float) * 16);
    if (g_sys == nullptr) {
        return;
    }
    // HmdMatrix44_t is row-major; OpenGL/mgl32 want column-major.
    const vr::HmdMatrix44_t m =
        g_sys->GetProjectionMatrix(static_cast<vr::EVREye>(eye), near_z, far_z);
    for (int row = 0; row < 4; ++row) {
        for (int col = 0; col < 4; ++col) {
            out16[col * 4 + row] = m.m[row][col];
        }
    }
}

void govr_vr_eye_to_head(int eye, float *out16) {
    memset(out16, 0, sizeof(float) * 16);
    if (g_sys == nullptr) {
        return;
    }
    mat34_to_mat4(g_sys->GetEyeToHeadTransform(static_cast<vr::EVREye>(eye)), out16);
}

int govr_vr_wait_poses(void) {
    if (g_comp == nullptr) {
        return -1;
    }
    vr::TrackedDevicePose_t poses[vr::k_unMaxTrackedDeviceCount];
    const vr::EVRCompositorError e =
        g_comp->WaitGetPoses(poses, vr::k_unMaxTrackedDeviceCount, nullptr, 0);
    if (e != vr::VRCompositorError_None) {
        return static_cast<int>(e);
    }
    memcpy(g_poses, poses, sizeof(poses));
    return 0;
}

int govr_vr_pose(int device, float *out16) {
    if (device < 0 || device >= static_cast<int>(vr::k_unMaxTrackedDeviceCount)) {
        return 0;
    }
    if (!g_poses[device].bPoseIsValid) {
        return 0;
    }
    mat34_to_mat4(g_poses[device].mDeviceToAbsoluteTracking, out16);
    return 1;
}

int govr_vr_submit(int eye, unsigned int texture) {
    if (g_comp == nullptr) {
        return -1;
    }
    vr::Texture_t tex;
    tex.handle = reinterpret_cast<void *>(static_cast<uintptr_t>(texture));
    tex.eType = vr::TextureType_OpenGL;
    tex.eColorSpace = vr::ColorSpace_Gamma;

    vr::VRTextureBounds_t bounds;
    bounds.uMin = 0.0f;
    bounds.vMin = 0.0f;
    bounds.uMax = 1.0f;
    bounds.vMax = 1.0f;

    const vr::EVRCompositorError e =
        g_comp->Submit(static_cast<vr::EVREye>(eye), &tex, &bounds, vr::Submit_Default);
    return static_cast<int>(e);
}

int govr_vr_poll_event(int *event_type) {
    if (g_sys == nullptr) {
        return 0;
    }
    vr::VREvent_t ev;
    memset(&ev, 0, sizeof(ev));
    if (!g_sys->PollNextEvent(&ev, sizeof(ev))) {
        return 0;
    }
    *event_type = static_cast<int>(ev.eventType);
    return 1;
}

int govr_vr_is_quit_event(int event_type) {
    switch (static_cast<vr::EVREventType>(event_type)) {
    case vr::VREvent_Quit:
    case vr::VREvent_ProcessQuit:
    case vr::VREvent_DriverRequestedQuit:
        return 1;
    default:
        return 0;
    }
}

int govr_vr_controller_aim(unsigned int device, float *out16) {
    if (g_sys == nullptr || device >= vr::k_unMaxTrackedDeviceCount) {
        return 0;
    }
    vr::VRControllerState_t state;
    memset(&state, 0, sizeof(state));
    vr::TrackedDevicePose_t pose;
    memset(&pose, 0, sizeof(pose));
    if (!g_sys->GetControllerStateWithPose(vr::TrackingUniverseStanding,
                                          static_cast<vr::TrackedDeviceIndex_t>(device),
                                          &state, sizeof(state), &pose)) {
        return 0;
    }
    if (!pose.bPoseIsValid) {
        return 0;
    }
    mat34_to_mat4(pose.mDeviceToAbsoluteTracking, out16);
    return 1;
}

int govr_vr_controller(int hand, unsigned int *device) {
    if (g_sys == nullptr) {
        return -1;
    }
    const vr::ETrackedControllerRole role =
        hand == 0 ? vr::TrackedControllerRole_LeftHand : vr::TrackedControllerRole_RightHand;
    const vr::TrackedDeviceIndex_t idx = g_sys->GetTrackedDeviceIndexForControllerRole(role);
    if (idx == vr::k_unTrackedDeviceIndexInvalid) {
        return -1;
    }
    *device = static_cast<unsigned int>(idx);
    return 0;
}

int govr_vr_controller_state(unsigned int device, float *axis_x, float *axis_y, float *trigger_axis,
                             unsigned long long *raw_buttons, unsigned int *buttons) {
    if (g_sys == nullptr || device >= vr::k_unMaxTrackedDeviceCount) {
        return 0;
    }
    vr::VRControllerState_t state;
    memset(&state, 0, sizeof(state));
    if (!g_sys->GetControllerState(static_cast<vr::TrackedDeviceIndex_t>(device), &state, sizeof(state))) {
        return 0;
    }

    unsigned int bits = 0;
    const uint64_t pressed = state.ulButtonPressed;
    if (pressed & vr::ButtonMaskFromId(vr::k_EButton_SteamVR_Trigger)) {
        bits |= 1u << 0;
    }
    if (pressed & vr::ButtonMaskFromId(vr::k_EButton_Grip)) {
        bits |= 1u << 1;
    }
    if (pressed & vr::ButtonMaskFromId(vr::k_EButton_A)) {
        bits |= 1u << 2;
    }
    if (pressed & vr::ButtonMaskFromId(vr::k_EButton_ApplicationMenu)) {
        bits |= 1u << 3;
    }
    if (pressed & vr::ButtonMaskFromId(vr::k_EButton_SteamVR_Touchpad)) {
        bits |= 1u << 4;
    }

    *axis_x = state.rAxis[0].x;
    *axis_y = state.rAxis[0].y;
    // The trigger sits on rAxis[1] for wand-style controllers but on rAxis[2]
    // for the streamed Deckard pads used here, where rAxis[1] stays zero.
    *trigger_axis = state.rAxis[1].x > state.rAxis[2].x ? state.rAxis[1].x : state.rAxis[2].x;
    *raw_buttons = state.ulButtonPressed;
    *buttons = bits;
    return 1;
}

int govr_vr_controller_axes(unsigned int device, float *out2, int count) {
    if (g_sys == nullptr || device >= vr::k_unMaxTrackedDeviceCount || out2 == nullptr) {
        return 0;
    }
    vr::VRControllerState_t state;
    memset(&state, 0, sizeof(state));
    if (!g_sys->GetControllerState(static_cast<vr::TrackedDeviceIndex_t>(device), &state, sizeof(state))) {
        return 0;
    }
    if (count > 5) {
        count = 5;
    }
    for (int i = 0; i < count; ++i) {
        out2[i * 2 + 0] = state.rAxis[i].x;
        out2[i * 2 + 1] = state.rAxis[i].y;
    }
    return 1;
}

} // extern "C"
