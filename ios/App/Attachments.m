#import "Synko.h"
#include <math.h>

// Nothing in this file accepts a path from the page. Source URLs originate in
// a system picker. For already transferred items Go resolves an opaque ID.
static BOOL putFile(NSString *session, NSURL *url, NSString *name, BOOL folder) {
    if (!url.isFileURL || !session.length) return NO;
    return SynkoImport(SNString(session), SNString(url.path), SNString(name), folder) == 1;
}

static NSString *fileName(NSItemProvider *provider, UTType *type, NSURL *url) {
    NSString *ext = url.pathExtension.length ? url.pathExtension : type.preferredFilenameExtension;
    NSString *name = provider.suggestedName.lastPathComponent;
    if (!name.length) name = [type conformsToType:UTTypeMovie] ? @"Vídeo" : @"Foto";
    if (ext.length && ![name.pathExtension.lowercaseString isEqualToString:ext.lowercaseString]) {
        name = [name stringByAppendingPathExtension:ext];
    }
    return name ?: url.lastPathComponent;
}

static NSData *thumbnail(NSURL *url, BOOL large) {
    if (!url) return nil;
    CGImageSourceRef source = CGImageSourceCreateWithURL((__bridge CFURLRef)url, NULL);
    if (!source) return nil;
    NSDictionary *settings = @{
        (__bridge id)kCGImageSourceCreateThumbnailFromImageAlways:@YES,
        (__bridge id)kCGImageSourceCreateThumbnailWithTransform:@YES,
        (__bridge id)kCGImageSourceThumbnailMaxPixelSize:large ? @1440 : @360,
        (__bridge id)kCGImageSourceShouldCacheImmediately:@YES
    };
    CGImageRef cg = CGImageSourceCreateThumbnailAtIndex(source, 0, (__bridge CFDictionaryRef)settings);
    CFRelease(source);
    if (!cg) return nil;
    NSData *data = UIImageJPEGRepresentation([UIImage imageWithCGImage:cg], large ? 0.83 : 0.74);
    CGImageRelease(cg);
    return data.length <= 2*1024*1024 ? data : nil;
}

static NSData *cameraJPEG(UIImage *image) {
    CGSize original = image.size;
    if (original.width < 1 || original.height < 1) return nil;
    // Render only the oriented pixels. A camera message carries no EXIF location.
    CGFloat factor = fmin(1.0, 1920.0/fmax(original.width,original.height));
    CGSize size = CGSizeMake(round(original.width * factor), round(original.height * factor));
    UIGraphicsImageRendererFormat *format = [UIGraphicsImageRendererFormat defaultFormat];
    format.scale = 1;
    format.opaque = YES;
    UIGraphicsImageRenderer *renderer = [[UIGraphicsImageRenderer alloc] initWithSize:size format:format];
    void (^render)(UIGraphicsImageRendererContext *) = ^(UIGraphicsImageRendererContext *ctx){
        [image drawInRect:CGRectMake(0, 0, size.width, size.height)];
    };
    NSData *data = [renderer JPEGDataWithCompressionQuality:0.9 actions:render];
    if (data.length > 2*1024*1024) data = [renderer JPEGDataWithCompressionQuality:0.68 actions:render];
    return data.length <= 2*1024*1024 ? data : nil;
}

