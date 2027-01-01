package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/walker1211/mark2note/internal/ai"
	"github.com/walker1211/mark2note/internal/app"
	"github.com/walker1211/mark2note/internal/config"
	"github.com/walker1211/mark2note/internal/deck"
	"github.com/walker1211/mark2note/internal/poster"
	"github.com/walker1211/mark2note/internal/render"
	"github.com/walker1211/mark2note/internal/timing"
	"github.com/walker1211/mark2note/internal/xhs"
	"gopkg.in/yaml.v3"
)

type Options = app.Options

const xhsPublishMetaFilename = "xhs-publish-meta.json"

const (
	xhsContentModeNone       = "none"
	xhsContentModePageTitles = "page-titles"
)

func defaultOptions() Options {
	return Options{
		OutDir:        "output",
		ChromePath:    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		Jobs:          2,
		ConfigPath:    "configs/config.yaml",
		ImportTimeout: 120 * time.Second,
		Animated: app.AnimatedOptions{
			Format:     "webp",
			DurationMS: 2400,
			FPS:        8,
		},
		Live: app.LiveOptions{
			PhotoFormat:   "jpeg",
			CoverFrame:    "middle",
			OutputDir:     "",
			ImportTimeout: 120 * time.Second,
		},
	}
}

func usageText() string {
	return `mark2note

把 Markdown 文件通过 configs/config.yaml 中配置的 AI CLI 解析成 deck JSON，并渲染为 HTML 和 PNG。

Usage:
  mark2note --input <file.md> [flags]
  mark2note --from-deck <deck.json> [flags]
  mark2note capture-html --input <path> [flags]
  mark2note enrich-posters --input <file.md> --out <posters.yaml> [flags]
  mark2note validate-card-manifest --file <manifest.json>
  mark2note publish-xhs --account <name> [flags]
  mark2note --help

Commands:
  capture-html    capture existing html file(s) to sibling png files
  enrich-posters  search poster candidates and write a posters.yaml manifest
  validate-card-manifest  strictly validate the shared card article manifest contract
  publish-xhs     publish assets to Xiaohongshu immediate or scheduled queue

Flags:
  --input <file.md>          markdown input path
  --from-deck <deck.json>    saved deck layout json input path; skips Markdown/AI generation
  --out <dir>                output directory (default: <output.dir>/<markdown-file-name>-<timestamp>, e.g. article-20260328-153000)
  --chrome <path>            chrome binary path
  --jobs <n>                 parallel screenshot jobs (default: 2)
  --config <file>            config file path (default: configs/config.yaml)
  --theme <name>             one-off deck theme override (default from deck.theme)
  --author <name>            one-off cover author input (blank falls back to deck.author) (default from deck.author)
  --prompt-extra <text>      extra natural-language guidance for deck generation
  --asset-manifest <file>    poster asset manifest for list/article cover cards
  --card-manifest <file>     card article manifest json input path; skips AI deck generation
  --auto-posters             automatically search poster candidates and hydrate cover cards
  --poster-sources <csv>     poster providers for --auto-posters (default: bilibili,bangumi,anilist,mydramalist)
  --publish-xhs              publish generated PNG files to Xiaohongshu after render
  --stop-before-submit       for --publish-xhs, prepare Xiaohongshu editor then stop before final submit
  --prepare-xhs              generate Xiaohongshu publish metadata after render without publishing
  --xhs-tags <csv>           override auto-generated Xiaohongshu topics for --publish-xhs/--prepare-xhs
  --xhs-content-mode <mode>   XHS body generation for --publish-xhs/--prepare-xhs (none or page-titles)
  --xhs-mode <mode>          override Xiaohongshu publish timing mode for --publish-xhs/--prepare-xhs (immediate or schedule)
  --xhs-visibility <name>    override Xiaohongshu visibility for --publish-xhs/--prepare-xhs (public or only-self)
  --xhs-schedule-at <time>   override Xiaohongshu schedule time for --publish-xhs/--prepare-xhs (YYYY-MM-DD HH:MM:SS)
  --collection <name>        override Xiaohongshu collection for --publish-xhs/--prepare-xhs
  --declare-original         override Xiaohongshu original declaration for --publish-xhs/--prepare-xhs
  --original-declaration-type <type>
                            content type declaration: ai_generated; independent of --declare-original
  --import-photos            import generated PNG files into Apple Photos after export
  --import-album <name>      Apple Photos album name for imported PNG files
  --import-timeout <d>       Apple Photos PNG import timeout (default: 2m0s)
  --animated                 enable animated enhancement output
  --animated-format <name>   animated format (default: webp; supported: webp, mp4)
  --animated-duration <ms>   page animation timeline duration; also affects Live motion timing when --live is enabled (default: 2400)
  --animated-fps <n>         animation capture fps / sampling density; affects Animated WebP/MP4 output and Live frame sampling (default: 8)
  --live                     enable experimental live package export
  --live-photo-format <name> live cover photo format (default: jpeg)
  --live-cover-frame <name>  live cover frame strategy (default: middle; supported: first, middle, last)
  --live-assemble            assemble final Apple Live Photo artifacts with makelive
  --live-output-dir <dir>    final Apple Live Photo output directory (default: <out>/apple-live)
  --live-import-photos       import assembled Live Photos into Apple Photos after export
  --live-import-album <name> Apple Photos album name for imported Live Photos
  --live-import-timeout <d>  Apple Photos import timeout (default: 2m0s)

Examples:
  mark2note --help
  mark2note --input ./example.md
  mark2note --input ./example.md --out ./output/preview
  mark2note --input ./example.md --config ./configs/config.yaml
  mark2note --input ./example.md --config ./config.yaml
  mark2note --input ./example.md --prompt-extra "封面更抓眼，少一点教程感"
  mark2note enrich-posters --input ./example.md --out ./posters.yaml
  mark2note --input ./example.md --asset-manifest ./posters.yaml --prepare-xhs
  mark2note --input ./example.md --auto-posters --prepare-xhs
  mark2note --input ./example.md --theme fresh-green --publish-xhs
  mark2note publish-xhs --meta ./output/preview/xhs-publish-meta.json
  mark2note --input ./example.md --import-photos --import-album "mark2note"
  mark2note --from-deck ./output/preview/deck.json --import-photos --import-album "mark2note"
  mark2note capture-html --input ./output/preview/p02-quote.html
  mark2note capture-html --input ./output/preview
  mark2note publish-xhs --account main --title "标题" --content "正文" --images ./cover.jpg
  mark2note publish-xhs --account main --title-file ./title.txt --content-file ./body.md --live-report ./output/report.json --live-pages p01-cover,p02-bullets

Config defaults:
  deck.theme_mode fixed / weekly theme selection mode
  deck.weekly_themes weekly mode chooses a theme by local weekday
  deck.theme      fixed mode theme and weekly fallback when the day is not configured
  deck.author     default cover author used when --author is not set

Supported themes:
  ` + deck.RegisteredThemeList()
}

func captureHTMLUsageText() string {
	return `mark2note capture-html

Capture existing HTML file(s) to sibling PNG files.

Usage:
  mark2note capture-html --input <path> [flags]
  mark2note capture-html --help

Flags:
  --input <path>      html file or directory path (required)
  --chrome <path>     chrome binary path
  --jobs <n>          parallel screenshot jobs (default: 2)
  --config <file>     optional config file path for render.viewport

Behavior:
  - supports a single html file or a directory
  - directory mode scans current directory only
  - directory mode only captures lowercase .html files
  - output png files are written beside each html file
  - directory mode is non-recursive
  - without --config, screenshot viewport falls back to 1242 x 1656
  - with --config, render.viewport.width/height will be used when set

Examples:
  mark2note capture-html --input ./output/preview/p02-quote.html
  mark2note capture-html --input ./output/preview
  mark2note capture-html --input ./output/preview --config ./configs/config.yaml`
}

func enrichPostersUsageText() string {
	return `mark2note enrich-posters

Search poster candidates and write a posters.yaml manifest for deck hydration.

Usage:
  mark2note enrich-posters --input <file.md> --out <posters.yaml> [flags]
  mark2note enrich-posters --help

Flags:
  --input <file.md>       markdown input path (required)
  --out <posters.yaml>    manifest output path (default: posters.yaml)
  --poster-sources <csv>  poster providers (default: bilibili,bangumi,anilist,mydramalist)

Examples:
  mark2note enrich-posters --input ./example.md --out ./posters.yaml
  mark2note enrich-posters --input ./example.md --out ./posters.yaml --poster-sources bilibili,bangumi,anilist,mydramalist`
}

