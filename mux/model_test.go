package mux

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sandgorgon/tui/cell"
	"github.com/sandgorgon/tui/input"
	"github.com/sandgorgon/tui/layout"
	"github.com/sandgorgon/tui/tui"

	"github.com/sandgorgon/9mux/config"
)

func skipUnlessOnPath(t *testing.T, name string) {
	t.Helper()
	if _, err := exec.LookPath(name); err != nil {
		t.Skipf("%s not on PATH", name)
	}
}

// nilEnv is New's appearanceEnv for tests that don't care about theme
// detection — every key resolves to "", so style.DetectAppearance
// deterministically falls back to Dark, same as an unset $COLORFGBG in
// a real environment.
func nilEnv(string) string { return "" }

// testPresets is a stand-in for what package config.Load would return
// — its exact length/names don't matter to most tests (which reach the
// control strip's non-preset buttons via Model.controlStripFocusables()
// rather than a hardcoded count), but a couple of preset-picker tests
// use it directly.
var testPresets = []config.Preset{{Name: "a", Argv: []string{"true"}}, {Name: "b", Argv: []string{"true"}}}

// testSpec is a Spec a test doesn't care about the actual process
// behavior of — "true" exits immediately and is on every system's
// PATH. Tests that need real, observable pty output (a live READY
// marker, etc.) build their own Spec with a real argv instead.
func testSpec(title string) Spec {
	return Spec{Title: title, Argv: []string{"true"}}
}

func newTestModel(specs ...Spec) Model {
	return New(testPresets, nilEnv, specs...)
}

// ---- pure Model.Update/View logic — no tui.App needed ----

func TestNewSeedsPanes(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	if len(m.panes) != 2 {
		t.Fatalf("got %d panes, want 2", len(m.panes))
	}
	if m.panes[0].id == m.panes[1].id {
		t.Fatal("panes got the same id")
	}
}

// TestControlStripColorDistinctFromPaneTitles guards against the
// regression this package inherited from 9sh's own pane package:
// controlStripStyle used to base itself on theme.Primary, which is
// literally the same RGB value as theme.Focus in tui/style's own
// default themes — so a focused pane's title bar/top border came out
// visually identical to the always-visible control strip above it.
func TestControlStripColorDistinctFromPaneTitles(t *testing.T) {
	m := newTestModel(testSpec("a"))
	for _, csFocused := range []bool{false, true} {
		csBg := m.controlStripStyle(csFocused).Bg
		if csBg == m.theme.Border {
			t.Errorf("controlStripStyle(%v).Bg matches theme.Border (an unfocused pane title's color)", csFocused)
		}
		if csBg == m.theme.Focus {
			t.Errorf("controlStripStyle(%v).Bg matches theme.Focus (a focused pane title's color)", csFocused)
		}
	}
}

func TestToggleMinimizeFlipsState(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	id := m.panes[0].id
	if m.panes[0].minimized {
		t.Fatal("new pane should start expanded")
	}
	next, _ := m.Update(toggleMinimizeMsg{id: id})
	m = next.(Model)
	if !m.panes[0].minimized {
		t.Fatal("first toggle should minimize")
	}
	next, _ = m.Update(toggleMinimizeMsg{id: id})
	m = next.(Model)
	if m.panes[0].minimized {
		t.Fatal("second toggle should restore")
	}
}

func TestToggleMinimizeUnknownIDIsNoOp(t *testing.T) {
	m := newTestModel(testSpec("a"))
	next, cmd := m.Update(toggleMinimizeMsg{id: 999})
	if cmd != nil {
		t.Fatal("unknown id should not produce a Cmd")
	}
	m2 := next.(Model)
	if m2.panes[0].minimized {
		t.Fatal("unknown id toggle should not affect any real pane")
	}
}

func TestAddPaneMsgAppendsPane(t *testing.T) {
	m := newTestModel(testSpec("a"))
	next, _ := m.Update(addPaneMsg{spec: testSpec("b")})
	m = next.(Model)
	if len(m.panes) != 2 {
		t.Fatalf("got %d panes, want 2", len(m.panes))
	}
	if m.panes[1].title != "b" {
		t.Fatalf("new pane title = %q, want b", m.panes[1].title)
	}
}

// TestAddPaneMsgSplitsLastPaneInsteadOfAppendingRow guards the
// addPaneMsg behavior: a control-strip "+" splits the last pane in
// document order (see addPaneTarget) rather than appending another
// root-level row, and alternates direction each time (see
// Model.nextSplitDir) so repeated additions actually tile in two
// dimensions instead of only ever deepening root's own Vertical axis.
func TestAddPaneMsgSplitsLastPaneInsteadOfAppendingRow(t *testing.T) {
	m := newTestModel(testSpec("a"))
	idA := m.panes[0].id

	// New's own doc comment: nextSplitDir starts Horizontal, so the
	// first "+" should split A to the right.
	next, _ := m.Update(addPaneMsg{spec: testSpec("b")})
	m = next.(Model)
	idB := m.panes[1].id

	if len(m.root.children) != 1 {
		t.Fatalf("root has %d children, want 1 (still no new root-level row)", len(m.root.children))
	}
	row := m.root.children[0].node
	if row.paneID != 0 {
		t.Fatal("root's sole child should now be an interior split, not still a bare leaf")
	}
	if row.dir != layout.Horizontal {
		t.Fatalf("first + split direction = %v, want Horizontal", row.dir)
	}
	if len(row.children) != 2 || row.children[0].node.paneID != idA || row.children[1].node.paneID != idB {
		t.Fatalf("first + split children = %+v, want [%d, %d]", row.children, idA, idB)
	}

	// Second "+" should alternate to Vertical, and split off the last
	// pane in document order (B), not the root or A.
	next, _ = m.Update(addPaneMsg{spec: testSpec("c")})
	m = next.(Model)
	idC := m.panes[2].id

	if len(m.root.children) != 1 {
		t.Fatalf("root has %d children after second +, want 1", len(m.root.children))
	}
	row = m.root.children[0].node
	if row.dir != layout.Horizontal || len(row.children) != 2 {
		t.Fatalf("outer split changed shape after second +: dir=%v children=%d, want unchanged Horizontal/2", row.dir, len(row.children))
	}
	if row.children[0].node.paneID != idA {
		t.Fatalf("A should still be the outer split's first child, unmoved by the second +")
	}
	inner := row.children[1].node
	if inner.paneID != 0 {
		t.Fatal("B's slot should now be an interior split, not still a bare leaf")
	}
	if inner.dir != layout.Vertical {
		t.Fatalf("second + split direction = %v, want Vertical (alternated from the first)", inner.dir)
	}
	if len(inner.children) != 2 || inner.children[0].node.paneID != idB || inner.children[1].node.paneID != idC {
		t.Fatalf("second + split children = %+v, want [%d, %d]", inner.children, idB, idC)
	}

	if order := m.paneOrder(); len(order) != 3 || order[0] != idA || order[1] != idB || order[2] != idC {
		t.Fatalf("paneOrder() = %v, want [%d, %d, %d]", order, idA, idB, idC)
	}
}

func TestClosePaneRemovesFromPanesAndTree(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	closeID := m.panes[0].id
	keepID := m.panes[1].id

	next, cmd := m.Update(closePaneMsg{id: closeID})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("closing one of two panes should not produce a Cmd (only the last one quits)")
	}
	if len(m.panes) != 1 {
		t.Fatalf("got %d panes, want 1", len(m.panes))
	}
	if m.panes[0].id != keepID {
		t.Fatalf("wrong pane remained: got id %d, want %d", m.panes[0].id, keepID)
	}
	if len(m.root.children) != 1 {
		t.Fatalf("root has %d children, want 1", len(m.root.children))
	}
	if m.root.children[0].node.paneID != keepID {
		t.Fatalf("remaining tree leaf paneID = %d, want %d", m.root.children[0].node.paneID, keepID)
	}
}

func TestCloseUnknownIDIsNoOp(t *testing.T) {
	m := newTestModel(testSpec("a"))
	next, cmd := m.Update(closePaneMsg{id: 999})
	if cmd != nil {
		t.Fatal("unknown id should not produce a Cmd")
	}
	m2 := next.(Model)
	if len(m2.panes) != 1 {
		t.Fatalf("got %d panes, want 1 (unchanged)", len(m2.panes))
	}
}

func TestClosingLastPaneQuits(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, cmd := m.Update(closePaneMsg{id: id})
	if cmd == nil {
		t.Fatal("expected a Cmd when closing the last remaining pane")
	}
	if _, ok := cmd().(tui.QuitMsg); !ok {
		t.Fatalf("Cmd produced %T, want tui.QuitMsg", cmd())
	}
	m2 := next.(Model)
	if len(m2.panes) != 0 {
		t.Fatalf("got %d panes, want 0", len(m2.panes))
	}
}

// TestClosingOnePaneKeepsSiblingAlive is TestAddingSecondPaneKeepsFirstPaneAlive's
// counterpart in the other direction: removing a leaf from root's
// children must not disturb its remaining sibling's retained state.
func TestClosingOnePaneKeepsSiblingAlive(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	survivor := []string{"sh", "-c", "echo SURVIVOR; read x; echo GOT:$x"}
	doomed := []string{"sh", "-c", "echo DOOMED; read x; echo GOT:$x"}
	m := newTestModel(Spec{Title: "survivor", Argv: survivor}, Spec{Title: "doomed", Argv: doomed})
	doomedID := m.panes[1].id

	app := tui.NewApp(m, 40, 16)
	defer app.Close()

	waitForText(t, app, "SURVIVOR", 3*time.Second)
	waitForText(t, app, "DOOMED", 3*time.Second)

	app.Dispatch(closePaneMsg{id: doomedID})
	forceRenders(app, 3)

	buf := app.Buffer().String()
	if strings.Contains(buf, "DOOMED") {
		t.Fatal("closed pane's content is still on screen")
	}
	if strings.Contains(buf, "failed to start") {
		t.Fatal("closing one pane discarded its sibling's retained state — the sibling's running process was killed")
	}
	if !strings.Contains(buf, "SURVIVOR") {
		t.Fatalf("surviving pane's output vanished after closing its sibling:\n%s", buf)
	}
}

// TestTitleBarXKeyClosesPane drives the real input path (app.HandleInput,
// not a synthetic Update(closePaneMsg{...}) call) to confirm 'x' actually
// closes a pane only once focus has reached its title bar.
func TestTitleBarXKeyClosesPane(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	first := []string{"sh", "-c", "echo FIRSTPANE; read x"}
	second := []string{"sh", "-c", "echo SECONDPANE; read x"}
	m := newTestModel(Spec{Title: "first", Argv: first}, Spec{Title: "second", Argv: second})

	app := tui.NewApp(m, 40, 16)
	defer app.Close()

	waitForText(t, app, "FIRSTPANE", 3*time.Second)
	waitForText(t, app, "SECONDPANE", 3*time.Second)

	for range m.controlStripFocusables() {
		app.HandleInput(input.KeyEvent{Key: input.KeyTab})
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'x'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 2)

	buf := app.Buffer().String()
	if strings.Contains(buf, "FIRSTPANE") {
		t.Fatalf("first pane should have been closed by 'x' on its title bar:\n%s", buf)
	}
	if !strings.Contains(buf, "SECONDPANE") {
		t.Fatalf("second pane should still be visible:\n%s", buf)
	}
}

