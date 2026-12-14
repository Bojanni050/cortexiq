package webui

// The page a person lands on after signing in: what they have used, and their
// memoryspaces with the newest facts of each. Choosing one opens the dashboard on
// it. Memoryspaces are made, renamed and deleted here.

import (
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
)

const recentFactsPerSpace = 5

type spacesPage struct {
	Email   string
	Message string
	Spaces  []spaceOverview

	Usage       account.Usage
	Unlimited   bool
	MaxMemories int
	MaxLLMCalls int
	Tokens      int
	MaxTokens   int
	MaxSpaces   int
	CanAdd      bool
	// CanDelete is false for the only memoryspace.
	CanDelete bool
}

type spaceOverview struct {
	Name, Label string
	Total       int
	Facts       []overviewFact
	// Default is the default memoryspace, which cannot be renamed or deleted here.
	Default bool
	// Unreadable keeps one broken database from hiding the other memoryspaces.
	Unreadable bool
}

type overviewFact struct {
	Content, Created string
}

func (l *Login) spaces(w http.ResponseWriter, r *http.Request, a account.Account) {
	l.renderSpaces(w, r, a, http.StatusOK, "")
}

func (l *Login) renderSpaces(w http.ResponseWriter, r *http.Request, a account.Account, status int, message string) {
	owned, err := l.accounts.Spaces(r.Context(), a.ID)
	var tokens []account.Token
	if err == nil {
		tokens, err = l.accounts.Tokens(r.Context(), a.ID)
	}
	p := spacesPage{
		Email: a.Email, Message: message, Tokens: len(tokens),
		MaxMemories: account.MaxMemories, MaxLLMCalls: account.MaxLLMCallsPerDay,
		MaxTokens: account.MaxTokens, MaxSpaces: account.MaxMemoryspaces,
		CanAdd: a.Unlimited || len(owned) < account.MaxMemoryspaces, CanDelete: len(owned) > 1,
		Unlimited: a.Unlimited,
	}
	if err == nil {
		p.Usage, err = l.accounts.Usage(r.Context(), a.ID)
	}
	if err != nil {
		log.Printf("account %d: %v", a.ID, err)
		http.Error(w, "your memoryspaces cannot be shown right now", http.StatusServiceUnavailable)
		return
	}
	if a.Admin {
		owned = append([]account.Space{{Name: memoryspace.Default, Label: memoryspace.Default}}, owned...)
	}
	for _, s := range owned {
		o := spaceOverview{Name: s.Name, Label: s.Label, Default: s.Name == memoryspace.Default}
		if err := l.recentFacts(r.Context(), &o); err != nil {
			log.Printf("account %d: recent facts of %s: %v", a.ID, s.Name, err)
			o.Unreadable = true
		}
		p.Spaces = append(p.Spaces, o)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := spacesTemplate.Execute(w, p); err != nil {
		log.Printf("memoryspaces page: %v", err)
	}
}

// recentFacts fills in the facts that hold now. The caller has established that
// the account owns the memoryspace.
func (l *Login) recentFacts(ctx context.Context, o *spaceOverview) error {
	if l.Brain == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, err := l.Brain(ctx, o.Name)
	if err != nil {
		return err
	}
	all, now := []string{"/"}, time.Now()
	facts, err := b.QueryFactsWindow(ctx, all, nil, nil, nil, &now, nil, nil, nil, nil, brain.Pagination{Limit: recentFactsPerSpace})
	if err != nil {
		return err
	}
	o.Total, err = b.CountFactsWindow(ctx, all, nil, nil, nil, &now, nil, nil, nil, nil)
	if err != nil {
		return err
	}
	for _, f := range facts {
		o.Facts = append(o.Facts, overviewFact{Content: f.Content, Created: f.CreatedAt.Format("2 Jan 2006")})
	}
	return nil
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
	http.Redirect(w, r, "/ui/spaces", http.StatusSeeOther)
}

func (l *Login) openSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	space := r.PostFormValue("space")
	may, err := l.mayUse(r.Context(), a, space)
	if err == nil && !may {
		err = account.ErrNotYours
	}
	if err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	l.setCookie(w, spaceCookie, space, int(account.SessionLifetime.Seconds()))
	http.Redirect(w, r, "/ui", http.StatusSeeOther)
}

func (l *Login) renameSpace(w http.ResponseWriter, r *http.Request, a account.Account) {
	if err := l.accounts.RenameSpace(r.Context(), a.ID, r.PostFormValue("space"), r.PostFormValue("label")); err != nil {
		l.spaceError(w, r, a, err)
		return
	}
	http.Redirect(w, r, "/ui/spaces", http.StatusSeeOther)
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
		l.renderSpaces(w, r, a, http.StatusBadRequest, "Nothing was deleted. Type the name of the memoryspace exactly to confirm.")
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
	http.Redirect(w, r, "/ui/spaces", http.StatusSeeOther)
}

