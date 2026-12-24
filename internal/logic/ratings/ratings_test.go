package ratings

import (
	"path/filepath"
	"testing"
)

func TestSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	day := Rating{Candle: "2026-12-23", Symbol: "AKAM", Signal: "buy", Rating: Good, Reason: " near the cloud "}
	h4 := day
	h4.H4, h4.Rating = true, Bad
	for _, r := range []Rating{day, h4} {
		if err := Set(path, r); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Of(path, "2026-12-23", false)
	if err != nil || len(got) != 1 || got["AKAM"].Rating != Good || got["AKAM"].Reason != "near the cloud" {
		t.Fatalf("daily: %+v %v", got, err)
	}
	if got, _ := Of(path, "2026-12-23", true); got["AKAM"].Rating != Bad {
		t.Fatalf("h4: %+v", got)
	}
	day.Rating = ""
	if err := Set(path, day); err != nil {
		t.Fatal(err)
	}
	if got, _ := Of(path, "2026-12-23", false); len(got) != 0 {
		t.Fatalf("delete: %+v", got)
	}
	if Set(path, Rating{Candle: "x", Symbol: "A", Rating: "great"}) == nil {
		t.Fatal("unknown rating saved")
	}
}
