package webui

import (
	"context"
	"errors"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/memoryspace"
	"github.com/Bojanni050/cortexiq/internal/scope"
)

const sessionCookie = "cxq_session"

// requestsPerClient caps how many login links one address on the internet can
// ask for within account.LinkLifetime.
const (
	requestsPerClient = 10
	maxLoginBuckets   = 10000
	maxMailInFlight   = 8
)

// Mailer sends the login link.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// Login signs people in to the dashboard with a link sent by e-mail. A session
// reaches the API of the account's own memoryspace and nothing else.
type Login struct {
	accounts *account.Store
	mail     Mailer
	// publicURL is where people reach the dashboard. The link in the mail is
	// built from it, never from the request, which anyone can forge.
	publicURL string
	csrf      *http.CrossOriginProtection
	// Provision sets up a memoryspace an account has just created.
	Provision func(ctx context.Context, memoryspace string) error
	// Brain opens a memoryspace, for the overview of its newest facts.
	Brain func(ctx context.Context, memoryspace string) (*brain.Brain, error)
	// Forget drops what the server holds open for a deleted memoryspace.
	Forget func(memoryspace string)
	// SignupOpen lets anyone with an e-mail address make an account.
	SignupOpen bool

	mu      sync.Mutex
	counts  map[string]int
	reset   time.Time
	sendSem chan struct{}
}

// NewLogin returns an error when publicURL is not an http(s) origin.
func NewLogin(accounts *account.Store, mail Mailer, publicURL string) (*Login, error) {
	publicURL = strings.TrimRight(strings.TrimSpace(publicURL), "/")
	u, err := url.Parse(publicURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" {
		return nil, errors.New("the public URL must look like https://memory.example.com")
	}
	csrf := http.NewCrossOriginProtection()
	if err := csrf.AddTrustedOrigin(publicURL); err != nil {
		return nil, err
	}
	return &Login{
		accounts:  accounts,
		mail:      mail,
		publicURL: publicURL,
		csrf:      csrf,
		sendSem:   make(chan struct{}, maxMailInFlight),
	}, nil
}

func (l *Login) register(mux *http.ServeMux) {
	page := func(h http.HandlerFunc) http.Handler { return securityHeaders(l.csrf.Handler(h)) }
	mux.Handle("/ui/login", page(l.login))
	mux.Handle("/ui/login/verify", page(l.verify))
	mux.Handle("/ui/logout", page(l.logout))
	l.registerAccount(mux)
}

// sessionOr answers a request that carries a session cookie from api, as the
// signed-in account. Everything else, a request with an API token included, goes
// to token.
func (l *Login) sessionOr(token, api http.Handler) http.Handler {
	signedIn := l.csrf.Handler(api)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			a, ok, err := l.account(r)
			if err != nil {
				writeErr(w, http.StatusServiceUnavailable, err)
				return
			}
			if ok {
				space, err := l.currentSpace(r, a)
				if err != nil {
					writeErr(w, http.StatusServiceUnavailable, err)
					return
				}
				// An account without a memoryspace of its own would land in
				// the default one, which only the administrator's own account reaches.
				if space != "" && (space != memoryspace.Default || a.Admin) {
					name, err := memoryspace.Normalize(space)
					if err != nil {
						writeErr(w, http.StatusServiceUnavailable, err)
						return
					}
					p := scope.Principal{Name: a.Email, Memoryspace: name, Memoryspaces: []string{name}}
					signedIn.ServeHTTP(w, r.WithContext(scope.With(r.Context(), p)))
					return
				}
			}
		}
		// Tells the dashboard that there is a sign-in page to send people to.
		w.Header().Set("X-CortexIQ-Login", "/ui/login")
		token.ServeHTTP(w, r)
	})
}

func (l *Login) account(r *http.Request) (account.Account, bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return account.Account{}, false, nil
	}
	return l.accounts.Session(r.Context(), c.Value)
}

