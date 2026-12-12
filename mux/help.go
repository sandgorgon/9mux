package mux

import (
	"github.com/sandgorgon/tui/cell"
	"github.com/sandgorgon/tui/input"
	"github.com/sandgorgon/tui/tui"
)

// helpScrollStep is the mouse wheel's line-at-a-time scroll amount for
// the help screen — a wheel "click" conventionally moves a few lines,
// not a whole page (PgUp/PgDown's job).
const helpScrollStep = 3

// keybindingHelp is the built-in help screen's whole content — kept as
// plain data (not generated from the hotkey-handling code it
// documents) so it can be scanned and edited on its own; keep it in
// sync by hand whenever a binding changes elsewhere in this package
// (controlStrip, paneNode's title-bar switch) and in docs/GUIDE.md. Unlike the pane package
// this was extracted from, there's only one section: 9mux has no
// kyu-specific language reference or bash/zsh mental model to
// document — those stayed with 9sh's own interactive TUI, which knows
// what it's hosting; 9mux doesn't.
var keybindingHelp = []string{
	"9mux — help",
	"",
	"PgUp/PgDown or the wheel to scroll; Esc, '?', 'q', or a click",
	"outside this box to close.",
	"",
	"A pane's title bar shows where your keys go:",
	"  ● blue           keys go to the program in the pane",
	"  ▶ purple, CMD    keys are 9mux commands (CMD mode)",
	"  Ctrl+\\ (Shift+Tab in a browsing pane) or a click on the title",
	"  bar enters CMD mode; Esc, Ctrl+\\ or Tab goes back into the pane.",
	"",
	"Control strip (top row; a from a title bar, then Tab/Enter):",
	"  + <preset>     add a pane running that preset",
	"                 (presets live in ~/.config/9mux/config)",
	"  help           this screen",
	"  quit           quit 9mux (so does closing the last pane)",
	"",
	"Title bar, in CMD mode:",
	"  x              close this pane",
	"  d              split down, then a digit picks the preset",
	"                 (any other key cancels)",
	"  r              split right, then a digit picks the preset",
	"  b              (presets with a \"<name>.browse =\" line only)",
	"                 then d/r: open a browsing pane on this pane's",
	"                 own 9P server",
	"  l              label this pane: type a name, Enter saves, Esc",
	"                 cancels, an empty name clears it",
	"  z              zoom/un-zoom (while zoomed, a un-zooms and goes",
	"                 to the control strip)",
	"  + or =  / -    make this pane taller / shorter",
	"  > / <          make this pane wider / narrower (in a stack, the",
	"                 whole column)",
	"  Enter, or click ▾/▸  minimize/restore (stacked panes only;",
	"                 a stack always keeps one pane open)",
	"  n / p          next / previous pane (also Right/Down, Left/Up;",
	"                 wraps around)",
	"  1-9            the pane numbered [N] in its title bar",
	"  a              the control strip",
	"  Esc, Ctrl+\\    back into this pane (so does Tab)",
	"  Jumps land in the target pane's content, ready to type. A",
	"  minimized pane is restored; a zoom follows focus.",
	"",
	"Inside a program pane:",
	"  Ctrl+\\         go to this pane's title bar (CMD mode)",
	"  wheel, PgUp/PgDown  scroll back through output (when the",
	"                 program isn't full-screen)",
	"  Everything else, Tab included, goes to the program.",
	"  A program's own copy command (9sh's Ctrl+C/Alt+C, OSC 52) reaches",
	"  your clipboard. To select with the mouse, hold Shift (Option on",
	"  macOS); zoom first (z) if panes are side by side.",
	"  A red title bar marked (exited) means the program ended;",
	"  x closes the pane.",
	"",
	"Inside a 9P-browsing pane (a 'browse unix:...'/'browse tcp:...'",
	"preset):",
	"  Up/Down, click move the cursor",
	"  Enter          open a directory, or preview a file",
	"  Backspace      go up a directory",
	"  r              reload",
	"  k              (job table only) kill the selected job",
	"  Esc/Backspace  close a file preview",
	"  PgUp/PgDown/wheel  scroll a file preview",
	"  Shift+Tab      go to this pane's title bar (CMD mode)",
	"  A job table reloads itself when a running job finishes.",
	"  Everything else reloads only on Enter, Backspace or r.",
	"",
	"More: docs/GUIDE.md, docs/CONFIGURATION.md, docs/BROWSING.md and",
	"docs/FAQ.md at https://github.com/sandgorgon/9mux",
}

// helpNode is the built-in help screen's body — see toggleHelpMsg/
// closeHelpMsg in model.go for how it opens/closes (a widget.Modal
// wrapping this, in Model.View), and keybindingHelp above for its
// content.
func helpNode() tui.Node {
	return tui.Component("help-content", struct{}{}, func() tui.Widget {
		return &helpWidget{}
	})
}

// helpWidget is a plain, read-only scrollable text viewer.
// scrollOffset is a plain top-anchored offset (0 = start of the
// document), the same convention a pager like less or man uses.
type helpWidget struct {
	scrollOffset int
	lastHeight   int
}

func (w *helpWidget) Reconcile(props any) bool { return true }

func (w *helpWidget) Paint(p *cell.Painter) {
	width, height := p.Size()
	if width <= 0 || height <= 0 {
		return
	}
	w.lastHeight = height
	maxStart := max0(len(keybindingHelp) - height)
	start := clamp(w.scrollOffset, 0, maxStart)
	end := min(start+height, len(keybindingHelp))
	for y, line := range keybindingHelp[start:end] {
		p.Text(0, y, line, cell.Style{})
	}
}

func (w *helpWidget) HandleEvent(e input.Event) tui.Cmd {
	switch ev := e.(type) {
	case input.MouseEvent:
		switch ev.Button {
		case input.MouseWheelUp:
			w.scrollOffset = max0(w.scrollOffset - helpScrollStep)
		case input.MouseWheelDown:
			w.scrollOffset += helpScrollStep
		}
	case input.KeyEvent:
		switch {
		case ev.Key == input.KeyEsc, ev.Rune == '?', ev.Rune == 'q':
			// Safe to claim these here (unlike a global hotkey elsewhere
			// in this package): widget.Modal claims focus exclusively for
			// its body while open, so nothing else could receive this key
			// instead.
			return func() tui.Msg { return closeHelpMsg{} }
		case ev.Key == input.KeyPgUp:
			w.scrollOffset = max0(w.scrollOffset - max0(w.lastHeight-1))
		case ev.Key == input.KeyPgDown:
			w.scrollOffset += max0(w.lastHeight - 1)
		}
	}
	return nil
}

func (w *helpWidget) Focusable() bool { return true }
func (w *helpWidget) SetFocused(bool) {}
