package webui

// The administrator's overview of all accounts and their memoryspaces. It only
// shows: names, dates and counts, nothing that is stored in a memoryspace.

import (
	"html/template"
	"log"
	"net/http"

	"github.com/Bojanni050/cortexiq/internal/account"
)

type adminPage struct {
	Email       string
	Customers   []account.Customer
	Unowned     []account.SpaceInfo
	Spaces      int
	Memories    int64
	LLMCalls    int64
	MaxMemories int
	MaxLLMCalls int
}

// admin answers anyone but the administrator as if the page did not exist.
func (l *Login) admin(w http.ResponseWriter, r *http.Request, a account.Account) {
	if !a.Admin {
		http.NotFound(w, r)
		return
	}
	customers, unowned, err := l.accounts.Overview(r.Context())
	if err != nil {
		log.Printf("admin overview: %v", err)
		http.Error(w, "the customers cannot be shown right now", http.StatusServiceUnavailable)
		return
	}
	p := adminPage{
		Email: a.Email, Customers: customers, Unowned: unowned, Spaces: len(unowned),
		MaxMemories: account.MaxMemories, MaxLLMCalls: account.MaxLLMCallsPerDay,
	}
	for _, c := range customers {
		p.Spaces += len(c.Spaces)
		p.Memories += c.Memories
		p.LLMCalls += c.LLMCallsToday
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := adminTemplate.Execute(w, p); err != nil {
		log.Printf("admin page: %v", err)
	}
}

var adminTemplate = template.Must(template.New("admin").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Customers - CortexIQ</title>
<style>
:root { color-scheme: light dark; --bg: #ffffff; --tile: #f3f3f3; --panel: #fafafa; --fg: #171717; --muted: #565656; --line: #d4d4d4; --accent: #087443; }
@media (prefers-color-scheme: dark) { :root { --bg: #111111; --tile: #1f1f1f; --panel: #171717; --fg: #ededed; --muted: #a3a3a3; --line: #383838; --accent: #3ecf8e; } }
* { box-sizing: border-box; }
body { font: 16px/1.5 system-ui, sans-serif; margin: 0; background: var(--bg); color: var(--fg); }
.page { width: min(60rem, 100% - 2rem); margin: 1.5rem auto; }
a { color: var(--accent); }
:focus-visible { outline: 3px solid var(--accent); outline-offset: 2px; }
h1, h2, h3 { margin: 0; }
h1 { font-size: 1.35rem; }
h2 { font-size: 1.1rem; margin: 2rem 0 .75rem; }
h3 { font-size: 1rem; overflow-wrap: anywhere; }
header { display: flex; flex-wrap: wrap; gap: .75rem; align-items: center; justify-content: space-between; margin-bottom: 1.25rem; }
header nav { display: flex; flex-wrap: wrap; gap: .25rem 1rem; align-items: center; }
header nav a { display: inline-flex; align-items: center; min-height: 2.75rem; }
small { color: var(--muted); font-size: .875rem; overflow-wrap: anywhere; }
button { font: inherit; padding: .5rem .75rem; border-radius: .5rem; min-height: 2.75rem; background: transparent; color: inherit; border: 1px solid var(--muted); cursor: pointer; }
.totals { display: grid; gap: 1rem; grid-template-columns: repeat(4, minmax(0, 1fr)); margin: 0; }
.totals div { background: var(--tile); border-radius: 1.25rem; padding: 1rem; display: flex; flex-direction: column; }
.totals dt { color: var(--muted); font-size: .875rem; }
.totals dd { margin: 0; font-size: 1.75rem; font-weight: 600; }
.card { background: var(--tile); border-radius: 1.25rem; padding: 1rem; margin-top: .75rem; }
.card header { margin: 0; gap: .25rem .75rem; justify-content: flex-start; }
.tag { border: 1px solid var(--muted); border-radius: 999px; padding: 0 .6rem; font-size: .8125rem; }
.meta { display: flex; flex-wrap: wrap; gap: .25rem 1.25rem; margin: .5rem 0 0; color: var(--muted); font-size: .9375rem; }
.spaces { list-style: none; margin: .75rem 0 0; padding: 0; background: var(--panel); border-radius: .75rem; }
.spaces li { display: flex; flex-wrap: wrap; gap: .25rem 1rem; align-items: baseline; padding: .5rem .75rem; }
.spaces li + li { border-top: 1px solid var(--line); }
.spaces b { font-weight: 600; min-width: 8rem; overflow-wrap: anywhere; }
.spaces code { font-size: .8125rem; color: var(--muted); overflow-wrap: anywhere; }
.spaces span:last-child { margin-left: auto; }
@media (max-width: 40rem) { .totals { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: .75rem; } }
</style>
</head>
<body>
<div class="page">
<header>
<div><h1>Customers</h1><small>{{.Email}}</small></div>
<nav aria-label="Account">
<a href="/spaces">Your memoryspaces</a>
<a href="/ui">Open dashboard</a>
<a href="/ui/account">Account</a>
<form method="post" action="/ui/logout"><button>Sign out</button></form>
</nav>
</header>

<main>
<dl class="totals">
<div><dt>Accounts</dt><dd>{{len .Customers}}</dd></div>
<div><dt>Memoryspaces</dt><dd>{{.Spaces}}</dd></div>
<div><dt>Memories</dt><dd>{{.Memories}}</dd></div>
<div><dt>AI calls today</dt><dd>{{.LLMCalls}}</dd></div>
</dl>

<h2>Accounts</h2>
{{range $c := .Customers}}
<article class="card">
<header>
<h3>{{$c.Email}}</h3>
{{if $c.Admin}}<span class="tag">admin</span>{{end}}
{{if $c.Unlimited}}<span class="tag">unlimited</span>{{end}}
{{if $c.DisabledAt}}<span class="tag">disabled {{$c.DisabledAt.Format "2 Jan 2006"}}</span>{{end}}
</header>
<p class="meta">
<span>Since {{$c.CreatedAt.Format "2 Jan 2006"}}</span>
<span>Memories: {{$c.Memories}}{{if not $c.Unlimited}} of {{$.MaxMemories}}{{end}}</span>
<span>AI calls today: {{$c.LLMCallsToday}}{{if not $c.Unlimited}} of {{$.MaxLLMCalls}}{{end}}</span>
<span>Tokens: {{$c.Tokens}}</span>
</p>
{{if $c.Spaces}}
<ul class="spaces" aria-label="Memoryspaces of {{$c.Email}}">
{{range $c.Spaces}}<li><b>{{.Label}}</b><code>{{.Name}}</code>{{with .Host}}<small>on {{.}}</small>{{end}}<small>since {{.CreatedAt.Format "2 Jan 2006"}}</small><span>{{.Memories}} memories</span></li>
{{end}}</ul>
{{else}}
<p class="meta">No memoryspaces.</p>
{{end}}
</article>
{{else}}
<p>No accounts yet.</p>
{{end}}

{{if .Unowned}}
<h2>Memoryspaces without an account</h2>
<ul class="spaces">
{{range .Unowned}}<li><b>{{.Name}}</b>{{with .Host}}<small>on {{.}}</small>{{end}}<small>since {{.CreatedAt.Format "2 Jan 2006"}}</small></li>
{{end}}</ul>
{{end}}

<p><small>Memories are counted at each memoryspace's last write. The default memoryspace is not listed.</small></p>
</main>
</div>
</body>
</html>
`))
