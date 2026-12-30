#ifndef H_MALGO
#define H_MALGO

#include "miniaudio.h"

#ifdef __cplusplus
extern "C" {
#endif

extern void goLogCallback(ma_context* pContext, char* message);
void goSetContextConfigCallbacks(ma_context_config* pConfig, ma_context* pContext);

extern void goDataCallback(ma_device *pDevice, void *pOutput, void *pInput, ma_uint32 frameCount);
extern void goStopCallback(ma_device* pDevice);
void goSetDeviceConfigCallbacks(ma_device_config* pConfig);

// A data hook is a C function the playback callback runs first: it writes up to frameCount
// frames to pOutput and returns how many it wrote; Go's data callback is called for the rest
// only, so a hook that has the audio ready keeps the callback out of Go.
typedef ma_uint32 (*malgo_data_hook)(void* pUser, void* pOutput, ma_uint32 frameCount);
void* goSetDeviceConfigHook(ma_device_config* pConfig, void* hook, void* pUser);

// AAudio (Android): streams the context opens without a performance mode ask for power saving,
// and a playback stream pauses keeping what it queued (0 when done).
void goAAudioPowerSaving(ma_context* pContext);
int goDevicePause(ma_device* pDevice, int on);

#ifdef __cplusplus
}
#endif

#endif
