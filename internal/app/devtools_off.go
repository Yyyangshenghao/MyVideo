//go:build mygo_noinspector

package app

import "github.com/egoist/mygo/ui"

// Release builds (mygo build adds the mygo_noinspector tag) leave the
// development monitor out: these hooks stand in for devtools_on.go's, and
// do nothing.

func (a *App) startDev()             {}
func devAdd(string, int)             {}
func devFrame(string)                {}
func (a *App) devKeys(c *ui.Context) {}
