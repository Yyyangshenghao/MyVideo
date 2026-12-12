// MyVideo watches live rooms of Huya, Bilibili and Douyin: one window to
// choose rooms, and a window of its own for each room playing.
package main

import (
	"log"
	"runtime/debug"

	"myvideo/internal/app"
)

func main() {
	// The heap is mostly pictures and video frames, made again and again:
	// at Go's default of 100 it grew to twice what was live before a
	// collection. 25, as MyDouyin, costs a little more collecting.
	debug.SetGCPercent(25)
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
