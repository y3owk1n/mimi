package tiling

import (
	"slices"

	"github.com/y3owk1n/mimi/internal/action"
)

// Stacker draws the stacks a layout named, and says how much of their frame
// it needs to do it.
type Stacker interface {
	// Reserve is the height at the top and at the bottom of a stack's frame
	// the cards need. The engine takes both out of the frame every member
	// is given, so the whole stack stays inside the area the layout set
	// aside for it.
	//
	// Two numbers rather than one because the windows before the one in
	// front are drawn above it and the ones after it below, which is what
	// makes the deck say where in the stack the user is looking.
	Reserve(stack PlacedStack) (top, bottom float64)
	// Show draws exactly these stacks and no others, each with the whole
	// frame the layout gave it, cards included.
	Show(stacks []PlacedStack)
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
// names one this run returned no frame for, because an indicator drawn over a
// window that is not where the layout said would point at nothing. A dropped
// stack costs the pass nothing else: the frames still apply. The caller holds
// the lock.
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

		unplaced := uint32(0)

		for _, number := range stack.Windows {
			if _, ok := placed[number]; !ok {
				unplaced = number

				break
			}
		}

		if unplaced != 0 {
			e.logger.Debugw("stack ignored, a member has no frame", "window", unplaced)

			continue
		}

		kept = append(kept, PlacedStack{Stack: stack, Frame: placed[stack.Windows[0]]})
	}

	if len(kept) == 0 {
		delete(e.stacks, input.Display.ID)

		return
	}

	e.stacks[input.Display.ID] = kept
}

// reserveForStacks takes the room the cards behind need out of the frame
// every window in a stack is given, in place.
//
// The frame a layout returns is the whole of the space it set aside, so the
// cards cannot be drawn outside it without landing on a neighbor or off the
// screen. They are drawn inside it instead, and the window in front is made
// shorter by exactly what they take and sits between them. A stack
// therefore takes no more room than one window, which is what the layout
// asked for. The caller holds the lock.
func (e *Engine) reserveForStacks(frames []action.WindowFrame) {
	if e.stacker == nil {
		return
	}

	// Every window in a stack, and the room its own stack needs above and
	// below it.
	type room struct{ top, bottom float64 }

	reserved := map[uint32]room{}

	for _, stacks := range e.stacks {
		for _, stack := range stacks {
			top, bottom := e.stacker.Reserve(stack)
			if top <= 0 && bottom <= 0 {
				continue
			}

			for _, number := range stack.Windows {
				reserved[number] = room{top: top, bottom: bottom}
			}
		}
	}

	if len(reserved) == 0 {
		return
	}

	for index, frame := range frames {
		took, stacked := reserved[frame.Number]
		if !stacked || took.top+took.bottom >= frame.Frame.Height {
			continue
		}

		frames[index].Frame.Y += took.top
		frames[index].Frame.Height -= took.top + took.bottom
	}
}

// tellStacks hands every display's stacks to whatever draws them, in one
// call, so the mark is a picture of the whole desktop rather than of
// whichever display ran last. The caller holds the lock.
func (e *Engine) tellStacks() {
	if e.stacker == nil {
		return
	}

	var all []PlacedStack

	displays := make([]uint32, 0, len(e.stacks))
	for display := range e.stacks {
		displays = append(displays, display)
	}

	slices.Sort(displays)

	for _, display := range displays {
		all = append(all, e.stacks[display]...)
	}

	e.stacker.Show(all)
}
