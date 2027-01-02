#ifndef ACCESSIBILITY_H
#define ACCESSIBILITY_H

#import <ApplicationServices/ApplicationServices.h>
#import <Foundation/Foundation.h>

#pragma mark - Element Functions

void *MimiGetFocusedApplication(void);
void MimiRetainElement(void *element);
void MimiReleaseElement(void *element);
int MimiAreElementsEqual(void *element1, void *element2);
bool MimiAXIsRealWindow(AXUIElementRef element, AXUIElementRef appElement);
/// MimiAXIsRealWindow, which sets answered to false when the application did
/// not answer in time.
bool MimiAXReadRealWindow(AXUIElementRef element, AXUIElementRef appElement, bool *answered);
/// Whether the window has the standard subrole. An application's palettes and
/// panels have another one, and a browser's picture in picture video has this.
bool MimiAXIsStandardWindow(AXUIElementRef window);

#pragma mark - Window Functions

void **MimiGetAllFocusableWindowsOnActiveSpaceWithFocused(int *count, int *focusedIndex);
void *MimiGetFrontmostWindow(void);
/// The pid of the application in front, or 0 when there is none. The window
/// server answers, so an application that is not responding does not delay it.
/// Accessibility answers when the window server does not.
int MimiFrontmostPid(void);
/// The number of the window the application says has its focus, or 0 when that
/// is no standard window. It waits up to 100 ms for each answer.
uint32_t MimiFocusedStandardWindow(int pid);
/// Activate a window's application and focus the window. A newer focus stops an
/// older one that is still waiting for its application, which then returns 1.
int MimiActivateWindow(void *window);
/// Start a focus that takes several calls, and return its turn.
uint64_t MimiBeginActivation(void);
/// Whether a newer focus has started since the one with this turn.
bool MimiActivationReplaced(uint64_t turn);
/// MimiActivateWindow as part of the focus with this turn.
int MimiActivateWindowInTurn(void *window, uint64_t turn);
/// Return the process identifier of the application owning the window, or 0.
int MimiGetWindowPID(void *window);
/// Return 0 when the window is not a real top-level one. Return 1 when it is, or
/// 2 when it also has the standard subrole. MimiAXIsRealWindow decides what is
/// real.
int MimiWindowIsReal(void *window);
/// Return the window server's number for the window, or 0 when it has none.
uint32_t MimiGetWindowNumber(void *window);
/// Copy the window's title as a UTF-8 string the caller frees, or NULL when
/// the window has none or it cannot be read. gone is set when the element
/// refers to no window any more.
char *MimiCopyWindowTitle(void *window, bool *gone);
/// Press the window's close button. Returns 1 when the press was accepted.
int MimiCloseWindow(void *window);
/// Minimize the window to the Dock, or restore it. Returns 1 on success.
int MimiSetWindowMinimized(void *window, int minimized);
/// Whether the window is minimized: 1, 0, -1 when unreadable, or -2 when the
/// application did not answer in time.
int MimiWindowIsMinimized(void *window);
/// Whether the window is in native full screen: 1, 0, or -1 when unreadable.
int MimiWindowIsFullScreen(void *window);
/// Put the window into native full screen, or take it out. Returns 1 on
/// success.
int MimiSetWindowFullScreen(void *window, int fullScreen);

#pragma mark - Application Functions

/// One window of an application as the window server lists it.
typedef struct {
	/// The window server's number for the window.
	uint32_t number;
	/// The space the window is on, or 0 when it is on every space or none.
	uint64_t space;
} MimiAppWindow;

