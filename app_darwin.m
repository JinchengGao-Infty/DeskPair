#import <Cocoa/Cocoa.h>
#import <unistd.h>

// Go callbacks are invoked synchronously from the AppKit thread.
extern void dpStart(char *relay, int legacy);
extern void dpStop(void);
extern void dpAnswer(int allow);
extern void dpTick(void);

@interface DPContent : NSView
@end

@implementation DPContent
- (BOOL)isFlipped { return YES; }
@end

@interface DPController : NSObject <NSApplicationDelegate, NSWindowDelegate>
@property(copy) NSString *initialRelay;
- (void)receive:(NSString *)kind text:(NSString *)text peer:(NSString *)peer;
@end

@implementation DPController {
    NSWindow *_window;
    NSTextField *_status, *_path, *_relay, *_caution, *_peer;
    NSTextView *_invite, *_command, *_history;
    NSButton *_stop, *_apply, *_legacy, *_copy, *_reject, *_allow;
    NSDateFormatter *_clock;
    NSMutableArray<NSString *> *_lines;
    BOOL _active, _stopping, _reconnect, _quitting, _usingUpterm;
}

- (void)setupMenu {
    NSMenu *bar = [[NSMenu alloc] init];
    NSMenu *app = [[NSMenu alloc] initWithTitle:@"DeskPair"];
    [app addItemWithTitle:@"关于 DeskPair" action:@selector(orderFrontStandardAboutPanel:) keyEquivalent:@""];
    [app addItem:[NSMenuItem separatorItem]];
    [app addItemWithTitle:@"关闭窗口" action:@selector(performClose:) keyEquivalent:@"w"];
    [app addItemWithTitle:@"退出 DeskPair" action:@selector(terminate:) keyEquivalent:@"q"];
    [bar addItemWithTitle:@"" action:nil keyEquivalent:@""].submenu = app;
    NSMenu *edit = [[NSMenu alloc] initWithTitle:@"编辑"];
    [edit addItemWithTitle:@"剪切" action:@selector(cut:) keyEquivalent:@"x"];
    [edit addItemWithTitle:@"复制" action:@selector(copy:) keyEquivalent:@"c"];
    [edit addItemWithTitle:@"粘贴" action:@selector(paste:) keyEquivalent:@"v"];
    [edit addItemWithTitle:@"全选" action:@selector(selectAll:) keyEquivalent:@"a"];
    [bar addItemWithTitle:@"" action:nil keyEquivalent:@""].submenu = edit;
    NSApp.mainMenu = bar;
}

- (NSTextField *)label:(NSString *)title frame:(NSRect)frame bold:(BOOL)bold {
    NSTextField *label = [NSTextField labelWithString:title];
    label.frame = frame;
    label.font = [NSFont systemFontOfSize:bold ? 14 : 13 weight:bold ? NSFontWeightSemibold : NSFontWeightRegular];
    label.textColor = bold ? NSColor.labelColor : NSColor.secondaryLabelColor;
    [_window.contentView addSubview:label];
    return label;
}

- (NSButton *)button:(NSString *)title frame:(NSRect)frame action:(SEL)action {
    NSButton *button = [NSButton buttonWithTitle:title target:self action:action];
    button.frame = frame;
    button.keyEquivalent = @"";
    [_window.contentView addSubview:button];
    return button;
}

- (NSTextView *)textView:(NSString *)name frame:(NSRect)frame {
    NSScrollView *scroll = [NSTextView scrollableTextView];
    scroll.frame = frame;
    scroll.borderType = NSBezelBorder;
    scroll.hasVerticalScroller = YES;
    scroll.autohidesScrollers = YES;
    NSTextView *view = (NSTextView *)scroll.documentView;
    view.editable = NO;
    view.selectable = YES;
    view.richText = NO;
    view.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
    view.textContainerInset = NSMakeSize(6, 6);
    view.textContainer.widthTracksTextView = YES;
    view.horizontallyResizable = NO;
    view.usesFindBar = NO;
    [view setAccessibilityLabel:name];
    [_window.contentView addSubview:scroll];
    return view;
}

