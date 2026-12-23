package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Bojanni050/cortexiq/internal/capture"
	"github.com/urfave/cli/v3"
)

// vibeHookRunCmd is the entry point Vibe calls for every hook type. It reads
// the payload from stdin, dispatches on hook_event_name, and always exits 0:
// a memory problem must never block or fail a turn. The only synchronous work
// is memory injection at pre_agent and session_start, bounded by a timeout.
func vibeHookRunCmd(_ context.Context, _ *cli.Command) error {
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	if err != nil {
		logCaptureHook("fout=payload lezen: " + err.Error())
		return nil
	}
	dir, err := capture.Dir()
	if err != nil {
		logCaptureHook("fout=capture dir: " + err.Error())
		return nil
	}
	// Only keep the raw payload when explicitly debugging: it contains
	// unredacted prompts and responses.
	if os.Getenv("CORTEXIQ_CAPTURE_DEBUG") == "1" {
		_ = os.WriteFile(filepath.Join(dir, "vibe-last-payload.json"), raw, 0o600)
	}
	var in capture.VibeHookInput
	if err := json.Unmarshal(raw, &in); err != nil {
		logCaptureHook("fout=payload onleesbaar: " + err.Error())
		return nil
	}
	cfg, err := capture.LoadConfig(dir)
	if err != nil {
		logCaptureHook("fout=config laden: " + err.Error())
		return nil
	}
	if !cfg.Enabled {
		logCaptureHook("skip=capture disabled event=" + in.HookEventName)
		return nil
	}

	// The desktop app fires session_start and session_end reliably but not
	// pre_agent/post_agent, so those two events trigger a background sweep of
	// the session stores. This runs before the cwd check on purpose: the app
	// sometimes reports a scratch cwd, while the sweep reads the real project
	// paths from each session's meta.json and applies the allow list itself.
	if in.HookEventName == "session_start" || in.HookEventName == "session_end" {
		vibeStartDesktopSweep(dir)
	}

	if !capture.Allowed(in.Cwd, cfg) {
		logCaptureHook("skip=cwd niet allowed event=" + in.HookEventName + " cwd=" + in.Cwd)
		return nil
	}

	switch in.HookEventName {
	case "session_start":
		vibeSessionStart(in, dir, cfg, os.Stdout)
	case "pre_agent":
		vibePreAgent(in, dir, cfg, os.Stdout)
	case "post_agent":
		vibePostAgent(in, dir, cfg)
	case "session_end":
		vibeSessionEnd(in, dir, cfg)
	}
	return nil
}

// vibeStartDesktopSweep launches the session-store sweep as a detached
// background process and returns immediately: the hook must stay fast and
// fail-open. The sweep locks nothing here; concurrent sweeps are kept apart
// by the per-session state files and the server's idempotent external keys.
func vibeStartDesktopSweep(dir string) {
	exe, err := os.Executable()
	if err != nil {
		logCaptureHook("fout=sweep exe: " + err.Error())
		return
	}
	child := exec.Command(exe, "hook", "sweep-vibe")
	child.Stdin, child.Stdout, child.Stderr = nil, nil, nil
	detach(child)
	if err := child.Start(); err != nil {
		logCaptureHook("fout=start sweep-vibe: " + err.Error())
		return
	}
	_ = child.Process.Release()
	logCaptureHook("sweep-vibe gestart (achtergrond)")
}

// vibeInjectTimeout bounds the synchronous memory lookup at pre_agent and
// session_start. Past it the turn continues without injected memory.
const vibeInjectTimeout = 4 * time.Second

// vibePostTimeout bounds the episode POST at post_agent. The hook runs in
// Vibe's foreground for post_agent, so this must stay short.
const vibePostTimeout = 8 * time.Second

// vibeSessionStart injects project memory into the new session's context,
// reusing the existing BuildInjection. Vibe joins additional_context from
// multiple hooks in order.
func vibeSessionStart(in capture.VibeHookInput, dir string, cfg capture.Config, w io.Writer) {
	if in.Source != "startup" && in.Source != "resume" {
		return
	}
	if !capture.InjectEnabled(cfg) {
		logCaptureHook("skip=injectie uit event=session_start")
		return
	}
	client, ok := hookAPIClient(cfg, vibeInjectTimeout)
	if !ok {
		logCaptureHook("fout=api settings ontbreken event=session_start")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), vibeInjectTimeout)
	defer cancel()
	text := capture.BuildInjection(ctx, client, capture.InjectInput{
		Source:  "startup",
		Session: in.SessionID,
		Cwd:     in.Cwd,
	})
	if text == "" {
		logCaptureHook("skip=geen injectie event=session_start")
		return
	}
	logCaptureHook("injectie event=session_start session=" + in.SessionID)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"hook_specific_output": map[string]any{
			"additional_context": text,
		},
	})
}

