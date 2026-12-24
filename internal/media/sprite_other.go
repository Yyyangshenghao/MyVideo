//go:build windows || (linux && !android)

package media

import "image"

// Without a native layer (NewLayer) there is none for a sprite to fly over.

func (l *Layer) Scale() float64                                     { return 1 }
func (l *Layer) SetSprite(id int, img *image.RGBA, scale float64)   {}
func (l *Layer) MoveSprite(id int, x, y, speed float64, front bool) {}
func (l *Layer) DropSprite(id int)                                  {}
