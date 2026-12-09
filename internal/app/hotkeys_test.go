package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAccelerator(t *testing.T) {
	for _, tc := range []struct {
		key  ui.Key
		mods ui.Modifiers
		want string
		why  bool
	}{
		{ui.KeyM, ui.Alt | ui.Shift, "Alt+Shift+M", false},
		{ui.KeySpace, ui.Ctrl | ui.Super, "Ctrl+Super+Space", false},
		{ui.KeyF5, 0, "F5", false},
		{ui.KeyF12, ui.Shift, "Shift+F12", false},
		{ui.Key3, ui.Alt, "Alt+3", false},
		{ui.KeyM, ui.Shift, "", true},
		{ui.KeyUnknown, ui.Alt, "", false},
	} {
		got, why := accelerator(tc.key, tc.mods)
		if got != tc.want || (why != "") != tc.why {
			t.Errorf("accelerator(%v, %v) = %q, %q; want %q, why %v", tc.key, tc.mods, got, why, tc.want, tc.why)
		}
	}
}

func TestDefaultHotkeys(t *testing.T) {
	keys := defaultHotkeys(map[string]string{"muteAll": "", "pauseAll": "Ctrl+Alt+P"})
	if keys["toggleMain"] != "Alt+Shift+M" || keys["pauseAll"] != "Ctrl+Alt+P" || keys["muteAll"] != "" {
		t.Errorf("defaultHotkeys = %v", keys)
	}
}

func TestHotkeyName(t *testing.T) {
	if ui.Cmd != ui.Super {
		t.Skip("macOS symbols")
	}
	if got := hotkeyName("Alt+Shift+Space"); got != "⌥⇧空格" {
		t.Errorf("hotkeyName = %q", got)
	}
}
