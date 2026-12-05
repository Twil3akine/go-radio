package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Broadcaster struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
}

func NewBroadcaster() *Broadcaster {
	return &Broadcaster{
		clients: make(map[chan []byte]struct{}),
	}
}

func (b *Broadcaster) Subscribe() chan []byte {
	ch := make(chan []byte, 64)
	b.mu.Lock()
	b.clients[ch] = struct{}{}
	b.mu.Unlock()
	return ch
}

func (b *Broadcaster) Unsubscribe(ch chan []byte) {
	b.mu.Lock()
	if _, ok := b.clients[ch]; ok {
		delete(b.clients, ch)
		close(ch)
	}
	b.mu.Unlock()
}

func (b *Broadcaster) Broadcast(data []byte) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for ch := range b.clients {
		select {
		case ch <- data:
		default:
			// 受信が遅いクライアントはフレームをドロップして全体を止めない
		}
	}
}

func (b *Broadcaster) ClientCount() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return len(b.clients)
}

func listMP3s(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(d.Name()), ".mp3") {
			files = append(files, path)
		}
		return nil
	})
	return files, err
}

func streamLoop(dir string, bitrateKbps int, b *Broadcaster) {
	if bitrateKbps <= 0 {
		bitrateKbps = 128
	}
	bytesPerSec := (bitrateKbps * 1000) / 8
	const tickInterval = 100 * time.Millisecond
	chunkSize := bytesPerSec / int(time.Second/tickInterval)
	if chunkSize <= 0 {
		chunkSize = 1024
	}

	buf := make([]byte, chunkSize)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()

	for {
		files, err := listMP3s(dir)
		if err != nil || len(files) == 0 {
			log.Printf("MP3ファイルが見つかりません (%s)。5秒後に再試行します...", dir)
			time.Sleep(5 * time.Second)
			continue
		}

		rand.Shuffle(len(files), func(i, j int) {
			files[i], files[j] = files[j], files[i]
		})

		for _, path := range files {
			log.Printf("再生中: %s (接続数: %d)", filepath.Base(path), b.ClientCount())
			f, err := os.Open(path)
			if err != nil {
				log.Printf("ファイルを開けません %s: %v", path, err)
				continue
			}

			for {
				<-ticker.C
				n, err := f.Read(buf)
				if n > 0 {
					chunk := make([]byte, n)
					copy(chunk, buf[:n])
					b.Broadcast(chunk)
				}
				if err == io.EOF {
					break
				}
				if err != nil {
					log.Printf("読み込みエラー %s: %v", path, err)
					break
				}
			}
			f.Close()
		}
	}
}

func newMux(b *Broadcaster) *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Cache-Control", "no-cache, no-store")
		w.Header().Set("Connection", "keep-alive")

		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
			return
		}

		ch := b.Subscribe()
		defer b.Unsubscribe(ch)

		log.Printf("クライアント接続: %s (現在 %d人)", r.RemoteAddr, b.ClientCount())
		defer log.Printf("クライアント切断: %s", r.RemoteAddr)

		ctx := r.Context()
		for {
			select {
			case <-ctx.Done():
				return
			case chunk, open := <-ch:
				if !open {
					return
				}
				if _, err := w.Write(chunk); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!DOCTYPE html>
<html>
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>go-radio</title></head>
<body style="font-family:sans-serif;padding:2rem;">
  <h1>go-radio</h1>
  <audio controls autoplay src="/stream"></audio>
</body>
</html>`)
	})

	return mux
}

func main() {
	addr := flag.String("addr", ":8000", "リッスンアドレス")
	dir := flag.String("dir", "./music", "MP3ディレクトリ")
	bitrate := flag.Int("bitrate", 128, "配信ペースの基準ビットレート (kbps)")
	flag.Parse()

	b := NewBroadcaster()
	go streamLoop(*dir, *bitrate, b)

	log.Printf("ラジオサーバ起動: http://localhost%s (音源: %s)", *addr, *dir)
	log.Fatal(http.ListenAndServe(*addr, newMux(b)))
}
