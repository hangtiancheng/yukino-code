package agent

import (
	"slices"

	"github.com/hangtiancheng/yukino-code/apps/yukino/config"
)

// SetPreferences replaces the runtime preferences consulted by the loop.
// Disabling AutoRetry also aborts an in-flight retry backoff, mirroring
// applyRuntimePreferences' abortRetry.
func (a *Agent) SetPreferences(prefs config.RuntimePreferences) {
	a.preferences.Store(&prefs)
	if !prefs.AutoRetry {
		a.AbortRetry()
	}
}

// Preferences returns the active preferences, defaulting when unset.
func (a *Agent) Preferences() config.RuntimePreferences {
	if prefs := a.preferences.Load(); prefs != nil {
		return *prefs
	}
	return config.DefaultRuntimePreferences()
}

// armRetryAbort registers the channel that interrupts the current retry
// backoff. When AutoRetry is already off it returns a closed channel so a
// toggle racing the retry decision still aborts the wait.
func (a *Agent) armRetryAbort() chan struct{} {
	a.retryMu.Lock()
	defer a.retryMu.Unlock()
	ch := make(chan struct{})
	if a.Preferences().AutoRetry {
		a.retryAbortCh = ch
	} else {
		close(ch)
	}
	return ch
}

func (a *Agent) disarmRetryAbort(ch chan struct{}) {
	a.retryMu.Lock()
	defer a.retryMu.Unlock()
	if a.retryAbortCh == ch {
		a.retryAbortCh = nil
	}
}

func (a *Agent) AbortRetry() bool {
	a.retryMu.Lock()
	defer a.retryMu.Unlock()
	if a.retryAbortCh != nil {
		close(a.retryAbortCh)
		a.retryAbortCh = nil
		return true
	}
	return false
}

func (a *Agent) RetryPending() bool {
	a.retryMu.Lock()
	defer a.retryMu.Unlock()
	return a.retryAbortCh != nil
}

func (a *Agent) QueuedInputs(clear bool) (steering, followUps []SteeringMessage) {
	a.steeringMu.Lock()
	defer a.steeringMu.Unlock()
	a.followUpMu.Lock()
	defer a.followUpMu.Unlock()
	if clear {
		steering, followUps = a.steeringQueue, a.followUpQueue
		a.steeringQueue, a.followUpQueue = nil, nil
		return
	}
	return slices.Clone(a.steeringQueue), slices.Clone(a.followUpQueue)
}
