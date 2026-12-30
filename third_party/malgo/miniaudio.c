#include "_cgo_export.h"

#define MINIAUDIO_IMPLEMENTATION
#include "miniaudio.h"

static void goLogCallbackWrapper(void* pUserData, ma_uint32 logLevel, const char *message) {
    goLogCallback((ma_context*) pUserData, (char *)message);
}

// Note that the context in the argument has not been initialized here. We will only use the pointer as pUserData
// so that we could easily identify which context a log callback belongs to.
void goSetContextConfigCallbacks(ma_context_config* pConfig, ma_context* pContext) {
    ma_log* log = malloc(sizeof(ma_log));
    ma_log_init(NULL, log); // TODO: Set allocation callback?
    ma_log_register_callback(log, ma_log_callback_init(goLogCallbackWrapper, (void*)pContext));
    pConfig->pLog = log;
}

static void goDataCallbackWrapper(ma_device *pDevice,
                                  void *pOutput, const void *pInput,
                                  ma_uint32 frames)
{
    goDataCallback(pDevice, pOutput, (void *)pInput, frames);
}

void goSetDeviceConfigCallbacks(ma_device_config* pConfig) {
    pConfig->dataCallback = goDataCallbackWrapper;
    pConfig->stopCallback = goStopCallback;
}

typedef struct {
    malgo_data_hook hook;
    void *pUser;
} malgo_hook;

static void goDataHookWrapper(ma_device *pDevice,
                              void *pOutput, const void *pInput,
                              ma_uint32 frames)
{
    malgo_hook *h = (malgo_hook *)pDevice->pUserData;
    ma_uint32 done = h->hook(h->pUser, pOutput, frames);
    if (done < frames) {
        ma_uint32 bpf = ma_get_bytes_per_frame(pDevice->playback.format, pDevice->playback.channels);
        goDataCallback(pDevice, (char *)pOutput + (size_t)done * bpf, (void *)pInput, frames - done);
    }
}

// The hook lives in the device's pUserData; the caller frees the returned block after
// the device is uninitialized.
void* goSetDeviceConfigHook(ma_device_config* pConfig, void* hook, void* pUser) {
    malgo_hook *h = ma_malloc(sizeof(malgo_hook), NULL);
    if (h == NULL) {
        return NULL;
    }
    h->hook = (malgo_data_hook)hook;
    h->pUser = pUser;
    pConfig->dataCallback = goDataHookWrapper;
    pConfig->stopCallback = goStopCallback;
    pConfig->pUserData = h;
    return h;
}

#if defined(MA_HAS_AAUDIO)
// miniaudio opens an AAudio stream in low-latency mode or in none; power saving (the output that
// wakes less often, the deep buffer) is set through a stand-in for the builder's call.
static ma_proc malgoSetPerformanceMode;

static void malgoPowerSavingMode(ma_AAudioStreamBuilder* pBuilder, ma_aaudio_performance_mode_t mode) {
    if (mode == MA_AAUDIO_PERFORMANCE_MODE_NONE) {
        mode = MA_AAUDIO_PERFORMANCE_MODE_POWER_SAVING;
    }
    ((MA_PFN_AAudioStreamBuilder_setPerformanceMode)malgoSetPerformanceMode)(pBuilder, mode);
}

void goAAudioPowerSaving(ma_context* pContext) {
    ma_proc cur = pContext->aaudio.AAudioStreamBuilder_setPerformanceMode;
    if (pContext->backend != ma_backend_aaudio || cur == NULL || cur == (ma_proc)malgoPowerSavingMode) {
        return;
    }
    malgoSetPerformanceMode = cur;
    pContext->aaudio.AAudioStreamBuilder_setPerformanceMode = (ma_proc)malgoPowerSavingMode;
}

typedef ma_aaudio_result_t (*malgo_PFN_AAudioStream_requestPause)(ma_AAudioStream* pStream);

// goDevicePause pauses an AAudio playback stream (on) or starts it again: it keeps what it has
// queued and asks for no audio meanwhile. 0 when done, -1 when not an AAudio stream or refused.
int goDevicePause(ma_device* pDevice, int on) {
    static ma_proc requestPause;
    ma_AAudioStream* pStream;
    ma_aaudio_result_t r;
    if (pDevice->pContext->backend != ma_backend_aaudio || pDevice->aaudio.pStreamPlayback == NULL) {
        return -1;
    }
    pStream = (ma_AAudioStream*)pDevice->aaudio.pStreamPlayback;
    if (on) {
        if (requestPause == NULL) {
            requestPause = ma_dlsym(ma_context_get_log(pDevice->pContext), pDevice->pContext->aaudio.hAAudio, "AAudioStream_requestPause");
        }
        if (requestPause == NULL) {
            return -1;
        }
        r = ((malgo_PFN_AAudioStream_requestPause)requestPause)(pStream);
    } else {
        r = ((MA_PFN_AAudioStream_requestStart)pDevice->pContext->aaudio.AAudioStream_requestStart)(pStream);
    }
    return r == 0 ? 0 : -1;
}
#else
void goAAudioPowerSaving(ma_context* pContext) { (void)pContext; }
int goDevicePause(ma_device* pDevice, int on) { (void)pDevice; (void)on; return -1; }
#endif
