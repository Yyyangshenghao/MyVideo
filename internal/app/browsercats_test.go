package app

import (
	"errors"
	"testing"

	"myvideo/internal/site"
)

// A site whose areas come back none, with no error, must not be read again
// at once: areas asks for them whenever st.cats is nil with no error, so
// that answer used to send a request every frame (Douyin's page changed).
func TestCatsReadEmptyIsNotAskedAgain(t *testing.T) {
	for _, cats := range [][]site.Category{nil, {}} {
		st := &siteState{catsBusy: true}
		st.catsRead(cats, nil)
		if st.catsBusy {
			t.Fatal("still busy")
		}
		if st.cats == nil && st.catsErr == nil {
			t.Fatalf("%#v read as nothing and no error: areas would ask again every frame", cats)
		}
		if humanErr(st.catsErr) == "" {
			t.Fatal("no message for no areas")
		}
	}

	st := &siteState{catsBusy: true}
	st.catsRead([]site.Category{{ID: "1", Name: "网游"}}, nil)
	if len(st.cats) != 1 || st.catsErr != nil {
		t.Fatalf("cats %v err %v", st.cats, st.catsErr)
	}
	boom := errors.New("boom")
	st.catsRead(nil, boom)
	if st.catsErr != boom {
		t.Fatalf("err %v", st.catsErr)
	}
}