/// Resolve a running application by bundle identifier or localized name
/// (case-insensitive). Returns its pid, or 0 when nothing running matches.
int MimiFindApplication(const char *query);
/// Copy the pids of every running application with the regular activation
/// policy that owns a window, in no particular order. Sets *count; the
/// caller frees the array. NULL when there are none.
int *MimiCopyRegularApplicationPIDs(int *count);
/// Copy a running application's localized name as a UTF-8 string the caller
/// frees, or NULL when no application has that pid.
char *MimiCopyApplicationName(int pid);
/// Copy a running application's bundle identifier as a UTF-8 string the
/// caller frees, or NULL when no application has that pid or it has none.
char *MimiCopyApplicationBundleID(int pid);
/// Copy the numbers of every real, unminimized window on the given spaces
/// (an array of space ids), whoever owns them, as an array of NSNumber in
/// the window server's order. With radii given, it is set to a parallel
/// array of each window's corner radius in points, or -1 where the window
/// server does not say (before macOS 26). The caller releases both.
CFArrayRef MimiCopyRealWindowsOnSpaces(CFArrayRef spaceIDs, CFArrayRef *radii);
/// The corner radius of a window in points, or -1 when the window server
/// does not say (before macOS 26, or no such window).
double MimiWindowRadius(uint32_t number);
/// Read the smallest size the application allows each of count windows, as
/// the window server knows it. sizes gets a width and a height in points per
/// window, 0 where the window server does not say.
void MimiReadMinSizes(const uint32_t *numbers, int count, double *sizes);
/// Turn an application's AXEnhancedUserInterface on or off, under which some
/// applications animate every move they are given. Returns whether it was
/// on, or -1 when the application has no such setting.
int MimiSetEnhancedUserInterface(int pid, int enabled);
/// Copy an application's real, unminimized windows on every space, front to
/// back. Sets *count; the caller frees the array. Auxiliary windows (popovers,
/// sheets, tab previews) are left out.
MimiAppWindow *MimiCopyApplicationWindows(int pid, int *count);
/// Bring one of an application's windows to the front by number. The window
/// has to be on the active space, which is when Accessibility lists it.
int MimiRaiseWindowNumber(int pid, uint32_t number);
/// Reopen an application as a Dock click would. An application with no window
/// opens one and comes to the front.
int MimiReopenApplication(int pid);
/// Hide an application. Returns 0 when it is not running.
int MimiHideApplication(int pid);
/// Put every window of an application on every space, and its new ones too.
int MimiShowOnEverySpace(int pid);

#pragma mark - Screen Functions

/// Whether Reduce Motion is on in System Settings.
bool MimiReduceMotion(void);
/// Whether Increase Contrast is on in System Settings.
bool MimiIncreaseContrast(void);

/// Doubles per display in MimiCopyScreenFrames' result.
#define MIMI_SCREEN_DOUBLES 9

/// Whether Mission Control or App Expose is up on any display.
bool MimiIsMissionControlActive(void);
/// Copy every connected display as nine doubles each: the CGDirectDisplayID,
/// then the frame and the visible frame as x, y, w, h in NSScreen coordinates.
/// Sets *count; the caller frees the result. NULL when there are none.
double *MimiCopyScreenFrames(int *count);

#pragma mark - Window Frame Functions

double *MimiGetWindowFrame(void *window);
bool MimiGetWindowServerFrame(uint32_t number, double *result);
/// Move and resize the window. Returns 1 on success, 0 when the application
/// refused, or -1 when it did not answer in time and may still apply it.
int MimiSetWindowFrame(void *window, double x, double y, double w, double h);
/// Move the window. Returns what MimiSetWindowFrame returns.
int MimiSetWindowPosition(void *window, double x, double y);

/// Doubles per window in MimiCopyWindowList's result: number, x, y, width,
/// height, whether the window server named it, owner pid, layer, whether
/// the owner is a regular, visible application, and alpha.
#define MIMI_WINDOW_DOUBLES 10

/// Every window as the window server lists it, front to back, on screen only
/// or on every space, with its name in *names when Screen Recording is
/// granted. The caller frees the rows and each name.
double *MimiCopyWindowList(int onScreenOnly, int *count, char ***names);

