package tiling

import (
	"maps"
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
	derrors "github.com/y3owk1n/mimi/internal/errors"
)

// Stacker draws the stacks a layout named, and says how much of their frame
// it needs to do it.
type Stacker interface {
	// Reserve is the height at the top of a stack's frame the drawing needs.
	// The engine takes it out of the frame every member is given, so the
	// whole stack stays inside the area the layout set aside for it.
	Reserve(stack PlacedStack) float64
	// Show draws exactly these stacks and no others, each with the whole
	// frame the layout gave it. animation is how the pass moves the windows,
	// nil for at once.
	Show(stacks []PlacedStack, animation *action.Animation)
	// Clear takes every stack off screen, the ones on other spaces too, which
	// Show leaves there.
	Clear()
}

// SetStacks names what draws the stacks a layout names. The daemon hands in
// the mark. A CLI engine hands in nothing, because nothing it drew would
// outlive the process.
func (e *Engine) SetStacks(stacker Stacker) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.stacker = stacker
}

// stackNeeds is how many windows make a stack. One window in a place of its
// own is what every layout does with every window, and marking that would
// mark the whole desktop.
const stackNeeds = 2

// keepStacks records the stacks this run named, for the display it was for.
//
// A stack is dropped rather than kept when it names fewer than two windows, or
// when its windows do not all have the same frame this run. One the layout
// gave no frame would leave a tab for a window that is somewhere else, and so
// would one maximized over the others. The frames of a dropped stack still
// apply. The caller holds the lock.
func (e *Engine) keepStacks(input Input, frames []action.WindowFrame, stacks []Stack) {
	placed := make(map[uint32]action.Frame, len(frames))
	for _, frame := range frames {
		placed[frame.Number] = frame.Frame
	}

	kept := make([]PlacedStack, 0, len(stacks))

	for _, stack := range stacks {
		if len(stack.Windows) < stackNeeds {
			e.logger.Debugw("stack ignored, fewer than two windows", "windows", len(stack.Windows))

			continue
		}

		if !shareFrame(stack, placed) {
			e.logger.Debugw(
				"stack ignored, its windows do not share a frame",
				"windows",
				len(stack.Windows),
			)

			continue
		}

		kept = append(kept, PlacedStack{
			Stack:   stack,
			Frame:   placed[stack.Windows[0]],
			Members: membersOf(stack, input.Windows),
		})
	}

	if len(kept) == 0 {
		delete(e.stacks, input.Display.ID)

		return
	}

	e.stacks[input.Display.ID] = kept
}

// shareFrame reports whether every window in the stack has the same frame.
func shareFrame(stack Stack, placed map[uint32]action.Frame) bool {
	first, ok := placed[stack.Windows[0]]

	return ok && !slices.ContainsFunc(stack.Windows, func(number uint32) bool {
		frame, ok := placed[number]

		return !ok || !nearFrame(frame, first, samePoint)
	})
}

// membersOf is the stack's windows as the pass read them. One the layout made
// up has a number and nothing else.
func membersOf(stack Stack, windows []action.WindowEntry) []StackMember {
	members := make([]StackMember, len(stack.Windows))

	for index, number := range stack.Windows {
		members[index].Number = number

		at := slices.IndexFunc(windows, func(win action.WindowEntry) bool {
			return win.Number == number
		})
		if at >= 0 {
			win := windows[at]
			members[index].PID, members[index].App, members[index].Title = win.PID, win.App, win.Title
		}
	}

	return members
}

// reserveForStacks takes the room the drawing needs off the top of the frame
// every window in a stack is given, in place, and keeps how much it took. A
// window that gets no frame is in no stack, so nothing is kept for it.
//
// The layout did not know of a bar that is new or taller. When one leaves a
// window less than its minimum height, the engine asks for another pass, whose
// input has the bar in that minimum.
//
// The frame a layout returns is the whole of the space it set aside, so
// nothing can be drawn outside it without landing on a neighbor or off the
// screen. The caller holds the lock.
func (e *Engine) reserveForStacks(inputs []Input, frames []action.WindowFrame) {
	reserved := map[uint32]float64{}

	if e.stacker != nil {
		for _, stacks := range e.stacks {
			for _, stack := range stacks {
				height := e.stacker.Reserve(stack)

				for _, number := range stack.Windows {
					reserved[number] = height
				}
			}
		}
	}

	before := maps.Clone(e.taken)

	for _, input := range inputs {
		for _, win := range input.Windows {
			delete(e.taken, win.Number)
		}
	}

	short := false

	for index := range frames {
		number, frame := frames[index].Number, &frames[index].Frame

		height := reserved[number]
		if height == 0 || height >= frame.Height {
			delete(e.taken, number)

			continue
		}

		e.taken[number] = height
		frame.Y += height
		frame.Height -= height

		short = short || height > before[number] &&
			frame.Height < e.minSizeLocked(number).Height-samePoint
	}

	if short {
		e.askForPass()
	}
}

// giveBackTaken adds the room taken off each stacked window to its frame and
// its minimum height in the inputs. The layout then sees the window where it
// put it. Without this, a drag of one edge would read as a drag of the top edge
// too, and a window at its minimum height would be given too little. It gives back
// the width tiling.single_max_width took too. The caller holds the lock.
func (e *Engine) giveBackTaken(inputs []Input) {
	for _, input := range inputs {
		for index := range input.Windows {
			win := &input.Windows[index]
			e.giveBackWidth(win)

			height := e.taken[win.Number]
			if height == 0 {
				continue
			}

			win.Frame.Y -= height
			win.Frame.Height += height

			if win.MinSize != nil && win.MinSize.Height > 0 {
				win.MinSize.Height += height
			}
		}
	}
}

// tellStacks hands every display's stacks to whatever draws them, in one
// call, so the drawing is a picture of the whole desktop rather than of
// whichever display ran last. focused is the window with keyboard focus, or 0.
// The caller holds the lock.
func (e *Engine) tellStacks(focused uint32) {
	if e.stacker == nil {
		return
	}

	var all []PlacedStack

	for _, display := range slices.Sorted(maps.Keys(e.stacks)) {
		all = append(all, e.stacks[display]...)
	}

	for index := range all {
		all[index].Focused = slices.Contains(all[index].Windows, focused)
	}

	e.stacker.Show(all, e.animation)
}

// StackOf is the windows stacked with number, in tab order and with number
// among them.
func (e *Engine) StackOf(number uint32) ([]uint32, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	err := e.refusalLocked()
	if err != nil {
		return nil, err
	}

	for _, stacks := range e.stacks {
		for _, stack := range stacks {
			if slices.Contains(stack.Windows, number) {
				return slices.Clone(stack.Windows), nil
			}
		}
	}

	return nil, derrors.New(derrors.CodeActionFailed, "the window in front is in no stack")
}
