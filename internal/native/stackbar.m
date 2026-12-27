#import "stackbar.h"

#include "_cgo_export.h"
#import "mimi.h"
#import "overlay.h"

#import <Carbon/Carbon.h>
#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>
#include <os/lock.h>

// Windows a layout stacked share one frame, so only the one in front is seen.
// This draws a tab bar over them, which is how macOS shows several windows in
// one frame. The engine takes the bar's height off the top of every window in
// the stack, so the bar covers no window.
//
// Every call goes to the main thread, where the daemon runs its application
// loop.

// The sizes are the ones AppKit gives a window's own tab bar on macOS 27.

/// Space between the bar's edge and its tabs.
static const double kMimiTabInset = 2;
/// The close button. Both ends of a tab keep room for it, so the title is
/// centered and does not move when the button shows.
static const double kMimiTabCloseSize = 16;
static const double kMimiTabCloseLeft = 5;
static const double kMimiTabCloseRoom = 29;
/// The least space at the ends of a tab too narrow for a close button, and the
/// space between an icon and its title.
static const double kMimiTabPadding = 6;
static const double kMimiTabIconGap = 4;
static const double kMimiTabIconSize = 16;
/// The narrowest title worth drawing. A tab without room for it shows its
/// icon alone.
static const double kMimiTabLeastTitle = 24;
static const double kMimiTabLineHeight = 16;
static const double kMimiTabFontSize = 11;
/// The space a label keeps on each side of its text.
static const double kMimiTabLabelInset = 2;
/// The grey under the tabs, and how much of it covers the glass.
static const double kMimiTabTrackLight = 0.86;
static const double kMimiTabTrackDark = 0.13;
static const double kMimiTabTrackAlpha = 0.6;
/// How much white the active tab adds to the bar.
static const double kMimiTabActiveLight = 0.85;
static const double kMimiTabActiveDark = 0.2;
/// The same for a tab under the pointer, and the grey under its close button.
static const double kMimiTabHoverLight = 0.3;
static const double kMimiTabHoverDark = 0.07;
static const double kMimiTabCloseHover = 0.12;
/// How strong the titles are while no window in the stack has focus.
static const double kMimiTabUnfocusedTitle = 0.6;
/// How long a bar takes to come and go, in seconds.
static const double kMimiTabBarFade = 0.15;
/// How long the tabs take to make room for one being dragged.
static const double kMimiTabSlide = 0.2;
/// How far the pointer goes before a press is a drag, and how far off the bar
/// before the tab comes loose.
static const double kMimiTabDragStart = 4;
static const double kMimiTabTearOff = 16;
/// The widest a loose tab is drawn.
static const double kMimiTabLooseWidth = 200;
/// How often a drag looks for Escape, since the bar gets no keys.
static const double kMimiTabDragPoll = 0.05;
/// How long a dragged file rests on a tab before the tab opens.
static const double kMimiTabSpring = 0.5;

// The system fill colours come out near black on a dark blur, so the views
// pick their own by appearance.
static BOOL mimiIsDark(NSView *view) {
	NSArray *names = @[ NSAppearanceNameAqua, NSAppearanceNameDarkAqua ];
	return [view.effectiveAppearance bestMatchFromAppearancesWithNames:names] == NSAppearanceNameDarkAqua;
}

static void mimiAskTab(int kind, uint32_t number) { goStackTabEvent(kind, number, 0, 0, 0, 0); }

#pragma mark - Tab

@interface MimiTabView : NSView <NSAccessibilityRadioButton>
@property(nonatomic, assign) uint32_t number;
@property(nonatomic, assign) int pid;
@property(nonatomic, assign) BOOL active;
@property(nonatomic, strong) NSImageView *icon;
@property(nonatomic, strong) NSTextField *title;
@property(nonatomic, strong) NSImageView *close;
/// Whether the pointer is on the tab, and on its close button.
@property(nonatomic, assign) BOOL hovered;
@property(nonatomic, assign) BOOL closeHovered;
@end

@implementation MimiTabView

- (instancetype)initWithFrame:(NSRect)frame {
	self = [super initWithFrame:frame];
	if (self) {
		self.wantsLayer = YES;
		_icon = [[NSImageView alloc] initWithFrame:NSZeroRect];
		_icon.imageScaling = NSImageScaleProportionallyUpOrDown;
		[self addSubview:_icon];
		_title = [NSTextField labelWithString:@""];
		_title.font = [NSFont systemFontOfSize:kMimiTabFontSize];
		_title.textColor = NSColor.controlTextColor;
		_title.lineBreakMode = NSLineBreakByTruncatingTail;
		[self addSubview:_title];
		NSImage *cross = [NSImage imageWithSystemSymbolName:@"xmark" accessibilityDescription:nil];
		_close = [NSImageView
		    imageViewWithImage:[cross
		                           imageWithSymbolConfiguration:[NSImageSymbolConfiguration
		                                                            configurationWithPointSize:9
		                                                                                weight:NSFontWeightRegular]]];
		_close.imageScaling = NSImageScaleNone;
		_close.contentTintColor = NSColor.labelColor;
		_close.wantsLayer = YES;
		_close.layer.cornerRadius = kMimiTabCloseSize / 2;
		_close.hidden = YES;
		[self addSubview:_close];
	}
	return self;
}

