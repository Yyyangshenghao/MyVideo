// Package sites lists the platforms MyVideo has.
package sites

import (
	"myvideo/internal/site"
	"myvideo/internal/site/bilibili"
	"myvideo/internal/site/douyin"
	"myvideo/internal/site/huya"
)

// All is every site, in the order the app shows them.
var All = []site.Site{
	huya.New(),
	bilibili.New(),
	douyin.New(),
}

// ByID is the site with id, or nil.
func ByID(id string) site.Site {
	for _, s := range All {
		if s.ID() == id {
			return s
		}
	}
	return nil
}
