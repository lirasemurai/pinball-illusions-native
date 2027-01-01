#import <UIKit/UIKit.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <AVFoundation/AVFoundation.h>
#import "engine.h"

static int64_t nowNS(void) { return (int64_t)(CACurrentMediaTime()*1e9); }
static char *path(NSString *s) { return (char *)s.fileSystemRepresentation; }
static NSString *child(NSString *s, NSString *p) { return [s stringByAppendingPathComponent:p]; }

static NSString *installFiles(NSURL *url, NSString *root) {
    char out[8192]={0};
#if ILLUSIONS
    if (pf_import(path(url.path),path(root),out,sizeof(out))!=PF_OK)
        return out[0] ? [NSString stringWithUTF8String:out] : @"Choose an installed DOS game folder or GOG installer.";
#else
    NSFileManager *fm=NSFileManager.defaultManager;
    NSString *tmp=child(NSTemporaryDirectory(),NSUUID.UUID.UUIDString);
    NSError *err=nil;
    if (![fm createDirectoryAtPath:tmp withIntermediateDirectories:YES attributes:nil error:&err])
        return err.localizedDescription;
    @try {
        NSString *src=url.path;
        if (pf_find_original(path(src),path(tmp),out,sizeof(out))==PF_OK) src=[NSString stringWithUTF8String:out];
        NSArray *files=[fm contentsOfDirectoryAtPath:src error:&err];
        if (!files) return out[0] ? [NSString stringWithUTF8String:out] : err.localizedDescription;
        NSString *data=child(root,@"Data");
        if (![fm createDirectoryAtPath:data withIntermediateDirectories:YES attributes:nil error:&err])
            return err.localizedDescription;
        NSArray *allowed=@[@"INTRO.PRG",@"INTRO.MOD",@"MOD2.MOD",@"TABLE1.PRG",@"TABLE1.MOD",
            @"TABLE2.PRG",@"TABLE2.MOD",@"TABLE3.PRG",@"TABLE3.MOD",@"TABLE4.PRG",@"TABLE4.MOD",@"PINBALL.CFG"];
        for (NSString *name in files) {
            NSString *key=name.uppercaseString;
            if (![allowed containsObject:key]) continue;
            NSString *input=child(src,name);
            if (![[fm attributesOfItemAtPath:input error:nil].fileType isEqual:NSFileTypeRegular]) continue;
            if (![fm copyItemAtPath:input toPath:child(data,key) error:&err]) return err.localizedDescription;
        }
        if (![fm fileExistsAtPath:child(data,@"TABLE1.PRG")]) return @"Choose the folder containing INTRO.PRG and TABLE1.PRG.";
    } @finally { [fm removeItemAtPath:tmp error:nil]; }
#endif
    return nil;
}

@interface Player : UIViewController <UIDocumentPickerDelegate> {
    uint64_t game;
    UIImageView *screen;
    UIStackView *keys, *actions;
    UILabel *message;
    UIButton *open;
    CADisplayLink *clock;
    NSString *base;
    AVAudioEngine *audio;
    AVAudioPlayerNode *speaker;
    AVAudioFormat *format;
    BOOL suspended;
    int presentation;
}
@property(atomic) int pending;
@end

