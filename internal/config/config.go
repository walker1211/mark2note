package config

import (
	"fmt"
	"maps"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Output OutputCfg `yaml:"output"`
	AI     AICfg     `yaml:"ai"`
	Deck   DeckCfg   `yaml:"deck"`
	Render RenderCfg `yaml:"render"`
	XHS    XHSCfg    `yaml:"xhs"`
}

type OutputCfg struct {
	Dir string `yaml:"dir"`
}

type AICfg struct {
	Command string     `yaml:"command"`
	Args    []string   `yaml:"args"`
	Retry   AIRetryCfg `yaml:"retry"`
}

type AIRetryCfg struct {
	Delays []time.Duration `yaml:"delays"`
}

const (
	ThemeModeFixed  = "fixed"
	ThemeModeWeekly = "weekly"
)

type DeckCfg struct {
	Theme        string            `yaml:"theme"`
	ThemeMode    string            `yaml:"theme_mode"`
	WeeklyThemes map[string]string `yaml:"weekly_themes"`
	Author       string            `yaml:"author"`
	MaxPages     int               `yaml:"max_pages"`
	Watermark    WatermarkCfg      `yaml:"watermark"`
}

type WatermarkCfg struct {
	Enabled  *bool  `yaml:"enabled"`
	Text     string `yaml:"text"`
	Position string `yaml:"position"`
}

type RenderCfg struct {
	Viewport      ViewportCfg   `yaml:"viewport"`
	Animated      AnimatedCfg   `yaml:"animated"`
	ImportPhotos  bool          `yaml:"import_photos"`
	ImportAlbum   string        `yaml:"import_album"`
	ImportTimeout time.Duration `yaml:"import_timeout"`
	Live          LiveCfg       `yaml:"live"`
}

type ViewportCfg struct {
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
}

type AnimatedCfg struct {
	Enabled    bool   `yaml:"enabled"`
	Format     string `yaml:"format"`
	DurationMS int    `yaml:"duration_ms"`
	FPS        int    `yaml:"fps"`
}

type LiveCfg struct {
	Enabled       bool          `yaml:"enabled"`
	PhotoFormat   string        `yaml:"photo_format"`
	CoverFrame    string        `yaml:"cover_frame"`
	Assemble      bool          `yaml:"assemble"`
	OutputDir     string        `yaml:"output_dir"`
	ImportPhotos  bool          `yaml:"import_photos"`
	ImportAlbum   string        `yaml:"import_album"`
	ImportTimeout time.Duration `yaml:"import_timeout"`
}

type rawConfig struct {
	Output OutputCfg    `yaml:"output"`
	AI     AICfg        `yaml:"ai"`
	Deck   DeckCfg      `yaml:"deck"`
	Render rawRenderCfg `yaml:"render"`
	XHS    XHSCfg       `yaml:"xhs"`
}

type rawRenderCfg struct {
	Viewport      ViewportCfg `yaml:"viewport"`
	Animated      AnimatedCfg `yaml:"animated"`
	ImportPhotos  bool        `yaml:"import_photos"`
	ImportAlbum   string      `yaml:"import_album"`
	ImportTimeout string      `yaml:"import_timeout"`
	Live          rawLiveCfg  `yaml:"live"`
}

type rawLiveCfg struct {
	Enabled       bool   `yaml:"enabled"`
	PhotoFormat   string `yaml:"photo_format"`
	CoverFrame    string `yaml:"cover_frame"`
	Assemble      bool   `yaml:"assemble"`
	OutputDir     string `yaml:"output_dir"`
	ImportPhotos  bool   `yaml:"import_photos"`
	ImportAlbum   string `yaml:"import_album"`
	ImportTimeout string `yaml:"import_timeout"`
}

type XHSCfg struct {
	Publish XHSPublishCfg `yaml:"publish"`
}

