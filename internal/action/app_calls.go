package action

import (
	"sync"
	"sync/atomic"
	"time"
)

// appWait is how long an action waits for an application, when the rest may
// finish in the background. With 30 busy processes an application that still
// answers took focus in 120 ms at most.
const appWait = 250 * time.Millisecond

// appCalls runs calls into applications, one at a time for each application.
// One that is not responding can block a call for several seconds.
type appCalls struct {
	mu sync.Mutex
	// background is whether a call may outlive the action that made it.
	background bool
	// last is closed when the last call into each application, by pid,
	// returns.
	last map[int]chan struct{}
}

// appCall is one call into an application.
type appCall struct {
	// queued is whether it waited for an earlier call that was late.
	queued bool
	// state is one of the states below. It changes from callAwaited once.
	state atomic.Int32
}

const (
	// callAwaited is a call its action still waits for.
	callAwaited int32 = iota
	// callInTime is a call that returned while its action waited.
	callInTime
	// callLate is a call whose action returned first.
	callLate
)

// late is whether the action has returned without the call.
func (c *appCall) late() bool {
	return c.state.Load() == callLate
}

// FinishInBackground lets an action return before an application that is not
// responding has taken focus or moved its window. The call finishes in the
// background, so this is for a process that keeps running.
func (e *Executor) FinishInBackground() {
	e.activations.calls.finishInBackground()
	e.writes.finishInBackground()
}

// FinishInBackground is Executor.FinishInBackground on the desktop mimi is
// running on.
func FinishInBackground() {
	defaultExecutor.FinishInBackground()
}

func (c *appCalls) finishInBackground() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.background = true
}

// run makes call, which calls into the application with pid, and returns its
// error. In the background mode it waits appWait at most, and not at all while
// an earlier call is late. It then returns a channel that closes when the call
// returns, and logs an error of the call under message.
func (c *appCalls) run(
	pid int,
	message string,
	call func(call *appCall) error,
) (<-chan struct{}, error) {
	c.mu.Lock()

	if !c.background {
		c.mu.Unlock()

		return nil, call(&appCall{})
	}

	if c.last == nil {
		c.last = make(map[int]chan struct{})
	}

	earlier, queued := c.last[pid]
	returned := make(chan struct{})
	c.last[pid] = returned
	c.mu.Unlock()

	started := time.Now()
	current := &appCall{queued: queued}

	if queued {
		current.state.Store(callLate)
	}

	var err error

	go func() {
		defer c.finish(pid, returned)

		if queued {
			<-earlier
		}

		err = call(current)
		if !current.state.CompareAndSwap(callAwaited, callInTime) && err != nil {
			logger().Warnw(message,
				"pid", pid, "waited_ms", time.Since(started).Milliseconds(), "err", err)
		}
	}()

	if !queued {
		timer := time.NewTimer(appWait)
		defer timer.Stop()

		select {
		case <-returned:
			return nil, err
		case <-timer.C:
		}

		if !current.state.CompareAndSwap(callAwaited, callLate) {
			<-returned

			return nil, err
		}
	}

	return returned, nil
}

// busy is whether a call into the application with pid has yet to return.
func (c *appCalls) busy(pid int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	_, busy := c.last[pid]

	return busy
}

// finish lets the next call into the application with pid start.
func (c *appCalls) finish(pid int, returned chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.last[pid] == returned {
		delete(c.last, pid)
	}

	close(returned)
}