func TestSplitPaneAddsSiblingInTree(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id

	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("kyu")})
	m = next.(Model)
	if len(m.panes) != 2 {
		t.Fatalf("got %d panes, want 2", len(m.panes))
	}

	// root wraps [original top-level row] -> now that row's own leaf
	// should have become an interior Horizontal split of [original, new].
	if len(m.root.children) != 1 {
		t.Fatalf("root has %d children, want 1 (unchanged — split happens inside the row, not at root)", len(m.root.children))
	}
	row := m.root.children[0].node
	if row.paneID != 0 {
		t.Fatal("the split row should now be an interior node, not still a bare leaf")
	}
	if row.dir != layout.Horizontal {
		t.Fatalf("split direction = %v, want Horizontal", row.dir)
	}
	if len(row.children) != 2 {
		t.Fatalf("split row has %d children, want 2", len(row.children))
	}
	if row.children[0].node.paneID != id {
		t.Fatalf("first child paneID = %d, want original pane %d", row.children[0].node.paneID, id)
	}
	if row.children[1].node.paneID != m.panes[1].id {
		t.Fatalf("second child paneID = %d, want new pane %d", row.children[1].node.paneID, m.panes[1].id)
	}
}

// frameRunes are the box-drawing corners and rules the old per-pane
// frame drew; frameless panes must draw none of them.
const frameRunes = "┌┐└┘─"

// TestHorizontalSplitHasOneDivider drives a real horizontal split
// through View()/renderSplit/paneNode and checks the frame buffer:
// panes have no frame, so a content row shows exactly one '│' (the
// divider between the two panes, in the unfocused bar grey) and no
// corner or rule appears anywhere.
func TestHorizontalSplitHasOneDivider(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id

	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("b")})
	m = next.(Model)

	app := tui.NewApp(m, 40, 10)
	defer app.Close()
	forceRenders(app, 1)

	buf := app.Buffer()
	for _, row := range []int{1, 5, 9} { // title row, content, last row
		dividers := 0
		for x := range 40 {
			if c := buf.At(x, row); c.Rune == '│' && c.Style.Fg == barIdle {
				dividers++
			}
		}
		if dividers != 1 {
			t.Fatalf("got %d dividers at row %d, want 1:\n%s", dividers, row, buf.String())
		}
	}
	if strings.ContainsAny(buf.String(), frameRunes) {
		t.Fatalf("frameless panes drew a frame:\n%s", buf.String())
	}
}

// TestVerticalSplitHasNoFrame is TestHorizontalSplitHasOneDivider's
// counterpart for stacked panes: each pane's title bar is what
// separates it from the one above, so there is no divider and no frame,
// and the two title bars sit right on top of each pane's content.
func TestVerticalSplitHasNoFrame(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id

	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Vertical, spec: testSpec("b")})
	m = next.(Model)

	app := tui.NewApp(m, 40, 14)
	defer app.Close()
	forceRenders(app, 1)

	buf := app.Buffer().String()
	if strings.ContainsAny(buf, frameRunes+"│") {
		t.Fatalf("stacked frameless panes drew a frame or divider:\n%s", buf)
	}
	lines := strings.Split(buf, "\n")
	if !strings.Contains(lines[1], "[1]") {
		t.Fatalf("pane 1's title bar should sit right under the control strip:\n%s", buf)
	}
	if !strings.Contains(buf, "[2]") {
		t.Fatalf("pane 2 has no title bar:\n%s", buf)
	}
}

// TestZoomShowsNoDividers: a zoomed pane is shown alone under its own
// title bar, so the dividers between side-by-side panes go too.
func TestZoomShowsNoDividers(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("b")})
	next, _ = next.(Model).Update(toggleZoomMsg{id: id})
	m = next.(Model)

	app := tui.NewApp(m, 40, 10)
	defer app.Close()
	forceRenders(app, 1)

	buf := app.Buffer().String()
	if strings.ContainsAny(buf, frameRunes+"│") {
		t.Fatalf("zoomed pane drew a frame or divider:\n%s", buf)
	}
	if lines := strings.Split(buf, "\n"); !strings.Contains(lines[0], "[1]") {
		t.Fatalf("the zoomed pane's title bar should be the top row:\n%s", buf)
	}
}

func TestSplitUnknownIDIsNoOp(t *testing.T) {
	m := newTestModel(testSpec("a"))
	next, cmd := m.Update(splitPaneMsg{id: 999, dir: layout.Vertical, spec: testSpec("b")})
	if cmd != nil {
		t.Fatal("unknown id should not produce a Cmd")
	}
	m2 := next.(Model)
	if len(m2.panes) != 1 {
		t.Fatalf("got %d panes, want 1 (unchanged)", len(m2.panes))
	}
}

func TestResizeAdjustsWeightAndClamps(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("b")})
	m = next.(Model)
	row := m.root.children[0].node

	next, _ = m.Update(resizePaneMsg{id: id, dir: layout.Horizontal, delta: 3})
	m = next.(Model)
	row = m.root.children[0].node
	if want := defaultPaneWeight + 3; row.children[0].weight != want {
		t.Fatalf("weight after +3 = %d, want %d (started at defaultPaneWeight=%d)", row.children[0].weight, want, defaultPaneWeight)
	}

	next, _ = m.Update(resizePaneMsg{id: id, dir: layout.Horizontal, delta: -10})
	m = next.(Model)
	row = m.root.children[0].node
	if row.children[0].weight != 1 {
		t.Fatalf("weight after a large decrease = %d, want clamped to 1", row.children[0].weight)
	}
}

func TestResizeFloorSwitchesToAbsoluteMinCells(t *testing.T) {
	m := newTestModel(testSpec("a"))

	node := &splitNode{}
	if got := m.childConstraint(splitChild{weight: 2, node: node}, true); got != layout.Fill(2) {
		t.Errorf("childConstraint at weight 2 = %v, want Fill(2)", got)
	}
	if got := m.childConstraint(splitChild{weight: 1, node: node}, true); got != layout.Min(paneMinCells) {
		t.Errorf("childConstraint at weight 1 (the resize floor) = %v, want Min(%d)", got, paneMinCells)
	}
}

func TestResizingASmallerPaneBelowItsStartingWeightWorks(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("b")})
	m = next.(Model)
	row := m.root.children[0].node
	startWeight := row.children[0].weight

	next, _ = m.Update(resizePaneMsg{id: id, dir: layout.Horizontal, delta: -1})
	m = next.(Model)
	row = m.root.children[0].node
	if row.children[0].weight >= startWeight {
		t.Fatalf("weight after one '<' = %d, want less than the starting weight %d", row.children[0].weight, startWeight)
	}
}

// TestResizeKeysPickTheSplitAlongTheirAxis presses the real keys on B's
// title bar in the layout A | (B / C): height keys trade with C inside
// the stack, width keys resize the whole column against A.
func TestResizeKeysPickTheSplitAlongTheirAxis(t *testing.T) {
	const d = defaultPaneWeight
	cases := []struct {
		key           rune
		column, stack int // weight of the (B / C) column in its row, and of B in the stack
	}{
		{'+', d, d + 1},
		{'=', d, d + 1},
		{'-', d, d - 1},
		{'>', d + 1, d},
		{'<', d - 1, d},
	}
	for _, c := range cases {
		t.Run(string(c.key), func(t *testing.T) {
			m := newTestModel(testSpec("a"))
			m, b := m.splitPane(m.panes[0].id, layout.Horizontal, testSpec("b"))
			m, _ = m.splitPane(b.id, layout.Vertical, testSpec("c"))
			app := tui.NewApp(m, 80, 24)
			defer app.Close()
			app.SetFocus(paneTitleIndex(m, 1))
			pressKey(app, input.KeyEvent{Rune: c.key})

			row := m.root.children[0].node
			stack := row.children[1].node
			if got := row.children[1].weight; got != c.column {
				t.Errorf("column weight = %d, want %d", got, c.column)
			}
			if got := stack.children[0].weight; got != c.stack {
				t.Errorf("B's weight in its stack = %d, want %d", got, c.stack)
			}
			if a, cc := row.children[0].weight, stack.children[1].weight; a != d || cc != d {
				t.Errorf("A and C weights = %d, %d, want both unchanged at %d", a, cc, d)
			}
		})
	}
}

// TestResizeWithoutANeighbourAlongTheAxisDoesNothing: a change nobody
// can see mustn't be stored either, or it would surface as a lopsided
// layout once a neighbour does appear.
func TestResizeWithoutANeighbourAlongTheAxisDoesNothing(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	m = m.resizePane(id, layout.Vertical, 1)
	m = m.resizePane(id, layout.Horizontal, 1)
	if got := m.root.children[0].weight; got != defaultPaneWeight {
		t.Errorf("lone pane's weight = %d, want %d", got, defaultPaneWeight)
	}

	m, _ = m.splitPane(id, layout.Vertical, testSpec("b"))
	m = m.resizePane(id, layout.Horizontal, 1)
	if got := m.root.children[0].node.children[0].weight; got != defaultPaneWeight {
		t.Errorf("stacked pane's weight after a width change = %d, want %d", got, defaultPaneWeight)
	}
}

// TestSplitKeysOnTitleBar drives the real input path to confirm the
// two-step 'r' then digit-picker split flow actually works via
// app.HandleInput (not just direct Update calls) — the new sibling's
// own title bar should now be on screen too.
func TestSplitKeysOnTitleBar(t *testing.T) {
	m := newTestModel(testSpec("kyu"))

	app := tui.NewApp(m, 60, 16)
	defer app.Close()

	for range m.controlStripFocusables() {
		app.HandleInput(input.KeyEvent{Key: input.KeyTab})
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'r'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 1)
	if buf := app.Buffer().String(); !strings.Contains(buf, "1="+testPresets[0].Name) {
		t.Fatalf("expected the split-flow preset prompt after 'r':\n%s", buf)
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: '1'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 2)

	buf := app.Buffer().String()
	if !strings.Contains(buf, "[1] ") || !strings.Contains(buf, "[2] ") {
		t.Fatalf("expected 2 title bars ([1] and [2]) after splitting:\n%s", buf)
	}
}

