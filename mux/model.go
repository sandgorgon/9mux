// Package mux is a minimizable multi-pane multiplexer built on tui's
// retained widget.Terminal, arranged in a 2D split tree (see
// splitNode), each with an always-visible title-bar row that toggles
// it between full size and collapsed-to-title-bar.
//
// Almost every pane hosts a real pty-attached process — a shell, 9sh,
// htop, vim directly, anything exec'able — via widget.Terminal,
// configured by name via package config's presets (see Spec). The one
// deliberate exception is a 9P-browsing pane (see browse.go): points a
// p9/client connection at a 9P root (typically a running 9sh's
// -listen-unix socket) instead of hosting a process, rendering a plain
// directory listing or — when a directory's shape matches 9sh's
// job-control protocol — a job table. This is "Option 4" from the
// project's own design notes: the namespace-aware capability 9sh's old
// pane package had, reproduced without 9mux ever depending on 9sh
// itself. Spec/paneState carry exactly this one more variant, nothing
// more general — everything else in this package (the split tree,
// pane navigation, minimize/zoom/resize, reconcile keying) treats a browsing
// pane exactly like any other.
//
// Minimizing is a click/Enter action on a pane's title bar, not a
// global hotkey: tui.App delivers every key to both Model.Update and
// the focused widget at once, with no way to suppress the latter — a
// hotkey pressed while a pane is focused would be forwarded straight
// into the hosted process right alongside whatever Update did with it.
// For the same reason there are no global pane-jump hotkeys (F1-F9 was
// one, and was removed: terminal emulators keep function keys for
// themselves, and htop/mc/vim use them too, so a press both did the
// program's job and jumped panes). Moving between panes goes through
// the title bar instead, where a key can be handled without leaking
// anywhere: Ctrl+\ in a Terminal pane (its release key, reported to
// Update as tui.ReleaseMsg) lands on that pane's own title bar, whose
// n/p/1-9/a keys (see navKeyMsg) then jump focus straight into another
// pane's content. Panes are arranged in a layout tree (see splitNode), not a flat
// list; every node in that tree — interior split or pane leaf — keeps
// an explicit, stable key at every level: reconcile.go's key matching
// is scoped per-parent, so an unkeyed ancestor whose position (or, here,
// whose very identity across a tree restructuring) shifts would discard
// and rebuild everything beneath it — including a live Terminal's pty —
// even though the leaf node itself carried a key. See
// appendTopLevelRow's doc comment for the concrete case this guards
// against.
package mux

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sandgorgon/tui/cell"
	"github.com/sandgorgon/tui/input"
	"github.com/sandgorgon/tui/layout"
	"github.com/sandgorgon/tui/style"
	"github.com/sandgorgon/tui/tui"
	"github.com/sandgorgon/tui/widget"

	"github.com/sandgorgon/9mux/config"
)

// Spec describes a pane to create, at startup (New) or later (AddPane):
// a title plus exactly one of Argv (a pty-hosted process — the common
// case) or Browse (a 9P-browsing pane — see browse.go). Argv is a
// template, not a ready-to-run command: it's only turned into an
// *exec.Cmd by newPaneState, once a pane id actually exists, since
// spawn-time tokens ({id}, $MUX_PID — see expandSpawnTokens) need that
// id to expand. This is why Spec can't just carry a pre-built
// *exec.Cmd the way it used to — SpecFromPreset runs well before any
// pane id exists (on every control-strip render, and inside the
// digit-key handler), so nothing at that point knows what to expand
// {id} to.
type Spec struct {
	Title  string
	Argv   []string
	Browse *BrowseSpec

	// BrowseCompanion is a second, unexpanded 9P address template
	// (may itself contain {id}/$MUX_PID) that a command preset (Argv
	// set) can carry — see config.Preset.BrowseCompanion. Resolved by
	// newPaneState alongside Argv and stashed on paneState.
	// browseCompanion, which is what the title bar's 'b' key actually
	// splits off. Never set alongside Browse.
	BrowseCompanion *BrowseSpec
}

// SpecFromPreset builds a Spec from a configured preset (see package
// config) — the control strip's "+" buttons and the title-bar split
// flow's digit picker both go through this.
func SpecFromPreset(p config.Preset) Spec {
	if p.Browse != nil {
		return Spec{Title: p.Name, Browse: &BrowseSpec{Network: p.Browse.Network, Addr: p.Browse.Addr}}
	}
	s := Spec{Title: p.Name, Argv: p.Argv}
	if p.BrowseCompanion != nil {
		s.BrowseCompanion = &BrowseSpec{Network: p.BrowseCompanion.Network, Addr: p.BrowseCompanion.Addr}
	}
	return s
}

// muxPID is 9mux's own process id, substituted for $MUX_PID by
// expandSpawnTokens — lets a preset give each pane a socket path
// that's unique across multiple concurrently running 9mux instances,
// not just across panes within one of them (that part comes from
// {id}).
var muxPID = os.Getpid()

// expandSpawnTokens resolves the two spawn-time tokens a preset's argv
// may contain: {id} (this pane's own id, unique within this 9mux
// instance) and $MUX_PID (this 9mux process's pid, unique across
// instances). Plain string substitution, not shell expansion — argv is
// still exec'd directly (see newPaneState), so this needs no shell and
// can't be confused by shell quoting rules.
func expandSpawnTokens(argv []string, id int) []string {
	out := make([]string, len(argv))
	for i, a := range argv {
		a = strings.ReplaceAll(a, "{id}", strconv.Itoa(id))
		a = strings.ReplaceAll(a, "$MUX_PID", strconv.Itoa(muxPID))
		out[i] = a
	}
	return out
}

type paneState struct {
	id        int
	title     string
	minimized bool
	exited    bool
	exitErr   error

	// programTitle is the window title the hosted program last set
	// (OSC 0/1/2 — a shell's user@host:cwd, an editor's file name),
	// shown after title in the title bar; see displayTitle.
	programTitle string

	// awaitingSplitKind is true between a beginSplitMsg (d/r pressed) and
	// whatever resolves it (a digit key picking a configured preset ->
	// splitPaneMsg, or anything else -> cancelSplitMsg) — see paneNode's
	// title-bar key handler, which is the only thing that reads or sets
	// this via those two Msg types.
	awaitingSplitKind bool
	awaitingSplitDir  layout.Direction

	// awaitingBrowseSplit is the 'b' key's own two-step flow, mirroring
	// awaitingSplitKind: true between a beginBrowseSplitMsg ('b'
	// pressed on a pane with a browseCompanion) and whatever resolves
	// it (a 'd'/'r' keypress picking the new browsing sibling's
	// direction -> splitPaneMsg, or anything else -> cancelSplitMsg,
	// which clears both this and awaitingSplitKind). No digit step
	// needed here — unlike beginSplitMsg, the sibling's spec is
	// already fixed (browseCompanion), only its direction is asked.
	awaitingBrowseSplit bool

	// label is a name the user gave this pane (the title bar's 'l'),
	// shown in place of programTitle — see displayTitle. editingLabel
	// is true while the title bar is taking typed text for it, with
	// labelDraft holding what's been typed so far; see labelEditMsg.
	label        string
	editingLabel bool
	labelDraft   string

	// Exactly one of command/browse is set — see Spec's own doc
	// comment. command drives paneNode's widget.Terminal branch;
	// browse drives its browseNode branch (see browse.go).
	command *exec.Cmd
	browse  *browseState

	// browseCompanion is a resolved (post-{id}/$MUX_PID substitution)
	// 9P address, set only alongside command when the originating
	// Spec carried a BrowseCompanion — see Spec's own doc comment.
	// The title bar's 'b' key splits it off as a sibling browsing
	// pane; nil means that key does nothing on this pane.
	browseCompanion *BrowseSpec
}

// splitNode is one node of the pane-layout tree: either a leaf
// (paneID != 0, referencing a paneState by id — the actual per-pane
// business state lives there, not here) or an interior split (paneID
// == 0, dir meaningful, children the panes/sub-splits it arranges
// along that axis). This is deliberately a separate structure from
// paneState/m.panes: paneState is "what does this pane hold", the
// tree is "where does it sit" — the two vary independently (a pane's
// own state doesn't change when it's moved to a different split).
//
// Every splitNode, leaf or interior, gets its own stable id, used as
// that node's tui.Node.Key in renderSplit. This is load-bearing, not
// cosmetic: reconcile.go's key matching is scoped per-parent (see
// tui/reconcile.go's reconcileChildren), so an interior node's own
// identity has to stay stable across frames for its *children's*
// retained state (a live Terminal's pty in particular) to survive.
// See appendTopLevelRow's doc comment for the concrete case this
// guards against.
type splitNode struct {
	id       int
	paneID   int // >0 for a leaf; 0 for an interior split
	dir      layout.Direction
	children []splitChild
}

