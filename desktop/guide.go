package main

import (
	"encoding/base64"
	"fmt"
	"html"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// macOS doesn't let any app turn Accessibility or Screen Recording on for itself, not even with a
// dialog: only the person can, in System Settings. So when Settings › Setup asks for one (the office
// shows macOS's own request and opens the pane, internal/deps/access.go), the harness also sends
// `hive-deck:permission-guide:<id>` and the app floats a small window beside System Settings that
// says what to do there, step by step, with Hive Deck to drag into the list, the way ChatGPT's
// computer use does. Once macOS allows it, the harness sends `hive-deck:permission-guide:done`, the
// guide closes and the app comes back to the front.

// guidePrefix starts the harness's messages about the guide.
const guidePrefix = "hive-deck:permission-guide:"

// The guide window's own messages, from its buttons.
const (
	guideReveal   = "hive-deck:guide:reveal"
	guideSettings = "hive-deck:guide:settings"
	guideClose    = "hive-deck:guide:close"
)

// guideName is the guide window's name, which is how its messages are told apart.
const guideName = "hive-deck-permission-guide"

// guideFor is what the guide says for each permission Setup asks for.
type guideFor struct {
	title string // the permission, as System Settings names it
	pane  string // its anchor in Privacy & Security
	extra string // a last step of its own, if any
}

var guides = map[string]guideFor{
	"accessibility": {title: "Accessibility", pane: "Privacy_Accessibility"},
	"screen-recording": {
		title: "Screen & System Audio Recording", pane: "Privacy_ScreenCapture",
		extra: "If macOS offers to <b>Quit &amp; Reopen</b> Hive Deck, choose <b>Later</b>: it sees the change without a restart.",
	},
}

// wantsGuide is the guide the office's page asks for ("accessibility", "screen-recording", or
// "done" to close it), from its main frame.
func wantsGuide(message string, from *application.OriginInfo, office string) (string, bool) {
	id, ok := strings.CutPrefix(message, guidePrefix)
	if !ok || office == "" || from == nil || !from.IsMainFrame || !sameOrigin(from.Origin, office) {
		return "", false
	}
	if _, known := guides[id]; !known && id != "done" {
		return "", false
	}
	return id, true
}

// The guide window, while it's open.
var guideWin struct {
	sync.Mutex
	w *application.WebviewWindow
}

// showGuide opens the guide for id, or shows it for id if it's open already.
func showGuide(app *application.App, id string) {
	g := guides[id]
	page := guidePage(id, appBundle(), appIcon)
	guideWin.Lock()
	defer guideWin.Unlock()
	if guideWin.w != nil {
		guideWin.w.SetHTML(page)
		guideWin.w.Show()
		return
	}
	w := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            guideName,
		Title:           "Allow " + g.title,
		Width:           360,
		Height:          610,
		DisableResize:   true,
		AlwaysOnTop:     true,
		InitialPosition: application.WindowXY,
		// At the left of the screen, beside System Settings, which opens in the middle.
		X:    32,
		Y:    96,
		HTML: page,
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 40,
			Backdrop:                application.MacBackdropTranslucent,
		},
	})
	// Closed by its own red button: forget it, so the next ask opens a new one.
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		guideWin.Lock()
		if guideWin.w == w {
			guideWin.w = nil
		}
		guideWin.Unlock()
	})
	guideWin.w = w
}

// closeGuide closes the guide, if it's open.
func closeGuide() {
	guideWin.Lock()
	w := guideWin.w
	guideWin.w = nil
	guideWin.Unlock()
	if w != nil {
		w.Close()
	}
}

// fromGuide handles a message from the guide window's buttons. It says whether message was one.
func fromGuide(w application.Window, message string) bool {
	if w == nil || w.Name() != guideName {
		return false
	}
	switch {
	case message == guideClose:
		closeGuide()
	case message == guideReveal:
		if app := appBundle(); app != "" {
			run("/usr/bin/open", "-R", app)
		}
	case strings.HasPrefix(message, guideSettings+":"):
		if g, ok := guides[strings.TrimPrefix(message, guideSettings+":")]; ok {
			run("/usr/bin/open", "x-apple.systempreferences:com.apple.preference.security?"+g.pane)
		}
	}
	return true
}

func run(name string, args ...string) {
	if runtime.GOOS != "darwin" {
		return
	}
	if err := exec.Command(name, args...).Start(); err != nil {
		log.Printf("%s: %v", name, err)
	}
}

// appBundle is the Hive Deck.app this runs from, or "" when it isn't in one (a build run from a
// checkout, which macOS files under the terminal instead).
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return bundleOf(exe)
}

func bundleOf(exe string) string {
	i := strings.Index(exe, ".app/Contents/MacOS/")
	if i < 0 {
		return ""
	}
	return exe[:i+len(".app")]
}

