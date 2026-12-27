#ifndef MIMI_DROPZONE_H
#define MIMI_DROPZONE_H

#import "border.h"

/// How the drop zone is drawn: the fill, the outline and its width, and the
/// corner radius, all in points. A negative radius follows the corner of
/// window. The zone is drawn right behind window, and with blur set it blurs
/// what is behind it.
typedef struct {
	MimiColor fill;
	MimiColor outline;
	double width;
	double radius;
	uint32_t window;
	int blur;
} MimiDropzoneStyle;

/// Show the drop zone over the given frame, in window coordinates (y down
/// from the top of the main display), or move it there when it is shown.
void MimiDropzoneShow(const MimiDropzoneStyle *style, double x, double y, double w, double h);
/// Take the drop zone off screen, the target mark with it.
void MimiDropzoneHide(void);
/// Mark the window a drop would act on, over its frame in window
/// coordinates, in the zone's window. Show the zone first.
void MimiDropzoneShowTarget(const MimiDropzoneStyle *style, double x, double y, double w, double h);
/// Take the target mark down and leave the zone up.
void MimiDropzoneHideTarget(void);
/// Whether the left mouse button is down right now.
int MimiLeftMouseButtonDown(void);
/// How many seconds ago the left mouse button last came up.
double MimiSecondsSinceLeftMouseUp(void);
/// The modifier keys held right now, as CGEventFlags bits, on the keyboard
/// or posted by another process.
unsigned long long MimiModifierFlags(void);

#endif  // MIMI_DROPZONE_H