/// Whether point, in the bar, is on the close button.
- (BOOL)closeHolds:(NSPoint)point {
	return !self.close.hidden && NSPointInRect([self convertPoint:point fromView:self.superview], self.close.frame);
}

- (void)setHovered:(BOOL)hovered closeHovered:(BOOL)closeHovered {
	if (hovered == self.hovered && closeHovered == self.closeHovered)
		return;
	self.hovered = hovered;
	self.closeHovered = closeHovered;
	self.close.hidden = !hovered || self.title.hidden;
	self.needsDisplay = YES;
}

- (BOOL)wantsUpdateLayer {
	return YES;
}

- (void)updateLayer {
	self.layer.cornerRadius = self.bounds.size.height / 2;
	BOOL dark = mimiIsDark(self);
	double white = 0;
	if (self.active)
		white = dark ? kMimiTabActiveDark : kMimiTabActiveLight;
	else if (self.hovered)
		white = dark ? kMimiTabHoverDark : kMimiTabHoverLight;
	self.layer.backgroundColor = [NSColor colorWithWhite:1 alpha:white].CGColor;
	self.close.layer.backgroundColor =
	    [NSColor colorWithWhite:dark ? 1 : 0 alpha:self.closeHovered ? kMimiTabCloseHover : 0].CGColor;
}

- (void)layout {
	[super layout];
	NSSize size = self.bounds.size;
	double side = MIN(kMimiTabIconSize, MIN(size.width, size.height));
	double room = size.width - side - kMimiTabIconGap - 2 * kMimiTabCloseRoom;
	// A label that truncates reports less than its text needs.
	NSSize text = [self.title.stringValue sizeWithAttributes:@{NSFontAttributeName : self.title.font}];
	text.width += 2 * kMimiTabLabelInset;
	self.title.hidden = room < kMimiTabLeastTitle;
	self.close.hidden = !self.hovered || self.title.hidden;
	self.close.frame = NSMakeRect(
	    kMimiTabCloseLeft, round((size.height - kMimiTabCloseSize) / 2), kMimiTabCloseSize, kMimiTabCloseSize);
	double wide = self.title.hidden ? 0 : MIN(ceil(text.width), room);
	double content = side + (self.title.hidden ? 0 : kMimiTabIconGap + wide);
	double x = round((size.width - content) / 2);
	self.icon.frame = NSMakeRect(x, round((size.height - side) / 2), side, side);
	self.title.frame =
	    NSMakeRect(x + side + kMimiTabIconGap, round((size.height - text.height) / 2), wide, text.height);
}

- (void)showPid:(int)pid title:(NSString *)title active:(BOOL)active focused:(BOOL)focused {
	if (pid != self.pid || !self.icon.image) {
		self.pid = pid;
		self.icon.image = [NSRunningApplication runningApplicationWithProcessIdentifier:pid].icon;
	}
	if (![title isEqualToString:self.title.stringValue]) {
		self.title.stringValue = title;
		self.needsLayout = YES;
	}
	if (active != self.active) {
		self.active = active;
		self.title.font = [NSFont systemFontOfSize:kMimiTabFontSize
		                                    weight:active ? NSFontWeightSemibold : NSFontWeightRegular];
		self.needsLayout = YES;
	}
	self.title.alphaValue = focused ? 1 : kMimiTabUnfocusedTitle;
	self.needsDisplay = YES;
}

- (BOOL)isAccessibilityElement {
	return YES;
}

- (NSAccessibilityRole)accessibilityRole {
	return NSAccessibilityRadioButtonRole;
}

- (NSAccessibilitySubrole)accessibilitySubrole {
	return NSAccessibilityTabButtonSubrole;
}

- (NSString *)accessibilityLabel {
	return self.title.stringValue;
}

- (id)accessibilityValue {
	return @(self.active);
}

- (BOOL)accessibilityPerformPress {
	mimiAskTab(MimiStackTabChosen, self.number);
	return YES;
}

- (NSArray<NSAccessibilityCustomAction *> *)accessibilityCustomActions {
	uint32_t number = self.number;
	return @[ [[NSAccessibilityCustomAction alloc] initWithName:@"Close Tab"
		                                                handler:^BOOL {
		                                                    mimiAskTab(MimiStackTabClosed, number);
		                                                    return YES;
		                                                }] ];
}

@end

#pragma mark - Bar

@interface MimiTabBarView : NSView <NSViewToolTipOwner>
/// The tabs, in the stack's order.
@property(nonatomic, strong) NSMutableArray<MimiTabView *> *tabs;
/// The line after each place, hidden beside a tab with a background of its own.
@property(nonatomic, strong) NSMutableArray<NSBox *> *lines;
/// The tab the button went down on, and where.
@property(nonatomic, strong) MimiTabView *pressed;
@property(nonatomic, assign) NSPoint pressedAt;
@property(nonatomic, assign) BOOL pressedClose;
/// The tab being dragged, and how far into it the pointer holds it. It stays
/// set after the drop until the bar is shown again.
@property(nonatomic, strong) MimiTabView *held;
@property(nonatomic, assign) double grab;
/// The place left open for the held tab, or for one from another bar, or -1.
@property(nonatomic, assign) NSInteger hole;
@property(nonatomic, strong) NSTimer *poll;
@property(nonatomic, assign) NSSize arranged;
/// When the tabs last set off will be in place.
@property(nonatomic, strong) NSDate *settles;
@property(nonatomic, strong) MimiTabView *spring;
@end

