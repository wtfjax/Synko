#import "Synko.h"

@interface SynkoController ()
@property(nonatomic, strong) NSURL *pageURL;
@property(nonatomic, strong) NSMutableSet<NSString *> *transfers;
@property(nonatomic, strong) nw_path_monitor_t monitor;
@property(nonatomic) BOOL opened;
@property(nonatomic) BOOL ready;
@property(nonatomic) BOOL night;
@property(nonatomic) BOOL alertsKnown;
@property(nonatomic) BOOL alertsEnabled;
@property(nonatomic) BOOL previewsEnabled;
@property(nonatomic) BOOL checkingAlerts;
@property(nonatomic) BOOL alertsBlocked;
@property(nonatomic) BOOL stateReady;
@property(nonatomic, copy) NSString *arrivalContact;
@end

static void SNReceive(const char *raw) {
    @autoreleasepool {
        NSString *json = [NSString stringWithUTF8String:raw];
        if (json) dispatch_async(dispatch_get_main_queue(), ^{ [SynkoController.shared acceptJSON:json]; });
    }
}

@implementation SynkoController
+ (instancetype)shared {
    static SynkoController *owner;
    static dispatch_once_t once;
    dispatch_once(&once, ^{ owner = [SynkoController new]; });
    return owner;
}
- (void)viewDidLoad {
    [super viewDidLoad];
    self.engineQueue = dispatch_queue_create("local.synko.control", DISPATCH_QUEUE_SERIAL);
    self.fileQueue = dispatch_queue_create("local.synko.import", DISPATCH_QUEUE_SERIAL);
    self.speechQueue = dispatch_queue_create("local.synko.dictation", DISPATCH_QUEUE_SERIAL);
    self.transfers = [NSMutableSet set];
    self.documents = [NSFileManager.defaultManager URLsForDirectory:NSDocumentDirectory inDomains:NSUserDomainMask].firstObject;
    self.pageURL = [NSBundle.mainBundle URLForResource:@"Synko" withExtension:@"html"];
    [self theme:NO];
    UIActivityIndicatorView *loading = [[UIActivityIndicatorView alloc] initWithActivityIndicatorStyle:UIActivityIndicatorViewStyleMedium];
    loading.center = self.view.center;
    loading.autoresizingMask = UIViewAutoresizingFlexibleLeftMargin | UIViewAutoresizingFlexibleRightMargin |
        UIViewAutoresizingFlexibleTopMargin | UIViewAutoresizingFlexibleBottomMargin;
    [self.view addSubview:loading];
    [loading startAnimating];
    [self openCore:loading];
}
- (void)openCore:(UIActivityIndicatorView *)loading {
    dispatch_async(self.engineQueue, ^{
        BOOL success = SNOpen(SNReceive, self.documents);
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!success) {
                UIAlertController *alert = [UIAlertController alertControllerWithTitle:@"Conversa protegida"
                    message:@"Não consegui abrir os dados do Synko. Desbloqueie o iPhone e confira o espaço livre. A conversa foi preservada."
                    preferredStyle:UIAlertControllerStyleAlert];
                [alert addAction:[UIAlertAction actionWithTitle:@"Tentar novamente" style:UIAlertActionStyleDefault
                    handler:^(UIAlertAction *action){ [self openCore:loading]; }]];
                [self presentViewController:alert animated:YES completion:nil];
                return;
            }
            self.opened = YES;
            [loading removeFromSuperview];
            [self prepareWeb];
            self.monitor = nw_path_monitor_create();
            nw_path_monitor_set_queue(self.monitor, dispatch_get_main_queue());
            nw_path_monitor_set_update_handler(self.monitor, ^(nw_path_t path) {
                if (self.foreground) [self refreshNetwork];
            });
            nw_path_monitor_start(self.monitor);
            [self refreshNetwork];
        });
    });
}
- (void)refreshNetwork {
    BOOL awake = self.foreground;
    if (!self.opened) return;
    dispatch_async(self.engineQueue, ^{
        @autoreleasepool {
            NSString *addresses = awake ? SNLocalNetworks() : @"";
            SynkoNetwork(awake, SNString(addresses));
        }
    });
}
- (void)foreground:(BOOL)enabled {
    self.foreground = enabled;
    if (!enabled) {
        [self cancelRecording];
        [self deliver:@{@"k":@"suspend"}];
        UIApplication.sharedApplication.idleTimerDisabled = NO;
    }
    [self refreshNetwork];
    if (enabled) {
        [self checkAlerts];
        [self showArrivalContact];
    }
}
- (void)showArrivalContact {
    if (!self.ready || !self.foreground || !self.stateReady || !self.arrivalContact.length) return;
    NSString *contact = self.arrivalContact;
    self.arrivalContact = nil;
    [self deliver:@{@"k":@"notification-open", @"contact":contact}];
}
- (void)openNotification:(UNNotificationResponse *)response {
    if (![response.actionIdentifier isEqualToString:UNNotificationDefaultActionIdentifier]) return;
    NSString *identifier = response.notification.request.identifier;
    // Only the local contact ID can be passed to the interface, never a path or URL.
    if (identifier.length != 32) return;
    self.arrivalContact = identifier;
    [self showArrivalContact];
}
- (void)alertStatus:(BOOL)blocked {
    self.checkingAlerts = NO;
    self.alertsBlocked = blocked;
    if (self.ready) [self deliver:@{@"k":@"notification-status", @"blocked":@(blocked)}];
}
- (void)checkAlerts {
    if (!self.ready || !self.foreground || !self.alertsEnabled || self.checkingAlerts) return;
    self.checkingAlerts = YES;
    UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
    [center getNotificationSettingsWithCompletionHandler:^(UNNotificationSettings *settings) {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!self.foreground || !self.alertsEnabled) { self.checkingAlerts = NO; return; }
            if (settings.authorizationStatus != UNAuthorizationStatusNotDetermined) {
                [self alertStatus:settings.authorizationStatus == UNAuthorizationStatusDenied];
                return;
            }
            [center requestAuthorizationWithOptions:UNAuthorizationOptionAlert | UNAuthorizationOptionSound
                completionHandler:^(BOOL granted, NSError *error) {
                    dispatch_async(dispatch_get_main_queue(), ^{ [self alertStatus:!granted || error != nil]; });
                }];
        });
    }];
}
- (void)applyAlertPreferences:(NSDictionary *)event {
    BOOL enabled = [event[@"alerts"] boolValue], previews = [event[@"previews"] boolValue];
    if (!enabled || (self.previewsEnabled && !previews)) {
        UNUserNotificationCenter *center = UNUserNotificationCenter.currentNotificationCenter;
        [center removeAllPendingNotificationRequests];
        [center removeAllDeliveredNotifications];
    }
    BOOL changed = !self.alertsKnown || self.alertsEnabled != enabled;
    self.alertsKnown = YES;
    self.alertsEnabled = enabled;
    self.previewsEnabled = previews;
    if (changed) [self checkAlerts];
}
- (void)notifyArrival:(NSDictionary *)event {
    if (self.alertsKnown && !self.alertsEnabled) return;
    BOOL test = [event[@"test"] boolValue];
    if (self.alertsBlocked) {
        if (test) [self toast:@"Permita os avisos nos ajustes do iPhone."];
        return;
    }
    NSString *key = test ? @"synko-test" : event[@"contact"];
    if (!test && key.length != 32) return;
    UNMutableNotificationContent *content = [UNMutableNotificationContent new];
    content.title = event[@"title"];
    content.body = event[@"body"];
    content.sound = UNNotificationSound.defaultSound;
    content.threadIdentifier = key;
    UNNotificationRequest *request = [UNNotificationRequest requestWithIdentifier:key content:content trigger:nil];
    [UNUserNotificationCenter.currentNotificationCenter addNotificationRequest:request
        withCompletionHandler:^(NSError *error) {
            if (error) {
                dispatch_async(dispatch_get_main_queue(), ^{
                    [self checkAlerts];
                    if (test) [self toast:@"Confira as notificações do Synko nos ajustes do iPhone."];
                });
            }
        }];
}
- (void)theme:(BOOL)night {
    self.night = night;
    self.overrideUserInterfaceStyle = night ? UIUserInterfaceStyleDark : UIUserInterfaceStyleLight;
    self.view.backgroundColor = night ? UIColor.blackColor : [UIColor colorWithWhite:0.975 alpha:1.0];
    [self setNeedsStatusBarAppearanceUpdate];
}
- (UIStatusBarStyle)preferredStatusBarStyle {
    return self.night ? UIStatusBarStyleLightContent : UIStatusBarStyleDarkContent;
}
- (void)prepareWeb {
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    config.allowsInlineMediaPlayback = YES;
    config.mediaTypesRequiringUserActionForPlayback = WKAudiovisualMediaTypeNone;
    [config.userContentController addScriptMessageHandler:self name:@"synko"];
    WKWebView *web = [[WKWebView alloc] initWithFrame:CGRectZero configuration:config];
    self.web = web;
    web.translatesAutoresizingMaskIntoConstraints = NO;
    web.navigationDelegate = self;
    web.opaque = NO;
    web.backgroundColor = UIColor.clearColor;
    web.scrollView.bounces = NO;
    web.scrollView.contentInsetAdjustmentBehavior = UIScrollViewContentInsetAdjustmentNever;
    web.allowsLinkPreview = NO;
    [self.view addSubview:web];
    UILayoutGuide *safe = self.view.safeAreaLayoutGuide;
    [NSLayoutConstraint activateConstraints:@[
        [web.topAnchor constraintEqualToAnchor:safe.topAnchor],
        [web.leadingAnchor constraintEqualToAnchor:safe.leadingAnchor],
        [web.trailingAnchor constraintEqualToAnchor:safe.trailingAnchor],
        [web.bottomAnchor constraintEqualToAnchor:self.view.keyboardLayoutGuide.topAnchor]
    ]];
    [self loadPage];
}
- (void)loadPage {
    [self cancelRecording];
    self.stateReady = NO;
    self.alertsKnown = NO;
    self.ready = NO;
    if (!self.pageURL) { [self displayFailure]; return; }
    [self.web loadFileURL:self.pageURL allowingReadAccessToURL:self.pageURL];
}
- (void)displayFailure {
    UIAlertController *alert = [UIAlertController alertControllerWithTitle:@"Não foi possível abrir o Synko"
        message:@"Não foi possível carregar a interface local. Tente novamente ou confira a instalação."
        preferredStyle:UIAlertControllerStyleAlert];
    [alert addAction:[UIAlertAction actionWithTitle:@"Recarregar" style:UIAlertActionStyleDefault
        handler:^(UIAlertAction *action){ [self loadPage]; }]];
    [self presentViewController:alert animated:YES completion:nil];
}
- (BOOL)ownPage:(NSURL *)url {
    return url.isFileURL && [url.URLByResolvingSymlinksInPath.path isEqualToString:self.pageURL.URLByResolvingSymlinksInPath.path];
}
- (void)webView:(WKWebView *)web decidePolicyForNavigationAction:(WKNavigationAction *)action
        decisionHandler:(void (^)(WKNavigationActionPolicy))handler {
    BOOL allow = web == self.web && action.targetFrame.isMainFrame && [self ownPage:action.request.URL];
    handler(allow ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}
- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    [self cancelRecording];
    [self loadPage];
}
- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    if (!self.ready && [self ownPage:webView.URL]) {
        self.ready = YES;
        dispatch_async(self.engineQueue, ^{ SynkoPost("{\"k\":\"sync\"}"); });
    }
}
- (void)webView:(WKWebView *)web didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    if (error.code != NSURLErrorCancelled) [self displayFailure];
}
- (void)webView:(WKWebView *)web didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    if (error.code != NSURLErrorCancelled) [self displayFailure];
}
- (void)userContentController:(WKUserContentController *)controller didReceiveScriptMessage:(WKScriptMessage *)message {
    if (!self.opened || message.webView != self.web || !message.frameInfo.isMainFrame ||
        ![self ownPage:message.frameInfo.request.URL ?: self.web.URL] || ![message.body isKindOfClass:NSString.class]) return;
    NSString *json = message.body;
    if (json.length > 2801000) return;
    id data = [NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:NULL];
    if (![data isKindOfClass:NSDictionary.class] || ![data[@"k"] isKindOfClass:NSString.class]) return;
    NSString *key = data[@"k"];
    for (NSString *field in @[@"sid",@"type",@"id",@"value",@"key",@"text",@"url"]) {
        if (data[field] && ![data[field] isKindOfClass:NSString.class]) return;
    }
    if ([key isEqualToString:@"sync"]) self.ready = YES;
    if (!self.ready) return;
    if ([key isEqualToString:@"copy"]) {
        NSString *text = data[@"text"], *item = data[@"id"];
        if (!self.foreground || item.length != 32 || !text.length || text.length > 5000) return;
        UIPasteboard.generalPasteboard.string = text;
        [self deliver:@{@"k":@"copied", @"id":item}];
        return;
    }
    if ([key isEqualToString:@"open-link"]) {
        NSString *raw = data[@"url"];
        if (!self.foreground || !raw.length || raw.length > 8192 || [raw containsString:@"\\"] ||
            !([raw hasPrefix:@"https://"] || [raw hasPrefix:@"http://"])) return;
        NSURL *url = [NSURL URLWithString:raw];
        if (!url.host.length || url.user || url.password) return;
        [UIApplication.sharedApplication openURL:url options:[NSDictionary dictionary] completionHandler:^(BOOL opened) {
            if (!opened) [self toast:@"Não consegui abrir o link."];
        }];
        return;
    }
    if ([key isEqualToString:@"pref"] && [data[@"key"] isEqualToString:@"color"]) {
        [self theme:[data[@"value"] isEqualToString:@"night"]];
    }
    if ([key isEqualToString:@"capture"] && ![data[@"type"] isEqualToString:@"photo"]) return;
    if ([key isEqualToString:@"dictate"]) {
        NSString *identifier = data[@"id"], *action = data[@"type"];
        if (!identifier.length || identifier.length > 48) return;
        if ([action isEqualToString:@"cancel"] && [self.recordID isEqualToString:identifier]) {
            [self cancelRecording]; return;
        }
        if (!self.foreground || !self.sessionID.length || ![data[@"sid"] isEqualToString:self.sessionID]) return;
        if ([action isEqualToString:@"start"] && !self.presentedViewController)
            [self beginRecording:identifier session:self.sessionID];
        else if ([action isEqualToString:@"stop"] && [self.recordID isEqualToString:identifier])
            [self stopRecording];
        return;
    }
    if ([@[@"pick",@"camera"] containsObject:key] &&
        (!self.foreground || !self.sessionID.length || ![data[@"sid"] isEqualToString:self.sessionID])) return;
    if ([key isEqualToString:@"local-settings"] || [key isEqualToString:@"notification-settings"]) {
        NSString *url = [key isEqualToString:@"notification-settings"] ?
            UIApplicationOpenNotificationSettingsURLString : UIApplicationOpenSettingsURLString;
        if (self.foreground) [UIApplication.sharedApplication openURL:[NSURL URLWithString:url]
            options:[NSDictionary dictionary] completionHandler:nil];
        return;
    }
    if ([@[@"pick",@"camera",@"view",@"image",@"browse",@"share"] containsObject:key]) {
        [self handleAttachment:data];
        return;
    }
    if ([@[@"wake",@"connect"] containsObject:key]) [self refreshNetwork];
    dispatch_async(self.engineQueue, ^{ SynkoPost(SNString(json)); });
}

