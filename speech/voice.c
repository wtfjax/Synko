// Separate short-lived process. Only the microphone callback writes PCM.
// EOF on the control pipe cancels, so an unexpected parent exit stops capture.
#include "dictate.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdatomic.h>
#ifdef _WIN32
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <io.h>
#include <fcntl.h>
static uint64_t clock_ms(void){return GetTickCount64();}
static int control(void){
    HANDLE in=GetStdHandle(STD_INPUT_HANDLE);
    DWORD n=0;
    char c;
    if(!PeekNamedPipe(in,NULL,0,NULL,&n,NULL))return -1;
    if(!n){Sleep(25);return 0;}
    return ReadFile(in,&c,1,&n,NULL)&&n==1&&c=='s'?1:-1;
}
#else
#include <unistd.h>
#include <time.h>
#include <poll.h>
#include <errno.h>
static uint64_t clock_ms(void){
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC,&t);
    return (uint64_t)t.tv_sec*1000+t.tv_nsec/1000000;
}
static int control(void){
    struct pollfd in={STDIN_FILENO,POLLIN,0};
    char c;
    int n=poll(&in,1,25);
    if(n==0 || (n<0&&errno==EINTR))return 0;
    return n>0 && read(STDIN_FILENO,&c,1)==1 && c=='s'?1:-1;
}
#endif
static int16_t pcm[SYNKO_FRAMES];
static _Atomic size_t written;
void input_receive(const int16_t *data,size_t frames) {
    size_t at=atomic_load(&written);
    if(frames>SYNKO_FRAMES-at)frames=SYNKO_FRAMES-at;
    memcpy(pcm+at,data,frames*sizeof(*pcm));
    atomic_store(&written,at+frames);
}
int main(int argc,char **argv){
    if(argc!=2)return 64;
#ifdef _WIN32
    _setmode(_fileno(stdin),_O_BINARY);
    _setmode(_fileno(stdout),_O_BINARY);
#endif
    // No capture occurs in this mode. Used with generated audio in tests.
    if(!strcmp(argv[1],"--pcm")){
        size_t n=fread(pcm,sizeof(*pcm),SYNKO_FRAMES,stdin);
        if(ferror(stdin)||fgetc(stdin)!=EOF)return 65;
        atomic_store(&written,n);
    } else if(!strcmp(argv[1],"--capture")){
        if(!input_open()){puts("failed:microphone");return 5;}
        puts("live");fflush(stdout);
        uint64_t until=clock_ms()+1000*SYNKO_SECONDS;
        int state=0;
        while(clock_ms()<until && atomic_load(&written)<SYNKO_FRAMES && (state=control())==0){}
        input_close();
        if(state<0)return 3;
        puts("working");fflush(stdout);
    } else return 64;
    char result[SYNKO_TEXT];
    int status=synko_dictate(pcm,atomic_load(&written),"ggml-base-q5_1.bin",NULL,0,result,NULL,NULL);
    memset(pcm,0,sizeof(pcm));
    if(status==SYNKO_OK)printf("text:%s\n",result);
    else if(status==SYNKO_SILENCE)puts("failed:empty");
    else if(status==SYNKO_LIMIT)puts("failed:limit");
    else puts("failed:model");
    return status;
}