// splitChild pairs a splitNode with its weight (layout.Fill(weight))
// within the parent split — a minimized leaf overrides this to
// layout.Length(1) at render time instead; see renderSplit.
type splitChild struct {
	weight int
	node   *splitNode
}

// Model is the multiplexer's tui.Model.
type Model struct {
	panes       []*paneState
	nextID      int
	root        *splitNode // the pane-layout tree; see splitNode's doc comment
	nextSplitID int
	presets     []config.Preset // for the control strip's "+" buttons and the split-flow digit picker
	theme       style.Theme     // for the help modal and Terminal's scrollback indicator; bars use fixed colors — see barStyle

	// nextSplitDir is the direction the next control-strip "+" addition
	// splits along — see addPaneMsg's handling in Update. Alternated
	// after every use (Horizontal, Vertical, Horizontal, ...) so
	// repeated "+" clicks grow the tree in both dimensions instead of
	// only ever deepening one axis, the same 2D tiling a title-bar d/r
	// split already gives, now for "+" too.
	nextSplitDir layout.Direction

	// zoomedID is the id of the pane currently filling the whole
	// content area (0 = no zoom) — see toggleZoomMsg and childConstraint.
	// Every other pane stays mounted in the tree (never removed from
	// View()'s output), just collapsed to Length(0) — the same
	// preserve-retained-state-by-collapsing-not-removing approach
	// per-pane minimize already established, applied to every sibling
	// off the zoomed pane's path at once, deliberately not limited to
	// panes sitting along a Vertical axis the way minimize is.
	zoomedID int

	// redrawTickRunning tracks whether a redrawTickCmd chain is already
	// in flight — every pane is a live widget.Terminal, so this simply
	// runs for as long as at least one pane exists at all (no per-kind
	// gating needed, unlike 9sh's own pane package this was extracted
	// from, which only needed it for its one pty-hosted Kind). See
	// redrawTickCmd's doc comment for why this exists at all.
	redrawTickRunning bool

	// helpOpen is whether the built-in help screen (see help.go) is
	// currently shown, as a widget.Modal overlay in View() — toggled by
	// the control strip's "help" button (toggleHelpMsg) or closed from
	// inside the modal itself (closeHelpMsg; see helpWidget.HandleEvent
	// for why Esc/'?'/'q' are safe to claim there but not as a global
	// hotkey elsewhere in this package).
	helpOpen bool

	// focusReq is a focus change the Update that just ran wants applied
	// (index + 1; 0 = none), reported through RequestedFocus. tui applies
	// it synchronously inside the same Dispatch instead of through a
	// tui.SetFocusCmd, so keys already waiting behind the one that asked
	// (a paste, type-ahead, a macro) reach the widget it moved focus to,
	// not the one it left — on a title bar those keys are commands (x
	// closes the pane), in a shell they're text. Cleared at the start of
	// every Update, so it only ever reflects the Update that set it.
	focusReq int

	// focusedKey mirrors tui.FocusAware's SetFocusedKey — see that
	// method's doc comment for why a *string (allocated once in New,
	// like panes' own []*paneState pointers) rather than a plain string
	// field: SetFocusedKey is called directly by App.render() on
	// whatever Model App already holds, entirely outside the normal
	// "Update returns a new Model value, App replaces a.model" flow
	// every other field relies on — a plain field's mutation would be
	// silently discarded the moment SetFocusedKey returns, since every
	// Update-produced Model is its own copy. Mutating through the
	// shared pointer instead means every copy of this Model sees the
	// same underlying string.
	focusedKey *string
}

// New builds a Model seeded with the given panes. presets is used to
// build the control strip's "+" buttons and the title-bar split flow's
// digit picker (see SpecFromPreset) — pass whatever package config.Load
// returned.
//
// The theme is picked once, at startup, from $COLORFGBG (style.
// DetectAppearance's own doc comment explains why that heuristic and
// not a real query — there's no escape sequence every terminal answers
// for "what's your background color"), defaulting to Dark on anything
// unparseable. 9mux doesn't re-detect this mid-session (a user whose
// terminal theme changes while it's running would need to restart it
// to pick up the new autodetection result — not worth polling for).
// There's deliberately no way to flip it by hand: since v0.3.0 the
// bars use fixed colors (see barStyle), so the theme only reaches the
// help modal's border and Terminal's scrollback indicator, and a
// control-strip button for that did nothing anyone could see.
func New(presets []config.Preset, appearanceEnv func(string) string, specs ...Spec) Model {
	m := Model{presets: presets, theme: style.Default(style.DetectAppearance(appearanceEnv)), nextSplitDir: layout.Horizontal, focusedKey: new(string)}
	// root is created once, up front, as an (initially empty) Vertical
	// split — never replaced or re-wrapped afterward. The seed panes
	// passed in here (specs) are appended straight to it, since there's
	// nothing yet to split off of; every pane added later, whether via
	// a title-bar d/r split or a control-strip "+" (see addPaneMsg in
	// Update), goes through splitPane instead, reparenting into a fresh
	// interior split rather than appending another root sibling. This
	// is what appendTopLevelRow's doc comment is about — root's
	// identity has to be stable from the very first frame, or promoting
	// a lone leaf into a wrapping split later would change that leaf's
	// parent and discard its retained state (a live Terminal's pty
	// included).
	m.nextSplitID++
	m.root = &splitNode{id: m.nextSplitID, dir: layout.Vertical}
	for _, s := range specs {
		m = m.withNewPane(s)
	}
	// Init (called separately by the App, from this same starting
	// Model) starts the actual first redrawTickCmd whenever there's at
	// least one seed pane; set the flag here so it's already true
	// before Update ever runs, keeping the two in sync from frame one.
	m.redrawTickRunning = len(m.panes) > 0
	return m
}

type redrawTickMsg struct{}

// redrawInterval balances "pane output shows up promptly" against
// redraw overhead — see redrawTickCmd's doc comment.
const redrawInterval = 50 * time.Millisecond

// redrawTickCmd self-reschedules (see redrawTickMsg's handling in
// Update) for as long as at least one pane is mounted. widget.
// Terminal's own doc comment explains why this is needed: a hosted
// pty's output updates the widget's internal vt.Screen state
// continuously in a background goroutine, but that only becomes
// visible the next time the App happens to render a frame for any
// other reason. Without this, a pane's output from a command only
// appeared after some unrelated keypress forced a redraw (e.g. the
// *next* Enter, not the one that ran the command).
func redrawTickCmd() tui.Cmd {
	return func() tui.Msg {
		time.Sleep(redrawInterval)
		return redrawTickMsg{}
	}
}

// withTickIfNeeded starts a redrawTickCmd chain alongside cmd if none
// is already running on next — every pane needs it (all are live
// widget.Terminal instances), so unlike 9sh's own pane package this
// was extracted from, there's no per-Kind gate here. Shared by every
// pane-creation path (splitPaneMsg, both addPaneMsg branches) so they
// can't each start their own redundant chain.
func withTickIfNeeded(next Model, cmd tui.Cmd) (Model, tui.Cmd) {
	if next.redrawTickRunning {
		return next, cmd
	}
	next.redrawTickRunning = true
	if cmd == nil {
		return next, redrawTickCmd()
	}
	return next, tui.Batch(cmd, redrawTickCmd())
}

func (m Model) withNewPane(s Spec) Model {
	m.nextID++
	p := newPaneState(m.nextID, s)
	m.panes = append(m.panes, p)
	m.appendTopLevelRow(&splitNode{paneID: p.id})
	return m
}

// newPaneState builds a fresh paneState from spec — shared by
// withNewPane (top-level "+" additions) and splitPane (splitting an
// existing pane), so both construct a pane identically.
func newPaneState(id int, s Spec) *paneState {
	p := &paneState{id: id, title: s.Title}
	if s.Browse != nil {
		p.browse = &browseState{network: s.Browse.Network, addr: s.Browse.Addr}
		return p
	}
	argv := expandSpawnTokens(s.Argv, id)
	p.command = exec.Command(argv[0], argv[1:]...)
	if s.BrowseCompanion != nil {
		addr := expandSpawnTokens([]string{s.BrowseCompanion.Addr}, id)[0]
		p.browseCompanion = &BrowseSpec{Network: s.BrowseCompanion.Network, Addr: addr}
	}
	return p
}