type XHSPublishCfg struct {
	Account                 string                `yaml:"account"`
	Headless                *bool                 `yaml:"headless"`
	BrowserPath             string                `yaml:"browser_path"`
	ProfileDir              string                `yaml:"profile_dir"`
	Mode                    string                `yaml:"mode"`
	Visibility              string                `yaml:"visibility"`
	ScheduleAt              string                `yaml:"schedule_at"`
	Collection              string                `yaml:"collection"`
	DeclareOriginal         *bool                 `yaml:"declare_original"`
	OriginalDeclarationType string                `yaml:"original_declaration_type"`
	AllowContentCopy        *bool                 `yaml:"allow_content_copy"`
	ChromeArgs              []string              `yaml:"chrome_args"`
	GenerationModel         string                `yaml:"generation_model"`
	GenerationEffort        string                `yaml:"generation_effort"`
	TopicGeneration         XHSTopicGenerationCfg `yaml:"topic_generation"`
	TitleGeneration         XHSTitleGenerationCfg `yaml:"title_generation"`
}

type XHSTopicGenerationCfg struct {
	Enabled *bool `yaml:"enabled"`
}

type XHSTitleGenerationCfg struct {
	Enabled  *bool `yaml:"enabled"`
	MaxRunes int   `yaml:"max_runes"`
}

const DefaultXHSPublishTitleMaxRunes = 20

var DefaultXHSPublishChromeArgs = []string{
	"disable-background-networking",
	"disable-component-update",
	"no-first-run",
	"no-default-browser-check",
}

func validateXHSPublishMode(value string) error {
	switch strings.TrimSpace(value) {
	case "", "immediate", "schedule":
		return nil
	default:
		return fmt.Errorf("unsupported value %q", value)
	}
}

func validateXHSPublishVisibility(value string) error {
	switch strings.TrimSpace(value) {
	case "", "only-self", "public":
		return nil
	default:
		return fmt.Errorf("unsupported value %q", value)
	}
}

func validateXHSPublishOriginalDeclarationType(value string) error {
	switch strings.TrimSpace(value) {
	case "", "ai_generated":
		return nil
	default:
		return fmt.Errorf("unsupported value %q", value)
	}
}

func parseConfigDuration(value string) (time.Duration, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return 0, nil
	}
	parsed, err := time.ParseDuration(trimmed)
	if err != nil {
		return 0, err
	}
	if parsed <= 0 {
		return 0, fmt.Errorf("must be > 0")
	}
	return parsed, nil
}

var defaultAIRetryDelays = []time.Duration{time.Second, 2 * time.Second, 5 * time.Second, 9 * time.Second, 17 * time.Second}

func cloneDurations(values []time.Duration) []time.Duration {
	return append([]time.Duration(nil), values...)
}

func validateAIRetryDelays(delays []time.Duration) error {
	for i, delay := range delays {
		if delay <= 0 {
			return fmt.Errorf("validate ai.retry.delays[%d]: must be > 0", i)
		}
	}
	return nil
}

var defaultDeckWeeklyThemes = map[string]string{
	"mon": "default",
	"tue": "warm-paper",
	"wed": "editorial-cool",
	"thu": "plum-ink",
	"fri": "sage-mist",
	"sat": "fresh-green",
	"sun": "tech-noir",
}

func cloneStringMap(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	maps.Copy(out, input)
	return out
}

func validDeckWeekday(value string) bool {
	switch value {
	case "mon", "tue", "wed", "thu", "fri", "sat", "sun":
		return true
	default:
		return false
	}
}

func validateDeckThemeMode(value string) error {
	switch strings.TrimSpace(value) {
	case ThemeModeFixed, ThemeModeWeekly:
		return nil
	default:
		return fmt.Errorf("unsupported value %q", value)
	}
}

