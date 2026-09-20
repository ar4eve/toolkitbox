package app

// Toast: OpenCode-style transient feedback.
//
// OpenCode's TUI shows toasts as bordered boxes (variant-tinted
// border) that auto-clear on a timer (toast.show/toast.error), so
// feedback never blocks and never lingers. The status line here
// already documents that order (transient > spinner > undo hint >
// idle context). This file gives it a real mechanism: showToast sets
// a variant-tagged transient with a TTL, toastExpireMsg clears it,
// and the status line renders the toast first. statusMsg/errorMsg
// stay the storage (tests + producers write them); the toast is the
// auto-expiring presentation of the same message.

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// toastVariant tints the transient: info, success, error.
type toastVariant int

const (
	toastInfo toastVariant = iota
	toastOk
	toastErr
)

// toast is one transient message with a generation id for expiry.
type toast struct {
	title   string
	message string
	variant toastVariant
	id      int
}

type toastShowMsg struct {
	title   string
	message string
	variant toastVariant
	id      int
	ttl     time.Duration
}

type toastExpireMsg struct{ id int }

// defaultToastTTL matches OpenCode's few-seconds transient.
const defaultToastTTL = 4 * time.Second

// showToast publishes a transient (OpenCode's toast.show) and arms
// its expiry. Producers keep writing statusMsg/errorMsg alongside so
// headless renders and tests see the same text.
func (m *Model) showToast(title, message string, variant toastVariant, ttl time.Duration) tea.Cmd {
	m.toastSeq++
	t := &toast{title: title, message: message, variant: variant, id: m.toastSeq}
	m.toast = t
	if ttl <= 0 {
		ttl = defaultToastTTL
	}
	id := t.id
	return tea.Tick(ttl, func(time.Time) tea.Msg {
		return toastExpireMsg{id: id}
	})
}

// clearToast dismisses the transient now (esc semantics, layer change).
func (m *Model) clearToast() { m.toast = nil }

// applyToastMsg handles the toast event bus messages. Stale expiries
// (an older id after a newer toast) are dropped by generation check,
// mirroring OpenCode's workspace-guarded event fan-out.
func (m *Model) applyToastMsg(msg tea.Msg) bool {
	switch msg := msg.(type) {
	case toastShowMsg:
		m.toast = &toast{title: msg.title, message: msg.message, variant: msg.variant, id: msg.id}
		return true
	case toastExpireMsg:
		if m.toast != nil && m.toast.id == msg.id {
			m.toast = nil
		}
		return true
	}
	return false
}

// toastText renders the active transient for the status line, with a
// flag for the error tint. Empty when no toast is live.
func (m Model) toastText() (string, bool) {
	if m.toast == nil {
		return "", false
	}
	text := m.toast.message
	if text == "" {
		text = m.toast.title
	}
	if m.toast.title != "" && m.toast.message != "" {
		text = m.toast.title + ": " + m.toast.message
	}
	return text, m.toast.variant == toastErr
}
