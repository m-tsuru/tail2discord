package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	env, err := loadDotEnv(".env")
	if err != nil {
		log.Printf(".env 読み込みエラー: %v (環境変数で上書きされている場合は問題ありません)", err)
	}

	logPath := firstNonEmpty(env["LOG_PATH"], os.Getenv("LOG_PATH"))
	webhook := firstNonEmpty(env["DISCORD_WEBHOOK"], os.Getenv("DISCORD_WEBHOOK"))

	if logPath == "" || webhook == "" {
		log.Fatal("LOG_PATH と DISCORD_WEBHOOK を .env か環境変数で設定してください")
	}

	log.Printf("監視ファイル: %s", logPath)

	if err := tailFileAndSend(logPath, webhook); err != nil {
		log.Fatalf("実行中にエラー: %v", err)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// loadDotEnv は簡易な .env パーサーです。見つからなければエラーを返します。
func loadDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	m := map[string]string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// remove optional surrounding quotes
		val = strings.Trim(val, "\"')")
		m[key] = val
	}
	if err := scanner.Err(); err != nil {
		return m, err
	}
	return m, nil
}

// tailFileAndSend はファイルの末尾を監視し、新しい行が来たら Discord に送信します。
func tailFileAndSend(path, webhook string) error {
	// 絶対パスに正規化
	absPath, _ := filepath.Abs(path)

	var file *os.File
	var reader *bufio.Reader
	var offset int64

	for {
		// ファイルが存在するまで待つ
		for {
			f, err := os.Open(absPath)
			if err != nil {
				time.Sleep(500 * time.Millisecond)
				continue
			}
			file = f
			break
		}

		// シークして末尾に移動
		off, err := file.Seek(0, io.SeekEnd)
		if err != nil {
			file.Close()
			return err
		}
		offset = off
		reader = bufio.NewReader(file)

		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				if errors.Is(err, io.EOF) {
					// ファイル回転などでサイズが小さくなったか確認
					fi, statErr := file.Stat()
					if statErr != nil {
						file.Close()
						break
					}
					if fi.Size() < offset {
						// ローテートされた可能性 -> 再オープン
						file.Close()
						break
					}
					// 新しいデータを待つ
					time.Sleep(200 * time.Millisecond)
					continue
				}
				file.Close()
				return err
			}
			offset += int64(len(line))
			trimmed := strings.TrimRight(line, "\r\n")
			if trimmed == "" {
				continue
			}
			if err := sendToDiscord(webhook, trimmed); err != nil {
				log.Printf("Discord 送信エラー: %v", err)
			}
		}
		// 少し待って再ループ（ファイル再作成に備える）
		time.Sleep(200 * time.Millisecond)
	}
}

func sendToDiscord(webhook, message string) error {
	payload := map[string]string{"content": message}
	b, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST", webhook, strings.NewReader(string(b)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}

	// 単純リトライ（3回）
	var lastErr error
	for i := 0; i < 3; i++ {
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
			continue
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil
		}
		lastErr = fmt.Errorf("非成功ステータス: %d", resp.StatusCode)
		time.Sleep(time.Duration(i+1) * 500 * time.Millisecond)
	}
	return lastErr
}