static void mimiDragTab(MimiTabBarView *home);
static void mimiDropTab(MimiTabBarView *home);
static void mimiCancelTabDrag(MimiTabBarView *home);

@implementation MimiTabBarView

- (instancetype)initWithFrame:(NSRect)frame {
	self = [super initWithFrame:frame];
	if (self) {
		_tabs = [NSMutableArray array];
		_lines = [NSMutableArray array];
		_hole = -1;
		self.wantsLayer = YES;
		[self addTrackingArea:[[NSTrackingArea alloc]
		                          initWithRect:NSZeroRect
		                               options:NSTrackingMouseEnteredAndExited | NSTrackingMouseMoved |
		                                       NSTrackingActiveAlways | NSTrackingInVisibleRect
		                                 owner:self
		                              userInfo:nil]];
		[self registerForDraggedTypes:@[
			NSPasteboardTypeFileURL, NSPasteboardTypeURL, NSPasteboardTypeString, NSPasteboardTypeRTF,
			NSPasteboardTypeHTML, NSPasteboardTypePNG, NSPasteboardTypeTIFF
		]];
	}
	return self;
}

- (BOOL)wantsUpdateLayer {
	return YES;
}

// A window's own bar sits on the window. This one sits on whatever is behind,
// so it brings a grey of its own to keep the titles readable.
- (void)updateLayer {
	double grey = mimiIsDark(self) ? kMimiTabTrackDark : kMimiTabTrackLight;
	self.layer.cornerRadius = self.bounds.size.height / 2;
	BOOL solid = [NSWorkspace sharedWorkspace].accessibilityDisplayShouldIncreaseContrast;
	self.layer.backgroundColor = [NSColor colorWithWhite:grey alpha:solid ? 1 : kMimiTabTrackAlpha].CGColor;
}

- (NSAccessibilityRole)accessibilityRole {
	return NSAccessibilityTabGroupRole;
}

- (NSString *)accessibilityLabel {
	return @"Stacked windows";
}

#pragma mark Places

/// How many places the bar has: one per tab, less a held one that is loose,
/// and one for a tab from another bar.
- (NSInteger)places {
	return (NSInteger)self.tabs.count - (self.held ? 1 : 0) + (self.hole >= 0 ? 1 : 0);
}

- (NSRect)place:(NSInteger)index of:(NSInteger)count {
	NSRect inside = NSInsetRect(self.bounds, kMimiTabInset, kMimiTabInset);
	double wide = inside.size.width / MAX(count, 1);
	double left = round(inside.origin.x + index * wide);
	double right = round(inside.origin.x + (index + 1) * wide);
	return NSMakeRect(left, inside.origin.y, right - left, inside.size.height);
}

/// Which of count places x is in.
- (NSInteger)placeAt:(double)x of:(NSInteger)count {
	double wide = (self.bounds.size.width - 2 * kMimiTabInset) / MAX(count, 1);
	return MAX(0, MIN((NSInteger)floor((x - kMimiTabInset) / wide), count - 1));
}

- (void)put:(NSView *)view at:(NSRect)frame animated:(BOOL)animated {
	if (NSIsEmptyRect(view.frame) || (!animated && self.settles.timeIntervalSinceNow <= 0)) {
		view.frame = frame;
		return;
	}
	// Setting the frame directly does not stop a running animation.
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
		context.duration = animated ? kMimiTabSlide : 0;
		context.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut];
		view.animator.frame = frame;
	}];
}

/// Put every tab but the held one in its place.
- (void)arrange:(BOOL)animated {
	animated = animated && !MimiReduceMotion();
	NSInteger count = [self places];
	NSMutableArray *row = [NSMutableArray array];
	for (MimiTabView *tab in self.tabs) {
		if ((NSInteger)row.count == self.hole)
			[row addObject:NSNull.null];
		if (tab != self.held)
			[row addObject:tab];
	}
	if ((NSInteger)row.count == self.hole)
		[row addObject:NSNull.null];

	[self removeAllToolTips];
	double tall = MIN(kMimiTabLineHeight, self.bounds.size.height - 2 * kMimiTabInset);
	for (NSInteger index = 0; index < count; index++) {
		NSRect frame = [self place:index of:count];
		MimiTabView *tab = row[index] == NSNull.null ? nil : row[index];
		if (tab) {
			[self put:tab at:frame animated:animated];
			[self addToolTipRect:frame owner:self userData:NULL];
		}
		if (index < (NSInteger)self.lines.count)
			[self put:self.lines[index]
			          at:NSMakeRect(NSMaxX(frame), round((self.bounds.size.height - tall) / 2), 1, tall)
			    animated:animated];
	}
	if (animated)
		self.settles = [NSDate dateWithTimeIntervalSinceNow:kMimiTabSlide];
	self.arranged = self.bounds.size;
	[self showLines:row];
}

/// Hide the line on each side of a tab with a background and of an open place.
- (void)showLines:(NSArray *)row {
	BOOL (^bare)(NSInteger) = ^BOOL(NSInteger index) {
		if (index >= (NSInteger)row.count || row[index] == NSNull.null)
			return NO;
		MimiTabView *tab = row[index];
		return !tab.active && !tab.hovered;
	};
	for (NSInteger index = 0; index < (NSInteger)self.lines.count; index++)
		self.lines[index].hidden = !bare(index) || !bare(index + 1);
}

