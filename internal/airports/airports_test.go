package airports

import (
	"slices"
	"testing"
)

func iad(t *testing.T) *Airport {
	t.Helper()
	all, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := all["IAD"]
	if a == nil {
		t.Fatal("IAD is not loaded")
	}
	return a
}

func TestGate(t *testing.T) {
	a := iad(t)
	tests := []struct {
		typed   string
		want    string
		suggest string
	}{
		{typed: "B41", want: "Gate B41"},
		{typed: "b 41", want: "Gate B41"},
		{typed: "D32", want: "Gate D32"},
		{typed: "Z99", suggest: "B69"},
		{typed: "B4l", suggest: "B41"},
		{typed: "A43", suggest: "A42"},
	}
	for _, tt := range tests {
		t.Run(tt.typed, func(t *testing.T) {
			g, sugg := a.Gate(tt.typed)
			if tt.want != "" {
				if g == nil || g.Name != tt.want {
					t.Fatalf("Gate(%q) = %v, want %s", tt.typed, g, tt.want)
				}
				return
			}
			if g != nil {
				t.Fatalf("Gate(%q) = %s, want unknown", tt.typed, g.Name)
			}
			if len(sugg) == 0 || len(sugg) > 3 || !slices.Contains(sugg, tt.suggest) {
				t.Fatalf("Gate(%q) suggests %v, want up to 3 including %s", tt.typed, sugg, tt.suggest)
			}
		})
	}
}

func TestPlaces(t *testing.T) {
	a := iad(t)
	kinds := map[string]int{}
	for _, p := range a.Places() {
		kinds[p.Kind]++
	}
	if kinds[KindCheckpoint] != 3 || kinds[KindStation] != 4 || kinds[KindGate] < 150 {
		t.Fatalf("places by kind = %v", kinds)
	}
	if a.Places()[0].Name != "Main Terminal security (East)" {
		t.Fatalf("first place = %s, want East security", a.Places()[0].Name)
	}
}

func TestParseRejectsBadData(t *testing.T) {
	tests := map[string]string{
		"unknown edge end": `{"code":"X","nodes":[{"id":"a"}],"edges":[{"from":"a","to":"b"}]}`,
		"train no time":    `{"code":"X","nodes":[{"id":"a"},{"id":"b"}],"edges":[{"from":"a","to":"b","train":true}]}`,
		"duplicate node":   `{"code":"X","nodes":[{"id":"a"},{"id":"a"}]}`,
		"unknown row end":  `{"code":"X","nodes":[{"id":"a"}],"gateRows":[{"prefix":"A","first":1,"last":2,"from":"a","to":"z"}]}`,
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := parse([]byte(in)); err == nil {
				t.Fatal("parse accepted bad data")
			}
		})
	}
}
