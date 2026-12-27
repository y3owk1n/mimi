package systray

/*
#cgo CFLAGS: -x objective-c -fobjc-arc -mmacosx-version-min=14.0
#cgo LDFLAGS: -mmacosx-version-min=14.0 -framework Cocoa

#include <stdlib.h>
#include "./systray.h"
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"

	// MimiLog, which systray.m calls, is defined in native.
	_ "github.com/y3owk1n/mimi/internal/native"
)

var (
	menuItems     = make(map[int]*MenuItem)
	menuItemsLock sync.RWMutex
	// nextID must start at 1; 0 is reserved as the sentinel for the main menu
	// in the Objective-C MimiAddSeparator function (parentId == 0 means root menu).
	nextID  = 1
	onReady func()
	onExit  func()
	// onMenuOpen holds the func() to run on the main thread as the menu opens.
	onMenuOpen atomic.Value
)

// MenuItem represents a menu item in the system tray.
type MenuItem struct {
	ClickedCh chan struct{}
	id        int
	mu        sync.RWMutex
	title     string
	subtitle  string
	disabled  bool
	hidden    bool
	checked   bool
}

// Title returns the menu item title.
func (m *MenuItem) Title() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.title
}

// Subtitle returns the small line under the title.
func (m *MenuItem) Subtitle() string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.subtitle
}

// Disabled returns whether the menu item is disabled.
func (m *MenuItem) Disabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.disabled
}

// Hidden returns whether the menu item is hidden.
func (m *MenuItem) Hidden() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.hidden
}

// Checked returns whether the menu item has a checkmark.
func (m *MenuItem) Checked() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.checked
}

// Run starts the system tray loop. It must be called from the main thread.
func Run(onReadyFunc, onExitFunc func()) {
	onReady = onReadyFunc
	onExit = onExitFunc
	C.MimiNativeLoop()
}

// RunHeadless starts the system tray loop without a status icon.
// It must be called from the main thread.
func RunHeadless(onReadyFunc, onExitFunc func()) {
	onReady = onReadyFunc
	onExit = onExitFunc
	C.MimiNativeLoopHeadless()
}

// Quit quits the application.
func Quit() {
	C.MimiQuit()
}

// SetTitle sets the title of the system tray icon.
func SetTitle(title string) {
	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle)) //nolint
	C.MimiSetTitle(cTitle)
}

// SetDimmed grays out the title of the system tray icon, as macOS does for one
// that is off.
func SetDimmed(dimmed bool) {
	C.MimiSetDimmed(C.bool(dimmed))
}

// SetWarning puts a warning sign beside the menu bar title, or removes it.
func SetWarning(warning bool) { C.MimiSetWarning(C.bool(warning)) }

// SetTooltip sets the tooltip of the system tray icon.
func SetTooltip(tooltip string) {
	cTooltip := C.CString(tooltip)
	defer C.free(unsafe.Pointer(cTooltip)) //nolint
	C.MimiSetTooltip(cTooltip)
}

// StartWorkspaceTitleObserver listens for space changes and updates the tray title immediately.
func StartWorkspaceTitleObserver() {
	C.MimiStartWorkspaceTitleObserver()
}

// StopWorkspaceTitleObserver stops listening for space changes.
func StopWorkspaceTitleObserver() {
	C.MimiStopWorkspaceTitleObserver()
}

// RefreshWorkspaceTitle updates the tray title to match the active space immediately.
func RefreshWorkspaceTitle() {
	C.MimiRefreshWorkspaceTitle()
}

// ShowAboutPanel shows the standard macOS About panel with the version.
func ShowAboutPanel(version string) {
	cVersion := C.CString(version)
	defer C.free(unsafe.Pointer(cVersion)) //nolint
	C.MimiShowAboutPanel(cVersion)
}

// AddSeparator adds a separator to the main menu.
func AddSeparator() {
	C.MimiAddSeparator(C.int(0))
}

// AddSeparator adds a separator to a submenu.
func (m *MenuItem) AddSeparator() {
	C.MimiAddSeparator(C.int(m.id))
}

// AddSeparatorItem adds a separator to the main menu that can be hidden.
func AddSeparatorItem() *MenuItem {
	item := &MenuItem{ClickedCh: make(chan struct{}, 1)}
	item.id = registerMenuItem(item)

	C.MimiAddSeparatorItem(C.int(item.id))

	return item
}

// AddMenuItem adds a menu item to the system tray menu.
func AddMenuItem(title string) *MenuItem {
	item := &MenuItem{
		ClickedCh: make(chan struct{}, 1),
		title:     title,
	}
	item.id = registerMenuItem(item)

	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle)) //nolint

	C.MimiAddMenuItem(C.int(item.id), cTitle, C.short(0), C.short(0))

	return item
}

// AddSubMenuItem adds a nested menu item to a parent menu item.
func (m *MenuItem) AddSubMenuItem(title string) *MenuItem {
	item := &MenuItem{
		ClickedCh: make(chan struct{}, 1),
		title:     title,
	}
	item.id = registerMenuItem(item)

	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle)) //nolint

	C.MimiAddSubMenuItem(C.int(m.id), C.int(item.id), cTitle, C.short(0), C.short(0))

	return item
}

// SetTitle sets the title of the menu item.
func (m *MenuItem) SetTitle(title string) {
	m.mu.Lock()
	m.title = title
	m.mu.Unlock()
	cTitle := C.CString(title)
	defer C.free(unsafe.Pointer(cTitle)) //nolint
	C.MimiSetItemTitle(C.int(m.id), cTitle)
}

// SetSubtitle sets the small line under the title.
func (m *MenuItem) SetSubtitle(subtitle string) {
	m.mu.Lock()
	m.subtitle = subtitle
	m.mu.Unlock()

	cSubtitle := C.CString(subtitle)
	defer C.free(unsafe.Pointer(cSubtitle)) //nolint
	C.MimiSetItemSubtitle(C.int(m.id), cSubtitle)
}

// SetShortcut sets the key that selects the item with Command held. It works
// while the menu is open.
func (m *MenuItem) SetShortcut(key string) {
	cKey := C.CString(key)
	defer C.free(unsafe.Pointer(cKey)) //nolint
	C.MimiSetItemShortcut(C.int(m.id), cKey)
}

// SetHidden shows or hides the menu item.
func (m *MenuItem) SetHidden(hidden bool) {
	m.mu.Lock()
	m.hidden = hidden
	m.mu.Unlock()
	C.MimiSetItemHidden(C.int(m.id), C.bool(hidden))
}

// SetChecked puts a checkmark beside the menu item, or removes it.
func (m *MenuItem) SetChecked(checked bool) {
	m.mu.Lock()
	m.checked = checked
	m.mu.Unlock()
	C.MimiSetItemChecked(C.int(m.id), C.bool(checked))
}

// Disable disables the menu item.
func (m *MenuItem) Disable() { m.SetDisabled(true) }

// SetDisabled grays the menu item out, or makes it work again.
func (m *MenuItem) SetDisabled(disabled bool) {
	m.mu.Lock()
	m.disabled = disabled
	m.mu.Unlock()

	flag := C.short(0)
	if disabled {
		flag = 1
	}

	C.MimiSetItemDisabled(C.int(m.id), flag)
}

//export systray_on_ready
func systray_on_ready() {
	if onReady != nil {
		onReady()
	}
}

//export systray_on_exit
func systray_on_exit() {
	if onExit != nil {
		onExit()
	}
}

//export systray_menu_opening
func systray_menu_opening() {
	if refresh, ok := onMenuOpen.Load().(func()); ok {
		refresh()
	}
}

//export systray_menu_item_selected
func systray_menu_item_selected(id C.int) {
	menuItemsLock.RLock()
	item, ok := menuItems[int(id)]
	menuItemsLock.RUnlock()
	if ok {
		select {
		case item.ClickedCh <- struct{}{}:
		default:
		}
	}
}

func registerMenuItem(item *MenuItem) int {
	menuItemsLock.Lock()
	defer menuItemsLock.Unlock()

	id := nextID
	nextID++
	menuItems[id] = item

	return id
}
