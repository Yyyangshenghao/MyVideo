package app

import (
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// hotkeyAction is what a global shortcut does: it works while MyVideo is
// in the background too. Its keys are an accelerator, as Alt+Shift+M.
type hotkeyAction struct {
	id, name, note string
	def            string // the keys it has until changed
	run            func(a *App)
}

var hotkeyActions = []hotkeyAction{
	{id: "toggleMain", name: "显示 / 隐藏主窗口", note: "在别的程序里也能把 MyVideo 叫到最前", def: "Alt+Shift+M", run: (*App).toggleMain},
	{id: "pauseAll", name: "全部暂停 / 继续", note: "所有播放窗口", def: "Alt+Shift+Space", run: (*App).toggleAllPlaying},
	{id: "muteAll", name: "全部静音 / 取消", note: "所有播放窗口", def: "Alt+Shift+S", run: (*App).toggleAllMuted},
}

var iconKeyboard = svgIcon(`<rect x="3" y="6.5" width="18" height="11" rx="2"/><path d="M7 10h.01M10.3 10h.01M13.7 10h.01M17 10h.01M8 14h8"/>`)

// defaultHotkeys is the keys of each action, from settings.json over the
// defaults; "" is none.
func defaultHotkeys(saved map[string]string) map[string]string {
	keys := map[string]string{}
	for _, h := range hotkeyActions {
		keys[h.id] = h.def
		if k, ok := saved[h.id]; ok {
			keys[h.id] = k
		}
	}
	return keys
}

// dropHotkeys gives every key back to the system, and takeHotkey takes k
// for run; tests, without a main loop for them, replace both.
var (
	dropHotkeys = func() { mygo.GlobalShortcut.UnregisterAll() }
	takeHotkey  = func(k, name string, run func()) error {
		return mygo.GlobalShortcut.RegisterWith(k, mygo.GlobalShortcutOptions{Description: name}, run)
	}
)

// registerHotkeys gives the system the shortcuts anew, noting those it
// would not take, as keys another app holds.
func (a *App) registerHotkeys() {
	dropHotkeys()
	a.hotkeyErrs = map[string]string{}
	if a.recording != "" {
		return // the keys pressed go to the field recording them
	}
	for _, h := range hotkeyActions {
		k := a.hotkeys[h.id]
		if k == "" {
			continue
		}
		run := h.run
		if err := takeHotkey(k, h.name, func() { run(a) }); err != nil {
			log.Printf("hotkey %s %s: %v", h.id, k, err)
			a.hotkeyErrs[h.id] = "无法注册，可能被其他应用占用"
		}
	}
}

// toggleMain brings the browser to the front, or hides it when it is.
func (a *App) toggleMain() {
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if w.IsVisible() && !w.IsMinimized() && w.IsFocused() {
		w.Hide()
		return
	}
	a.showMain()
}

// showMain brings the browser to the front, from wherever it was.
func (a *App) showMain() {
	w := a.win
	if w == nil || w.IsDestroyed() {
		return
	}
	if w.IsMinimized() {
		w.Restore()
	}
	w.Show()
	mygo.App.Focus()
	w.Focus()
}

// hotkeyName writes keys as the platform does: ⌥⇧M on macOS, Alt+Shift+M
// elsewhere.
func hotkeyName(keys string) string {
	if keys == "" {
		return "未设置"
	}
	if ui.Cmd != ui.Super {
		return keys
	}
	var b strings.Builder
	parts := strings.Split(keys, "+")
	for i, p := range parts {
		if i == len(parts)-1 {
			switch p {
			case "Space":
				p = "空格"
			case "Up":
				p = "↑"
			case "Down":
				p = "↓"
			case "Left":
				p = "←"
			case "Right":
				p = "→"
			case "Enter":
				p = "↩"
			case "Backspace":
				p = "⌫"
			case "Delete":
				p = "⌦"
			case "Tab":
				p = "⇥"
			}
			b.WriteString(p)
			break
		}
		b.WriteString(map[string]string{"Ctrl": "⌃", "Alt": "⌥", "Shift": "⇧", "Super": "⌘"}[p])
	}
	return b.String()
}

// keyNames are the keys a shortcut may end in, as accelerators name them.
var keyNames = func() map[ui.Key]string {
	m := map[ui.Key]string{
		ui.KeySpace: "Space", ui.KeyEnter: "Enter", ui.KeyTab: "Tab", ui.KeyBackspace: "Backspace", ui.KeyDelete: "Delete",
		ui.KeyInsert: "Insert", ui.KeyHome: "Home", ui.KeyEnd: "End", ui.KeyPageUp: "PageUp", ui.KeyPageDown: "PageDown",
		ui.KeyUp: "Up", ui.KeyDown: "Down", ui.KeyLeft: "Left", ui.KeyRight: "Right",
		ui.KeyMinus: "-", ui.KeyEqual: "=", ui.KeyComma: ",", ui.KeyPeriod: ".", ui.KeySlash: "/", ui.KeySemicolon: ";",
		ui.KeyQuote: "'", ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeyBackquote: "`",
	}
	letters := []ui.Key{ui.KeyA, ui.KeyB, ui.KeyC, ui.KeyD, ui.KeyE, ui.KeyF, ui.KeyG, ui.KeyH, ui.KeyI, ui.KeyJ, ui.KeyK, ui.KeyL, ui.KeyM,
		ui.KeyN, ui.KeyO, ui.KeyP, ui.KeyQ, ui.KeyR, ui.KeyS, ui.KeyT, ui.KeyU, ui.KeyV, ui.KeyW, ui.KeyX, ui.KeyY, ui.KeyZ}
	for i, k := range letters {
		m[k] = string(rune('A' + i))
	}
	digits := []ui.Key{ui.Key0, ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6, ui.Key7, ui.Key8, ui.Key9}
	for i, k := range digits {
		m[k] = string(rune('0' + i))
	}
	fs := []ui.Key{ui.KeyF1, ui.KeyF2, ui.KeyF3, ui.KeyF4, ui.KeyF5, ui.KeyF6, ui.KeyF7, ui.KeyF8, ui.KeyF9, ui.KeyF10, ui.KeyF11, ui.KeyF12}
	for i, k := range fs {
		m[k] = "F" + string(rune('1'+i))
		if i >= 9 {
			m[k] = "F1" + string(rune('0'+i-9))
		}
	}
	return m
}()

// accelerator is the shortcut of a key pressed with mods, or why it
// cannot be one: "" with no reason for a modifier alone, still being held.
func accelerator(key ui.Key, mods ui.Modifiers) (keys, why string) {
	name, ok := keyNames[key]
	if !ok {
		return "", ""
	}
	fn := len(name) > 1 && name[0] == 'F' && name[1] >= '0' && name[1] <= '9'
	if mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && !fn {
		if ui.Cmd == ui.Super {
			return "", "要带上 ⌃、⌥ 或 ⌘ 中的一个"
		}
		return "", "要带上 Ctrl、Alt 或 Win 中的一个"
	}
	var parts []string
	for _, m := range []struct {
		mod  ui.Modifiers
		name string
	}{{ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}, {ui.Super, "Super"}} {
		if mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, name), "+"), ""
}

