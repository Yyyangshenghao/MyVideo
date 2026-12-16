package huya

import (
	"slices"
	"testing"

	"myvideo/internal/site"
)

// pushFrame builds a WebSocketCommand pushing a MessageNotice, as Huya does.
func pushFrame(uri int64, nick, text string, color int64) []byte {
	var msg tarsWriter
	msg.structure(0, func(w *tarsWriter) { // tUserInfo
		w.int(1, 0)
		w.string(nick, 2)
	})
	msg.string(text, 3)
	msg.structure(6, func(w *tarsWriter) { w.int(color, 0) }) // tBulletFormat
	var push tarsWriter
	push.int(0, 0)
	push.int(uri, 1)
	push.bytes(msg.Bytes(), 2)
	return wsCommand(wsCmdMsgPush, push.Bytes())
}

func TestParseDanmaku(t *testing.T) {
	dm, ok := parseDanmaku(pushFrame(uriMessageNotice, "观众", "主播好", 0x22cece))
	if !ok || dm.User != "观众" || dm.Text != "主播好" || dm.Color != 0x22cece {
		t.Fatalf("got %+v %v", dm, ok)
	}
	if dm, _ := parseDanmaku(pushFrame(uriMessageNotice, "a", "b", -1)); dm.Color != 0xFFFFFF {
		t.Fatalf("no colour: got #%06x, want white", dm.Color)
	}
	if _, ok := parseDanmaku(pushFrame(6110, "a", "b", 0)); ok {
		t.Fatal("another uri read as danmaku")
	}
	if _, ok := parseDanmaku(heartbeat); ok {
		t.Fatal("heartbeat read as danmaku")
	}
}

func TestSendMessageReq(t *testing.T) {
	d := &roomData{PresenterUID: 7, Tid: 8, Sid: 9}
	cmd, err := decodeTars(sendMessageReq(42, "yyuid=42; udb_biztoken=x", "g", d, "你好"))
	if err != nil || cmd.int(0) != wsCmdWupReq {
		t.Fatalf("command %v %v", cmd, err)
	}
	// The WupReq is a TUP request for liveui.sendMessage; tupResponse reads
	// its "tReq" the same way it reads a "tRsp".
	pkt, err := decodeTars(cmd.bytes(1)[4:])
	if err != nil || pkt.str(5) != "liveui" || pkt.str(6) != "sendMessage" {
		t.Fatalf("packet %v %v", pkt, err)
	}
	req := tupArg(t, pkt.bytes(7), "tReq")
	user := req.sub(0)
	if user.int(0) != 42 || user.str(1) != "g" || user.str(4) != "yyuid=42; udb_biztoken=x" || user.str(3) != webUA {
		t.Fatalf("tUserId %v", user)
	}
	if req.int(1) != 8 || req.int(2) != 9 || req.str(3) != "你好" || req.int(8) != 7 {
		t.Fatalf("req %v", req)
	}
}

func TestSendMessageResult(t *testing.T) {
	rsp := func(status int64, toast string) []byte {
		var w tarsWriter
		w.int(status, 0)
		w.string(toast, 2)
		return tupFrame("tRsp", w.Bytes())
	}
	if err := sendMessageResult(rsp(0, "")); err != nil {
		t.Fatalf("sent: %v", err)
	}
	if err := sendMessageResult(rsp(3, "发言太快了")); err == nil || err.Error() != "发言太快了" {
		t.Fatalf("toast: %v", err)
	}
}

// tupArg reads key's struct out of a TUP3 buffer map.
func tupArg(t *testing.T, buf []byte, key string) tarsStruct {
	t.Helper()
	r := &tarsReader{b: buf}
	typ, _, err := r.head()
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.value(typ)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range m.([]tarsPair) {
		if p.Key == key {
			inner := &tarsReader{b: p.Value.([]byte)}
			typ, _, _ := inner.head()
			v, err := inner.value(typ)
			if err != nil {
				t.Fatal(err)
			}
			return v.(tarsStruct)
		}
	}
	t.Fatalf("no %s", key)
	return nil
}

// tupFrame is a TUP3 response carrying fields as the struct under key.
func tupFrame(key string, fields []byte) []byte {
	var arg tarsWriter
	arg.structure(0, func(w *tarsWriter) { w.Write(fields) })
	var buf tarsWriter
	buf.bytesMap(map[string][]byte{key: arg.Bytes()}, 0)
	var p tarsWriter
	p.int(3, 1)
	p.bytes(buf.Bytes(), 7)
	return append([]byte{0, 0, 0, 0}, p.Bytes()...)
}

// A message's decorations and sender say who sent it, as captured from a
// room's chat (2026-12): the user level (11200), the fan medal (10400)
// and the noble rank; others are passed over.
func TestParseDanmakuBadges(t *testing.T) {
	deco := func(w *tarsWriter, app int64, data func(*tarsWriter)) {
		var d tarsWriter
		data(&d)
		w.structure(0, func(w *tarsWriter) {
			w.int(app, 0)
			w.bytes(d.Bytes(), 2)
		})
	}
	var msg tarsWriter
	msg.structure(0, func(w *tarsWriter) {
		w.int(1, 0)
		w.string("观众", 2)
		w.int(3, 5) // iNobleLevel: 领主
	})
	msg.string("主播好", 3)
	msg.head(tList, 8)
	msg.int(3, 0)
	deco(&msg, 10400, func(w *tarsWriter) { w.int(294636272, 1); w.string("楚河", 3); w.int(26, 4) })
	deco(&msg, 5000, func(w *tarsWriter) { w.int(207, 0) })
	deco(&msg, 11200, func(w *tarsWriter) { w.int(1, 0); w.int(13, 1) })
	var push tarsWriter
	push.int(0, 0)
	push.int(uriMessageNotice, 1)
	push.bytes(msg.Bytes(), 2)
	dm, ok := parseDanmaku(wsCommand(wsCmdMsgPush, push.Bytes()))
	want := []site.Badge{{Kind: site.BadgeLevel, Level: 13}, {Kind: site.BadgeFans, Name: "楚河", Level: 26}, {Kind: site.BadgeNoble, Name: "领主", Level: 3}}
	if !ok || !slices.Equal(dm.Badges, want) {
		t.Fatalf("got %+v", dm.Badges)
	}
	if dm, _ := parseDanmaku(pushFrame(uriMessageNotice, "a", "b", 0)); dm.Badges != nil {
		t.Fatalf("none worn: %+v", dm.Badges)
	}
}