// guidePage is the guide for id: its steps, and Hive Deck to drag into the list when app is known.
func guidePage(id, app string, icon []byte) string {
	g := guides[id]
	img := "data:image/png;base64," + base64.StdEncoding.EncodeToString(icon)
	tile := ""
	if app != "" {
		file := (&url.URL{Scheme: "file", Path: app}).String()
		tile = fmt.Sprintf(`<a class="tile" href="%s" draggable="true" data-file="%s" title="Drag into the list in System Settings, or click to show it in Finder"><img src="%s" alt=""><span><b>Hive Deck</b><small>Drag into the list, or click to show it in Finder</small></span></a>`,
			html.EscapeString(file), html.EscapeString(file), img)
	}
	steps := []string{
		"Find <b>Hive Deck</b> in the list in System Settings and turn its switch <b>on</b>.",
		"Not in the list? Click <b>+</b> under it and pick Hive Deck in Applications, or drag Hive Deck from here into the list:" + tile,
		"Confirm with <b>Touch ID</b> or your password.",
	}
	if g.extra != "" {
		steps = append(steps, g.extra)
	}
	var li strings.Builder
	for i, s := range steps {
		fmt.Fprintf(&li, `<li><i>%d</i><div>%s</div></li>`, i+1, s)
	}
	return fmt.Sprintf(`<!doctype html><meta charset="utf-8"><meta name="color-scheme" content="light dark"><title>Allow %[1]s</title><style>
*{box-sizing:border-box}
html,body{margin:0;height:100%%;background:transparent;color:#1d1d1f;font:13px/1.45 -apple-system,BlinkMacSystemFont,'Segoe UI',system-ui,sans-serif;-webkit-user-select:none;user-select:none;cursor:default}
main{display:flex;flex-direction:column;height:100%%;overflow:auto;padding:44px 20px 16px}
.x{position:fixed;top:10px;right:10px;width:24px;height:24px;border:0;border-radius:6px;background:transparent;color:inherit;font-size:15px;line-height:24px;opacity:.6}
.x:hover{opacity:1;background:rgba(127,127,127,.18)}
h1{font-size:15px;font-weight:600;margin:0 0 4px}
p.sub{margin:0 0 16px;color:#6e6e73}
ol{list-style:none;margin:0;padding:0;display:flex;flex-direction:column;gap:12px}
li{display:flex;gap:10px;align-items:flex-start}
li>i{flex:none;width:22px;height:22px;border-radius:50%%;background:rgba(127,127,127,.2);font-style:normal;font-weight:600;font-size:12px;display:grid;place-items:center}
li:first-child>i{background:#0a84ff;color:#fff}
li>div{padding-top:2px}
.tile{display:flex;gap:10px;align-items:center;margin-top:8px;padding:8px 10px;border:1px solid rgba(127,127,127,.35);border-radius:10px;background:rgba(255,255,255,.55);color:inherit;text-decoration:none;cursor:grab;-webkit-user-drag:element}
.tile:active{cursor:grabbing}
.tile img{width:32px;height:32px;-webkit-user-drag:none;pointer-events:none}
.tile span{display:flex;flex-direction:column}.tile small{color:#6e6e73}
.note{margin:16px 0 0;color:#6e6e73;font-size:12px}
footer{margin-top:auto;display:flex;gap:8px;justify-content:flex-end;padding-top:16px}
button.b{font:inherit;padding:5px 12px;border-radius:7px;border:1px solid rgba(127,127,127,.35);background:rgba(255,255,255,.7);color:inherit}
button.b.primary{background:#0a84ff;border-color:#0a84ff;color:#fff}
@media (prefers-color-scheme:dark){html,body{color:#ececec}p.sub,.tile small,.note{color:#98989d}.tile{background:rgba(255,255,255,.06)}button.b{background:rgba(255,255,255,.08)}}
</style><main>
<button class="x" id="x" title="Close" aria-label="Close">✕</button>
<h1>Allow %[1]s</h1>
<p class="sub">macOS doesn’t let an app switch this on by itself: only you can, in the System Settings window beside this one.</p>
<ol>%[2]s</ol>
<p class="note">This closes by itself once macOS allows it. Is Hive Deck’s switch on already, but Setup still says no? That switch is for an older copy of the app: press <b>Ask again</b> in Setup.</p>
<footer><button class="b" id="open">Open System Settings</button><button class="b primary" id="done">Done</button></footer>
</main><script>
const send = (m) => window.webkit && window.webkit.messageHandlers && window.webkit.messageHandlers.external && window.webkit.messageHandlers.external.postMessage(m);
const close = () => send(%[3]q);
document.getElementById('x').addEventListener('click', close);
document.getElementById('done').addEventListener('click', close);
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });
document.getElementById('open').addEventListener('click', () => send(%[4]q));
const tile = document.querySelector('.tile');
if (tile) {
  tile.addEventListener('click', (e) => { e.preventDefault(); send(%[5]q); });
  tile.addEventListener('dragstart', (e) => {
    const file = tile.dataset.file;
    e.dataTransfer.effectAllowed = 'copyLink';
    e.dataTransfer.setData('text/uri-list', file);
    e.dataTransfer.setData('text/plain', file);
  });
}
</script>`, html.EscapeString(g.title), li.String(), guideClose, guideSettings+":"+id, guideReveal)
}
