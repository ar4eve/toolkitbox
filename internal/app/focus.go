package app

// Focus + mode stack: OpenTUI's single-focus and OpenCode's keymap
// mode discipline, ported to BubbleTea.
//
// OpenTUI keeps exactly one focused renderable — the app owns Tab
// order, dialogs save/blur/refocus around modals — and OpenCode layers
// keybindings on a mode stack ("base", "modal", "search", leader
// states) with queries driving palettes and footers. The base/search/
// overlay layers in command.go already behave this way; this file
// names it: currentFocus reports who owns keys, and modeStack records
// the discipline (pushed on search/modal/palette, popped on close) so
// future layers (leader sequences, tab-scoped bindings) have a home.
// The searching bool and show* flags stay the storage (View + tests).

// focus names the single owner of keyboard input.
type focus int

const (
	focusList focus = iota
	focusSearch
	focusDialog
)

// currentFocus resolves key ownership: search field first, then any
// modal overlay, otherwise the list. Mirrors the dispatch order in
// handleKey — the two must agree.
func (m Model) currentFocus() focus {
	if m.searching {
		return focusSearch
	}
	if m.overlayOpen() {
		return focusDialog
	}
	return focusList
}

// modeStack is the OpenCode-style mode discipline: "search" while the
// filter field owns keys, "modal" while any overlay owns the screen,
// "palette" while the command palette filters. Queries (help,
// footer, palette visibility) read it; open/close helpers maintain it.
func (m Model) modeStack() []string {
	var modes []string
	if m.searching {
		modes = append(modes, "search")
	}
	if m.overlayOpen() {
		modes = append(modes, "modal")
	}
	if m.showPalette {
		modes = append(modes, "palette")
	}
	return modes
}

// inMode reports whether a mode is active (future tab-scoped and
// leader bindings query this instead of reading bools).
func (m Model) inMode(mode string) bool {
	for _, s := range m.modeStack() {
		if s == mode {
			return true
		}
	}
	return false
}
