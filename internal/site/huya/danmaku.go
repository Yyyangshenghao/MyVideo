package huya

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/coder/websocket"

	"myvideo/internal/site"
)

// Huya's chat is a WebSocket of TARS WebSocketCommands, which anyone may
// read without signing in; this follows Simple Live's huya_danmaku.

const (
	danmakuWS = "wss://cdnws.api.huya.com"

	wsCmdMsgPush       = 7  // EWSCmdS2C_MsgPushReq
	wsCmdRegisterGroup = 16 // EWSCmdC2S_RegisterGroupReq

	uriMessageNotice = 1400 // a chat message

	danmakuHeartbeat = 60 * time.Second
)

// heartbeat is the WebSocketCommand Huya's own page sends to stay connected.
var heartbeat, _ = base64.StdEncoding.DecodeString("ABQdAAwsNgBM")

// wsCommand wraps data as a WebSocketCommand of type typ.
func wsCommand(typ int64, data []byte) []byte {
	var w tarsWriter
	w.int(typ, 0)
	w.bytes(data, 1)
	return w.Bytes()
}

// registerGroupReq joins the presenter's chat groups, as Huya's page does.
func registerGroupReq(presenterUID int64) []byte {
	uid := strconv.FormatInt(presenterUID, 10)
	var w tarsWriter
	w.stringList([]string{"live:" + uid, "chat:" + uid}, 0)
	w.string("", 1) // sToken
	return wsCommand(wsCmdRegisterGroup, w.Bytes())
}

// parseDanmaku reads one WebSocketCommand frame for a chat message.
func parseDanmaku(frame []byte) (site.Danmaku, bool) {
	cmd, err := decodeTars(frame)
	if err != nil || cmd.int(0) != wsCmdMsgPush {
		return site.Danmaku{}, false
	}
	push, err := decodeTars(cmd.bytes(1)) // WSPushMessage
	if err != nil || push.int(1) != uriMessageNotice {
		return site.Danmaku{}, false
	}
	msg, err := decodeTars(push.bytes(2)) // MessageNotice
	if err != nil {
		return site.Danmaku{}, false
	}
	text := msg.str(3)
	if text == "" {
		return site.Danmaku{}, false
	}
	color := uint32(0xFFFFFF)
	if c := msg.sub(6).int(0); c > 0 { // tBulletFormat.iFontColor, -1 for none
		color = uint32(c) & 0xFFFFFF
	}
	return site.Danmaku{User: msg.sub(0).str(2), Text: text, Color: color, Badges: badges(msg), Emotes: emotes(text)}, true
}

// Decorations of a MessageNotice (vDecorationPrefix), by their iAppId.
const (
	decoBadge     = 10400 // BadgeInfo: the fan medal, sBadgeName and iBadgeLevel
	decoUserLevel = 11200 // the sender's user level, at 1
)

// nobles are Huya's noble ranks, by SenderInfo.iNobleLevel.
var nobles = []string{1: "剑士", 2: "骑士", 3: "领主", 4: "公爵", 5: "君王", 6: "帝皇", 7: "超神"}

// badges reads what Huya's chat shows beside the sender: their level, the
// fan medal they wear and their noble rank, in the order it shows them.
func badges(msg tarsStruct) []site.Badge {
	var level, fans *site.Badge
	decos, _ := msg[8].([]tarsValue)
	for _, v := range decos {
		d, _ := v.(tarsStruct)
		data, err := decodeTars(d.bytes(2))
		if err != nil {
			continue
		}
		switch d.int(0) {
		case decoUserLevel:
			if n := data.int(1); n > 0 {
				level = &site.Badge{Kind: site.BadgeLevel, Level: int(n)}
			}
		case decoBadge:
			if name, n := data.str(3), data.int(4); name != "" && n > 0 {
				fans = &site.Badge{Kind: site.BadgeFans, Name: name, Level: int(n)}
			}
		}
	}
	var out []site.Badge
	for _, b := range []*site.Badge{level, fans} {
		if b != nil {
			out = append(out, *b)
		}
	}
	if n := msg.sub(0).int(5); n > 0 && int(n) < len(nobles) {
		out = append(out, site.Badge{Kind: site.BadgeNoble, Name: nobles[n], Level: int(n)})
	}
	return out
}

func (s *Site) ReadDanmaku(ctx context.Context, d *site.Detail, on func(site.Danmaku)) error {
	data, _ := d.Data.(*roomData)
	if data == nil || data.PresenterUID == 0 {
		return errors.New("huya: the room has no chat")
	}
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dctx, danmakuWS, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": {sdkUA}, "Origin": {"https://www.huya.com"}},
	})
	cancel()
	if err != nil {
		return fmt.Errorf("huya: chat: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	if err := conn.Write(ctx, websocket.MessageBinary, registerGroupReq(data.PresenterUID)); err != nil {
		return fmt.Errorf("huya: chat: %w", err)
	}
	hbCtx, stopHB := context.WithCancel(ctx) // the heartbeat goes with the connection
	defer stopHB()
	go func() {
		t := time.NewTicker(danmakuHeartbeat)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				if conn.Write(hbCtx, websocket.MessageBinary, heartbeat) != nil {
					return
				}
			}
		}
	}()
	for {
		_, frame, err := conn.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("huya: chat: %w", err)
		}
		if dm, ok := parseDanmaku(frame); ok {
			on(dm)
		}
	}
}