func publishXHSUsageText() string {
	return `mark2note publish-xhs

Publish generated assets to Xiaohongshu immediate or scheduled queue.

Usage:
  mark2note publish-xhs --account <name> [flags]
  mark2note publish-xhs --meta <file>
  mark2note publish-xhs --help

Flags:
  --config <file>          config file path (default: configs/config.yaml)
  --meta <file>            replay publish options from xhs-publish-meta.json; can only be combined with --stop-before-submit
  --account <name>         publish account/profile target (default from xhs.publish.account)
  --title <text>           inline title text (exactly one of --title / --title-file)
  --title-file <file>      title file path
  --content <text>         inline content text (exactly one of --content / --content-file)
  --content-file <file>    content file path
  --tags <csv>             comma-separated tags
  --mode <name>            publish timing mode: immediate or schedule (default from xhs.publish.mode or immediate)
  --visibility <name>      visibility: public or only-self (default from xhs.publish.visibility or only-self)
  --schedule-at <time>     schedule time in YYYY-MM-DD HH:MM:SS (Asia/Shanghai; default from xhs.publish.schedule_at)
  --collection <name>      Xiaohongshu collection name (default from xhs.publish.collection)
  --images <csv>           comma-separated image paths
  --live-report <file>     live delivery report path
  --live-pages <csv>       ordered live page subset; requires --live-report
  --chrome <path>          chrome binary path (default from xhs.publish.browser_path)
  --headless               run browser automation headless (default: true; xhs.publish.headless can override)
  --profile-dir <dir>      browser profile directory (default from xhs.publish.profile_dir)
  --declare-original       declare original content before submit (default from xhs.publish.declare_original)
  --original-declaration-type <type>
                           original declaration content type: ai_generated (default from xhs.publish.original_declaration_type)
  --allow-content-copy     keep allow content copy enabled (default from xhs.publish.allow_content_copy)
  --stop-before-submit     prepare the Xiaohongshu editor, then stop before final submit; use --headless=false for manual inspection

Rules:
  - --meta replays persisted metadata; only --stop-before-submit may be combined with it
  - without --meta, exactly one of --title / --title-file is required
  - without --meta, content may come from --content / --content-file or be omitted when --tags are provided
  - exactly one media source is required: --images or --live-report
  - --mode schedule requires --schedule-at or xhs.publish.schedule_at
  - --live-pages is accepted only with --live-report`
}

func validateCardManifestUsageText() string {
	return `mark2note validate-card-manifest

Validate a card-article-manifest/v1 file without rendering or publishing.

Usage:
  mark2note validate-card-manifest --file <manifest.json>`
}

func runValidateCardManifest(args []string, stdout io.Writer, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate-card-manifest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var file string
	fs.StringVar(&file, "file", "", "card manifest path")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, validateCardManifestUsageText())
			return 0
		}
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}
	if fs.NArg() > 0 || strings.TrimSpace(file) == "" {
		fmt.Fprintln(stderr, "error parsing flags: --file is required")
		return 1
	}
	data, err := os.ReadFile(file)
	if err != nil {
		fmt.Fprintf(stderr, "read card manifest failed: %v\n", err)
		return 1
	}
	if err := app.ValidateCardArticleManifest(data); err != nil {
		fmt.Fprintf(stderr, "validate card manifest failed: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "card manifest valid: schema=card-article-manifest/v1")
	return 0
}

func isHelpRequest(args []string) bool {
	return len(args) == 1 && args[0] == "help"
}

func normalizeXHSContentMode(value string) (string, error) {
	switch strings.TrimSpace(value) {
	case "", xhsContentModeNone:
		return xhsContentModeNone, nil
	case xhsContentModePageTitles:
		return xhsContentModePageTitles, nil
	default:
		return "", fmt.Errorf("unsupported value %q", value)
	}
}

func parseOptions(args []string) (Options, error) {
	opts := defaultOptions()
	var xhsTags string
	var posterSources string
	fs := flag.NewFlagSet("mark2note", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.OutDir, "out", opts.OutDir, "output directory")
	fs.StringVar(&opts.ChromePath, "chrome", opts.ChromePath, "chrome binary path")
	fs.IntVar(&opts.Jobs, "jobs", opts.Jobs, "parallel screenshot jobs")
	fs.StringVar(&opts.InputPath, "input", opts.InputPath, "markdown input path")
	fs.StringVar(&opts.FromDeckPath, "from-deck", opts.FromDeckPath, "saved deck layout json input path")
	fs.StringVar(&opts.ConfigPath, "config", opts.ConfigPath, "config file path")
	fs.StringVar(&opts.Theme, "theme", opts.Theme, "one-off deck theme override")
	fs.StringVar(&opts.Author, "author", opts.Author, "one-off cover author input (blank falls back to deck.author)")
	fs.StringVar(&opts.PromptExtra, "prompt-extra", opts.PromptExtra, "extra natural-language guidance for deck generation")
	fs.StringVar(&opts.AssetManifestPath, "asset-manifest", opts.AssetManifestPath, "poster asset manifest for list/article cover cards")
	fs.StringVar(&opts.CardManifestPath, "card-manifest", opts.CardManifestPath, "card article manifest json input path")
	fs.BoolVar(&opts.AutoPosters, "auto-posters", opts.AutoPosters, "automatically search poster candidates and hydrate cover cards")
	fs.StringVar(&posterSources, "poster-sources", posterSources, "comma-separated poster providers for --auto-posters")
	fs.BoolVar(&opts.PublishXHS, "publish-xhs", opts.PublishXHS, "publish generated PNG files to Xiaohongshu after render")
	fs.BoolVar(&opts.StopBeforeSubmit, "stop-before-submit", opts.StopBeforeSubmit, "prepare XHS editor then stop before final submit")
	fs.BoolVar(&opts.PrepareXHS, "prepare-xhs", opts.PrepareXHS, "generate Xiaohongshu publish metadata after render without publishing")
	fs.StringVar(&xhsTags, "xhs-tags", xhsTags, "comma-separated Xiaohongshu topics for auto publish")
	fs.StringVar(&opts.XHSContentMode, "xhs-content-mode", opts.XHSContentMode, "Xiaohongshu body content generation mode for auto publish")
	fs.StringVar(&opts.XHSMode, "xhs-mode", opts.XHSMode, "Xiaohongshu publish mode for auto publish")
	fs.StringVar(&opts.XHSVisibility, "xhs-visibility", opts.XHSVisibility, "Xiaohongshu visibility for auto publish")
	fs.StringVar(&opts.XHSScheduleAt, "xhs-schedule-at", opts.XHSScheduleAt, "Xiaohongshu schedule time for auto publish")
	fs.StringVar(&opts.XHSCollection, "collection", opts.XHSCollection, "Xiaohongshu collection name for auto publish")
	fs.BoolVar(&opts.XHSDeclareOriginal, "declare-original", opts.XHSDeclareOriginal, "declare original content for auto publish")
	fs.StringVar(&opts.XHSDeclarationType, "original-declaration-type", opts.XHSDeclarationType, "Xiaohongshu content declaration type for auto publish")
	fs.BoolVar(&opts.ImportPhotos, "import-photos", opts.ImportPhotos, "import generated PNG files into Apple Photos after export")
	fs.StringVar(&opts.ImportAlbum, "import-album", opts.ImportAlbum, "Apple Photos album name for imported PNG files")
	fs.DurationVar(&opts.ImportTimeout, "import-timeout", opts.ImportTimeout, "Apple Photos PNG import timeout")
	fs.BoolVar(&opts.Animated.Enabled, "animated", opts.Animated.Enabled, "enable animated enhancement output")
	fs.StringVar(&opts.Animated.Format, "animated-format", opts.Animated.Format, "animated format")
	fs.IntVar(&opts.Animated.DurationMS, "animated-duration", opts.Animated.DurationMS, "animated duration per page in milliseconds")
	fs.IntVar(&opts.Animated.FPS, "animated-fps", opts.Animated.FPS, "animated frames per second")
	fs.BoolVar(&opts.Live.Enabled, "live", opts.Live.Enabled, "enable experimental live package export")
	fs.StringVar(&opts.Live.PhotoFormat, "live-photo-format", opts.Live.PhotoFormat, "live cover photo format")
	fs.StringVar(&opts.Live.CoverFrame, "live-cover-frame", opts.Live.CoverFrame, "live cover frame strategy")
	fs.BoolVar(&opts.Live.Assemble, "live-assemble", opts.Live.Assemble, "assemble final Apple Live Photo artifacts with makelive")
	fs.StringVar(&opts.Live.OutputDir, "live-output-dir", opts.Live.OutputDir, "final Apple Live Photo output directory")
	fs.BoolVar(&opts.Live.ImportPhotos, "live-import-photos", opts.Live.ImportPhotos, "import assembled Live Photos into Apple Photos after export")
	fs.StringVar(&opts.Live.ImportAlbum, "live-import-album", opts.Live.ImportAlbum, "Apple Photos album name for imported Live Photos")
	fs.DurationVar(&opts.Live.ImportTimeout, "live-import-timeout", opts.Live.ImportTimeout, "Apple Photos import timeout")

	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected positional args: %s", strings.Join(fs.Args(), " "))
	}
	if opts.Jobs <= 0 {
		return Options{}, fmt.Errorf("jobs must be >= 1")
	}
	opts.XHSTags = splitCSV(xhsTags)
	opts.PosterSources = splitCSV(posterSources)
	hasInput := strings.TrimSpace(opts.InputPath) != ""
	hasFromDeck := strings.TrimSpace(opts.FromDeckPath) != ""
	if hasInput == hasFromDeck {
		return Options{}, fmt.Errorf("exactly one of --input or --from-deck is required\n\n%s", usageText())
	}
	if hasFromDeck && strings.TrimSpace(opts.PromptExtra) != "" {
		return Options{}, fmt.Errorf("--prompt-extra can only be used with --input\n\n%s", usageText())
	}
	if hasFromDeck && strings.TrimSpace(opts.CardManifestPath) != "" {
		return Options{}, fmt.Errorf("--card-manifest can only be used with --input\n\n%s", usageText())
	}
	if hasFromDeck && opts.PublishXHS {
		return Options{}, fmt.Errorf("--publish-xhs can only be used with --input\n\n%s", usageText())
	}
	if hasFromDeck && opts.PrepareXHS {
		return Options{}, fmt.Errorf("--prepare-xhs can only be used with --input\n\n%s", usageText())
	}
	if opts.PrepareXHS && opts.PublishXHS {
		return Options{}, fmt.Errorf("--prepare-xhs cannot be combined with --publish-xhs\n\n%s", usageText())
	}
	if hasFromDeck && opts.AutoPosters {
		return Options{}, fmt.Errorf("--auto-posters can only be used with --input\n\n%s", usageText())
	}
	if len(opts.PosterSources) > 0 && !opts.AutoPosters {
		return Options{}, fmt.Errorf("--poster-sources requires --auto-posters\n\n%s", usageText())
	}
	outChanged := false
	animatedEnabledChanged := false
	animatedFormatChanged := false
	animatedDurationChanged := false
	animatedFPSChanged := false
	importPhotosChanged := false
	importAlbumChanged := false
	importTimeoutChanged := false
	liveEnabledChanged := false
	livePhotoFormatChanged := false
	liveCoverFrameChanged := false
	liveAssembleChanged := false
	liveOutputDirChanged := false
	liveImportPhotosChanged := false
	liveImportAlbumChanged := false
	liveImportTimeoutChanged := false
	chromePathChanged := false
	xhsTagsChanged := false
	xhsModeChanged := false
	xhsVisibilityChanged := false
	xhsScheduleAtChanged := false
	xhsCollectionChanged := false
	xhsDeclareOriginalChanged := false
	xhsOriginalDeclarationTypeChanged := false
	xhsContentModeChanged := false
	stopBeforeSubmitChanged := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "out":
			outChanged = true
		case "chrome":
			chromePathChanged = true
		case "animated":
			animatedEnabledChanged = true
		case "animated-format":
			animatedFormatChanged = true
		case "animated-duration":
			animatedDurationChanged = true
		case "animated-fps":
			animatedFPSChanged = true
		case "import-photos":
			importPhotosChanged = true
		case "import-album":
			importAlbumChanged = true
		case "import-timeout":
			importTimeoutChanged = true
		case "live":
			liveEnabledChanged = true
		case "live-photo-format":
			livePhotoFormatChanged = true
		case "live-cover-frame":
			liveCoverFrameChanged = true
		case "live-assemble":
			liveAssembleChanged = true
		case "live-output-dir":
			liveOutputDirChanged = true
		case "live-import-photos":
			liveImportPhotosChanged = true
		case "live-import-album":
			liveImportAlbumChanged = true
		case "live-import-timeout":
			liveImportTimeoutChanged = true
		case "xhs-tags":
			xhsTagsChanged = true
		case "xhs-content-mode":
			xhsContentModeChanged = true
		case "xhs-mode":
			xhsModeChanged = true
		case "xhs-visibility":
			xhsVisibilityChanged = true
		case "xhs-schedule-at":
			xhsScheduleAtChanged = true
		case "collection":
			xhsCollectionChanged = true
		case "declare-original":
			xhsDeclareOriginalChanged = true
		case "original-declaration-type":
			xhsOriginalDeclarationTypeChanged = true
		case "stop-before-submit":
			stopBeforeSubmitChanged = true
		}
	})
	opts.OutDirChanged = outChanged
	opts.ChromePathChanged = chromePathChanged
	opts.AnimatedEnabledChanged = animatedEnabledChanged
	opts.AnimatedFormatChanged = animatedFormatChanged
	opts.AnimatedDurationChanged = animatedDurationChanged
	opts.AnimatedFPSChanged = animatedFPSChanged
	opts.ImportPhotosChanged = importPhotosChanged
	opts.ImportAlbumChanged = importAlbumChanged
	opts.ImportTimeoutChanged = importTimeoutChanged
	opts.LiveEnabledChanged = liveEnabledChanged
	opts.LivePhotoFormatChanged = livePhotoFormatChanged
	opts.LiveCoverFrameChanged = liveCoverFrameChanged
	opts.LiveAssembleChanged = liveAssembleChanged
	opts.LiveOutputDirChanged = liveOutputDirChanged
	opts.LiveImportPhotosChanged = liveImportPhotosChanged
	opts.LiveImportAlbumChanged = liveImportAlbumChanged
	opts.LiveImportTimeoutChanged = liveImportTimeoutChanged
	opts.XHSTagsChanged = xhsTagsChanged
	opts.XHSModeChanged = xhsModeChanged
	opts.XHSVisibilityChanged = xhsVisibilityChanged
	opts.XHSScheduleAtChanged = xhsScheduleAtChanged
	opts.XHSCollectionChanged = xhsCollectionChanged
	opts.XHSDeclareOriginalChanged = xhsDeclareOriginalChanged
	opts.XHSDeclarationTypeChanged = xhsOriginalDeclarationTypeChanged
	opts.XHSContentModeChanged = xhsContentModeChanged
	opts.StopBeforeSubmitChanged = stopBeforeSubmitChanged
	if opts.XHSTagsChanged && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--xhs-tags requires --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if (opts.XHSModeChanged || opts.XHSVisibilityChanged || opts.XHSScheduleAtChanged) && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--xhs-mode/--xhs-visibility/--xhs-schedule-at require --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if opts.XHSCollectionChanged && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--collection requires --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if opts.XHSDeclareOriginalChanged && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--declare-original requires --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if opts.XHSDeclarationTypeChanged && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--original-declaration-type requires --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if opts.XHSContentModeChanged && !opts.PublishXHS && !opts.PrepareXHS {
		return Options{}, fmt.Errorf("--xhs-content-mode requires --publish-xhs or --prepare-xhs\n\n%s", usageText())
	}
	if opts.StopBeforeSubmitChanged && !opts.PublishXHS {
		return Options{}, fmt.Errorf("--stop-before-submit requires --publish-xhs\n\n%s", usageText())
	}
	if opts.XHSModeChanged {
		mode, err := xhs.ValidateMode(opts.XHSMode)
		if err != nil {
			return Options{}, fmt.Errorf("--xhs-mode: %w\n\n%s", err, usageText())
		}
		opts.XHSMode = string(mode)
	}
	if opts.XHSVisibilityChanged {
		visibility, err := xhs.ValidateVisibility(opts.XHSVisibility)
		if err != nil {
			return Options{}, fmt.Errorf("--xhs-visibility: %w\n\n%s", err, usageText())
		}
		opts.XHSVisibility = string(visibility)
	}
	if opts.XHSContentModeChanged {
		mode, err := normalizeXHSContentMode(opts.XHSContentMode)
		if err != nil {
			return Options{}, fmt.Errorf("--xhs-content-mode: %w\n\n%s", err, usageText())
		}
		opts.XHSContentMode = mode
	}
	return opts, nil
}