- (void)trackItem:(NSDictionary *)item {
    NSString *identifier = item[@"id"];
    if (!identifier || ![item[@"kind"] isEqualToString:@"file"]) return;
    if ([@[@"queued",@"running"] containsObject:item[@"s"]]) [self.transfers addObject:identifier];
    else [self.transfers removeObject:identifier];
}
- (void)acceptJSON:(NSString *)json {
    NSDictionary *event = [NSJSONSerialization JSONObjectWithData:[json dataUsingEncoding:NSUTF8StringEncoding] options:0 error:NULL];
    NSString *kind = event[@"k"];
    if ([kind isEqualToString:@"arrival"]) { [self notifyArrival:event]; return; }
    if (!self.ready) return;
    if ([kind isEqualToString:@"prefs"]) {
        [self theme:[event[@"color"] isEqualToString:@"night"]];
        [self applyAlertPreferences:event];
    }
    if ([kind isEqualToString:@"state"]) {
        if (self.sessionID.length && ![self.sessionID isEqualToString:event[@"sid"]]) {
            [self cancelRecording];
            [self.transfers removeAllObjects];
        }
        self.sessionID = event[@"sid"];
    }
    if ([kind isEqualToString:@"sync"]) {
        [self.transfers removeAllObjects];
        for (NSDictionary *item in event[@"items"]) [self trackItem:item];
    }
    if ([kind isEqualToString:@"item"]) [self trackItem:event[@"item"]];
    UIApplication.sharedApplication.idleTimerDisabled = self.foreground && self.transfers.count > 0;
    // No JS code contains a message or filename. The bridge passes arguments as data.
    [self.web callAsyncJavaScript:@"window.synkoReceive(JSON.parse(payload))" arguments:@{@"payload":json}
        inFrame:nil inContentWorld:WKContentWorld.pageWorld completionHandler:nil];
    if ([kind isEqualToString:@"state"]) {
        self.stateReady = YES;
        [self showArrivalContact];
    }
}
- (void)deliver:(NSDictionary *)event {
    NSData *data = [NSJSONSerialization dataWithJSONObject:event options:0 error:NULL];
    NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    if (!json) return;
    if (NSThread.isMainThread) [self acceptJSON:json];
    else dispatch_async(dispatch_get_main_queue(), ^{ [self acceptJSON:json]; });
}
- (void)toast:(NSString *)message { [self deliver:@{@"k":@"toast",@"text":message}]; }
@end
