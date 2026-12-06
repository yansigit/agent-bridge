// Package muse posts into a user's Muse (muse.ai) chats from the shell.
//
// Muse chat is not a REST API: the web app talks over an encrypted
// Noise-protocol WebSocket and there is no public endpoint an outside
// program can post to. This CLI therefore drives a dedicated Chrome
// profile that is signed in to the user's Muse account, opens the
// target chat in the real web app, types into the composer and (for
// `read`) reads the rendered messages back out of the DOM.
//
// Go port of the original Node/playwright-core implementation, built
// on chromedp (pure Go, Chrome DevTools Protocol, no Node runtime).
// Same commands, same environment variables, same profile directory,
// so an existing sign-in carries over unchanged.
//
// Commands:
//
//	muse-cli status                      JSON: browser/auth/composer state
//	muse-cli login                       Open the app and wait until signed in
//	muse-cli chats [--query <text>]      List sidebar chats as JSON lines
//	muse-cli open <target>               Open a chat (index | title | uuid | url)
//	muse-cli send [--chat <target>] [--wait] <text...>
//	                                     Post a message; --wait also prints
//	                                     the assistant reply when it finishes
//	muse-cli read [--chat <target>] [--limit N]
//	                                     Print messages of a chat as JSON lines
//
// Environment:
//
//	MUSE_CLI_PROFILE     Chrome profile dir (default ~/.muse-cli/profile)
//	MUSE_CLI_HEADLESS    "1" for headless (default: headed)
//	MUSE_CLI_EXECUTABLE  Chrome/Chromium binary path (default: system Chrome)
//	MUSE_CLI_PROXY       Proxy server URL, if the network needs one
//	MUSE_CLI_URL         App URL (default https://muse.ai/)
package muse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/chromedp"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func defaultProfile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".muse-cli/profile"
	}
	return filepath.Join(home, ".muse-cli", "profile")
}

var (
	appURL     = envOr("MUSE_CLI_URL", "https://muse.ai/")
	profileDir = envOr("MUSE_CLI_PROFILE", defaultProfile())
	headless   = os.Getenv("MUSE_CLI_HEADLESS") == "1"
	executable = os.Getenv("MUSE_CLI_EXECUTABLE")
	proxy      = os.Getenv("MUSE_CLI_PROXY")
)

// DOM contract of the muse.ai web app.
const (
	selEditor = `[data-lexical-editor="true"], [data-hatch-composer-root] textarea, ` +
		`[data-hatch-composer-root] [contenteditable="true"]`
	selComposerRoot = `[data-hatch-composer-root]`
	selStopButton   = `[data-testid="hatch-composer-stop-button"]`
	selActionSlot   = `[data-hatch-composer-action-slot]`
	selMessage      = `[data-message-item]`
	selAssistant    = `[data-message-item][data-message-role="assistant"]`
	selThreadRow    = `[data-testid="hatch-thread-row"]`
	selErrorNotice  = `[data-testid="assistant-response-error-notice"]`
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var digitsRe = regexp.MustCompile(`^\d+$`)

func jsQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

type session struct {
	ctx   context.Context
	close func()
}

func stripAutomationFlag(cmd *exec.Cmd) {
	args := make([]string, 0, len(cmd.Args))
	for _, a := range cmd.Args {
		if a == "--enable-automation" {
			continue
		}
		args = append(args, a)
	}
	cmd.Args = args
}

func launch(timeout time.Duration) (*session, error) {
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		return nil, err
	}
	opts := []chromedp.ExecAllocatorOption{
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.UserDataDir(profileDir),
		chromedp.WindowSize(1366, 900),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.ModifyCmdFunc(stripAutomationFlag),
	}
	if headless {
		opts = append(opts, chromedp.Headless)
	}
	if executable != "" {
		opts = append(opts, chromedp.ExecPath(executable))
	}
	if proxy != "" {
		opts = append(opts, chromedp.ProxyServer(proxy),
			chromedp.Flag("ignore-certificate-errors", true))
	}
	allocCtx, allocCancel := chromedp.NewExecAllocator(context.Background(), opts...)
	browserCtx, browserCancel := chromedp.NewContext(allocCtx)
	// The first Run starts the browser, and the browser lives as long as
	// that call's context — so start it on the untimed browser context,
	// then do the actual work on a timeout-derived context.
	if _, err := chromedp.Run(browserCtx, chromedp.Evaluate[chromedp.Void]("1")); err != nil {
		browserCancel()
		allocCancel()
		return nil, fmt.Errorf("could not start Chrome: %w", err)
	}
	ctx, timeoutCancel := context.WithTimeout(browserCtx, timeout)
	return &session{ctx: ctx, close: func() {
		timeoutCancel()
		browserCancel()
		allocCancel()
	}}, nil
}

