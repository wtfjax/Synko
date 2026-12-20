#include "dictate.h"
#include <jni.h>
#include <android/asset_manager.h>
#include <android/asset_manager_jni.h>
#include <stdatomic.h>
#include <string.h>

// Serialized by Dictation.java. Native code only holds JNI references for the
// duration of one call and never calls the JVM from a Whisper worker thread.
static _Atomic jint cancelled_job;
static bool abort_job(void *ptr) {
    return atomic_load(&cancelled_job)==*(jint *)ptr;
}
JNIEXPORT void JNICALL
Java_br_com_synko_previa_Dictation_cancelNative(JNIEnv *env,jclass type,jint token) {
    (void)env; (void)type;
    atomic_store(&cancelled_job,token);
}
JNIEXPORT jbyteArray JNICALL
Java_br_com_synko_previa_Dictation_transcribe(JNIEnv *env,jclass type,jobject assets,
                                             jshortArray samples,jint count,jint token) {
    (void)type;
    if(!samples||!assets||count<0||count>SYNKO_FRAMES||count>(*env)->GetArrayLength(env,samples))return NULL;
    AAssetManager *manager=AAssetManager_fromJava(env,assets);
    AAsset *asset=manager?AAssetManager_open(manager,"ggml-base-q5_1.bin",AASSET_MODE_BUFFER):NULL;
    if(!asset)return NULL;
    const void *model=AAsset_getBuffer(asset);
    size_t length=(size_t)AAsset_getLength(asset);
    char text[SYNKO_TEXT]={0};
    jbyte status=SYNKO_ENGINE;
    if(model&&length==59707625){
        jshort *data=(*env)->GetShortArrayElements(env,samples,NULL);
        if(data){
            status=(jbyte)synko_dictate(data,count,NULL,model,length,text,abort_job,&token);
            (*env)->ReleaseShortArrayElements(env,samples,data,JNI_ABORT);
        }
    }
    AAsset_close(asset);
    if((*env)->ExceptionCheck(env))return NULL;
    jsize len=status==SYNKO_OK?(jsize)strlen(text):0;
    jbyteArray bytes=(*env)->NewByteArray(env,len+1);
    if(bytes){
        (*env)->SetByteArrayRegion(env,bytes,0,1,&status);
        if(len)(*env)->SetByteArrayRegion(env,bytes,1,len,(jbyte *)text);
    }
    return bytes;
}