// appendTopLevelRow adds leaf as a new full-width row at the bottom of
// the pane stack — used only for New's seed panes (specs), which have
// nothing yet to split off of. Every pane added afterward, whether via
// a title-bar d/r split or a control-strip "+" (see addPaneMsg in
// Update), goes through splitPane instead, so this stays a
// construction-time-only path, not a general "add a pane" one. Always
// appends to m.root's existing children slice, never replaces or
// re-wraps m.root itself: m.root's identity is fixed once, in New,
// specifically so this never has to "promote" an existing lone child
// into a new wrapping split node — doing so would change that child's
// parent from reconcile's point of view (even though the child keeps
// its own stable key), discarding its retained widget state, a live
// Terminal's pty included. Appending a sibling to an already-stable,
// already-keyed parent is the well-supported case instead.
func (m *Model) appendTopLevelRow(leaf *splitNode) {
	m.root.children = append(m.root.children, splitChild{weight: defaultPaneWeight, node: leaf})
}

// closePane removes id's pane entirely — from both the flat store and
// the layout tree — relying on tui's reconciler to dispose its retained
// widget state (a Terminal's live pty included) once its Node simply
// stops appearing in the tree, the same disposeTree mechanism that
// already runs for any other tree shrink. Closing the last remaining
// pane quits, the same way the quit button already does — there's no
// sensible empty-screen state to design for instead.
//
// Focus is requested explicitly onto the title bar of the pane that
// takes the closed one's place (the next in paneOrder, else the new
// last), rather than left to tui's keep-the-same-index clamping. Beyond
// picking a consistent spot (clamping put focus on the previous pane's
// content when the last pane closed), the request is what makes the
// focus marker show right away: tui reports the focused key one render
// behind (see SetFocusedKey), so the single render after a tree-shrinking
// Update still names the closed pane's title bar and no pane would look
// focused until the next key. The render applyFocusRequest triggers
// reads the key from the new tree instead.
func (m Model) closePane(id int) (Model, tui.Cmd) {
	if m.find(id) == nil {
		return m, nil
	}
	pos := slices.Index(m.paneOrder(), id)
	panes := make([]*paneState, 0, len(m.panes))
	for _, p := range m.panes {
		if p.id != id {
			panes = append(panes, p)
		}
	}
	m.panes = panes
	m.root = removeLeafFromTree(m.root, id)
	if m.zoomedID == id {
		m.zoomedID = 0
	}
	if len(m.root.children) == 0 {
		return m, tui.Quit()
	}
	if n := len(m.paneOrder()); n > 0 {
		pos = min(max(pos, 0), n-1)
		m.focusReq = m.controlStripFocusables() + pos*2 + 1 // title index, stored +1
	}
	return m, nil
}

// removeLeafFromTree returns n with the leaf for paneID removed.
// Deliberately does *not* collapse an interior node left with only one
// (or zero) children into its own parent's slot — that would "unwrap"
// the remaining child into its grandparent's child list, changing that
// child's parent from reconcile's point of view even though the child
// keeps its own stable key, exactly appendTopLevelRow's promote-a-leaf
// risk, just in reverse. A leftover single-child interior node is
// harmless: Box lays out however many children it actually has, so a
// lone child still gets the whole available space.
//
// An interior node left with *no* children is different and is dropped
// from its parent: it would otherwise keep its weight there and lay out
// as a blank region the remaining panes never reclaim (closing both
// halves of a split did exactly that). Dropping it moves no surviving
// node to a new parent, so it carries none of the unwrap risk above.
// The root itself is never dropped — closePane checks it for no
// children to know the last pane closed.
func removeLeafFromTree(n *splitNode, paneID int) *splitNode {
	if n == nil {
		return nil
	}
	if n.paneID != 0 {
		if n.paneID == paneID {
			return nil
		}
		return n
	}
	kept := make([]splitChild, 0, len(n.children))
	for _, c := range n.children {
		updated := removeLeafFromTree(c.node, paneID)
		if updated == nil || (updated.paneID == 0 && len(updated.children) == 0) {
			continue
		}
		kept = append(kept, splitChild{weight: c.weight, node: updated})
	}
	n.children = kept
	return n
}

// splitPane replaces id's own tree slot with a new interior split
// containing id's existing pane and a fresh pane built from spec along
// dir, giving the pair equal weight. Returns the new pane too (nil if
// id wasn't found, in which case m is returned unchanged).
//
// Splitting a pane that currently holds retained widget state (a live
// Terminal's pty in particular) preserves that state across the
// reparent — see tui's own whole-tree key index fallback
// (sandgorgon/tui#3), which is what makes this safe.
func (m Model) splitPane(id int, dir layout.Direction, spec Spec) (Model, *paneState) {
	if orig := m.find(id); orig == nil {
		return m, nil
	} else {
		orig.awaitingSplitKind = false
		orig.awaitingBrowseSplit = false
	}
	m.nextID++
	newPane := newPaneState(m.nextID, spec)
	m.panes = append(m.panes, newPane)
	m.nextSplitID++
	splitLeaf(m.root, id, dir, &splitNode{paneID: newPane.id}, m.nextSplitID)
	return m, newPane
}

// splitLeaf walks n looking for the direct child whose leaf is
// targetPaneID, and if found, replaces that child's node in place with
// a new interior split (id newSplitID, direction dir) containing the
// original node and newLeaf, each starting at defaultPaneWeight —
// preserving the outer splitChild's own weight in its parent unchanged.
// Reports whether the target was found (and thus split).
func splitLeaf(n *splitNode, targetPaneID int, dir layout.Direction, newLeaf *splitNode, newSplitID int) bool {
	if n == nil || n.paneID != 0 {
		return false
	}
	for i, c := range n.children {
		if c.node.paneID == targetPaneID {
			wrapped := &splitNode{
				id:  newSplitID,
				dir: dir,
				children: []splitChild{
					{weight: defaultPaneWeight, node: c.node},
					{weight: defaultPaneWeight, node: newLeaf},
				},
			}
			n.children[i] = splitChild{weight: c.weight, node: wrapped}
			return true
		}
		if splitLeaf(c.node, targetPaneID, dir, newLeaf, newSplitID) {
			return true
		}
	}
	return false
}

// defaultPaneWeight is every new pane's starting weight — deliberately
// not 1: 1 is also resizePane's own floor (layout.Fill needs a positive
// weight to mean anything, and tui's own layout.Split floors Fill's
// weight at 1 internally too), so a pane starting at the resize floor
// would make '-' and '<' no-ops from the very first press. Starting well
// above the floor instead gives them real headroom before they hit that
// limit, and '+' and '>' symmetric room to grow.
const defaultPaneWeight = 4

// resizePane resizes pane id along dir (Vertical: height, Horizontal:
// width) by adjusting a weight in the nearest split enclosing it that
// runs along dir. That may be a split further up than id's own parent:
// widening one pane of a stack widens the whole column it sits in. A
// no-op if nothing beside (or above/below) id can trade space with it.
func (m Model) resizePane(id int, dir layout.Direction, delta int) Model {
	adjustWeight(m.root, id, dir, delta)
	return m
}

// adjustWeight does resizePane's work on n's subtree: the weight changed
// is that of the child containing targetPaneID, clamped to a minimum of
// 1 (layout.Fill needs a positive weight to mean anything). Splits with
// a single child (see removeLeafFromTree) are passed over, since a
// weight there has nothing to trade against. Reports whether a split
// along dir was found.
func adjustWeight(n *splitNode, targetPaneID int, dir layout.Direction, delta int) bool {
	if n == nil || n.paneID != 0 {
		return false
	}
	for i, c := range n.children {
		if !subtreeContainsPane(c.node, targetPaneID) {
			continue
		}
		// Deeper splits first, so the nearest one to the pane wins.
		if adjustWeight(c.node, targetPaneID, dir, delta) {
			return true
		}
		if n.dir != dir || len(n.children) < 2 {
			return false
		}
		n.children[i].weight = max(c.weight+delta, 1)
		return true
	}
	return false
}

