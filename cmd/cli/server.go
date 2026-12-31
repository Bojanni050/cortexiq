// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/llmreg"
	"github.com/Bojanni050/cortexiq/internal/observability"
	"github.com/Bojanni050/cortexiq/internal/webui"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/urfave/cli/v3"
)

var (
	buildInfo = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "cortexiq_build_info",
			Help: "Build information, value is always 1",
		},
		[]string{"version"},
	)
)

func init() {
	prometheus.MustRegister(buildInfo)
	buildInfo.WithLabelValues("0.3.0").Set(1)
}

// metricsToken hands the dashboard's own credential to the configured metrics
// source. Both containers receive the same deployment tokens, so the dashboard
// can scrape the MCP process without a separate secret.
func metricsToken(bc *bootstrap.Context) string {
	if bc.Config != nil && bc.Config.APIToken != "" {
		return bc.Config.APIToken
	}
	if secret, ok := bc.Auth.Secret(); ok {
		return secret
	}
	return ""
}

func newHTTPMux(bc *bootstrap.Context) *http.ServeMux {
	mux := http.NewServeMux()
	reg := bc.Registry
	if reg == nil && bc.Pool != nil {
		reg = llmreg.NewStore(bc.Pool)
	}
	ui := &webui.Handler{
		Brain:        bc.Brain,
		Auth:         bc.Auth,
		Registry:     reg,
		MetricsToken: metricsToken(bc),
		Prices:       bc.Prices,
		Login:        dashboardLogin(bc),
	}
	if bc.Pool != nil {
		ui.CostBaseline = func(ctx context.Context, target time.Time) (observability.CostBaseline, bool, error) {
			return observability.LoadCostBaseline(ctx, bc.Pool, target)
		}
	}
	if bc.Config != nil {
		ui.Models = webui.ModelEnv{
			Reasoner:  bc.Config.ReasonerModel,
			Triage:    bc.Config.TriageModel,
			Embedding: bc.Config.EmbeddingModel,
			Reranker:  bc.Config.RerankerModel,
			Critic:    bc.Config.CriticModel,
			MaxTokens: bc.Config.ReasonerMaxTokens,
			JSONMode:  bc.Config.ReasonerJSONMode,
		}
		ui.MetricsSource = bc.Config.MetricsSource
	}
	ui.Route = func(own http.Handler) http.Handler {
		return byMemoryspace(bc, own, func(child *bootstrap.Context) http.Handler {
			return memoryspaceAPI(*ui, child)
		})
	}
	ui.Register(mux)
	mux.Handle("/metrics", auth.Require(bc.Auth, defaultMemoryspaceOnly(promhttp.Handler())))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if bc.Brain != nil {
			if err := bc.Brain.Health(r.Context()); err != nil {
				log.Printf("healthz check failed: %v", err)
				http.Error(w, "unhealthy", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if bc.Brain != nil {
			if err := bc.Brain.Ready(r.Context()); err != nil {
				log.Printf("readyz check failed: %v", err)
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ready"))
	})
	return mux
}

func serveHTTP(ctx context.Context, cmd *cli.Command) error {
	bc := getBootstrap(cmd)
	// Fetch the embedding model now, so the first recall after a restart is warm.
	bc.WarmEmbedder(ctx)

	host := cmd.String("host")
	port := cmd.String("port")
	addr := net.JoinHostPort(host, port)

	mux := newHTTPMux(bc)
	if !bc.Auth.Enabled() {
		log.Println("WARNING: no API token configured; the dashboard API is unauthenticated")
	}

	// ReadTimeout/IdleTimeout bound slow clients; WriteTimeout is omitted so long
	// LLM-backed reflect or consolidation requests stay bounded by their context.
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Deferred writes are accepted before they are stored, so the queue must be
	// drained by a process that is actually alive. This one is close to the
	// client; the MCP process may run a second worker safely.
	if bc.Config.WriteWorker {
		go runWriteWorkers(ctx, bc)
	} else {
		log.Println("write worker disabled: async remember jobs will stay queued")
	}

	go func() {
		log.Printf("http server listening on %s (dashboard: http://%s/ui)", addr, addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("metrics server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	return srv.Shutdown(shutdownCtx)
}