@implementation SynkoController (Attachments)
- (BOOL)canUseSession:(NSString *)session {
    return self.foreground && session.length && [self.sessionID isEqualToString:session];
}
- (void)choose:(NSString *)type session:(NSString *)sid {
    if (self.importing) { [self toast:@"Aguarde o preparo da seleção anterior."]; return; }
    BOOL browse = [type isEqualToString:@"browse"];
    self.pickerSession = browse ? nil : sid;
    self.pickerKind = type;
    if ([type isEqualToString:@"photos"] || [type isEqualToString:@"video"]) {
        PHPickerConfiguration *config = [PHPickerConfiguration new];
        config.selectionLimit = 40;
        config.filter = [type isEqualToString:@"photos"] ? PHPickerFilter.imagesFilter : PHPickerFilter.videosFilter;
        config.preferredAssetRepresentationMode = PHPickerConfigurationAssetRepresentationModeCurrent;
        PHPickerViewController *picker = [[PHPickerViewController alloc] initWithConfiguration:config];
        picker.delegate = self;
        [self presentViewController:picker animated:YES completion:nil];
        return;
    }
    UTType *ut = UTTypeData;
    if ([type isEqualToString:@"folder"]) ut = UTTypeFolder;
    if ([type isEqualToString:@"audio"]) ut = UTTypeAudio;
    if ([type isEqualToString:@"document"]) ut = UTTypeContent;
    UIDocumentPickerViewController *picker = [[UIDocumentPickerViewController alloc]
        initForOpeningContentTypes:@[ut] asCopy:NO];
    if (browse) picker.directoryURL = self.documents;
    picker.allowsMultipleSelection = !browse && ut != UTTypeFolder;
    picker.delegate = self;
    [self presentViewController:picker animated:YES completion:nil];
}
- (void)importDone:(NSUInteger)failures session:(NSString *)sid {
    self.importing = NO;
    if (![self canUseSession:sid]) {
        [self toast:@"A conexão mudou. Escolha novamente os itens que não foram enviados."];
    } else if (failures) {
        [self toast:@"Não consegui ler parte da seleção. Confira se os arquivos estão no iPhone e se há espaço livre."];
    }
}
- (void)documentPickerWasCancelled:(UIDocumentPickerViewController *)picker {
    self.pickerSession = nil;
    self.pickerKind = nil;
}
- (void)documentPicker:(UIDocumentPickerViewController *)picker didPickDocumentsAtURLs:(NSArray<NSURL *> *)urls {
    NSString *sid = self.pickerSession;
    NSString *kind = self.pickerKind;
    self.pickerSession = nil;
    self.pickerKind = nil;
    if (!urls.count) return;
    if ([kind isEqualToString:@"browse"]) {
        NSURL *url = urls.firstObject;
        BOOL scoped = [url startAccessingSecurityScopedResource];
        void (^inspect)(void) = ^{ [self preview:url scoped:scoped]; };
        if (picker.presentingViewController) [picker dismissViewControllerAnimated:YES completion:inspect];
        else dispatch_async(dispatch_get_main_queue(), inspect);
        return;
    }
    if (![self canUseSession:sid]) { [self importDone:1 session:sid]; return; }
    if (urls.count > 40) { [self toast:@"Escolha até 40 itens de cada vez."]; return; }
    BOOL folder = [kind isEqualToString:@"folder"];
    BOOL apk = [kind isEqualToString:@"apk"];
    if (apk) for (NSURL *url in urls) {
        if (![url.pathExtension.lowercaseString isEqualToString:@"apk"]) {
            [self toast:@"Para enviar outro formato, escolha a opção Arquivo."]; return;
        }
    }
    self.importing = YES;
    [self toast:folder ? @"Preparando a pasta em ZIP…" : @"Preparando o envio…"];
    dispatch_async(self.fileQueue, ^{
        NSUInteger failed = 0;
        for (NSURL *url in urls) {
            @autoreleasepool {
                BOOL scoped = [url startAccessingSecurityScopedResource];
                NSFileCoordinator *coordinator = [[NSFileCoordinator alloc] initWithFilePresenter:nil];
                __block BOOL sent = NO;
                [coordinator coordinateReadingItemAtURL:url options:0 error:NULL byAccessor:^(NSURL *access) {
                    sent = putFile(sid, access, url.lastPathComponent, folder);
                }];
                if (scoped) [url stopAccessingSecurityScopedResource];
                if (!sent) failed++;
            }
        }
        dispatch_async(dispatch_get_main_queue(), ^{ [self importDone:failed session:sid]; });
    });
}
- (void)picker:(PHPickerViewController *)picker didFinishPicking:(NSArray<PHPickerResult *> *)results {
    NSString *sid = self.pickerSession;
    UTType *media = [self.pickerKind isEqualToString:@"video"] ? UTTypeMovie : UTTypeImage;
    self.pickerKind = nil;
    self.pickerSession = nil;
    [picker dismissViewControllerAnimated:YES completion:^{
        if (!results.count) return;
        if (![self canUseSession:sid]) { [self importDone:1 session:sid]; return; }
        if (results.count > 40) { [self toast:@"Escolha até 40 itens de cada vez."]; return; }
        self.importing = YES;
        [self toast:@"Preparando o envio…"];
        [self importMedia:results type:media index:0 failed:0 session:sid];
    }];
}
- (void)importMedia:(NSArray<PHPickerResult *> *)results type:(UTType *)media
              index:(NSUInteger)index failed:(NSUInteger)failed session:(NSString *)sid {
    if (index >= results.count || ![self canUseSession:sid]) {
        [self importDone:failed session:sid]; return;
    }
    NSItemProvider *provider = results[index].itemProvider;
    UTType *format = media;
    for (NSString *identifier in provider.registeredTypeIdentifiers) {
        UTType *type = [UTType typeWithIdentifier:identifier];
        if ([type conformsToType:media]) { format = type; break; }
    }
    // NSItemProvider removes the temporary file when the completion returns.
    // Stage synchronously inside that callback, one attachment at a time.
    [provider loadFileRepresentationForTypeIdentifier:format.identifier completionHandler:^(NSURL *url, NSError *error) {
        BOOL sent = !error && url && putFile(sid, url, fileName(provider, format, url), NO);
        dispatch_async(dispatch_get_main_queue(), ^{
            [self importMedia:results type:media index:index+1 failed:failed+(sent ? 0 : 1) session:sid];
        });
    }];
}
- (void)openCamera:(NSString *)sid {
    if (![UIImagePickerController isSourceTypeAvailable:UIImagePickerControllerSourceTypeCamera]) {
        [self toast:@"Câmera indisponível. Você pode enviar uma imagem de Fotos."]; return;
    }
    [AVCaptureDevice requestAccessForMediaType:AVMediaTypeVideo completionHandler:^(BOOL granted) {
        dispatch_async(dispatch_get_main_queue(), ^{
            if (![self canUseSession:sid] || self.presentedViewController) return;
            if (!granted) { [self toast:@"Permita o uso da câmera nos Ajustes do Synko."]; return; }
            UIImagePickerController *camera = [UIImagePickerController new];
            camera.sourceType = UIImagePickerControllerSourceTypeCamera;
            camera.mediaTypes = @[UTTypeImage.identifier];
            camera.delegate = self;
            self.pickerSession = sid;
            [self presentViewController:camera animated:YES completion:nil];
        });
    }];
}
- (void)imagePickerControllerDidCancel:(UIImagePickerController *)picker {
    self.pickerSession = nil;
    [picker dismissViewControllerAnimated:YES completion:nil];
}
- (void)imagePickerController:(UIImagePickerController *)picker didFinishPickingMediaWithInfo:(NSDictionary *)info {
    UIImage *image = info[UIImagePickerControllerOriginalImage];
    NSString *sid = self.pickerSession;
    self.pickerSession = nil;
    [picker dismissViewControllerAnimated:YES completion:^{
        if (![self canUseSession:sid]) return;
        dispatch_async(self.fileQueue, ^{
            @autoreleasepool {
                NSData *data = cameraJPEG(image);
                if (data.length) [self deliver:@{@"k":@"nativePhoto",@"sid":sid,@"data":[data base64EncodedStringWithOptions:0]}];
                else [self toast:@"Não consegui preparar a foto. Tente pela galeria."];
            }
        });
    }];
}

