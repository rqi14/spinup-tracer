package main

import "testing"

func TestOpenAPI(t *testing.T) {
	const key = "0123456789abcdef"
	if f, err := openAPI("", key); f != nil || err != nil {
		t.Error("no port must mean off")
	}
	for _, c := range [][2]string{{"80", key}, {"65536", key}, {"x", key}, {"18479", ""}, {"18479", "short"}, {"18479", key + " "}, {"18479", key + `"`}} {
		if f, err := openAPI(c[0], c[1]); f != nil || err == nil {
			t.Errorf("%q must be refused", c)
		}
	}
}