// setHotkey gives action id keys ("" for none), unless another action has them.
func (a *App) setHotkey(id, keys string) {
	a.recording, a.recordNote = "", ""
	if keys != "" {
		for _, h := range hotkeyActions {
			if h.id != id && a.hotkeys[h.id] == keys {
				a.recordNote = id + "\x00与「" + h.name + "」重复"
				a.registerHotkeys()
				return
			}
		}
	}
	a.hotkeys[id] = keys
	a.registerHotkeys()
	a.savePrefs()
}

func (a *App) startRecording(id string) {
	a.recording, a.recordNote, a.recordFocus = id, "", true
	a.registerHotkeys() // let go of them all: the keys pressed are for the field
}

func (a *App) stopRecording() {
	if a.recording == "" {
		return
	}
	a.recording = ""
	a.registerHotkeys()
}

// hotkeySection is 全局快捷键 in 设置: each action, the keys it has, and the
// way to record others.
func (a *App) hotkeySection(c *ui.Context) {
	for _, hk := range hotkeyActions {
		a.hotkeyRow(c, hk)
	}
}

func (a *App) hotkeyRow(c *ui.Context, hk hotkeyAction) {
	t := c.Theme()
	row := ui.Row(c.Key("hotkey-"+hk.id)).Padding(10, 8).Gap(10).Radius(10).AlignItems(ui.Center)
	if row.Hovered() {
		row.Background(settingHover(c))
	}
	row.Children(func() {
		ui.Column(c).Grow(1).Shrink(1).Gap(3).Children(func() {
			ui.Text(c, hk.name).FontSize(14).FontWeight(700).SingleLine()
			note, color := hk.note, t.TextMuted
			if id, msg, ok := strings.Cut(a.recordNote, "\x00"); ok && id == hk.id {
				note, color = msg, t.Danger
			} else if e := a.hotkeyErrs[hk.id]; e != "" {
				note, color = e, t.Danger
			}
			ui.Text(c, note).FontSize(12).TextColor(color).SingleLine().Ellipsis("…")
		})
		a.keyField(c, hk)
		keys := a.hotkeys[hk.id]
		if panelButton(c.Key("hotkey-reset-"+hk.id), iconReload, "恢复默认（"+hotkeyName(hk.def)+"）", false).
			Disabled(keys == hk.def).Clicked() {
			a.setHotkey(hk.id, hk.def)
		}
		if panelButton(c.Key("hotkey-clear-"+hk.id), iconClear, "不使用快捷键", false).Disabled(keys == "").Clicked() {
			a.setHotkey(hk.id, "")
		}
	})
}