func (l *Login) login(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		a, ok, err := l.account(r)
		if err != nil {
			log.Printf("login: %v", err)
		}
		if ok {
			render(w, http.StatusOK, loginPage{Title: "Signed in", Account: a.Email})
			return
		}
		render(w, http.StatusOK, loginPage{Title: "Sign in", Form: true, Signup: l.SignupOpen})
	case http.MethodPost:
		email, err := account.NormalizeEmail(r.PostFormValue("email"))
		if err != nil {
			render(w, http.StatusBadRequest, loginPage{Title: "Sign in", Form: true, Signup: l.SignupOpen, Message: "That is not an e-mail address."})
			return
		}
		if !l.allow(clientAddress(r), time.Now()) {
			render(w, http.StatusTooManyRequests, loginPage{Title: "Sign in", Message: "Too many attempts. Try again in a quarter of an hour."})
			return
		}
		// Looked up and sent after answering, so neither the answer nor its
		// timing says whether the address has an account. Bounded so a flood
		// cannot spawn unbounded SMTP goroutines.
		l.enqueueSend(context.WithoutCancel(r.Context()), email)
		message := "If " + email + " has an account, a login link is on its way. It works once, for 15 minutes."
		if l.SignupOpen {
			message = "A link is on its way to " + email + ". It works once, for 15 minutes."
		}
		render(w, http.StatusOK, loginPage{Title: "Check your mail", Message: message})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (l *Login) enqueueSend(ctx context.Context, email string) {
	if l.sendSem == nil {
		go l.send(ctx, email)
		return
	}
	select {
	case l.sendSem <- struct{}{}:
		go func() {
			defer func() { <-l.sendSem }()
			l.send(ctx, email)
		}()
	default:
		log.Printf("login: mail queue full; dropping send request")
	}
}

func (l *Login) send(ctx context.Context, email string) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	secret, ok, err := l.accounts.NewLoginLink(ctx, email)
	if err != nil {
		log.Printf("login: %v", err)
		return
	}
	subject, intro := "Your CortexIQ login link", "Sign in to CortexIQ:"
	if !ok {
		if !l.SignupOpen {
			return
		}
		secret, ok, err = l.accounts.NewSignupLink(ctx, email)
		if err != nil {
			log.Printf("signup: %v", err)
			return
		}
		if !ok {
			return
		}
		subject, intro = "Create your CortexIQ account", "Create your CortexIQ account:"
	}
	body := intro + "\n\n" +
		l.publicURL + "/ui/login/verify?link=" + secret + "\n\n" +
		"The link works once, for 15 minutes. Did you not ask for it? Then you can ignore this mail.\n"
	if err := l.mail.Send(ctx, email, subject, body); err != nil {
		log.Printf("login: %v", err)
	}
}

// signUp uses a signup link. While signing up is closed there are none to use,
// also not one that was sent before it closed.
func (l *Login) signUp(ctx context.Context, link string) (string, error) {
	if !l.SignupOpen {
		return "", account.ErrLinkInvalid
	}
	// Someone closing the page must not leave the account half made.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	session, a, err := l.accounts.SignUp(ctx, link)
	if err != nil {
		return "", err
	}
	// A failure here is not final: the memoryspace is set up at first use.
	if l.Provision != nil {
		if err := l.Provision(ctx, a.Memoryspace); err != nil {
			log.Printf("signup: set up memoryspace %s: %v", a.Memoryspace, err)
		}
	}
	return session, nil
}

// verify only signs in on a POST: mail scanners open every link in a message,
// and that must not use it up.
func (l *Login) verify(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		render(w, http.StatusOK, loginPage{Title: "Sign in", Link: r.URL.Query().Get("link")})
	case http.MethodPost:
		link := r.PostFormValue("link")
		session, _, err := l.accounts.Redeem(r.Context(), link)
		if errors.Is(err, account.ErrLinkInvalid) {
			session, err = l.signUp(r.Context(), link)
		}
		if errors.Is(err, account.ErrLinkInvalid) {
			render(w, http.StatusForbidden, loginPage{Title: "Sign in", Form: true, Signup: l.SignupOpen, Message: "This login link is used or expired. Ask for a new one."})
			return
		}
		if err != nil {
			log.Printf("login: %v", err)
			render(w, http.StatusServiceUnavailable, loginPage{Title: "Sign in", Message: "Signing in does not work right now. Try the link again later."})
			return
		}
		l.setCookie(w, sessionCookie, session, int(account.SessionLifetime.Seconds()))
		render(w, http.StatusOK, loginPage{Title: "Signed in", Enter: true})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (l *Login) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := l.accounts.EndSession(r.Context(), c.Value); err != nil {
			log.Printf("login: %v", err)
			render(w, http.StatusServiceUnavailable, loginPage{Title: "Signed in", Message: "Signing out failed. Try again."})
			return
		}
	}
	l.setCookie(w, sessionCookie, "", -1)
	http.Redirect(w, r, "/ui/login", http.StatusSeeOther)
}

