package action

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	derrors "github.com/y3owk1n/mimi/internal/errors"
	"github.com/y3owk1n/mimi/internal/geometry"
)

// WindowFrame is one entry of apply_frames' payload: a window, by the number
// "mimi query windows" reported for it, and the frame to give it, in window
// coordinates. Animate, when the payload animates at all, excludes one
// window from the animation. It is placed at its frame as the others begin
// to move, for a window with no sensible starting position on screen.
type WindowFrame struct {
	Number  uint32 `json:"number"`
	Frame   Frame  `json:"frame"`
	Animate *bool  `json:"animate,omitempty"`
}

// Animation is how apply_frames moves the windows when it is asked to: over
// how long, in milliseconds, and along which curve, named as in Easings.
type Animation struct {
	DurationMS int    `json:"durationMs"`
	Easing     string `json:"easing"`
}

// Easings are the curves an Animation names, in the order native numbers
// them.
var Easings = []string{"linear", "ease-in", "ease-out", "ease-in-out"}

// MaxAnimationMS is the longest an animation may run. Past a second the
// windows are unusable for too long after every pass.
const MaxAnimationMS = 1000

// ApplyFramesArgs is apply_frames' typed payload: the frames to apply, in the
// order they are applied, and how to animate them, or nil to move them at
// once.
type ApplyFramesArgs struct {
	Frames    []WindowFrame `json:"frames"`
	Animation *Animation    `json:"animation,omitempty"`
}

// FrameStepper is what a Desktop offers when it can move windows a step at
// a time through their applications, which is how the animation moves
// them. A desktop that cannot moves the frames at once.
type FrameStepper interface {
	// StepWindowFrame writes one step of a window's frame. Unlike
	// SetWindowFrame it leaves the desktop's listing alone: a step is one
	// of a hundred a second.
	StepWindowFrame(id WindowID, frame geometry.Rect) error
	// FinishSteps runs once an application's windows have all landed, with
	// what the steps cost.
	FinishSteps(report StepReport)
	// SetEnhancedUI turns an application's enhanced accessibility interface
	// on or off, under which some applications animate every move they are
	// given. It reports whether the setting was on, and ok false when the
	// application has no such setting.
	SetEnhancedUI(pid int, enabled bool) (was bool, ok bool)
}

// StepReport is what one application's stepped animation cost: how many
// windows moved, how many frames were written over all of them, how long
// the whole took, the slowest single write, and how many writes failed.
type StepReport struct {
	Windows int
	Frames  int
	Elapsed time.Duration
	Slowest time.Duration
	Failed  int
}

// NewApplyFramesCommand builds apply_frames' command from the decoded
// payload, rejecting one the action would refuse.
func NewApplyFramesCommand(frames []WindowFrame) (Command, error) {
	args := ApplyFramesArgs{Frames: frames}

	err := validateApplyFramesArgs(args)
	if err != nil {
		return Command{}, err
	}

	return Command{Name: NameApplyFrames, ApplyFrames: args}, nil
}

// validateApplyFramesArgs is the one rule an apply_frames payload is held to,
// on both paths: at least one frame, every window named once, and every
// frame with a positive size. A window number of 0 is what a window without
// one reports, and names nothing.
func validateApplyFramesArgs(args ApplyFramesArgs) error {
	if len(args.Frames) == 0 {
		return derrors.New(derrors.CodeInvalidInput, "apply_frames needs at least one frame")
	}

	if args.Animation != nil {
		err := validateAnimation(*args.Animation)
		if err != nil {
			return err
		}
	}

	seen := make(map[uint32]struct{}, len(args.Frames))

	for index, entry := range args.Frames {
		if entry.Number == 0 {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"frames[%d]: window number is required",
				index,
			)
		}

		if _, dup := seen[entry.Number]; dup {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"frames[%d]: window %d is listed more than once",
				index,
				entry.Number,
			)
		}

		seen[entry.Number] = struct{}{}

		if entry.Frame.Width <= 0 || entry.Frame.Height <= 0 {
			return derrors.Newf(
				derrors.CodeInvalidInput,
				"frames[%d]: window %d needs a positive width and height",
				index,
				entry.Number,
			)
		}
	}

	return nil
}

// validateAnimation holds an Animation to a duration that is positive and
// bounded, and a curve that has a name.
func validateAnimation(animation Animation) error {
	if animation.DurationMS <= 0 || animation.DurationMS > MaxAnimationMS {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"animation.durationMs must be between 1 and %d",
			MaxAnimationMS,
		)
	}

	if !slices.Contains(Easings, animation.Easing) {
		return derrors.Newf(
			derrors.CodeInvalidInput,
			"animation.easing must be one of %s",
			strings.Join(Easings, ", "),
		)
	}

	return nil
}

// FocusWindowNumber gives keyboard focus to the window with the given
// number on the active space, the way a layout asks for it after moving
// focus along its own structure.
func (e *Executor) FocusWindowNumber(number uint32) error {
	focused, err := e.focusOnActiveSpace(number)
	if err != nil || focused {
		return err
	}

	return derrors.Newf(derrors.CodeActionFailed, "window %d is not on the active space", number)
}

