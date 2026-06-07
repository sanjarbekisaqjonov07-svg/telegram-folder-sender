package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var imageExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true, ".bmp": true,
}

type Config struct {
	BotToken                 string  `json:"bot_token"`
	ChatID                   string  `json:"chat_id"`
	WatchFolder              string  `json:"watch_folder"`
	StateFile                string  `json:"state_file"`
	Caption                  string  `json:"caption"`
	ScanIntervalSeconds      int     `json:"scan_interval_seconds"`
	StableSeconds            float64 `json:"stable_seconds"`
	MaxFileSizeMB            float64 `json:"max_file_size_mb"`
	IgnoreExistingOnFirstRun bool    `json:"ignore_existing_on_first_run"`
	Recursive                bool    `json:"recursive"`
	SendImagesAsPhoto        bool    `json:"send_images_as_photo"`
}

type State struct {
	Sent map[string]string `json:"sent"`
}

type FileEntry struct {
	Path    string
	ModTime time.Time
}

func defaultConfig() Config {
	return Config{
		Caption:                  "New file from laptop",
		ScanIntervalSeconds:      30,
		StableSeconds:            2,
		MaxFileSizeMB:            49,
		IgnoreExistingOnFirstRun: true,
		SendImagesAsPhoto:        true,
	}
}

func expandWindowsEnv(input string) string {
	var out strings.Builder
	for i := 0; i < len(input); {
		if input[i] != '%' {
			out.WriteByte(input[i])
			i++
			continue
		}
		end := strings.IndexByte(input[i+1:], '%')
		if end < 0 {
			out.WriteByte(input[i])
			i++
			continue
		}
		name := input[i+1 : i+1+end]
		if value, ok := os.LookupEnv(name); ok {
			out.WriteString(value)
		} else {
			out.WriteString("%")
			out.WriteString(name)
			out.WriteString("%")
		}
		i += end + 2
	}
	return out.String()
}

func expandPath(raw string) (string, error) {
	path := os.ExpandEnv(expandWindowsEnv(raw))
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
			path = filepath.Join(home, path[2:])
		}
	}
	return filepath.Abs(path)
}

func loadConfig(path string) (Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.BotToken == "" || cfg.ChatID == "" || cfg.WatchFolder == "" {
		return cfg, errors.New("config.json needs bot_token, chat_id, and watch_folder")
	}
	if cfg.ScanIntervalSeconds <= 0 {
		cfg.ScanIntervalSeconds = 30
	}
	if cfg.StableSeconds <= 0 {
		cfg.StableSeconds = 2
	}
	if cfg.MaxFileSizeMB <= 0 {
		cfg.MaxFileSizeMB = 49
	}
	return cfg, nil
}

func loadState(path string) State {
	state := State{Sent: map[string]string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		return state
	}
	if err := json.Unmarshal(data, &state); err != nil || state.Sent == nil {
		state.Sent = map[string]string{}
	}
	return state
}

func saveState(path string, state State) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func fingerprint(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	io.WriteString(h, abs)
	io.WriteString(h, strconv.FormatInt(info.Size(), 10))
	io.WriteString(h, strconv.FormatInt(info.ModTime().Unix(), 10))
	return hex.EncodeToString(h.Sum(nil)), nil
}

func isStable(path string, wait time.Duration) bool {
	first, err := os.Stat(path)
	if err != nil {
		return false
	}
	time.Sleep(wait)
	second, err := os.Stat(path)
	return err == nil && first.Size() == second.Size()
}

func iterFiles(folder string, recursive bool) ([]FileEntry, error) {
	var entries []FileEntry
	if recursive {
		err := filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			entries = append(entries, FileEntry{Path: path, ModTime: info.ModTime()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		items, err := os.ReadDir(folder)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.IsDir() {
				continue
			}
			path := filepath.Join(folder, item.Name())
			info, err := item.Info()
			if err != nil {
				return nil, err
			}
			entries = append(entries, FileEntry{Path: path, ModTime: info.ModTime()})
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].ModTime.Before(entries[j].ModTime)
	})
	return entries, nil
}

func telegramForm(token, method string, fields url.Values) error {
	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/%s", token, method)
	resp, err := http.PostForm(endpoint, fields)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var payload struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return err
	}
	if !payload.OK {
		if payload.Description != "" {
			return errors.New(payload.Description)
		}
		return fmt.Errorf("telegram %s failed with HTTP %d", method, resp.StatusCode)
	}
	return nil
}

func ensureChatAvailable(cfg Config) error {
	return telegramForm(cfg.BotToken, "getChat", url.Values{"chat_id": {cfg.ChatID}})
}