// TestTitleBarBKeyOpensBrowseCompanion drives the real input path (not
// a synthetic Update(splitPaneMsg{...}) call) to confirm 'b' on a
// pane's title bar splits off a browsing pane pointed at that pane's
// already-resolved BrowseCompanion address, via the same two-step
// flow beginSplitMsg/splitPaneMsg use for 'd'/'r' — 'b' only starts
// it (awaitingBrowseSplit), and a following 'd' or 'r' actually
// splits, picking the sibling's direction the way the user asks.
func TestTitleBarBKeyOpensBrowseCompanion(t *testing.T) {
	s := Spec{
		Title:           "kyu",
		Argv:            []string{"true"},
		BrowseCompanion: &BrowseSpec{Network: "unix", Addr: "/tmp/9mux-test-{id}.sock"},
	}
	m := newTestModel(s)

	app := tui.NewApp(m, 100, 16)
	defer app.Close()
	forceRenders(app, 1)

	for range m.controlStripFocusables() {
		app.HandleInput(input.KeyEvent{Key: input.KeyTab})
	}
	forceRenders(app, 1)
	// The command cheat-sheet only shows while the title bar itself has
	// focus (CMD mode).
	if buf := app.Buffer().String(); !strings.Contains(buf, "x/d/r/z/l/+/-/</>/b") {
		t.Fatalf("expected the 'b' hint on a pane with a BrowseCompanion:\n%s", buf)
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'b'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 1)

	if buf := app.Buffer().String(); !strings.Contains(buf, "browse split: d/r (else cancel)") {
		t.Fatalf("expected the browse-split prompt after 'b':\n%s", buf)
	}

	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'r'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 2)

	buf := app.Buffer().String()
	if !strings.Contains(buf, "[1] ") || !strings.Contains(buf, "[2] ") {
		t.Fatalf("expected 2 title bars ([1] and [2]) after 'b' then 'r':\n%s", buf)
	}
	if !strings.Contains(buf, "kyu (browse)") {
		t.Fatalf("expected the new sibling's title to be %q:\n%s", "kyu (browse)", buf)
	}
}

// TestTitleBarBKeyIsNoOpWithoutCompanion confirms 'b' does nothing on
// a pane whose Spec carried no BrowseCompanion — same "unrecognized
// key" no-op as any other key not in the title bar's switch.
func TestTitleBarBKeyIsNoOpWithoutCompanion(t *testing.T) {
	m := newTestModel(testSpec("kyu"))

	app := tui.NewApp(m, 60, 16)
	defer app.Close()

	for range m.controlStripFocusables() {
		app.HandleInput(input.KeyEvent{Key: input.KeyTab})
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'b'}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 1)

	if buf := app.Buffer().String(); strings.Count(buf, "x/d/r/z/l/+/-/</>") != 1 {
		t.Fatalf("'b' should be a no-op without a BrowseCompanion:\n%s", buf)
	}
}

// TestBrowseSplitFlowCancelsOnUnrecognizedKey mirrors
// TestSplitFlowCancelsOnUnrecognizedKey for the 'b' flow: any key
// other than 'd'/'r' during awaitingBrowseSplit abandons it via
// cancelSplitMsg rather than splitting in some default direction.
func TestBrowseSplitFlowCancelsOnUnrecognizedKey(t *testing.T) {
	s := Spec{
		Title:           "kyu",
		Argv:            []string{"true"},
		BrowseCompanion: &BrowseSpec{Network: "unix", Addr: "/tmp/9mux-test-{id}.sock"},
	}
	m := newTestModel(s)
	id := m.panes[0].id

	next, _ := m.Update(beginBrowseSplitMsg{id: id})
	m = next.(Model)
	if !m.panes[0].awaitingBrowseSplit {
		t.Fatal("expected awaitingBrowseSplit after beginBrowseSplitMsg")
	}

	next, cmd := m.Update(cancelSplitMsg{id: id})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("cancelSplitMsg should not produce a Cmd")
	}
	if m.panes[0].awaitingBrowseSplit {
		t.Fatal("expected awaitingBrowseSplit cleared after cancelSplitMsg")
	}
	if len(m.panes) != 1 {
		t.Fatalf("got %d panes, want 1 (cancel shouldn't split)", len(m.panes))
	}
}

// TestSplitFlowCancelsOnUnrecognizedKey confirms any key other than a
// valid preset digit during the split-flow's second step abandons it
// (via cancelSplitMsg) rather than splitting with some default preset.
func TestSplitFlowCancelsOnUnrecognizedKey(t *testing.T) {
	m := newTestModel(testSpec("kyu"))
	id := m.panes[0].id

	next, _ := m.Update(beginSplitMsg{id: id, dir: layout.Vertical})
	m = next.(Model)
	if !m.panes[0].awaitingSplitKind {
		t.Fatal("expected awaitingSplitKind after beginSplitMsg")
	}

	next, cmd := m.Update(cancelSplitMsg{id: id})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("cancelSplitMsg should not produce a Cmd")
	}
	if m.panes[0].awaitingSplitKind {
		t.Fatal("expected awaitingSplitKind cleared after cancelSplitMsg")
	}
	if len(m.panes) != 1 {
		t.Fatalf("got %d panes, want 1 (cancel shouldn't split)", len(m.panes))
	}
}

// TestPresetForDigitMapping is a direct unit test of presetForDigit/
// presetHint — the digit-to-preset mapping paneNode's title-bar closure
// relies on for the split flow's second keypress (the generalized
// replacement for 9sh's own pane package's fixed letter-per-Kind
// mapping, since presets are an arbitrary, user-configured list).
func TestPresetForDigitMapping(t *testing.T) {
	presets := []config.Preset{{Name: "shell"}, {Name: "kyu"}}
	for i, want := range presets {
		digit := rune('1' + i)
		got, ok := presetForDigit(digit, presets)
		if !ok || got.Name != want.Name {
			t.Fatalf("presetForDigit(%q) = (%+v, %v), want (%+v, true)", digit, got, ok, want)
		}
	}
	if _, ok := presetForDigit('3', presets); ok {
		t.Fatal("presetForDigit('3') should not be recognized with only 2 presets")
	}
	if _, ok := presetForDigit('q', presets); ok {
		t.Fatal("presetForDigit('q') should not be recognized at all")
	}
	if hint := presetHint(presets); hint != "1=shell 2=kyu" {
		t.Fatalf("presetHint = %q, want %q", hint, "1=shell 2=kyu")
	}
}

// TestFirstPaneAddedStartsRedrawTick confirms adding the very first
// pane to an empty Model starts exactly one redrawTickCmd chain — the
// generalized replacement for 9sh's own pane package's Kind-gated
// version, since every pane here is a live widget.Terminal (no Kind
// distinction left to gate on).
func TestFirstPaneAddedStartsRedrawTick(t *testing.T) {
	m := newTestModel() // no seed panes
	if m.redrawTickRunning {
		t.Fatal("an empty Model should not have a tick running yet")
	}

	next, cmd := m.Update(addPaneMsg{spec: testSpec("a")})
	m = next.(Model)
	if !m.redrawTickRunning {
		t.Fatal("redrawTickRunning should be true once a pane exists")
	}
	if cmd == nil {
		t.Fatal("expected a non-nil Cmd starting the redraw tick")
	}
	if _, ok := cmd().(redrawTickMsg); !ok {
		t.Fatalf("expected the Cmd to eventually produce redrawTickMsg, got %T", cmd())
	}

	// A second pane must not start a second chain.
	_, cmd2 := m.Update(addPaneMsg{spec: testSpec("b")})
	if cmd2 != nil {
		t.Fatal("a second pane should not start a redundant tick chain")
	}
}

// TestRedrawTickStopsOnceNoPanesRemain confirms the tick chain
// reschedules itself while any pane is mounted and stops (clearing
// redrawTickRunning) once the last one closes, rather than ticking
// forever in the background.
func TestRedrawTickStopsOnceNoPanesRemain(t *testing.T) {
	m := newTestModel(testSpec("a"))
	m.redrawTickRunning = true

	next, cmd := m.Update(redrawTickMsg{})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected the tick to reschedule itself while a pane remains")
	}
	if !m.redrawTickRunning {
		t.Fatal("redrawTickRunning should stay true while rescheduling")
	}

	m.panes = nil // simulate every pane having closed
	next, cmd = m.Update(redrawTickMsg{})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("expected the tick to stop once no panes remain")
	}
	if m.redrawTickRunning {
		t.Fatal("redrawTickRunning should be cleared once the tick stops")
	}
}

// TestFKeysAreNotBindings locks in that F1-F9 no longer jump focus:
// terminal emulators keep them, and hosted programs (htop, mc, vim)
// use them too.
func TestFKeysAreNotBindings(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	for k := input.KeyF1; k <= input.KeyF9; k++ {
		if _, cmd := m.Update(input.KeyEvent{Key: k}); cmd != nil {
			t.Fatalf("F-key %v produced a Cmd (%v), want none", k, cmd())
		}
	}
}

// paneTitleIndex and paneContentIndex are the focus indices of the
// pane at 0-based document position pos (see focusPane).
func paneTitleIndex(m Model, pos int) int   { return m.controlStripFocusables() + pos*2 }
func paneContentIndex(m Model, pos int) int { return paneTitleIndex(m, pos) + 1 }

// requestedFocus runs msg through Update and returns the focus index it
// asked for, plus the Cmd it returned. Focus moves are requested through
// tui.FocusRequester, not a Cmd, so keys already waiting behind the one
// that asked can't be routed to the widget focus was leaving.
func requestedFocus(m Model, msg tui.Msg) (idx int, ok bool, cmd tui.Cmd) {
	next, cmd := m.Update(msg)
	idx, ok = next.(Model).RequestedFocus()
	return idx, ok, cmd
}

// TestReleaseFromTerminalLandsOnOwnTitleBar: Ctrl+\ (tui.ReleaseMsg)
// in pane b's Terminal must steer focus to pane b's own title bar, not
// wherever tui's default moveFocus put it (the next pane's title bar).
func TestReleaseFromTerminalLandsOnOwnTitleBar(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	id := m.paneOrder()[1]
	from := paneContentIndex(m, 1)

	idx, ok, cmd := requestedFocus(m, tui.ReleaseMsg{FromIndex: from, FromKey: paneKey(id, "term")})
	if !ok {
		t.Fatal("expected a focus request")
	}
	if want := paneTitleIndex(m, 1); idx != want {
		t.Fatalf("focus index = %d, want %d (pane b's own title bar)", idx, want)
	}
	if cmd != nil {
		t.Errorf("the request must not also come with a Cmd, got %v", cmd())
	}
}

// TestReleaseFromNonTerminalIsIgnored: only a pane's Terminal content
// releases into navigation; any other key (or none) leaves tui's default.
func TestReleaseFromNonTerminalIsIgnored(t *testing.T) {
	m := newTestModel(testSpec("a"))
	for _, key := range []any{nil, "quit-btn", 42, paneKey(1, "title")} {
		if _, ok, cmd := requestedFocus(m, tui.ReleaseMsg{FromIndex: 3, FromKey: key}); ok || cmd != nil {
			t.Errorf("FromKey %v produced a request or Cmd, want neither", key)
		}
	}
}

// TestFocusRequestIsClearedByTheNextUpdate: a request belongs to the
// Update that made it. Left set, every later Update (the 50ms redraw
// tick, for one) would drag focus back.
func TestFocusRequestIsClearedByTheNextUpdate(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	next, _ := m.Update(focusControlStripMsg{})
	if _, ok := next.(Model).RequestedFocus(); !ok {
		t.Fatal("expected a request from focusControlStripMsg")
	}
	next, _ = next.(Model).Update(redrawTickMsg{})
	if idx, ok := next.(Model).RequestedFocus(); ok {
		t.Fatalf("a later Update still reports a focus request (index %d)", idx)
	}
}