const (
	wsCmdWupReq          = 3  // EWSCmd_WupReq
	wsCmdWupRsp          = 4  // EWSCmd_WupRsp
	wsCmdVerifyCookie    = 10 // EWSCmdC2S_VerifyCookieReq
	wsCmdVerifyCookieRsp = 11 // EWSCmdS2C_VerifyCookieRsp

	// webUA and webAppSrc are what Huya's web player says it is.
	webUA     = "webh5&2606081714&websocket"
	webAppSrc = "HUYA&ZH&2052"
)

// verifyCookieReq signs the connection in as the session's account.
func verifyCookieReq(uid int64, cookie, guid string) []byte {
	var w tarsWriter
	w.int(uid, 0)
	w.string(webUA, 1)
	w.string(cookie, 2)
	w.string(guid, 3)
	w.int(1, 4) // bAutoRegisterUid
	w.string(webAppSrc, 5)
	return wsCommand(wsCmdVerifyCookie, w.Bytes())
}

// sendMessageReq is liveui.sendMessage's SendMessageReq, in a WupReq.
func sendMessageReq(uid int64, cookie, guid string, d *roomData, text string) []byte {
	tup := tupRequest("liveui", "sendMessage", func(w *tarsWriter) {
		w.structure(0, func(w *tarsWriter) { // tUserId
			w.int(uid, 0)
			w.string(guid, 1)
			w.string("", 2) // sToken: the cookie stands for it
			w.string(webUA, 3)
			w.string(cookie, 4)
			w.int(0, 5) // iTokenType
		})
		w.int(d.Tid, 1)
		w.int(d.Sid, 2)
		w.string(text, 3)
		w.int(0, 4)                          // iShowMode
		w.structure(5, func(w *tarsWriter) { // tFormat, as ContentFormat's defaults
			w.int(-1, 0)
			w.int(4, 1)
		})
		w.structure(6, func(w *tarsWriter) { // tBulletFormat, as BulletFormat's defaults
			w.int(-1, 0)
			w.int(4, 1)
			w.int(0, 2)
			w.int(1, 3) // iTransitionType
		})
		w.stringList(nil, 7) // vAtSomeone
		w.int(d.PresenterUID, 8)
		w.stringList(nil, 9)                  // vTagInfo
		w.structure(10, func(*tarsWriter) {}) // tSenceFormat
	})
	return wsCommand(wsCmdWupReq, tup)
}

// SendDanmaku sends text to d's chat as the signed-in account.
func (s *Site) SendDanmaku(ctx context.Context, d *site.Detail, text string) error {
	ss := s.session()
	uid := ss.uid()
	if uid == 0 {
		return ErrLoginRequired
	}
	data, _ := d.Data.(*roomData)
	if data == nil || data.Tid == 0 {
		return errors.New("huya: the room has no chat")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cookie, guid := ss.cookieHeader(), ss.Cookies["guid"]
	conn, _, err := websocket.Dial(ctx, danmakuWS, &websocket.DialOptions{
		HTTPHeader: http.Header{"User-Agent": {site.UserAgent}, "Origin": {"https://www.huya.com"}},
	})
	if err != nil {
		return fmt.Errorf("huya: send: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)
	// Signed in first, the message goes as the account; the web player
	// does not wait for the answer either.
	for _, req := range [][]byte{verifyCookieReq(uid, cookie, guid), sendMessageReq(uid, cookie, guid, data, text)} {
		if err := conn.Write(ctx, websocket.MessageBinary, req); err != nil {
			return fmt.Errorf("huya: send: %w", err)
		}
	}
	for {
		_, frame, err := conn.Read(ctx)
		if err != nil {
			return fmt.Errorf("huya: send: %w", err)
		}
		cmd, err := decodeTars(frame)
		if err != nil {
			continue
		}
		switch cmd.int(0) {
		case wsCmdVerifyCookieRsp:
			rsp, _ := decodeTars(cmd.bytes(1))
			if v := rsp.int(0); v != 0 && v != 1 { // iValidate
				return fmt.Errorf("虎牙登录已失效，请重新登录（%d）", v)
			}
		case wsCmdWupRsp:
			return sendMessageResult(cmd.bytes(1))
		}
	}
}

// sendMessageResult reads liveui.sendMessage's SendMessageRsp.
func sendMessageResult(b []byte) error {
	code, rsp, err := tupResponse(b)
	if err != nil {
		return fmt.Errorf("huya: send: %w", err)
	}
	if code != 0 {
		return fmt.Errorf("huya: send: code %d", code)
	}
	switch status := rsp.int(0); status {
	case 0:
		return nil
	case 905:
		return errors.New("虎牙要求先绑定手机号才能发弹幕")
	default:
		if toast := rsp.str(2); toast != "" {
			return errors.New(toast)
		}
		return fmt.Errorf("弹幕没有发出去（%d）", status)
	}
}
