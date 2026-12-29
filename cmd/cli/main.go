// Modifications copyright (c) 2026 Bojan van der Heide
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/version"
	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name:    "cortexiq",
		Usage:   "CortexIQ - Persistent Memory for AI",
		Version: version.Version,
		Before: func(ctx context.Context, cmd *cli.Command) (context.Context, error) {
			// Version must work without a database: it is the one command an
			// operator runs when the service will not start. The root Before
			// hook runs before the subcommand is resolved (cmd is always the
			// root here), so read the first positional argument instead.
			// The client-side commands must run on a machine that has no
			// database and possibly no CortexIQ server at all: `connect` is
			// what an operator runs on their own laptop, `hook` runs inside the agent client
			// what they run before the server knows the token.
			if skipBootstrap(firstCommand(os.Args[1:])) || isOfflineTokenCmd(os.Args[1:]) || isMaintenanceCmd(os.Args[1:]) {
				return ctx, nil
			}
			if _, ok := cmd.Root().Metadata["bootstrapCtx"]; ok {
				return ctx, nil
			}
			bc, err := bootstrap.New(ctx)
			if err != nil {
				return ctx, err
			}
			cmd.Metadata["bootstrapCtx"] = bc
			return ctx, nil
		},
		After: func(ctx context.Context, cmd *cli.Command) error {
			if bc, ok := cmd.Metadata["bootstrapCtx"].(*bootstrap.Context); ok {
				return bc.Close()
			}
			return nil
		},
		Commands: []*cli.Command{
			{
				Name:  "serve",
				Usage: "Start all services (HTTP, MCP, consolidation)",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "http-host", Value: "0.0.0.0", Usage: "HTTP server host"},
					&cli.StringFlag{Name: "http-port", Value: "9090", Usage: "HTTP server port (metrics, health)"},
					&cli.StringFlag{Name: "mcp-host", Value: "0.0.0.0", Usage: "MCP SSE server host"},
					&cli.StringFlag{Name: "mcp-port", Value: "8080", Usage: "MCP SSE server port"},
					&cli.DurationFlag{Name: "consolidate-interval", Value: 5 * time.Minute, Usage: "Consolidation interval"},
					&cli.StringSliceFlag{Name: "consolidate-namespaces", Usage: "Namespaces to consolidate (default: all)"},
				},
				Action: serveAllCmd,
			},
			{
				Name:  "http",
				Usage: "HTTP server commands",
				Commands: []*cli.Command{
					{
						Name:   "serve",
						Usage:  "Start HTTP server (metrics, health)",
						Action: serveHTTP,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "host", Value: "0.0.0.0"},
							&cli.StringFlag{Name: "port", Value: "9090"},
						},
					},
				},
			},
			{
				Name:   "env",
				Usage:  "Show environment variables and configuration",
				Action: EnvCmd,
			},
			{
				Name:  "version",
				Usage: "Print the version, commit and build date of this binary",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					fmt.Print(version.Details())
					return nil
				},
			},
			{
				Name:  "memoryspace",
				Usage: "Manage memoryspaces: strictly separated memories, each in its own database",
				Commands: []*cli.Command{
					{
						Name:      "create",
						Usage:     "Create a memoryspace",
						ArgsUsage: "<name>",
						Action:    memoryspaceCreateCmd,
					},
					{
						Name:   "list",
						Usage:  "List memoryspaces",
						Action: memoryspaceListCmd,
					},
					{
						Name:   "status",
						Usage:  "Show schema, extension and index state of every memoryspace database; changes nothing",
						Action: memoryspaceStatusCmd,
					},
					{
						Name:   "upgrade",
						Usage:  "Run migrations and extension updates in every memoryspace database; take a backup first",
						Flags:  []cli.Flag{&cli.BoolFlag{Name: "reindex", Usage: "Also rebuild the BM25 indexes where nothing else changed"}},
						Action: memoryspaceUpgradeCmd,
					},
				},
			},
			{
				Name:  "namespace",
				Usage: "Manage namespaces",
				Commands: []*cli.Command{
					{
						Name:   "create",
						Usage:  "Create a namespace",
						Action: namespaceCreateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "name", Usage: "Display name"},
							&cli.StringFlag{Name: "description", Usage: "Description"},
						},
					},
					{
						Name:      "rename",
						Usage:     "Rename a namespace and its descendants",
						ArgsUsage: "<from> <to>",
						Action:    namespaceRenameCmd,
					},
					{
						Name:   "list",
						Usage:  "List namespaces",
						Action: namespaceListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to list (each includes descendants)"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:      "config",
						Usage:     "Manage namespace configuration overrides",
						ArgsUsage: "<slug>",
						Commands: []*cli.Command{
							{
								Name:      "get",
								Usage:     "Show the effective configuration for a namespace",
								ArgsUsage: "<slug>",
								Action:    namespaceConfigGetCmd,
							},
							{
								Name:      "set",
								Usage:     "Set overrides for a namespace (key=value pairs)",
								ArgsUsage: "<slug> [key=value ...]",
								Action:    namespaceConfigSetCmd,
							},
							{
								Name:      "unset",
								Usage:     "Remove one override key, or all overrides when no key is given",
								ArgsUsage: "<slug> [key]",
								Action:    namespaceConfigUnsetCmd,
							},
						},
					},
				},
			},
			{
				Name:    "remember",
				Aliases: []string{"add"},
				Usage:   "Store a memory",
				Action:  rememberCmd,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
					&cli.StringFlag{Name: "occurred-at", Usage: "When it occurred (RFC3339 or YYYY-MM-DD)"},
					&cli.FloatFlag{Name: "importance", Value: 0.5, Usage: "How much it matters, 0..1 (0.5 = neutral)"},
					&cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, Usage: "Tag describing what it is about (repeatable)"},
					&cli.IntFlag{Name: "complete-goal", Usage: "Also complete this goal, recording the memory as its evidence"},
				},
			},
			{
				Name:    "recall",
				Aliases: []string{"search"},
				Usage:   "Search for relevant memories",
				Action:  recallCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to search (each includes descendants)"},
					&cli.IntFlag{Name: "limit", Value: 10, Usage: "Max results"},
					&cli.StringFlag{Name: "as-of", Usage: "Recall what the system knew at this time (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "known-from", Usage: "Recall what the system held at some point in [known-from, known-to) (RFC3339 or YYYY-MM-DD); not with --as-of"},
					&cli.StringFlag{Name: "known-to", Usage: "Exclusive end of the knowledge window (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "from", Usage: "Include event/valid time on or after this bound (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "to", Usage: "Exclude event/valid time at or after this bound (RFC3339 or YYYY-MM-DD)"},
					&cli.FloatFlag{Name: "mmr", Usage: "MMR diversity 0..1 (0=relevance, 1=diversity, 0.5=balanced); default: server config"},
					&cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, Usage: "Only memories carrying every one of these tags (repeatable)"},
					&cli.StringSliceFlag{Name: "tag-any", Usage: "Only memories carrying at least one of these tags (repeatable); combines with --tag"},
				},
			},
			{
				Name:    "reflect",
				Aliases: []string{"answer"},
				Usage:   "Answer a question by synthesizing recalled memories",
				Action:  reflectCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to search (each includes descendants)"},
					&cli.IntFlag{Name: "limit", Value: 10, Usage: "Max memories to recall for grounding"},
					&cli.StringFlag{Name: "context", Usage: "Additional context to include in the answer synthesis"},
					&cli.StringFlag{Name: "types", Usage: "Comma-separated filter: fact, episode, failure, goal"},
					&cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, Usage: "Ground the answer only on memories carrying every one of these tags (repeatable)"},
					&cli.StringSliceFlag{Name: "tag-any", Usage: "Ground the answer on memories carrying at least one of these tags (repeatable); combines with --tag"},
					&cli.StringFlag{Name: "as-of", Usage: "Answer from what the system knew at this time (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "known-from", Usage: "Answer from what the system held in [known-from, known-to) (RFC3339 or YYYY-MM-DD); not with --as-of"},
					&cli.StringFlag{Name: "known-to", Usage: "Exclusive end of the knowledge window (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "from", Usage: "Include event/valid time on or after this bound (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "to", Usage: "Exclude event/valid time at or after this bound (RFC3339 or YYYY-MM-DD)"},
				},
			},
			{
				Name:   "forget",
				Usage:  "Soft-delete a matching episode",
				Action: forgetCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to search (each includes descendants)"},
				},
			},
			{
				Name:    "retract",
				Aliases: []string{"correct"},
				Usage:   "Withdraw a claim because it was wrong, and record the correction",
				Action:  retractCmd,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "reason", Aliases: []string{"r"}, Usage: "What was wrong and what is true instead (required)"},
					&cli.Int64Flag{Name: "fact", Usage: "Retract this fact id instead of searching by description"},
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to search (each includes descendants)"},
					&cli.StringFlag{Name: "actor", Usage: "Who is retracting (default: cli)"},
				},
			},
			{
				Name:      "lift",
				Usage:     "Lift a rejection so the value may be stored again",
				ArgsUsage: "<retraction-id>",
				Action:    liftCmd,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "reason", Aliases: []string{"r"}, Usage: "Why the value may be stored again (required)"},
					&cli.StringFlag{Name: "actor", Usage: "Who is lifting it (default: cli)"},
				},
			},
			{
				Name:      "reextract",
				Usage:     "Count consolidated episodes without a fact; --preview extracts them, --apply stores the facts",
				ArgsUsage: "<namespace>",
				Action:    reextractCmd,
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "preview", Usage: "Call the model and show the facts, store nothing"},
					&cli.BoolFlag{Name: "apply", Usage: "Call the model and store the facts"},
					&cli.StringFlag{Name: "from", Usage: "Only episodes stored on or after YYYY-MM-DD"},
					&cli.StringFlag{Name: "to", Usage: "Only episodes stored before YYYY-MM-DD"},
					&cli.IntFlag{Name: "limit", Usage: "At most this many episodes (0: all)"},
				},
			},
			{
				Name:      "rebuild",
				Usage:     "Report on the derived layer of a namespace; --apply prepares a rebuild",
				ArgsUsage: "<namespace>",
				Action:    rebuildCmd,
				Flags: []cli.Flag{
					&cli.BoolFlag{Name: "apply", Usage: "Reset the episode checkpoint so the next consolidation reads every episode again (never deletes a fact)"},
					&cli.BoolFlag{Name: "end-retired", Usage: "Also end the active facts whose every source episode was forgotten or retracted"},
				},
			},
			{
				Name:   "retractions",
				Usage:  "List recorded retractions, newest first",
				Action: retractionsCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to list (each includes descendants)"},
					&cli.IntFlag{Name: "limit", Value: 50, Usage: "Max retractions"},
				},
			},
			{
				Name:  "purge",
				Usage: "Hard-delete memory and log what was removed",
				Commands: []*cli.Command{
					{
						Name:   "episode",
						Usage:  "Hard-delete an episode by ID, with facts only it sourced",
						Action: purgeEpisodeCmd,
						Flags:  purgeFlags(),
					},
					{
						Name:   "fact",
						Usage:  "Hard-delete a fact by ID",
						Action: purgeFactCmd,
						Flags:  purgeFlags(),
					},
					{
						Name:      "namespace",
						Usage:     "Hard-delete a namespace and everything filed under it",
						ArgsUsage: "<slug>",
						Action:    purgeNamespaceCmd,
						Flags: append(purgeFlags(),
							&cli.StringFlag{Name: "confirm", Usage: "Repeat the slug to confirm (required)"},
						),
					},
				},
			},
			{
				Name:   "purge-log",
				Usage:  "List recent hard deletes: what, when, by whom and why",
				Action: purgeLogCmd,
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "limit", Value: 50, Usage: "Max entries"},
				},
			},
			{
				Name:   "tags",
				Usage:  "List the tag vocabulary with fact and episode counts, and how much of the store is tagged at all",
				Action: tagsCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to count (each includes descendants; default all)"},
					&cli.StringFlag{Name: "since", Usage: "Only count memories stored on or after this time (RFC3339 or YYYY-MM-DD); coverage always counts everything that is live now"},
					&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max tags"},
				},
			},
			{
				Name:   "facts",
				Usage:  "Query facts",
				Action: factsListCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
					&cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, Usage: "Only facts carrying every one of these tags (repeatable)"},
					&cli.StringFlag{Name: "since", Usage: "Created since (RFC3339)"},
					&cli.StringFlag{Name: "until", Usage: "Created until (RFC3339)"},
					&cli.StringFlag{Name: "as-of", Usage: "Only facts the system held at this time (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "known-from", Usage: "Only facts held at some point in [known-from, known-to) (RFC3339 or YYYY-MM-DD); not with --as-of"},
					&cli.StringFlag{Name: "known-to", Usage: "Exclusive end of the knowledge window (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "from", Usage: "Only facts valid during/after this bound (RFC3339 or YYYY-MM-DD)"},
					&cli.StringFlag{Name: "to", Usage: "Only facts valid before this bound (RFC3339 or YYYY-MM-DD)"},
					&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
					&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
				},
			},
			{
				Name:   "runs",
				Usage:  "Show recent consolidation runs (what each run changed)",
				Action: runsCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants; default all)"},
					&cli.IntFlag{Name: "limit", Value: 50, Usage: "Max results"},
					&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
				},
			},
			{
				Name:   "export",
				Usage:  "Export episodes and facts as JSON Lines (embeddings are not included)",
				Action: exportCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to export (each includes descendants; default /)"},
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Output file (default: stdout)"},
					&cli.StringSliceFlag{Name: "types", Usage: "episode and/or fact (default: both)"},
				},
			},
			{
				Name:      "hindsight-convert",
				Usage:     "Turn a Hindsight export into a file for 'import'; needs no database",
				ArgsUsage: "<archive.zip|memories.json>",
				Action:    hindsightConvertCmd,
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Usage: "Target namespace for what no --split claims, for example /hindsight/bojan"},
					&cli.StringSliceFlag{Name: "split", Aliases: []string{"s"}, Usage: "tag=/namespace: file memories with this tag there (repeatable; first match wins)"},
					&cli.BoolFlag{Name: "list-tags", Usage: "Only list the archive's tags with their fact counts"},
					&cli.StringSliceFlag{Name: "strip", Usage: "Text to remove from every memory, for example \" (AI agent)\" (repeatable)"},
					&cli.StringSliceFlag{Name: "last", Usage: "General tag to drop first when a memory has more tags than fit (repeatable)"},
					&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Output file (default: stdout)"},
					&cli.BoolFlag{Name: "observations", Usage: "Also import observations, as facts with confidence 0.7"},
				},
			},
			{
				Name:      "import",
				Usage:     "Import a file written by 'export'; embeddings are recomputed with the configured model",
				ArgsUsage: "<file|->",
				Action:    importCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "types", Usage: "episode and/or fact (default: both)"},
					&cli.BoolFlag{Name: "dry-run", Aliases: []string{"d"}, Usage: "Validate and count without writing"},
				},
			},
			{
				Name:   "dedupe",
				Usage:  "Merge duplicate facts (dry-run unless --apply)",
				Action: dedupeCmd,
				Flags: []cli.Flag{
					&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to clean (each includes descendants; default /)"},
					&cli.FloatFlag{Name: "threshold", Usage: "Merge facts at or above this cosine similarity (default: CORTEXIQ_CONSOLIDATION_DEDUP_THRESHOLD)"},
					&cli.BoolFlag{Name: "review", Usage: "Let the LLM review pairs between the review threshold and --threshold"},
					&cli.IntFlag{Name: "max-reviews", Value: 100, Usage: "Maximum LLM review calls"},
					&cli.BoolFlag{Name: "apply", Usage: "Write the merge (without it nothing is changed)"},
				},
			},
			{
				Name:  "eval",
				Usage: "Score quality against labelled calibration sets (nothing is written)",
				Commands: []*cli.Command{
					{
						Name:   "recall",
						Usage:  "Hit rate and MRR of recall over a labelled corpus and question set, in a temporary namespace",
						Action: evalRecallCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "corpus", Value: "eval/recall_corpus.jsonl", Usage: "JSON Lines memories to store as episodes"},
							&cli.StringFlag{Name: "queries", Value: "eval/recall_queries.jsonl", Usage: "JSON Lines questions with the expected memory ids"},
							&cli.IntFlag{Name: "limit", Value: 10, Usage: "Results per question (k)"},
							&cli.BoolFlag{Name: "keep", Usage: "Keep the temporary /eval/ namespace afterwards"},
							&cli.IntSliceFlag{Name: "rrf-k", Usage: "Sweep the rank-fusion constant: run the whole set once per value (e.g. 20,60,100)"},
						},
					},
					{
						Name:   "longmemeval",
						Usage:  "Are the LongMemEval evidence sessions recalled, and does a larger limit (depth=deep) add any? Embeddings only, no LLM",
						Action: evalLongMemEvalCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "data", Required: true, Usage: "Official release file, e.g. longmemeval_s_cleaned.json"},
							&cli.IntSliceFlag{Name: "limit", Value: []int{10, 30}, Usage: "Result limits to compare"},
							&cli.StringSliceFlag{Name: "type", Usage: "Question types to run (e.g. multi-session,temporal-reasoning; default all)"},
							&cli.IntFlag{Name: "max-items", Usage: "Stop after this many items (default all)"},
							&cli.IntFlag{Name: "concurrency", Value: 4, Usage: "Items evaluated at once"},
							&cli.BoolFlag{Name: "keep", Usage: "Keep the temporary /eval/ namespaces afterwards"},
						},
					},
					{
						Name:   "graph",
						Usage:  "Recall with and without the graph arm over labelled facts, entities and relationships, in a temporary namespace",
						Action: evalGraphCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "corpus", Value: "eval/graph_corpus.jsonl", Usage: "JSON Lines facts (with entity) and relationships"},
							&cli.StringFlag{Name: "queries", Value: "eval/graph_queries.jsonl", Usage: "JSON Lines questions with the expected fact ids"},
							&cli.IntFlag{Name: "limit", Value: 10, Usage: "Results per question (k)"},
							&cli.BoolFlag{Name: "keep", Usage: "Keep the temporary /eval/ namespace afterwards"},
						},
					},
					{
						Name:   "dedup",
						Usage:  "Cosine distribution and threshold sweep over labelled fact pairs",
						Action: evalDedupCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "file", Aliases: []string{"f"}, Value: "eval/dedup_pairs.jsonl", Usage: "JSON Lines pair set"},
							&cli.FloatFlag{Name: "threshold", Usage: "Auto-merge threshold to score against (default: CORTEXIQ_CONSOLIDATION_DEDUP_THRESHOLD)"},
							&cli.FloatFlag{Name: "review-threshold", Usage: "LLM review threshold to score against (default: CORTEXIQ_CONSOLIDATION_DEDUP_REVIEW_THRESHOLD)"},
							&cli.BoolFlag{Name: "llm", Usage: "Also ask the reasoner about the pairs in the review band (one call each)"},
						},
					},
					{
						Name:   "contradictions",
						Usage:  "What detection would do now with recorded contradictions (one LLM call each)",
						Action: evalContradictionsCmd,
						Flags: []cli.Flag{
							&cli.IntFlag{Name: "limit", Value: 30, Usage: "Most recent contradictions to replay"},
						},
					},
					{
						Name:   "cluster",
						Usage:  "Does the lexical arm bring a twin into the seed's cluster that cosine alone misses?",
						Action: evalClusterCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "file", Aliases: []string{"f"}, Value: "eval/dedup_pairs.jsonl", Usage: "JSON Lines pair set"},
							&cli.FloatFlag{Name: "threshold", Usage: "Cosine threshold of the semantic arm (default: CORTEXIQ_CONSOLIDATION_SIMILARITY_THRESHOLD)"},
							&cli.IntSliceFlag{Name: "cap", Value: []int{2, 4, 8}, Usage: "Lexical caps to compare against threshold-only clustering"},
							&cli.FloatSliceFlag{Name: "floor", Value: []float64{0, 0.15, 0.2, 0.25, 0.3}, Usage: "Lexical floors to sweep per cap"},
						},
					},
				},
			},
			{
				Name:  "benchmark",
				Usage: "Run standardized memory benchmarks (LongMemEval-style)",
				Commands: []*cli.Command{
					{
						Name:      "run",
						Usage:     "Run a benchmark dataset and report scores",
						ArgsUsage: "<dataset.json>",
						Action:    benchmarkRunCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "dataset", Aliases: []string{"d"}, Usage: "Path to the benchmark dataset JSON file"},
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/benchmark", Usage: "Namespace prefix for benchmark data (cleaned up after unless --keep)"},
							&cli.IntFlag{Name: "limit", Value: 10, Usage: "Max memories to recall per question (reflect limit)"},
							&cli.IntFlag{Name: "max-items", Usage: "Process at most this many items (0 = all)"},
							&cli.BoolFlag{Name: "llm-judge", Usage: "Use the LLM to judge answers (slower, more accurate than exact match)"},
							&cli.StringFlag{Name: "judge-model", Usage: "Model for the LLM judge (default: the configured reasoner model)"},
							&cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: "Write the JSON report to this file (default: stdout)"},
							&cli.BoolFlag{Name: "keep", Usage: "Keep the benchmark namespace after the run"},
						},
					},
					{
						Name:   "list",
						Usage:  "List available benchmark datasets",
						Action: benchmarkListCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "dir", Value: "eval/benchmark", Usage: "Directory to scan for datasets"},
						},
					},
				},
			},
			{
				Name:  "consolidate",
				Usage: "Consolidate memories",
				Commands: []*cli.Command{
					{
						Name:   "run",
						Usage:  "Run consolidation once",
						Action: consolidateRunCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to consolidate (each includes descendants)"},
							&cli.StringSliceFlag{Name: "tag", Aliases: []string{"t"}, Usage: "Only consolidate episodes carrying every one of these tags (targeted run; leaves the checkpoint alone)"},
							&cli.BoolFlag{Name: "dry-run", Aliases: []string{"d"}, Usage: "Show what would be consolidated"},
						},
					},
					{
						Name:   "serve",
						Usage:  "Run consolidation as a background service",
						Action: consolidateServeCmd,
						Flags: []cli.Flag{
							&cli.DurationFlag{Name: "interval", Aliases: []string{"i"}, Value: 5 * time.Minute, Usage: "Interval between runs"},
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespaces to consolidate"},
						},
					},
				},
			},
			{
				Name:  "alias",
				Usage: "Entity names that are written as another name",
				Commands: []*cli.Command{
					{
						Name:      "add",
						Usage:     "Write <alias> as <target> in new facts and relations",
						ArgsUsage: "<alias> <target>",
						Action:    aliasAddCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace the alias applies to, descendants included"},
						},
					},
					{Name: "list", Usage: "List every alias", Action: aliasListCmd},
					{
						Name:      "remove",
						Usage:     "Stop rewriting <alias>",
						ArgsUsage: "<alias>",
						Action:    aliasRemoveCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace the alias was added to"},
						},
					},
				},
			},
			{
				Name:  "canonicalize",
				Usage: "Fold entity name variants onto one spelling",
				Commands: []*cli.Command{
					{
						Name:   "relationships",
						Usage:  "Normalize entity names in relationships and drop the ones that name nothing",
						Action: canonicalizeRelationshipsCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to clean (each includes descendants)"},
							&cli.BoolFlag{Name: "dry-run", Aliases: []string{"d"}, Usage: "Print the mapping without changing anything"},
						},
					},
				},
			},
			{
				Name:  "context",
				Usage: "Manage working context",
				Commands: []*cli.Command{
					{
						Name:   "set",
						Usage:  "Set working context focus",
						Action: contextSetCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
							&cli.DurationFlag{Name: "expires", Value: 1 * time.Hour, Usage: "Context TTL"},
						},
					},
					{
						Name:   "show",
						Usage:  "Show current context",
						Action: contextShowCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
						},
					},
				},
			},
			{
				Name:  "contradictions",
				Usage: "Manage contradictions",
				Commands: []*cli.Command{
					{
						Name:   "list",
						Usage:  "List unresolved contradictions",
						Action: contradictionsListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:   "resolve",
						Usage:  "Resolve a contradiction by ID",
						Action: contradictionResolveCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "resolution", Value: "resolved", Usage: "Resolution note"},
						},
					},
				},
			},
			{
				Name:  "causal",
				Usage: "Manage causal links between facts",
				Commands: []*cli.Command{
					{
						Name:   "list",
						Usage:  "List causal links",
						Action: causalListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:   "create",
						Usage:  "Create a causal link between two facts",
						Action: causalCreateCmd,
						Flags: []cli.Flag{
							&cli.IntFlag{Name: "cause-id", Usage: "ID of the cause fact"},
							&cli.IntFlag{Name: "effect-id", Usage: "ID of the effect fact"},
							&cli.FloatFlag{Name: "confidence", Value: 0.8, Usage: "Confidence score (0-1)"},
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
						},
					},
					{
						Name:   "trace",
						Usage:  "Trace causal chain from a fact",
						Action: causalTraceCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "direction", Value: "forward", Usage: "Trace direction: forward or backward"},
							&cli.IntFlag{Name: "depth", Value: 10, Usage: "Max traversal depth"},
						},
					},
					{
						Name:   "delete",
						Usage:  "Delete a causal link by ID",
						Action: causalDeleteCmd,
					},
				},
			},
			{
				Name:  "hypothesis",
				Usage: "Manage hypotheses",
				Commands: []*cli.Command{
					{
						Name:   "create",
						Usage:  "Create a hypothesis",
						Action: hypothesisCreateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
							&cli.StringFlag{Name: "verification-plan", Usage: "How to verify this hypothesis"},
							&cli.FloatFlag{Name: "confidence", Value: 0.5, Usage: "Confidence score (0-1)"},
							&cli.StringFlag{Name: "source-fact-ids", Usage: "Comma-separated fact IDs supporting this hypothesis"},
						},
					},
					{
						Name:   "list",
						Usage:  "List hypotheses",
						Action: hypothesisListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.StringFlag{Name: "status", Usage: "Filter by status: proposed, testing, corroborated, confirmed, rejected, lapsed"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:   "show",
						Usage:  "Show a hypothesis by ID",
						Action: hypothesisShowCmd,
					},
					{
						Name:   "test",
						Usage:  "Mark a hypothesis as testing",
						Action: hypothesisTestCmd,
					},
					{
						Name:   "confirm",
						Usage:  "Confirm a hypothesis and auto-create a fact",
						Action: hypothesisConfirmCmd,
					},
					{
						Name:   "reject",
						Usage:  "Reject a hypothesis",
						Action: hypothesisRejectCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "reason", Usage: "Rejection reason"},
						},
					},
					{
						Name:   "reopen",
						Usage:  "Reopen a rejected hypothesis (back to testing)",
						Action: hypothesisReopenCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "reason", Usage: "Why the rejection is wrong", Required: true},
						},
					},
					{
						Name:   "refine",
						Usage:  "Refine a hypothesis (resets to proposed)",
						Action: hypothesisRefineCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "content", Usage: "Updated hypothesis content"},
							&cli.StringFlag{Name: "verification-plan", Usage: "Updated verification plan"},
							&cli.FloatFlag{Name: "confidence", Usage: "Updated confidence score"},
						},
					},
					{
						Name:   "delete",
						Usage:  "Delete a hypothesis",
						Action: hypothesisDeleteCmd,
					},
				},
			},
			{
				Name:  "goal",
				Usage: "Manage goals",
				Commands: []*cli.Command{
					{
						Name:   "create",
						Usage:  "Create a goal",
						Action: goalCreateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
							&cli.IntFlag{Name: "parent-id", Usage: "Parent goal ID for sub-goals"},
							&cli.IntFlag{Name: "priority", Value: 0, Usage: "Priority (higher = more important)"},
						},
					},
					{
						Name:   "list",
						Usage:  "List goals",
						Action: goalListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.StringFlag{Name: "status", Usage: "Filter by status: active, completed, abandoned"},
							&cli.IntFlag{Name: "parent-id", Usage: "Filter by parent goal ID"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:   "show",
						Usage:  "Show a goal with sub-goal progress",
						Action: goalShowCmd,
					},
					{
						Name:   "complete",
						Usage:  "Complete a goal",
						Action: goalCompleteCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "notes", Usage: "Completion notes"},
						},
					},
					{
						Name:   "abandon",
						Usage:  "Abandon a goal",
						Action: goalAbandonCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "notes", Usage: "Abandonment reason"},
						},
					},
					{
						Name:   "update",
						Usage:  "Update an active goal",
						Action: goalUpdateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "content", Usage: "Updated goal content"},
							&cli.IntFlag{Name: "priority", Usage: "Updated priority"},
							&cli.StringFlag{Name: "notes", Usage: "Updated notes"},
						},
					},
					{
						Name:   "delete",
						Usage:  "Delete a goal and its sub-goals",
						Action: goalDeleteCmd,
					},
				},
			},
			{
				Name:    "mental-model",
				Aliases: []string{"mm"},
				Usage:   "Manage mental models (curated summaries)",
				Commands: []*cli.Command{
					{
						Name:      "create",
						Usage:     "Create a mental model from a source query",
						ArgsUsage: "<name> <source-query>",
						Action:    mentalModelCreateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "File the model in this namespace and scope it there; / means all namespaces (global)"},
							&cli.StringSliceFlag{Name: "tags", Usage: "Tags for scoped visibility"},
							&cli.IntFlag{Name: "max-tokens", Value: 2048, Usage: "Maximum tokens for generated content"},
						},
					},
					{
						Name:   "list",
						Usage:  "List mental models",
						Action: mentalModelListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.StringSliceFlag{Name: "tags", Usage: "Filter by tags (any match)"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:      "show",
						Usage:     "Show a mental model by ID",
						ArgsUsage: "<id>",
						Action:    mentalModelShowCmd,
					},
					{
						Name:      "refresh",
						Usage:     "Refresh a mental model (regenerate content from its source query)",
						ArgsUsage: "<id>",
						Action:    mentalModelRefreshCmd,
					},
					{
						Name:      "delete",
						Usage:     "Delete a mental model",
						ArgsUsage: "<id>",
						Action:    mentalModelDeleteCmd,
					},
					{
						Name:      "search",
						Usage:     "Search mental models by semantic similarity",
						ArgsUsage: "<query>",
						Action:    mentalModelSearchCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to search (each includes descendants)"},
							&cli.StringSliceFlag{Name: "tags", Usage: "Filter by tags (any match)"},
							&cli.IntFlag{Name: "limit", Value: 5, Usage: "Max results"},
						},
					},
				},
			},
			{
				Name:  "failure",
				Usage: "Manage failure records",
				Commands: []*cli.Command{
					{
						Name:   "create",
						Usage:  "Record a failure",
						Action: failureCreateCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "namespace", Aliases: []string{"n"}, Value: "/", Usage: "Namespace path"},
							&cli.StringFlag{Name: "reason", Usage: "Why it failed (required)"},
							&cli.StringFlag{Name: "lesson", Usage: "What to do instead (required)"},
							&cli.IntFlag{Name: "goal-id", Usage: "Related goal ID"},
						},
					},
					{
						Name:   "list",
						Usage:  "List failures",
						Action: failureListCmd,
						Flags: []cli.Flag{
							&cli.StringSliceFlag{Name: "namespaces", Aliases: []string{"n"}, Usage: "Namespace paths to query (each includes descendants)"},
							&cli.IntFlag{Name: "goal-id", Usage: "Filter by goal ID"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max results"},
							&cli.IntFlag{Name: "offset", Value: 0, Usage: "Result offset"},
						},
					},
					{
						Name:   "show",
						Usage:  "Show a failure by ID",
						Action: failureShowCmd,
					},
					{
						Name:   "delete",
						Usage:  "Delete a failure",
						Action: failureDeleteCmd,
					},
				},
			},
			{
				Name:  "connect",
				Usage: "Register CortexIQ as an MCP server in the agent clients on this machine",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "app", Aliases: []string{"a"}, Value: "all", Usage: "Client to configure: cursor, claude, opencode, cline, or all"},
					&cli.StringFlag{Name: "url", Aliases: []string{"u"}, Value: defaultConnectURL, Usage: "MCP endpoint (streamable HTTP)"},
					&cli.StringFlag{Name: "token", Aliases: []string{"t"}, Usage: "API token to send (default: $CORTEXIQ_API_TOKEN)"},
					&cli.StringFlag{Name: "env-ref", Usage: "Write an environment reference instead of the secret"},
					&cli.StringFlag{Name: "name", Value: "cortexiq", Usage: "Server name the client files it under"},
					&cli.BoolFlag{Name: "global", Usage: "Write the machine-wide configuration instead of the project's"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Report what would change without changing it"},
				},
				Action: connectCmd,
			},
			{
				Name:  "disconnect",
				Usage: "Remove CortexIQ from the agent clients on this machine",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "app", Aliases: []string{"a"}, Value: "all", Usage: "Client to change: cursor, claude, opencode, cline, or all"},
					&cli.StringFlag{Name: "name", Value: "cortexiq", Usage: "Server name to remove"},
					&cli.BoolFlag{Name: "global", Usage: "Change the machine-wide configuration instead of the project's"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Report what would change without changing it"},
				},
				Action: disconnectCmd,
			},
			{
				Name:  "hook",
				Usage: "Capture agent turns as episodes (Claude Code, Vibe and OpenCode hooks)",
				Commands: []*cli.Command{
					{
						Name:   "run",
						Usage:  "Hook entry point: reads the hook input on stdin and captures turns (always exits 0)",
						Flags:  []cli.Flag{&cli.StringFlag{Name: "client", Value: "claude-code", Usage: "Client that calls this hook: claude-code, vibe or opencode"}},
						Action: hookRunCmd,
					},
					{
						Name:  "sweep",
						Usage: "Send the turns of one transcript the server has not stored yet",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "transcript", Required: true, Usage: "Path of the transcript (JSON lines)"},
							&cli.StringFlag{Name: "session", Required: true, Usage: "Session id"},
							&cli.StringFlag{Name: "cwd", Required: true, Usage: "Working directory of the session"},
							&cli.BoolFlag{Name: "dry-run", Usage: "Print the episodes as JSON lines; send and remember nothing"},
						},
						Action: hookSweepCmd,
					},
					{
						Name:  "sweep-vibe",
						Usage: "Read the Vibe desktop session stores and send the turns the server has not stored yet",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "root", Usage: "Session store directory (default: ~/.vibe/logs/session/unified)"},
							&cli.BoolFlag{Name: "dry-run", Usage: "Print the episodes as JSON lines; send and remember nothing"},
						},
						Action: hookSweepVibeCmd,
					},
					{
						Name:  "seed-git",
						Usage: "Store a repository's commit messages as episodes in /projects/<slug>",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "cwd", Usage: "Directory inside the repository (default: current directory)"},
							&cli.IntFlag{Name: "limit", Value: 100, Usage: "Max commits per run, newest first"},
							&cli.BoolFlag{Name: "dry-run", Usage: "Print the episodes as JSON lines; send and remember nothing"},
						},
						Action: hookSeedGitCmd,
					},
					{
						Name:      "install",
						Usage:     "Add the capture hooks to a client's settings (replaces the Node trial hook)",
						ArgsUsage: "claude-code | vibe | opencode",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "settings", Usage: "Settings file to edit (default: ~/.claude/settings.json)"},
							&cli.StringFlag{Name: "dir", Usage: "Project directory for the vibe hooks.toml or opencode plugin (default: cwd)"},
							&cli.BoolFlag{Name: "global", Usage: "For vibe: ~/.vibe/hooks.toml; for opencode: ~/.config/opencode/plugins (all projects) instead of the project's own"},
							&cli.BoolFlag{Name: "allow-all", Usage: "Capture every project without maintaining an allow list (explicit opt-in)"},
							&cli.StringSliceFlag{Name: "allow", Usage: "Project folder to capture (repeatable)"},
							&cli.BoolFlag{Name: "dry-run", Usage: "Report what would change without changing it"},
						},
						Action: hookInstallCmd,
					},
					{
						Name:      "uninstall",
						Usage:     "Remove the capture hooks from a client's settings",
						ArgsUsage: "claude-code | vibe | opencode",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "settings", Usage: "Settings file to edit (default: ~/.claude/settings.json)"},
							&cli.StringFlag{Name: "dir", Usage: "Project directory for the vibe hooks.toml or opencode plugin (default: cwd)"},
							&cli.BoolFlag{Name: "global", Usage: "For vibe: ~/.vibe/hooks.toml; for opencode: ~/.config/opencode/plugins instead of the project's own"},
							&cli.BoolFlag{Name: "dry-run", Usage: "Report what would change without changing it"},
						},
						Action: hookUninstallCmd,
					},
				},
			},
			{
				Name:  "token",
				Usage: "API token helpers",
				Commands: []*cli.Command{
					{
						Name:  "new",
						Usage: "Generate a token and print the CORTEXIQ_API_TOKENS entry for it",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Usage: "Name for the token, e.g. the app it belongs to (required)"},
							// Removed on purpose, but still accepted so a caller who
							// read the earlier version gets the reason instead of
							// "flag provided but not defined". Hidden, so nobody
							// discovers a flag that only refuses.
							&cli.StringFlag{Name: "namespace", Hidden: true, Usage: "Removed: a token is per app, a namespace is per project"},
							&cli.StringFlag{Name: "scope", Value: "rw", Usage: "rw (read-write) or ro (read-only)"},
							&cli.StringSliceFlag{Name: "memoryspace", Usage: "Memoryspace the token may use (repeatable; the first is used when a call names none)"},
						},
						Action: tokenNewCmd,
					},
					{
						Name:  "create",
						Usage: "Create a token in the database; it works without a restart",
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Usage: "Name for the token (required)"},
							&cli.StringFlag{Name: "scope", Value: "rw", Usage: "rw (read-write) or ro (read-only)"},
							&cli.StringSliceFlag{Name: "memoryspace", Usage: "Memoryspace the token may use (repeatable; the first is used when a call names none)"},
						},
						Action: tokenCreateCmd,
					},
					{
						Name:   "list",
						Usage:  "List the tokens in the database",
						Action: tokenListCmd,
					},
					{
						Name:      "revoke",
						Usage:     "Stop a database token from working",
						ArgsUsage: "<id>",
						Action:    tokenRevokeCmd,
					},
				},
			},
			{
				Name:  "account",
				Usage: "People who sign in to the dashboard with an e-mail link",
				Commands: []*cli.Command{
					{
						Name:      "create",
						Usage:     "Create an account with a memoryspace of its own",
						ArgsUsage: "<e-mail>",
						Action:    accountCreateCmd,
					},
					{
						Name:   "list",
						Usage:  "List the accounts",
						Action: accountListCmd,
					},
					{
						Name:      "unlimited",
						Usage:     "Lift the limits of an account, or put them back with --off",
						ArgsUsage: "<e-mail>",
						Flags:     []cli.Flag{&cli.BoolFlag{Name: "off", Usage: "hold the account to the limits again"}},
						Action:    accountUnlimitedCmd,
					},
					{
						Name:      "admin",
						Usage:     "Give your own account the default memoryspace too, or take it back with --off",
						ArgsUsage: "<e-mail>",
						Flags:     []cli.Flag{&cli.BoolFlag{Name: "off", Usage: "take the default memoryspace away again"}},
						Action:    accountAdminCmd,
					},
					{
						Name:      "disable",
						Usage:     "Sign an account out and refuse new sign-ins; memories are kept",
						ArgsUsage: "<e-mail>",
						Action:    accountDisableCmd,
					},
					{
						Name:      "delete",
						Usage:     "Remove an account and all its memories for good",
						ArgsUsage: "<e-mail>",
						Flags:     []cli.Flag{&cli.BoolFlag{Name: "yes", Usage: "confirm that nothing has to be kept"}},
						Action:    accountDeleteCmd,
					},
				},
			},
			{
				Name:  "oauth",
				Usage: "OAuth authorization server administration",
				Commands: []*cli.Command{
					{
						Name:  "clients",
						Usage: "OAuth clients that may obtain tokens",
						Commands: []*cli.Command{
							{
								Name:   "list",
								Usage:  "List registered clients",
								Action: oauthClientsListCmd,
							},
							{
								Name:   "add",
								Usage:  "Pre-register a client that cannot register itself",
								Action: oauthClientsAddCmd,
								Flags: []cli.Flag{
									&cli.StringFlag{Name: "name", Aliases: []string{"n"}, Usage: "Display name (required)"},
									&cli.StringSliceFlag{Name: "redirect", Usage: "Registered callback URI (repeatable, required)"},
									&cli.StringFlag{Name: "auth", Value: "secret", Usage: "secret (confidential) or none (public client with PKCE)"},
								},
							},
							{
								Name:      "disable",
								Usage:     "Disable a client and reject its tokens",
								ArgsUsage: "client_id",
								Action:    oauthClientsDisableCmd,
							},
							{
								Name:      "enable",
								Usage:     "Re-enable a disabled client",
								ArgsUsage: "client_id",
								Action:    oauthClientsEnableCmd,
							},
						},
					},
					{
						Name:  "tokens",
						Usage: "OAuth tokens issued by this server",
						Commands: []*cli.Command{
							{
								Name:   "list",
								Usage:  "List issued tokens (metadata only; secrets are stored as digests)",
								Action: oauthTokensListCmd,
								Flags: []cli.Flag{
									&cli.IntFlag{Name: "limit", Value: 50, Usage: "Maximum rows"},
								},
							},
							{
								Name:   "revoke",
								Usage:  "Revoke every token of one client",
								Action: oauthTokensRevokeCmd,
								Flags: []cli.Flag{
									&cli.StringFlag{Name: "client", Aliases: []string{"c"}, Usage: "client_id (required)"},
								},
							},
						},
					},
				},
			},
			{
				Name:  "mcp",
				Usage: "MCP server for agent integration",
				Commands: []*cli.Command{
					{
						Name:   "serve",
						Usage:  "Start MCP server over SSE",
						Action: mcpServeCmd,
						Flags: []cli.Flag{
							&cli.StringFlag{Name: "host", Value: "0.0.0.0"},
							&cli.StringFlag{Name: "port", Value: "8080"},
							&cli.BoolFlag{Name: "with-consolidation", Usage: "Run consolidation in background alongside MCP server"},
							&cli.DurationFlag{Name: "consolidate-interval", Value: 5 * time.Minute, Usage: "Consolidation interval"},
							&cli.StringSliceFlag{Name: "consolidate-namespaces", Usage: "Namespaces to consolidate (default: all)"},
						},
					},
					{
						Name:   "execute",
						Usage:  "Start MCP server over stdio",
						Action: mcpExecuteCmd,
						Flags: []cli.Flag{
							&cli.BoolFlag{Name: "with-consolidation", Usage: "Run consolidation in background alongside MCP server"},
							&cli.DurationFlag{Name: "consolidate-interval", Value: 5 * time.Minute, Usage: "Consolidation interval"},
							&cli.StringSliceFlag{Name: "consolidate-namespaces", Usage: "Namespaces to consolidate (default: all)"},
						},
					},
				},
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

// firstCommand returns the first positional argument, ignoring flags. It is
// used only to let `version` run before the database is opened: the root
// Before hook fires before the subcommand is known, so the argument list is
// the only thing that distinguishes `cortexiq version` from any other command.
func firstCommand(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		return arg
	}
	return ""
}

// skipBootstrap reports whether a command runs without the database. The
// command is not resolved yet when the root Before hook fires, so the argument
// list is the only thing available: that is what firstCommand exists for.
func skipBootstrap(command string) bool {
	switch command {
	case "version", "connect", "disconnect", "hook", "hindsight-convert":
		return true
	default:
		return false
	}
}

// isOfflineTokenCmd reports whether this is a token command that needs no
// database: all of them except the ones that work on stored tokens.
func isOfflineTokenCmd(args []string) bool {
	if firstCommand(args) != "token" {
		return false
	}
	for _, stored := range []string{"create", "list", "revoke"} {
		// The subcommand follows "token" directly; looking further would trip
		// over a flag value such as --name list.
		if i := slices.Index(args, "token"); i+1 < len(args) && args[i+1] == stored {
			return false
		}
	}
	return true
}

// purgeFlags are shared by every purge subcommand.
func purgeFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "reason", Aliases: []string{"r"}, Usage: "Why this is being deleted (recorded in purge_log)"},
		&cli.StringFlag{Name: "actor", Usage: "Who is deleting (default: cli)"},
		&cli.BoolFlag{Name: "dry-run", Usage: "Report what would be removed without removing it"},
	}
}
