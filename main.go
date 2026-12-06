// MyVideo watches live rooms of Huya, Bilibili and Douyin: one window to
// choose rooms, and a window of its own for each room playing.
package main

import (
	"log"

	"myvideo/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