func (l *Login) setCookie(w http.ResponseWriter, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: strings.HasPrefix(l.publicURL, "https://"),
	})
}

// allow counts requests per client in a fixed window. The counters live in this
// process; a restart resetting them is fine.
func (l *Login) allow(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.After(l.reset) || l.counts == nil {
		l.counts, l.reset = map[string]int{}, now.Add(account.LinkLifetime)
	}
	if _, exists := l.counts[client]; !exists && len(l.counts) >= maxLoginBuckets {
		return false
	}
	l.counts[client]++
	return l.counts[client] <= requestsPerClient
}

// clientAddress is who the rate limit counts. Behind a reverse proxy the peer is
// the proxy, which appends the caller to X-Forwarded-For; only that last entry
// is taken when it parses as an IP, since the caller can write the others.
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			last := strings.TrimSpace(xff[strings.LastIndexByte(xff, ',')+1:])
			if parsed := net.ParseIP(last); parsed != nil {
				return parsed.String()
			}
		}
	}
	return host
}

type loginPage struct {
	Title   string
	Message string
	// Form shows the field asking for an address.
	Form bool
	// Signup says that the form also makes new accounts.
	Signup bool
	// Link is a login link waiting for the button to be pressed.
	Link string
	// Account is who is signed in.
	Account string
	// Enter goes on to the dashboard, after dropping an API token stored in this
	// browser, which would otherwise win over the new session.
	Enter bool
}

var loginTemplate = template.Must(template.New("login").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} - CortexIQ</title>
<style>
:root { color-scheme: light dark; }
body { font: 16px/1.5 system-ui, sans-serif; display: grid; place-items: center; min-height: 100vh; margin: 0; }
main { width: min(22rem, 100% - 3rem); }
img { display: block; margin-bottom: 1rem; }
h1 { font-size: 1.4rem; margin: 0 0 1rem; }
label { display: block; margin-bottom: .25rem; }
input[type=email], button { font: inherit; width: 100%; box-sizing: border-box; padding: .6rem .75rem; border-radius: 0; }
input[type=email] { border: 1px solid GrayText; margin-bottom: .75rem; }
button { border: 0; background: #00647d; color: #fff; cursor: pointer; }
@media (prefers-color-scheme: dark) { body { background: #000000; color: #ffffff; } button { background: #00c4ee; color: #000; } }
</style>
</head>
<body>
<main>
<img src="/ui/brand/mark-96.png" alt="" width="48" height="48">
<h1>{{.Title}}</h1>
{{with .Message}}<p role="status">{{.}}</p>{{end}}
{{if .Form}}
{{if .Signup}}<p>New here? Enter your e-mail address and the link creates your account.</p>{{end}}
<form method="post" action="/ui/login">
<label for="email">E-mail address</label>
<input id="email" name="email" type="email" autocomplete="email" required autofocus>
<button>Send me a login link</button>
</form>
<p><a href="/ui?token">Use an API token instead</a></p>
{{end}}
{{if .Link}}
<form method="post" action="/ui/login/verify">
<input type="hidden" name="link" value="{{.Link}}">
<button autofocus>Sign in</button>
</form>
{{end}}
{{if .Account}}
<p>You are signed in as {{.Account}}.</p>
<p><a href="/spaces">Your memoryspaces</a></p>
<p><a href="/ui/account">Account and tokens</a></p>
<form method="post" action="/ui/logout"><button>Sign out</button></form>
{{end}}
{{if .Enter}}
<p><a href="/spaces">Your memoryspaces</a></p>
<script>
try { localStorage.removeItem('cortexiq_token'); localStorage.setItem('cq.account', '1'); } catch (e) {}
location.replace('/spaces');
</script>
{{end}}
</main>
</body>
</html>
`))

func render(w http.ResponseWriter, status int, p loginPage) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := loginTemplate.Execute(w, p); err != nil {
		log.Printf("login page: %v", err)
	}
}