func telegramMultipart(token, method string, fields map[string]string, fileField, path string) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			return err
		}
	}

	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	partHeader := make(map[string][]string)
	partHeader["Content-Disposition"] = []string{
		fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fileField, filepath.Base(path)),
	}
	if contentType := mime.TypeByExtension(strings.ToLower(filepath.Ext(path))); contentType != "" {
		partHeader["Content-Type"] = []string{contentType}
	} else {
		partHeader["Content-Type"] = []string{"application/octet-stream"}
	}
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, file); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/%s", token, method)
	req, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("User-Agent", "telegram-folder-sender/1.0")

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(resp.Body)
	var payload struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(responseBody, &payload); err != nil {
		return err
	}
	if !payload.OK {
		if payload.Description != "" {
			return errors.New(payload.Description)
		}
		return fmt.Errorf("telegram %s failed with HTTP %d", method, resp.StatusCode)
	}
	return nil
}

func sendFile(cfg Config, path string) error {
	fields := map[string]string{"chat_id": cfg.ChatID, "caption": cfg.Caption}
	ext := strings.ToLower(filepath.Ext(path))
	if cfg.SendImagesAsPhoto && imageExtensions[ext] {
		return telegramMultipart(cfg.BotToken, "sendPhoto", fields, "photo", path)
	}
	return telegramMultipart(cfg.BotToken, "sendDocument", fields, "document", path)
}

func markExisting(configPath string) (int, error) {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return 0, err
	}
	watchFolder, err := expandPath(cfg.WatchFolder)
	if err != nil {
		return 0, err
	}
	stateFile, err := expandPath(cfg.StateFile)
	if err != nil {
		return 0, err
	}
	state := loadState(stateFile)
	files, err := iterFiles(watchFolder, cfg.Recursive)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, entry := range files {
		fp, err := fingerprint(entry.Path)
		if err != nil {
			continue
		}
		state.Sent[entry.Path] = fp
		count++
	}
	return count, saveState(stateFile, state)
}

func runOnce(configPath string) (int, error) {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return 0, err
	}
	watchFolder, err := expandPath(cfg.WatchFolder)
	if err != nil {
		return 0, err
	}
	if _, err := os.Stat(watchFolder); err != nil {
		return 0, err
	}
	stateFile, err := expandPath(cfg.StateFile)
	if err != nil {
		return 0, err
	}
	state := loadState(stateFile)
	files, err := iterFiles(watchFolder, cfg.Recursive)
	if err != nil {
		return 0, err
	}

	if cfg.IgnoreExistingOnFirstRun && len(state.Sent) == 0 {
		for _, entry := range files {
			fp, err := fingerprint(entry.Path)
			if err == nil {
				state.Sent[entry.Path] = fp
			}
		}
		fmt.Printf("marked %d existing file(s) on first run\n", len(state.Sent))
		return 0, saveState(stateFile, state)
	}

	if err := ensureChatAvailable(cfg); err != nil {
		return 0, err
	}

	stableWait := time.Duration(cfg.StableSeconds * float64(time.Second))
	maxSize := int64(cfg.MaxFileSizeMB * 1024 * 1024)
	sentCount := 0
	for _, entry := range files {
		fp, err := fingerprint(entry.Path)
		if err != nil {
			continue
		}
		if state.Sent[entry.Path] == fp {
			continue
		}
		if !isStable(entry.Path, stableWait) {
			fmt.Printf("skip, file still changing: %s\n", entry.Path)
			continue
		}
		info, err := os.Stat(entry.Path)
		if err != nil {
			continue
		}
		if info.Size() > maxSize {
			fmt.Printf("skip, file larger than %.0f MB: %s\n", cfg.MaxFileSizeMB, entry.Path)
			state.Sent[entry.Path] = fp
			_ = saveState(stateFile, state)
			continue
		}
		fmt.Printf("sending: %s\n", entry.Path)
		if err := sendFile(cfg, entry.Path); err != nil {
			fmt.Fprintf(os.Stderr, "error sending %s: %v\n", entry.Path, err)
			continue
		}
		state.Sent[entry.Path] = fp
		sentCount++
		_ = saveState(stateFile, state)
	}
	return sentCount, nil
}

func runForever(configPath string) {
	cfg, err := loadConfig(configPath)
	interval := 30 * time.Second
	if err == nil && cfg.ScanIntervalSeconds > 0 {
		interval = time.Duration(cfg.ScanIntervalSeconds) * time.Second
	}
	fmt.Printf("Watching with config: %s\n", configPath)
	for {
		sent, err := runOnce(configPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		} else if sent > 0 {
			fmt.Printf("sent %d file(s)\n", sent)
		}
		time.Sleep(interval)
	}
}

func main() {
	configPath := flag.String("config", "config.json", "Path to config.json")
	once := flag.Bool("once", false, "Scan once and exit")
	mark := flag.Bool("mark-existing", false, "Mark current files as already sent")
	flag.Parse()

	absConfig, err := expandPath(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if *mark {
		count, err := markExisting(absConfig)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("marked %d existing file(s)\n", count)
		return
	}
	if *once {
		sent, err := runOnce(absConfig)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("sent %d file(s)\n", sent)
		return
	}
	runForever(absConfig)
}
