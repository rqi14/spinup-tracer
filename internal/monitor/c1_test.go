package monitor

import (
	"encoding/json"
	"testing"
)

func TestEscapeC1(t *testing.T) {
	in := "a\x7fb\u0080\u009b31m\u009f\u00a0é漢\u0085"
	b, _ := json.Marshal(in)
	got := escapeC1(b)
	if want := `"a\u007fb\u0080\u009b31m\u009f` + "\u00a0é漢" + `\u0085"`; string(got) != want {
		t.Fatalf("%q", got)
	}
	var back string
	if err := json.Unmarshal(got, &back); err != nil || back != in {
		t.Fatalf("%q %v", back, err)
	}
	if s := []byte(`{"x":"é"}`); string(escapeC1(s)) != string(s) {
		t.Fatal("changed")
	}
}
