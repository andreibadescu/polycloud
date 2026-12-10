package main

import "testing"

func TestGreeting(t *testing.T) {
	if got, want := Greeting("polycloud"), "hello, polycloud"; got != want {
		t.Fatalf("Greeting() = %q, want %q", got, want)
	}
}
