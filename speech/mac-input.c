// Audio Queue input for the Mac helper and iPhone app. An explicit request
// precedes input_open. No file is created. The callback runs on the queue.
#include "dictate.h"
#include <stdatomic.h>

#if __has_include(<AudioToolbox/AudioToolbox.h>)
#include <AudioToolbox/AudioToolbox.h>
#else
// Portable cross-build declarations for the public 64-bit Audio Queue ABI.
typedef void *AudioQueueRef;
typedef struct {
    double mSampleRate;
    uint32_t mFormatID, mFormatFlags, mBytesPerPacket, mFramesPerPacket;
    uint32_t mBytesPerFrame, mChannelsPerFrame, mBitsPerChannel, mReserved;
} AudioStreamBasicDescription;
typedef struct {
    const uint32_t mAudioDataBytesCapacity;
    void *const mAudioData;
    uint32_t mAudioDataByteSize;
    void *mUserData;
    const uint32_t mPacketDescriptionCapacity;
    void *const mPacketDescriptions;
    uint32_t mPacketDescriptionCount;
} *AudioQueueBufferRef;
typedef void AudioTimeStamp;
typedef void AudioStreamPacketDescription;
typedef void (*AudioQueueInputCallback)(void *, AudioQueueRef, AudioQueueBufferRef, const AudioTimeStamp *, uint32_t, const AudioStreamPacketDescription *);
enum { kAudioFormatLinearPCM=0x6c70636d, kLinearPCMFormatFlagIsSignedInteger=4, kLinearPCMFormatFlagIsPacked=8 };
extern int32_t AudioQueueNewInput(const AudioStreamBasicDescription *,AudioQueueInputCallback,void *,void *,void *,uint32_t,AudioQueueRef *);
extern int32_t AudioQueueAllocateBuffer(AudioQueueRef,uint32_t,AudioQueueBufferRef *);
extern int32_t AudioQueueEnqueueBuffer(AudioQueueRef,AudioQueueBufferRef,uint32_t,const AudioStreamPacketDescription *);
extern int32_t AudioQueueStart(AudioQueueRef,const AudioTimeStamp *);
extern int32_t AudioQueueStop(AudioQueueRef,unsigned char);
extern int32_t AudioQueueDispose(AudioQueueRef,unsigned char);
#endif
// The Mac helper is built on non-Apple hosts as well. Resolve only the system
// framework, never a library from the working directory.
#ifdef SYNKO_MAC_HELPER
#include <dlfcn.h>
#define QUEUE_API(X) X(AudioQueueNewInput) X(AudioQueueAllocateBuffer) X(AudioQueueEnqueueBuffer) X(AudioQueueStart) X(AudioQueueStop) X(AudioQueueDispose)
#define DECLARE(sym) static __typeof__(&sym) ptr_##sym;
QUEUE_API(DECLARE)
#define LOAD(sym) if (!(ptr_##sym=dlsym(lib,#sym))) return 0;
static int resolve_audio(void){
    void *lib=dlopen("/System/Library/Frameworks/AudioToolbox.framework/AudioToolbox",RTLD_NOW|RTLD_LOCAL);
    if(!lib)return 0;
    QUEUE_API(LOAD)
    return 1;
}
#define CALL(sym) ptr_##sym
#else
#define CALL(sym) sym
#endif
static AudioQueueRef microphone;
static _Atomic bool active;
static void receive(void *ctx,AudioQueueRef q,AudioQueueBufferRef data,
                    const AudioTimeStamp *start,uint32_t packets,const AudioStreamPacketDescription *desc){
    (void)ctx;(void)start;(void)packets;(void)desc;
    if(!atomic_load(&active))return;
    if(data->mAudioData && data->mAudioDataByteSize<=data->mAudioDataBytesCapacity)
        input_receive(data->mAudioData,data->mAudioDataByteSize/sizeof(int16_t));
    if(atomic_load(&active))CALL(AudioQueueEnqueueBuffer)(q,data,0,NULL);
}
void input_close(void) {
    atomic_store(&active,false);
    if(microphone) {
        CALL(AudioQueueStop)(microphone,true);
        CALL(AudioQueueDispose)(microphone,true);
        microphone=NULL;
    }
}
int input_open(void){
    if(microphone)return 0;
#ifdef SYNKO_MAC_HELPER
    if(!resolve_audio())return 0;
#endif
    AudioStreamBasicDescription fmt={
        .mSampleRate=SYNKO_RATE,.mFormatID=kAudioFormatLinearPCM,
        .mFormatFlags=kLinearPCMFormatFlagIsSignedInteger|kLinearPCMFormatFlagIsPacked,
        .mBitsPerChannel=16,.mChannelsPerFrame=1,
        .mBytesPerPacket=2,.mFramesPerPacket=1,.mBytesPerFrame=2
    };
    if(CALL(AudioQueueNewInput)(&fmt,receive,NULL,NULL,NULL,0,&microphone)){
        microphone=NULL;return 0;
    }
    for(int i=0;i<3;i++){
        AudioQueueBufferRef buffer=NULL;
        if(CALL(AudioQueueAllocateBuffer)(microphone,1280,&buffer)||
           CALL(AudioQueueEnqueueBuffer)(microphone,buffer,0,NULL)){
            input_close();return 0;
        }
    }
    atomic_store(&active,true);
    if(CALL(AudioQueueStart)(microphone,NULL)){input_close();return 0;}
    return 1;
}
