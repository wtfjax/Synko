#include "dictate.h"
#define MA_NO_DECODING
#define MA_NO_ENCODING
#define MA_NO_RESOURCE_MANAGER
#define MA_NO_NODE_GRAPH
#define MA_NO_ENGINE
#define MA_NO_GENERATION
#define MA_NO_JACK
#define MA_NO_NULL
#define MINIAUDIO_IMPLEMENTATION
#include "miniaudio.h"

static ma_device device;
static void receive(ma_device *dev,void *out,const void *input,ma_uint32 frames) {
    (void)dev;(void)out;
    if(input) input_receive(input,frames);
}
int input_open(void) {
    ma_device_config config=ma_device_config_init(ma_device_type_capture);
    config.capture.format=ma_format_s16;
    config.capture.channels=1;
    config.sampleRate=SYNKO_RATE;
    config.dataCallback=receive;
    if(ma_device_init(NULL,&config,&device)!=MA_SUCCESS)return 0;
    if(ma_device_start(&device)!=MA_SUCCESS) {ma_device_uninit(&device);return 0;}
    return 1;
}
void input_close(void) {
    ma_device_uninit(&device);
}
