package huya

import "testing"

func TestCenterProfile(t *testing.T) {
	page := `<img class="user_icon" src="https://huyaimg.msstatic.com/avatar/1/a_180_135.jpg?1" alt="头像">
<h2 class="uesr_n">小 &amp; 虎</h2>`
	name, avatar := centerProfile(page)
	if name != "小 & 虎" || avatar != "https://huyaimg.msstatic.com/avatar/1/a_180_135.jpg?1" {
		t.Errorf("centerProfile = %q, %q", name, avatar)
	}
}