// spaceError shows what the person can act on, and logs the rest.
func (l *Login) spaceError(w http.ResponseWriter, r *http.Request, a account.Account, err error) {
	status, message := http.StatusBadRequest, ""
	switch {
	case errors.Is(err, account.ErrName):
		message = "A name has 1 to 40 characters."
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
	l.renderSpaces(w, r, a, status, message)
}

var spacesTemplate = template.Must(template.New("spaces").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Memoryspaces - CortexIQ</title>
<style>
:root { color-scheme: light dark; }
body { font: 16px/1.5 system-ui, sans-serif; margin: 0; }
main { width: min(40rem, 100% - 2rem); margin: 2rem auto; }
h1 { font-size: 1.4rem; margin: 0; }
h2 { font-size: 1.1rem; margin: 0; overflow-wrap: anywhere; }
header, .row { display: flex; flex-wrap: wrap; gap: .75rem; align-items: center; justify-content: space-between; }
header { margin-bottom: 1.5rem; }
section { border: 1px solid color-mix(in srgb, GrayText 50%, transparent); border-radius: .75rem; padding: 1rem; margin-bottom: 1rem; }
dl { display: grid; grid-template-columns: repeat(auto-fit, minmax(8rem, 1fr)); gap: .75rem; margin: 0 0 1.5rem; }
dt { color: GrayText; font-size: .875rem; }
dd { margin: 0; font-size: 1.1rem; }
ul { list-style: none; padding: 0; margin: .75rem 0 0; }
li { padding: .5rem 0; border-top: 1px solid color-mix(in srgb, GrayText 30%, transparent); overflow-wrap: anywhere; }
small { display: block; color: GrayText; }
label { display: block; margin-bottom: .25rem; }
input[type=text], button { font: inherit; box-sizing: border-box; padding: .5rem .75rem; border-radius: .5rem; min-height: 2.75rem; }
input[type=text] { border: 1px solid GrayText; max-width: 100%; }
button { border: 0; background: #2f4fd1; color: #fff; cursor: pointer; }
button.quiet { background: transparent; color: inherit; border: 1px solid GrayText; }
button.danger { background: #b3261e; }
summary { cursor: pointer; min-height: 2.75rem; display: list-item; align-content: center; }
details form.row { justify-content: flex-start; align-items: flex-end; margin-bottom: .75rem; }
.notice { border: 1px solid GrayText; border-radius: .5rem; padding: 1rem; }
</style>
</head>
<body>
<main>
<header>
<div><h1>Your memoryspaces</h1><div>{{.Email}}</div></div>
<div class="row">
<a href="/ui/account">Account and tokens</a>
<form method="post" action="/ui/logout"><button class="quiet">Sign out</button></form>
</div>
</header>

{{with .Message}}<p class="notice" role="alert">{{.}}</p>{{end}}

<dl aria-label="Usage">
<div><dt>Memories</dt><dd>{{.Usage.Memories}} of {{if .Unlimited}}unlimited{{else}}{{.MaxMemories}}{{end}}</dd></div>
<div><dt>AI calls today</dt><dd>{{.Usage.LLMCallsToday}} of {{if .Unlimited}}unlimited{{else}}{{.MaxLLMCalls}}{{end}}</dd></div>
<div><dt>Memoryspaces</dt><dd>{{len .Spaces}} of {{if .Unlimited}}unlimited{{else}}{{.MaxSpaces}}{{end}}</dd></div>
<div><dt>App tokens</dt><dd>{{.Tokens}} of {{if .Unlimited}}unlimited{{else}}{{.MaxTokens}}{{end}}</dd></div>
</dl>

{{range $i, $s := .Spaces}}
<section>
<div class="row">
<div><h2>{{.Label}}</h2>{{if not .Unreadable}}<small>{{.Total}} {{if eq .Total 1}}fact{{else}}facts{{end}}</small>{{end}}</div>
<form method="post" action="/ui/account/open"><input type="hidden" name="space" value="{{.Name}}"><button aria-label="Open {{.Label}}">Open</button></form>
</div>
{{if .Unreadable}}
<p>The facts of this memoryspace cannot be read right now.</p>
{{else if .Facts}}
<ul>
{{range .Facts}}<li>{{.Content}}<small>{{.Created}}</small></li>{{end}}
</ul>
{{else}}
<p>No facts yet. They appear after your AI app has stored memories and these are processed.</p>
{{end}}
{{if not .Default}}
<details>
<summary>Rename{{if $.CanDelete}} or delete{{end}}</summary>
<form method="post" action="/ui/account/spaces/rename" class="row">
<input type="hidden" name="space" value="{{.Name}}">
<div><label for="rename-{{$i}}">Name</label><input id="rename-{{$i}}" name="label" type="text" maxlength="40" value="{{.Label}}" required></div>
<button class="quiet">Rename</button>
</form>
{{if $.CanDelete}}
<p>Deleting removes this memoryspace with all its memories and the tokens that reach it. It cannot be undone.</p>
<form method="post" action="/ui/account/spaces/delete" class="row">
<input type="hidden" name="space" value="{{.Name}}">
<div><label for="delete-{{$i}}">Type {{.Label}} to confirm</label><input id="delete-{{$i}}" name="confirm" type="text" autocomplete="off" required></div>
<button class="danger">Delete memoryspace</button>
</form>
{{end}}
</details>
{{end}}
</section>
{{end}}

{{if .CanAdd}}
<form method="post" action="/ui/account/spaces" class="row" style="justify-content:flex-start;align-items:flex-end">
<div><label for="space-label">New memoryspace</label><input id="space-label" name="label" type="text" maxlength="40" required></div>
<button>Create</button>
</form>
{{else}}
<p>You have {{.MaxSpaces}} memoryspaces, the maximum.</p>
{{end}}
</main>
</body>
</html>
`))
