#ifndef MIMI_OVERLAY_H
#define MIMI_OVERLAY_H

#import <Cocoa/Cocoa.h>

/// A rect in window coordinates (y down from the top of the main display) as
/// AppKit places windows.
NSRect MimiCocoaRect(CGRect rect);

/// A rounded rectangle that stretches to any size. A blur of what is behind
/// its window ignores the corners of its layer, so it needs this mask.
NSImage *MimiRoundedMask(double radius);

#endif  // MIMI_OVERLAY_H
