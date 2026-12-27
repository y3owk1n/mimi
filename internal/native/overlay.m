#import "overlay.h"

NSRect MimiCocoaRect(CGRect rect) {
	double primaryHeight = CGDisplayBounds(CGMainDisplayID()).size.height;
	return NSMakeRect(
	    rect.origin.x, primaryHeight - rect.origin.y - rect.size.height, rect.size.width, rect.size.height);
}

NSImage *MimiRoundedMask(double radius) {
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
