package webui

// The page where a signed-in account manages its own memoryspaces and API
// tokens. It takes a session only: an API token cannot make more tokens.

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/clients"
)

// spaceCookie remembers which of its memoryspaces an account has open in the
// dashboard. It is only a wish: ownership is checked on every request.
const spaceCookie = "cxq_space"

func (l *Login) registerAccount(mux *http.ServeMux) {
	signedIn := func(pattern string, h func(http.ResponseWriter, *http.Request, account.Account)) {
		mux.Handle(pattern, securityHeaders(l.csrf.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, ok, err := l.account(r)
			if err != nil {
				log.Printf("account: %v", err)
				http.Error(w, "signing in does not work right now", http.StatusServiceUnavailable)
				return
			}
			if !ok {
				http.Redirect(w, r, "/ui/login", http.StatusSeeOther)
				return
			}
			h(w, r, a)
		}))))
	}
	signedIn("GET /ui/account", func(w http.ResponseWriter, r *http.Request, a account.Account) {
		l.renderAccount(w, r, a, http.StatusOK, accountPage{})
	})
	signedIn("POST /ui/account/spaces", l.createSpace)
	signedIn("POST /ui/account/open", l.openSpace)
	signedIn("POST /ui/account/tokens", l.createToken)
	signedIn("POST /ui/account/tokens/revoke", l.revokeToken)
	signedIn("POST /ui/account/delete", l.deleteAccount)
}

// deleteAccount removes the account and everything in it, once the person has
// typed their own address.
func (l *Login) deleteAccount(w http.ResponseWriter, r *http.Request, a account.Account) {
	if typed, err := account.NormalizeEmail(r.PostFormValue("confirm")); err != nil || typed != a.Email {
		l.renderAccount(w, r, a, http.StatusBadRequest, accountPage{Message: "Nothing was deleted. Type your e-mail address exactly to confirm."})
		return
	}
	// Someone closing the page must not leave the account half deleted.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	gone, err := l.accounts.Delete(ctx, a.Email)
	if l.Forget != nil {
		for _, space := range gone {
			l.Forget(space)
		}
	}
	l.setCookie(w, sessionCookie, "", -1)
	l.setCookie(w, spaceCookie, "", -1)
	if err != nil {
		log.Printf("account %d: delete: %v", a.ID, err)
		render(w, http.StatusServiceUnavailable, loginPage{Title: "Account closed",
			Message: "Your account is closed, but not everything could be removed. Ask the administrator to finish deleting it."})
		return
	}
	render(w, http.StatusOK, loginPage{Title: "Account deleted", Message: "Your account and all its memories are deleted."})
}

// currentSpace is the memoryspace this request's dashboard works on: the one
// chosen, if it is the account's, and otherwise the one it started with.
func (l *Login) currentSpace(r *http.Request, a account.Account) (string, error) {
	c, err := r.Cookie(spaceCookie)
	if err != nil || c.Value == a.Memoryspace {
		return a.Memoryspace, nil
	}
	owns, err := l.accounts.Owns(r.Context(), a.ID, c.Value)
	if err != nil {
		return "", err
	}
	if !owns {
		return a.Memoryspace, nil
	}
	return c.Value, nil
}

func (l *Login) createSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	sp, err := l.accounts.CreateSpace(r.Context(), a.ID, r.PostFormValue("label"))
	if err != nil {
		l.accountError(w, r, a, err)
		return
	}
	// Set the schema up now. When that fails, the first use tries again.
	if l.Provision != nil {
		if err := l.Provision(r.Context(), sp.Name); err != nil {
			log.Printf("account: set up memoryspace %s: %v", sp.Name, err)
		}
	}
	http.Redirect(w, r, "/ui/account", http.StatusSeeOther)
}

func (l *Login) openSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	space := r.PostFormValue("space")
	owns, err := l.accounts.Owns(r.Context(), a.ID, space)
	if err == nil && !owns {
		err = account.ErrNotYours
	}
	if err != nil {
		l.accountError(w, r, a, err)
		return
	}
	l.setCookie(w, spaceCookie, space, int(account.SessionLifetime.Seconds()))
	http.Redirect(w, r, "/ui", http.StatusSeeOther)
}

// createToken answers with the page itself instead of redirecting: the secret is
// shown this once and is stored nowhere.
func (l *Login) createToken(w http.ResponseWriter, r *http.Request, a account.Account) {
	secret, err := l.accounts.CreateToken(r.Context(), a.ID,
		r.PostFormValue("name"), r.PostFormValue("space"), r.PostFormValue("readonly") != "")
	if err != nil {
		l.accountError(w, r, a, err)
		return
	}
	target := clients.Target{Name: "cortexiq", URL: l.publicURL + "/mcp", Token: secret}
	config, err := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{target.Name: target.Entry(clients.AppCursor)},
	}, "", "  ")
	if err != nil {
		l.accountError(w, r, a, err)
		return
	}
	l.renderAccount(w, r, a, http.StatusOK, accountPage{
		Secret: secret,
		Config: string(config),
		Command: "claude mcp add --transport http --scope user " + target.Name + " " + target.URL +
			` --header "Authorization: Bearer ` + secret + `"`,
	})
}