// TestReleaseKeyEndToEnd drives the real input path: with focus on pane
// b's Terminal, a real Ctrl+\ must leave focus on pane b's own title bar
// (tui's own moveFocus would have chosen pane c's) as soon as HandleInput
// returns, with no Cmd run in between.
func TestReleaseKeyEndToEnd(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	app := tui.NewApp(m, 80, 24)
	defer app.Close()
	if !app.SetFocus(paneContentIndex(m, 1)) {
		t.Fatal("could not focus pane b's content")
	}

	app.HandleInput(input.KeyEvent{Rune: '\\', Mod: input.ModCtrl})

	if got, want := app.FocusIndex(), paneTitleIndex(m, 1); got != want {
		t.Fatalf("focus index = %d, want %d (pane b's own title bar)", got, want)
	}
}

func TestNavKeyMsg(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	order := m.paneOrder()
	a, b, c := order[0], order[1], order[2]
	r := func(ch rune) input.KeyEvent { return input.KeyEvent{Rune: ch} }

	tests := []struct {
		name string
		id   int
		key  input.KeyEvent
		want tui.Msg
	}{
		{"n steps forward", a, r('n'), focusPaneMsg{id: b}},
		{"n wraps", c, r('n'), focusPaneMsg{id: a}},
		{"p steps back", b, r('p'), focusPaneMsg{id: a}},
		{"p wraps", a, r('p'), focusPaneMsg{id: c}},
		{"Right", a, input.KeyEvent{Key: input.KeyRight}, focusPaneMsg{id: b}},
		{"Down", a, input.KeyEvent{Key: input.KeyDown}, focusPaneMsg{id: b}},
		{"Left wraps", a, input.KeyEvent{Key: input.KeyLeft}, focusPaneMsg{id: c}},
		{"Up", b, input.KeyEvent{Key: input.KeyUp}, focusPaneMsg{id: a}},
		{"digit 3", a, r('3'), focusPaneMsg{id: c}},
		{"digit 1 from another pane", c, r('1'), focusPaneMsg{id: a}},
		{"digit past pane count", a, r('4'), nil},
		{"zero", a, r('0'), nil},
		{"a is the control strip", b, r('a'), focusControlStripMsg{}},
		{"Esc goes back in", b, input.KeyEvent{Key: input.KeyEsc}, focusPaneMsg{id: b}},
		{"Ctrl+\\ goes back in", b, input.KeyEvent{Rune: '\\', Mod: input.ModCtrl}, focusPaneMsg{id: b}},
		{"Ctrl+N is not n", a, input.KeyEvent{Rune: 'n', Mod: input.ModCtrl}, nil},
		{"Alt+1 is not 1", a, input.KeyEvent{Rune: '1', Mod: input.ModAlt}, nil},
		{"existing action key", a, r('x'), nil},
		{"unknown pane", 999, r('n'), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := m.navKeyMsg(tc.id, tc.key); got != tc.want {
				t.Errorf("navKeyMsg = %#v, want %#v", got, tc.want)
			}
		})
	}
}

// TestFocusPaneTargetsContent: focusPaneMsg lands on the target's
// content (not its title bar), wherever it sits in document order.
func TestFocusPaneTargetsContent(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	for pos, id := range m.paneOrder() {
		idx, ok, _ := requestedFocus(m, focusPaneMsg{id: id})
		if !ok {
			t.Fatalf("pane %d: expected a focus request", pos)
		}
		if want := paneContentIndex(m, pos); idx != want {
			t.Errorf("pane %d: focus index = %d, want %d", pos, idx, want)
		}
	}
	if _, ok, _ := requestedFocus(m, focusPaneMsg{id: 999}); ok {
		t.Errorf("unknown pane produced a focus request, want none")
	}
	if idx, ok, _ := requestedFocus(m, focusControlStripMsg{}); !ok || idx != 0 {
		t.Errorf("focusControlStripMsg = (%d, %v), want (0, true)", idx, ok)
	}
}

// TestFocusPaneRestoresMinimizedAndMovesZoom: navigating into a pane
// must never leave focus on something invisible.
func TestFocusPaneRestoresMinimizedAndMovesZoom(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	a, b := m.paneOrder()[0], m.paneOrder()[1]

	m.find(b).minimized = true
	m.Update(focusPaneMsg{id: b})
	if m.find(b).minimized {
		t.Error("navigating to a minimized pane should restore it")
	}

	m.zoomedID = a
	next, _ := m.Update(focusPaneMsg{id: b})
	if got := next.(Model).zoomedID; got != b {
		t.Errorf("zoomedID = %d, want %d (zoom should follow focus)", got, b)
	}

	m.zoomedID = 0
	next, _ = m.Update(focusPaneMsg{id: b})
	if got := next.(Model).zoomedID; got != 0 {
		t.Errorf("zoomedID = %d, want 0 (navigating must not zoom)", got)
	}
}

// TestTitleBarNavKeyEndToEnd drives the real input path: with focus on
// pane a's title bar, pressing 2 must leave focus on pane b's content
// by the time the key's own Msg has been dispatched (as Run resolves a
// widget's Cmd), with nothing left to run afterwards.
func TestTitleBarNavKeyEndToEnd(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 80, 16)
	defer app.Close()
	if !app.SetFocus(paneTitleIndex(m, 0)) {
		t.Fatal("could not focus pane a's title bar")
	}

	for _, c := range app.HandleInput(input.KeyEvent{Rune: '2'}) {
		if c == nil {
			continue
		}
		// The title bar's widget Cmd yields focusPaneMsg; Update asks for
		// focus, and tui applies it inside this Dispatch.
		app.Dispatch(c())
	}
	if got, want := app.FocusIndex(), paneContentIndex(m, 1); got != want {
		t.Fatalf("focus index = %d, want %d (pane b's content)", got, want)
	}
}

// TestPaneTitleShowsNumberLabel confirms the "[N]" hint painted in
// paneNode reaches the screen, and that the old "[F#]" form is gone.
func TestPaneTitleShowsNumberLabel(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 80, 16)
	defer app.Close()

	buf := app.Buffer().String()
	if !strings.Contains(buf, "[1]") || !strings.Contains(buf, "[2]") {
		t.Fatalf("expected both [1] and [2] labels on screen:\n%s", buf)
	}
	if strings.Contains(buf, "[F1]") {
		t.Fatalf("the [F#] label should be gone:\n%s", buf)
	}
}

// TestPaneTitleShowsFocusMarkerForColourBlindReaders confirms the text
// cue paneNode now prepends to a focused pane's title (see its own
// comment) actually reaches the screen, alongside -- not instead of --
// the existing focus colour, and that it moves with focus rather than
// staying stuck on whichever pane happened to render it first.
func TestPaneTitleShowsFocusMarkerForColourBlindReaders(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 80, 16)
	defer app.Close()

	if !app.SetFocus(paneContentIndex(m, 0)) {
		t.Fatal("could not focus pane a's content")
	}
	buf := app.Buffer().String()
	if !strings.Contains(buf, "● [1]") {
		t.Fatalf("expected the focus marker directly before pane 1's [1] label while it has focus:\n%s", buf)
	}
	if strings.Contains(buf, "● [2]") {
		t.Fatalf("pane 2 should not show the focus marker while unfocused:\n%s", buf)
	}

	if !app.SetFocus(paneContentIndex(m, 1)) {
		t.Fatal("could not focus pane b's content")
	}
	buf = app.Buffer().String()
	if strings.Contains(buf, "● [1]") {
		t.Fatalf("pane 1 should lose the focus marker once focus moves away:\n%s", buf)
	}
	if !strings.Contains(buf, "● [2]") {
		t.Fatalf("expected the focus marker to move to pane 2's [2] label:\n%s", buf)
	}
}

func TestSplittingLiveShellPanePreservesItsProcess(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	cmd := []string{"sh", "-c", "echo READY; read x; echo GOT:$x"}
	m := newTestModel(Spec{Title: "test", Argv: cmd})
	id := m.panes[0].id

	app := tui.NewApp(m, 40, 16)
	defer app.Close()

	waitForText(t, app, "READY", 3*time.Second)

	app.Dispatch(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("kyu")})
	forceRenders(app, 3)

	if strings.Contains(app.Buffer().String(), "failed to start") {
		t.Fatal("split-open pane's process was discarded and failed to restart from an already-consumed exec.Cmd — tui#3's fix should prevent this")
	}
	if !strings.Contains(app.Buffer().String(), "READY") {
		t.Fatalf("original pane's output vanished after splitting it:\n%s", app.Buffer().String())
	}
}

func TestPaneExitedMsgMarksExited(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, _ := m.Update(paneExitedMsg{id: id})
	m = next.(Model)
	if !m.panes[0].exited {
		t.Fatal("pane should be marked exited")
	}
}

func TestToggleZoomMsgSetsAndClearsZoomedID(t *testing.T) {
	m := newTestModel(testSpec("a"))
	m, _ = m.splitPane(m.panes[0].id, layout.Horizontal, testSpec("b"))
	idA, idB := m.panes[0].id, m.panes[1].id

	next, cmd := m.Update(toggleZoomMsg{id: idA})
	if cmd != nil {
		t.Fatal("toggling zoom should not produce a Cmd")
	}
	m = next.(Model)
	if m.zoomedID != idA {
		t.Fatalf("zoomedID = %d after zooming A, want %d", m.zoomedID, idA)
	}

	next, _ = m.Update(toggleZoomMsg{id: idB})
	m = next.(Model)
	if m.zoomedID != idB {
		t.Fatalf("zoomedID = %d after zooming B, want %d (should switch, not clear)", m.zoomedID, idB)
	}

	next, _ = m.Update(toggleZoomMsg{id: idB})
	m = next.(Model)
	if m.zoomedID != 0 {
		t.Fatalf("zoomedID = %d after re-toggling B, want 0 (un-zoomed)", m.zoomedID)
	}
}

func TestClosingZoomedPaneClearsZoom(t *testing.T) {
	m := newTestModel(testSpec("a"))
	m, _ = m.splitPane(m.panes[0].id, layout.Horizontal, testSpec("b"))
	idB := m.panes[1].id

	next, _ := m.Update(toggleZoomMsg{id: idB})
	m = next.(Model)
	if m.zoomedID != idB {
		t.Fatal("setup: expected B to be zoomed")
	}

	next, _ = m.Update(closePaneMsg{id: idB})
	m = next.(Model)
	if m.zoomedID != 0 {
		t.Fatalf("zoomedID = %d after closing the zoomed pane, want 0", m.zoomedID)
	}
}