- (void)layout {
	[super layout];
	if (!NSEqualSizes(self.arranged, self.bounds.size))
		[self arrange:NO];
}

- (NSString *)view:(NSView *)view stringForToolTip:(NSToolTipTag)tag point:(NSPoint)point userData:(void *)data {
	return self.held ? nil : [self tabAt:point].title.stringValue ?: @"";
}

- (MimiTabView *)tabAt:(NSPoint)point {
	for (MimiTabView *tab in self.tabs) {
		if (tab != self.held && NSPointInRect(point, tab.frame))
			return tab;
	}
	return nil;
}

/// Have a tab for each window, in this order. A tab keeps its window, so one
/// that changes place slides there.
- (void)showNumbers:(NSArray<NSNumber *> *)numbers {
	NSArray *had = [self.tabs valueForKey:@"number"];
	BOOL same = [had isEqualToArray:numbers];
	if (self.pressed) {
		// The button is still down. The tabs stay put unless the stack changed.
		if (same)
			return;
		mimiCancelTabDrag(self);
	}

	BOOL dropped = self.held != nil || self.hole >= 0;
	self.held.hidden = NO;
	self.held = nil;
	self.hole = -1;

	NSMutableArray<MimiTabView *> *tabs = [NSMutableArray array];
	for (NSNumber *number in numbers) {
		NSUInteger at = [had indexOfObject:number];
		MimiTabView *tab = at == NSNotFound ? [[MimiTabView alloc] initWithFrame:NSZeroRect] : self.tabs[at];
		tab.number = number.unsignedIntValue;
		if (!tab.superview)
			[self addSubview:tab];
		[tabs addObject:tab];
	}
	for (MimiTabView *tab in self.tabs) {
		if (![tabs containsObject:tab])
			[tab removeFromSuperview];
	}
	self.tabs = tabs;

	while (self.lines.count < tabs.count) {
		NSBox *line = [[NSBox alloc] initWithFrame:NSZeroRect];
		line.boxType = NSBoxCustom;
		line.borderWidth = 0;
		line.fillColor = NSColor.separatorColor;
		[self addSubview:line positioned:NSWindowBelow relativeTo:nil];
		[self.lines addObject:line];
	}
	while (self.lines.count > tabs.count) {
		[self.lines.lastObject removeFromSuperview];
		[self.lines removeLastObject];
	}

	if (!same || dropped)
		[self arrange:had.count > 0 && self.window.visible];
}

#pragma mark Pointer

// The bar handles the mouse for every tab in it.
- (NSView *)hitTest:(NSPoint)point {
	return [super hitTest:point] ? self : nil;
}

- (BOOL)acceptsFirstMouse:(NSEvent *)event {
	return YES;
}

- (void)hoverAt:(NSPoint)point {
	// A tab keeps its close button while it is clicked.
	if (self.pressed && !self.held)
		return;
	// No tab shows a hover during a drag. A loose tab never does.
	BOOL off = self.window.ignoresMouseEvents || (NSEvent.pressedMouseButtons & 1);
	MimiTabView *over = off || !NSPointInRect(point, self.bounds) ? nil : [self tabAt:point];
	for (MimiTabView *tab in self.tabs)
		[tab setHovered:tab == over closeHovered:tab == over && [tab closeHolds:point]];
	// The close button appears with the hover, so ask again.
	[over setHovered:YES closeHovered:[over closeHolds:point]];
	if (!self.held && self.hole < 0)
		[self showLines:self.tabs];
}

/// The hover for where the pointer is now.
- (void)refreshHover {
	[self hoverAt:[self convertPoint:self.window.mouseLocationOutsideOfEventStream fromView:nil]];
}

- (void)mouseEntered:(NSEvent *)event {
	[self hoverAt:[self convertPoint:event.locationInWindow fromView:nil]];
}

- (void)mouseMoved:(NSEvent *)event {
	[self hoverAt:[self convertPoint:event.locationInWindow fromView:nil]];
}

- (void)mouseExited:(NSEvent *)event {
	[self hoverAt:NSMakePoint(-1, -1)];
}

// A window's own tabs switch as the button goes down, and close as it comes up.
- (void)mouseDown:(NSEvent *)event {
	if (event.modifierFlags & NSEventModifierFlagControl) {
		[self rightMouseDown:event];
		return;
	}
	NSPoint point = [self convertPoint:event.locationInWindow fromView:nil];
	MimiTabView *tab = [self tabAt:point];
	if (!tab)
		return;
	self.pressedClose = [tab closeHolds:point];
	self.pressedAt = point;
	self.pressed = tab;
	if (!self.pressedClose)
		mimiAskTab(MimiStackTabChosen, tab.number);
}

