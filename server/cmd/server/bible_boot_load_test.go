package main

import "testing"

func TestBibleBootSelection(t *testing.T) {
	for _, off := range []string{"", " ", "0", "false", "off"} {
		got, err := bibleBootSelection(off)
		if err != nil || len(got) != 0 {
			t.Fatalf("%q: got %d versions, err %v; want none", off, len(got), err)
		}
	}
	all, err := bibleBootSelection("all")
	if err != nil || len(all) < 20 {
		t.Fatalf("all: got %d versions, err %v", len(all), err)
	}
	some, err := bibleBootSelection("kjv, yoruba")
	if err != nil || len(some) != 2 || some[0].ID != "kjv" || some[1].ID != "yoruba" {
		t.Fatalf("list: got %+v, err %v", some, err)
	}
	if _, err := bibleBootSelection("kjv,nope"); err == nil {
		t.Fatal("unknown translation accepted")
	}
}