// focusWindowNumberAnywhere is FocusWindowNumber reaching a window on another
// space too. It switches to that space the way focus_app does, then raises
// the window there. The tiling engine and focus follows mouse keep to
// FocusWindowNumber, since neither may switch spaces.
func (e *Executor) focusWindowNumberAnywhere(number uint32) error {
	focused, err := e.focusOnActiveSpace(number)
	if err != nil || focused {
		return err
	}

	index, err := e.spaceIndexOfWindow(number)
	if err != nil {
		return err
	}

	pid := e.desktop.WindowOwnerPID(number)
	if index == 0 || pid == 0 {
		return derrors.Newf(
			derrors.CodeActionFailed,
			"window %d is on no space mimi can switch to",
			number,
		)
	}

	switched, err := e.bringSpaceForward(index)
	if err != nil {
		return err
	}

	err = e.raiseWindow(pid, number)
	if err != nil {
		return derrors.Wrapf(err, derrors.CodeActionFailed, "failed to raise window")
	}

	if switched {
		e.desktop.RefreshWorkspaceTitle()
	}

	return nil
}

// focusOnActiveSpace focuses the window with this number when it is on the
// active space, and reports whether it was.
func (e *Executor) focusOnActiveSpace(number uint32) (bool, error) {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return false, err
	}

	windows, err := e.windowsNamed([]uint32{number})
	if err != nil {
		return false, err
	}

	for _, win := range windows {
		if win.Number == number {
			return true, e.activateWindow(win)
		}
	}

	return false, nil
}

// spaceIndexOfWindow is the 1-based index of the space the window with this
// number is on, or 0 when it is on every space or none.
func (e *Executor) spaceIndexOfWindow(number uint32) (int, error) {
	spaceID := e.desktop.WindowSpaceID(number)
	if spaceID == 0 {
		return 0, nil
	}

	spaces, err := e.desktop.Spaces()
	if err != nil {
		return 0, derrors.Wrapf(err, derrors.CodeActionFailed, "failed to list spaces")
	}

	for index, space := range spaces {
		if space.ID == spaceID {
			return index + 1, nil
		}
	}

	return 0, nil
}

// FocusWindowNumber focuses a window by number on the desktop mimi is
// running on.
func FocusWindowNumber(number uint32) error {
	return defaultExecutor.FocusWindowNumber(number)
}

// ApplyFrames moves and resizes several windows on the active space in one
// action. Every frame is attempted, in order, whatever happened to the ones
// before it: a layout is more useful mostly applied than abandoned at its
// first failure. The action fails when any frame did not land, naming each
// window it could not place and why.
func (e *Executor) ApplyFrames(args ApplyFramesArgs) error {
	err := e.desktop.EnsureAccessible()
	if err != nil {
		return err
	}

	numbers := make([]uint32, 0, len(args.Frames))
	for _, entry := range args.Frames {
		numbers = append(numbers, entry.Number)
	}

	windows, err := e.windowsNamed(numbers)
	if err != nil {
		return err
	}

	// With an animation, a desktop that can step frames moves the windows
	// in the background and returns as they set off; a later pass sends a
	// window still on its way on to its new frame. Any other desktop, and
	// a payload without an animation, moves the frames at once.
	if args.Animation != nil {
		if stepper, ok := e.desktop.(FrameStepper); ok {
			atOnce, animated := e.splitFrames(args.Frames, windows)
			failures, _ := e.writeFrames(atOnce, windows)
			failures = append(failures, e.animator().
				start(stepper, e.desktop, animated, windows, *args.Animation)...)

			return framesError(failures, len(args.Frames))
		}
	}

	failures, _ := e.writeFrames(args.Frames, windows)

	return framesError(failures, len(args.Frames))
}

// splitFrames separates the frames to write at once from the ones to animate.
// It writes at once a frame the payload leaves out of the animation. It does the
// same for a window whose application has not answered an earlier write. That
// write can still land, so the application has to get the new frame after it.
func (e *Executor) splitFrames(
	frames []WindowFrame,
	windows []Window,
) ([]WindowFrame, []WindowFrame) {
	var atOnce, animated []WindowFrame

	unanswered := make(map[uint32]bool)

	for _, win := range windows {
		unanswered[win.Number] = e.frameUnanswered(win)
	}

	for _, entry := range frames {
		if unanswered[entry.Number] || (entry.Animate != nil && !*entry.Animate) {
			atOnce = append(atOnce, entry)
		} else {
			animated = append(animated, entry)
		}
	}

	return atOnce, animated
}

// WaitForFrames blocks until every window an animated apply_frames set
// moving has landed, or timeout passes. It reports when the last one
// landed, and whether every one has. A timeout of 0 asks without waiting.
// With no animation run yet, it reports the zero time as landed.
func (e *Executor) WaitForFrames(timeout time.Duration) (time.Time, bool) {
	e.animationMu.Lock()
	animation := e.animation
	e.animationMu.Unlock()

	if animation == nil {
		return time.Time{}, true
	}

	return animation.wait(timeout)
}