type enrichPostersOptions struct {
	InputPath string
	OutPath   string
	Sources   []string
}

func parseEnrichPostersOptions(args []string) (enrichPostersOptions, error) {
	opts := enrichPostersOptions{OutPath: "posters.yaml"}
	var sources string
	fs := flag.NewFlagSet("mark2note enrich-posters", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.InputPath, "input", opts.InputPath, "markdown input path")
	fs.StringVar(&opts.OutPath, "out", opts.OutPath, "manifest output path")
	fs.StringVar(&sources, "poster-sources", sources, "comma-separated poster providers")
	if err := fs.Parse(args); err != nil {
		return enrichPostersOptions{}, err
	}
	if fs.NArg() > 0 {
		return enrichPostersOptions{}, fmt.Errorf("unexpected positional args: %s", strings.Join(fs.Args(), " "))
	}
	if strings.TrimSpace(opts.InputPath) == "" {
		return enrichPostersOptions{}, fmt.Errorf("--input is required\n\n%s", enrichPostersUsageText())
	}
	if strings.TrimSpace(opts.OutPath) == "" {
		return enrichPostersOptions{}, fmt.Errorf("--out is required\n\n%s", enrichPostersUsageText())
	}
	opts.Sources = splitCSV(sources)
	return opts, nil
}

func parseCaptureHTMLOptions(args []string) (Options, error) {
	opts := defaultOptions()
	opts.ConfigPath = ""
	fs := flag.NewFlagSet("mark2note capture-html", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.ChromePath, "chrome", opts.ChromePath, "chrome binary path")
	fs.IntVar(&opts.Jobs, "jobs", opts.Jobs, "parallel screenshot jobs")
	fs.StringVar(&opts.InputPath, "input", opts.InputPath, "html input path")
	fs.StringVar(&opts.ConfigPath, "config", opts.ConfigPath, "optional config file path for render.viewport")

	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if fs.NArg() > 0 {
		return Options{}, fmt.Errorf("unexpected positional args: %s", strings.Join(fs.Args(), " "))
	}
	if opts.Jobs <= 0 {
		return Options{}, fmt.Errorf("jobs must be >= 1")
	}
	if strings.TrimSpace(opts.InputPath) == "" {
		return Options{}, fmt.Errorf("--input is required\n\n%s", captureHTMLUsageText())
	}
	return opts, nil
}

