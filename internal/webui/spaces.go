package webui

// The page a person lands on after signing in: one memoryspace at a glance, at
// its own address /spaces/<name>. The name is the account's own label, unique per
// account only; who is asking comes from the session, never from the address.
// Memoryspaces are made, renamed and deleted here as well.

import (
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
)

const latestFactsShown = 5

type spacePage struct {
	Email   string
	Admin   bool
	Message string

	// Space is the memoryspace shown, Spaces every one the account reaches.
	Space  spaceLink
	Spaces []spaceLink
	View   spaceView

	Usage account.Usage
	// Owned counts the memoryspaces against the limit; the default one is not among them.
	Owned       int
	Unlimited   bool
	MaxMemories int
	MaxLLMCalls int
	MaxSpaces   int
	CanAdd      bool
	// CanDelete is false for the only memoryspace.
	CanDelete bool
}

type spaceLink struct {
	Name, Label, URL string
	Current          bool
	// Default is the default memoryspace, which cannot be renamed or deleted here.
	Default bool
}

// spaceView is what one memoryspace holds.
type spaceView struct {
	// Unreadable keeps a broken database from taking the whole page down.
	Unreadable bool

	Status, StatusDetail string
	Busy                 bool

	Facts, Episodes, MentalModels, Hypotheses int
	// Waiting counts the corroborated hypotheses: those wait for the person.
	Waiting int

	Latest []overviewFact
	Graph  graphDrawing
}

type overviewFact struct {
	Content, Created string
}

func spaceURL(label string) string { return "/spaces/" + url.PathEscape(label) }

// reachable lists the memoryspaces the account reaches. Only the administrator's
// own account reaches the default one.
func (l *Login) reachable(ctx context.Context, a account.Account) ([]spaceLink, int, error) {
	owned, err := l.accounts.Spaces(ctx, a.ID)
	if err != nil {
		return nil, 0, err
	}
	var all []spaceLink
	if a.Admin {
		all = append(all, spaceLink{Name: memoryspace.Default, Label: memoryspace.Default, URL: spaceURL(memoryspace.Default), Default: true})
	}
	for _, s := range owned {
		all = append(all, spaceLink{Name: s.Name, Label: s.Label, URL: spaceURL(s.Label)})
	}
	return all, len(owned), nil
}