// TestZoomingAPaneKeepsSiblingProcessAlive is zoom's counterpart to
// TestMinimizeKeepsProcessAliveAndStatePreserved.
func TestZoomingAPaneKeepsSiblingProcessAlive(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	cmd := []string{"sh", "-c", "echo READY; read x; echo GOT:$x"}
	m := newTestModel(Spec{Title: "shell", Argv: cmd})
	shellID := m.panes[0].id

	app := tui.NewApp(m, 40, 10)
	defer app.Close()

	waitForText(t, app, "READY", 3*time.Second)

	app.Dispatch(splitPaneMsg{id: shellID, dir: layout.Horizontal, spec: testSpec("kyu")})
	forceRenders(app, 3)
	kyuID := shellID + 1

	app.Dispatch(toggleZoomMsg{id: kyuID})
	forceRenders(app, 3)
	if strings.Contains(app.Buffer().String(), "READY") {
		t.Fatal("the shell pane should be collapsed out of view while a sibling is zoomed")
	}

	app.Dispatch(toggleZoomMsg{id: kyuID})
	waitForText(t, app, "READY", 3*time.Second)

	if strings.Contains(app.Buffer().String(), "failed to start") {
		t.Fatal("the shell pane was disposed and recreated across zoom/un-zoom — its running process was killed")
	}
}

func TestToggleHelpMsgOpensAndCloses(t *testing.T) {
	m := newTestModel(testSpec("a"))
	if m.helpOpen {
		t.Fatal("help should start closed")
	}

	next, _ := m.Update(toggleHelpMsg{})
	m = next.(Model)
	if !m.helpOpen {
		t.Fatal("expected help open after one toggleHelpMsg")
	}

	next, _ = m.Update(toggleHelpMsg{})
	m = next.(Model)
	if m.helpOpen {
		t.Fatal("expected help closed after a second toggleHelpMsg")
	}
}

func TestCloseHelpMsgClosesRegardlessOfState(t *testing.T) {
	m := newTestModel(testSpec("a"))
	next, _ := m.Update(toggleHelpMsg{})
	m = next.(Model)
	if !m.helpOpen {
		t.Fatal("setup: expected help open")
	}
	next, _ = m.Update(closeHelpMsg{})
	m = next.(Model)
	if m.helpOpen {
		t.Fatal("expected help closed after closeHelpMsg")
	}
}

// TestHelpButtonShowsHelpContentOnScreen drives the real input/render
// path (click-equivalent Enter on the help button, via the actual
// control-strip focus order) rather than just Update.
func TestHelpButtonShowsHelpContentOnScreen(t *testing.T) {
	m := newTestModel(testSpec("a"))
	app := tui.NewApp(m, 80, 24)
	defer app.Close()

	// Tab to the "help" button: one per configured preset precedes it.
	for range len(testPresets) {
		app.HandleInput(input.KeyEvent{Key: input.KeyTab})
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Key: input.KeyEnter}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 1)
	if buf := app.Buffer().String(); !strings.Contains(buf, "9mux — help") {
		t.Fatalf("expected help content on screen after activating the help button:\n%s", buf)
	}
}

func TestQuitRequestedProducesQuitCmd(t *testing.T) {
	m := newTestModel(testSpec("a"))
	_, cmd := m.Update(quitRequestedMsg{})
	if cmd == nil {
		t.Fatal("expected a non-nil Cmd")
	}
	if _, ok := cmd().(tui.QuitMsg); !ok {
		t.Fatalf("Cmd produced %T, want tui.QuitMsg", cmd())
	}
}

func TestClickedRecognizesEnterSpaceAndLeftClick(t *testing.T) {
	cases := []struct {
		name string
		e    input.Event
		want bool
	}{
		{"enter", input.KeyEvent{Key: input.KeyEnter}, true},
		{"space", input.KeyEvent{Rune: ' '}, true},
		{"other key", input.KeyEvent{Rune: 'x'}, false},
		{"left click", input.MouseEvent{Button: input.MouseLeft}, true},
		{"drag", input.MouseEvent{Button: input.MouseLeft, Drag: true}, false},
		{"release", input.MouseEvent{Button: input.MouseRelease}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := clicked(c.e); got != c.want {
				t.Errorf("clicked(%v) = %v, want %v", c.e, got, c.want)
			}
		})
	}
}

// ---- integration: real tui.App + widget.Terminal, the part with
// actual keying-correctness risk (see model.go's package doc) ----

func TestMinimizeKeepsProcessAliveAndStatePreserved(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	cmd := []string{"sh", "-c", "echo READY; read x; echo GOT:$x"}
	// A second pane in the stack: the last open pane can't be minimized.
	m := newTestModel(Spec{Title: "test", Argv: cmd}, Spec{Title: "other", Argv: []string{"sh", "-c", "read x"}})
	id := m.panes[0].id

	app := tui.NewApp(m, 40, 10)
	defer app.Close()

	waitForText(t, app, "READY", 3*time.Second)

	app.Dispatch(toggleMinimizeMsg{id: id})
	forceRenders(app, 3)
	if strings.Contains(app.Buffer().String(), "READY") {
		t.Fatal("minimized pane should not occupy screen space")
	}

	app.Dispatch(toggleMinimizeMsg{id: id})
	waitForText(t, app, "READY", 3*time.Second)

	if strings.Contains(app.Buffer().String(), "failed to start") {
		t.Fatal("pane was disposed and recreated across minimize/restore — the running process was killed")
	}
}

// TestHorizontalSplitPaneCannotMinimize drives the real input path: a
// pane that's a child of a horizontal split shouldn't be minimizable
// at all. Uses SetFocus to jump straight to the second pane's own title bar,
// then Enter (the normal click-equivalent minimize toggle) should be a
// no-op — both panes' live markers must stay visible.
func TestHorizontalSplitPaneCannotMinimize(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	a := []string{"sh", "-c", "echo MARKERA; read x"}
	b := []string{"sh", "-c", "echo MARKERB; read x"}
	m := newTestModel(Spec{Title: "a", Argv: a})
	id := m.panes[0].id
	m, _ = m.splitPane(id, layout.Horizontal, Spec{Title: "b", Argv: b})

	app := tui.NewApp(m, 80, 16)
	defer app.Close()
	waitForText(t, app, "MARKERA", 3*time.Second)
	waitForText(t, app, "MARKERB", 3*time.Second)

	if !app.SetFocus(paneTitleIndex(m, 1)) {
		t.Fatal("could not focus pane b's title bar")
	}
	for _, cmd := range app.HandleInput(input.KeyEvent{Key: input.KeyEnter}) {
		if cmd != nil {
			app.Dispatch(cmd())
		}
	}
	forceRenders(app, 2)

	buf := app.Buffer().String()
	if !strings.Contains(buf, "MARKERA") || !strings.Contains(buf, "MARKERB") {
		t.Fatalf("expected both panes' content still visible (minimize should be a no-op here):\n%s", buf)
	}
}

// TestAddingSecondPaneKeepsFirstPaneAlive is the tree-restructuring
// counterpart to TestMinimizeKeepsProcessAliveAndStatePreserved.
func TestAddingSecondPaneKeepsFirstPaneAlive(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	cmd := []string{"sh", "-c", "echo READY; read x; echo GOT:$x"}
	m := newTestModel(Spec{Title: "first", Argv: cmd})

	app := tui.NewApp(m, 40, 10)
	defer app.Close()

	waitForText(t, app, "READY", 3*time.Second)

	app.Dispatch(addPaneMsg{spec: testSpec("second")})
	forceRenders(app, 3)

	if strings.Contains(app.Buffer().String(), "failed to start") {
		t.Fatal("adding a second pane discarded the first pane's retained state — its running process was killed")
	}
	if !strings.Contains(app.Buffer().String(), "READY") {
		t.Fatalf("first pane's output vanished after adding a second pane:\n%s", app.Buffer().String())
	}
}

func TestExitedPaneShowsIndicatorAfterEvent(t *testing.T) {
	skipUnlessOnPath(t, "true")
	cmd := []string{"true"}
	m := newTestModel(Spec{Title: "test", Argv: cmd})

	app := tui.NewApp(m, 40, 10)
	defer app.Close()

	// OnExit fires opportunistically from HandleEvent (see
	// widget.Terminal's doc comment) — repeated no-op renders are
	// enough to eventually observe the exited state once the process
	// has actually exited and a render happens to run after that.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		app.Dispatch(struct{}{})
		if strings.Contains(app.Buffer().String(), "exited") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("exited indicator never appeared:\n%s", app.Buffer().String())
}

// TestExpandSpawnTokensSubstitutesIDAndMuxPID pins the plain-string
// substitution expandSpawnTokens does for a preset's {id} and $MUX_PID
// tokens — no shell involved, so this must work by literal text
// replacement alone.
func TestExpandSpawnTokensSubstitutesIDAndMuxPID(t *testing.T) {
	argv := []string{"9sh", "--listen-unix", "/tmp/9sh-$MUX_PID-{id}.sock"}
	got := expandSpawnTokens(argv, 7)
	want := []string{"9sh", "--listen-unix", "/tmp/9sh-" + strconv.Itoa(muxPID) + "-7.sock"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expandSpawnTokens(%v, 7) = %v, want %v", argv, got, want)
		}
	}
}

// TestNewPaneStateExpandsSpawnTokens confirms a preset-sourced Spec's
// {id} token is resolved against the pane's own id once newPaneState
// actually builds the exec.Cmd — the whole reason Spec carries Argv,
// not a pre-built *exec.Cmd, is so this substitution can happen here,
// after an id exists, rather than back when SpecFromPreset ran.
func TestNewPaneStateExpandsSpawnTokens(t *testing.T) {
	s := Spec{Title: "kyu", Argv: []string{"9sh", "--listen-unix", "/tmp/9sh-{id}.sock"}}
	p := newPaneState(42, s)
	want := "/tmp/9sh-42.sock"
	if got := p.command.Args[2]; got != want {
		t.Fatalf("newPaneState(42, ...).command.Args[2] = %q, want %q", got, want)
	}
}

// TestNewPaneStateExpandsBrowseCompanionTokens confirms a preset-
// sourced Spec's BrowseCompanion address gets the same {id}/$MUX_PID
// substitution as Argv, resolved once at spawn time and stashed on
// paneState.browseCompanion — the address the title bar's 'b' key
// later splits off unchanged (see TestTitleBarBKeyOpensBrowseCompanion).
func TestNewPaneStateExpandsBrowseCompanionTokens(t *testing.T) {
	s := Spec{
		Title:           "kyu",
		Argv:            []string{"9sh", "--listen-unix", "/tmp/9sh-{id}.sock"},
		BrowseCompanion: &BrowseSpec{Network: "unix", Addr: "/tmp/9sh-{id}.sock"},
	}
	p := newPaneState(42, s)
	if p.browseCompanion == nil {
		t.Fatal("expected browseCompanion to be set")
	}
	if want := "/tmp/9sh-42.sock"; p.browseCompanion.Addr != want {
		t.Fatalf("newPaneState(42, ...).browseCompanion.Addr = %q, want %q", p.browseCompanion.Addr, want)
	}
	if p.browseCompanion.Network != "unix" {
		t.Fatalf("newPaneState(42, ...).browseCompanion.Network = %q, want %q", p.browseCompanion.Network, "unix")
	}
}

