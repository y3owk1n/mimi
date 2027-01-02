#ifndef MIMI_BORDER_H
#define MIMI_BORDER_H

#import <CoreGraphics/CoreGraphics.h>
#import <Foundation/Foundation.h>

/// A colour, each channel 0 to 1. With accent set it is the accent colour at
/// alpha, and MimiResolveColor fills in the other channels.
typedef struct {
	double red;
	double green;
	double blue;
	double alpha;
	int accent;
} MimiColor;

/// The colour to draw now: color itself, or the accent colour as System
/// Settings has it.
MimiColor MimiResolveColor(MimiColor color);
/// The same as a CGColor. The caller releases it.
CGColorRef MimiCreateColor(MimiColor color);
/// MimiCreateColor for a border or an outline. With Increase Contrast on it is
/// solid, unless it is fully transparent. The caller releases it.
CGColorRef MimiCreateLineColor(MimiColor color);

/// How borders are drawn: how wide, whether the ring sits inside the
/// window's edge rather than around it, whether a window alone on its space
/// goes without one, the radius of the window's corner the border follows,
/// or -1 to follow each window's own corner as the window server reports
/// it, and the colour for the focused window and for every other.
typedef struct {
	double width;
	int inside;
	int hideWhenSingle;
	double radius;
	MimiColor active;
	MimiColor inactive;
} MimiBorderStyle;

/// Draw borders with the given style from now on, restyling the borders
/// already on screen. Borders are drawn for every real window on the spaces
/// in front. An outside border sits under the window it belongs to, so
/// nothing draws over another application's content. An inside border sits
/// right over it and covers only the window's own edge.
void MimiBordersSetStyle(const MimiBorderStyle *style);

/// Bring the borders up to date with the windows: add one for a window
/// without, move one whose window moved, drop one whose window is gone.
/// With refocus set, find the focused window first. A drag leaves focus
/// where it was, so a caller reporting one leaves it unset. Calls made before
/// the last one has run are folded into it.
void MimiBordersSync(int refocus);

/// Set the window on top that has the focus, or 0 when another window has it.
/// Later syncs use it. A sync runs on the main thread and must not wait for an
/// application, so the caller finds the window.
void MimiBordersSetFocusedOnTop(uint32_t number);

/// Take every border off the screen and draw none until the next
/// MimiBordersSetStyle.
void MimiBordersClear(void);

/// A ring path width wide for a window of size whose corners are rounded by
/// radius, with its origin at zero. Outside, the rect is the window's grown
/// by width on every side, rounded by radius plus width, with the window's
/// own rect cut out. Inside, the rect is the window's own, with the rect
/// width in from its edge cut out. The caller releases it.
CGPathRef MimiBorderRingPath(CGSize size, double width, double radius, int inside);

#endif  // MIMI_BORDER_H