- (NSInteger)numberOfPreviewItemsInPreviewController:(QLPreviewController *)controller {
    return self.previewURL ? 1 : 0;
}
- (id<QLPreviewItem>)previewController:(QLPreviewController *)controller previewItemAtIndex:(NSInteger)index {
    return (id<QLPreviewItem>)self.previewURL;
}
- (void)endPreview {
    if (self.previewScoped) [self.previewURL stopAccessingSecurityScopedResource];
    self.previewScoped = NO;
    self.previewURL = nil;
}
- (void)previewControllerDidDismiss:(QLPreviewController *)controller { [self endPreview]; }
- (void)preview:(NSURL *)url scoped:(BOOL)scoped {
    [self endPreview];
    self.previewURL = url;
    self.previewScoped = scoped;
    if (!self.foreground || self.presentedViewController || ![QLPreviewController canPreviewItem:(id<QLPreviewItem>)url]) {
        [self endPreview]; [self toast:@"Sem prévia para este arquivo. Use Compartilhar ou o app Arquivos."]; return;
    }
    QLPreviewController *controller = [QLPreviewController new];
    controller.dataSource = self;
    controller.delegate = self;
    [self presentViewController:controller animated:YES completion:nil];
}
- (void)openFile:(NSString *)identifier share:(BOOL)share {
    dispatch_async(self.fileQueue, ^{
        NSURL *url = SNLocation(identifier);
        dispatch_async(dispatch_get_main_queue(), ^{
            if (!self.foreground || self.presentedViewController) return;
            if (!url) { [self toast:@"O arquivo foi removido ou mudou de lugar."]; return; }
            if (!share) { [self preview:url scoped:NO]; return; }
            UIActivityViewController *activity = [[UIActivityViewController alloc] initWithActivityItems:@[url] applicationActivities:nil];
            activity.popoverPresentationController.sourceView = self.view;
            activity.popoverPresentationController.sourceRect = self.view.bounds;
            [self presentViewController:activity animated:YES completion:nil];
        });
    });
}

- (void)handleAttachment:(NSDictionary *)command {
    NSString *key = command[@"k"], *sid = command[@"sid"], *identifier = command[@"id"];
    if ([key isEqualToString:@"image"]) {
        if (identifier.length != 32) return;
        BOOL large = [command[@"large"] isEqual:@YES];
        dispatch_async(self.fileQueue, ^{
            @autoreleasepool {
                NSData *data = thumbnail(SNLocation(identifier), large);
                if (data.length) [self deliver:@{@"k":@"image",@"id":identifier,@"large":@(large),
                    @"data":[data base64EncodedStringWithOptions:0]}];
            }
        });
        return;
    }
    if ([key hasPrefix:@"rec-"]) {
        if (!identifier.length || identifier.length > 16) return;
        if ([key isEqualToString:@"rec-start"]) [self beginRecording:identifier session:sid];
        else if ([self.recordID isEqualToString:identifier]) {
            if ([key isEqualToString:@"rec-stop"]) [self stopRecording];
            else [self cancelRecording];
        }
        return;
    }
    if (!self.foreground || self.presentedViewController) return;
    if ([key isEqualToString:@"camera"]) [self openCamera:sid];
    else if ([key isEqualToString:@"browse"]) [self choose:@"browse" session:nil];
    else if ([key isEqualToString:@"pick"]) {
        NSString *type = command[@"type"];
        if (type && [@[@"photos",@"video",@"audio",@"any",@"folder",@"document",@"apk"] containsObject:type]) {
            [self choose:type session:sid];
        }
    } else if (identifier.length == 32) [self openFile:identifier share:[key isEqualToString:@"share"]];
}
@end