// spacesHome sends the visitor on to the memoryspace the dashboard works on.
func (l *Login) spacesHome(w http.ResponseWriter, r *http.Request, a account.Account) {
	all, _, err := l.reachable(r.Context(), a)
	var current string
	if err == nil {
		current, err = l.currentSpace(r, a)
	}
	if err != nil || len(all) == 0 {
		log.Printf("account %d: memoryspaces: %v", a.ID, err)
		http.Error(w, "your memoryspaces cannot be shown right now", http.StatusServiceUnavailable)
		return
	}
	target := all[0].URL
	for _, s := range all {
		if s.Name == current {
			target = s.URL
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// space shows one memoryspace, and makes it the one the dashboard works on.
func (l *Login) space(w http.ResponseWriter, r *http.Request, a account.Account) {
	l.renderSpace(w, r, a, r.PathValue("name"), http.StatusOK, "")
}

// renderSpace shows the memoryspace with this label. An empty label, or one the
// account does not have, shows the one the dashboard works on instead.
func (l *Login) renderSpace(w http.ResponseWriter, r *http.Request, a account.Account, label string, status int, message string) {
	all, owned, err := l.reachable(r.Context(), a)
	var current string
	if err == nil {
		current, err = l.currentSpace(r, a)
	}
	p := spacePage{
		Email: a.Email, Admin: a.Admin, Message: message, Unlimited: a.Unlimited,
		MaxMemories: account.MaxMemories, MaxLLMCalls: account.MaxLLMCallsPerDay, MaxSpaces: account.MaxMemoryspaces, Owned: owned,
		CanAdd: a.Unlimited || owned < account.MaxMemoryspaces, CanDelete: owned > 1,
	}
	if err == nil {
		p.Usage, err = l.accounts.Usage(r.Context(), a.ID)
	}
	if err != nil || len(all) == 0 {
		log.Printf("account %d: %v", a.ID, err)
		http.Error(w, "your memoryspaces cannot be shown right now", http.StatusServiceUnavailable)
		return
	}
	shown := -1
	for i, s := range all {
		if s.Label == label {
			shown = i
			break
		}
	}
	found := shown >= 0
	if !found {
		if label != "" {
			status, p.Message = http.StatusNotFound, "That memoryspace does not exist."
		}
		shown = 0
		for i, s := range all {
			if s.Name == current {
				shown = i
			}
		}
	}
	all[shown].Current = true
	p.Space, p.Spaces = all[shown], all
	if found && r.Method == http.MethodGet {
		l.setCookie(w, spaceCookie, p.Space.Name, int(account.SessionLifetime.Seconds()))
	}
	if p.View, err = l.spaceView(r.Context(), p.Space.Name); err != nil {
		log.Printf("account %d: memoryspace %s: %v", a.ID, p.Space.Name, err)
		p.View = spaceView{Unreadable: true, Status: "Unreachable", StatusDetail: "This memoryspace cannot be read right now."}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := spaceTemplate.Execute(w, p); err != nil {
		log.Printf("memoryspace page: %v", err)
	}
}

// spaceView reads one memoryspace. The caller has established that the account
// reaches it.
func (l *Login) spaceView(ctx context.Context, name string) (v spaceView, err error) {
	if l.Brain == nil {
		return v, errors.New("no memoryspace reader")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := l.Brain(ctx, name)
	if err != nil {
		return v, err
	}
	all, now := []string{"/"}, time.Now()

	backlog, err := b.ConsolidationStatus(ctx, all)
	if err != nil {
		return v, err
	}
	v.Status, v.StatusDetail = "Healthy", "All episodes processed"
	if n := backlog.PendingEpisodes; n > 0 {
		v.Status, v.Busy = "Consolidating", true
		v.StatusDetail = plural(n, "episode", "episodes") + " waiting"
	}

	facts, err := b.QueryFactsWindow(ctx, all, nil, nil, nil, &now, nil, nil, nil, nil, brain.Pagination{Limit: latestFactsShown})
	if err != nil {
		return v, err
	}
	for _, f := range facts {
		v.Latest = append(v.Latest, overviewFact{Content: f.Content, Created: f.CreatedAt.Format("2 Jan 2006")})
	}
	if v.Facts, err = b.CountFactsWindow(ctx, all, nil, nil, nil, &now, nil, nil, nil, nil); err != nil {
		return v, err
	}
	if v.Episodes, err = b.CountEpisodes(ctx, all, nil); err != nil {
		return v, err
	}
	if v.MentalModels, err = b.CountMentalModels(ctx, all, nil); err != nil {
		return v, err
	}
	for _, state := range []string{"proposed", "testing", "corroborated"} {
		n, err := b.CountHypotheses(ctx, all, state)
		if err != nil {
			return v, err
		}
		v.Hypotheses += n
		if state == "corroborated" {
			v.Waiting = n
		}
	}
	graph, err := b.QueryGraph(ctx, all, brain.GraphOptions{MaxNodes: graphNodes})
	if err != nil {
		return v, err
	}
	v.Graph = drawGraph(graph)
	return v, nil
}

func (l *Login) createSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	sp, err := l.accounts.CreateSpace(r.Context(), a.ID, r.PostFormValue("label"))
	if err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	// Set the schema up now. When that fails, the first use tries again.
	if l.Provision != nil {
		if err := l.Provision(r.Context(), sp.Name); err != nil {
			log.Printf("account: set up memoryspace %s: %v", sp.Name, err)
		}
	}
	http.Redirect(w, r, spaceURL(sp.Label), http.StatusSeeOther)
}

func (l *Login) renameSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	label := strings.TrimSpace(r.PostFormValue("label"))
	if err := l.accounts.RenameSpace(r.Context(), a.ID, r.PostFormValue("space"), label); err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	http.Redirect(w, r, spaceURL(label), http.StatusSeeOther)
}

// deleteSpace removes one memoryspace, once the person has typed its name.
func (l *Login) deleteSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	space := r.PostFormValue("space")
	owned, err := l.accounts.Spaces(r.Context(), a.ID)
	if err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	label := ""
	for _, s := range owned {
		if s.Name == space {
			label = s.Label
		}
	}
	if label == "" {
		l.spaceError(w, r, a, account.ErrNotYours)
		return
	}
	if strings.TrimSpace(r.PostFormValue("confirm")) != label {
		l.renderSpace(w, r, a, label, http.StatusBadRequest, "Nothing was deleted. Type the name of the memoryspace exactly to confirm.")
		return
	}
	// Someone closing the page must not leave it half deleted.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	if err := l.accounts.DeleteSpace(ctx, a.ID, space); err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	if l.Forget != nil {
		l.Forget(space)
	}
	// The account may have just lost the memoryspace a is carrying.
	http.Redirect(w, r, "/spaces", http.StatusSeeOther)
}

// spaceError shows what the person can act on, and logs the rest.
func (l *Login) spaceError(w http.ResponseWriter, r *http.Request, a account.Account, err error) {
	status, message := http.StatusBadRequest, ""
	switch {
	case errors.Is(err, account.ErrName):
		message = "A name has 1 to 40 characters."
	case errors.Is(err, account.ErrReservedName):
		message = `The names "default", "." and ".." are reserved.`
	case errors.Is(err, account.ErrLabelTaken):
		message = "You already have a memoryspace with this name."
	case errors.Is(err, account.ErrTooMany):
		message = "You are at the maximum number of memoryspaces."
	case errors.Is(err, account.ErrLastSpace):
		message = "This is your only memoryspace. To remove it, delete your account."
	case errors.Is(err, account.ErrNotYours):
		status, message = http.StatusNotFound, "That memoryspace does not exist."
	default:
		log.Printf("account %d: %v", a.ID, err)
		status, message = http.StatusServiceUnavailable, "That did not work. Try again later."
	}
	l.renderSpace(w, r, a, "", status, message)
}

var spaceTemplate = template.Must(template.New("space").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Space.Label}} - CortexIQ</title>
<style>
:root { color-scheme: light dark; --bg: #ffffff; --tile: #f3f3f3; --panel: #fafafa; --fg: #171717; --muted: #565656; --line: #d4d4d4; --accent: #087443; }
@media (prefers-color-scheme: dark) { :root { --bg: #111111; --tile: #1f1f1f; --panel: #171717; --fg: #ededed; --muted: #a3a3a3; --line: #383838; --accent: #3ecf8e; } }
* { box-sizing: border-box; }
body { font: 16px/1.5 system-ui, sans-serif; margin: 0; background: var(--bg); color: var(--fg); }
.page { width: min(72rem, 100% - 2rem); margin: 1.5rem auto; }
a { color: var(--accent); }
:focus-visible { outline: 3px solid var(--accent); outline-offset: 2px; }
h1, h2 { margin: 0; }
.sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
h2 { font-size: 1rem; }
header { display: flex; flex-wrap: wrap; gap: .75rem; align-items: flex-start; justify-content: space-between; margin-bottom: 1.25rem; }
header nav { display: flex; flex-wrap: wrap; gap: .25rem 1rem; align-items: center; justify-content: flex-end; }
header nav a { display: inline-flex; align-items: center; min-height: 2.75rem; }
header nav small { flex-basis: 100%; text-align: right; }
small { color: var(--muted); font-size: .875rem; overflow-wrap: anywhere; }
input[type=text], button { font: inherit; padding: .5rem .75rem; border-radius: .5rem; min-height: 2.75rem; max-width: 100%; }
input[type=text] { border: 1px solid var(--muted); background: var(--panel); color: var(--fg); }
button { border: 0; background: #087443; color: #fff; cursor: pointer; }
button.quiet { background: transparent; color: inherit; border: 1px solid var(--muted); }
button.danger { background: #b3261e; }
@media (prefers-color-scheme: dark) { button { background: #3ecf8e; color: #05231a; } button.danger { color: #fff; } button.quiet { background: transparent; color: inherit; } }
label { display: block; margin-bottom: .25rem; }
summary { cursor: pointer; min-height: 2.75rem; align-content: center; }
form.row { display: flex; flex-wrap: wrap; gap: .75rem; align-items: flex-end; margin: .5rem 0; }
.switch { position: relative; }
.switch > summary { font-size: 1.35rem; overflow-wrap: anywhere; }
.switch > div { position: absolute; z-index: 1; left: 0; width: min(20rem, 100vw - 2rem); background: var(--panel); border: 1px solid var(--line); border-radius: .75rem; padding: .5rem 1rem; }
.switch ul { list-style: none; margin: 0; padding: 0; }
.switch li a { display: flex; align-items: center; min-height: 2.75rem; overflow-wrap: anywhere; }
.switch [aria-current] { font-weight: 700; }
.grid { display: grid; gap: 1rem; grid-template-columns: minmax(0, 2fr) minmax(0, 1fr); grid-template-areas: "tiles knowledge" "latest usage"; }
.tiles { grid-area: tiles; display: grid; gap: 1rem; grid-template-columns: repeat(3, minmax(0, 1fr)); }
.tile, .box { background: var(--tile); border-radius: 1.25rem; padding: 1rem; }
.tile { display: flex; flex-direction: column; align-items: center; text-align: center; min-height: 10rem; color: var(--fg); text-decoration: none; }
a.tile:hover, a.tile:focus-visible { box-shadow: inset 0 0 0 2px var(--accent); }
.tile b { margin: auto 0; font-size: 2.25rem; font-weight: 600; line-height: 1.1; }
.tile b.word { font-size: 1.35rem; overflow-wrap: anywhere; }
.tile small { min-height: 1.3em; }
.latest { grid-area: latest; }
.latest ul { list-style: none; margin: .75rem 0 0; padding: 0; }
.latest li { padding: .5rem 0; border-top: 1px solid var(--line); overflow-wrap: anywhere; }
.latest li small { display: block; }
.knowledge { grid-area: knowledge; background: #0a0a0a; color: #ededed; border: 1px solid #262626; display: flex; flex-direction: column; text-decoration: none; }
.knowledge h2 { font-size: 1.6rem; }
.knowledge svg { width: 100%; height: auto; margin: auto 0; }
.knowledge line { stroke: #6e6e6e; stroke-width: 2; }
.knowledge circle { fill: #171717; stroke: #3ecf8e; stroke-width: 3; }
.knowledge p { margin: auto 0; color: #a3a3a3; text-align: center; }
.knowledge small { color: #a3a3a3; }
.usage { grid-area: usage; align-self: start; }
.usage dl { margin: 0; }
.usage div { display: flex; justify-content: space-between; gap: 1rem; padding: .35rem 0; }
.usage dt { color: var(--muted); }
.usage dd { margin: 0; font-weight: 600; text-align: right; }
.notice { border: 1px solid var(--muted); border-radius: .5rem; padding: .75rem 1rem; }
.manage { margin-top: 1rem; }
@media (max-width: 52rem) {
.grid { grid-template-columns: minmax(0, 1fr); grid-template-areas: "tiles" "latest" "knowledge" "usage"; }
.tiles { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .75rem; }
.tile { min-height: 8rem; }
}
</style>
</head>
<body>
<div class="page">
<header>
<div>
<h1 class="sr">Memoryspace {{.Space.Label}}</h1>
<details class="switch">
<summary>Space: {{.Space.Label}}</summary>
<div>
<ul aria-label="Your memoryspaces">
{{range .Spaces}}<li><a href="{{.URL}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a></li>
{{end}}</ul>
{{if .CanAdd}}
<form method="post" action="/ui/account/spaces" class="row">
<div><label for="space-label">New memoryspace</label><input id="space-label" name="label" type="text" maxlength="40" required></div>
<button>Create</button>
</form>
{{else}}
<p><small>You have {{.MaxSpaces}} memoryspaces, the maximum.</small></p>
{{end}}
</div>
</details>
</div>
<nav aria-label="Account">
<a href="/ui">Open dashboard</a>
{{if .Admin}}<a href="/ui/admin">Customers</a>{{end}}
<a href="/ui/account">{{if .Admin}}Admin{{else}}Account{{end}}</a>
<form method="post" action="/ui/logout"><button class="quiet">Sign out</button></form>
<small>{{.Email}}</small>
</nav>
</header>

{{with .Message}}<p class="notice" role="alert">{{.}}</p>{{end}}

<main>
{{$v := .View}}
<div class="grid">
<div class="tiles">
<a class="tile" href="/ui#status"><h2>Memory Status</h2><b class="word">{{$v.Status}}</b><small>{{$v.StatusDetail}}</small></a>
<a class="tile" href="/ui#facts"><h2>Facts</h2><b>{{if $v.Unreadable}}-{{else}}{{$v.Facts}}{{end}}</b><small></small></a>
<a class="tile" href="/ui#episodes"><h2>Episodes</h2><b>{{if $v.Unreadable}}-{{else}}{{$v.Episodes}}{{end}}</b><small></small></a>
<a class="tile" href="/ui#mental"><h2>Mental Models</h2><b>{{if $v.Unreadable}}-{{else}}{{$v.MentalModels}}{{end}}</b><small></small></a>
<a class="tile" href="/ui#hypotheses"><h2>Hypotheses</h2><b>{{if $v.Unreadable}}-{{else}}{{$v.Hypotheses}}{{end}}</b><small>not yet settled</small></a>
<a class="tile" href="/ui#hypotheses"><h2>Waiting for You</h2><b>{{if $v.Unreadable}}-{{else}}{{$v.Waiting}}{{end}}</b><small>to confirm or reject</small></a>
</div>

<a class="box knowledge" href="/ui#graph">
<h2>Knowledge</h2>
{{if $v.Graph.Nodes}}
<svg viewBox="0 0 320 240" role="img" aria-label="Knowledge graph">
{{range $v.Graph.Edges}}<line x1="{{.X1}}" y1="{{.Y1}}" x2="{{.X2}}" y2="{{.Y2}}"/>{{end}}
{{range $v.Graph.Nodes}}<circle cx="{{.X}}" cy="{{.Y}}" r="{{.R}}"><title>{{.Label}}</title></circle>{{end}}
</svg>
<small>{{$v.Graph.Entities}} entities, {{$v.Graph.Relations}} relations</small>
{{else}}
<p>{{if $v.Unreadable}}Not available right now.{{else}}No relations yet.{{end}}</p>
{{end}}
</a>

<section class="box latest">
<h2>Latest Facts</h2>
{{if $v.Latest}}
<ul>
{{range $v.Latest}}<li>{{.Content}}<small>{{.Created}}</small></li>
{{end}}</ul>
{{else if $v.Unreadable}}
<p>The facts of this memoryspace cannot be read right now.</p>
{{else}}
<p>No facts yet. They appear after your AI app has stored memories and these are processed.</p>
{{end}}
</section>

<section class="box usage" aria-label="Usage">
<dl>
<div><dt>Memories</dt><dd>{{.Usage.Memories}} of {{if .Unlimited}}unlimited{{else}}{{.MaxMemories}}{{end}}</dd></div>
<div><dt>AI calls today</dt><dd>{{.Usage.LLMCallsToday}} of {{if .Unlimited}}unlimited{{else}}{{.MaxLLMCalls}}{{end}}</dd></div>
<div><dt>Spaces</dt><dd>{{.Owned}} of {{if .Unlimited}}unlimited{{else}}{{.MaxSpaces}}{{end}}</dd></div>
</dl>
</section>
</div>

{{if not .Space.Default}}
<details class="manage">
<summary>Rename{{if .CanDelete}} or delete{{end}} {{.Space.Label}}</summary>
<form method="post" action="/ui/account/spaces/rename" class="row">
<input type="hidden" name="space" value="{{.Space.Name}}">
<div><label for="rename">Name</label><input id="rename" name="label" type="text" maxlength="40" value="{{.Space.Label}}" required></div>
<button class="quiet">Rename</button>
</form>
{{if .CanDelete}}
<p>Deleting removes this memoryspace with all its memories and the tokens that reach it. It cannot be undone.</p>
<form method="post" action="/ui/account/spaces/delete" class="row">
<input type="hidden" name="space" value="{{.Space.Name}}">
<div><label for="delete">Type {{.Space.Label}} to confirm</label><input id="delete" name="confirm" type="text" autocomplete="off" required></div>
<button class="danger">Delete memoryspace</button>
</form>
{{end}}
</details>
{{end}}
</main>
</div>
</body>
</html>
`))

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