// paneOrder returns every pane id in the same depth-first, left-to-
// right document order tui's own reconciler visits the tree in
// (matching renderSplit's traversal exactly, since both walk
// n.children in the same stored order) — this is the order Tab
// visits panes in, and so also the order the title bars' [N] numbering
// and navKeyMsg's n/p/digit keys rely on.
func (m Model) paneOrder() []int {
	var order []int
	var walk func(n *splitNode)
	walk = func(n *splitNode) {
		if n == nil {
			return
		}
		if n.paneID != 0 {
			order = append(order, n.paneID)
			return
		}
		for _, c := range n.children {
			walk(c.node)
		}
	}
	walk(m.root)
	return order
}

// addPaneTarget reports which pane a control-strip "+" should split —
// the last pane in paneOrder()'s document order, or false if there are
// none at all. "Last in document order" rather than "whatever's
// focused" is a deliberate simplification, not a placeholder for a
// better answer: tui.Model.Update has no way to learn which widget
// currently has focus. Splitting off the last pane instead needs no
// such visibility and is fully deterministic from Model's own state.
func addPaneTarget(m Model) (int, bool) {
	order := m.paneOrder()
	if len(order) == 0 {
		return 0, false
	}
	return order[len(order)-1], true
}

// releasedFromTerminal reports whether key is a pane's Terminal-content
// key (paneKey(id, "term")) — the only widget that releases focus via
// tui.ReleaseMsg.
func releasedFromTerminal(key any) bool {
	s, ok := key.(string)
	return ok && strings.HasPrefix(s, "pane-") && strings.HasSuffix(s, "-term")
}

// RequestedFocus implements tui.FocusRequester — see Model.focusReq.
func (m Model) RequestedFocus() (int, bool) { return m.focusReq - 1, m.focusReq > 0 }

// focusPane requests focus on pane id's content, first making sure
// it can actually be seen: a minimized pane is restored, and while a
// pane is zoomed the zoom follows focus to the target instead of
// leaving focus on a collapsed, invisible pane. Its focus index comes
// from the same layout controlStripFocusables documents: every pane
// contributes its title bar then its content, in paneOrder().
func (m Model) focusPane(id int) (tui.Model, tui.Cmd) {
	pos := -1
	for i, pid := range m.paneOrder() {
		if pid == id {
			pos = i
			break
		}
	}
	p := m.find(id)
	if pos < 0 || p == nil {
		return m, nil
	}
	p.minimized = false
	if m.zoomedID != 0 {
		m.zoomedID = id
	}
	m.focusReq = m.controlStripFocusables() + pos*2 + 1 + 1 // content index, stored +1
	return m, nil
}

// navKeyMsg maps a key pressed on pane id's title bar to the Msg that
// navigates: n/Right/Down and p/Left/Up step to the next/previous pane
// in document order (wrapping), 1-9 pick pane N (matching the [N] in
// each title bar), a goes to the control strip, and Esc or Ctrl+\ go
// back into this pane. Any navigation lands directly in the target's
// content, one keystroke after Ctrl+\ — there is no separate mode to
// leave, since focus itself is the mode. Letters and digits require no
// Ctrl/Alt so they can't shadow a modified chord; nil means the key
// isn't a navigation key.
func (m Model) navKeyMsg(id int, ke input.KeyEvent) tui.Msg {
	order := m.paneOrder()
	pos := -1
	for i, pid := range order {
		if pid == id {
			pos = i
		}
	}
	if pos < 0 {
		return nil
	}
	if ke.Key == input.KeyEsc || ke == (input.KeyEvent{Rune: '\\', Mod: input.ModCtrl}) {
		return focusPaneMsg{id: id}
	}
	step := func(delta int) tui.Msg {
		return focusPaneMsg{id: order[(pos+delta+len(order))%len(order)]}
	}
	switch ke.Key {
	case input.KeyRight, input.KeyDown:
		return step(1)
	case input.KeyLeft, input.KeyUp:
		return step(-1)
	}
	if ke.Key != input.KeyNone || ke.Mod&(input.ModCtrl|input.ModAlt) != 0 {
		return nil
	}
	switch {
	case ke.Rune == 'n':
		return step(1)
	case ke.Rune == 'p':
		return step(-1)
	case ke.Rune == 'a':
		return focusControlStripMsg{}
	case ke.Rune >= '1' && ke.Rune <= '9':
		if n := int(ke.Rune - '0'); n <= len(order) {
			return focusPaneMsg{id: order[n-1]}
		}
	}
	return nil
}

// otherDirection flips Horizontal<->Vertical — see Model.nextSplitDir.
func otherDirection(d layout.Direction) layout.Direction {
	if d == layout.Horizontal {
		return layout.Vertical
	}
	return layout.Horizontal
}

// Init kicks off the first redrawTickCmd if any seed pane exists, plus
// a connectBrowseCmd for any seed pane that's a 9P-browsing pane (see
// browse.go) — the same connection kickoff splitPaneMsg/addPaneMsg
// trigger for a pane added later.
func (m Model) Init() tui.Cmd {
	cmds := make([]tui.Cmd, 0, len(m.panes)+1)
	if m.redrawTickRunning {
		cmds = append(cmds, redrawTickCmd())
	}
	for _, p := range m.panes {
		cmds = append(cmds, connectCmdForPane(p))
	}
	return tui.Batch(cmds...)
}

// idleWindowTitle is the window title while no pane has focus (the
// control strip does).
const idleWindowTitle = "9mux"

// WindowTitle implements tui.WindowTitler: the real terminal's window
// title is the focused pane's title-bar name (displayTitle: preset, then
// its label or its program's own title), or just "9mux" while no pane
// has focus. tui.App.Run reads it after every redraw, so after
// SetFocusedKey has seen the latest focus, writes it when it changes,
// and restores the terminal's previous title when 9mux exits.
func (m Model) WindowTitle() string {
	for _, p := range m.panes {
		if m.paneHasFocus(p.id) {
			return idleWindowTitle + ": " + displayTitle(p)
		}
	}
	return idleWindowTitle
}

type toggleMinimizeMsg struct{ id int }

// focusPaneMsg moves keyboard focus into pane id's content — produced
// by a title bar's navigation keys (navKeyMsg). focusControlStripMsg
// does the same for the control strip's first button.
type focusPaneMsg struct{ id int }
type focusControlStripMsg struct{}
type closePaneMsg struct{ id int }

// beginSplitMsg starts the two-step split flow on id's title bar: dir
// is already chosen (d/r), the next keypress on that same title bar
// picks the new sibling's preset by digit (1-9, in config order) or
// cancels.
type beginSplitMsg struct {
	id  int
	dir layout.Direction
}

// beginBrowseSplitMsg starts the 'b' key's own two-step split flow on
// id's title bar (only reachable when that pane has a
// browseCompanion): the next keypress picks the new browsing
// sibling's direction ('d' or 'r') or cancels — see
// paneState.awaitingBrowseSplit.
type beginBrowseSplitMsg struct{ id int }

// cancelSplitMsg abandons an in-progress beginSplitMsg or
// beginBrowseSplitMsg without splitting — any title-bar key that
// isn't a recognized preset digit (awaitingSplitKind) or 'd'/'r'
// (awaitingBrowseSplit) produces this; it clears whichever of the two
// flows was actually active.
type cancelSplitMsg struct{ id int }

// splitPaneMsg actually performs the split: id's pane gets a new
// sibling along dir, built from spec.
type splitPaneMsg struct {
	id   int
	dir  layout.Direction
	spec Spec
}

// resizePaneMsg grows or shrinks id's pane along dir — see resizePane.
type resizePaneMsg struct {
	id    int
	dir   layout.Direction
	delta int
}
type paneExitedMsg struct {
	id  int
	err error
}
type addPaneMsg struct{ spec Spec }
type quitRequestedMsg struct{}

// paneTitleMsg reports a new window title set by pane id's program.
type paneTitleMsg struct {
	id    int
	title string
}

// paneClipboardMsg carries text a pane's program asked to copy.
type paneClipboardMsg struct{ text string }
type toggleHelpMsg struct{}
type closeHelpMsg struct{}

// toggleZoomMsg zooms id to fill the whole content area, or un-zooms
// it back to the normal split layout if it's already the zoomed pane
// — see Model.zoomedID.
type toggleZoomMsg struct{ id int }

// AddPane returns a Msg that adds a new pane, splitting off the last
// pane in document order (see addPaneTarget) rather than appending a
// root-level row.
func AddPane(s Spec) tui.Msg { return addPaneMsg{spec: s} }

func (m Model) Update(msg tui.Msg) (tui.Model, tui.Cmd) {
	next, cmd := m.update(msg)
	if nm, ok := next.(Model); ok {
		normalizeMinimized(nm.root, nm)
	}
	return next, cmd
}