- (void)mouseDragged:(NSEvent *)event {
	if (!self.pressed)
		return;
	NSPoint point = [self convertPoint:event.locationInWindow fromView:nil];
	if (self.pressedClose) {
		[self.pressed setHovered:YES closeHovered:[self.pressed closeHolds:point]];
		return;
	}
	if (!self.held) {
		if (hypot(point.x - self.pressedAt.x, point.y - self.pressedAt.y) < kMimiTabDragStart)
			return;
		[self.pressed setHovered:NO closeHovered:NO];
		self.grab = self.pressedAt.x - self.pressed.frame.origin.x;
		self.hole = (NSInteger)[self.tabs indexOfObject:self.pressed];
		self.held = self.pressed;
		[self addSubview:self.held positioned:NSWindowAbove relativeTo:nil];
		__weak MimiTabBarView *weakSelf = self;
		self.poll =
		    [NSTimer timerWithTimeInterval:kMimiTabDragPoll
		                           repeats:YES
		                             block:^(NSTimer *timer) {
			                             MimiTabBarView *home = weakSelf;
			                             if (home.pressed &&
										     CGEventSourceKeyState(kCGEventSourceStateCombinedSessionState, kVK_Escape))
				                             mimiCancelTabDrag(home);
		                             }];
		[NSRunLoop.mainRunLoop addTimer:self.poll forMode:NSRunLoopCommonModes];
	}
	mimiDragTab(self);
}

- (void)mouseUp:(NSEvent *)event {
	MimiTabView *tab = self.pressed;
	NSPoint point = [self convertPoint:event.locationInWindow fromView:nil];
	if (tab && self.held)
		mimiDropTab(self);
	else if (tab && self.pressedClose && [tab closeHolds:point])
		mimiAskTab(MimiStackTabClosed, tab.number);
	self.pressed = nil;
	[self refreshHover];
}

/// Hold the tab at x, with the place under its middle left open for it.
- (void)holdAt:(double)x {
	NSInteger count = (NSInteger)self.tabs.count;
	NSRect place = [self place:0 of:count];
	double most = self.bounds.size.width - kMimiTabInset - place.size.width;
	place.origin.x = MAX(kMimiTabInset, MIN(x - self.grab, most));
	self.held.hidden = NO;
	[self open:[self placeAt:NSMidX(place) of:count]];
	self.held.frame = place;
}

/// Leave a place open, or none for -1.
- (void)open:(NSInteger)hole {
	if (hole == self.hole)
		return;
	self.hole = hole;
	[self arrange:YES];
}

#pragma mark Menu

- (void)rightMouseDown:(NSEvent *)event {
	MimiTabView *tab = [self tabAt:[self convertPoint:event.locationInWindow fromView:nil]];
	if (!tab || self.pressed)
		return;
	NSMenu *menu = [[NSMenu alloc] init];
	void (^add)(NSString *, int) = ^(NSString *title, int kind) {
		NSMenuItem *item = [menu addItemWithTitle:title action:@selector(choseItem:) keyEquivalent:@""];
		item.target = self;
		item.tag = kind;
		item.representedObject = @(tab.number);
	};
	add(@"Close Tab", MimiStackTabClosed);
	add(@"Close Other Tabs", MimiStackTabOthersClosed);
	add(@"Move Tab Out of Stack", MimiStackTabMovedOut);
	[menu addItem:NSMenuItem.separatorItem];
	add(@"Minimize", MimiStackTabMinimized);
	[NSMenu popUpContextMenu:menu withEvent:event forView:self];
	[self refreshHover];
}

- (void)choseItem:(NSMenuItem *)item {
	mimiAskTab((int)item.tag, [item.representedObject unsignedIntValue]);
}

#pragma mark Files

// A file dragged over a tab opens it after a moment, so it can be dropped on a
// window at the back. The bar takes no drop itself.
- (NSDragOperation)draggingEntered:(id<NSDraggingInfo>)sender {
	return [self draggingUpdated:sender];
}

- (NSDragOperation)draggingUpdated:(id<NSDraggingInfo>)sender {
	MimiTabView *tab = [self tabAt:[self convertPoint:sender.draggingLocation fromView:nil]];
	if (tab != self.spring) {
		[self stopSpring];
		self.spring = tab;
		if (tab && !tab.active)
			[self performSelector:@selector(openSpring)
			           withObject:nil
			           afterDelay:kMimiTabSpring
			              inModes:@[ NSRunLoopCommonModes ]];
	}
	return NSDragOperationNone;
}

- (void)draggingExited:(id<NSDraggingInfo>)sender {
	[self stopSpring];
}

- (void)draggingEnded:(id<NSDraggingInfo>)sender {
	[self stopSpring];
}

- (void)openSpring {
	mimiAskTab(MimiStackTabChosen, self.spring.number);
}

- (void)stopSpring {
	[NSObject cancelPreviousPerformRequestsWithTarget:self selector:@selector(openSpring) object:nil];
	self.spring = nil;
}

@end

/// What the tabs sit on: glass, as a window's own tab bar has, or a blur before
/// macOS 26.
static NSView *mimiTabTrack(NSView *tabs) {
#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 260000
	if (@available(macOS 26.0, *)) {
		NSGlassEffectView *glass = [[NSGlassEffectView alloc] initWithFrame:tabs.frame];
		glass.contentView = tabs;
		return glass;
	}
#endif
	NSVisualEffectView *blur = [[NSVisualEffectView alloc] initWithFrame:tabs.frame];
	blur.blendingMode = NSVisualEffectBlendingModeBehindWindow;
	blur.material = NSVisualEffectMaterialHeaderView;
	// The bar is never the key window, whose blur is the only one drawn by
	// default.
	blur.state = NSVisualEffectStateActive;
	tabs.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	[blur addSubview:tabs];
	return blur;
}

