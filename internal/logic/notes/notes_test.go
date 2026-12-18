package notes

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

func TestSetLoad(t *testing.T) {
	path := t.TempDir() + "/sub/notes.json"
	if all, err := Load(path); err != nil || len(all) != 0 {
		t.Fatalf("no file: got %v, %v", all, err)
	}
	for _, s := range [][2]string{{"a", " פריצה "}, {"b", "x"}, {"a", "פריצה של שיא"}, {"b", "  "}} {
		if err := Set(path, s[0], s[1]); err != nil {
			t.Fatal(err)
		}
	}
	if all, err := Load(path); err != nil || len(all) != 1 || all["a"] != "פריצה של שיא" {
		t.Fatalf("got %v, %v; want only the changed note of a", all, err)
	}
}

func TestSetTogether(t *testing.T) {
	path := t.TempDir() + "/notes.json"
	var wg sync.WaitGroup
	for i := range 50 { // a bulk order saves many notes at once
		wg.Go(func() {
			if err := Set(path, fmt.Sprint(i), "n"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if all, err := Load(path); err != nil || len(all) != 50 {
		t.Fatalf("got %d notes, %v; want 50", len(all), err)
	}
}

func TestBrokenFile(t *testing.T) {
	path := t.TempDir() + "/notes.json"
	if err := os.WriteFile(path, []byte(`{"a": "x`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Set(path, "b", "y"); err == nil {
		t.Fatal("want an error")
	}
	if data, _ := os.ReadFile(path); string(data) != `{"a": "x` {
		t.Fatalf("the broken file was changed: %s", data)
	}
}