type publishXHSCLIOptions struct {
	app.PublishOptions

	ConfigPath                     string
	MetaPath                       string
	ConfigPathChanged              bool
	AccountChanged                 bool
	HeadlessChanged                bool
	ChromePathChanged              bool
	ProfileDirChanged              bool
	ModeChanged                    bool
	VisibilityChanged              bool
	CollectionChanged              bool
	DeclareOriginalChanged         bool
	OriginalDeclarationTypeChanged bool
	AllowContentCopyChanged        bool
	MetaConflictFlags              []string
}

func parsePublishXHSOptions(args []string) (publishXHSCLIOptions, error) {
	opts := publishXHSCLIOptions{
		PublishOptions: app.PublishOptions{
			ChromePath: defaultOptions().ChromePath,
			Headless:   true,
			Mode:       string(xhs.PublishModeOnlySelf),
			Visibility: string(xhs.PublishVisibilityOnlySelf),
		},
		ConfigPath: defaultOptions().ConfigPath,
	}
	var tags string
	var images string
	var livePages string
	fs := flag.NewFlagSet("mark2note publish-xhs", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&opts.ConfigPath, "config", opts.ConfigPath, "config file path")
	fs.StringVar(&opts.MetaPath, "meta", opts.MetaPath, "xhs publish metadata file path")
	fs.StringVar(&opts.Account, "account", opts.Account, "publish account/profile target")
	fs.StringVar(&opts.Title, "title", opts.Title, "inline title text")
	fs.StringVar(&opts.TitleFile, "title-file", opts.TitleFile, "title file path")
	fs.StringVar(&opts.Content, "content", opts.Content, "inline content text")
	fs.StringVar(&opts.ContentFile, "content-file", opts.ContentFile, "content file path")
	fs.StringVar(&tags, "tags", tags, "comma-separated tags")
	fs.StringVar(&opts.Mode, "mode", opts.Mode, "publish timing mode")
	fs.StringVar(&opts.Visibility, "visibility", opts.Visibility, "publish visibility")
	fs.StringVar(&opts.ScheduleAt, "schedule-at", opts.ScheduleAt, "schedule time")
	fs.StringVar(&opts.Collection, "collection", opts.Collection, "Xiaohongshu collection name")
	fs.StringVar(&images, "images", images, "comma-separated image paths")
	fs.StringVar(&opts.LiveReportPath, "live-report", opts.LiveReportPath, "live delivery report path")
	fs.StringVar(&livePages, "live-pages", livePages, "ordered live page subset")
	fs.StringVar(&opts.ChromePath, "chrome", opts.ChromePath, "chrome binary path")
	fs.BoolVar(&opts.Headless, "headless", opts.Headless, "run browser automation headless")
	fs.StringVar(&opts.ProfileDir, "profile-dir", opts.ProfileDir, "browser profile directory")
	fs.BoolVar(&opts.DeclareOriginal, "declare-original", opts.DeclareOriginal, "declare original content before submit")
	fs.StringVar(&opts.OriginalDeclarationType, "original-declaration-type", opts.OriginalDeclarationType, "original declaration content type")
	fs.BoolVar(&opts.AllowContentCopy, "allow-content-copy", opts.AllowContentCopy, "leave allow content copy enabled")
	fs.BoolVar(&opts.StopBeforeSubmit, "stop-before-submit", opts.StopBeforeSubmit, "prepare editor then stop before final submit")

	if err := fs.Parse(args); err != nil {
		return publishXHSCLIOptions{}, err
	}
	if fs.NArg() > 0 {
		return publishXHSCLIOptions{}, fmt.Errorf("unexpected positional args: %s", strings.Join(fs.Args(), " "))
	}
	opts.Tags = splitCSV(tags)
	opts.ImagePaths = splitCSV(images)
	opts.LivePages = splitCSV(livePages)
	fs.Visit(func(f *flag.Flag) {
		if f.Name != "meta" && f.Name != "stop-before-submit" {
			opts.MetaConflictFlags = append(opts.MetaConflictFlags, "--"+f.Name)
		}
		switch f.Name {
		case "config":
			opts.ConfigPathChanged = true
		case "account":
			opts.AccountChanged = true
		case "headless":
			opts.HeadlessChanged = true
		case "chrome":
			opts.ChromePathChanged = true
		case "profile-dir":
			opts.ProfileDirChanged = true
		case "mode":
			opts.ModeChanged = true
		case "visibility":
			opts.VisibilityChanged = true
		case "collection":
			opts.CollectionChanged = true
		case "declare-original":
			opts.DeclareOriginalChanged = true
		case "original-declaration-type":
			opts.OriginalDeclarationTypeChanged = true
		case "allow-content-copy":
			opts.AllowContentCopyChanged = true
		}
	})
	return opts, nil
}

func loadPublishXHSConfig(path string, explicit bool) (*config.Config, error) {
	cfg, err := loadConfig(path)
	if err == nil {
		return cfg, nil
	}
	if !explicit && errors.Is(err, os.ErrNotExist) {
		return &config.Config{}, nil
	}
	return nil, fmt.Errorf("%w: %v", app.ErrLoadConfig, err)
}

func mergePublishXHSDefaults(cli publishXHSCLIOptions, cfg *config.Config) app.PublishOptions {
	opts := cli.PublishOptions
	defaults := cfg.XHS.Publish
	if !cli.AccountChanged && strings.TrimSpace(opts.Account) == "" {
		opts.Account = strings.TrimSpace(defaults.Account)
	}
	if !cli.HeadlessChanged && defaults.Headless != nil {
		opts.Headless = *defaults.Headless
	}
	if !cli.ChromePathChanged && strings.TrimSpace(defaults.BrowserPath) != "" {
		opts.ChromePath = strings.TrimSpace(defaults.BrowserPath)
	}
	if !cli.ProfileDirChanged && strings.TrimSpace(opts.ProfileDir) == "" {
		opts.ProfileDir = strings.TrimSpace(defaults.ProfileDir)
	}
	if !cli.ModeChanged && strings.TrimSpace(defaults.Mode) != "" {
		opts.Mode = strings.TrimSpace(defaults.Mode)
	}
	if !cli.VisibilityChanged && strings.TrimSpace(defaults.Visibility) != "" {
		opts.Visibility = strings.TrimSpace(defaults.Visibility)
	}
	if strings.TrimSpace(opts.Mode) == string(xhs.PublishModeSchedule) && strings.TrimSpace(opts.ScheduleAt) == "" && strings.TrimSpace(defaults.ScheduleAt) != "" {
		opts.ScheduleAt = strings.TrimSpace(defaults.ScheduleAt)
	}
	if !cli.CollectionChanged && strings.TrimSpace(opts.Collection) == "" {
		opts.Collection = strings.TrimSpace(defaults.Collection)
	}
	if !cli.DeclareOriginalChanged && defaults.DeclareOriginal != nil {
		opts.DeclareOriginal = *defaults.DeclareOriginal
	}
	if !cli.OriginalDeclarationTypeChanged && strings.TrimSpace(opts.OriginalDeclarationType) == "" {
		opts.OriginalDeclarationType = strings.TrimSpace(defaults.OriginalDeclarationType)
	}
	if !cli.AllowContentCopyChanged && defaults.AllowContentCopy != nil {
		opts.AllowContentCopy = *defaults.AllowContentCopy
	}
	if defaults.ChromeArgs != nil {
		opts.ChromeArgs = append([]string(nil), defaults.ChromeArgs...)
	}
	return opts
}

func validatePublishXHSOptions(opts app.PublishOptions) error {
	if _, err := xhs.ValidateVisibility(opts.Visibility); err != nil {
		return fmt.Errorf("--visibility: %w\n\n%s", err, publishXHSUsageText())
	}
	if _, err := xhs.ValidateOriginalDeclarationType(opts.OriginalDeclarationType); err != nil {
		return fmt.Errorf("--original-declaration-type: %w\n\n%s", err, publishXHSUsageText())
	}
	if strings.TrimSpace(opts.Account) == "" {
		return fmt.Errorf("--account is required\n\n%s", publishXHSUsageText())
	}
	if strings.TrimSpace(opts.Mode) == string(xhs.PublishModeSchedule) && strings.TrimSpace(opts.ScheduleAt) == "" {
		return fmt.Errorf("--mode schedule requires --schedule-at or xhs.publish.schedule_at\n\n%s", publishXHSUsageText())
	}
	if strings.TrimSpace(opts.Mode) != string(xhs.PublishModeSchedule) && strings.TrimSpace(opts.ScheduleAt) != "" {
		return fmt.Errorf("--schedule-at requires --mode schedule or xhs.publish.mode: schedule\n\n%s", publishXHSUsageText())
	}
	if len(opts.LivePages) > 0 && strings.TrimSpace(opts.LiveReportPath) == "" {
		return fmt.Errorf("--live-pages requires --live-report\n\n%s", publishXHSUsageText())
	}
	if !exactlyOne(strings.TrimSpace(opts.Title) != "", strings.TrimSpace(opts.TitleFile) != "") {
		return fmt.Errorf("exactly one of --title / --title-file is required\n\n%s", publishXHSUsageText())
	}
	hasContent := strings.TrimSpace(opts.Content) != "" || strings.TrimSpace(opts.ContentFile) != ""
	if len(opts.Tags) == 0 && !hasContent {
		return fmt.Errorf("exactly one of --content / --content-file is required\n\n%s", publishXHSUsageText())
	}
	if strings.TrimSpace(opts.Content) != "" && strings.TrimSpace(opts.ContentFile) != "" {
		return fmt.Errorf("exactly one of --content / --content-file is required\n\n%s", publishXHSUsageText())
	}
	if !exactlyOne(len(opts.ImagePaths) > 0, strings.TrimSpace(opts.LiveReportPath) != "") {
		return fmt.Errorf("exactly one media source is required: --images or --live-report\n\n%s", publishXHSUsageText())
	}
	if _, err := xhs.ValidateMode(opts.Mode); err != nil {
		return fmt.Errorf("%v\n\n%s", err, publishXHSUsageText())
	}
	return nil
}

