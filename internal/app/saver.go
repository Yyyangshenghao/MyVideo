package app

import "time"

// 后台直播省流 (设置 › 播放): with two or more live rooms open, those not
// in front play at their least quality a while after they go behind, and
// at the one they played at again as they come to the front.

// saverAfter is how long a live room stays behind before it plays at its
// least quality, so that going through the windows does not reload them.
const saverAfter = 10 * time.Second

// economize readies each live room for where its window is: the one in
// front plays as chosen, the others, with two or more open, at their
// least quality before long. Off, every room plays as chosen.
func (a *App) economize() {
	var rooms []*playerWindow
	for _, pw := range a.players {
		if pw.win != nil && !pw.win.IsDestroyed() {
			rooms = append(rooms, pw)
		}
	}
	for _, pw := range rooms {
		if !a.saver || len(rooms) < 2 || a.lastPlayer == managed(pw) {
			pw.unsave()
			continue
		}
		pw.saveSoon()
	}
}

// saveSoon has pw play at its least quality after saverAfter, if it is
// still behind then.
func (pw *playerWindow) saveSoon() {
	if pw.saving || pw.saveTimer != nil {
		return
	}
	pw.saveTimer = time.AfterFunc(saverAfter, func() {
		if pw.win.IsDestroyed() {
			return
		}
		pw.win.Update(func() {
			pw.saveTimer = nil
			least, ok := pw.saveTo()
			if !ok {
				return
			}
			pw.chosenQuality, pw.quality, pw.saving = pw.quality, least, true
			pw.load(-1)
		})
	})
}

// saveTo is the quality pw is to save at now, its least; false for none:
// 后台直播省流 off, in front, not playing, a replay (直播回看, which is not
// taken back to the room to save), or at its least already.
func (pw *playerWindow) saveTo() (string, bool) {
	a := pw.app
	if !a.saver || a.lastPlayer == managed(pw) || pw.saving || pw.player == nil || pw.behind > 0 || len(pw.qualities) < 2 {
		return "", false
	}
	least := pw.qualities[len(pw.qualities)-1].Name
	return least, least != pw.quality
}

// unsave has pw play at the quality it played at before it saved, and
// lets go of a save waiting.
func (pw *playerWindow) unsave() {
	if pw.saveTimer != nil {
		pw.saveTimer.Stop()
		pw.saveTimer = nil
	}
	if !pw.saving {
		return
	}
	pw.saving = false
	if pw.chosenQuality != "" && pw.chosenQuality != pw.quality {
		pw.quality = pw.chosenQuality
		if !pw.paused && pw.behind == 0 { // a replay plays on; the room comes back at it
			pw.load(-1)
		}
	}
}
