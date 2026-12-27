// Package stackbar draws a tab bar over the windows a layout stacked, so that
// a place holding several of them does not look like one holding one.
//
// A stack is the layout's idea, not mimi's, and mimi changes no z-order to
// arrange it. macOS offers no way to raise one application's window above
// another's without also focusing it, so the window in front is whichever has
// focus. The bar has a tab for every window, with the one in front marked.
//
// The bar is drawn inside the frame the layout set aside, never around it.
// Reserve says how much of that frame it needs, the engine takes it off the
// top of every window in the stack, and Show draws the bar there. The height
// does not depend on which window is in front, so switching moves no window.
package stackbar