func normalizeRawConfig(raw rawConfig) (Config, error) {
	importTimeout, err := parseConfigDuration(raw.Render.ImportTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("parse render.import_timeout: %w", err)
	}
	liveImportTimeout, err := parseConfigDuration(raw.Render.Live.ImportTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("parse render.live.import_timeout: %w", err)
	}
	return Config{
		Output: raw.Output,
		AI:     raw.AI,
		Deck:   raw.Deck,
		Render: RenderCfg{
			Viewport:      raw.Render.Viewport,
			Animated:      raw.Render.Animated,
			ImportPhotos:  raw.Render.ImportPhotos,
			ImportAlbum:   raw.Render.ImportAlbum,
			ImportTimeout: importTimeout,
			Live: LiveCfg{
				Enabled:       raw.Render.Live.Enabled,
				PhotoFormat:   raw.Render.Live.PhotoFormat,
				CoverFrame:    raw.Render.Live.CoverFrame,
				Assemble:      raw.Render.Live.Assemble,
				OutputDir:     raw.Render.Live.OutputDir,
				ImportPhotos:  raw.Render.Live.ImportPhotos,
				ImportAlbum:   raw.Render.Live.ImportAlbum,
				ImportTimeout: liveImportTimeout,
			},
		},
		XHS: raw.XHS,
	}, nil
}