- (void)buildWindow {
    NSRect frame = NSMakeRect(0, 0, 680, 624);
    _window = [[NSWindow alloc] initWithContentRect:frame
        styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable
        backing:NSBackingStoreBuffered defer:NO];
    _window.contentView = [[DPContent alloc] initWithFrame:frame];
    _window.title = @"DeskPair  ·  远程协助";
    _window.delegate = self;
    _window.releasedWhenClosed = NO;
    [_window center];

    NSTextField *title = [self label:@"DeskPair" frame:NSMakeRect(22, 12, 117, 32) bold:YES];
    title.font = [NSFont systemFontOfSize:23 weight:NSFontWeightBold];
    _status = [self label:@"" frame:NSMakeRect(146, 20, 173, 24) bold:YES];
    _path = [self label:@"" frame:NSMakeRect(318, 21, 214, 22) bold:NO];
    _path.alignment = NSTextAlignmentRight;
    _stop = [self button:@"结束协助" frame:NSMakeRect(540, 13, 124, 34) action:@selector(stop:)];
    [self label:@"DERP 中继" frame:NSMakeRect(22, 63, 90, 20) bold:YES];
    _relay = [[NSTextField alloc] initWithFrame:NSMakeRect(112, 59, 420, 25)];
    _relay.placeholderString = @"留空自动选择，或填写域名，如 derp.example.org:8443";
    _relay.stringValue = self.initialRelay;
    _relay.usesSingleLineMode = YES;
    [_relay setAccessibilityLabel:@"DERP 中继"];
    [_window.contentView addSubview:_relay];
    _apply = [self button:@"应用并重连" frame:NSMakeRect(540, 55, 124, 34) action:@selector(apply:)];
    _legacy = [NSButton checkboxWithTitle:@"使用 Upterm 兼容模式" target:self action:@selector(changeMode:)];
    _legacy.frame = NSMakeRect(20, 91, 181, 23);
    [_window.contentView addSubview:_legacy];
    _caution = [self label:@"" frame:NSMakeRect(205, 93, 451, 21) bold:NO];
    [self changeMode:nil];

    [self label:@"1    只把邀请私发给信任的协助者" frame:NSMakeRect(22, 130, 460, 24) bold:YES];
    _invite = [self textView:@"完整邀请" frame:NSMakeRect(22, 157, 510, 70)];
    _copy = [self button:@"复制完整邀请" frame:NSMakeRect(540, 173, 124, 35) action:@selector(copyInvite:)];
    _copy.enabled = NO;

    [self label:@"2    核对协助者的 SSH 指纹和本次 /bin/sh 命令" frame:NSMakeRect(22, 245, 636, 24) bold:YES];
    _peer = [self label:@"" frame:NSMakeRect(22, 271, 636, 22) bold:NO];
    _peer.font = [NSFont monospacedSystemFontOfSize:13 weight:NSFontWeightRegular];
    _peer.selectable = YES;
    [_peer setAccessibilityLabel:@"SSH 指纹"];
    _command = [self textView:@"待确认命令" frame:NSMakeRect(22, 296, 636, 108)];
    NSString *warning = geteuid() == 0
        ? @"当前以 root 身份运行，命令能修改整个系统。请退出后以普通用户重新打开。"
        : @"请读完全部命令。允许后，命令会以你的账户运行，能读写文件、启动程序。";
    [self label:warning frame:NSMakeRect(22, 412, 636, 21) bold:NO];
    [self label:@"60 秒内未确认会自动拒绝" frame:NSMakeRect(22, 448, 350, 21) bold:NO];
    _reject = [self button:@"拒绝" frame:NSMakeRect(416, 440, 116, 35) action:@selector(decide:)];
    _allow = [self button:@"允许一次" frame:NSMakeRect(540, 440, 124, 35) action:@selector(decide:)];
    _window.defaultButtonCell = nil;
    [self resetReview];

    [self label:@"本次记录" frame:NSMakeRect(22, 481, 128, 21) bold:YES];
    [self label:@"协助最长 30 分钟，重连后需重新发送邀请。" frame:NSMakeRect(152, 483, 506, 21) bold:NO].alignment = NSTextAlignmentRight;
    _history = [self textView:@"本次记录" frame:NSMakeRect(22, 507, 636, 66)];
    [self label:@"请勿在命令或输出中包含密码和密钥。" frame:NSMakeRect(22, 590, 508, 21) bold:NO];
    [self button:@"软件许可" frame:NSMakeRect(540, 581, 124, 35) action:@selector(licenses:)];
}

