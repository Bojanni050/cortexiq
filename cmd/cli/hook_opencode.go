package main

import (
	"context"
	"os"
	"time"

	"github.com/Bojanni050/cortexiq/internal/capture"
	"github.com/urfave/cli/v3"
)

// opencodePostTimeout bounds the episode POST. The plugin starts this command
// detached, so the turn never waits on it; the timeout only keeps a hanging
// server from piling up processes.
const opencodePostTimeout = 30 * time.Second

// opencodeHookRunCmd is the entry point the OpenCode plugin calls for one
// finished turn. It reads the turn payload from stdin, checks the capture
// config and the allow list, and posts the episodes. It always exits 0: a
// memory problem must never block or fail a turn.
func opencodeHookRunCmd(_ context.Context, _ *cli.Command) error {
	in, err := capture.ReadOpenCodeTurnInput(os.Stdin)
	if err != nil {
		logCaptureHook("fout=opencode payload: " + err.Error())
		return nil
	}
	dir, err := capture.Dir()
	if err != nil {
		logCaptureHook("fout=capture dir: " + err.Error())
		return nil
	}
	cfg, err := capture.LoadConfig(dir)
	if err != nil {
		logCaptureHook("fout=config laden: " + err.Error())
		return nil
	}
	if !cfg.Enabled {
		logCaptureHook("skip=capture disabled session=" + in.SessionID)
		return nil
	}
	if in.SessionID == "" || in.MessageID == "" || in.Cwd == "" {
		logCaptureHook("skip=session, message of cwd leeg session=" + in.SessionID)
		return nil
	}
	if !capture.Allowed(in.Cwd, cfg) {
		logCaptureHook("skip=cwd niet allowed session=" + in.SessionID + " cwd=" + in.Cwd)
		return nil
	}

	client, ok := hookAPIClient(cfg, opencodePostTimeout)
	if !ok {
		logCaptureHook("fout=api settings ontbreken session=" + in.SessionID)
		return nil
	}
	episodes := capture.BuildOpenCodeEpisodes(in, cfg)
	if len(episodes) == 0 {
		logCaptureHook("skip=geen episodes session=" + in.SessionID + " message=" + in.MessageID)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), opencodePostTimeout)
	defer cancel()
	for _, ep := range episodes {
		hookPostEpisode(ctx, client, ep, "")
	}
	return nil
}
