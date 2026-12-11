package douyin

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"myvideo/internal/site"
)

func qualityNames(qs []site.Quality) (names []string, urls [][]string) {
	for _, q := range qs {
		names = append(names, q.Name)
		urls = append(urls, q.Data.([]string))
	}
	return
}

func TestQualitiesStreamData(t *testing.T) {
	var su streamURL
	in := `{"live_core_sdk_data":{"pull_data":{
		"stream_data":"{\"data\":{\"origin\":{\"main\":{\"flv\":\"http://a/or.flv\",\"hls\":\"http://a/or.m3u8\"}},\"hd\":{\"main\":{\"flv\":\"http://a/hd.flv\",\"hls\":\"\"}},\"ld\":{\"main\":{\"flv\":\"\",\"hls\":\"\"}}}}",
		"options":{"qualities":[
			{"name":"高清","sdk_key":"hd","level":2},
			{"name":"原画","sdk_key":"origin","level":4},
			{"name":"标清","sdk_key":"ld","level":1},
			{"name":"蓝光","sdk_key":"missing","level":3}]}}}}`
	if err := json.Unmarshal([]byte(in), &su); err != nil {
		t.Fatal(err)
	}
	qs, err := new(Site).Qualities(context.Background(), &site.Detail{Live: true, Data: &su})
	if err != nil {
		t.Fatal(err)
	}
	names, urls := qualityNames(qs)
	if !reflect.DeepEqual(names, []string{"原画", "高清"}) {
		t.Errorf("names %v: best first, those without a line left out", names)
	}
	if !reflect.DeepEqual(urls[0], []string{"http://a/or.flv", "http://a/or.m3u8"}) || !reflect.DeepEqual(urls[1], []string{"http://a/hd.flv"}) {
		t.Errorf("urls %v", urls)
	}

	s, err := new(Site).Stream(context.Background(), nil, qs[0])
	if err != nil || s.URLs[0] != "https://a/or.flv" || s.Headers["Referer"] != referer {
		t.Errorf("stream %+v %v", s, err)
	}
}

// TestQualitiesMaps is the older answer: lines keyed FULL_HD1, HD1, SD1,
// SD2, a quality's level counting from the last.
func TestQualitiesMaps(t *testing.T) {
	su := &streamURL{
		FlvPullURL:    map[string]string{"FULL_HD1": "f-fhd", "HD1": "f-hd", "SD1": "f-sd1", "SD2": "f-sd2"},
		HlsPullURLMap: map[string]string{"FULL_HD1": "h-fhd", "HD1": "h-hd"},
	}
	su.LiveCoreSDKData.PullData.Options.Qualities = []struct {
		Name   string `json:"name"`
		SDKKey string `json:"sdk_key"`
		Level  int    `json:"level"`
	}{{Name: "标清", Level: 1}, {Name: "超清", Level: 4}, {Name: "无", Level: 9}}
	qs, err := new(Site).Qualities(context.Background(), &site.Detail{Live: true, Data: su})
	if err != nil {
		t.Fatal(err)
	}
	names, urls := qualityNames(qs)
	if !reflect.DeepEqual(names, []string{"超清", "标清"}) {
		t.Fatalf("names %v", names)
	}
	// sorted keys: FULL_HD1 HD1 SD1 SD2; level 4 is index 0, level 1 the last.
	if !reflect.DeepEqual(urls[0], []string{"f-fhd"}) || !reflect.DeepEqual(urls[1], []string{"f-sd2", "h-hd"}) {
		t.Errorf("urls %v", urls)
	}
}

func TestQualitiesOffline(t *testing.T) {
	for _, d := range []*site.Detail{{Live: false, Data: &streamURL{}}, {Live: true}, {Live: true, Data: &streamURL{}}} {
		if _, err := new(Site).Qualities(context.Background(), d); !errors.Is(err, site.ErrOffline) {
			t.Errorf("%+v: %v", d, err)
		}
	}
	if _, err := new(Site).Stream(context.Background(), nil, site.Quality{}); !errors.Is(err, site.ErrOffline) {
		t.Errorf("stream without lines: %v", err)
	}
}

// TestCategoryData reads the categories the way the home page embeds them:
// as JSON in a JS string of Next.js's flight data.
func TestCategoryData(t *testing.T) {
	page := `self.__next_f.push([1,"a:[\"$\",\"div\",null,{\"pathname\":\"/\",\"categoryData\":[{\"partition\":{\"id_str\":\"1\",\"type\":1,\"title\":\"游戏\"},\"sub_partition\":[]}]}]\n"])`
	m := categoryRe.FindString(page)
	if m == "" {
		t.Fatal("no categoryData found")
	}
	var r struct {
		CategoryData []struct {
			Partition struct {
				IDStr string `json:"id_str"`
				Title string `json:"title"`
			} `json:"partition"`
		} `json:"categoryData"`
	}
	if err := json.Unmarshal(unescapeRSC([]byte(m)), &r); err != nil {
		t.Fatalf("%s: %v", unescapeRSC([]byte(m)), err)
	}
	if len(r.CategoryData) != 1 || r.CategoryData[0].Partition.Title != "游戏" {
		t.Errorf("%+v", r)
	}
}

func TestNonEmpty(t *testing.T) {
	if got := nonEmpty("", "a", "", "b"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("nonEmpty %v", got)
	}
	if firstNonEmpty("", "", "c", "d") != "c" || firstNonEmpty() != "" {
		t.Error("firstNonEmpty")
	}
}
