#import "Synko.h"

@interface SynkoApp : UIResponder <UIApplicationDelegate>
@end
@implementation SynkoApp
@end

@interface SynkoScene : UIResponder <UIWindowSceneDelegate>
@property(nonatomic, strong) UIWindow *window;
@property(nonatomic, strong) UIView *privacy;
@end

@implementation SynkoScene
- (void)scene:(UIScene *)scene willConnectToSession:(UISceneSession *)session options:(UISceneConnectionOptions *)options {
    self.window = [[UIWindow alloc] initWithWindowScene:(UIWindowScene *)scene];
    self.window.rootViewController = SynkoController.shared;
    [self.window makeKeyAndVisible];
}
- (void)sceneWillEnterForeground:(UIScene *)scene {
    [self.privacy removeFromSuperview];
    self.privacy = nil;
    [SynkoController.shared foreground:YES];
}
- (void)sceneDidEnterBackground:(UIScene *)scene {
    if (!self.privacy) {
        UIView *cover = [[UIView alloc] initWithFrame:self.window.bounds];
        cover.backgroundColor = SynkoController.shared.view.backgroundColor;
        cover.autoresizingMask = UIViewAutoresizingFlexibleWidth | UIViewAutoresizingFlexibleHeight;
        [self.window addSubview:cover];
        self.privacy = cover;
    }
    [SynkoController.shared foreground:NO];
}
- (void)sceneDidDisconnect:(UIScene *)scene {
    [SynkoController.shared foreground:NO];
    self.window.rootViewController = nil;
    self.window = nil;
    self.privacy = nil;
}
@end

int main(int argc, char *argv[]) {
    @autoreleasepool {
        return UIApplicationMain(argc, argv, nil, NSStringFromClass(SynkoApp.class));
    }
}