static void mimiRoundTabTrack(NSView *track, double radius) {
#if __MAC_OS_X_VERSION_MAX_ALLOWED >= 260000
	if (@available(macOS 26.0, *)) {
		((NSGlassEffectView *)track).cornerRadius = radius;
		return;
	}
#endif
	((NSVisualEffectView *)track).maskImage = MimiRoundedMask(radius);
}

/// What one bar shows, copied off the caller's arrays.
@interface MimiTabBarSpec : NSObject
@property(nonatomic, assign) CGRect frame;
@property(nonatomic, assign) uint32_t front;
@property(nonatomic, assign) int active;
@property(nonatomic, assign) BOOL focused;
@property(nonatomic, strong) NSMutableArray<NSNumber *> *numbers;
@property(nonatomic, strong) NSMutableArray<NSNumber *> *pids;
@property(nonatomic, strong) NSMutableArray<NSString *> *titles;
@end

@implementation MimiTabBarSpec
@end

/// One bar on screen and the windows it has tabs for.
@interface MimiTabBar : NSObject
@property(nonatomic, strong) NSWindow *window;
@property(nonatomic, strong) MimiTabBarView *view;
/// The glass or the blur the tabs sit on.
@property(nonatomic, strong) NSView *track;
@property(nonatomic, strong) NSArray<NSNumber *> *numbers;
/// Where the bar is, or is on its way to.
@property(nonatomic, assign) NSRect target;
@end

@implementation MimiTabBar

- (instancetype)init {
	self = [super init];
	if (self) {
		// A click on any other kind of window brings mimi to the front.
		NSPanel *window =
		    [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, 1, 1)
		                               styleMask:NSWindowStyleMaskBorderless | NSWindowStyleMaskNonactivatingPanel
		                                 backing:NSBackingStoreBuffered
		                                   defer:NO];
		window.hidesOnDeactivate = NO;
		window.allowsToolTipsWhenApplicationIsInactive = YES;
		window.opaque = NO;
		window.backgroundColor = [NSColor clearColor];
		window.hasShadow = NO;
		window.releasedWhenClosed = NO;
		window.animationBehavior = NSWindowAnimationBehaviorNone;
		window.collectionBehavior = NSWindowCollectionBehaviorTransient | NSWindowCollectionBehaviorIgnoresCycle;
		_view = [[MimiTabBarView alloc] initWithFrame:NSMakeRect(0, 0, 1, 1)];
		_track = mimiTabTrack(_view);
		window.contentView = _track;
		_window = window;
	}
	return self;
}

/// How many windows the bar and the stack have in common.
- (NSUInteger)sharedWith:(MimiTabBarSpec *)spec {
	NSUInteger shared = 0;
	for (NSNumber *number in self.numbers)
		shared += [spec.numbers containsObject:number];
	return shared;
}

/// Fade the bar out and take it down.
- (void)hide {
	mimiCancelTabDrag(self.view);
	[self.view stopSpring];
	NSWindow *window = self.window;
	// A click in a bar on its way out would reach a tab that is gone.
	window.ignoresMouseEvents = YES;
	[NSAnimationContext
	    runAnimationGroup:^(NSAnimationContext *context) {
		    context.duration = MimiReduceMotion() ? 0 : kMimiTabBarFade;
		    window.animator.alphaValue = 0;
	    }
	    completionHandler:^{
		    [window orderOut:nil];
	    }];
}

- (void)show:(MimiTabBarSpec *)spec motion:(MimiStackbarMotion)motion {
	self.numbers = spec.numbers;
	[self.view showNumbers:spec.numbers];
	for (NSUInteger index = 0; index < spec.numbers.count; index++) {
		[self.view.tabs[index] showPid:spec.pids[index].intValue
		                         title:spec.titles[index]
		                        active:(int)index == spec.active
		                       focused:spec.focused];
	}
	[self.view refreshHover];

	NSRect frame = MimiCocoaRect(spec.frame);
	if (!NSEqualRects(frame, self.target)) {
		if (frame.size.height != self.target.size.height)
			mimiRoundTabTrack(self.track, frame.size.height / 2);
		self.target = frame;
		BOOL slide = motion.duration > 0 && self.window.visible;
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
			context.duration = slide ? motion.duration : 0;
			context.timingFunction = [CAMediaTimingFunction functionWithControlPoints:(float)motion.x1
			                                                                         :(float)motion.y1
			                                                                         :(float)motion.x2
			                                                                         :(float)motion.y2];
			[self.window.animator setFrame:frame display:YES];
		}];
	}

	// Beside the window in front, so a window over the stack covers the bar
	// too.
	BOOL shown = self.window.visible;
	if (!shown)
		self.window.alphaValue = 0;
	[self.window orderWindow:NSWindowAbove relativeTo:(NSInteger)spec.front];
	if (!shown) {
		[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
			context.duration = MimiReduceMotion() ? 0 : kMimiTabBarFade;
			self.window.animator.alphaValue = 1;
		}];
	}
}

@end

#pragma mark - Sync

static NSMutableArray<MimiTabBar *> *gBars;

