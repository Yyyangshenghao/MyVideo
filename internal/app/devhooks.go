package app

// The objects the development monitor counts, alive: devAdd(name, +1) as
// one is made, -1 as it goes. Once the last player window closes, those
// left over are leaks. The monitor is devtools_on.go; release builds have
// devtools_off.go, whose hooks do nothing.
const (
	devWindows = "播放窗口"
	devPlayers = "播放器"
	devLayers  = "原生图层"
	devChats   = "直播弹幕连接"
)