func Load(configPath string) (*Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	var raw rawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg, err := normalizeRawConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Output.Dir == "" {
		cfg.Output.Dir = "output"
	}
	if cfg.AI.Command == "" {
		cfg.AI.Command = "codex"
	}
	if len(cfg.AI.Args) == 0 {
		cfg.AI.Args = []string{
			"exec",
			"--ignore-user-config",
			"--disable", "apps",
			"--disable", "plugins",
			"--disable", "remote_plugin",
			"--ephemeral",
			"--skip-git-repo-check",
			"--sandbox", "read-only",
			"--color", "never",
			"--model", "gpt-5.6-sol",
		}
	}
	if cfg.AI.Retry.Delays == nil {
		cfg.AI.Retry.Delays = cloneDurations(defaultAIRetryDelays)
	} else {
		cfg.AI.Retry.Delays = cloneDurations(cfg.AI.Retry.Delays)
	}
	if err := validateAIRetryDelays(cfg.AI.Retry.Delays); err != nil {
		return nil, err
	}
	if cfg.Deck.Theme == "" {
		cfg.Deck.Theme = "default"
	}
	cfg.Deck.Theme = strings.TrimSpace(cfg.Deck.Theme)
	if cfg.Deck.ThemeMode == "" {
		cfg.Deck.ThemeMode = ThemeModeWeekly
	}
	cfg.Deck.ThemeMode = strings.TrimSpace(cfg.Deck.ThemeMode)
	if err := validateDeckThemeMode(cfg.Deck.ThemeMode); err != nil {
		return nil, fmt.Errorf("validate deck.theme_mode: %w", err)
	}
	if cfg.Deck.WeeklyThemes == nil {
		cfg.Deck.WeeklyThemes = cloneStringMap(defaultDeckWeeklyThemes)
	}
	if cfg.Deck.MaxPages == 0 {
		cfg.Deck.MaxPages = 12
	}
	if cfg.Deck.MaxPages < 3 || cfg.Deck.MaxPages > 18 {
		return nil, fmt.Errorf("validate deck.max_pages: must be between 3 and 18")
	}
	for day, theme := range cfg.Deck.WeeklyThemes {
		if !validDeckWeekday(day) {
			return nil, fmt.Errorf("validate deck.weekly_themes.%s: unsupported weekday", day)
		}
		cfg.Deck.WeeklyThemes[day] = strings.TrimSpace(theme)
	}
	if cfg.Deck.Watermark.Enabled == nil {
		enabled := true
		cfg.Deck.Watermark.Enabled = &enabled
	}
	if cfg.Deck.Watermark.Text == "" {
		cfg.Deck.Watermark.Text = "walker1211/mark2note"
	}
	if cfg.Deck.Watermark.Position == "" {
		cfg.Deck.Watermark.Position = "bottom-right"
	}
	if cfg.Render.Viewport.Width == 0 {
		cfg.Render.Viewport.Width = 1242
	}
	if cfg.Render.Viewport.Height == 0 {
		cfg.Render.Viewport.Height = 1656
	}
	if cfg.Render.Animated.Format == "" {
		cfg.Render.Animated.Format = "webp"
	}
	if cfg.Render.Animated.DurationMS == 0 {
		cfg.Render.Animated.DurationMS = 2400
	}
	if cfg.Render.Animated.FPS == 0 {
		cfg.Render.Animated.FPS = 8
	}
	if cfg.Render.ImportTimeout == 0 {
		cfg.Render.ImportTimeout = 120 * time.Second
	}
	if cfg.Render.Live.PhotoFormat == "" {
		cfg.Render.Live.PhotoFormat = "jpeg"
	}
	if cfg.Render.Live.CoverFrame == "" {
		cfg.Render.Live.CoverFrame = "middle"
	}
	if cfg.Render.Live.ImportTimeout == 0 {
		cfg.Render.Live.ImportTimeout = 120 * time.Second
	}
	cfg.XHS.Publish.Mode = strings.TrimSpace(cfg.XHS.Publish.Mode)
	if cfg.XHS.Publish.Mode == "" {
		cfg.XHS.Publish.Mode = "immediate"
	}
	if err := validateXHSPublishMode(cfg.XHS.Publish.Mode); err != nil {
		return nil, fmt.Errorf("validate xhs.publish.mode: %w", err)
	}
	cfg.XHS.Publish.Visibility = strings.TrimSpace(cfg.XHS.Publish.Visibility)
	if cfg.XHS.Publish.Visibility == "" {
		cfg.XHS.Publish.Visibility = "only-self"
	}
	if err := validateXHSPublishVisibility(cfg.XHS.Publish.Visibility); err != nil {
		return nil, fmt.Errorf("validate xhs.publish.visibility: %w", err)
	}
	if cfg.XHS.Publish.DeclareOriginal == nil {
		enabled := true
		cfg.XHS.Publish.DeclareOriginal = &enabled
	}
	cfg.XHS.Publish.OriginalDeclarationType = strings.TrimSpace(cfg.XHS.Publish.OriginalDeclarationType)
	if err := validateXHSPublishOriginalDeclarationType(cfg.XHS.Publish.OriginalDeclarationType); err != nil {
		return nil, fmt.Errorf("validate xhs.publish.original_declaration_type: %w", err)
	}
	if cfg.XHS.Publish.AllowContentCopy == nil {
		enabled := false
		cfg.XHS.Publish.AllowContentCopy = &enabled
	}
	if cfg.XHS.Publish.ChromeArgs == nil {
		cfg.XHS.Publish.ChromeArgs = append([]string(nil), DefaultXHSPublishChromeArgs...)
	}
	cfg.XHS.Publish.GenerationModel = strings.TrimSpace(cfg.XHS.Publish.GenerationModel)
	cfg.XHS.Publish.GenerationEffort = strings.TrimSpace(cfg.XHS.Publish.GenerationEffort)
	switch cfg.XHS.Publish.GenerationEffort {
	case "", "none", "minimal", "low", "medium", "high", "xhigh":
	default:
		return nil, fmt.Errorf("validate xhs.publish.generation_effort: unsupported effort")
	}
	if cfg.XHS.Publish.TopicGeneration.Enabled == nil {
		enabled := true
		cfg.XHS.Publish.TopicGeneration.Enabled = &enabled
	}
	if cfg.XHS.Publish.TitleGeneration.Enabled == nil {
		enabled := true
		cfg.XHS.Publish.TitleGeneration.Enabled = &enabled
	}
	if cfg.XHS.Publish.TitleGeneration.MaxRunes < 0 {
		return nil, fmt.Errorf("validate xhs.publish.title_generation.max_runes: must be > 0")
	}
	if cfg.XHS.Publish.TitleGeneration.MaxRunes == 0 {
		cfg.XHS.Publish.TitleGeneration.MaxRunes = DefaultXHSPublishTitleMaxRunes
	}
	return &cfg, nil
}