// --- low-level page helpers -------------------------------------------------

func evalAs[T any](s *session, expr string) (T, error) {
	return chromedp.Run(s.ctx, chromedp.Evaluate[T](expr))
}

func (s *session) evalVoid(expr string) error {
	_, err := evalAs[chromedp.Void](s, expr)
	return err
}

func (s *session) evalString(expr string) string {
	out, err := evalAs[string](s, expr)
	if err != nil {
		return ""
	}
	return out
}

func (s *session) evalInt(expr string) int {
	n, err := evalAs[int](s, expr)
	if err != nil {
		return 0
	}
	return n
}

func (s *session) evalBool(expr string) bool {
	b, err := evalAs[bool](s, expr)
	if err != nil {
		return false
	}
	return b
}

func (s *session) count(sel string) int {
	return s.evalInt(`document.querySelectorAll(` + jsQuote(sel) + `).length`)
}

func visibleJS(sel string) string {
	return `(()=>{const e=document.querySelector(` + jsQuote(sel) + `);` +
		`if(!e)return false;const r=e.getBoundingClientRect();` +
		`const st=getComputedStyle(e);` +
		`return r.width>0&&r.height>0&&st.display!=='none'&&st.visibility!=='hidden'})()`
}

func (s *session) waitVisible(sel string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s.evalBool(visibleJS(sel)) {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("element not visible within %s: %s", timeout, sel)
}

func (s *session) location() string {
	u, err := chromedp.Run(s.ctx, chromedp.Location())
	if err != nil {
		return ""
	}
	return u
}

func (s *session) navigate(url string) error {
	_, err := chromedp.Run(s.ctx, chromedp.Navigate(url))
	return err
}

func (s *session) gotoApp() error {
	if !strings.HasPrefix(s.location(), "https://muse.ai") {
		if err := s.navigate(appURL); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) click(sel string) error {
	_, err := chromedp.Run(s.ctx, chromedp.Click(chromedp.CSS(sel)))
	return err
}

func (s *session) clickJS(jsExpr string) error {
	_, err := chromedp.Run(s.ctx, chromedp.Click(chromedp.JSPath(jsExpr)))
	return err
}

// --- auth -------------------------------------------------------------------

type authInfo struct {
	Status   int             `json:"status"`
	OK       bool            `json:"ok"`
	ViewerID json.RawMessage `json:"viewerId"`
	Error    string          `json:"error,omitempty"`
}

func (s *session) checkAuth() authInfo {
	kick := `(()=>{window.__museAuth=undefined;` +
		`fetch('/api/auth/check',{method:'POST',headers:{'content-type':'application/json'},` +
		`body:'{}',credentials:'same-origin'})` +
		`.then(async r=>{let j=null;try{j=await r.json()}catch(e){}` +
		`window.__museAuth={status:r.status,ok:!!(j&&j.ok),` +
		`viewerId:(j&&j.viewer_id)===undefined?null:j.viewer_id}})` +
		`.catch(e=>{window.__museAuth={status:0,ok:false,error:String(e)}});return true})()`
	if err := s.evalVoid(kick); err != nil {
		return authInfo{Error: err.Error()}
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		raw := s.evalString(`window.__museAuth?JSON.stringify(window.__museAuth):''`)
		if raw != "" {
			var a authInfo
			if err := json.Unmarshal([]byte(raw), &a); err == nil {
				return a
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return authInfo{Error: "auth check timed out"}
}

// --- composer ---------------------------------------------------------------

func (s *session) waitForComposer(timeout time.Duration) error {
	if err := s.waitVisible(selEditor, timeout); err != nil {
		return err
	}
	// The composer root is optional; when present, wait out aria-busy.
	if s.count(selComposerRoot) > 0 {
		start := time.Now()
		for time.Since(start) < 12*time.Second {
			busy := s.evalString(`(()=>{const e=document.querySelector(` +
				jsQuote(selComposerRoot) +
				`);return e?String(e.getAttribute('aria-busy')):'missing'})()`)
			if busy != "true" {
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
	}
	return nil
}

func (s *session) composerText() string {
	return s.evalString(`(()=>{const e=document.querySelector(` + jsQuote(selEditor) + `);` +
		`if(!e)return '';` +
		`return (e.tagName==='TEXTAREA'||e.tagName==='INPUT')?e.value:(e.innerText||'')})()`)
}

// --- chat navigation ----------------------------------------------------------

func (s *session) waitForThreadRows(timeout time.Duration) {
	// The sidebar renders after the app shell, and its rows arrive
	// progressively: reading as soon as the first row appears truncates
	// the list (observed: 26 of 34 chats). Wait for the first row, then
	// keep polling until the row count stops growing, then settle.
	_ = s.waitVisible(selThreadRow, timeout)
	deadline := time.Now().Add(timeout)
	last := -1
	stable := 0
	for time.Now().Before(deadline) {
		n := s.count(selThreadRow)
		if n > 0 && n == last {
			stable++
			if stable >= 3 {
				break
			}
		} else {
			stable = 0
			last = n
		}
		time.Sleep(300 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
}

// The sidebar is a virtualized list: only the rows inside its viewport
// are in the DOM (observed: 26 of 34 at a 900px window). Reading or
// searching it therefore means scrolling it through, top to bottom,
// and collecting what each window shows.
var sidebarScrollerJS = `(()=>{const rows=document.querySelectorAll(` +
	jsQuote(selThreadRow) + `);if(!rows.length)return null;` +
	`let e=rows[0].parentElement;` +
	`while(e){const st=getComputedStyle(e);` +
	`if((st.overflowY==='auto'||st.overflowY==='scroll')&&e.scrollHeight>e.clientHeight)return e;` +
	`e=e.parentElement}` +
	`return document.scrollingElement||document.documentElement})()`

var (
	scrollSidebarTopJS  = `(()=>{const sc=` + sidebarScrollerJS + `;if(sc)sc.scrollTop=0;return true})()`
	scrollSidebarStepJS = `(()=>{const sc=` + sidebarScrollerJS + `;` +
		`if(!sc)return JSON.stringify({top:0,max:0});` +
		`sc.scrollTop=sc.scrollTop+sc.clientHeight;` +
		`return JSON.stringify({top:sc.scrollTop,max:sc.scrollHeight-sc.clientHeight})})()`
	readSidebarRowsJS = `JSON.stringify([...document.querySelectorAll(` +
		jsQuote(selThreadRow) + `)].map(el=>({` +
		`title:(el.innerText||'').replace(/\s+/g,' ').replace(/\s*More thread actions\s*$/i,'').trim(),` +
		`active:el.getAttribute('aria-current')==='page'||el.getAttribute('aria-selected')==='true'` +
		`})).filter(c=>c.title))`
)

// collectChats scrolls the sidebar through and merges the rows each
// window renders, in first-seen (top-to-bottom) order.
func (s *session) collectChats() []chatInfo {
	s.waitForThreadRows(15 * time.Second)
	_ = s.evalVoid(scrollSidebarTopJS)
	time.Sleep(300 * time.Millisecond)
	seen := map[string]bool{}
	var ordered []chatInfo
	addVisible := func() int {
		raw := s.evalString(readSidebarRowsJS)
		var rows []chatInfo
		if raw == "" || json.Unmarshal([]byte(raw), &rows) != nil {
			return 0
		}
		added := 0
		for _, r := range rows {
			if !seen[r.Title] {
				seen[r.Title] = true
				ordered = append(ordered, chatInfo{Title: r.Title, Active: r.Active})
				added++
			}
		}
		return added
	}
	addVisible()
	for i := 0; i < 40; i++ {
		raw := s.evalString(scrollSidebarStepJS)
		var st struct {
			Top int `json:"top"`
			Max int `json:"max"`
		}
		_ = json.Unmarshal([]byte(raw), &st)
		time.Sleep(350 * time.Millisecond)
		added := addVisible()
		if st.Top >= st.Max-1 && added == 0 {
			break
		}
	}
	for i := range ordered {
		ordered[i].Index = i
	}
	_ = s.evalVoid(scrollSidebarTopJS)
	return ordered
}

// clickChatByTitle scrolls the sidebar until a row whose title contains
// the query is rendered, then clicks it.
func (s *session) clickChatByTitle(query string) error {
	s.waitForThreadRows(15 * time.Second)
	find := `[...document.querySelectorAll(` + jsQuote(selThreadRow) + `)]` +
		`.find(e=>(e.innerText||'').toLowerCase().includes(` +
		jsQuote(strings.ToLower(query)) + `))`
	_ = s.evalVoid(scrollSidebarTopJS)
	time.Sleep(300 * time.Millisecond)
	for i := 0; i < 40; i++ {
		if s.evalBool(`!!(` + find + `)`) {
			return s.clickJS(find)
		}
		raw := s.evalString(scrollSidebarStepJS)
		var st struct {
			Top int `json:"top"`
			Max int `json:"max"`
		}
		_ = json.Unmarshal([]byte(raw), &st)
		time.Sleep(350 * time.Millisecond)
		if st.Top >= st.Max-1 {
			if s.evalBool(`!!(` + find + `)`) {
				return s.clickJS(find)
			}
			break
		}
	}
	return fmt.Errorf("no chat matching %q", query)
}

func (s *session) openChat(target string) error {
	target = strings.TrimSpace(target)
	switch {
	case target == "":
		if err := s.gotoApp(); err != nil {
			return err
		}
	case digitsRe.MatchString(target):
		if err := s.gotoApp(); err != nil {
			return err
		}
		var idx int
		fmt.Sscanf(target, "%d", &idx)
		chats := s.collectChats()
		if idx >= len(chats) {
			return fmt.Errorf("chat index %s out of range", target)
		}
		if err := s.clickChatByTitle(chats[idx].Title); err != nil {
			return err
		}
	case strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://"):
		if err := s.navigate(target); err != nil {
			return err
		}
	case uuidRe.MatchString(target):
		if err := s.navigate("https://muse.ai/thread/" + target); err != nil {
			return err
		}
	default:
		if err := s.gotoApp(); err != nil {
			return err
		}
		if err := s.clickChatByTitle(target); err != nil {
			return err
		}
	}
	time.Sleep(1200 * time.Millisecond)
	return s.waitForComposer(60 * time.Second)
}

// --- keyboard (CDP Input domain) ---------------------------------------------

const modControl = 2 // CDP Input.Modifier: Alt=1, Control=2, Meta=4, Shift=8

func (s *session) keyEvent(typ input.DispatchKeyEventType, key, code string, vk int, modifiers int, text string) error {
	_, err := chromedp.Run(s.ctx, chromedp.Action[chromedp.Void](
		func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
			_, err := cdp.Call(ctx, t, input.DispatchKeyEvent, input.DispatchKeyEventParams{
				Type:                  typ,
				Key:                   key,
				Code:                  code,
				WindowsVirtualKeyCode: int64(vk),
				NativeVirtualKeyCode:  int64(vk),
				Modifiers:             int64(modifiers),
				Text:                  text,
			})
			return chromedp.Void{}, err
		}))
	return err
}

func (s *session) pressKey(key, code string, vk int, modifiers int, text string) error {
	if err := s.keyEvent(input.DispatchKeyEventTypeKeyDown, key, code, vk, modifiers, text); err != nil {
		return err
	}
	return s.keyEvent(input.DispatchKeyEventTypeKeyUp, key, code, vk, modifiers, "")
}

func (s *session) insertText(text string) error {
	_, err := chromedp.Run(s.ctx, chromedp.Action[chromedp.Void](
		func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
			_, err := cdp.Call(ctx, t, input.InsertText, input.InsertTextParams{Text: text})
			return chromedp.Void{}, err
		}))
	return err
}

func (s *session) typeText(text string) error {
	for _, r := range text {
		if r == '\n' {
			if err := s.pressKey("Enter", "Enter", 13, 0, "\r"); err != nil {
				return err
			}
			continue
		}
		str := string(r)
		if err := s.keyEvent(input.DispatchKeyEventTypeKeyDown, str, "", 0, 0, str); err != nil {
			return err
		}
		if err := s.keyEvent(input.DispatchKeyEventTypeKeyUp, str, "", 0, 0, ""); err != nil {
			return err
		}
	}
	return nil
}

// --- commands -----------------------------------------------------------------

func viewerJSON(a authInfo) json.RawMessage {
	if len(a.ViewerID) == 0 {
		return json.RawMessage("null")
	}
	return a.ViewerID
}

func cmdStatus() error {
	s, err := launch(2 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.gotoApp(); err != nil {
		return err
	}
	auth := s.checkAuth()
	composerReady := s.waitVisible(selEditor, 8*time.Second) == nil
	out := map[string]interface{}{
		"loggedIn":      auth.OK,
		"viewerId":      viewerJSON(auth),
		"composerReady": composerReady,
		"url":           s.location(),
		"profileDir":    profileDir,
		"headless":      headless,
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	return nil
}

func cmdLogin() error {
	if headless {
		return fmt.Errorf("login needs a visible browser: unset MUSE_CLI_HEADLESS")
	}
	s, err := launch(6 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.gotoApp(); err != nil {
		return err
	}
	deadline := time.Now().Add(300 * time.Second)
	for time.Now().Before(deadline) {
		auth := s.checkAuth()
		if auth.OK {
			out := map[string]interface{}{"loggedIn": true, "viewerId": viewerJSON(auth)}
			b, _ := json.Marshal(out)
			fmt.Println(string(b))
			return nil
		}
		time.Sleep(2 * time.Second)
	}
	return fmt.Errorf("login timed out: complete the Meta sign-in in the opened Chrome window")
}

type chatInfo struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	Active bool   `json:"active"`
}

func cmdChats(query string) error {
	s, err := launch(2 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.gotoApp(); err != nil {
		return err
	}
	chats := s.collectChats()
	q := strings.ToLower(query)
	for _, c := range chats {
		if q != "" && !strings.Contains(strings.ToLower(c.Title), q) {
			continue
		}
		b, _ := json.Marshal(c)
		fmt.Println(string(b))
	}
	return nil
}

func cmdOpen(target string) error {
	s, err := launch(2 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.openChat(target); err != nil {
		return err
	}
	out := map[string]interface{}{"ok": true, "url": s.location()}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	return nil
}

type message struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

func cmdRead(target string, limit int) error {
	s, err := launch(2 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.openChat(target); err != nil {
		return err
	}
	raw := s.evalString(`JSON.stringify([...document.querySelectorAll(` +
		jsQuote(selMessage) + `)].map(el=>({` +
		`role:el.getAttribute('data-message-role')||'',` +
		`text:(el.innerText||'').replace(/^(You:|User message:|Assistant message:)\s*/i,'').trim()` +
		`})).filter(m=>m.text))`)
	var all []message
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &all); err != nil {
			return err
		}
	}
	if limit > 0 && len(all) > limit {
		all = all[len(all)-limit:]
	}
	for _, m := range all {
		b, _ := json.Marshal(m)
		fmt.Println(string(b))
	}
	return nil
}

func cmdSend(target, text string, wait bool) error {
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("nothing to send")
	}
	s, err := launch(6 * time.Minute)
	if err != nil {
		return err
	}
	defer s.close()
	if err := s.openChat(target); err != nil {
		return err
	}
	if auth := s.checkAuth(); !auth.OK {
		return fmt.Errorf("not signed in: run `muse-cli login` first")
	}
	before := s.count(selAssistant)
	if err := s.click(selEditor); err != nil {
		return err
	}
	_ = s.pressKey("a", "KeyA", 65, modControl, "")
	_ = s.pressKey("Delete", "Delete", 46, 0, "")
	if err := s.insertText(text); err != nil {
		// fall through to the typing fallback below
		_ = err
	}
	time.Sleep(150 * time.Millisecond)
	if strings.TrimSpace(s.composerText()) == "" {
		if err := s.typeText(text); err != nil {
			return err
		}
	}
	time.Sleep(150 * time.Millisecond)
	t0 := time.Now()
	if err := s.pressKey("Enter", "Enter", 13, 0, "\r"); err != nil {
		return err
	}
	sent := false
	for i := 0; i < 12; i++ {
		time.Sleep(300 * time.Millisecond)
		txt := strings.TrimSpace(s.composerText())
		stop := s.count(selStopButton)
		if txt == "" || stop > 0 {
			sent = true
			break
		}
	}
	if !sent {
		lastBtn := `(()=>{const b=document.querySelectorAll(` +
			jsQuote(selActionSlot+` button`) + `);return b[b.length-1]})()`
		if s.evalBool(`!!(` + lastBtn + `)`) {
			_ = s.clickJS(lastBtn)
		}
		_ = s.pressKey("Enter", "Enter", 13, modControl, "\r")
		time.Sleep(600 * time.Millisecond)
		sent = strings.TrimSpace(s.composerText()) == ""
	}
	if !sent {
		return fmt.Errorf("message did not leave the composer")
	}
	out := map[string]interface{}{"sent": true, "url": s.location()}
	if wait {
		deadline := t0.Add(240 * time.Second)
		lastText := ""
		stableSince := time.Now()
		started := false
		for time.Now().Before(deadline) {
			stop := s.count(selStopButton)
			if stop > 0 {
				started = true
			}
			if n := s.count(selAssistant); n > before {
				txt := s.evalString(`(()=>{const a=document.querySelectorAll(` +
					jsQuote(selAssistant) +
					`);return a.length?(a[a.length-1].innerText||''):''})()`)
				if txt != lastText {
					lastText = txt
					stableSince = time.Now()
				}
				idle := time.Since(stableSince)
				if stop == 0 && ((started && idle > 1200*time.Millisecond) ||
					(!started && idle > 2500*time.Millisecond)) {
					break
				}
			}
			if s.count(selErrorNotice) > 0 {
				msg := s.evalString(`(()=>{const e=document.querySelector(` +
					jsQuote(selErrorNotice) + `);return e?(e.innerText||''):''})()`)
				if msg == "" {
					msg = "assistant error"
				}
				out["error"] = msg
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		out["reply"] = strings.TrimSpace(lastText)
		out["elapsedMs"] = time.Since(t0).Milliseconds()
	}
	b, _ := json.Marshal(out)
	fmt.Println(string(b))
	return nil
}

// --- entry point ---------------------------------------------------------------

func parseFlags(args []string, known ...string) (map[string]string, []string) {
	flags := map[string]string{}
	var rest []string
	isKnown := func(name string) bool {
		for _, k := range known {
			if k == name {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "--") && isKnown(a[2:]) {
			name := a[2:]
			if name == "wait" {
				flags["wait"] = "true"
			} else if i+1 < len(args) {
				i++
				flags[name] = args[i]
			}
		} else {
			rest = append(rest, a)
		}
	}
	return flags, rest
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: agent-bridge muse <status|login|chats|open|read|send> [options]\n"+
		"  send [--chat <target>] [--wait] <text...>   (text may also come from stdin)")
}

// Run executes one muse command group invocation and returns its exit code.
func Run(args []string) int {
	if err := runArgs(args); err != nil {
		if errors.Is(err, errUsage) {
			return 2
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

var errUsage = errors.New("usage")

func runArgs(args []string) error {
	if len(args) == 0 {
		usage()
		return errUsage
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "status":
		return cmdStatus()
	case "login":
		return cmdLogin()
	case "chats":
		flags, _ := parseFlags(rest, "query")
		return cmdChats(flags["query"])
	case "open":
		target := ""
		if len(rest) > 0 {
			target = rest[0]
		}
		return cmdOpen(target)
	case "read":
		flags, _ := parseFlags(rest, "chat", "limit")
		limit := 50
		if v := flags["limit"]; v != "" {
			var n int
			if _, err := fmt.Sscanf(v, "%d", &n); err == nil {
				limit = n
			}
		}
		return cmdRead(flags["chat"], limit)
	case "send":
		flags, parts := parseFlags(rest, "chat", "wait")
		text := strings.Join(parts, " ")
		if strings.TrimSpace(text) == "" {
			if st, _ := os.Stdin.Stat(); st != nil && (st.Mode()&os.ModeCharDevice) == 0 {
				data, _ := io.ReadAll(os.Stdin)
				text = string(data)
			}
		}
		return cmdSend(flags["chat"], strings.TrimSpace(text), flags["wait"] == "true")
	default:
		usage()
		return errUsage
	}
}