// The bars' window numbers, for other threads. gNumbersLock guards it.
static NSSet<NSNumber *> *gBarNumbers;
static os_unfair_lock gNumbersLock = OS_UNFAIR_LOCK_INIT;

static void mimiKeepBarNumbers(void) {
	NSMutableSet<NSNumber *> *numbers = [NSMutableSet set];
	for (MimiTabBar *bar in gBars)
		[numbers addObject:@((uint32_t)bar.window.windowNumber)];
	os_unfair_lock_lock(&gNumbersLock);
	gBarNumbers = numbers;
	os_unfair_lock_unlock(&gNumbersLock);
}

bool MimiIsStackbar(uint32_t number) {
	os_unfair_lock_lock(&gNumbersLock);
	bool found = [gBarNumbers containsObject:@(number)];
	os_unfair_lock_unlock(&gNumbersLock);
	return found;
}

// macOS moves windows itself when a display comes, goes or changes size, so a
// bar may no longer be where it was put.
static void mimiWatchDisplays(void) {
	static dispatch_once_t once;
	dispatch_once(&once, ^{
		[[NSNotificationCenter defaultCenter] addObserverForName:NSApplicationDidChangeScreenParametersNotification
		                                                  object:nil
		                                                   queue:[NSOperationQueue mainQueue]
		                                              usingBlock:^(NSNotification *note) {
			                                              for (MimiTabBar *bar in gBars)
				                                              bar.target = NSZeroRect;
		                                              }];
	});
}

#pragma mark - Dragging a tab

/// The tab under the pointer while it is outside every bar.
static MimiTabBar *gLooseTab;

/// Whether Go was last told that a tab is held outside every bar.
static BOOL gTabHeld;

static void mimiReleaseTab(uint32_t number) {
	if (gTabHeld)
		mimiAskTab(MimiStackTabReleased, number);
	gTabHeld = NO;
}

static void mimiShowLooseTab(MimiTabView *tab, double grab, NSPoint at) {
	NSSize size = NSMakeSize(
	    MIN(tab.frame.size.width, kMimiTabLooseWidth) + 2 * kMimiTabInset, tab.frame.size.height + 2 * kMimiTabInset);
	if (!gLooseTab) {
		gLooseTab = [[MimiTabBar alloc] init];
		gLooseTab.window.ignoresMouseEvents = YES;
		gLooseTab.window.level = NSStatusWindowLevel;
		gLooseTab.window.hasShadow = YES;
		[gLooseTab.window setContentSize:size];
		mimiRoundTabTrack(gLooseTab.track, size.height / 2);
		[gLooseTab.view showNumbers:@[ @(tab.number) ]];
		[gLooseTab.view.tabs[0] showPid:tab.pid title:tab.title.stringValue active:YES focused:YES];
	}
	size = gLooseTab.window.frame.size;
	double held = grab / tab.frame.size.width * size.width;
	[gLooseTab.window setFrameOrigin:NSMakePoint(round(at.x - held), round(at.y - size.height / 2))];
	[gLooseTab.window orderFrontRegardless];
}

static void mimiHideLooseTab(void) {
	[gLooseTab.window orderOut:nil];
	gLooseTab = nil;
}

/// The bar the pointer holds a tab over, or nil. The tab's own bar holds on to
/// it a little way out. Any other has to be the window under the pointer.
static MimiTabBar *mimiBarUnder(NSPoint at, MimiTabBarView *home) {
	NSInteger number = [NSWindow windowNumberAtPoint:at belowWindowWithWindowNumber:0];
	MimiTabBar *under = nil;
	for (MimiTabBar *bar in gBars) {
		if (bar.view != home && bar.window.windowNumber == number)
			return bar;
		if (bar.view == home && NSPointInRect(at, NSInsetRect(bar.window.frame, -kMimiTabTearOff, -kMimiTabTearOff)))
			under = bar;
	}
	return under;
}

static void mimiDragTab(MimiTabBarView *home) {
	NSPoint at = NSEvent.mouseLocation;
	MimiTabBar *under = mimiBarUnder(at, home);
	uint32_t number = home.held.number;

	for (MimiTabBar *bar in gBars) {
		if (bar != under && (bar.view == home || bar.view.hole >= 0))
			[bar.view open:-1];
	}

	if (under.view == home) {
		mimiHideLooseTab();
		[home holdAt:at.x - under.window.frame.origin.x];
	} else {
		mimiShowLooseTab(home.held, home.grab, at);
		home.held.hidden = YES;
		if (under)
			[under.view open:[under.view placeAt:at.x - under.window.frame.origin.x
			                                  of:(NSInteger)under.view.tabs.count + 1]];
	}

	if (under) {
		mimiReleaseTab(number);
		return;
	}
	gTabHeld = YES;
	// The flip from AppKit's coordinates is the same both ways.
	NSRect point = MimiCocoaRect(CGRectMake(at.x, at.y, 0, 0));
	goStackTabEvent(MimiStackTabHeld, number, 0, 0, point.origin.x, point.origin.y);
}