func (m Model) update(msg tui.Msg) (tui.Model, tui.Cmd) {
	m.focusReq = 0
	switch mm := msg.(type) {
	case tui.ReleaseMsg:
		// Ctrl+\ in a Terminal pane. tui has already moved focus onward
		// (to the next pane's title bar, or the control strip); steer it
		// to this pane's own title bar instead, which is the navigation
		// home (see navKeyMsg). The title bar sits immediately before
		// its content in focus order — the same two-focusables-per-pane
		// layout focusPane's index math relies on.
		if releasedFromTerminal(mm.FromKey) && mm.FromIndex > 0 {
			m.focusReq = mm.FromIndex // index FromIndex-1, stored +1
			return m, nil
		}
	case focusPaneMsg:
		return m.focusPane(mm.id)
	case focusControlStripMsg:
		// The strip is hidden while a pane is zoomed (see View), so
		// reaching it means leaving zoom -- otherwise focus would land
		// on an invisible button.
		m.zoomedID = 0
		m.focusReq = 1 // index 0, stored +1
		return m, nil
	case closePaneMsg:
		return m.closePane(mm.id)
	case beginSplitMsg:
		if p := m.find(mm.id); p != nil {
			p.awaitingSplitKind = true
			p.awaitingSplitDir = mm.dir
		}
	case beginBrowseSplitMsg:
		if p := m.find(mm.id); p != nil {
			p.awaitingBrowseSplit = true
		}
	case cancelSplitMsg:
		if p := m.find(mm.id); p != nil {
			p.awaitingSplitKind = false
			p.awaitingBrowseSplit = false
		}
	case splitPaneMsg:
		next, newPane := m.splitPane(mm.id, mm.dir, mm.spec)
		if newPane == nil {
			return next, nil
		}
		return withTickIfNeeded(next, connectCmdForPane(newPane))
	case resizePaneMsg:
		return m.resizePane(mm.id, mm.dir, mm.delta), nil
	case toggleMinimizeMsg:
		if p := m.find(mm.id); p != nil && (p.minimized || m.hasOpenSibling(mm.id)) {
			p.minimized = !p.minimized
		}
	case beginLabelMsg:
		if p := m.find(mm.id); p != nil {
			p.editingLabel, p.labelDraft = true, p.label
		}
	case labelEditMsg:
		if p := m.find(mm.id); p != nil && p.editingLabel {
			editLabel(p, mm.ev)
		}
	case paneTitleMsg:
		if p := m.find(mm.id); p != nil {
			p.programTitle = mm.title
		}
	case paneClipboardMsg:
		// A program in a pane copied something (OSC 52 — 9sh's Ctrl+C/
		// Alt+C, an editor's clipboard register): pass it on to the real
		// terminal, as if the program were running there directly.
		return m, tui.CopyToClipboard(mm.text)
	case paneExitedMsg:
		if p := m.find(mm.id); p != nil {
			p.exited = true
			p.exitErr = mm.err
		}
	case addPaneMsg:
		// Splits the last pane in document order rather than appending
		// another root-level row — see addPaneTarget's doc comment.
		// Falls back to withNewPane only if there's truly no existing
		// pane to split off of, which shouldn't happen in practice (New
		// always seeds at least one) but keeps this total rather than
		// silently dropping the pane.
		target, ok := addPaneTarget(m)
		if !ok {
			next := m.withNewPane(mm.spec)
			return withTickIfNeeded(next, connectCmdForPane(next.panes[len(next.panes)-1]))
		}
		dir := m.nextSplitDir
		next, newPane := m.splitPane(target, dir, mm.spec)
		next.nextSplitDir = otherDirection(dir)
		if newPane == nil {
			return next, nil
		}
		return withTickIfNeeded(next, connectCmdForPane(newPane))
	case quitRequestedMsg:
		return m, tui.Quit()
	case toggleHelpMsg:
		m.helpOpen = !m.helpOpen
	case closeHelpMsg:
		m.helpOpen = false
	case toggleZoomMsg:
		if m.zoomedID == mm.id {
			m.zoomedID = 0
		} else if m.find(mm.id) != nil {
			m.zoomedID = mm.id
		}
	case redrawTickMsg:
		// redrawTickRunning keeps this to a single chain at a time;
		// reschedule while any pane still exists, or clear the flag and
		// let it die so a pane added later starts a fresh chain instead
		// of finding one it thinks is still running.
		if len(m.panes) > 0 {
			return m, redrawTickCmd()
		}
		m.redrawTickRunning = false
		return m, nil
	}
	if next, cmd, handled := m.handleBrowseMsg(msg); handled {
		return next, cmd
	}
	return m, nil
}

func (m Model) find(id int) *paneState {
	for _, p := range m.panes {
		if p.id == id {
			return p
		}
	}
	return nil
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max0(v int) int {
	if v < 0 {
		return 0
	}
	return v
}

// ---- view ----

func (m Model) View() tui.Node {
	// numbers is computed once per frame from the same paneOrder() that
	// navKeyMsg's digit keys resolve against — one source of truth for
	// "which pane is number N", not two traversals that could drift apart.
	numbers := make(map[int]int, len(m.panes))
	for i, id := range m.paneOrder() {
		numbers[id] = i + 1
	}
	// A zoomed pane drops the control strip so it reads as a plain
	// terminal under its own title bar. Length(0), not omitted: the
	// strip's focusables must stay in the tree, since focus indexes
	// (focusPane, InitialFocusAdvances) count them -- same reason
	// childConstraint collapses zoom's siblings instead of removing them.
	stripHeight := 1
	if m.zoomedID != 0 {
		stripHeight = 0
	}
	return tui.Box(layout.Vertical,
		tui.Child(layout.Length(stripHeight), m.controlStrip()),
		// true: m.root is always a Vertical split (New's own doc comment)
		// and is never itself a leaf, so this only ever matters for
		// root's direct children — matching reality, they can minimize.
		tui.Child(layout.Fill(1), m.renderSplit(m.root, numbers, true)),
		// Length(0): a widget.Modal's own assigned Rect is never used
		// (real drawing happens via PaintOverlay, a separate full-buffer
		// pass), so this deliberately takes no space in the normal Box
		// flow; its Node just needs to exist somewhere in the tree every
		// frame for App to find it.
		tui.Child(layout.Length(0), widget.Modal(helpNode(), widget.ModalOptions{
			Theme:          m.theme,
			Title:          "Help",
			Open:           m.helpOpen,
			Width:          78,
			Height:         24,
			OnOutsideClick: func() tui.Msg { return closeHelpMsg{} },
		})),
	)
}

// renderSplit renders n recursively: a leaf becomes that pane's own
// Node (already stably keyed by paneNode itself); an interior split
// becomes a Box along n.dir, one child per entry in n.children, keyed
// by n's own id. Side-by-side children (a Horizontal split) get a
// one-column '│' divider between them, since panes have no frame of
// their own; stacked ones need none, as each pane's title bar already
// separates it from the one above. While a pane is zoomed there are no
// dividers at all: zoom shows only the zoomed pane and its title bar.
// numbers is View()'s once-per-frame pane-number map, threaded down so
// paneNode can show a "[F#]" label without each leaf re-walking the
// whole tree itself.
//
// canMinimize is whether n itself (if it turns out to be a leaf) sits
// along a Vertical split axis — minimize collapses a pane's Length(1)
// along whichever axis n.dir is; that's a sensible "show just the
// title row" for a vertical stack, but collapsing a horizontally-split
// pane's *width* to one column just garbles its title sideways with no
// readable result. So a horizontally-split pane simply can't be
// minimized at all.
func (m Model) renderSplit(n *splitNode, numbers map[int]int, canMinimize bool) tui.Node {
	if n.paneID != 0 {
		return m.paneNode(m.find(n.paneID), numbers[n.paneID], canMinimize)
	}
	childCanMinimize := n.dir == layout.Vertical && len(n.children) > 1
	var children []tui.BoxChild
	for i, c := range n.children {
		if i > 0 && n.dir == layout.Horizontal && m.zoomedID == 0 {
			children = append(children, tui.Child(layout.Length(1),
				divider(fmt.Sprintf("%s-div-%d", splitKey(n.id), i), cell.Style{Fg: barIdle}, '│')))
		}
		children = append(children, tui.Child(m.childConstraint(c, childCanMinimize), m.renderSplit(c.node, numbers, childCanMinimize)))
	}
	return tui.Box(n.dir, children...).Key(splitKey(n.id))
}

// maxProgramTitle caps how many runes of a program's own title a title
// bar shows, so it never pushes the CMD tag and key hints off a narrow
// pane.
const maxProgramTitle = 32

// displayTitle is the title-bar name for p: its preset name, then the
// title its program set, if any and different — e.g. "shell:
// me@box: ~/src". A long program title keeps its start and end (host
// and the deepest directory, or an editor's file name and program),
// cut in the middle; control characters are dropped, since they'd
// corrupt the bar.
func displayTitle(p *paneState) string {
	if p.label != "" {
		return p.title + ": " + p.label
	}
	pt := stripControl(strings.TrimSpace(p.programTitle))
	if pt == "" || pt == p.title {
		return p.title
	}
	if r := []rune(pt); len(r) > maxProgramTitle {
		half := (maxProgramTitle - 1) / 2
		pt = string(r[:half]) + "…" + string(r[len(r)-(maxProgramTitle-1-half):])
	}
	return p.title + ": " + pt
}

// stripControl drops control characters, which would corrupt a title
// bar's single row.
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
}