// keyField shows an action's keys; clicked, it takes the next keys pressed
// as its own.
func (a *App) keyField(c *ui.Context, hk hotkeyAction) {
	t := c.Theme()
	recording := a.recording == hk.id
	f := ui.Row(c.Key("hotkey-field-"+hk.id)).Height(30).MinWidth(120).Padding(0, 12).Radius(pillRadius).Shrink(0).
		Center().Cursor(ui.CursorPointer).Focusable().FocusRing(!recording).
		Label(hk.name + " 的快捷键").Tooltip("点击后按下新的组合键").Transition(hoverFade)
	bg, border := t.Surface, t.Surface
	switch {
	case recording:
		bg, border = t.Background, t.Text
	case f.Hovered():
		bg, border = t.SurfaceHover, t.SurfaceHover
	}
	f.Background(bg).Border(1, border)
	if recording && a.recordFocus {
		a.recordFocus = false
		f.Focus()
	}
	if recording && f.FocusLeft() {
		a.stopRecording()
	}
	f.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown:
			if a.recording != hk.id {
				a.startRecording(hk.id)
			}
			return true
		case ev.Kind == ui.InputKeyDown && a.recording != hk.id:
			if ev.Mods != 0 || ev.Key != ui.KeyEnter && ev.Key != ui.KeySpace {
				return false
			}
			a.startRecording(hk.id)
			return true
		case ev.Kind == ui.InputKeyDown:
			if ev.Key == ui.KeyEscape && ev.Mods == 0 {
				a.stopRecording()
				return true
			}
			keys, why := accelerator(ev.Key, ev.Mods)
			switch {
			case keys != "":
				a.setHotkey(hk.id, keys)
			case why != "":
				a.recordNote = hk.id + "\x00" + why
			}
			return true
		}
		return false
	})
	f.Children(func() {
		switch {
		case recording:
			ui.Text(c, "按下组合键…").FontSize(12).TextColor(t.TextMuted).SingleLine()
		case a.hotkeys[hk.id] == "":
			ui.Text(c, "未设置").FontSize(12).TextColor(inksOf(c).faint).SingleLine()
		default:
			ui.Text(c, hotkeyName(a.hotkeys[hk.id])).FontSize(13).FontWeight(700).FontFeatures("tnum").SingleLine()
		}
	})
}
