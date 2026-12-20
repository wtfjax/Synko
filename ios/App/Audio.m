#import "Synko.h"
#include "dictate.h"
#include <stdatomic.h>
#include <string.h>

// AudioQueue has one callback writer. Stop/dispose finishes before the main
// queue reads the samples. Only an editable string returns to WebKit.
static int16_t samples[SYNKO_FRAMES];
static _Atomic size_t written;
static _Atomic uint64_t generation;
void input_receive(const int16_t *data, size_t frames) {
    size_t at = atomic_load(&written);
    if (frames > SYNKO_FRAMES-at) frames = SYNKO_FRAMES-at;
    memcpy(samples+at, data, frames*sizeof(*samples));
    atomic_store(&written, at+frames);
}
static bool cancelled(void *token) {
    return atomic_load(&generation) != *(uint64_t *)token;
}

@implementation SynkoController (Audio)
- (void)resetAudio {
    AVAudioSession *session = AVAudioSession.sharedInstance;
    [session setActive:NO withOptions:AVAudioSessionSetActiveOptionNotifyOthersOnDeactivation error:NULL];
    [session setCategory:AVAudioSessionCategorySoloAmbient error:NULL];
}
- (void)cancelRecording {
    self.recordID = nil;
    atomic_fetch_add(&generation, 1);
    if (self.listening) {
        self.listening = NO;
        input_close();
        [self resetAudio];
        memset(samples, 0, sizeof(samples));
    }
}
- (void)dictationFailure:(NSString *)reason {
    NSString *identifier = self.recordID;
    [self cancelRecording];
    if (identifier) [self deliver:@{@"k":@"dictation", @"id":identifier, @"phase":@"failed", @"error":reason}];
}
- (void)beginRecording:(NSString *)identifier session:(NSString *)sid {
    [self cancelRecording];
    self.recordID = identifier;
    uint64_t token = atomic_load(&generation);
    [AVAudioApplication requestRecordPermissionWithCompletionHandler:^(BOOL allowed) {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (token != atomic_load(&generation) || !self.foreground || ![self.sessionID isEqualToString:sid]) return;
            if (!allowed) { [self dictationFailure:@"denied"]; return; }
            AVAudioSession *session = AVAudioSession.sharedInstance;
            atomic_store(&written, 0);
            if (![session setCategory:AVAudioSessionCategoryRecord error:NULL] ||
                ![session setActive:YES error:NULL] || !input_open()) {
                [self resetAudio]; [self dictationFailure:@"microphone"]; return;
            }
            self.listening = YES;
            [self deliver:@{@"k":@"dictation", @"id":identifier, @"phase":@"live"}];
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, SYNKO_SECONDS * (int64_t)NSEC_PER_SEC),
                           dispatch_get_main_queue(), ^{
                if (token == atomic_load(&generation) && self.listening) [self stopRecording];
            });
        });
    }];
}
- (void)stopRecording {
    if (!self.listening || !self.recordID) return;
    self.listening = NO;
    input_close();
    [self resetAudio];
    uint64_t token = atomic_load(&generation);
    NSString *identifier = self.recordID, *sid = self.sessionID;
    size_t count = atomic_load(&written);
    NSMutableData *pcm = [NSMutableData dataWithLength:count*sizeof(*samples)];
    if (count && pcm) memcpy(pcm.mutableBytes, samples, pcm.length);
    memset(samples, 0, sizeof(samples));
    if (!pcm || count<SYNKO_RATE/5) { [self dictationFailure:@"empty"]; return; }

    [self deliver:@{@"k":@"dictation", @"id":identifier, @"phase":@"working"}];
    NSURL *model = [NSBundle.mainBundle URLForResource:@"ggml-base-q5_1" withExtension:@"bin"];
    dispatch_async(self.speechQueue, ^{
        @autoreleasepool {
            uint64_t job = token;
            char text[SYNKO_TEXT] = {0};
            int status = model ? synko_dictate(pcm.bytes, count, model.path.UTF8String,
                NULL, 0, text, cancelled, &job) : SYNKO_ENGINE;
            memset(pcm.mutableBytes, 0, pcm.length);
            NSString *words = status == SYNKO_OK ? [NSString stringWithUTF8String:text] : nil;
            dispatch_async(dispatch_get_main_queue(), ^{
                if (token != atomic_load(&generation) || !self.foreground || ![sid isEqualToString:self.sessionID]) return;
                if (!words.length) {
                    [self dictationFailure:status==SYNKO_SILENCE ? @"empty" : status==SYNKO_LIMIT ? @"limit" : @"model"];
                    return;
                }
                self.recordID = nil;
                [self deliver:@{@"k":@"dictation", @"phase":@"text", @"id":identifier, @"text":words}];
            });
        }
    });
}
@end
