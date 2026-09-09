package api

import (
	"testing"
	"time"
)

func TestControlWindowRequiresMatchingResultOrDeadline(t *testing.T) {
	now := time.Unix(100, 0)
	var window controlWindow
	if !window.start("first", now, 2*time.Second) {
		t.Fatal("first invocation blocked")
	}
	if window.start("second", now, 2*time.Second) {
		t.Fatal("second invocation entered occupied window")
	}
	if window.complete("other") {
		t.Fatal("unrelated result released control window")
	}
	if window.available(now.Add(time.Second)) {
		t.Fatal("window released before deadline")
	}
	if !window.available(now.Add(2 * time.Second)) {
		t.Fatal("deadline did not release control window")
	}
	if !window.start("second", now.Add(2*time.Second), 2*time.Second) {
		t.Fatal("second invocation blocked after deadline")
	}
	if !window.complete("second") || !window.available(now.Add(2*time.Second)) {
		t.Fatal("matching result did not release control window")
	}
}
