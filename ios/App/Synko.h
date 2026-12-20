#import <UIKit/UIKit.h>
#import <Foundation/Foundation.h>
#import <WebKit/WebKit.h>
#import <PhotosUI/PhotosUI.h>
#import <QuickLook/QuickLook.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <AVFoundation/AVFoundation.h>
#import <AVFAudio/AVFAudio.h>
#import <Security/Security.h>
#import <Network/Network.h>
#import <ImageIO/ImageIO.h>
#import <UserNotifications/UserNotifications.h>
#import "libSynko.h"

@interface SynkoController : UIViewController <WKNavigationDelegate, WKScriptMessageHandler>
@property(nonatomic, strong) WKWebView *web;
@property(nonatomic, strong) NSURL *documents;
@property(nonatomic, strong) dispatch_queue_t engineQueue;
@property(nonatomic, strong) dispatch_queue_t fileQueue;
@property(nonatomic, copy) NSString *sessionID;
@property(nonatomic) BOOL foreground;
@property(nonatomic, copy) NSString *pickerSession;
@property(nonatomic, copy) NSString *pickerKind;
@property(nonatomic, strong) NSURL *previewURL;
@property(nonatomic) BOOL previewScoped;
@property(nonatomic) BOOL listening;
@property(nonatomic, strong) dispatch_queue_t speechQueue;
@property(nonatomic, copy) NSString *recordID;
@property(nonatomic) BOOL importing;
+ (instancetype)shared;
- (void)foreground:(BOOL)enabled;
- (void)deliver:(NSDictionary *)event;
- (void)toast:(NSString *)message;
- (void)acceptJSON:(NSString *)json;
- (void)openNotification:(UNNotificationResponse *)response;
@end

@interface SynkoController (Attachments) <UIDocumentPickerDelegate, PHPickerViewControllerDelegate,
    UIImagePickerControllerDelegate, UINavigationControllerDelegate, QLPreviewControllerDataSource,
    QLPreviewControllerDelegate>
- (void)handleAttachment:(NSDictionary *)command;
@end

@interface SynkoController (Audio)
- (void)beginRecording:(NSString *)identifier session:(NSString *)sid;
- (void)stopRecording;
- (void)cancelRecording;
@end

BOOL SNOpen(SNEmitter emit, NSURL *documents);
NSString *SNLocalNetworks(void);
NSURL *SNLocation(NSString *identifier);
static inline char *SNString(NSString *str) {
    return (char *)(str.UTF8String ?: "");
}
