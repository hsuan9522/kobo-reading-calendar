package main

import "testing"

func TestScreenWatchRequiresConsecutiveChanges(t *testing.T) {
	var watch screenWatchState
	if watch.observe(true) {
		t.Fatal("unarmed watch triggered")
	}
	watch.armed = true
	for _, changed := range []bool{true, true, false, true, true} {
		if watch.observe(changed) {
			t.Fatal("watch triggered before three consecutive changes")
		}
	}
	if !watch.observe(true) {
		t.Fatal("watch did not trigger on third consecutive change")
	}
	watch.reset()
	if watch.armed || watch.bad != 0 {
		t.Fatal("reset did not clear watch state")
	}
}
