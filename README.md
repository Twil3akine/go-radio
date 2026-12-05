# go-radio

Go標準ライブラリのみで動作する、ローカルMP3配信用の軽量ラジオサーバ（Raspberry Pi 3B向け）。

## 使い方

`music/` ディレクトリに `.mp3` ファイルを配置して起動します。

```bash
go run main.go -dir ./music -addr :8000 -bitrate 128
```

- Webプレイヤー: `http://localhost:8000/`
- 生ストリーム: `http://localhost:8000/stream`（VLC / mpv などで直接再生可能）

## Raspberry Pi 3B 向けクロスコンパイル

```bash
# 64bit OS (Raspberry Pi OS 64-bit)
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o go-radio-arm64 main.go

# 32bit OS
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -ldflags="-s -w" -o go-radio-armv7 main.go
```

ラズパイ上での実行例（メモリ上限を指定）:

```bash
GOMEMLIMIT=32MiB ./go-radio-arm64 -dir ./music -addr :8000
```