// WaitForFrames is Executor.WaitForFrames on the desktop mimi is running
// on.
func WaitForFrames(timeout time.Duration) (time.Time, bool) {
	return defaultExecutor.WaitForFrames(timeout)
}

// framesError is apply_frames' error for the frames that did not land, nil
// when every one did.
func framesError(failures []string, total int) error {
	if len(failures) == 0 {
		return nil
	}

	return derrors.Newf(
		derrors.CodeActionFailed,
		"%d of %d frames not applied: %s",
		len(failures),
		total,
		strings.Join(failures, "; "),
	)
}

// windowsNamed is the focusable windows, from the desktop's recent
// enumeration when it has every number asked for, else enumerated afresh.
func (e *Executor) windowsNamed(numbers []uint32) ([]Window, error) {
	known := e.desktop.KnownWindows()
	if len(known) > 0 {
		seen := make(map[uint32]bool, len(known))
		for _, win := range known {
			seen[win.Number] = true
		}

		complete := true
		for _, number := range numbers {
			if !seen[number] {
				complete = false

				break
			}
		}

		if complete {
			return known, nil
		}
	}

	windows, _, err := e.desktop.FocusableWindows()
	if err != nil {
		return nil, derrors.Wrapf(err, derrors.CodeActionFailed, "failed to get focusable windows")
	}

	return windows, nil
}

// writeFrames writes every frame, one goroutine per owning application. A
// write is a synchronous round trip into the application, some ten
// milliseconds for a heavy one, and writes to different applications do not
// wait on each other, so a layout takes as long as its slowest application
// rather than the sum. Writes to one application stay in payload order, on
// one goroutine, since an application may apply concurrent requests out of
// order. It skips a window the desktop already has at its frame.
// The failures come back in payload order, and the dropped windows are the
// ones whose frame did not land.
func (e *Executor) writeFrames(frames []WindowFrame, windows []Window) ([]string, []uint32) {
	byNumber := make(map[uint32]Window, len(windows))
	for _, win := range windows {
		byNumber[win.Number] = win
	}

	// messages holds each frame's failure in payload order, empty for one
	// that landed. errs is what the writers report, one slot each, so they
	// share nothing.
	messages := make([]string, len(frames))
	errs := make([]error, len(frames))
	groups := make(map[int][]int)

	for index, entry := range frames {
		win, ok := byNumber[entry.Number]
		if !ok {
			messages[index] = fmt.Sprintf("window %d is not on the active space", entry.Number)

			continue
		}

		groups[win.PID] = append(groups[win.PID], index)
	}

	var writers sync.WaitGroup

	for pid, indexes := range groups {
		writers.Go(func() {
			windowIDs := make([]WindowID, len(indexes))
			rects := make([]geometry.Rect, len(indexes))

			for at, index := range indexes {
				windowIDs[at] = byNumber[frames[index].Number].ID
				rects[at] = rectOfFrame(frames[index].Frame)
			}

			for at, err := range e.writeToApp(pid, windowIDs, rects) {
				errs[indexes[at]] = err
			}
		})
	}

	writers.Wait()

	return collectFailures(frames, messages, errs)
}

// enhancedUIOff switches off the enhanced accessibility interface of the
// application with this pid, when the desktop can. It returns a function that
// switches the interface back on, which does nothing when it was already off.
// Under that interface some applications animate every move they are given.
// They apply a write that arrives during that animation to the old frame, and
// the window loses its size or position.
func enhancedUIOff(desktop Desktop, pid int) func() {
	stepper, ok := desktop.(FrameStepper)
	if !ok {
		return func() {}
	}

	if was, ok := stepper.SetEnhancedUI(pid, false); !ok || !was {
		return func() {}
	}

	return func() { stepper.SetEnhancedUI(pid, true) }
}

// inPlace reports whether the desktop already has window id at frame. A layout
// that moves one window returns the rest where they are, and writing those
// costs a round trip into each application to change nothing.
func (e *Executor) inPlace(id WindowID, frame geometry.Rect) bool {
	current, err := e.desktop.WindowFrame(id)
	if err != nil {
		return false
	}

	return sameLength(current.X, frame.X) && sameLength(current.Y, frame.Y) &&
		sameLength(current.W, frame.W) && sameLength(current.H, frame.H)
}

// collectFailures turns the per-frame messages and errors of a write into
// the failures to report, in payload order, and the windows whose frames did
// not land.
func collectFailures(frames []WindowFrame, messages []string, errs []error) ([]string, []uint32) {
	var (
		failures []string
		dropped  []uint32
	)

	for index, entry := range frames {
		if errs[index] != nil {
			dropped = append(dropped, entry.Number)
			messages[index] = fmt.Sprintf(
				"window %d: %s",
				entry.Number,
				derrors.Message(errs[index]),
			)
		}

		if messages[index] != "" {
			failures = append(failures, messages[index])
		}
	}

	return failures, dropped
}