@implementation Player
- (void)enqueue:(const uint8_t *)pcm size:(uint32_t)size {
    if (!size || !speaker.isPlaying || self.pending>=8) return;
    AVAudioPCMBuffer *b=[[AVAudioPCMBuffer alloc] initWithPCMFormat:format frameCapacity:size/4];
    b.frameLength=size/4;
    const int16_t *samples=(const int16_t *)pcm;
    for (int c=0;c<2;c++) {
        float *dst=b.floatChannelData[c];
        for (uint32_t i=0;i<b.frameLength;i++) dst[i]=samples[2*i+c]/32768.f;
    }
    self.pending++;
    [speaker scheduleBuffer:b completionHandler:^{
        dispatch_async(dispatch_get_main_queue(), ^{ self.pending--; });
    }];
}
static void sound(void *ctx,const uint8_t *bytes,uint32_t size) {
    [(__bridge Player *)ctx enqueue:bytes size:size];
}
- (void)startSound {
    [AVAudioSession.sharedInstance setCategory:AVAudioSessionCategoryAmbient error:nil];
    [AVAudioSession.sharedInstance setActive:YES error:nil];
    if (!audio) {
        audio=[AVAudioEngine new]; speaker=[AVAudioPlayerNode new];
        format=[[AVAudioFormat alloc] initStandardFormatWithSampleRate:48000 channels:2];
        [audio attachNode:speaker];
        [audio connect:speaker to:audio.mainMixerNode format:format];
    }
    if ([audio startAndReturnError:nil]) [speaker play];
}
- (UIButton *)button:(NSString *)title tag:(NSInteger)t {
    UIButton *b=[UIButton buttonWithType:UIButtonTypeCustom];
    b.tag=t;
    [b setTitle:title forState:UIControlStateNormal];
    b.titleLabel.font=[UIFont boldSystemFontOfSize:15];
    b.titleLabel.adjustsFontSizeToFitWidth=YES;
    b.layer.cornerRadius=9;
    b.backgroundColor=t<0 ? [UIColor colorWithRed:.05 green:.34 blue:.39 alpha:1] : [UIColor colorWithWhite:.18 alpha:1];
    [b addTarget:self action:@selector(down:) forControlEvents:UIControlEventTouchDown|UIControlEventTouchDragEnter];
    [b addTarget:self action:@selector(up:) forControlEvents:UIControlEventTouchUpInside|UIControlEventTouchUpOutside|UIControlEventTouchCancel|UIControlEventTouchDragExit];
    return b;
}
- (void)down:(UIButton *)b {
    if (b.tag==999) { [self choose]; return; }
    if (!game || suspended) return;
    if (b.tag<0) pf_engine_set_action(game,-1-b.tag,1);
    else pf_engine_key(game,b.tag);
}
- (void)up:(UIButton *)b {
    if (game && b.tag<0) pf_engine_set_action(game,-1-b.tag,0);
}
- (UIStackView *)row:(NSArray *)titles codes:(NSArray *)codes {
    UIStackView *v=[UIStackView new]; v.spacing=4; v.distribution=UIStackViewDistributionFillEqually;
    for (NSUInteger i=0;i<titles.count;i++) [v addArrangedSubview:[self button:titles[i] tag:[codes[i] integerValue]]];
    [self.view addSubview:v]; return v;
}
- (void)viewDidLoad {
    [super viewDidLoad];
    self.view.backgroundColor=UIColor.blackColor;
    screen=[UIImageView new]; screen.contentMode=UIViewContentModeScaleAspectFit;
    screen.layer.magnificationFilter=kCAFilterNearest;
    [self.view addSubview:screen];
    keys=[self row:@[@"Esc",@"1",@"2",@"3",@"4",@"Enter",@"Pause",@"View"] codes:@[@1,@59,@60,@61,@62,@28,@25,@47]];
    actions=[self row:@[@"Left",@"Nudge",@"Launch",@"Right"] codes:@[@(-1),@(-4),@(-3),@(-2)]];
    message=[UILabel new]; message.numberOfLines=0; message.textAlignment=NSTextAlignmentCenter;
    message.textColor=UIColor.whiteColor; message.font=[UIFont systemFontOfSize:17];
    [self.view addSubview:message];
    open=[self button:@"Import game folder or installer" tag:999]; [self.view addSubview:open];
    base=[NSFileManager.defaultManager URLForDirectory:NSApplicationSupportDirectory inDomain:NSUserDomainMask appropriateForURL:nil create:YES error:nil].path;
    NSNotificationCenter *nc=NSNotificationCenter.defaultCenter;
    [nc addObserver:self selector:@selector(sleepGame) name:UIApplicationWillResignActiveNotification object:nil];
    [nc addObserver:self selector:@selector(wakeGame) name:UIApplicationDidBecomeActiveNotification object:nil];
    NSString *saved=[NSUserDefaults.standardUserDefaults stringForKey:@"install"];
    if (saved) [self run:saved]; else [self show:nil];
}
- (void)viewDidLayoutSubviews {
    [super viewDidLayoutSubviews];
    CGRect r=self.view.safeAreaLayoutGuide.layoutFrame;
    CGFloat x=r.origin.x+5,w=r.size.width-10,y=r.origin.y,h=r.size.height;
    CGFloat a=h>500?72:46;
    keys.frame=CGRectMake(x,y+3,w,38);
    actions.frame=CGRectMake(x,y+h-a-4,w,a);
    screen.frame=CGRectMake(x,y+45,w,MAX(1,h-54-a));
    message.frame=CGRectMake(x+12,y+10,w-24,h*.6);
    open.frame=CGRectMake(x+w*.1,y+h*.68,w*.8,54);
}
- (BOOL)prefersStatusBarHidden { return YES; }
- (BOOL)prefersHomeIndicatorAutoHidden { return YES; }
- (void)show:(NSString *)reason {
    [clock invalidate]; clock=nil; [speaker stop]; [audio stop];
    if (game) pf_engine_destroy(game);
    game=0; screen.image=nil; keys.hidden=actions.hidden=YES;
    open.hidden=message.hidden=NO; open.enabled=YES;
    message.text=reason ?: [NSString stringWithFormat:@"%@\n\nChoose your own DOS game files in Files.\nUse 1–4 to select a table, then 1 for one player. Hold Launch and release to shoot.",[NSBundle.mainBundle objectForInfoDictionaryKey:@"CFBundleDisplayName"]];
}
- (void)choose {
    UIDocumentPickerViewController *p=[[UIDocumentPickerViewController alloc] initForOpeningContentTypes:@[UTTypeFolder,UTTypeData] asCopy:NO];
    p.delegate=self; [self presentViewController:p animated:YES completion:nil];
}
- (void)documentPicker:(UIDocumentPickerViewController *)p didPickDocumentsAtURLs:(NSArray<NSURL *> *)urls {
    NSURL *url=urls.firstObject; if (!url) return;
    open.enabled=NO; message.text=@"Importing game files…";
    NSString *name=NSUUID.UUID.UUIDString, *root=child(base,name);
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED,0), ^{
        BOOL scoped=[url startAccessingSecurityScopedResource];
        NSError *err=nil;
        [NSFileManager.defaultManager createDirectoryAtPath:root withIntermediateDirectories:YES attributes:nil error:&err];
        NSString *problem=err.localizedDescription ?: installFiles(url,root);
        if (scoped) [url stopAccessingSecurityScopedResource];
        dispatch_async(dispatch_get_main_queue(), ^{
            if (problem) [self show:problem]; else [self run:name];
            if (!self->game) [NSFileManager.defaultManager removeItemAtPath:root error:nil];
        });
    });
}
- (void)run:(NSString *)name {
    char reason[4096]={0};
    NSString *data=child(child(base,name),@"Data"), *state=child(base,@"State");
    [NSFileManager.defaultManager createDirectoryAtPath:state withIntermediateDirectories:YES attributes:nil error:nil];
    game=pf_engine_create(path(data),path(state),nowNS(),reason,sizeof(reason));
    if (!game) { [self show:reason[0]?[NSString stringWithUTF8String:reason]:@"Unable to load game files."]; return; }
    NSUserDefaults *defaults=NSUserDefaults.standardUserDefaults;
    NSString *old=[defaults stringForKey:@"install"];
    [defaults setObject:name forKey:@"install"];
    if (old && ![old isEqual:name] && [[NSUUID alloc] initWithUUIDString:old])
        [NSFileManager.defaultManager removeItemAtPath:child(base,old) error:nil];
    open.hidden=message.hidden=YES; keys.hidden=actions.hidden=NO;
    presentation=-1; suspended=NO;
    [self startSound];
    clock=[CADisplayLink displayLinkWithTarget:self selector:@selector(frame:)];
    clock.preferredFramesPerSecond=60;
    [clock addToRunLoop:NSRunLoop.mainRunLoop forMode:NSRunLoopCommonModes];
}
- (void)sleepGame {
    if (!game || suspended) return;
    suspended=clock.paused=YES;
    pf_engine_release(game); pf_engine_suspend(game); [speaker stop]; [audio pause];
}
- (void)wakeGame {
    if (!game || !suspended) return;
    pf_engine_resume(game,nowNS()); [self startSound]; suspended=clock.paused=NO;
}
- (void)frame:(CADisplayLink *)link {
    int full=self.view.bounds.size.height>self.view.bounds.size.width;
    if (presentation!=full) { pf_engine_set_presentation(game,full); presentation=full; }
    int rc=pf_engine_advance(game,nowNS(),sound,(__bridge void *)self);
    uint64_t tick=0; uint32_t mode=0,table=0,flags=0;
    pf_engine_state(game,&tick,&mode,&table,&flags);
    if (flags&2) { [self show:nil]; return; }
    if (rc!=PF_OK) { [self show:@"Engine stopped. Check your game files."]; return; }
    uint8_t *pixels=NULL; int32_t w,h,stride;
    if (pf_engine_frame(game,&pixels,&w,&h,&stride)!=PF_OK || !pixels || w<=0 || h<=0 || stride<4*w) return;
    CFDataRef data=CFDataCreate(NULL,pixels,(CFIndex)stride*h);
    CGDataProviderRef provider=CGDataProviderCreateWithCFData(data);
    CGColorSpaceRef rgb=CGColorSpaceCreateDeviceRGB();
    CGImageRef image=CGImageCreate(w,h,8,32,stride,rgb,kCGImageAlphaNoneSkipLast|kCGBitmapByteOrder32Big,provider,NULL,false,kCGRenderingIntentDefault);
    if (image) { screen.image=[UIImage imageWithCGImage:image]; CGImageRelease(image); }
    CGColorSpaceRelease(rgb); CGDataProviderRelease(provider); CFRelease(data);
}
@end

@interface App : UIResponder <UIApplicationDelegate>
@property(strong,nonatomic) UIWindow *window;
@end
@implementation App
- (BOOL)application:(UIApplication *)application didFinishLaunchingWithOptions:(NSDictionary *)options {
    self.window=[[UIWindow alloc] initWithFrame:UIScreen.mainScreen.bounds];
    self.window.rootViewController=[Player new]; [self.window makeKeyAndVisible]; return YES;
}
@end
int main(int argc,char **argv) {
    @autoreleasepool { return UIApplicationMain(argc,argv,nil,NSStringFromClass(App.class)); }
}