var loadConfig = config.Load
var readFile = os.ReadFile
var nowFunc = time.Now
var buildDeckJSON = func(cfg *config.Config, markdown string) (string, error) {
	b := ai.Builder{}
	b.SetCommand(cfg.AI.Command, cfg.AI.Args)
	b.SetRetryDelays(cfg.AI.Retry.Delays)
	return b.BuildDeckJSON(markdown)
}

var buildPublishTopics = func(cfg *config.Config, markdown string, title string) ([]string, error) {
	b := ai.TopicBuilder{}
	b.SetCommand(cfg.AI.Command, ai.PublishGenerationArgs(cfg.AI.Command, cfg.AI.Args, cfg.XHS.Publish.GenerationModel, cfg.XHS.Publish.GenerationEffort))
	b.SetRetryDelays(cfg.AI.Retry.Delays)
	return b.BuildPublishTopics(markdown, title)
}

var buildPublishTitle = func(cfg *config.Config, markdown string, title string, maxRunes int) (string, error) {
	b := ai.TitleBuilder{}
	b.SetCommand(cfg.AI.Command, ai.PublishGenerationArgs(cfg.AI.Command, cfg.AI.Args, cfg.XHS.Publish.GenerationModel, cfg.XHS.Publish.GenerationEffort))
	b.SetRetryDelays(cfg.AI.Retry.Delays)
	return b.BuildPublishTitle(markdown, title, maxRunes)
}

var enrichPosterManifest = func(markdown string, sources []string) (poster.Manifest, poster.EnrichReport, error) {
	providers, err := poster.ProvidersForSources(sources, nil)
	if err != nil {
		return poster.Manifest{}, poster.EnrichReport{}, err
	}
	return poster.EnrichMarkdown(context.Background(), markdown, poster.EnrichOptions{Providers: providers})
}

func newPreviewService(opts Options) app.Service {
	return app.Service{
		LoadConfig:  loadConfig,
		ReadFile:    readFile,
		PromptExtra: opts.PromptExtra,
		NewRenderer: func(o app.Options) app.DeckRenderer {
			return buildRenderer(o)
		},
	}
}

var generatePreview = func(opts Options) (app.Result, error) {
	return newPreviewService(opts).GeneratePreview(opts)
}
var generateFromDeck = func(opts Options) (app.Result, error) {
	return newPreviewService(opts).GenerateFromDeck(opts)
}
var publishXHS = func(opts app.PublishOptions) (app.PublishResult, error) {
	svc := app.PublishService{
		ReadFile: readFile,
		Now:      nowFunc,
	}
	return svc.Publish(opts)
}

var captureHTML = func(opts Options) error {
	if strings.TrimSpace(opts.ConfigPath) != "" {
		cfg, err := loadConfig(opts.ConfigPath)
		if err != nil {
			return fmt.Errorf("load config: %w", err)
		}
		if opts.ViewportWidth == 0 {
			opts.ViewportWidth = cfg.Render.Viewport.Width
		}
		if opts.ViewportHeight == 0 {
			opts.ViewportHeight = cfg.Render.Viewport.Height
		}
	}
	return buildRenderer(opts).CaptureHTMLPath(absolutePath(opts.InputPath))
}

func buildRenderer(opts Options) render.Renderer {
	return render.Renderer{
		OutDir:         absolutePath(opts.OutDir),
		ChromePath:     opts.ChromePath,
		Jobs:           opts.Jobs,
		ViewportWidth:  opts.ViewportWidth,
		ViewportHeight: opts.ViewportHeight,
		ImportPhotos:   opts.ImportPhotos,
		ImportAlbum:    opts.ImportAlbum,
		ImportTimeout:  opts.ImportTimeout,
		Animated:       renderAnimatedOptions(opts.Animated),
		Live:           renderLiveOptions(opts.Live),
	}
}

func renderAnimatedOptions(opts app.AnimatedOptions) render.AnimatedOptions {
	return render.AnimatedOptions{
		Enabled:    opts.Enabled,
		Format:     opts.Format,
		DurationMS: opts.DurationMS,
		FPS:        opts.FPS,
	}
}

func renderLiveOptions(opts app.LiveOptions) render.LiveOptions {
	outputDir := opts.OutputDir
	if strings.TrimSpace(outputDir) != "" && !filepath.IsAbs(outputDir) {
		outputDir = absolutePath(outputDir)
	}
	return render.LiveOptions{
		Enabled:       opts.Enabled,
		PhotoFormat:   opts.PhotoFormat,
		CoverFrame:    opts.CoverFrame,
		Assemble:      opts.Assemble,
		OutputDir:     outputDir,
		ImportPhotos:  opts.ImportPhotos,
		ImportAlbum:   opts.ImportAlbum,
		ImportTimeout: opts.ImportTimeout,
	}
}

func absolutePath(path string) string {
	if !filepath.IsAbs(path) {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	return path
}

func buildAutoPublishXHSOptions(renderOpts Options, renderResult app.Result) (app.PublishOptions, error) {
	imagePaths := nonEmptyStrings(renderResult.ImagePaths)
	validateImagesDone := timing.Stage("cmd.buildAutoPublishXHSOptions.validate_images", timing.Field("images", len(imagePaths)))
	if len(imagePaths) == 0 {
		err := fmt.Errorf("no generated PNG files found")
		validateImagesDone(err)
		return app.PublishOptions{}, err
	}
	for _, imagePath := range imagePaths {
		if _, statErr := os.Stat(imagePath); statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				err := fmt.Errorf("generated PNG file not found: %s", imagePath)
				validateImagesDone(err)
				return app.PublishOptions{}, err
			}
			err := fmt.Errorf("generated PNG file unavailable: %s: %v", imagePath, statErr)
			validateImagesDone(err)
			return app.PublishOptions{}, err
		}
	}
	validateImagesDone(nil)

	readMarkdownDone := timing.Stage("cmd.buildAutoPublishXHSOptions.read_markdown")
	markdownBytes, err := readFile(renderOpts.InputPath)
	readMarkdownDone(err)
	if err != nil {
		return app.PublishOptions{}, fmt.Errorf("%w: %v", app.ErrReadMarkdown, err)
	}
	markdown := string(markdownBytes)
	electronicPickles := isElectronicPicklesMarkdown(markdown)
	title := xhs.MarkdownPublishTitle(markdown, renderOpts.InputPath)
	cliOpts := publishXHSCLIOptions{
		PublishOptions: app.PublishOptions{
			Title:      title,
			Mode:       string(xhs.PublishModeOnlySelf),
			Visibility: string(xhs.PublishVisibilityOnlySelf),
			ImagePaths: imagePaths,
			ChromePath: renderOpts.ChromePath,
			Headless:   true,
		},
		ConfigPath:        renderOpts.ConfigPath,
		ChromePathChanged: renderOpts.ChromePathChanged,
	}

	loadConfigDone := timing.Stage("cmd.buildAutoPublishXHSOptions.load_config")
	cfg, err := loadPublishXHSConfig(cliOpts.ConfigPath, true)
	loadConfigDone(err)
	if err != nil {
		return app.PublishOptions{}, err
	}

	generateTitleDone := timing.Stage("cmd.buildAutoPublishXHSOptions.generate_title")
	title, err = buildAutoPublishXHSTitle(*cfg, markdown, title)
	generateTitleDone(err)
	if err != nil {
		return app.PublishOptions{}, err
	}
	cliOpts.Title = title

	topicOverrides := append([]string(nil), renderOpts.XHSTags...)
	topicSource := "ai"
	if len(topicOverrides) > 0 {
		topicSource = "manual"
	} else if strings.TrimSpace(renderOpts.CardManifestPath) != "" {
		manifestData, readErr := readFile(renderOpts.CardManifestPath)
		if readErr != nil {
			return app.PublishOptions{}, fmt.Errorf("read XHS topics from card manifest: %w", readErr)
		}
		manifestTopics, topicErr := app.CardManifestXHSTopics(manifestData)
		if topicErr != nil {
			return app.PublishOptions{}, fmt.Errorf("read XHS topics from card manifest: %w", topicErr)
		}
		topicOverrides = xhs.NormalizePublishTopics(manifestTopics)
		if len(topicOverrides) > 0 {
			topicSource = "card-manifest"
		}
	}
	generateTopicsDone := timing.Stage("cmd.buildAutoPublishXHSOptions.generate_topics", timing.Field("source", topicSource))
	topics, err := buildAutoPublishXHSTopics(*cfg, markdown, title, topicOverrides)
	generateTopicsDone(err)
	if err != nil {
		return app.PublishOptions{}, err
	}
	cliOpts.Tags = topics

	buildContentDone := timing.Stage("cmd.buildAutoPublishXHSOptions.build_content", timing.Field("content_mode", renderOpts.XHSContentMode))
	content, err := buildAutoPublishXHSContent(renderOpts, renderResult)
	buildContentDone(err)
	if err != nil {
		return app.PublishOptions{}, fmt.Errorf("build xhs publish content: %w", err)
	}
	cliOpts.Content = content

	mergeDefaultsDone := timing.Stage("cmd.buildAutoPublishXHSOptions.merge_defaults")
	if renderOpts.XHSModeChanged {
		cliOpts.Mode = strings.TrimSpace(renderOpts.XHSMode)
		cliOpts.ModeChanged = true
	}
	if renderOpts.XHSVisibilityChanged {
		cliOpts.Visibility = strings.TrimSpace(renderOpts.XHSVisibility)
		cliOpts.VisibilityChanged = true
	}
	if renderOpts.XHSScheduleAtChanged {
		cliOpts.ScheduleAt = strings.TrimSpace(renderOpts.XHSScheduleAt)
	}
	if renderOpts.XHSCollectionChanged {
		cliOpts.Collection = strings.TrimSpace(renderOpts.XHSCollection)
		cliOpts.CollectionChanged = true
	}
	if renderOpts.XHSDeclareOriginalChanged {
		cliOpts.DeclareOriginal = renderOpts.XHSDeclareOriginal
		cliOpts.DeclareOriginalChanged = true
	}
	if renderOpts.XHSDeclarationTypeChanged {
		cliOpts.OriginalDeclarationType = strings.TrimSpace(renderOpts.XHSDeclarationType)
		cliOpts.OriginalDeclarationTypeChanged = true
	}
	if renderOpts.StopBeforeSubmitChanged {
		cliOpts.StopBeforeSubmit = renderOpts.StopBeforeSubmit
	}
	if electronicPickles && (!renderOpts.XHSDeclareOriginalChanged || renderOpts.XHSDeclareOriginal) {
		cliOpts.DeclareOriginal = true
		cliOpts.DeclareOriginalChanged = true
		cliOpts.OriginalDeclarationType = xhs.OriginalDeclarationTypeAIGenerated
		cliOpts.OriginalDeclarationTypeChanged = true
		cliOpts.AllowContentCopy = false
		cliOpts.AllowContentCopyChanged = true
	}
	publishOpts := mergePublishXHSDefaults(cliOpts, cfg)
	mergeDefaultsDone(nil)

	validateOptionsDone := timing.Stage("cmd.buildAutoPublishXHSOptions.validate_options")
	if err := validatePublishXHSOptions(publishOpts); err != nil {
		validateOptionsDone(err)
		return app.PublishOptions{}, err
	}
	validateOptionsDone(nil)
	return publishOpts, nil
}