/// An application's windows as Accessibility lists them, each with its
/// window server number, for the ones that have one. *windows has 0 for a window
/// that is no real top-level one, 1 for a real one, and 2 for a real one with
/// the standard subrole. The caller releases each element and frees the arrays.
void **MimiCopyApplicationWindowElements(int pid, int *count, unsigned int **numbers, int **windows, bool *answered);

#pragma mark - Tiling Margins

bool MimiTiledWindowMarginsEnabled(void);
double MimiTiledWindowMarginSize(void);

#pragma mark - Space Functions

int MimiCountMissionControlSpaces(void);
uint64_t MimiMissionControlSpaceID(int index);

/// One Mission Control space as the window server lists it.
typedef struct {
	/// The window server's identifier for the space.
	uint64_t id;
	/// The display the space belongs to, or 0 when displays share their
	/// spaces or it cannot be resolved.
	uint32_t display;
	/// Whether the space is a full-screen application space.
	int fullScreen;
	/// Whether the space is the one in front on its display.
	int current;
} MimiSpace;

/// Copy every Mission Control space in Mission Control order, display by
/// display. Sets *count; the caller frees the array. NULL when there are none.
MimiSpace *MimiCopySpaces(int *count);
/// The space a window is on, or 0 when it is on every space or none.
uint64_t MimiSpaceForWindowNumber(uint32_t number);
/// The pid of the application that owns the window with this number, on any
/// space, or 0 when no window has it.
int MimiWindowOwnerPID(uint32_t number);
/// Copy the numbers of every real, unminimized window on one space, in the
/// window server's order. Sets *count; the caller frees the array. NULL when
/// there are none.
uint32_t *MimiCopyRealWindowNumbersOnSpace(uint64_t sid, int *count);
uint32_t MimiSpaceDisplayID(uint64_t sid);
/// The space ID you are on: the one in front on the display holding the
/// active menu bar, which follows keyboard focus, or 0.
uint64_t MimiActiveSpaceID(void);
/// The space ID in front on the given display, or 0.
uint64_t MimiDisplayActiveSpaceID(uint32_t did);
int MimiDisplaySpaceIsFullScreen(uint32_t did);
/// What MimiFocusSpaceUsingGesture returns when it cannot find the space in
/// front and the target among one display's spaces. It posts no swipe then.
#define kMimiSpaceGestureUnresolved (-1)
/// Post the swipes that bring space new_sid in front on display new_did. With
/// the left mouse button down and the pointer on that display, press the
/// space's Switch to Desktop N shortcut instead.
/// Returns 1 once posted, 0 when it could not create an event, or
/// kMimiSpaceGestureUnresolved.
int MimiFocusSpaceUsingGesture(uint32_t new_did, uint64_t new_sid);
/// 1 when "Displays have separate Spaces" is off, so every display shares one
/// set of spaces.
int MimiSpacesSpanDisplays(void);

/// How a move to a space ended.
typedef enum {
	MimiMoveFailed = 0,
	MimiMoveDone = 1,
	/// The window is on the space, but the display did not come back from
	/// it. Only a move without stay reports this.
	MimiMoveDisplayNotBack = 2,
} MimiMoveResult;

/// Move a window to a space. With stay set the display may be left on the
/// target space, which a caller that follows the window wants. Returns a
/// MimiMoveResult.
int MimiMoveWindowToSpace(void *windowElement, uint64_t spaceID, int stay);
/// Move a window to a space by its window server number, as
/// MimiMoveWindowToSpace does.
int MimiMoveWindowNumberToSpace(uint32_t number, uint64_t spaceID, int stay);
/// Move every window of an application, minimized ones and ones on other
/// spaces included, to a space at once. The display stays where it is.
/// Returns 1 once they are all there.
int MimiMoveApplicationToSpace(int pid, uint64_t spaceID);
/// Make the Dock let go of any window it holds for a carry.
void MimiEndDockWindowCarry(void);
uint32_t MimiCursorDisplayID(void);
void MimiActivateDisplay(uint32_t did);

#endif  // ACCESSIBILITY_H