func forceRenders(app *tui.App, n int) {
	for range n {
		app.Dispatch(struct{}{})
	}
}

func waitForText(t *testing.T, app *tui.App, substr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		app.Dispatch(struct{}{})
		if strings.Contains(app.Buffer().String(), substr) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %q in buffer:\n%s", substr, app.Buffer().String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// pressKey feeds one key (or mouse event) through the real input path
// and applies every resulting Cmd the way tui's Run loop does: widget
// Cmds and Update's Msgs are dispatched back in, and a FocusMsg moves
// focus.
func pressKey(app *tui.App, ev input.Event) {
	var apply func(c tui.Cmd)
	apply = func(c tui.Cmd) {
		if c == nil {
			return
		}
		switch msg := c().(type) {
		case nil:
		case tui.FocusMsg:
			app.SetFocus(msg.Index)
		case tui.BatchMsg:
			for _, sub := range msg {
				apply(sub)
			}
		case tui.QuitMsg, tui.ClipboardMsg:
		default:
			apply(app.Dispatch(msg))
		}
	}
	for _, c := range app.HandleInput(ev) {
		apply(c)
	}
}

// TestCtrlBackslashThenNMovesTypingToNextShell is the whole feature end
// to end against two real shells: with focus in pane a's Terminal,
// Ctrl+\ then n must land in pane b's Terminal, so typed text reaches
// b's process and not a's.
func TestCtrlBackslashThenNMovesTypingToNextShell(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	a := []string{"sh", "-c", "echo READYA; read x; echo A-GOT:$x; read y"}
	b := []string{"sh", "-c", "echo READYB; read x; echo B-GOT:$x; read y"}
	m := newTestModel(Spec{Title: "a", Argv: a})
	m, _ = m.splitPane(m.panes[0].id, layout.Horizontal, Spec{Title: "b", Argv: b})

	app := tui.NewApp(m, 100, 16)
	defer app.Close()
	waitForText(t, app, "READYA", 3*time.Second)
	waitForText(t, app, "READYB", 3*time.Second)

	if !app.SetFocus(paneContentIndex(m, 0)) {
		t.Fatal("could not focus pane a's content")
	}
	pressKey(app, input.KeyEvent{Rune: '\\', Mod: input.ModCtrl})
	if got, want := app.FocusIndex(), paneTitleIndex(m, 0); got != want {
		t.Fatalf("after Ctrl+\\ focus = %d, want %d (pane a's own title bar)", got, want)
	}
	pressKey(app, input.KeyEvent{Rune: 'n'})
	if got, want := app.FocusIndex(), paneContentIndex(m, 1); got != want {
		t.Fatalf("after n focus = %d, want %d (pane b's content)", got, want)
	}

	pressKey(app, input.KeyEvent{Rune: 'h'})
	pressKey(app, input.KeyEvent{Rune: 'i'})
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	waitForText(t, app, "B-GOT:hi", 3*time.Second)
	if strings.Contains(app.Buffer().String(), "A-GOT") {
		t.Fatalf("typed text reached pane a's shell instead of b's:\n%s", app.Buffer().String())
	}
}

// titleLabelStyle returns the style of the first cell of pane number's
// "[N]" title label on screen.
func titleLabelStyle(t *testing.T, app *tui.App, number int) cell.Style {
	t.Helper()
	label := fmt.Sprintf("[%d]", number)
	buf := app.Buffer()
	for y := 0; y < 24; y++ {
		var row strings.Builder
		for x := 0; x < 100; x++ {
			r := buf.At(x, y).Rune
			if r == 0 {
				r = ' '
			}
			row.WriteRune(r)
		}
		if i := strings.Index(row.String(), label); i >= 0 {
			return buf.At(i, y).Style
		}
	}
	t.Fatalf("no %s title label on screen:\n%s", label, buf.String())
	return cell.Style{}
}

// TestTitleBarFocusIsVisiblyDistinctFromContentFocus: with focus on a
// pane's title bar, letters are commands (x closes it); with focus in
// its content they go to the shell. The two must look different, or a
// user can't tell which they're in. Only the focused title bar itself
// gets the extra background color; the same pane with content focus, and
// other panes' title bars, keep the barIdle/barFocus pair. Every state
// draws white text.
func TestTitleBarFocusIsVisiblyDistinctFromContentFocus(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 100, 16)
	defer app.Close()
	if barCmd == barFocus || barCmd == barIdle {
		t.Fatalf("setup: the title-bar focus color must differ from barFocus and barIdle")
	}
	check := func(what string, pane int, want cell.Color) {
		t.Helper()
		st := titleLabelStyle(t, app, pane)
		if st.Bg != want {
			t.Errorf("%s: pane %d title bg = %v, want %v", what, pane, st.Bg, want)
		}
		if st.Fg != barText {
			t.Errorf("%s: pane %d title text = %v, want white %v", what, pane, st.Fg, barText)
		}
	}

	app.SetFocus(paneContentIndex(m, 0))
	check("content focused", 1, barFocus)

	app.SetFocus(paneTitleIndex(m, 0))
	check("title focused", 1, barCmd)
	check("other pane", 2, barIdle)

	app.SetFocus(paneContentIndex(m, 0))
	check("back in the content", 1, barFocus)
}

// TestControlStripFocusIsASecondColor: a focused control-strip button
// swaps to barStripFocus instead of toggling reverse video, and its
// text is white either way.
func TestControlStripFocusIsASecondColor(t *testing.T) {
	m := newTestModel(testSpec("a"))
	app := tui.NewApp(m, 100, 16)
	defer app.Close()

	app.SetFocus(paneContentIndex(m, 0))
	if got := app.Buffer().At(2, 0).Style; got.Bg != barCmd || got.Fg != barText {
		t.Errorf("unfocused control strip = %v on %v, want white on %v", got.Fg, got.Bg, barCmd)
	}
	app.SetFocus(0)
	if got := app.Buffer().At(2, 0).Style; got.Bg != barStripFocus || got.Fg != barText {
		t.Errorf("focused control-strip button = %v on %v, want white on %v", got.Fg, got.Bg, barStripFocus)
	}
}

// TestChromeNeverUsesReverseVideo guards the fix for ConPTY (WSL2, Windows
// Terminal), which can leave stale swapped colors after a partial redraw
// that only toggles SGR reverse: focus in 9mux's own chrome (control strip
// and title bars) is shown with solid background colors, in every focus
// state. Hosted terminal content is out of scope: it paints whatever the
// program does, including its cursor.
func TestChromeNeverUsesReverseVideo(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 100, 16)
	defer app.Close()

	for idx := 0; app.SetFocus(idx); idx++ {
		buf := app.Buffer()
		for x := 0; x < 100; x++ {
			if buf.At(x, 0).Style.Attr&cell.AttrReverse != 0 {
				t.Errorf("focus index %d: control strip cell x=%d uses reverse video", idx, x)
				break
			}
		}
		for n := 1; n <= 2; n++ {
			if titleLabelStyle(t, app, n).Attr&cell.AttrReverse != 0 {
				t.Errorf("focus index %d: pane %d title bar uses reverse video", idx, n)
			}
		}
	}
}

func TestZoomHidesControlStripAndAUnzoomsToIt(t *testing.T) {
	m := newTestModel(testSpec("a"))
	id := m.panes[0].id
	next, _ := m.Update(splitPaneMsg{id: id, dir: layout.Horizontal, spec: testSpec("b")})
	m = next.(Model)
	next, _ = m.Update(toggleZoomMsg{id: id})
	m = next.(Model)

	app := tui.NewApp(m, 60, 10)
	defer app.Close()
	forceRenders(app, 1)
	buf := app.Buffer()
	row0 := ""
	for x := 0; x < 60; x++ {
		row0 += string(buf.At(x, 0).Rune)
	}
	if strings.Contains(row0, "quit") || strings.Contains(row0, "help") {
		t.Errorf("control strip still visible while zoomed: %q", row0)
	}
	if !strings.Contains(row0, "[zoomed]") {
		t.Errorf("zoomed pane's title bar should be the top row, got %q", row0)
	}

	next, _ = m.Update(focusControlStripMsg{})
	m = next.(Model)
	if m.zoomedID != 0 {
		t.Error("focusing the control strip should leave zoom")
	}
	if idx, ok := m.RequestedFocus(); !ok || idx != 0 {
		t.Errorf("RequestedFocus = %d,%v, want 0,true", idx, ok)
	}
}

// TestTitleShowsWhichFocusStateThePaneIsIn pins the three looks a pane
// can have, which have to be told apart because they route keys
// differently: content focused (● marker, only the "Ctrl+\ commands"
// way in), title bar focused (▶ marker, CMD tag and the command
// cheat-sheet), and unfocused (no marker, no hints). Their bar colors
// are TestTitleBarFocusIsVisiblyDistinctFromContentFocus's job.
func TestTitleShowsWhichFocusStateThePaneIsIn(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	app := tui.NewApp(m, 100, 16)
	defer app.Close()

	if !app.SetFocus(paneContentIndex(m, 0)) {
		t.Fatal("could not focus pane a's content")
	}
	buf := app.Buffer().String()
	for _, want := range []string{"● [1]", `Ctrl+\ commands`} {
		if !strings.Contains(buf, want) {
			t.Errorf("content focused: missing %q:\n%s", want, buf)
		}
	}
	for _, not := range []string{"CMD", "x/d/r/z", "▶"} {
		if strings.Contains(buf, not) {
			t.Errorf("content focused: should not show %q:\n%s", not, buf)
		}
	}

	if !app.SetFocus(paneTitleIndex(m, 0)) {
		t.Fatal("could not focus pane a's title bar")
	}
	buf = app.Buffer().String()
	for _, want := range []string{"▶ [1]", "CMD", "x/d/r/z/l/+/-/</>", "Esc back"} {
		if !strings.Contains(buf, want) {
			t.Errorf("title focused: missing %q:\n%s", want, buf)
		}
	}
	for _, not := range []string{"●", `Ctrl+\ commands`} {
		if strings.Contains(buf, not) {
			t.Errorf("title focused: should not show %q:\n%s", not, buf)
		}
	}

	// Pane b stayed unfocused throughout: its title is just the label.
	if strings.Count(buf, "[2]") != 1 || strings.Contains(buf, "● [2]") || strings.Contains(buf, "▶ [2]") {
		t.Errorf("unfocused pane b should show no marker:\n%s", buf)
	}
}