// maxLabel caps a pane label's length, the same budget a program's own
// title gets (maxProgramTitle).
const maxLabel = maxProgramTitle

// labelEditMsg is one input event for pane id's label editor (see
// paneState.editingLabel): typed text or a paste appends, Backspace
// deletes, Enter saves (an empty label clears it), Esc cancels.
type labelEditMsg struct {
	id int
	ev input.Event
}

// beginLabelMsg starts editing pane id's label, from its current one.
type beginLabelMsg struct{ id int }

// editLabel applies one labelEditMsg to p.
func editLabel(p *paneState, e input.Event) {
	appendText := func(s string) {
		s = stripControl(strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " "))
		r := append([]rune(p.labelDraft), []rune(s)...)
		if len(r) > maxLabel {
			r = r[:maxLabel]
		}
		p.labelDraft = string(r)
	}
	switch ev := e.(type) {
	case input.PasteEvent:
		appendText(ev.Text)
	case input.KeyEvent:
		switch {
		case ev.Key == input.KeyEnter:
			p.label = strings.TrimSpace(p.labelDraft)
			p.editingLabel, p.labelDraft = false, ""
		case ev.Key == input.KeyEsc:
			p.editingLabel, p.labelDraft = false, ""
		case ev.Key == input.KeyBackspace:
			if r := []rune(p.labelDraft); len(r) > 0 {
				p.labelDraft = string(r[:len(r)-1])
			}
		case ev.Key == input.KeyNone && ev.Rune != 0 && ev.Mod&(input.ModCtrl|input.ModAlt) == 0:
			appendText(string(ev.Rune))
		}
	}
}

// minimizeGesture reports whether e asks to minimize or restore a
// pane from its title bar: Enter, or a left click on the ▾/▸ arrow
// (the two columns at arrowX). A click anywhere else on the title only
// focuses it, so clicking a stacked pane's title to reach CMD mode
// doesn't also collapse it. Space doesn't count, unlike clicked():
// on a title bar it's too easy to press while meaning to type.
func minimizeGesture(e input.Event, arrowX int) bool {
	switch ev := e.(type) {
	case input.KeyEvent:
		return ev.Key == input.KeyEnter
	case input.MouseEvent:
		return ev.Button == input.MouseLeft && !ev.Drag && ev.X >= arrowX && ev.X < arrowX+2
	}
	return false
}

// chevronColumn is the ▾/▸ arrow's column in a title bar: after the
// 2-column focus marker and, for panes 1-9, the "[N] " number.
func chevronColumn(number int) int {
	if number >= 1 && number <= 9 {
		return 2 + len("[N] ")
	}
	return 2
}

// hasOpenSibling reports whether pane id's stack holds another pane, or
// a nested split, that isn't minimized — minimizing id must leave
// something open, or the space it gives up would be left blank.
func (m Model) hasOpenSibling(id int) bool {
	parent := parentOf(m.root, id)
	if parent == nil {
		return false
	}
	for _, c := range parent.children {
		if c.node.paneID == id {
			continue
		}
		if c.node.paneID == 0 {
			return true
		}
		if p := m.find(c.node.paneID); p != nil && !p.minimized {
			return true
		}
	}
	return false
}

// parentOf returns the split directly holding pane id's leaf, or nil.
func parentOf(n *splitNode, id int) *splitNode {
	if n == nil || n.paneID != 0 {
		return nil
	}
	for _, c := range n.children {
		if c.node.paneID == id {
			return n
		}
		if found := parentOf(c.node, id); found != nil {
			return found
		}
	}
	return nil
}

// normalizeMinimized keeps the minimized flags meaningful after any
// tree change (close, split, toggle): a pane is only minimized while
// it sits in a vertical stack of two or more, and every such stack
// keeps at least one child open — if closing the last open pane left
// only minimized ones, the last of them is restored so the freed space
// isn't left blank.
func normalizeMinimized(n *splitNode, m Model) {
	if n == nil || n.paneID != 0 {
		return
	}
	stack := n.dir == layout.Vertical && len(n.children) > 1
	open := false
	var lastLeaf *paneState
	for _, c := range n.children {
		if c.node.paneID == 0 {
			open = true
			normalizeMinimized(c.node, m)
			continue
		}
		p := m.find(c.node.paneID)
		if p == nil {
			continue
		}
		if !stack {
			p.minimized = false
		}
		if !p.minimized {
			open = true
		}
		lastLeaf = p
	}
	if stack && !open && lastLeaf != nil {
		lastLeaf.minimized = false
	}
}

// childConstraint decides how much of the parent split's axis c gets.
// Zoom (see toggleZoomMsg) takes priority over ordinary per-pane
// minimize when a pane is zoomed: every subtree that doesn't contain
// the zoomed pane collapses to Length(1) regardless of split axis or
// its own minimized state, and the path down to the zoomed pane always
// gets Fill(1) so it actually reaches full size. Ordinary weighted/
// minimize-aware sizing only applies when nothing is zoomed.
func (m Model) childConstraint(c splitChild, canMinimize bool) layout.Constraint {
	if m.zoomedID != 0 {
		if subtreeContainsPane(c.node, m.zoomedID) {
			return layout.Fill(1)
		}
		// Length(0), not minimize's Length(1): zoom's whole point is to
		// fully hide a sibling, not leave it glanceable, and this
		// matters for more than aesthetics — see widget.Terminal.Paint's
		// width<=0||height<=0 early return, which is *why* minimize
		// (collapsing a pane's outer box to Length(1) with a title bar
		// that eats that one row, leaving content exactly 0 rows) never
		// destructively resizes a live pty. A Length(1) collapse along
		// zoom's own axis instead can leave the *other* dimension >0,
		// which misses that guard and genuinely truncates content that
		// growing back afterward can't restore unless the hosted
		// program redraws itself.
		return layout.Length(0)
	}
	if c.node.paneID != 0 && canMinimize {
		if p := m.find(c.node.paneID); p != nil && p.minimized {
			return layout.Length(1)
		}
	}
	if c.weight <= 1 {
		// '-'/'<' resize floor (see resizePane/defaultPaneWeight): plain
		// Fill(1) has no absolute floor of its own — a sibling growing
		// enough via its own '+'/'>' could still squeeze this pane arbitrarily
		// small, well past readable. layout.Min(paneMinCells) behaves
		// identically to Fill(1) for the proportional-sharing part, so
		// this is a seamless transition, not a jump — it just adds the
		// hard floor Fill never had. Below paneMinCells the answer is
		// minimize (Length(1), title only), not more '-' presses.
		return layout.Min(paneMinCells)
	}
	return layout.Fill(c.weight)
}

// paneMinCells is '-'/'<' resize's absolute floor, in cells, along
// whichever axis is being squeezed — see childConstraint. A pane (see
// paneNode) spends one row on its title bar, so the smallest size that
// still shows any actual content is 1 (title) + 1 (content) along a
// Vertical squeeze; along a Horizontal one the same 2 columns keep a
// sliver of the title readable beside a column of content.
const paneMinCells = 2

// subtreeContainsPane reports whether paneID appears anywhere in n's
// subtree — see childConstraint.
func subtreeContainsPane(n *splitNode, paneID int) bool {
	if n == nil {
		return false
	}
	if n.paneID != 0 {
		return n.paneID == paneID
	}
	for _, c := range n.children {
		if subtreeContainsPane(c.node, paneID) {
			return true
		}
	}
	return false
}