- (void)record:(NSString *)line {
    [_lines addObject:[NSString stringWithFormat:@"%@   %@", [_clock stringFromDate:NSDate.date], line]];
    if (_lines.count > 50) [_lines removeObjectAtIndex:0];
    _history.string = [_lines componentsJoinedByString:@"\n"];
    [_history scrollRangeToVisible:NSMakeRange(_history.string.length, 0)];
}

- (void)changeMode:(id)sender {
    BOOL legacy = _legacy.state == NSControlStateValueOn;
    _relay.enabled = !legacy;
    _caution.stringValue = legacy ? @"应用后，Upterm 中继可查看命令和结果。" : @"仅兼容模式下，中继可查看命令和结果。";
    _caution.textColor = legacy ? NSColor.systemRedColor : NSColor.secondaryLabelColor;
}

- (void)resetReview {
    _allow.enabled = _reject.enabled = NO;
    _command.string = @"";
    _peer.stringValue = @"暂无待确认的命令";
}

- (void)startSession {
    _active = YES;
    _stopping = _reconnect = NO;
    _usingUpterm = _legacy.state == NSControlStateValueOn;
    NSString *target = _usingUpterm ? @"" : [_relay.stringValue stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet];
    _stop.title = @"结束协助";
    _stop.enabled = _apply.enabled = _legacy.enabled = YES;
    _relay.enabled = !_usingUpterm;
    _status.stringValue = @"正在连接…";
    _path.stringValue = _usingUpterm ? @"Upterm  ·  中继可见内容" : @"Tailcat  ·  端到端加密";
    _path.textColor = _usingUpterm ? NSColor.systemRedColor : NSColor.secondaryLabelColor;
    if (_usingUpterm) {
        [self record:@"已选择 Upterm，中继可查看命令和结果。"];
    } else {
        [self record:target.length ? @"使用指定的 DERP 中继，连接后尝试直连。" : @"自动选择公共 DERP 中继，连接后尝试直连。"];
    }
    dpStart((char *)target.UTF8String, _usingUpterm);
}

- (void)endSession {
    dpStop();
    _stopping = YES;
    [self resetReview];
    _invite.string = _path.stringValue = @"";
    _copy.enabled = _apply.enabled = _legacy.enabled = _relay.enabled = NO;
    _stop.enabled = _reconnect;
    _stop.title = _reconnect ? @"取消重连" : @"结束协助";
    _status.stringValue = _reconnect ? @"等待旧连接结束…" : @"正在结束协助…";
}

- (void)stop:(id)sender {
    if (!_active) {
        [NSApp terminate:self];
        return;
    }
    _reconnect = NO;
    [self endSession];
}

- (void)apply:(id)sender {
    if (_active) {
        _reconnect = YES;
        [self endSession];
    } else {
        [self startSession];
    }
}

- (void)copyInvite:(id)sender {
    if (!_invite.string.length) return;
    NSPasteboard *board = NSPasteboard.generalPasteboard;
    [board clearContents];
    [board setData:[NSData data] forType:@"org.nspasteboard.ConcealedType"];
    [self record:[board setString:_invite.string forType:NSPasteboardTypeString] ? @"邀请已复制到剪贴板。" : @"无法复制邀请。"];
}

