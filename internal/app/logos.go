package app

// The platforms' official logos, loaded as avatars are: Bilibili's and
// Douyin's app icons on the App Store, Huya's logo on its own site.
var appIcons = map[string]string{
	"bilibili": "https://is1-ssl.mzstatic.com/image/thumb/Purple211/v4/5f/ff/d4/5fffd4fb-857c-eb75-1dae-6c55da7d6ee1/AppIcon-0-0-1x_U007epad-0-1-0-sRGB-85-220.png/512x512bb.jpg",
	"douyin":   "https://is1-ssl.mzstatic.com/image/thumb/Purple211/v4/0a/ea/86/0aea866e-0fd8-1622-434f-26e364ee50f5/AppIcon-0-0-1x_U007emarketing-0-0-0-7-0-0-85-220.png/512x512bb.jpg",
}

// huyaLogo is Huya's tiger and wordmark, 720×216; its tiger spans x 13
// to 232 and y 3 to 210.
const (
	huyaLogo             = "https://a.msstatic.com/huya/hd/h5/static-source/main/logo2.png"
	huyaLogoW, huyaLogoH = 720, 216
)

var huyaTiger = struct{ x, w, cy float32 }{x: 13, w: 220, cy: 106.5}