func xhsTitleLength(title string) int {
	units := 0
	for _, r := range title {
		if r <= 127 {
			units++
			continue
		}
		units += 2
	}
	return (units + 1) / 2
}

func buildAutoPublishXHSTitle(cfg config.Config, markdown string, title string) (string, error) {
	title = xhs.NormalizePublishTitle(title)
	maxRunes := cfg.XHS.Publish.TitleGeneration.MaxRunes
	if maxRunes == 0 {
		maxRunes = config.DefaultXHSPublishTitleMaxRunes
	}
	if maxRunes < 0 {
		return "", fmt.Errorf("xhs publish title max_runes must be > 0")
	}
	if xhsTitleLength(title) <= maxRunes {
		return title, nil
	}
	if cfg.XHS.Publish.TitleGeneration.Enabled == nil || !*cfg.XHS.Publish.TitleGeneration.Enabled {
		return "", fmt.Errorf("xhs publish title exceeds %d characters; enable xhs.publish.title_generation.enabled or use a shorter Markdown title", maxRunes)
	}
	rewritten, err := buildPublishTitle(&cfg, markdown, title, maxRunes)
	if err != nil {
		return "", fmt.Errorf("generate xhs publish title: %w", err)
	}
	rewritten = xhs.NormalizePublishTitle(rewritten)
	if rewritten == "" {
		return "", fmt.Errorf("generate xhs publish title: empty title returned")
	}
	if xhsTitleLength(rewritten) > maxRunes {
		return "", fmt.Errorf("generate xhs publish title: title still exceeds %d characters", maxRunes)
	}
	return rewritten, nil
}

func buildAutoPublishXHSTopics(cfg config.Config, markdown string, title string, overrideTags []string) ([]string, error) {
	if len(overrideTags) > 0 {
		return xhs.NormalizePublishTopics(overrideTags), nil
	}
	if cfg.XHS.Publish.TopicGeneration.Enabled == nil || !*cfg.XHS.Publish.TopicGeneration.Enabled {
		return nil, fmt.Errorf("xhs publish topic generation is disabled; pass --xhs-tags or enable xhs.publish.topic_generation.enabled")
	}
	topics, err := buildPublishTopics(&cfg, markdown, title)
	if err != nil {
		return nil, fmt.Errorf("generate xhs publish topics: %w", err)
	}
	topics = xhs.NormalizePublishTopics(topics)
	if len(topics) == 0 {
		return nil, fmt.Errorf("generate xhs publish topics: no valid topics returned")
	}
	return topics, nil
}

func isElectronicPicklesMarkdown(markdown string) bool {
	return strings.Contains(markdown, "电子榨菜") && strings.Contains(markdown, "## 小红书卡片")
}

type xhsContentDeckFile struct {
	Pages []xhsContentDeckPage `json:"pages"`
}

type xhsContentDeckPage struct {
	Name    string `json:"name"`
	Variant string `json:"variant"`
	Content struct {
		Title string `json:"title"`
	} `json:"content"`
}

func buildAutoPublishXHSContent(renderOpts Options, renderResult app.Result) (string, error) {
	switch strings.TrimSpace(renderOpts.XHSContentMode) {
	case "", xhsContentModeNone:
		return "", nil
	case xhsContentModePageTitles:
		return buildXHSPublishContentFromDeck(filepath.Join(renderResult.OutDir, "deck.json"))
	default:
		return "", fmt.Errorf("unsupported xhs content mode %q", renderOpts.XHSContentMode)
	}
}

func buildXHSPublishContentFromDeck(deckPath string) (string, error) {
	data, err := os.ReadFile(deckPath)
	if err != nil {
		return "", err
	}
	var deck xhsContentDeckFile
	if err := json.Unmarshal(data, &deck); err != nil {
		return "", err
	}
	return formatXHSNumberedContent(xhsDeckPageTitlesForPublish(deck)), nil
}

func xhsDeckPageTitlesForPublish(deck xhsContentDeckFile) []string {
	titles := make([]string, 0, len(deck.Pages))
	for index, page := range deck.Pages {
		if isXHSCoverDeckPage(index, page) {
			continue
		}
		title := normalizeXHSPublishTitle(page.Content.Title)
		if title == "" {
			continue
		}
		titles = append(titles, title)
	}
	return titles
}

func normalizeXHSPublishTitle(title string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(title)), " ")
}

func isXHSCoverDeckPage(index int, page xhsContentDeckPage) bool {
	if strings.EqualFold(strings.TrimSpace(page.Variant), "cover") {
		return true
	}
	return index == 0 && strings.Contains(strings.ToLower(strings.TrimSpace(page.Name)), "cover")
}

func formatXHSNumberedContent(titles []string) string {
	if len(titles) == 0 {
		return ""
	}
	var b strings.Builder
	for index, title := range titles {
		if index > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(fmt.Sprintf("%d. %s", index+1, title))
	}
	return b.String()
}

type xhsPublishMeta struct {
	Title                   string   `json:"title"`
	Content                 string   `json:"content"`
	Tags                    []string `json:"tags"`
	Images                  []string `json:"images"`
	Account                 string   `json:"account"`
	Mode                    string   `json:"mode"`
	Visibility              string   `json:"visibility,omitempty"`
	ScheduleAt              string   `json:"schedule_at,omitempty"`
	Collection              string   `json:"collection,omitempty"`
	ChromePath              string   `json:"chrome_path"`
	Headless                bool     `json:"headless"`
	ProfileDir              string   `json:"profile_dir"`
	DeclareOriginal         bool     `json:"declare_original"`
	OriginalDeclarationType string   `json:"original_declaration_type,omitempty"`
	AllowContentCopy        bool     `json:"allow_content_copy"`
	InputPath               string   `json:"input_path"`
	ConfigPath              string   `json:"config_path"`
	GeneratedAt             string   `json:"generated_at"`
	ChromeArgs              []string `json:"chrome_args,omitempty"`
}

func xhsPublishMetaPath(renderResult app.Result) string {
	outDir := strings.TrimSpace(renderResult.OutDir)
	if outDir == "" {
		return ""
	}
	return filepath.Join(outDir, xhsPublishMetaFilename)
}

