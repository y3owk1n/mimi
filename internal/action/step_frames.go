package action

import (
	"fmt"
	"maps"
	"math"
	"sync"
	"time"

	"github.com/y3owk1n/mimi/internal/geometry"
)

// stepInterval is how often the animation writes a frame: a hundred a
// second, as the window managers that animate this way do.
const stepInterval = 10 * time.Millisecond

// animator moves windows to their frames through their applications, a
// step every stepInterval along the animation's curve, in the background:
// an apply returns as the windows set off. Every application has a worker
// of its own, since an application answers its accessibility calls one at
// a time, and a window sent somewhere new while on its way turns from where
// it is.
type animator struct {
	mu      sync.Mutex
	workers map[int]*appWorker
	// running counts the workers stepping windows. landed is closed while
	// no worker is stepping, and landedAt is when the last one finished.
	running  int
	landed   chan struct{}
	landedAt time.Time
	// writes is the turn of the latest direct write still to be made to each
	// window. An animated apply removes the window's entry, so an older write
	// does not move the window back.
	writes    map[WindowID]uint64
	writeTurn uint64
}

func newAnimator() *animator {
	landed := make(chan struct{})
	close(landed)

	return &animator{
		workers: map[int]*appWorker{},
		landed:  landed,
		writes:  map[WindowID]uint64{},
	}
}