- (void)decide:(NSButton *)sender {
    if (!_allow.enabled) return;
    [self resetReview];
    _status.stringValue = @"已就绪  ·  等待请求";
    dpAnswer(sender == _allow);
}

- (void)licenses:(id)sender {
    NSMutableArray<NSURL *> *files = [NSMutableArray array];
    for (NSString *name in @[@"LICENSE", @"NOTICE", @"THIRD_PARTY.txt"]) {
        NSURL *url = [NSBundle.mainBundle URLForResource:name withExtension:nil];
        if (!url) {
            [self record:@"未找到软件许可，可用 -licenses 查看。"];
            return;
        }
        [files addObject:url];
    }
    [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:files];
}

- (void)receive:(NSString *)kind text:(NSString *)text peer:(NSString *)peer {
    if ([kind isEqualToString:@"end"]) {
        [self endSession];
        _active = NO;
        [self record:text];
        if (_quitting) {
            [NSApp replyToApplicationShouldTerminate:YES];
        } else if (_reconnect) {
            [self startSession];
        } else {
            _status.stringValue = @"协助已结束";
            _stop.title = @"关闭";
            _stop.enabled = _apply.enabled = _legacy.enabled = YES;
            [self changeMode:nil];
        }
    } else if ([kind isEqualToString:@"log"]) {
        [self record:text];
    } else if (!_stopping) {
        if ([kind isEqualToString:@"ready"]) {
            _invite.string = text;
            _copy.enabled = YES;
            _status.stringValue = @"已就绪  ·  等待请求";
            [self record:@"每条命令都需要单独确认，关闭窗口即可结束协助。"];
        } else if ([kind isEqualToString:@"path"] && !_usingUpterm) {
            _path.stringValue = [@"端到端加密  ·  " stringByAppendingString:text];
        } else if ([kind isEqualToString:@"request"]) {
            _status.stringValue = @"有新请求  ·  请确认";
            _peer.stringValue = peer;
            _command.string = text;
            [_command scrollRangeToVisible:NSMakeRange(0, 0)];
            _reject.enabled = _allow.enabled = YES;
            [NSApp requestUserAttention:NSInformationalRequest];
        } else if ([kind isEqualToString:@"clear"]) {
            [self resetReview];
            _status.stringValue = @"已就绪  ·  等待请求";
        }
    }
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    _clock = [[NSDateFormatter alloc] init];
    _clock.dateFormat = @"HH:mm:ss";
    _lines = [NSMutableArray array];
    [self setupMenu];
    [self buildWindow];
    [_window makeKeyAndOrderFront:nil];
    if (@available(macOS 14.0, *)) [NSApp activate];
    else [NSApp activateIgnoringOtherApps:YES];
    [self startSession];
    NSTimer *timer = [NSTimer timerWithTimeInterval:0.08 repeats:YES block:^(NSTimer *timer) { dpTick(); }];
    // Never swap commands between mouse-down and mouse-up on the approval button.
    // Keep draining the host while AppKit waits for termination in its modal loop.
    [NSRunLoop.mainRunLoop addTimer:timer forMode:NSDefaultRunLoopMode];
    [NSRunLoop.mainRunLoop addTimer:timer forMode:NSModalPanelRunLoopMode];
}

- (BOOL)windowShouldClose:(NSWindow *)sender {
    [NSApp terminate:self];
    return NO;
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    if (!_active) return NSTerminateNow;
    _quitting = YES;
    _reconnect = NO;
    [self endSession];
    return NSTerminateLater;
}
@end

static DPController *controller;

void dpRun(const char *relay) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        controller = [[DPController alloc] init];
        controller.initialRelay = @(relay);
        NSApp.delegate = controller;
        [NSApp run];
    }
}

void dpShow(const char *kind, const char *text, const char *peer) {
    [controller receive:@(kind) text:@(text) peer:@(peer)];
}
