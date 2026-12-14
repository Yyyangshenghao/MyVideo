package webpage

import "testing"

// A page idle is let go unless in use, shown, or kept by SetKeep's func,
// as Douyin's is while its comments show (MyDouyin #645).
func TestKept(t *testing.T) {
	p := &Page{}
	if p.kept() {
		t.Fatal("an idle page kept")
	}
	keep := true
	p.SetKeep(func() bool { return keep })
	if !p.kept() {
		t.Fatal("not kept while SetKeep's func says so")
	}
	keep = false
	if p.kept() {
		t.Fatal("kept once SetKeep's func lets it go")
	}
}

// The page is made with the site's preload script, which runs in each
// document before the site's own (Douyin's notes the pointer's moves).
func TestPageOptionsPreload(t *testing.T) {
	o := Options{UserAgentSuffix: "Safari", PreloadScript: "window.x = 1"}
	if po := o.pageOptions(); po.PreloadScript != "window.x = 1" || po.UserAgentSuffix != "Safari" {
		t.Fatalf("page made with %+v", po)
	}
}