/// Let go of the held tab. It stays drawn where it was dropped until Go syncs
/// the bars, which it does after every drop.
static void mimiDropTab(MimiTabBarView *home) {
	mimiDragTab(home);
	NSPoint at = NSEvent.mouseLocation;
	MimiTabBar *under = mimiBarUnder(at, home);
	NSRect point = MimiCocoaRect(CGRectMake(at.x, at.y, 0, 0));

	uint32_t into = 0;
	for (MimiTabView *tab in under.view.tabs) {
		if (tab != home.held)
			into = tab.number;
	}

	[home.poll invalidate];
	mimiHideLooseTab();
	gTabHeld = NO;
	goStackTabEvent(
	    MimiStackTabDropped, home.held.number, into, into ? (int)under.view.hole : 0, point.origin.x, point.origin.y);

	if (under.view == home) {
		// Its own bar can settle at once.
		MimiTabView *held = home.held;
		NSInteger to = home.hole;
		[home.tabs removeObject:held];
		[home.tabs insertObject:held atIndex:(NSUInteger)to];
		home.held = nil;
		home.hole = -1;
		[home arrange:YES];
	}
}

/// Put the held tab back and end the drag.
static void mimiCancelTabDrag(MimiTabBarView *home) {
	[home.poll invalidate];
	home.pressed = nil;
	if (!home.held)
		return;
	mimiHideLooseTab();
	mimiReleaseTab(home.held.number);
	home.held.hidden = NO;
	home.held = nil;
	home.hole = -1;
	[home arrange:YES];
	for (MimiTabBar *bar in gBars) {
		if (bar.view != home)
			[bar.view open:-1];
	}
}

#pragma mark - Showing the stacks

/// The numbers of the windows on screen now.
static NSSet<NSNumber *> *mimiOnScreenWindows(void) {
	NSMutableSet<NSNumber *> *numbers = [NSMutableSet set];
	CFArrayRef list = CGWindowListCreate(kCGWindowListOptionOnScreenOnly, kCGNullWindowID);
	if (!list)
		return numbers;
	for (CFIndex index = 0; index < CFArrayGetCount(list); index++)
		[numbers addObject:@((uint32_t)(uintptr_t)CFArrayGetValueAtIndex(list, index))];
	CFRelease(list);
	return numbers;
}

/// Whether any of the stacks holds a window the bar has a tab for.
static BOOL mimiHasStack(MimiTabBar *bar, NSArray<MimiTabBarSpec *> *specs) {
	for (MimiTabBarSpec *spec in specs) {
		if ([bar sharedWith:spec] > 0)
			return YES;
	}
	return NO;
}

static void mimiSyncTabBars(NSArray<MimiTabBarSpec *> *specs, MimiStackbarMotion motion) {
	mimiWatchDisplays();

	NSSet<NSNumber *> *onScreen = specs.count > 0 ? mimiOnScreenWindows() : nil;
	NSMutableArray<MimiTabBar *> *kept = [NSMutableArray array];

	for (MimiTabBarSpec *spec in specs) {
		// A pass on a full-screen space still names the stacks of the space
		// it left. Their bars are there already.
		if (![onScreen containsObject:@(spec.front)]) {
			for (MimiTabBar *bar in gBars) {
				if ([bar sharedWith:spec] > 0 && ![kept containsObject:bar])
					[kept addObject:bar];
			}
			continue;
		}

		// The bar with the most of the stack's windows, so a window that goes
		// from one stack to another does not take its bar along.
		MimiTabBar *found = nil;
		NSUInteger most = 0;
		for (MimiTabBar *bar in gBars) {
			NSUInteger shared = [bar sharedWith:spec];
			if (shared > most && bar.window.onActiveSpace && ![kept containsObject:bar]) {
				found = bar;
				most = shared;
			}
		}
		if (!found)
			found = [[MimiTabBar alloc] init];
		[found show:spec motion:motion];
		[kept addObject:found];
	}

	for (MimiTabBar *bar in gBars) {
		if ([kept containsObject:bar])
			continue;
		// A bar on another space goes only when its windows are in a stack
		// here now.
		if (bar.window.onActiveSpace || mimiHasStack(bar, specs))
			[bar hide];
		else
			[kept addObject:bar];
	}

	gBars = kept;
	mimiKeepBarNumbers();
}

void MimiStackbarsSync(const MimiStackbar *bars, int count, const MimiStackTab *tabs, MimiStackbarMotion motion) {
	NSMutableArray<MimiTabBarSpec *> *specs = [NSMutableArray array];
	for (int index = 0; index < count; index++) {
		MimiStackbar bar = bars[index];
		MimiTabBarSpec *spec = [[MimiTabBarSpec alloc] init];
		spec.frame = CGRectMake(bar.x, bar.y, bar.width, bar.height);
		spec.front = bar.front;
		spec.active = bar.active;
		spec.focused = bar.focused;
		spec.numbers = [NSMutableArray array];
		spec.pids = [NSMutableArray array];
		spec.titles = [NSMutableArray array];
		for (int at = bar.firstTab; at < bar.firstTab + bar.tabCount; at++) {
			[spec.numbers addObject:@(tabs[at].number)];
			[spec.pids addObject:@(tabs[at].pid)];
			[spec.titles addObject:[NSString stringWithUTF8String:tabs[at].title] ?: @""];
		}
		[specs addObject:spec];
	}

	dispatch_async(dispatch_get_main_queue(), ^{
		mimiSyncTabBars(specs, motion);
	});
}

void MimiStackbarsClear(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		for (MimiTabBar *bar in gBars)
			[bar hide];
		gBars = nil;
		mimiKeepBarNumbers();
	});
}