func (l *Login) revokeToken(w http.ResponseWriter, r *http.Request, a account.Account) {
	id, err := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	if err != nil {
		err = auth.ErrTokenNotFound
	} else {
		err = l.accounts.RevokeToken(r.Context(), a.ID, id)
	}
	if err != nil {
		l.accountError(w, r, a, err)
		return
	}
	http.Redirect(w, r, "/ui/account", http.StatusSeeOther)
}

// accountError shows what the person can act on, and logs the rest.
func (l *Login) accountError(w http.ResponseWriter, r *http.Request, a account.Account, err error) {
	status, message := http.StatusBadRequest, ""
	switch {
	case errors.Is(err, account.ErrName):
		message = "A name has 1 to 40 characters."
	case errors.Is(err, account.ErrLabelTaken):
		message = "You already have a memoryspace with this name."
	case errors.Is(err, account.ErrTooMany):
		message = "You are at the maximum. Revoke a token you no longer use."
		if r.URL.Path == "/ui/account/spaces" {
			message = "You are at the maximum number of memoryspaces."
		}
	case errors.Is(err, account.ErrNotYours):
		status, message = http.StatusNotFound, "That memoryspace does not exist."
	case errors.Is(err, auth.ErrTokenNotFound):
		status, message = http.StatusNotFound, "That token does not exist or is already revoked."
	default:
		log.Printf("account %d: %v", a.ID, err)
		status, message = http.StatusServiceUnavailable, "That did not work. Try again later."
	}
	l.renderAccount(w, r, a, status, accountPage{Message: message})
}

type accountPage struct {
	Email   string
	Message string
	// Secret, Command and Config are set right after a token is made.
	Secret  string
	Command string
	Config  string

	Spaces        []accountSpace
	Tokens        []accountToken
	CanAddSpace   bool
	CanAddToken   bool
	MaxSpaces     int
	MaxTokenCount int
	Usage         account.Usage
	MaxMemories   int
	MaxLLMCalls   int
}

type accountSpace struct {
	Name, Label string
	Open        bool
}

type accountToken struct {
	ID                   int64
	Name, Space, Created string
	ReadOnly             bool
}

func (l *Login) renderAccount(w http.ResponseWriter, r *http.Request, a account.Account, status int, p accountPage) {
	spaces, err := l.accounts.Spaces(r.Context(), a.ID)
	var tokens []account.Token
	if err == nil {
		tokens, err = l.accounts.Tokens(r.Context(), a.ID)
	}
	var current string
	if err == nil {
		current, err = l.currentSpace(r, a)
	}
	if err == nil {
		p.Usage, err = l.accounts.Usage(r.Context(), a.ID)
	}
	if err != nil {
		log.Printf("account %d: %v", a.ID, err)
		http.Error(w, "your account cannot be shown right now", http.StatusServiceUnavailable)
		return
	}
	labels := map[string]string{}
	for _, s := range spaces {
		labels[s.Name] = s.Label
		p.Spaces = append(p.Spaces, accountSpace{Name: s.Name, Label: s.Label, Open: s.Name == current})
	}
	for _, t := range tokens {
		p.Tokens = append(p.Tokens, accountToken{
			ID: t.ID, Name: t.Name, ReadOnly: t.ReadOnly,
			Space: labels[t.Memoryspace], Created: t.CreatedAt.Format("2 Jan 2006"),
		})
	}
	p.Email = a.Email
	p.MaxSpaces, p.MaxTokenCount = account.MaxMemoryspaces, account.MaxTokens
	p.MaxMemories, p.MaxLLMCalls = account.MaxMemories, account.MaxLLMCallsPerDay
	p.CanAddSpace = len(spaces) < account.MaxMemoryspaces
	p.CanAddToken = len(tokens) < account.MaxTokens

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := accountTemplate.Execute(w, p); err != nil {
		log.Printf("account page: %v", err)
	}
}

