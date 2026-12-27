#ifndef MIMI_STACKBAR_H
#define MIMI_STACKBAR_H

#include <stdbool.h>
#include <stdint.h>

/// One window in a stack, as its tab shows it.
typedef struct {
	uint32_t number;
	int pid;
	/// UTF-8.
	const char *title;
} MimiStackTab;

/// One tab bar: its frame in window coordinates (y down from the top of the
/// main display), the window in front, and its run of the tabs array.
typedef struct {
	double x;
	double y;
	double width;
	double height;
	uint32_t front;
	int firstTab;
	int tabCount;
	/// The tab of the window in front, counting from 0.
	int active;
	/// Whether the window in front has keyboard focus.
	bool focused;
} MimiStackbar;

/// What the user asked of a tab. goStackTabEvent carries it to Go, which has
/// the same values.
enum {
	MimiStackTabChosen,
	MimiStackTabClosed,
	MimiStackTabOthersClosed,
	MimiStackTabMinimized,
	MimiStackTabMovedOut,
	/// Dragged outside every bar, and back over one or canceled.
	MimiStackTabHeld,
	MimiStackTabReleased,
	MimiStackTabDropped,
};

/// How a bar already up moves to a new frame: for how many seconds, 0 to jump,
/// and the control points of the timing curve.
typedef struct {
	double duration;
	double x1;
	double y1;
	double x2;
	double y2;
} MimiStackbarMotion;

/// Show exactly these tab bars on the spaces in front, and take any other one
/// there down. Bars on other spaces stay for when the user comes back. Copies
/// everything it is given before it returns.
void MimiStackbarsSync(const MimiStackbar *bars, int count, const MimiStackTab *tabs, MimiStackbarMotion motion);

/// Take every tab bar down, on every space.
void MimiStackbarsClear(void);

/// Whether window number is one of the tab bars. Safe from any thread.
bool MimiIsStackbar(uint32_t number);

#endif  // MIMI_STACKBAR_H
