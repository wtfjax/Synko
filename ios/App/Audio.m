#import "Synko.h"
#include <math.h>

// AVAudioRecorder enforces the two-minute limit independently of WebKit.
@implementation SynkoController (Audio)
- (NSURL *)draftAudio {
    NSURL *base = [NSFileManager.defaultManager URLsForDirectory:NSApplicationSupportDirectory inDomains:NSUserDomainMask].firstObject;
    return [base URLByAppendingPathComponent:@"Synko/Draft.m4a"];
}
- (void)resetAudio {
    AVAudioSession *session = AVAudioSession.sharedInstance;
    [session setActive:NO withOptions:AVAudioSessionSetActiveOptionNotifyOthersOnDeactivation error:NULL];
    [session setCategory:AVAudioSessionCategorySoloAmbient error:NULL];
}
- (void)cancelRecording {
    self.recordID = nil;
    AVAudioRecorder *recorder = self.recorder;
    if (!recorder) return;
    self.recorder = nil;
    recorder.delegate = nil;
    [recorder stop];
    [self resetAudio];
    [NSFileManager.defaultManager removeItemAtURL:recorder.url error:NULL];
}
- (void)voiceFailed:(BOOL)denied {
    NSString *identifier = self.recordID;
    [self cancelRecording];
    if (identifier) [self deliver:@{@"k":@"nativeVoice",@"id":identifier,@"phase":@"failed",@"denied":@(denied)}];
}
- (void)beginRecording:(NSString *)identifier session:(NSString *)sid {
    [self cancelRecording];
    self.recordID = identifier;
    [AVAudioApplication requestRecordPermissionWithCompletionHandler:^(BOOL allowed) {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (![self.recordID isEqualToString:identifier] || !self.foreground || ![self.sessionID isEqualToString:sid]) return;
            if (!allowed) { [self voiceFailed:YES]; return; }
            AVAudioSession *session = AVAudioSession.sharedInstance;
            if (![session setCategory:AVAudioSessionCategoryRecord error:NULL] || ![session setActive:YES error:NULL]) {
                [self resetAudio]; [self voiceFailed:NO]; return;
            }
            NSDictionary *settings = @{AVFormatIDKey:@(kAudioFormatMPEG4AAC), AVSampleRateKey:@44100,
                AVNumberOfChannelsKey:@1, AVEncoderBitRateKey:@64000};
            NSURL *url = self.draftAudio;
            [NSFileManager.defaultManager removeItemAtURL:url error:NULL];
            AVAudioRecorder *recorder = [[AVAudioRecorder alloc] initWithURL:url settings:settings error:NULL];
            if (!recorder) { [self resetAudio]; [self voiceFailed:NO]; return; }
            self.recorder = recorder;
            recorder.delegate = self;
            if (![recorder recordForDuration:120.0]) { [self voiceFailed:NO]; return; }
            [self deliver:@{@"k":@"nativeVoice",@"id":identifier,@"phase":@"live"}];
        });
    }];
}
- (void)finishVoiceAt:(NSTimeInterval)duration {
    AVAudioRecorder *recorder = self.recorder;
    NSString *identifier = self.recordID;
    if (!identifier || !recorder) return;
    recorder.delegate = nil;
    [recorder stop];
    self.recorder = nil;
    [self resetAudio];
    NSData *data = [NSData dataWithContentsOfURL:recorder.url];
    [NSFileManager.defaultManager removeItemAtURL:recorder.url error:NULL];
    if (duration < .3 || data.length < 32 || data.length > 2*1024*1024) {
        [self voiceFailed:NO]; return;
    }
    self.recordID = nil;
    NSInteger seconds = (NSInteger)fmin(120, fmax(1, round(duration)));
    [self deliver:@{@"k":@"nativeVoice",@"phase":@"ready",@"id":identifier,
        @"data":[data base64EncodedStringWithOptions:0],@"seconds":@(seconds)}];
}
- (void)stopRecording {
    [self finishVoiceAt:self.recorder.currentTime];
}
- (void)audioRecorderDidFinishRecording:(AVAudioRecorder *)recorder successfully:(BOOL)flag {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (self.recorder != recorder) return;
        if (flag) [self finishVoiceAt:120];
        else [self voiceFailed:NO];
    });
}
- (void)audioRecorderEncodeErrorDidOccur:(AVAudioRecorder *)recorder error:(NSError *)error {
    dispatch_async(dispatch_get_main_queue(), ^{
        if (self.recorder == recorder) [self voiceFailed:NO];
    });
}
@end