// TestBrowsePaneContentHintIsShiftTab: a browsing pane has no Ctrl+\
// release key, so its content-focused hint names the key that does
// reach its title bar.
func TestBrowsePaneContentHintIsShiftTab(t *testing.T) {
	m := newTestModel(Spec{Title: "browse", Browse: &BrowseSpec{Network: "tcp", Addr: "127.0.0.1:1"}})
	app := tui.NewApp(m, 100, 16)
	defer app.Close()
	if !app.SetFocus(paneContentIndex(m, 0)) {
		t.Fatal("could not focus the browse pane's content")
	}
	forceRenders(app, 1)
	buf := app.Buffer().String()
	if !strings.Contains(buf, "Shift+Tab commands") || strings.Contains(buf, `Ctrl+\ commands`) {
		t.Fatalf("browse pane content focused: want the Shift+Tab hint only:\n%s", buf)
	}
	// ...and the hint is true: Shift+Tab really does reach CMD mode.
	app.HandleInput(input.KeyEvent{Key: input.KeyTab, Mod: input.ModShift})
	forceRenders(app, 1)
	if buf := app.Buffer().String(); !strings.Contains(buf, "▶ [1]") || !strings.Contains(buf, "CMD") {
		t.Fatalf("Shift+Tab from the browse pane's content should land on its title bar:\n%s", buf)
	}
}

// TestCloseShowsFocusMarkerImmediately: closing a pane with 'x' lands on
// the title bar of the pane that took its place (the previous pane when
// the last one closes), and the very first frame after the close already
// shows it in CMD mode — no further render or key needed. tui reports the
// focused key one render late, so without closePane's explicit focus
// request that frame showed no pane as focused at all.
func TestCloseShowsFocusMarkerImmediately(t *testing.T) {
	for _, tc := range []struct {
		closePos int
		wantMark string
	}{
		{0, "▶ [1] ▾ bbb"},
		{1, "▶ [2] ▾ ccc"},
		{2, "▶ [2] ▾ bbb"},
	} {
		m := newTestModel(testSpec("aaa"), testSpec("bbb"), testSpec("ccc"))
		app := tui.NewApp(m, 100, 30)
		if !app.SetFocus(paneTitleIndex(m, tc.closePos)) {
			t.Fatalf("could not focus title bar %d", tc.closePos)
		}
		forceRenders(app, 1)
		for _, cmd := range app.HandleInput(input.KeyEvent{Rune: 'x'}) {
			if cmd != nil {
				if msg := cmd(); msg != nil {
					app.Dispatch(msg)
				}
			}
		}
		buf := app.Buffer().String()
		if strings.Contains(buf, "[3]") {
			t.Errorf("closing pane %d: still three panes:\n%s", tc.closePos, buf)
		}
		if !strings.Contains(buf, tc.wantMark) || !strings.Contains(buf, "CMD") {
			t.Errorf("closing pane %d: want %q in the first frame after close:\n%s", tc.closePos, tc.wantMark, buf)
		}
		app.Close()
	}
}

// TestClosingEveryPaneInASplitReclaimsItsSpace: closing both halves of a
// split used to leave the now-empty split node in the tree, still holding
// its weight, so it laid out as a blank region the remaining pane never
// grew into. The emptied node must be dropped — nested ones included —
// and the survivor must fill the screen.
func TestClosingEveryPaneInASplitReclaimsItsSpace(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	skipUnlessOnPath(t, "stty")
	// aaa keeps printing its own terminal size: with no frame to look
	// for, that's what shows how big the pane is.
	ticker := Spec{Title: "aaa", Argv: []string{"sh", "-c", "while :; do stty size; sleep 0.02; done"}}
	m := newTestModel(ticker, testSpec("bbb"))
	app := tui.NewApp(m, 60, 20)
	defer app.Close()
	idB := m.panes[1].id
	idC, idD := m.nextID+1, m.nextID+2
	app.Dispatch(splitPaneMsg{id: idB, dir: layout.Horizontal, spec: testSpec("ccc")})
	app.Dispatch(splitPaneMsg{id: idC, dir: layout.Vertical, spec: testSpec("ddd")})
	for _, id := range []int{idD, idB, idC} {
		app.Dispatch(closePaneMsg{id: id})
	}

	buf := app.Buffer()
	if s := buf.String(); strings.Contains(s, "[2]") || !strings.Contains(s, "aaa") {
		t.Fatalf("expected only pane aaa left:\n%s", s)
	}
	// The survivor fills every row below the control strip and its own
	// title bar.
	waitForText(t, app, fmt.Sprintf("%d %d", buf.Height-2, buf.Width), 5*time.Second)
}

// TestTreeChangesShowFocusImmediately guards the other ways the pane
// tree changes against the lag closePane once had (see
// TestCloseShowsFocusMarkerImmediately): tui reports the focused key
// one render late, so a change that moved the focused widget's index
// would draw the wrong pane as focused until the next key. Splitting,
// minimizing, zooming, moving focus directly (SetFocus, which is what a
// tui.FocusMsg applies) and clicking a title bar or a pane's content
// must all show their final state in the very first frame: one more
// render must not change it. Every pane runs a long sleep, so no pane
// exiting between frames can change the screen instead.
func TestTreeChangesShowFocusImmediately(t *testing.T) {
	sleeper := []string{"sleep", "100"}
	skipUnlessOnPath(t, "sleep")
	presets := []config.Preset{{Name: "a", Argv: sleeper}}
	spec := func(title string) Spec { return Spec{Title: title, Argv: sleeper} }
	key := func(r rune) func(*tui.App) {
		return func(app *tui.App) { pressKey(app, input.KeyEvent{Rune: r}) }
	}
	enter := func(app *tui.App) { pressKey(app, input.KeyEvent{Key: input.KeyEnter}) }
	then := func(steps ...func(*tui.App)) func(*tui.App) {
		return func(app *tui.App) {
			for _, s := range steps {
				s(app)
			}
		}
	}
	// click presses the left button on title's title bar, or dy rows
	// below it (into that pane's content).
	click := func(title string, dy int) func(*tui.App) {
		return func(app *tui.App) {
			for y, line := range strings.Split(app.Buffer().String(), "\n") {
				if x := strings.Index(line, title); x >= 0 {
					pressKey(app, input.MouseEvent{X: len([]rune(line[:x])), Y: y + dy, Button: input.MouseLeft})
					return
				}
			}
			t.Fatalf("no title bar %q on screen", title)
		}
	}
	actions := []struct {
		name string
		do   func(*tui.App)
	}{
		{"split down", then(key('d'), key('1'))},
		{"split right", then(key('r'), key('1'))},
		{"minimize", enter},
		{"minimize and restore", then(enter, enter)},
		{"minimize and move on", then(enter, key('n'))},
		{"zoom", key('z')},
		{"zoom and unzoom", then(key('z'), key('z'))},
		{"split while zoomed", then(key('z'), key('d'), key('1'))},
		{"focus first title", func(app *tui.App) { app.SetFocus(paneTitleIndex(Model{presets: presets}, 0)) }},
		{"focus last content", func(app *tui.App) { app.SetFocus(paneContentIndex(Model{presets: presets}, 2)) }},
		{"click aaa title", click("aaa", 0)},
		{"click ccc title", click("ccc", 0)},
		{"click bbb content", click("bbb", 2)},
	}
	for _, rows := range []bool{true, false} {
		for pos := range 3 {
			for _, a := range actions {
				name := fmt.Sprintf("rows=%v/pane %d/%s", rows, pos, a.name)
				m := New(presets, nilEnv, spec("aaa"), spec("bbb"), spec("ccc"))
				if !rows {
					m.root.dir = otherDirection(m.root.dir)
				}
				app := tui.NewApp(m, 100, 30)
				if !app.SetFocus(paneTitleIndex(m, pos)) {
					t.Fatalf("%s: could not focus title bar %d", name, pos)
				}
				forceRenders(app, 1)
				a.do(app)
				first := app.Buffer().String()
				forceRenders(app, 1)
				if next := app.Buffer().String(); next != first {
					t.Errorf("%s: the next render changed the screen\n--- first frame:\n%s\n--- next frame:\n%s", name, first, next)
				}
				app.Close()
			}
		}
	}
}

