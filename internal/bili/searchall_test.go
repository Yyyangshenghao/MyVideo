package bili

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// 综合's cards come in its order: here an uploader on air with their
// videos, a season, a room on air; one off air and an unknown kind are
// left out.
func TestSearchAll(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/x/frontend/finger/spi":
			_, _ = w.Write([]byte(`{"code":0,"data":{"b_3":"B3","b_4":"B4"}}`))
		case "/x/web-interface/nav":
			_, _ = w.Write([]byte(`{"code":-101,"data":{"wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png","sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746eab6f01bf08b70ac45.png"}}}`))
		case "/x/web-interface/wbi/search/all/v2":
			_, _ = w.Write([]byte(`{"code":0,"data":{"result":[
				{"result_type":"activity","data":[{"title":"活动"}]},
				{"result_type":"bili_user","data":[{"mid":50329118,"uname":"<em class=\"keyword\">赛事</em>","upic":"//i1.hdslb.com/f.jpg","fans":18117156,"videos":7812,"is_live":1,"room_id":7734200,"official_verify":{"desc":"官方账号"},
					"res":[{"aid":1,"bvid":"BV1a","title":"第一","pic":"//i0.hdslb.com/1.jpg","play":"433231","dm":3174,"duration":"113:3","pubdate":1797325500}]}]},
				{"result_type":"media_ft","data":[{"season_id":340567,"title":"<em class=\"keyword\">洛基</em> 第一季","cover":"https://i0.hdslb.com/c.png","index_show":"全6集","season_type_name":"电视剧","styles":"科幻/奇幻","pubtime":1623196800,"desc":"简介","media_score":{"score":9.9,"user_count":2660},"badges":[{"text":"大会员"}]}]},
				{"result_type":"live_room","data":[{"roomid":7,"title":"在播","uname":"主播","live_status":1,"online":99},{"roomid":8,"title":"未播","live_status":0}]},
				{"result_type":"video","data":[{"bvid":"BV9"}]}
			]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := New(Config{HTTPClient: srv.Client(), BaseURL: srv.URL})
	tops, err := c.SearchAll(context.Background(), "洛基")
	if err != nil || len(tops) != 3 {
		t.Fatalf("SearchAll = %+v, %v", tops, err)
	}
	u, s, r := tops[0].User, tops[1].Season, tops[2].Room
	if u == nil || u.Name != "赛事" || u.LiveRoom != 7734200 || u.Note != "官方账号" || len(u.Videos) != 1 || u.Videos[0].Stat.View != 433231 || u.Videos[0].Owner.MID != 50329118 {
		t.Errorf("user = %+v", u)
	}
	if s == nil || s.Title != "洛基 第一季" || s.Score != "9.9" || s.Raters != 2660 || s.Badge != "大会员" || s.Styles != "科幻/奇幻" || s.PubTime.IsZero() || s.SeasonType != "电视剧" {
		t.Errorf("season = %+v", s)
	}
	if r == nil || r.RoomID != 7 || r.Online != 99 {
		t.Errorf("room = %+v", r)
	}
}
