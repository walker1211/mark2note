package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/walker1211/mark2note/internal/config"
)

func TestPublishMetadataUsesDedicatedCodexModelOnlyForFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test CLI requires POSIX shell")
	}
	cfg, err := config.Load(filepath.Join("..", "..", "configs", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	argsLog := filepath.Join(dir, "args")
	t.Setenv("TEST_PUBLISH_ARGS", argsLog)
	cfg.AI.Command = filepath.Join(dir, "codex")
	cfg.AI.Retry.Delays = nil
	original := append([]string(nil), cfg.AI.Args...)
	if err := os.WriteFile(cfg.AI.Command, []byte(`#!/bin/sh
set -eu
echo "$*" >> "$TEST_PUBLISH_ARGS"
cat >/dev/null
printf '%s' '{"title":"短标题","topics":["今日新闻","科技观察","每日简报"]}'
`), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := buildAutoPublishXHSTitle(*cfg, "body", "短标题"); err != nil {
		t.Fatal(err)
	}
	if _, err := buildAutoPublishXHSTopics(*cfg, "body", "短标题", []string{"已有话题"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(argsLog); !os.IsNotExist(err) {
		t.Fatal("unexpected CLI call")
	}
	if got, err := buildAutoPublishXHSTitle(*cfg, "body", strings.Repeat("长", 30)); err != nil || got != "短标题" {
		t.Fatalf("title = %q, %v", got, err)
	}
	if got, err := buildAutoPublishXHSTopics(*cfg, "body", "短标题", nil); err != nil || len(got) != 3 {
		t.Fatalf("topics = %v, %v", got, err)
	}
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || !reflect.DeepEqual(cfg.AI.Args, original) {
		t.Fatal("unexpected call count or modified deck flags")
	}
	for _, line := range lines {
		if strings.Count(line, "--model ") != 1 || !strings.Contains(line, "--model gpt-6-luna") ||
			!strings.Contains(line, `model_reasoning_effort="medium"`) || !strings.Contains(line, "--sandbox read-only") {
			t.Fatal("title/topic fallback did not use isolated medium model")
		}
	}
}
