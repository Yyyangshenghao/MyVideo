package huya

import (
	"context"
	"fmt"
	"strconv"

	"myvideo/internal/site"
)

// History lists the rooms the account watched lately, the latest first,
// as the web's 历史 under its header does (wupui.getUserViewLiveHistoryDetail).
// Huya pages it by a context string; page 1 starts over, and each page
// after goes on from the one before it.
func (s *Site) History(ctx context.Context, page int) (site.RoomPage, error) {
	ss := s.session()
	uid := ss.uid()
	if uid == 0 {
		return site.RoomPage{}, ErrLoginRequired
	}
	s.mu.Lock()
	if page <= 1 {
		s.histNext = map[int]string{}
	}
	from, ok := s.histNext[page]
	s.mu.Unlock()
	if page > 1 && !ok {
		return site.RoomPage{}, nil // a page asked out of order: the list ended
	}
	req := tupRequest("wupui", "getUserViewLiveHistoryDetail", func(w *tarsWriter) {
		w.structure(0, func(w *tarsWriter) { // tId: UserId, as the web's TafO fills it
			w.int(uid, 0)
			w.string(ss.Cookies["guid"], 1)
			w.string("", 2)
			w.string("webh5&1.0.0&huya", 3)
			w.string(ss.cookieHeader(), 4)
			w.int(0, 5)
			w.string("", 6)
			w.string("", 7)
		})
		w.int(uid, 1)     // lUid
		w.string(from, 2) // sContext
	})
	body, _, err := site.Post(ctx, "https://wup.huya.com", "application/x-wup", req,
		map[string]string{"Origin": "https://www.huya.com", "Referer": "https://www.huya.com/", "Cookie": ss.cookieHeader()})
	if err != nil {
		return site.RoomPage{}, err
	}
	out, next, err := parseHistory(body)
	if err != nil {
		return site.RoomPage{}, err
	}
	if out.HasMore {
		s.mu.Lock()
		if s.histNext == nil {
			s.histNext = map[int]string{}
		}
		s.histNext[page+1] = next
		s.mu.Unlock()
	}
	return out, nil
}

func parseHistory(body []byte) (site.RoomPage, string, error) {
	code, rsp, err := tupResponse(body)
	if err != nil {
		return site.RoomPage{}, "", fmt.Errorf("huya: 观看历史: %w", err)
	}
	if code != 0 {
		if msg := rsp.str(0); msg != "" {
			return site.RoomPage{}, "", fmt.Errorf("huya: 观看历史: %d %s", code, msg)
		}
		return site.RoomPage{}, "", fmt.Errorf("huya: 观看历史: code %d", code)
	}
	list, _ := rsp[1].([]tarsValue)
	var out site.RoomPage
	for _, x := range list {
		d, ok := x.(tarsStruct)
		if !ok {
			continue
		}
		who, live := d.sub(1), d.sub(2)
		room := live.int(1)
		if room == 0 {
			continue
		}
		nick, avatar := who.str(1), site.HTTPS(who.str(2))
		r := site.Room{ID: strconv.FormatInt(room, 10), Title: firstNonEmpty(live.str(2), nick), Cover: cover(avatar),
			User: nick, Avatar: avatar, Offline: live.int(0) == 0}
		out.Rooms = append(out.Rooms, r)
	}
	next := rsp.str(3)
	out.HasMore = rsp.int(2) != 0 && next != "" && len(out.Rooms) > 0
	return out, next, nil
}
