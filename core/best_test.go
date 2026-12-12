package core

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestToolByName(t *testing.T) {
	tl, err := ToolByName("npm")
	if err != nil || tl.Name != "npm" {
		t.Fatalf("expected npm tool, got %+v err=%v", tl, err)
	}
	if _, err := ToolByName("nope"); err == nil {
		t.Fatal("expected error for unknown tool")
	}
}

func TestBestMirrorPicksFastest(t *testing.T) {
	// fast server
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer fast.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(200)
	}))
	defer slow.Close()

	// temporarily inject two mirrors into npm's list, one fast one slow
	tl := npmTool()
	tl.Mirrors = []Mirror{
		{Name: "fast", URL: fast.URL},
		{Name: "slow", URL: slow.URL},
	}

	best, err := tl.bestMirror()
	if err != nil {
		t.Fatal(err)
	}
	if best.Name != "fast" {
		t.Fatalf("expected fast mirror, got %+v", best)
	}
}

func TestBestMirrorUnknownTool(t *testing.T) {
	if _, err := BestMirror("nope"); err == nil {
		t.Fatal("expected error for unknown tool")
	}
}