// TestGrownPaneScrollsToItsNewBottom: once a pane grows (here, by
// zooming it), its shell's output runs down to the new bottom row. tui
// before v0.14.2 kept the terminal's old bottom scroll margin after a
// grow, so the output kept scrolling inside the pane's old height with
// blank rows below it.
func TestGrownPaneScrollsToItsNewBottom(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	ticker := Spec{Title: "aaa", Argv: []string{"sh", "-c", "while :; do echo tick; sleep 0.02; done"}}
	m := newTestModel(ticker, testSpec("bbb"))
	app := tui.NewApp(m, 60, 20)
	defer app.Close()
	waitForText(t, app, "tick", 5*time.Second)
	// Let the output fill the unzoomed pane and start scrolling there.
	time.Sleep(300 * time.Millisecond)
	app.Dispatch(toggleZoomMsg{id: m.panes[0].id})

	deadline := time.Now().Add(5 * time.Second)
	for {
		forceRenders(app, 1)
		buf := app.Buffer()
		// The row above the last: after each echo the cursor waits on an
		// empty last row.
		last := strings.Split(buf.String(), "\n")[buf.Height-2]
		if strings.HasPrefix(last, "tick") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("zoomed pane's output should reach its bottom, found %q above the last row:\n%s", last, buf.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ---- minimize: gestures, the "one pane stays open" rule, restore on focus ----

func TestMinimizeGesture(t *testing.T) {
	arrow := chevronColumn(1)
	cases := []struct {
		name string
		e    input.Event
		want bool
	}{
		{"Enter", input.KeyEvent{Key: input.KeyEnter}, true},
		{"Space", input.KeyEvent{Rune: ' '}, false},
		{"click on arrow", input.MouseEvent{X: arrow, Button: input.MouseLeft}, true},
		{"click on the space after arrow", input.MouseEvent{X: arrow + 1, Button: input.MouseLeft}, true},
		{"click on title text", input.MouseEvent{X: arrow + 3, Button: input.MouseLeft}, false},
		{"click on marker", input.MouseEvent{X: 0, Button: input.MouseLeft}, false},
		{"drag on arrow", input.MouseEvent{X: arrow, Button: input.MouseLeft, Drag: true}, false},
	}
	for _, c := range cases {
		if got := minimizeGesture(c.e, arrow); got != c.want {
			t.Errorf("%s: minimizeGesture = %v, want %v", c.name, got, c.want)
		}
	}
	if chevronColumn(10) != 2 {
		t.Errorf("chevronColumn(10) = %d, want 2 (no [N] shown past 9)", chevronColumn(10))
	}
}

func TestMinimizeRefusesLastOpenPane(t *testing.T) {
	single := newTestModel(testSpec("a"))
	next, _ := single.Update(toggleMinimizeMsg{id: single.panes[0].id})
	if next.(Model).panes[0].minimized {
		t.Error("a lone pane must not minimize: the screen would be left blank")
	}

	m := newTestModel(testSpec("a"), testSpec("b"))
	next, _ = m.Update(toggleMinimizeMsg{id: m.panes[0].id})
	m = next.(Model)
	next, _ = m.Update(toggleMinimizeMsg{id: m.panes[1].id})
	m = next.(Model)
	if !m.panes[0].minimized || m.panes[1].minimized {
		t.Errorf("minimized = %v/%v, want true/false: the stack's last open pane must stay open",
			m.panes[0].minimized, m.panes[1].minimized)
	}
}

func TestClosingLastOpenPaneRestoresAnother(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"), testSpec("c"))
	for _, i := range []int{0, 1} {
		next, _ := m.Update(toggleMinimizeMsg{id: m.panes[i].id})
		m = next.(Model)
	}
	next, _ := m.Update(closePaneMsg{id: m.panes[2].id})
	m = next.(Model)
	open := 0
	for _, p := range m.panes {
		if !p.minimized {
			open++
		}
	}
	if open == 0 {
		t.Error("closing the only open pane left every remaining pane minimized (blank space)")
	}
}

func TestMinimizedFlagClearedOutsideStack(t *testing.T) {
	m := newTestModel(testSpec("a"), testSpec("b"))
	next, _ := m.Update(toggleMinimizeMsg{id: m.panes[0].id})
	m = next.(Model)
	next, _ = m.Update(closePaneMsg{id: m.panes[1].id})
	m = next.(Model)
	if m.panes[0].minimized {
		t.Error("the only pane left is still flagged minimized")
	}
}

func TestTabIntoMinimizedPaneRestoresIt(t *testing.T) {
	sleeper := []string{"sleep", "100"}
	skipUnlessOnPath(t, "sleep")
	m := newTestModel(Spec{Title: "aaa", Argv: sleeper}, Spec{Title: "bbb", Argv: sleeper})
	app := tui.NewApp(m, 60, 12)
	defer app.Close()
	app.SetFocus(paneTitleIndex(m, 0))
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	forceRenders(app, 1)
	if !m.panes[0].minimized {
		t.Fatal("Enter on the title bar should minimize a stacked pane")
	}
	pressKey(app, input.KeyEvent{Key: input.KeyTab})
	forceRenders(app, 2)
	if m.panes[0].minimized {
		t.Error("Tab moved focus into a minimized pane's content without restoring it")
	}
}

func TestClickOnTitleFocusesWithoutMinimizing(t *testing.T) {
	sleeper := []string{"sleep", "100"}
	skipUnlessOnPath(t, "sleep")
	m := newTestModel(Spec{Title: "aaa", Argv: sleeper}, Spec{Title: "bbb", Argv: sleeper})
	app := tui.NewApp(m, 60, 12)
	defer app.Close()
	forceRenders(app, 1)
	titleRow := -1
	for y, line := range strings.Split(app.Buffer().String(), "\n") {
		if strings.Contains(line, "aaa") {
			titleRow = y
			break
		}
	}
	if titleRow < 0 {
		t.Fatal("no aaa title bar on screen")
	}
	pressKey(app, input.MouseEvent{X: chevronColumn(1) + 4, Y: titleRow, Button: input.MouseLeft})
	forceRenders(app, 1)
	if m.panes[0].minimized {
		t.Fatal("clicking a stacked pane's title text minimized it")
	}
	if !strings.Contains(app.Buffer().String(), "CMD") {
		t.Error("clicking a title bar should put it in CMD mode")
	}
	pressKey(app, input.MouseEvent{X: chevronColumn(1), Y: titleRow, Button: input.MouseLeft})
	forceRenders(app, 1)
	if !m.panes[0].minimized {
		t.Error("clicking the ▾ arrow should minimize the pane")
	}
}

// ---- program titles and clipboard pass-through ----

func TestDisplayTitle(t *testing.T) {
	long := "me@buildhost: ~/projects/some/very/deep/directory/9mux"
	cases := []struct{ program, want string }{
		{"", "shell"},
		{"shell", "shell"},
		{"  me@box: ~/src  ", "shell: me@box: ~/src"},
		{"bad\x1b]title\x07", "shell: bad]title"},
		{long, "shell: me@buildhost: ~…p/directory/9mux"},
	}
	for _, c := range cases {
		got := displayTitle(&paneState{title: "shell", programTitle: c.program})
		if got != c.want {
			t.Errorf("displayTitle(%q) = %q, want %q", c.program, got, c.want)
		}
	}
	if n := len([]rune(strings.TrimPrefix(displayTitle(&paneState{title: "shell", programTitle: long}), "shell: "))); n != maxProgramTitle {
		t.Errorf("truncated program title is %d runes, want %d", n, maxProgramTitle)
	}
}

func TestPaneClipboardMsgCopiesToRealTerminal(t *testing.T) {
	m := newTestModel(testSpec("a"))
	_, cmd := m.Update(paneClipboardMsg{text: "copied"})
	if cmd == nil {
		t.Fatal("paneClipboardMsg produced no Cmd; the copy would be lost")
	}
	if msg, ok := cmd().(tui.ClipboardMsg); !ok || msg.Text != "copied" {
		t.Errorf("Cmd produced %#v, want tui.ClipboardMsg{Text: \"copied\"}", cmd())
	}
}

func TestProgramTitleShowsInTitleBar(t *testing.T) {
	skipUnlessOnPath(t, "sh")
	m := newTestModel(Spec{Title: "shell", Argv: []string{"sh", "-c", `printf '\033]2;me@box: ~/src\007'; sleep 5`}})
	app := tui.NewApp(m, 80, 8)
	defer app.Close()
	waitForText(t, app, "shell: me@box: ~/src", 3*time.Second)
}

// ---- pane labels ----

// labelApp is two stacked sleeping panes, "aaa" and "bbb", with focus on
// aaa's title bar.
func labelApp(t *testing.T) (*tui.App, Model) {
	t.Helper()
	sleeper := []string{"sleep", "100"}
	skipUnlessOnPath(t, "sleep")
	m := newTestModel(Spec{Title: "aaa", Argv: sleeper}, Spec{Title: "bbb", Argv: sleeper})
	app := tui.NewApp(m, 90, 12)
	t.Cleanup(func() { app.Close() })
	app.SetFocus(paneTitleIndex(m, 0))
	forceRenders(app, 1)
	return app, m
}

func typeText(app *tui.App, s string) {
	for _, r := range s {
		pressKey(app, input.KeyEvent{Rune: r})
	}
}

func TestLabelTypedTextIsNotCommands(t *testing.T) {
	app, m := labelApp(t)
	pressKey(app, input.KeyEvent{Rune: 'l'})
	forceRenders(app, 1)
	if !strings.Contains(app.Buffer().String(), "label: ▏") {
		t.Fatalf("'l' should open the label editor:\n%s", app.Buffer().String())
	}
	// x would close the pane and n would move focus, if they were commands.
	typeText(app, "fix nx")
	pressKey(app, input.KeyEvent{Key: input.KeyBackspace})
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	forceRenders(app, 1)
	if len(m.panes) != 2 {
		t.Fatal("typing 'x' in the label editor closed a pane")
	}
	buf := app.Buffer().String()
	if !strings.Contains(buf, "aaa: fix n") {
		t.Errorf("label not shown after Enter:\n%s", buf)
	}
	if !strings.Contains(buf, "▶ [1]") {
		t.Errorf("Enter should leave the title bar in CMD mode:\n%s", buf)
	}
}

func TestLabelEscCancelsAndEmptyClears(t *testing.T) {
	app, m := labelApp(t)
	pressKey(app, input.KeyEvent{Rune: 'l'})
	typeText(app, "keep")
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})

	pressKey(app, input.KeyEvent{Rune: 'l'})
	typeText(app, "-more")
	pressKey(app, input.KeyEvent{Key: input.KeyEsc})
	if m.panes[0].label != "keep" || m.panes[0].editingLabel {
		t.Fatalf("after Esc: label = %q, editing = %v; want \"keep\", false", m.panes[0].label, m.panes[0].editingLabel)
	}
	if !m.titleHasFocus(m.panes[0].id) {
		t.Error("Esc in the label editor should stay on the title bar, not go into the pane")
	}

	pressKey(app, input.KeyEvent{Rune: 'l'})
	for range "keep" {
		pressKey(app, input.KeyEvent{Key: input.KeyBackspace})
	}
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	if m.panes[0].label != "" {
		t.Errorf("saving an empty label should clear it, got %q", m.panes[0].label)
	}
}

func TestLabelPasteAndLengthCap(t *testing.T) {
	app, m := labelApp(t)
	pressKey(app, input.KeyEvent{Rune: 'l'})
	pressKey(app, input.PasteEvent{Text: "two\nlines\x1b"})
	typeText(app, strings.Repeat("z", 50))
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	got := m.panes[0].label
	if !strings.HasPrefix(got, "two lines") || strings.ContainsAny(got, "\n\x1b") {
		t.Errorf("label = %q, want the paste with its newline as a space and no control characters", got)
	}
	if n := len([]rune(got)); n != maxLabel {
		t.Errorf("label is %d runes, want it capped at %d", n, maxLabel)
	}
}

func TestLabelEditAbandonedWhenFocusLeaves(t *testing.T) {
	app, m := labelApp(t)
	pressKey(app, input.KeyEvent{Rune: 'l'})
	typeText(app, "half")
	pressKey(app, input.KeyEvent{Key: input.KeyTab})
	forceRenders(app, 1)
	if m.panes[0].editingLabel || m.panes[0].label != "" {
		t.Errorf("after Tab away: editing = %v, label = %q; want false, \"\"", m.panes[0].editingLabel, m.panes[0].label)
	}
}

func TestLabelReplacesProgramTitleAndSurvivesMinimize(t *testing.T) {
	p := &paneState{title: "shell", programTitle: "me@box: ~/src", label: "build"}
	if got := displayTitle(p); got != "shell: build" {
		t.Errorf("displayTitle = %q, want %q", got, "shell: build")
	}
	app, m := labelApp(t)
	pressKey(app, input.KeyEvent{Rune: 'l'})
	typeText(app, "build")
	pressKey(app, input.KeyEvent{Key: input.KeyEnter})
	pressKey(app, input.KeyEvent{Key: input.KeyEnter}) // minimize
	forceRenders(app, 1)
	if !m.panes[0].minimized {
		t.Fatal("Enter after saving the label should minimize the stacked pane")
	}
	if !strings.Contains(app.Buffer().String(), "▸ aaa: build") {
		t.Errorf("minimized pane should still show its label:\n%s", app.Buffer().String())
	}
}

// ---- window title ----

func TestWindowTitleFollowsFocusedPane(t *testing.T) {
	m := newTestModel(testSpec("aaa"), testSpec("bbb"))
	a, b := m.panes[0], m.panes[1]
	check := func(want string) {
		t.Helper()
		if got := tui.Model(m).(tui.WindowTitler).WindowTitle(); got != want {
			t.Errorf("WindowTitle = %q, want %q", got, want)
		}
	}
	check("9mux") // nothing focused yet

	a.programTitle = "vim"
	b.programTitle = "htop"
	m.SetFocusedKey(paneKey(a.id, "term"))
	check("9mux: aaa: vim")

	m.SetFocusedKey(paneKey(b.id, "title")) // a title bar counts too
	check("9mux: bbb: htop")

	b.label = "monitor"
	check("9mux: bbb: monitor")

	m.SetFocusedKey("strip-0") // the control strip
	check("9mux")
}
