package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBroadcaster(t *testing.T) {
	b := NewBroadcaster()
	c1 := b.Subscribe()
	c2 := b.Subscribe()

	if got := b.ClientCount(); got != 2 {
		t.Fatalf("expected 2 clients, got %d", got)
	}

	payload := []byte("mp3-frame-data")
	b.Broadcast(payload)

	for i, ch := range []chan []byte{c1, c2} {
		select {
		case got := <-ch:
			if !bytes.Equal(got, payload) {
				t.Fatalf("client %d: expected %q, got %q", i, payload, got)
			}
		case <-time.After(time.Second):
			t.Fatalf("client %d: timed out waiting for broadcast", i)
		}
	}

	b.Unsubscribe(c1)
	b.Unsubscribe(c2)
	if got := b.ClientCount(); got != 0 {
		t.Fatalf("expected 0 clients after unsubscribe, got %d", got)
	}
}

func TestListMP3s(t *testing.T) {
	tmpDir := t.TempDir()
	files := []string{"a.mp3", "B.MP3", "readme.txt", filepath.Join("sub", "c.mp3")}
	for _, f := range files {
		full := filepath.Join(tmpDir, f)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("dummy"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got, err := listMP3s(tmpDir)
	if err != nil {
		t.Fatalf("listMP3s failed: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 mp3 files, got %d: %v", len(got), got)
	}
}

func TestStreamEndpoint(t *testing.T) {
	b := NewBroadcaster()
	srv := httptest.NewServer(newMux(b))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/stream", nil)
	if err != nil {
		t.Fatal(err)
	}

	go func() {
		for b.ClientCount() == 0 {
			time.Sleep(5 * time.Millisecond)
		}
		b.Broadcast([]byte("hello-stream"))
	}()

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("expected Content-Type audio/mpeg, got %q", ct)
	}

	buf := make([]byte, len("hello-stream"))
	n, err := resp.Body.Read(buf)
	if err != nil {
		t.Fatalf("failed reading stream: %v", err)
	}
	if string(buf[:n]) != "hello-stream" {
		t.Fatalf("expected %q, got %q", "hello-stream", string(buf[:n]))
	}
	cancel()
}