// vibePreAgent stores the user's prompt as a pending turn and injects relevant
// memory for this specific turn. The injection is the synchronous part: it
// asks the server what is known about the project that bears on this prompt.
func vibePreAgent(in capture.VibeHookInput, dir string, cfg capture.Config, w io.Writer) {
	if in.TurnID == "" || in.Prompt == "" {
		logCaptureHook("skip=turn_id of prompt leeg event=pre_agent")
		return
	}
	store := capture.NewVibeTurnStore(dir)
	turn := capture.VibePendingTurn{
		TurnID:    in.TurnID,
		SessionID: in.SessionID,
		Cwd:       in.Cwd,
		Prompt:    in.Prompt,
		At:        time.Now().UTC().Format(time.RFC3339),
	}
	if err := store.Put(turn); err != nil {
		logCaptureHook("fout=store pending turn: " + err.Error())
	}

	if !capture.InjectEnabled(cfg) {
		logCaptureHook("skip=injectie uit event=pre_agent")
		return
	}
	client, ok := hookAPIClient(cfg, vibeInjectTimeout)
	if !ok {
		logCaptureHook("fout=api settings ontbreken event=pre_agent")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), vibeInjectTimeout)
	defer cancel()
	text := capture.BuildInjection(ctx, client, capture.InjectInput{
		Source:  "startup",
		Session: in.SessionID,
		Cwd:     in.Cwd,
	})
	if text == "" {
		logCaptureHook("skip=geen injectie event=pre_agent turn=" + in.TurnID)
		return
	}
	logCaptureHook("injectie event=pre_agent turn=" + in.TurnID)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"hook_specific_output": map[string]any{
			"additional_context": text,
		},
	})
}

// vibePostAgent completes the pending turn with the assistant's response and
// sends the episode to the server. The response_text arrives verbatim in the
// payload; no transcript parsing is needed.
func vibePostAgent(in capture.VibeHookInput, dir string, cfg capture.Config) {
	if in.TurnID == "" {
		logCaptureHook("skip=turn_id leeg event=post_agent")
		return
	}
	store := capture.NewVibeTurnStore(dir)
	turn, ok, err := store.Take(in.TurnID)
	if err != nil {
		logCaptureHook("fout=take pending turn: " + err.Error())
		return
	}
	if !ok {
		// No pending turn: post_agent without a matching pre_agent. Store the
		// response alone rather than dropping it.
		turn = capture.VibePendingTurn{
			TurnID:    in.TurnID,
			SessionID: in.SessionID,
			Cwd:       in.Cwd,
			Prompt:    "",
			At:        time.Now().UTC().Format(time.RFC3339),
		}
	}

	client, ok := hookAPIClient(cfg, vibePostTimeout)
	if !ok {
		logCaptureHook("fout=api settings ontbreken event=post_agent")
		return
	}
	episodes := capture.BuildVibeEpisodes(turn.Prompt, in.ResponseText, in.SessionID, in.TurnID, in.Cwd, cfg)
	if len(episodes) == 0 {
		logCaptureHook("skip=geen episodes event=post_agent turn=" + in.TurnID)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), vibePostTimeout)
	defer cancel()
	for _, ep := range episodes {
		hookPostEpisode(ctx, client, ep, "")
	}
}

// vibeSessionEnd flushes any pending turns that never got their post_agent.
// Vibe runs this in the background and ignores the output.
func vibeSessionEnd(in capture.VibeHookInput, dir string, cfg capture.Config) {
	store := capture.NewVibeTurnStore(dir)
	stale, err := store.FlushStale()
	if err != nil {
		logCaptureHook("fout=flush stale: " + err.Error())
		return
	}
	if len(stale) == 0 {
		return
	}
	client, ok := hookAPIClient(cfg, vibePostTimeout)
	if !ok {
		logCaptureHook("fout=api settings ontbreken event=session_end")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), vibePostTimeout)
	defer cancel()
	for _, turn := range stale {
		episodes := capture.BuildVibeEpisodes(turn.Prompt, "", turn.SessionID, turn.TurnID, turn.Cwd, cfg)
		for _, ep := range episodes {
			hookPostEpisode(ctx, client, ep, " (stale)")
		}
	}
}