func writeAutoPublishXHSMeta(renderOpts Options, renderResult app.Result, publishOpts app.PublishOptions) error {
	metaPath := xhsPublishMetaPath(renderResult)
	if metaPath == "" {
		return nil
	}
	meta := xhsPublishMeta{
		Title:                   publishOpts.Title,
		Content:                 publishOpts.Content,
		Tags:                    publishOpts.Tags,
		Images:                  publishOpts.ImagePaths,
		Account:                 publishOpts.Account,
		Mode:                    publishOpts.Mode,
		Visibility:              publishOpts.Visibility,
		ScheduleAt:              publishOpts.ScheduleAt,
		Collection:              publishOpts.Collection,
		ChromePath:              publishOpts.ChromePath,
		Headless:                publishOpts.Headless,
		ProfileDir:              publishOpts.ProfileDir,
		DeclareOriginal:         publishOpts.DeclareOriginal,
		OriginalDeclarationType: publishOpts.OriginalDeclarationType,
		AllowContentCopy:        publishOpts.AllowContentCopy,
		InputPath:               renderOpts.InputPath,
		ConfigPath:              renderOpts.ConfigPath,
		GeneratedAt:             nowFunc().Format(time.RFC3339),
		ChromeArgs:              publishOpts.ChromeArgs,
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(metaPath, data, 0o644)
}

func readXHSPublishMeta(path string) (app.PublishOptions, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return app.PublishOptions{}, fmt.Errorf("--meta requires a file path")
	}
	data, err := os.ReadFile(trimmed)
	if err != nil {
		return app.PublishOptions{}, err
	}
	var meta xhsPublishMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return app.PublishOptions{}, err
	}
	return app.PublishOptions{
		Account:                 meta.Account,
		Title:                   meta.Title,
		Content:                 meta.Content,
		Tags:                    append([]string(nil), meta.Tags...),
		Mode:                    meta.Mode,
		Visibility:              meta.Visibility,
		ScheduleAt:              meta.ScheduleAt,
		Collection:              meta.Collection,
		ImagePaths:              append([]string(nil), meta.Images...),
		ChromePath:              meta.ChromePath,
		Headless:                meta.Headless,
		ProfileDir:              meta.ProfileDir,
		ChromeArgs:              append([]string(nil), meta.ChromeArgs...),
		DeclareOriginal:         meta.DeclareOriginal,
		OriginalDeclarationType: meta.OriginalDeclarationType,
		AllowContentCopy:        meta.AllowContentCopy,
	}, nil
}

func runPrepareXHS(renderOpts Options, renderResult app.Result, stdout io.Writer, stderr io.Writer) int {
	publishOpts, err := buildAutoPublishXHSOptions(renderOpts, renderResult)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrLoadConfig):
			fmt.Fprintf(stderr, "error loading config: %s\n", stripErrorPrefixes(err, app.ErrLoadConfig))
		case errors.Is(err, app.ErrReadMarkdown):
			fmt.Fprintf(stderr, "error reading markdown for xhs publish: %s\n", stripErrorPrefixes(err, app.ErrReadMarkdown))
		default:
			fmt.Fprintf(stderr, "prepare xhs failed: %v\n", err)
		}
		return 1
	}
	if err := writeAutoPublishXHSMeta(renderOpts, renderResult, publishOpts); err != nil {
		fmt.Fprintf(stderr, "prepare xhs failed: write xhs publish metadata: %v\n", err)
		return 1
	}
	if metaPath := xhsPublishMetaPath(renderResult); metaPath != "" {
		fmt.Fprintf(stdout, "xhs publish metadata: %s\n", metaPath)
	}
	return 0
}

func runAutoPublishXHS(renderOpts Options, renderResult app.Result, stdout io.Writer, stderr io.Writer) int {
	buildDone := timing.Stage("cmd.runAutoPublishXHS.build_options", timing.Field("images", len(renderResult.ImagePaths)))
	publishOpts, err := buildAutoPublishXHSOptions(renderOpts, renderResult)
	buildDone(err)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrLoadConfig):
			fmt.Fprintf(stderr, "error loading config: %s\n", stripErrorPrefixes(err, app.ErrLoadConfig))
		case errors.Is(err, app.ErrReadMarkdown):
			fmt.Fprintf(stderr, "error reading markdown for xhs publish: %s\n", stripErrorPrefixes(err, app.ErrReadMarkdown))
		default:
			fmt.Fprintf(stderr, "auto publish xhs failed: %v\n", err)
		}
		return 1
	}
	if err := writeAutoPublishXHSMeta(renderOpts, renderResult, publishOpts); err != nil {
		fmt.Fprintf(stderr, "auto publish xhs failed: write xhs publish metadata: %v\n", err)
		return 1
	}
	publishDone := timing.Stage("cmd.runAutoPublishXHS.publish", timing.Field("images", len(publishOpts.ImagePaths)), timing.Field("mode", publishOpts.Mode))
	result, err := publishXHS(publishOpts)
	publishDone(err)
	if err != nil {
		printPublishXHSError(stderr, err)
		return 1
	}
	return printPublishXHSResult(stdout, result)
}

func nonEmptyStrings(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func run(args []string, stdout io.Writer, stderr io.Writer) (code int) {
	if len(args) > 0 {
		switch args[0] {
		case "capture-html":
			return runCaptureHTML(args[1:], stdout, stderr)
		case "enrich-posters":
			return runEnrichPosters(args[1:], stdout, stderr)
		case "validate-card-manifest":
			return runValidateCardManifest(args[1:], stdout, stderr)
		case "publish-xhs":
			return runPublishXHS(args[1:], stdout, stderr)
		}
	}
	if isHelpRequest(args) {
		fmt.Fprintln(stdout, usageText())
		return 0
	}

	opts, err := parseOptions(args)
	if err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, usageText())
			return 0
		}
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}

	done := timing.Stage("cmd.run")
	defer func() {
		var err error
		if code != 0 {
			err = errors.New("exit_nonzero")
		}
		done(err)
	}()

	generate := generatePreview
	if strings.TrimSpace(opts.FromDeckPath) != "" {
		generate = generateFromDeck
	}
	result, err := generate(opts)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrLoadConfig):
			fmt.Fprintf(stderr, "error loading config: %s\n", stripErrorPrefixes(err, app.ErrLoadConfig))
		case errors.Is(err, app.ErrReadMarkdown):
			fmt.Fprintf(stderr, "error reading markdown: %s\n", stripErrorPrefixes(err, app.ErrReadMarkdown))
		case errors.Is(err, app.ErrReadDeck):
			fmt.Fprintf(stderr, "error reading deck: %s\n", stripErrorPrefixes(err, app.ErrReadDeck))
		case errors.Is(err, app.ErrReadRenderMeta):
			fmt.Fprintf(stderr, "error reading render meta: %s\n", stripErrorPrefixes(err, app.ErrReadRenderMeta))
		case errors.Is(err, app.ErrReadPosterManifest):
			fmt.Fprintf(stderr, "error reading poster manifest: %s\n", stripErrorPrefixes(err, app.ErrReadPosterManifest))
		case errors.Is(err, app.ErrEnrichPosters):
			fmt.Fprintf(stderr, "error enriching posters: %s\n", stripErrorPrefixes(err, app.ErrEnrichPosters))
		case errors.Is(err, app.ErrBuildDeckJSON):
			fmt.Fprintf(stderr, "error building deck json: %s\n", stripErrorPrefixes(err, app.ErrBuildDeckJSON))
		default:
			fmt.Fprintf(stderr, "render preview failed: %s\n", stripErrorPrefixes(err, app.ErrParseDeck, app.ErrRenderPreview))
		}
		if result.ImportReportPath != "" {
			fmt.Fprintf(stderr, "photos import report: %s\n", result.ImportReportPath)
		}
		if result.DeliveryReportPath != "" {
			fmt.Fprintf(stderr, "live delivery report: %s\n", result.DeliveryReportPath)
		}
		return 1
	}

	fmt.Fprintf(stdout, "generated %d preview pages\n", result.PageCount)
	if result.ImportReport != nil {
		fmt.Fprintf(stdout, "photos import: %s (%s)\n", result.ImportReport.Status, result.ImportReport.Message)
		if result.ImportReportPath != "" {
			fmt.Fprintf(stdout, "photos import report: %s\n", result.ImportReportPath)
		}
	}
	if result.DeliveryReport != nil {
		fmt.Fprintf(stdout, "live delivery: %s (%s)\n", result.DeliveryReport.Status, result.DeliveryReport.Message)
		if result.DeliveryReportPath != "" {
			fmt.Fprintf(stdout, "live delivery report: %s\n", result.DeliveryReportPath)
		}
	}
	for _, warning := range result.Warnings {
		fmt.Fprintln(stderr, warning)
	}
	if opts.PrepareXHS {
		return runPrepareXHS(opts, result, stdout, stderr)
	}
	if opts.PublishXHS {
		return runAutoPublishXHS(opts, result, stdout, stderr)
	}
	return 0
}

func runEnrichPosters(args []string, stdout io.Writer, stderr io.Writer) int {
	opts, err := parseEnrichPostersOptions(args)
	if err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, enrichPostersUsageText())
			return 0
		}
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}
	content, err := readFile(opts.InputPath)
	if err != nil {
		fmt.Fprintf(stderr, "error reading markdown: %v\n", err)
		return 1
	}
	manifest, report, err := enrichPosterManifest(string(content), opts.Sources)
	if err != nil {
		fmt.Fprintf(stderr, "enrich posters failed: %v\n", err)
		return 1
	}
	data, err := yaml.Marshal(manifest)
	if err != nil {
		fmt.Fprintf(stderr, "write poster manifest failed: marshal manifest: %v\n", err)
		return 1
	}
	outPath := strings.TrimSpace(opts.OutPath)
	outDir := filepath.Dir(outPath)
	if outDir != "" && outDir != "." {
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			fmt.Fprintf(stderr, "write poster manifest failed: create output dir: %v\n", err)
			return 1
		}
	}
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		fmt.Fprintf(stderr, "write poster manifest failed: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "wrote poster manifest: %s\n", outPath)
	fmt.Fprintf(stdout, "poster titles: %d, candidates: %d\n", len(report.Titles), len(manifest.Posters))
	for _, warning := range report.Warnings {
		fmt.Fprintf(stderr, "poster warning: %s\n", warning)
	}
	for _, missing := range report.Missing {
		fmt.Fprintf(stderr, "poster missing: %s\n", missing)
	}
	return 0
}