var accountTemplate = template.Must(template.New("account").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Account - CortexIQ</title>
<style>
:root { color-scheme: light dark; }
body { font: 16px/1.5 system-ui, sans-serif; margin: 0; }
main { width: min(40rem, 100% - 2rem); margin: 2rem auto; }
h1 { font-size: 1.4rem; margin: 0; }
h2 { font-size: 1.1rem; margin: 2rem 0 .5rem; }
header, li, .row { display: flex; flex-wrap: wrap; gap: .75rem; align-items: center; }
header { justify-content: space-between; }
ul { list-style: none; padding: 0; margin: 0 0 1rem; }
li { justify-content: space-between; padding: .5rem 0; border-bottom: 1px solid color-mix(in srgb, GrayText 40%, transparent); }
li small { display: block; color: GrayText; }
label { display: block; margin-bottom: .25rem; }
input[type=text], select, button { font: inherit; box-sizing: border-box; padding: .5rem .75rem; border-radius: .5rem; min-height: 2.75rem; }
input[type=text], select { border: 1px solid GrayText; }
button { border: 0; background: #2f4fd1; color: #fff; cursor: pointer; }
button.quiet { background: transparent; color: inherit; border: 1px solid GrayText; }
button.danger { background: #b3261e; }
summary { cursor: pointer; min-height: 2.75rem; }
.row { align-items: flex-end; }
.check { display: flex; gap: .5rem; align-items: center; min-height: 2.75rem; }
.notice { border: 1px solid GrayText; border-radius: .5rem; padding: 1rem; margin-top: 1.5rem; }
pre { white-space: pre-wrap; overflow-wrap: anywhere; user-select: all; background: color-mix(in srgb, GrayText 15%, transparent); padding: .75rem; border-radius: .5rem; font-size: .85rem; }
</style>
</head>
<body>
<main>
<header>
<div><h1>Your account</h1><div>{{.Email}}</div></div>
<div class="row">
<a href="/ui">Open the dashboard</a>
<form method="post" action="/ui/logout"><button class="quiet">Sign out</button></form>
</div>
</header>

{{with .Message}}<p class="notice" role="alert">{{.}}</p>{{end}}

{{if .Secret}}
<section class="notice" role="status">
<h2 style="margin-top:0">Your new token</h2>
<p>Copy it now. It is not shown again.</p>
<pre>{{.Secret}}</pre>
<p>Claude Code: run this command.</p>
<pre>{{.Command}}</pre>
<p>Cursor and other apps: add this to the MCP configuration.</p>
<pre>{{.Config}}</pre>
</section>
{{end}}

<h2>Usage</h2>
<ul>
<li><span>Memories</span><span>{{.Usage.Memories}} of {{.MaxMemories}}</span></li>
<li><span>AI calls today<small>resets at midnight UTC</small></span><span>{{.Usage.LLMCallsToday}} of {{.MaxLLMCalls}}</span></li>
</ul>

<h2>Connect an AI app</h2>
<p>Each app gets its own token. Revoke one and only that app loses access.</p>
{{if .Tokens}}
<ul>
{{range .Tokens}}
<li>
<span>{{.Name}}<small>{{.Space}}{{if .ReadOnly}}, read only{{end}}, made {{.Created}}</small></span>
<form method="post" action="/ui/account/tokens/revoke"><input type="hidden" name="id" value="{{.ID}}"><button class="quiet" aria-label="Revoke {{.Name}}">Revoke</button></form>
</li>
{{end}}
</ul>
{{end}}
{{if .CanAddToken}}
<form method="post" action="/ui/account/tokens" class="row">
<div><label for="token-name">App name</label><input id="token-name" name="name" type="text" maxlength="40" required></div>
<div><label for="token-space">Memoryspace</label><select id="token-space" name="space">{{range .Spaces}}<option value="{{.Name}}"{{if .Open}} selected{{end}}>{{.Label}}</option>{{end}}</select></div>
<label class="check"><input type="checkbox" name="readonly" value="1"> Read only</label>
<button>Make token</button>
</form>
{{else}}
<p>You have {{.MaxTokenCount}} tokens, the maximum.</p>
{{end}}

<h2>Memoryspaces</h2>
<p>Memoryspaces are fully separate: what is stored in one is invisible in another.</p>
<ul>
{{range .Spaces}}
<li>
<span>{{.Label}}{{if .Open}}<small>open in the dashboard</small>{{end}}</span>
<form method="post" action="/ui/account/open"><input type="hidden" name="space" value="{{.Name}}"><button class="quiet" aria-label="Open {{.Label}} in the dashboard">Open</button></form>
</li>
{{end}}
</ul>
{{if .CanAddSpace}}
<form method="post" action="/ui/account/spaces" class="row">
<div><label for="space-label">New memoryspace</label><input id="space-label" name="label" type="text" maxlength="40" required></div>
<button>Create</button>
</form>
{{else}}
<p>You have {{.MaxSpaces}} memoryspaces, the maximum.</p>
{{end}}

<h2>Delete account</h2>
<details>
<summary>Delete my account and everything in it</summary>
<p>This removes your account, all memoryspaces with their memories, and all tokens. It cannot be undone. Copies in server backups disappear later.</p>
<form method="post" action="/ui/account/delete" class="row">
<div><label for="confirm">Type {{.Email}} to confirm</label><input id="confirm" name="confirm" type="text" autocomplete="off" required></div>
<button class="danger">Delete account</button>
</form>
</details>
</main>
</body>
</html>
`))
