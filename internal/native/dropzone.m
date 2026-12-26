#import "dropzone.h"

#import "mimi.h"

#import <Cocoa/Cocoa.h>
#import <QuartzCore/QuartzCore.h>

// The drop zone is one transparent window the size of the display the
// dragged window is over, right behind that window. At the bottom it blurs
// what is behind it. Over the blur, a rounded layer slides to wherever the
// layout says the window would land, and a second one marks the window a drop
// acts on. Every call goes to the main thread, where the daemon runs its
// application loop.

static NSWindow *gZone;
static NSVisualEffectView *gBlur;
static CALayer *gShape;
static CALayer *gTarget;

// Whether the zone is up. Its window stays visible while it fades out, so
// the window cannot say.
static BOOL gUp;

// Counts shows and hides, so a fade out that a new show overtook does not
// take the window down.
static NSUInteger gTurn;

static const NSTimeInterval kMimiDropzoneFade = 0.15;
static const NSTimeInterval kMimiDropzoneSlide = 0.2;

// The corner radius when the window's own cannot be read.
static const double kMimiDropzoneFallbackRadius = 12;

static NSRect mimiDropzoneCocoaRect(CGRect rect) {
	double primaryHeight = CGDisplayBounds(CGMainDisplayID()).size.height;
	return NSMakeRect(
	    rect.origin.x, primaryHeight - rect.origin.y - rect.size.height, rect.size.width, rect.size.height);
}

static NSWindow *mimiDropzoneWindow(void) {
	if (gZone) {
		return gZone;
	}
	NSWindow *zone = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1, 1)
	                                             styleMask:NSWindowStyleMaskBorderless
	                                               backing:NSBackingStoreBuffered
	                                                 defer:NO];
	zone.opaque = NO;
	zone.backgroundColor = [NSColor clearColor];
	zone.hasShadow = NO;
	zone.ignoresMouseEvents = YES;
	zone.releasedWhenClosed = NO;
	zone.animationBehavior = NSWindowAnimationBehaviorNone;
	zone.collectionBehavior = NSWindowCollectionBehaviorStationary | NSWindowCollectionBehaviorIgnoresCycle |
	                          NSWindowCollectionBehaviorCanJoinAllSpaces;
	zone.alphaValue = 0;
	NSVisualEffectView *blur = [[NSVisualEffectView alloc] initWithFrame:NSZeroRect];
	blur.blendingMode = NSVisualEffectBlendingModeBehindWindow;
	blur.material = NSVisualEffectMaterialHUDWindow;
	// The zone is never the key window, whose blur is the only one drawn
	// by default.
	blur.state = NSVisualEffectStateActive;
	[zone.contentView addSubview:blur];
	gBlur = blur;
	NSView *marks = [[NSView alloc] initWithFrame:zone.contentView.bounds];
	marks.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	marks.wantsLayer = YES;
	[zone.contentView addSubview:marks];
	CALayer *shape = [CALayer layer];
	shape.anchorPoint = CGPointZero;
	[marks.layer addSublayer:shape];
	gShape = shape;
	CALayer *target = [CALayer layer];
	target.anchorPoint = CGPointZero;
	target.hidden = YES;
	[marks.layer addSublayer:target];
	gTarget = target;
	gZone = zone;
	return zone;
}

static double mimiDropzoneRadius(const MimiDropzoneStyle *style) {
	if (style->radius >= 0)
		return style->radius;
	double radius = MimiWindowRadius(style->window);
	return radius >= 0 ? radius : kMimiDropzoneFallbackRadius;
}

// mimiDropzoneLocal is a frame in the zone window's own coordinates.
static CGRect mimiDropzoneLocal(CGRect frame) {
	NSPoint origin = gZone.frame.origin;
	return CGRectOffset(mimiDropzoneCocoaRect(frame), -origin.x, -origin.y);
}

// mimiDropzoneStyleLayer gives a layer the frame and look of one mark,
// sliding it there when it is up.
static void mimiDropzoneStyleLayer(
    CALayer *layer, const MimiDropzoneStyle *style, double radius, CGRect frame, BOOL slide) {
	[CATransaction begin];
	[CATransaction setDisableActions:!slide];
	[CATransaction setAnimationDuration:kMimiDropzoneSlide];
	[CATransaction setAnimationTimingFunction:[CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut]];
	layer.frame = mimiDropzoneLocal(frame);
	layer.cornerRadius = radius;
	layer.borderWidth = style->width;
	CGColorRef fill = MimiCreateColor(style->fill);
	CGColorRef outline = MimiCreateColor(style->outline);
	layer.backgroundColor = fill;
	layer.borderColor = outline;
	CGColorRelease(fill);
	CGColorRelease(outline);
	[CATransaction commit];
}