func splitKey(id int) string { return fmt.Sprintf("split-%d", id) }

// controlStripFocusables is how many Tab-focusable widgets
// controlStrip contributes, ahead of any pane, in Tab order — one per
// configured preset, plus help/quit. Used by InitialFocusAdvances
// and the focus-jump math in focusPane, since tui ties Tab order to document/
// paint order with no independent override.
func (m Model) controlStripFocusables() int {
	return len(m.presets) + 2 // + help, quit
}

func (m Model) controlStrip() tui.Node {
	var children []tui.BoxChild
	for _, p := range m.presets {
		label := "+ " + p.Name
		children = append(children, tui.Child(layout.Length(len(label)+2), m.addPaneButton(label, SpecFromPreset(p))))
	}
	children = append(children,
		tui.Child(layout.Length(8), m.helpButton()),
		tui.Child(layout.Length(8), m.quitButton()),
		// barFill (not tui.Text("", ...), which paints nothing at all for
		// an empty string) carries the same background past the last
		// button, so the strip reads as one continuous bar across the
		// pane's full width, not just up to "quit".
		tui.Child(layout.Fill(1), barFill(m.controlStripStyle(false))),
	)
	return tui.Box(layout.Horizontal, children...).Key("control-strip")
}

// Every bar (the control strip and each pane's title bar) draws bold
// white text on one of these backgrounds, in both themes. The text used
// to be left at the terminal's own default color, which is dark on many
// terminals and hard to read on these bars. White needs deep
// backgrounds: the dark theme's own Focus/Secondary/Accent are pastels
// white reads at only 2.4-2.9:1 against, so the bars take the light
// theme's deeper shades of the same hues instead, and the dark theme's
// grey for an unfocused bar (the light theme's is too pale). WCAG
// contrast against white is noted on each.
var (
	barText       = cell.RGBColor(255, 255, 255)
	barIdle       = style.DefaultDark().Border     // grey, 5.1:1
	barFocus      = style.DefaultLight().Focus     // blue, 5.3:1
	barCmd        = style.DefaultLight().Secondary // purple, 6.9:1
	barStripFocus = style.DefaultLight().Accent    // teal, 4.9:1
	barExited     = style.DefaultLight().Error     // red, 9.1:1
)

// barStyle is the background-filled style for a pane's own title bar:
// barIdle unfocused, barFocus when focused.
func (m Model) barStyle(focused bool) cell.Style {
	bg := barIdle
	if focused {
		bg = barFocus
	}
	return cell.Style{Fg: barText, Bg: bg, Attr: cell.AttrBold}
}

// controlStripStyle is the control strip's own bar color — deliberately
// distinct from both barStyle's barIdle (an unfocused pane title) and
// barFocus (a focused one), so the always-visible
// top-level toolbar reads as a different, more prominent layer of
// chrome than any pane title, focused or not.
//
// Focus swaps to a second solid background (barStripFocus) rather than
// toggling cell.AttrReverse on top of a fixed one, the same way
// barStyle swaps between barIdle/barFocus instead of using
// reverse video: SGR reverse (7/27) is real-time computed into fg/bg by
// ConPTY (the pty layer under WSL2's console interop and Windows
// Terminal) rather than tracked as a persistent attribute, and a
// partial-frame update that only sends the reverse toggle — exactly
// what Tab does — can leave stale swapped colors behind there. An
// explicit two-color swap needs no attribute-state memory on the
// terminal's part, so it doesn't depend on that being right.
func (m Model) controlStripStyle(focused bool) cell.Style {
	bg := barCmd
	if focused {
		bg = barStripFocus
	}
	return cell.Style{Fg: barText, Bg: bg, Attr: cell.AttrBold}
}

// InitialFocusAdvances is how many synthetic Tab presses cmd/9mux's
// main should feed a freshly constructed tui.App (via HandleInput,
// before Run ever reads real input) so the shell starts with keyboard
// focus on the first pane's actual content instead of, as tui.App's
// zero-value focusIdx would otherwise leave it, the control strip's
// first button. Assumes exactly one pane at startup.
func (m Model) InitialFocusAdvances() int {
	return m.controlStripFocusables() + 1 // + the first pane's own title bar
}

func (m Model) addPaneButton(label string, spec Spec) tui.Node {
	return flatFocusable("btn-"+label, " "+label+" ", false, cell.Style{}, m.controlStripStyle,
		func(e input.Event) tui.Msg {
			if !clicked(e) {
				return nil
			}
			return addPaneMsg{spec: spec}
		})
}

func (m Model) helpButton() tui.Node {
	return flatFocusable("help-btn", " help ", false, cell.Style{}, m.controlStripStyle,
		func(e input.Event) tui.Msg {
			if !clicked(e) {
				return nil
			}
			return toggleHelpMsg{}
		})
}

func (m Model) quitButton() tui.Node {
	return flatFocusable("quit-btn", " quit ", false, cell.Style{}, m.controlStripStyle,
		func(e input.Event) tui.Msg {
			if !clicked(e) {
				return nil
			}
			return quitRequestedMsg{}
		})
}

// clicked reports whether e is the "activate" gesture for a button-like
// control: Enter/Space from the keyboard, or a plain (non-drag) left
// click.
func clicked(e input.Event) bool {
	switch ev := e.(type) {
	case input.KeyEvent:
		return ev.Key == input.KeyEnter || ev.Rune == ' '
	case input.MouseEvent:
		return ev.Button == input.MouseLeft && !ev.Drag
	}
	return false
}

