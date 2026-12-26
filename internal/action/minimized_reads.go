package action

import (
	"slices"
	"sync"
	"time"

	"github.com/y3owk1n/mimi/internal/native"
)

// minimizedWait is how long the minimized query waits for an application
// whose last answer is known.
const minimizedWait = 500 * time.Millisecond

// minimizedReads asks every application for its minimized windows at the same
// time, and keeps the last answer of each.
type minimizedReads struct {
	mu sync.Mutex
	// last is the last answer of each application, by pid.
	last map[int][]MinimizedWindow
	// waiting is the read each application has not answered yet, by pid. An
	// application is asked again only after it answers.
	waiting map[int]*minimizedRead
}

// minimizedRead is one question to one application. windows is set before
// done is closed.
type minimizedRead struct {
	asked   time.Time
	done    chan struct{}
	windows []MinimizedWindow
}

// windows lists the minimized windows of the applications in pids. For an
// application that has not answered within minimizedWait it takes the last
// answer. It waits longer only for one that has never answered.
func (r *minimizedReads) windows(pids []int) []MinimizedWindow {
	var found []MinimizedWindow

	for index, read := range r.start(pids) {
		last, known := r.lastOf(pids[index])
		if known && !read.answeredInTime() {
			found = append(found, stillMinimized(last)...)

			continue
		}

		<-read.done
		found = append(found, read.windows...)
	}

	return found
}

// answeredInTime waits until the application answers, or until minimizedWait
// has passed since it was asked. It reports whether the application answered.
func (r *minimizedRead) answeredInTime() bool {
	timer := time.NewTimer(time.Until(r.asked.Add(minimizedWait)))
	defer timer.Stop()

	select {
	case <-r.done:
		return true
	case <-timer.C:
		return false
	}
}

// start asks each application in pids that is not being asked already.
func (r *minimizedReads) start(pids []int) []*minimizedRead {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.waiting == nil {
		r.last = map[int][]MinimizedWindow{}
		r.waiting = map[int]*minimizedRead{}
	}

	for pid := range r.last {
		if !slices.Contains(pids, pid) {
			delete(r.last, pid)
		}
	}

	reads := make([]*minimizedRead, len(pids))

	for index, pid := range pids {
		read, asked := r.waiting[pid]
		if !asked {
			read = &minimizedRead{asked: time.Now(), done: make(chan struct{})}
			r.waiting[pid] = read

			go r.ask(pid, read)
		}

		reads[index] = read
	}

	return reads
}

// ask finishes read with the answer of the application with pid, or with its
// last answer when it gives none.
func (r *minimizedReads) ask(pid int, read *minimizedRead) {
	windows, answered := applicationMinimized(pid)

	r.mu.Lock()
	defer r.mu.Unlock()

	last, known := r.last[pid]

	switch {
	case answered:
		r.last[pid] = windows
	case known:
		windows = stillMinimized(last)
	}

	read.windows = windows

	delete(r.waiting, pid)
	close(read.done)
}

func (r *minimizedReads) lastOf(pid int) ([]MinimizedWindow, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	last, known := r.last[pid]

	return last, known
}

// applicationMinimized asks one application for its minimized windows.
func applicationMinimized(pid int) ([]MinimizedWindow, bool) {
	found, answered := native.ApplicationMinimizedWindows(pid)
	windows := make([]MinimizedWindow, len(found))

	for index, win := range found {
		windows[index] = MinimizedWindow{PID: win.PID, Number: win.Number, Title: win.Title}
	}

	return windows, answered
}

// stillMinimized leaves out the windows that have closed or are back on
// screen since the application listed them.
func stillMinimized(windows []MinimizedWindow) []MinimizedWindow {
	if len(windows) == 0 {
		return nil
	}

	exists := listing(native.WindowList(false))
	onScreen := listing(native.WindowList(true))

	return slices.DeleteFunc(slices.Clone(windows), func(win MinimizedWindow) bool {
		_, open := exists[win.Number]
		_, shown := onScreen[win.Number]

		return !open || shown
	})
}