func runCaptureHTML(args []string, stdout io.Writer, stderr io.Writer) int {
	opts, err := parseCaptureHTMLOptions(args)
	if err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, captureHTMLUsageText())
			return 0
		}
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}
	if err := captureHTML(opts); err != nil {
		fmt.Fprintf(stderr, "capture html failed: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "captured html to png")
	return 0
}

func printPublishXHSError(stderr io.Writer, err error) {
	switch {
	case errors.Is(err, xhs.ErrNotLoggedIn):
		fmt.Fprintln(stderr, "not logged in to Xiaohongshu creator center; open the Chrome profile and complete QR login")
	case errors.Is(err, xhs.ErrUploadInputMissing):
		fmt.Fprintf(stderr, "publish xhs failed: upload input not found; the Xiaohongshu session may be expired, blocked by login/verification, or not on the image publish page. Open the configured Chrome profile, complete login or verification, then retry. detail: %s\n", stripErrorPrefixes(err, app.ErrPublishExecute, xhs.ErrUploadFailed, xhs.ErrUploadInputMissing))
	case errors.Is(err, xhs.ErrLiveBridgeFailed), errors.Is(err, xhs.ErrLiveBridgePermissionDenied), errors.Is(err, xhs.ErrPhotosLookupFailed), errors.Is(err, xhs.ErrLivePublishUnsupported):
		fmt.Fprintf(stderr, "live attach failed: %s\n", stripErrorPrefixes(err, app.ErrPublishExecute))
	case errors.Is(err, app.ErrPublishRequestInvalid):
		fmt.Fprintf(stderr, "invalid publish request: %s\n", stripErrorPrefixes(err, app.ErrPublishRequestInvalid))
	case errors.Is(err, app.ErrPublishReadInput):
		fmt.Fprintf(stderr, "error reading publish input: %s\n", stripErrorPrefixes(err, app.ErrPublishReadInput))
	default:
		fmt.Fprintf(stderr, "publish xhs failed: %s\n", stripErrorPrefixes(err, app.ErrPublishExecute))
	}
}

func printPublishXHSResult(stdout io.Writer, result app.PublishResult) int {
	for _, warning := range nonEmptyStrings(result.Result.Warnings) {
		fmt.Fprintf(stdout, "xhs publish warning: %s\n", strings.Join(strings.Fields(warning), " "))
	}
	if result.Result.StoppedBeforeSubmit {
		fmt.Fprintln(stdout, "xiaohongshu publish prepared; stopped before submit")
		fmt.Fprintf(stdout, "account: %s\n", result.Request.Account)
		fmt.Fprintf(stdout, "mode: %s\n", result.Request.Mode)
		fmt.Fprintf(stdout, "visibility: %s\n", result.Request.Visibility)
		fmt.Fprintf(stdout, "media: %s\n", result.Result.MediaKind)
		if result.Request.ScheduleTime != nil {
			fmt.Fprintf(stdout, "schedule at: %s\n", result.Request.ScheduleTime.In(xhsShanghaiLocation()).Format("2006-01-02 15:04:05"))
		}
		return 0
	}
	if result.Result.OnlySelfPublished {
		fmt.Fprintln(stdout, "xiaohongshu immediate publish submitted")
		fmt.Fprintf(stdout, "account: %s\n", result.Request.Account)
		mode := result.Request.Mode
		if mode == "" {
			mode = result.Result.Mode
		}
		if mode != "" {
			fmt.Fprintf(stdout, "mode: %s\n", mode)
		}
		if result.Request.Visibility != "" {
			fmt.Fprintf(stdout, "visibility: %s\n", result.Request.Visibility)
		}
		fmt.Fprintf(stdout, "media: %s\n", result.Result.MediaKind)
		if result.Result.AttachedCount > 0 {
			fmt.Fprintf(stdout, "attached: %d\n", result.Result.AttachedCount)
		}
		if len(result.Result.AttachedItems) > 0 {
			fmt.Fprintf(stdout, "items: %s\n", strings.Join(result.Result.AttachedItems, ","))
		}
		return 0
	}
	if result.Result.Mode == xhs.PublishModeSchedule && result.Result.ScheduleTime != nil {
		fmt.Fprintln(stdout, "xiaohongshu scheduled publish submitted")
		fmt.Fprintf(stdout, "account: %s\n", result.Request.Account)
		fmt.Fprintf(stdout, "at: %s\n", result.Result.ScheduleTime.In(xhsShanghaiLocation()).Format("2006-01-02 15:04:05"))
		fmt.Fprintf(stdout, "media: %s\n", result.Result.MediaKind)
		if result.Result.AttachedCount > 0 {
			fmt.Fprintf(stdout, "attached: %d\n", result.Result.AttachedCount)
		}
		if len(result.Result.AttachedItems) > 0 {
			fmt.Fprintf(stdout, "items: %s\n", strings.Join(result.Result.AttachedItems, ","))
		}
		return 0
	}
	fmt.Fprintf(stdout, "xhs publish queued for %s (%s)\n", result.Request.Account, result.Request.Mode)
	if result.Request.ScheduleTime != nil {
		fmt.Fprintf(stdout, "schedule at: %s\n", result.Request.ScheduleTime.In(xhsShanghaiLocation()).Format("2006-01-02 15:04:05"))
	}
	return 0
}

func runPublishXHS(args []string, stdout io.Writer, stderr io.Writer) int {
	cliOpts, err := parsePublishXHSOptions(args)
	if err != nil {
		if err == flag.ErrHelp {
			fmt.Fprintln(stdout, publishXHSUsageText())
			return 0
		}
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}
	if strings.TrimSpace(cliOpts.MetaPath) != "" {
		if len(cliOpts.MetaConflictFlags) > 0 {
			fmt.Fprintf(stderr, "error parsing flags: --meta cannot be combined with manual publish fields: %s\n", strings.Join(cliOpts.MetaConflictFlags, ", "))
			return 1
		}
		metaDone := timing.Stage("cmd.runPublishXHS.read_metadata")
		opts, err := readXHSPublishMeta(cliOpts.MetaPath)
		metaDone(err)
		if err != nil {
			fmt.Fprintf(stderr, "error reading xhs publish metadata: %v\n", err)
			return 1
		}
		opts.StopBeforeSubmit = cliOpts.StopBeforeSubmit
		if strings.TrimSpace(opts.Title) == "" {
			fmt.Fprintln(stderr, "error validating xhs publish metadata: metadata title is required")
			return 1
		}
		if err := validatePublishXHSOptions(opts); err != nil {
			fmt.Fprintf(stderr, "error validating xhs publish metadata: %v\n", err)
			return 1
		}
		publishDone := timing.Stage("cmd.runPublishXHS.publish_metadata", timing.Field("images", len(opts.ImagePaths)), timing.Field("mode", opts.Mode))
		result, err := publishXHS(opts)
		publishDone(err)
		if err != nil {
			printPublishXHSError(stderr, err)
			return 1
		}
		return printPublishXHSResult(stdout, result)
	}
	cfg, err := loadPublishXHSConfig(cliOpts.ConfigPath, cliOpts.ConfigPathChanged)
	if err != nil {
		fmt.Fprintf(stderr, "error loading config: %s\n", stripErrorPrefixes(err, app.ErrLoadConfig))
		return 1
	}
	opts := mergePublishXHSDefaults(cliOpts, cfg)
	if err := validatePublishXHSOptions(opts); err != nil {
		fmt.Fprintf(stderr, "error parsing flags: %v\n", err)
		return 1
	}
	publishDone := timing.Stage("cmd.runPublishXHS.publish", timing.Field("images", len(opts.ImagePaths)), timing.Field("mode", opts.Mode))
	result, err := publishXHS(opts)
	publishDone(err)
	if err != nil {
		printPublishXHSError(stderr, err)
		return 1
	}
	return printPublishXHSResult(stdout, result)
}

func splitCSV(input string) []string {
	if strings.TrimSpace(input) == "" {
		return nil
	}
	parts := strings.Split(input, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		result = append(result, trimmed)
	}
	return result
}

func exactlyOne(values ...bool) bool {
	count := 0
	for _, value := range values {
		if value {
			count++
		}
	}
	return count == 1
}

func xhsShanghaiLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("Asia/Shanghai", 8*60*60)
	}
	return loc
}

func stripErrorPrefixes(err error, sentinels ...error) string {
	message := err.Error()
	for _, sentinel := range sentinels {
		prefix := sentinel.Error() + ": "
		message = strings.TrimPrefix(message, prefix)
	}
	message = strings.TrimPrefix(message, "parse deck: ")
	return message
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
