package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"github.com/Bojanni050/cortexiq/internal/capture"
	"github.com/urfave/cli/v3"
)

// hookRunCmd is the entry point the agent client calls on a hook event. For
// claude-code it starts a background transcript sweep; for vibe it dispatches
// on the hook event name in the payload. Both always succeed, so a memory
// problem can never block or fail a turn.
func hookRunCmd(ctx context.Context, cmd *cli.Command) error {
	if cmd != nil && cmd.String("client") == "vibe" {
		return vibeHookRunCmd(ctx, cmd)
	}
	if cmd != nil && cmd.String("client") == "opencode" {
		return opencodeHookRunCmd(ctx, cmd)
	}
	in, ok, perr := capture.ReadHookInput(os.Stdin)
	if perr != nil {
		// An unreadable payload means this hook never captures: leave a trace.
		if dir, derr := capture.Dir(); derr == nil {
			capture.Log(dir, "fout=hook-payload onleesbaar: "+perr.Error())
		}
		return nil
	}
	if !ok {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	child := exec.Command(exe, "hook", "sweep",
		"--transcript", in.TranscriptPath, "--session", in.SessionID, "--cwd", in.Cwd)
	child.Stdin, child.Stdout, child.Stderr = nil, nil, nil
	detach(child)
	if err := child.Start(); err != nil {
		if dir, derr := capture.Dir(); derr == nil {
			capture.Log(dir, "fout=start sweep: "+err.Error())
		}
	} else {
		_ = child.Process.Release()
	}
	if in.HookEventName == "SessionStart" {
		injectContext(in, os.Stdout)
	}
	return nil
}

// injectTimeout bounds the one synchronous thing a hook does: asking the server
// for what to add to a new session. Past it the session starts without.
const injectTimeout = 4 * time.Second

// injectContext writes the SessionStart answer that adds memory to the session,
// or nothing. Like the rest of the hook it fails open: a missing config, a
// project that is not allowed, an unreachable server or an empty memory all end
// in silence, never in an error or a delay beyond injectTimeout.
func injectContext(in capture.HookInput, w io.Writer) {
	if in.Source != "startup" && in.Source != "compact" {
		return
	}
	dir, err := capture.Dir()
	if err != nil {
		return
	}
	cfg, err := capture.LoadConfig(dir)
	if err != nil || !cfg.Enabled || !capture.Allowed(in.Cwd, cfg) || !capture.InjectEnabled(cfg) {
		return
	}
	url, token, err := capture.APISettings(cfg)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), injectTimeout)
	defer cancel()
	client := &capture.Client{BaseURL: url, Token: token, HTTP: &http.Client{Timeout: injectTimeout}}
	text := capture.BuildInjection(ctx, client, capture.InjectInput{Source: in.Source, Session: in.SessionID, Cwd: in.Cwd})
	if text == "" {
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName":     "SessionStart",
		"additionalContext": text,
	}})
}

// hookSweepCmd reads one transcript and sends what the server has not seen.
func hookSweepCmd(ctx context.Context, cmd *cli.Command) error {
	dir, err := capture.Dir()
	if err != nil {
		return err
	}
	opts := capture.SweepOptions{
		Dir:        dir,
		Transcript: cmd.String("transcript"),
		Session:    cmd.String("session"),
		Cwd:        cmd.String("cwd"),
	}
	if cmd.Bool("dry-run") {
		opts.DryRun = os.Stdout
	} else {
		cfg, err := capture.LoadConfig(dir)
		if err != nil {
			capture.Log(dir, "fout="+err.Error())
			return nil
		}
		// Settings are only needed when there is something to send.
		if cfg.Enabled && capture.Allowed(opts.Cwd, cfg) {
			url, token, err := capture.APISettings(cfg)
			if err != nil {
				capture.Log(dir, "fout="+err.Error())
				return nil
			}
			opts.Poster = &capture.Client{BaseURL: url, Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
		}
	}
	// A sweep is a background job: whatever goes wrong is logged, not returned.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if _, err := capture.Sweep(ctx, opts); err != nil {
		capture.Log(dir, "fout="+err.Error())
		if cmd.Bool("dry-run") {
			return err
		}
	}
	return nil
}

