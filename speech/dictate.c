#include "dictate.h"
#include "whisper.h"
#include <stdlib.h>
#include <string.h>
#include <math.h>

// Do not write speech, tokens or model paths to logs.
static void quiet(enum ggml_log_level level, const char *text, void *user) {
    (void)level; (void)text; (void)user;
}

// Skip pressure clicks and near-silence before loading the recognizer.
// Require 120 ms of activity across 20 ms windows, then keep a short margin.
static int trim(const int16_t *pcm, size_t *offset, size_t *count, float *scale) {
    size_t n=*count, first=n, last=0, active=0;
    int peak=0;
    for (size_t i=0; i+320<=n; i+=320) {
        double power=0;
        for (int j=0;j<320;j++) {
            int v=pcm[i+j];
            power+=(double)v*v;
            if (abs(v)>peak) peak=abs(v);
        }
        if (power > 320.0*85*85) {
            if (!active++) first=i;
            last=i+320;
        }
    }
    if (active<6 || peak<260) return 0;
    *offset=first>4000?first-4000:0;
    *count=(last+6400<n?last+6400:n)-*offset;
    *scale=fminf(8.0f/32768,0.95f/peak);
    return 1;
}

int synko_dictate(const int16_t *pcm, size_t count, const char *path,
                  const void *mapped, size_t length, char *result,
                  bool (*cancelled)(void *), void *request) {
    size_t offset=0;
    float scale=0;
    result[0]=0;
    if (!pcm || count<3200 || count>SYNKO_FRAMES || !trim(pcm,&offset,&count,&scale)) return SYNKO_SILENCE;
    if (cancelled && cancelled(request)) return SYNKO_CANCEL;
    size_t n=count < SYNKO_RATE ? SYNKO_RATE : count;
    float *samples=calloc(n,sizeof(float));
    if (!samples) return SYNKO_ENGINE;
    for (size_t i=0;i<count;i++) samples[i]=pcm[offset+i]*scale;
    whisper_log_set(quiet,NULL);
    struct whisper_context_params options=whisper_context_default_params();
    options.use_gpu=false;
    struct whisper_context *ctx=mapped
        ? whisper_init_from_buffer_with_params((void *)mapped,length,options)
        : whisper_init_from_file_with_params(path,options);
    if (!ctx) {free(samples);return SYNKO_ENGINE;}
    struct whisper_full_params p=whisper_full_default_params(WHISPER_SAMPLING_GREEDY);
    p.language="pt";
    p.translate=false;
    p.n_threads=3;
    p.no_context=true;
    p.no_timestamps=true;
    p.suppress_blank=true;
    p.suppress_nst=true;
    p.print_progress=p.print_realtime=p.print_special=p.print_timestamps=false;
    p.greedy.best_of=1;
    p.temperature_inc=0;
    // Whisper normally encodes a full 30 s window even for a short phrase.
    // Keep padding for the end of speech without doing all that extra work.
    size_t frames=((n+319)/320+150+63)&~(size_t)63;
    if(frames<512)frames=512;
    if(frames<1500)p.audio_ctx=(int)frames;
    // Bound a decoder loop on a short utterance with background noise.
    if(n < 20*SYNKO_RATE) p.max_tokens=(int)(n/1600)+16;
    p.abort_callback=cancelled;
    p.abort_callback_user_data=request;
    int status=SYNKO_SILENCE;
    if (cancelled && cancelled(request)) status=SYNKO_CANCEL;
    else if (whisper_full(ctx,p,samples,(int)n)) status=SYNKO_ENGINE;
    else {
        size_t used=0;
        int segments=whisper_full_n_segments(ctx);
        for (int i=0;i<segments;i++) {
            if (whisper_full_get_segment_no_speech_prob(ctx,i)>0.85f) continue;
            const char *text=whisper_full_get_segment_text(ctx,i);
            if (!text) continue;
            while (*text && (unsigned char)*text<=' ') text++;
            size_t len=strlen(text);
            if (!len) continue;
            if (used+len+2>SYNKO_TEXT) {status=SYNKO_LIMIT;break;}
            if (used) result[used++]=' ';
            for (size_t k=0;k<len;k++) result[used++]=(unsigned char)text[k]<' '?' ':text[k];
            result[used]=0;
            status=SYNKO_OK;
        }
    }
    whisper_free(ctx);
    free(samples);
    if (cancelled && cancelled(request)) return SYNKO_CANCEL;
    return status;
}