// wait blocks until no window is on its way, or timeout passes. It
// reports when the last window landed, and whether every one has.
func (a *animator) wait(timeout time.Duration) (time.Time, bool) {
	a.mu.Lock()
	landed := a.landed
	a.mu.Unlock()

	select {
	case <-landed:
	default:
		timer := time.NewTimer(timeout)
		defer timer.Stop()

		select {
		case <-landed:
		case <-timer.C:
			return time.Time{}, false
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	return a.landedAt, true
}

// takeOff counts a worker that starts stepping.
func (a *animator) takeOff() {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.running == 0 {
		a.landed = make(chan struct{})
	}

	a.running++
}

// land counts a worker whose windows have all landed.
func (a *animator) land() {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.running--
	if a.running == 0 {
		a.landedAt = time.Now()
		close(a.landed)
	}
}

// start sends the frames on their way and reports, at once, the frames
// that cannot go: a window not on the active space, or one whose frame
// could not be read. A frame the payload leaves out of the animation goes to
// write at once, before the rest set off. Writes that fail on the way are
// counted in the worker's report.
func (a *animator) start(
	stepper FrameStepper,
	desktop Desktop,
	frames []WindowFrame,
	windows []Window,
	animation Animation,
	write func(pid int, windowIDs []WindowID, frames []geometry.Rect) []error,
) []string {
	byNumber := make(map[uint32]Window, len(windows))
	for _, win := range windows {
		byNumber[win.Number] = win
	}

	messages := make([]string, len(frames))
	errs := make([]error, len(frames))
	groups := make(map[int][]int)

	for index, entry := range frames {
		win, ok := byNumber[entry.Number]
		if !ok {
			messages[index] = fmt.Sprintf("window %d is not on the active space", entry.Number)

			continue
		}

		if entry.Animate != nil && !*entry.Animate {
			errs[index] = write(
				win.PID,
				[]WindowID{win.ID},
				[]geometry.Rect{rectOfFrame(entry.Frame)},
			)[0]

			continue
		}

		groups[win.PID] = append(groups[win.PID], index)
	}

	duration := time.Duration(animation.DurationMS) * time.Millisecond

	var readers sync.WaitGroup

	for pid, indexes := range groups {
		readers.Add(1)

		go func(pid int, indexes []int) {
			defer readers.Done()

			worker := a.worker(pid, stepper)

			for _, index := range indexes {
				entry := frames[index]
				errs[index] = worker.send(
					desktop,
					byNumber[entry.Number].ID,
					rectOfFrame(entry.Frame),
					duration,
					animation.Easing,
				)
			}

			worker.wake()
		}(pid, indexes)
	}

	readers.Wait()

	failures, _ := collectFailures(frames, messages, errs)

	return failures
}

// hold ends the animation of the given windows and stops the application's
// worker until the returned function is called. A frame written straight to a
// window in between stays, and the worker cannot switch the enhanced interface
// back on during the write.
func (a *animator) hold(pid int, windowIDs ...WindowID) func() {
	a.mu.Lock()
	worker, ok := a.workers[pid]
	a.mu.Unlock()

	if !ok {
		return func() {}
	}

	worker.writing.Lock()
	worker.mu.Lock()

	for _, windowID := range windowIDs {
		delete(worker.moving, windowID)
	}

	worker.mu.Unlock()

	return worker.writing.Unlock
}

// claimWrite makes a direct write the latest one to each window, and returns
// its turn.
func (a *animator) claimWrite(windowIDs []WindowID) uint64 {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.writeTurn++

	for _, windowID := range windowIDs {
		a.writes[windowID] = a.writeTurn
	}

	return a.writeTurn
}

// releaseWrite ends the direct write with turn.
func (a *animator) releaseWrite(windowIDs []WindowID, turn uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()

	for _, windowID := range windowIDs {
		if a.writes[windowID] == turn {
			delete(a.writes, windowID)
		}
	}
}

// writeReplaced is whether a later apply sent the window somewhere else after
// the direct write with turn.
func (a *animator) writeReplaced(windowID WindowID, turn uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	return a.writes[windowID] != turn
}

// replaceWrite drops a direct write that has not reached the window yet.
func (a *animator) replaceWrite(windowID WindowID) {
	a.mu.Lock()
	defer a.mu.Unlock()

	delete(a.writes, windowID)
}

// halt ends the animation of each window the direct write with turn still
// goes to.
func (a *animator) halt(pid int, windowIDs []WindowID, turn uint64) {
	a.mu.Lock()
	worker, ok := a.workers[pid]
	a.mu.Unlock()

	if !ok {
		return
	}

	worker.mu.Lock()
	defer worker.mu.Unlock()

	for _, windowID := range windowIDs {
		if !a.writeReplaced(windowID, turn) {
			delete(worker.moving, windowID)
		}
	}
}

// worker is the application's worker, made on first use.
func (a *animator) worker(pid int, stepper FrameStepper) *appWorker {
	a.mu.Lock()
	defer a.mu.Unlock()

	worker, ok := a.workers[pid]
	if !ok {
		worker = &appWorker{
			pid:     pid,
			stepper: stepper,
			owner:   a,
			moving:  map[WindowID]*stepping{},
		}
		a.workers[pid] = worker
	}

	return worker
}

// appWorker steps one application's windows, together, on a goroutine
// that runs while any of them is on its way.
type appWorker struct {
	pid     int
	stepper FrameStepper
	owner   *animator

	// writing is held while frames are written to the application, which
	// takes seconds when it is stalled. mu covers the fields below it and is
	// never held through a write, so a pass can send a window on without
	// waiting for the application. writing is locked before mu.
	writing sync.Mutex
	mu      sync.Mutex
	moving  map[WindowID]*stepping
	running bool
}

// stepping is one window on its way: where it set off from and when, where
// it goes, how, and the last frame written, so a step that lands where the
// last did is not written again.
type stepping struct {
	start    geometry.Rect
	finish   geometry.Rect
	last     geometry.Rect
	began    time.Time
	duration time.Duration
	easing   string
}

// send puts a window on its way to finish. A window already on its way to
// that very frame keeps going; one on its way elsewhere turns from where it
// is. A window at rest sets off from where its application has it, which is
// a round trip. A window already at finish is left where it is.
func (w *appWorker) send(
	desktop Desktop,
	windowID WindowID,
	finish geometry.Rect,
	duration time.Duration,
	easing string,
) error {
	var start geometry.Rect

	w.mu.Lock()

	w.owner.replaceWrite(windowID)

	current, inFlight := w.moving[windowID]
	going := inFlight && current.finish == finish

	if inFlight {
		start = current.last
	}

	w.mu.Unlock()

	if going {
		return nil
	}

	if !inFlight {
		read, err := desktop.WindowFrame(windowID)
		if err != nil {
			return err
		}

		start = read
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if start == finish {
		delete(w.moving, windowID)

		return nil
	}

	w.moving[windowID] = &stepping{
		start:    start,
		finish:   finish,
		last:     start,
		began:    time.Now(),
		duration: duration,
		easing:   easing,
	}

	return nil
}

// wake runs the worker when it is not running already.
func (w *appWorker) wake() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running || len(w.moving) == 0 {
		return
	}

	w.running = true
	w.owner.takeOff()

	go w.run()
}

// run steps the windows until every one has landed, then reports.
func (w *appWorker) run() {
	// Under the enhanced interface some applications animate every move
	// they are given, which fights the steps. Both switches run under
	// writing, so neither lands during a direct write that holds the worker.
	w.writing.Lock()
	was, known := w.stepper.SetEnhancedUI(w.pid, false)
	w.writing.Unlock()

	var report StepReport

	began := time.Now()
	seen := map[WindowID]bool{}

	for tick := 1; ; tick++ {
		w.writing.Lock()

		w.mu.Lock()
		moving := maps.Clone(w.moving)
		w.mu.Unlock()

		for windowID, window := range moving {
			if !seen[windowID] {
				seen[windowID] = true
				report.Windows++
			}

			w.step(windowID, window, &report)
		}

		w.mu.Lock()
		landed := len(w.moving) == 0
		w.running = !landed
		w.mu.Unlock()

		// A window sent from here on starts a run of its own, which waits
		// for writing before it switches the interface off again.
		if landed && known && was {
			w.stepper.SetEnhancedUI(w.pid, true)
		}

		w.writing.Unlock()

		if landed {
			break
		}

		time.Sleep(time.Until(began.Add(time.Duration(tick) * stepInterval)))
	}

	report.Elapsed = time.Since(began)
	w.stepper.FinishSteps(report)
	w.owner.land()
}

// step writes one window's next frame, and takes the window off the worker
// once it has landed. A window sent elsewhere during the write stays, and the
// next step moves it towards its new frame. The caller holds writing.
func (w *appWorker) step(windowID WindowID, window *stepping, report *StepReport) {
	progress := 1.0
	if window.duration > 0 {
		progress = math.Min(1, float64(time.Since(window.began))/float64(window.duration))
	}

	landed := progress >= 1

	frame := window.finish
	if !landed {
		frame = between(window.start, window.finish, ease(window.easing, progress))
	}

	last, held := w.claim(windowID, window, frame)
	if !held {
		return
	}

	if last != frame {
		err := w.write(windowID, frame, report)
		// An application too slow to answer a step still applies it once it
		// answers. The worker writes the finish after it, so the window ends
		// at its finish, not where it stalled. It does so even when the
		// failed step was the finish.
		if err != nil {
			_, held = w.claim(windowID, window, window.finish)
			if !held {
				return
			}

			err = w.write(windowID, window.finish, report)
			// The client got its answer when the windows started moving, so a
			// failed step shows up nowhere else.
			if err != nil {
				logger().Debugw("animation step failed, window left where it is", "pid", w.pid, "err", err)

				report.Failed++
			}

			landed = true
		}
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if landed && w.moving[windowID] == window {
		delete(w.moving, windowID)
	}
}

// claim records frame as the last one written, before the write, and returns
// the one before it. A send during the write then sets the window off from the
// frame the application is about to apply. It reports false when a send has
// already replaced or ended the movement. The caller then writes nothing.
func (w *appWorker) claim(
	windowID WindowID,
	window *stepping,
	frame geometry.Rect,
) (geometry.Rect, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.moving[windowID] != window {
		return geometry.Rect{}, false
	}

	last := window.last
	window.last = frame

	return last, true
}

// write writes one frame and counts it in report.
func (w *appWorker) write(windowID WindowID, frame geometry.Rect, report *StepReport) error {
	wrote := time.Now()
	err := w.stepper.StepWindowFrame(windowID, frame)
	report.Slowest = max(report.Slowest, time.Since(wrote))
	report.Frames++

	return err
}

// between is the frame progress of the way from start to finish, in whole
// points, as the window server places windows.
func between(start, finish geometry.Rect, progress float64) geometry.Rect {
	along := func(from, to float64) float64 {
		return math.Round(from + (to-from)*progress)
	}

	return geometry.Rect{
		X: along(start.X, finish.X),
		Y: along(start.Y, finish.Y),
		W: along(start.W, finish.W),
		H: along(start.H, finish.H),
	}
}

// ease maps progress through the animation's time onto progress along its
// way, by the curve the Easings name.
func ease(name string, progress float64) float64 {
	switch name {
	case "ease-in":
		return progress * progress
	case "ease-out":
		return 1 - (1-progress)*(1-progress)
	case "ease-in-out":
		const halfway = 0.5

		if progress < halfway {
			return progress * progress / halfway
		}

		tail := 1 - progress

		return 1 - tail*tail/halfway
	default:
		return progress
	}
}