// hookSweepVibeCmd reads every Vibe desktop session store once and sends the
// turns the server has not stored yet. The desktop app does not fire the
// pre_agent/post_agent hooks reliably, so this reads its session files
// directly instead of depending on hooks.
func hookSweepVibeCmd(ctx context.Context, cmd *cli.Command) error {
	dir, err := capture.Dir()
	if err != nil {
		return err
	}
	opts := capture.VibeDesktopSweepOptions{
		Dir:  dir,
		Root: cmd.String("root"),
	}
	if cmd.Bool("dry-run") {
		opts.DryRun = os.Stdout
	} else {
		cfg, err := capture.LoadConfig(dir)
		if err != nil {
			capture.Log(dir, "fout="+err.Error())
			return nil
		}
		if cfg.Enabled {
			url, token, err := capture.APISettings(cfg)
			if err != nil {
				capture.Log(dir, "fout="+err.Error())
				return nil
			}
			opts.Poster = &capture.Client{BaseURL: url, Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stored, failed, err := capture.SweepVibeDesktop(ctx, opts)
	if err != nil {
		capture.Log(dir, "fout="+err.Error())
		if cmd.Bool("dry-run") {
			return err
		}
		return nil
	}
	fmt.Printf("vibe-desktop sweep: opgeslagen=%d mislukt=%d\n", stored, failed)
	return nil
}

// hookSeedGitCmd stores a repository's commit messages as episodes. It is
// incremental: commits that were sent before are skipped.
func hookSeedGitCmd(ctx context.Context, cmd *cli.Command) error {
	dir, err := capture.Dir()
	if err != nil {
		return err
	}
	cwd := cmd.String("cwd")
	if cwd == "" {
		cwd, err = os.Getwd()
		if err != nil {
			return err
		}
	}
	opts := capture.GitSeedOptions{
		Dir:   dir,
		Cwd:   cwd,
		Limit: cmd.Int("limit"),
	}
	if cmd.Bool("dry-run") {
		opts.DryRun = os.Stdout
	} else {
		cfg, err := capture.LoadConfig(dir)
		if err != nil {
			capture.Log(dir, "fout="+err.Error())
			return nil
		}
		if cfg.Enabled {
			url, token, err := capture.APISettings(cfg)
			if err != nil {
				capture.Log(dir, "fout="+err.Error())
				return nil
			}
			opts.Poster = &capture.Client{BaseURL: url, Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stored, failed, err := capture.SeedGitLog(ctx, opts)
	if err != nil {
		if cmd.Bool("dry-run") {
			return err
		}
		capture.Log(dir, "fout="+err.Error())
		fmt.Printf("git-seed: %v\n", err)
		return nil
	}
	fmt.Printf("git-seed: opgeslagen=%d mislukt=%d\n", stored, failed)
	return nil
}

// hookInstallCmd and hookUninstallCmd edit the client's settings file.
func hookInstallCmd(_ context.Context, cmd *cli.Command) error {
	client := cmd.Args().First()
	if client == "vibe" {
		return hookInstallVibeCmd(cmd)
	}
	if client == "opencode" {
		return hookInstallOpenCodeCmd(cmd)
	}
	if client != "claude-code" {
		return fmt.Errorf("unknown client %q (known: claude-code, vibe, opencode)", client)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	path, err := claudeSettingsPath(cmd.String("settings"))
	if err != nil {
		return err
	}
	report, err := installClaudeHooks(path, hookCommand(exe), cmd.Bool("dry-run"))
	if err != nil {
		return err
	}
	fmt.Println(report)
	dir, err := capture.Dir()
	if err != nil {
		return err
	}
	cfg, err := capture.LoadConfig(dir)
	if err != nil {
		return err
	}
	if !cmd.Bool("dry-run") {
		changed := false
		if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
			cfg = capture.Config{Enabled: true, Since: time.Now().UTC().Format(time.RFC3339)}
			changed = true
		}
		for _, a := range cmd.StringSlice("allow") {
			if !slices.Contains(cfg.Allow, a) {
				cfg.Allow = append(cfg.Allow, a)
				changed = true
			}
		}
		if changed {
			if err := capture.SaveConfig(dir, cfg); err != nil {
				return err
			}
		}
	}
	if len(cfg.Allow) == 0 && len(cmd.StringSlice("allow")) == 0 {
		fmt.Printf("\nNothing is captured yet: no project is allowed. Add one with --allow <folder>\n"+
			"or edit %s.\n", filepath.Join(dir, "config.json"))
	}
	return nil
}

func hookUninstallCmd(_ context.Context, cmd *cli.Command) error {
	if c := cmd.Args().First(); c == "vibe" {
		return hookUninstallVibeCmd(cmd)
	} else if c == "opencode" {
		return hookUninstallOpenCodeCmd(cmd)
	} else if c != "claude-code" {
		return fmt.Errorf("unknown client %q (known: claude-code, vibe, opencode)", c)
	}
	path, err := claudeSettingsPath(cmd.String("settings"))
	if err != nil {
		return err
	}
	report, err := uninstallClaudeHooks(path, cmd.Bool("dry-run"))
	if err != nil {
		return err
	}
	fmt.Println(report)
	return nil
}

// hookAPIClient builds a capture.Client from the config, or returns false
// when the API settings are missing. Shared by the per-turn clients (vibe,
// opencode). Failures here are silent by design.
func hookAPIClient(cfg capture.Config, timeout time.Duration) (*capture.Client, bool) {
	url, token, err := capture.APISettings(cfg)
	if err != nil {
		return nil, false
	}
	return &capture.Client{
		BaseURL: url,
		Token:   token,
		HTTP:    &http.Client{Timeout: timeout},
	}, true
}

// hookPostEpisode sends one episode and logs what the server actually did.
// A non-2xx answer and a skipped write are both visible in the log; neither
// returns an error, because the hook contract is fail-open.
func hookPostEpisode(ctx context.Context, client *capture.Client, ep capture.Episode, tag string) {
	r, err := capture.PostEpisode(ctx, client, ep)
	if err != nil {
		logCaptureHook("fout=post episode" + tag + ": " + err.Error())
		return
	}
	switch {
	case !r.OK:
		logCaptureHook(fmt.Sprintf("fout=post episode%s status=%d key=%s err=%s", tag, r.Status, ep.ExternalKey, r.Err))
	case r.Skipped:
		logCaptureHook("overgeslagen" + tag + " key=" + ep.ExternalKey + " reden=" + r.Reason)
	default:
		logCaptureHook("opgeslagen" + tag + " key=" + ep.ExternalKey + " ns=" + ep.Namespace)
	}
}

// logCaptureHook writes a diagnostic to the capture log. Hook failures are
// logged, never returned: the hook contract is fail-open.
func logCaptureHook(msg string) {
	dir, err := capture.Dir()
	if err != nil {
		return
	}
	capture.Log(dir, msg)
}

// ensureCaptureConfig turns capture on and records which projects may be
// stored. A project-level install (global=false) adds its own dir to the
// allow list; allowAll opts into capturing everything; allows are extra
// roots. It returns the allow-list size and whether allowAll is on, so the
// caller can warn when nothing will be captured. Failures are silent: the
// hooks fail open without a config too.
func ensureCaptureConfig(dir string, global, allowAll bool, allows []string) (allowCount int, capturedAll bool) {
	capDir, err := capture.Dir()
	if err != nil {
		return 0, false
	}
	cfg, err := capture.LoadConfig(capDir)
	if err != nil {
		return 0, false
	}
	changed := false
	if !cfg.Enabled {
		cfg.Enabled = true
		changed = true
	}
	if allowAll && !cfg.AllowAll {
		cfg.AllowAll = true
		changed = true
	}
	if !global && dir != "" && !slices.Contains(cfg.Allow, dir) {
		cfg.Allow = append(cfg.Allow, dir)
		changed = true
	}
	for _, a := range allows {
		if !slices.Contains(cfg.Allow, a) {
			cfg.Allow = append(cfg.Allow, a)
			changed = true
		}
	}
	if changed {
		if err := capture.SaveConfig(capDir, cfg); err == nil {
			fmt.Printf("Capture config updated in %s\n", filepath.Join(capDir, "config.json"))
		}
	}
	return len(cfg.Allow), cfg.AllowAll
}