func (m Model) paneNode(p *paneState, number int, canMinimize bool) tui.Node {
	id := p.id

	chevron := "  "
	if canMinimize {
		chevron = "▾ "
		if p.minimized {
			chevron = "▸ "
		}
	}
	// The title says which of the two focused states the pane is in,
	// since they route keys differently (see the titleBar style
	// callback below): on the title bar itself letters are commands, so
	// it shows a CMD tag and the command cheat-sheet; with the content
	// focused it shows only the key that gets you to the title bar,
	// never a command list whose letters would go to the program
	// instead. An unfocused pane shows neither.
	titleFocused := m.titleHasFocus(id)
	contentFocused := m.paneHasFocus(id) && !titleFocused
	label := chevron + displayTitle(p)
	if titleFocused {
		label += "  CMD"
	}
	switch {
	case p.editingLabel:
		label = chevron + p.title + "  label: " + p.labelDraft + "▏  Enter save, Esc cancel"
	case p.awaitingSplitKind:
		label += "  split: " + presetHint(m.presets) + " (else cancel)"
	case p.awaitingBrowseSplit:
		label += "  browse split: d/r (else cancel)"
	case titleFocused && m.zoomedID == id:
		// Shortened: this is the only chrome left on screen. Every title-
		// bar key still works; only the cheat-sheet is trimmed.
		label += " (z unzoom, a menu)  Esc back"
	case titleFocused:
		hint := "x/d/r/z/l/+/-/</>"
		if p.browseCompanion != nil {
			hint += "/b"
		}
		if canMinimize {
			hint += "/Enter"
		}
		label += " (" + hint + ") go:n/p/1-9/a  Esc back"
	case contentFocused && p.browse != nil:
		// A browsing pane has no release key (only a Terminal does —
		// see releasedFromTerminal); its title bar is simply the
		// previous focusable.
		label += "  Shift+Tab commands"
	case contentFocused:
		label += "  Ctrl+\\ commands"
	}
	if number >= 1 && number <= 9 {
		label = fmt.Sprintf("[%d] ", number) + label
	}
	if m.zoomedID == id {
		label += " [zoomed]"
	}
	if p.exited {
		label += " (exited)"
	}
	if p.browse != nil && p.browse.killMsg != "" {
		label += "  " + p.browse.killMsg
	}
	// A text cue alongside the focus color (theme.Focus/theme.Secondary
	// vs theme.Border, picked below), not a replacement for it — v0.2.2
	// made focus color-only, which a colour-blind reader can't
	// distinguish from an unfocused pane. A different marker per focused
	// state ("● " content, "▶ " title bar) for the same reason the CMD
	// tag exists. Fixed-width so the rest of the label doesn't shift
	// left/right as focus moves, the same reason chevron above is always
	// 2 runes wide regardless of canMinimize/minimized state.
	focusMarker := "  "
	switch {
	case titleFocused:
		focusMarker = "▶ "
	case contentFocused:
		focusMarker = "● "
	}
	label = focusMarker + label
	titleBar := flatFocusable(paneKey(id, "title"), label, true, m.titleStyle(p, false),
		func(focused bool) cell.Style {
			// focused is this title bar's own focus, as opposed to
			// paneHasFocus (focus anywhere in the pane, content included).
			// The two must look different because they route keys
			// differently: on the title bar, letters are commands (x
			// closes, d/r split, n/p/1-9 navigate), while in the content
			// they go to the hosted process.
			if focused {
				return m.titleFocusedStyle(p)
			}
			return m.titleStyle(p, m.paneHasFocus(id))
		},
		func(e input.Event) tui.Msg {
			if p.editingLabel {
				switch e.(type) {
				case input.KeyEvent, input.PasteEvent:
					return labelEditMsg{id: id, ev: e}
				}
				return nil
			}
			if ke, ok := e.(input.KeyEvent); ok {
				if p.awaitingSplitKind {
					if preset, ok := presetForDigit(ke.Rune, m.presets); ok {
						return splitPaneMsg{id: id, dir: p.awaitingSplitDir, spec: SpecFromPreset(preset)}
					}
					return cancelSplitMsg{id: id}
				}
				if p.awaitingBrowseSplit {
					spec := Spec{Title: p.title + " (browse)", Browse: p.browseCompanion}
					switch ke.Rune {
					case 'd':
						return splitPaneMsg{id: id, dir: layout.Vertical, spec: spec}
					case 'r':
						return splitPaneMsg{id: id, dir: layout.Horizontal, spec: spec}
					}
					return cancelSplitMsg{id: id}
				}
				if msg := m.navKeyMsg(id, ke); msg != nil {
					return msg
				}
				switch ke.Rune {
				case 'x':
					return closePaneMsg{id: id}
				case 'd':
					return beginSplitMsg{id: id, dir: layout.Vertical}
				case 'r':
					return beginSplitMsg{id: id, dir: layout.Horizontal}
				case 'z':
					return toggleZoomMsg{id: id}
				case 'l':
					return beginLabelMsg{id: id}
				case 'b':
					if p.browseCompanion != nil {
						return beginBrowseSplitMsg{id: id}
					}
				case '+', '=':
					return resizePaneMsg{id: id, dir: layout.Vertical, delta: 1}
				case '-':
					return resizePaneMsg{id: id, dir: layout.Vertical, delta: -1}
				case '>':
					return resizePaneMsg{id: id, dir: layout.Horizontal, delta: 1}
				case '<':
					return resizePaneMsg{id: id, dir: layout.Horizontal, delta: -1}
				}
			}
			if canMinimize && minimizeGesture(e, chevronColumn(number)) {
				return toggleMinimizeMsg{id: id}
			}
			return nil
		})

	var content tui.Node
	if p.browse != nil {
		content = browseNode(p)
	} else {
		content = widget.Terminal(widget.TerminalOptions{
			Command:     p.command,
			OnExit:      func(err error) tui.Msg { return paneExitedMsg{id: id, err: err} },
			OnTitle:     func(title string) tui.Msg { return paneTitleMsg{id: id, title: title} },
			OnClipboard: func(text string) tui.Msg { return paneClipboardMsg{text: text} },
			// Every pty-hosted pane needs tab-completion to work, so Tab
			// must reach it rather than being intercepted for focus
			// navigation. ReleaseKey is left at its default (Ctrl+\), the
			// way out: Update turns its tui.ReleaseMsg into focus on this
			// pane's own title bar, where navKeyMsg's keys take over.
			WantsRawTab: true,
			// Themes the "[scrollback N/M]" indicator Terminal draws
			// while scrolled back, so it matches the rest of 9mux's
			// chrome instead of rendering unstyled.
			Theme: m.theme,
		}).Key(paneKey(id, "term"))
	}

	// No frame: a pane is its title bar over its content. The title bar
	// carries every focus cue (its highlight, the ●/▶ marker, CMD), and
	// side-by-side panes are kept apart by renderSplit's dividers. A
	// minimized pane is the same Box squeezed to one row, so minimizing
	// never reparents the content (or its live pty).
	return tui.Box(layout.Vertical,
		tui.Child(layout.Length(1), titleBar),
		tui.Child(layout.Fill(1), content),
	).Key(paneKey(id, "box"))
}

func paneKey(id int, part string) string {
	return fmt.Sprintf("pane-%d-%s", id, part)
}

// presetForDigit maps a title bar's second split-flow keypress ('1'-'9')
// to the configured preset at that 1-indexed position — digits, not
// per-preset mnemonic letters, since presets are an arbitrary,
// user-configured list (unlike 9sh's own pane package this was
// extracted from, which had a fixed 5-Kind enum with fixed letters).
func presetForDigit(r rune, presets []config.Preset) (config.Preset, bool) {
	if r < '1' || r > '9' {
		return config.Preset{}, false
	}
	idx := int(r - '1')
	if idx >= len(presets) {
		return config.Preset{}, false
	}
	return presets[idx], true
}

// presetHint renders the split flow's inline "1=shell 2=kyu ..." hint
// from presets, in the same order presetForDigit indexes them.
func presetHint(presets []config.Preset) string {
	parts := make([]string, len(presets))
	for i, p := range presets {
		parts[i] = fmt.Sprintf("%d=%s", i+1, p.Name)
	}
	return strings.Join(parts, " ")
}

// titleFocusedStyle is a title bar's look while it has keyboard focus
// itself: a third solid background, barCmd, beside the barIdle/barFocus
// pair titleStyle swaps between. A second color rather than
// cell.AttrReverse, for the same reason controlStripStyle avoids it: ConPTY
// (WSL2, Windows Terminal) can leave stale swapped colors behind after a
// partial redraw that only toggles reverse video, and an explicit color
// needs no attribute memory on the terminal's part. Purple, not teal,
// because teal (barStripFocus) sits too close to barFocus's blue to tell
// "typing in the shell" from "on the title bar" at a glance. An exited
// pane keeps its barExited look:
// there is no shell left to type into, so the bar is never ambiguous.
func (m Model) titleFocusedStyle(p *paneState) cell.Style {
	if p.exited {
		return m.titleStyle(p, true)
	}
	return cell.Style{Fg: barText, Bg: barCmd, Attr: cell.AttrBold}
}

func (m Model) titleStyle(p *paneState, focused bool) cell.Style {
	if p.exited {
		return cell.Style{Fg: barText, Bg: barExited, Attr: cell.AttrBold}
	}
	return m.barStyle(focused)
}

// SetFocusedKey implements tui.FocusAware (tui v0.5.0+): App.render()
// calls this immediately before View() with the Node.Key of whichever
// focusable widget currently holds keyboard focus (nil if none/unkeyed,
// or focus is inside an active FocusScope). Stored through focusedKey's
// shared pointer — see that field's own doc comment for why a plain
// value-receiver field write wouldn't stick.
func (m Model) SetFocusedKey(key any) {
	if m.focusedKey == nil { // only a bare Model{} bypassing New would hit this
		return
	}
	s, _ := key.(string)
	*m.focusedKey = s
	// Focus reaching a minimized pane's content by any route (Tab from
	// its title bar, in particular, which never goes through focusPane)
	// restores the pane, so keys never go to a program you can't see.
	for _, p := range m.panes {
		if p.minimized && strings.HasPrefix(s, paneKey(p.id, "")) && s != paneKey(p.id, "title") {
			p.minimized = false
		}
		// Typing a label only makes sense on that pane's own title bar;
		// focus leaving it (Tab, a click elsewhere) abandons the edit.
		if p.editingLabel && s != paneKey(p.id, "title") {
			p.editingLabel, p.labelDraft = false, ""
		}
	}
}

// titleHasFocus reports whether pane id's own title bar is the widget
// holding keyboard focus (as opposed to paneHasFocus, which is also
// true while its content has it).
func (m Model) titleHasFocus(id int) bool {
	return m.focusedKey != nil && *m.focusedKey == paneKey(id, "title")
}

// paneHasFocus reports whether the most recently reported FocusAware
// key (see SetFocusedKey) belongs to pane id — true while focus is on
// any of that pane's own focusables (its content included), not only
// while its title bar specifically is the literal tab-focused widget.
func (m Model) paneHasFocus(id int) bool {
	if m.focusedKey == nil {
		return false
	}
	return strings.HasPrefix(*m.focusedKey, paneKey(id, ""))
}