// mimiDropzoneMask is a rounded rectangle that stretches to any size, since
// a blur of what is behind the window ignores the corners of its layer.
static NSImage *mimiDropzoneMask(double radius) {
	double side = 2 * radius + 1;
	NSImage *mask = [NSImage imageWithSize:NSMakeSize(side, side)
	                               flipped:NO
	                        drawingHandler:^BOOL(NSRect rect) {
		                        [[NSBezierPath bezierPathWithRoundedRect:rect xRadius:radius yRadius:radius] fill];
		                        return YES;
	                        }];
	mask.capInsets = NSEdgeInsetsMake(radius, radius, radius, radius);
	mask.resizingMode = NSImageResizingModeStretch;
	return mask;
}

// mimiDropzoneMoveBlur puts the blur under the zone, moving as the zone does.
static void mimiDropzoneMoveBlur(const MimiDropzoneStyle *style, double radius, CGRect frame, BOOL slide) {
	static double masked = -1;
	gBlur.hidden = !style->blur || [NSWorkspace sharedWorkspace].accessibilityDisplayShouldReduceTransparency;
	if (radius != masked) {
		gBlur.maskImage = mimiDropzoneMask(radius);
		masked = radius;
	}
	CGRect local = mimiDropzoneLocal(frame);
	[NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
		context.duration = slide ? kMimiDropzoneSlide : 0;
		context.timingFunction = [CAMediaTimingFunction functionWithName:kCAMediaTimingFunctionEaseOut];
		gBlur.animator.frame = local;
	}];
}

static void mimiDropzoneFadeTo(double alpha, void (^done)(void)) {
	NSUInteger turn = ++gTurn;
	[NSAnimationContext
	    runAnimationGroup:^(NSAnimationContext *context) {
		    context.duration = kMimiDropzoneFade;
		    gZone.animator.alphaValue = alpha;
	    }
	    completionHandler:^{
		    if (done && turn == gTurn)
			    done();
	    }];
}

void MimiDropzoneShow(const MimiDropzoneStyle *style, double x, double y, double w, double h) {
	MimiDropzoneStyle copy = *style;
	CGRect frame = CGRectMake(x, y, w, h);
	dispatch_async(dispatch_get_main_queue(), ^{
		NSWindow *zone = mimiDropzoneWindow();
		CGDirectDisplayID display = CGMainDisplayID();
		uint32_t count = 0;
		CGGetDisplaysWithPoint(CGPointMake(CGRectGetMidX(frame), CGRectGetMidY(frame)), 1, &display, &count);
		CGRect bounds = CGDisplayBounds(display);
		BOOL shown = gUp;
		if (!shown || !NSEqualRects(zone.frame, mimiDropzoneCocoaRect(bounds))) {
			[zone setFrame:mimiDropzoneCocoaRect(bounds) display:NO];
		}
		// The zone jumps to the first frame and slides to the ones after,
		// unless Reduce Motion is on.
		BOOL slide = shown && !MimiReduceMotion();
		double radius = mimiDropzoneRadius(&copy);
		mimiDropzoneMoveBlur(&copy, radius, frame, slide);
		mimiDropzoneStyleLayer(gShape, &copy, radius, frame, slide);
		// The dragged window can change while the zone is up.
		static uint32_t behind;
		if (!shown || copy.window != behind) {
			[zone orderWindow:NSWindowBelow relativeTo:copy.window];
			behind = copy.window;
		}
		if (!shown) {
			gUp = YES;
			mimiDropzoneFadeTo(1, nil);
		}
	});
}

void MimiDropzoneShowTarget(const MimiDropzoneStyle *style, double x, double y, double w, double h) {
	MimiDropzoneStyle copy = *style;
	CGRect frame = CGRectMake(x, y, w, h);
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!gZone) {
			return;
		}
		BOOL shown = !gTarget.hidden;
		mimiDropzoneStyleLayer(gTarget, &copy, mimiDropzoneRadius(&copy), frame, shown && !MimiReduceMotion());
		gTarget.hidden = NO;
	});
}

void MimiDropzoneHideTarget(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (gTarget) {
			gTarget.hidden = YES;
		}
	});
}

void MimiDropzoneHide(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		if (!gUp) {
			return;
		}
		gUp = NO;
		mimiDropzoneFadeTo(0, ^{
			[gZone orderOut:nil];
			gTarget.hidden = YES;
		});
	});
}

int MimiLeftMouseButtonDown(void) {
	return CGEventSourceButtonState(kCGEventSourceStateCombinedSessionState, kCGMouseButtonLeft) ? 1 : 0;
}

unsigned long long MimiModifierFlags(void) {
	// The hardware state reads the keyboard. The session state adds keys
	// other processes post, and an event posted without flags clears it.
	// Reading both keeps a key held on the keyboard whatever else is posted.
	return (unsigned long long)(CGEventSourceFlagsState(kCGEventSourceStateHIDSystemState) |
	                            CGEventSourceFlagsState(kCGEventSourceStateCombinedSessionState));
}
