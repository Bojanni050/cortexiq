package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/bootstrap"
	"github.com/Bojanni050/cortexiq/internal/mailer"
	"github.com/Bojanni050/cortexiq/internal/webui"
	"github.com/jackc/pgx/v5"
)

type sentMail struct{ to, body string }

type fakeMailer chan sentMail

func (f fakeMailer) Send(_ context.Context, to, _, body string) error {
	f <- sentMail{to, body}
	return nil
}

// Signing in by e-mail link, and the point of it: account A sees nothing of
// account B, and neither sees the administrator's memories.
func TestAccountSignInIntegration(t *testing.T) {
	dsn := os.Getenv("CORTEXIQ_TEST_DSN")
	if dsn == "" {
		t.Skip("CORTEXIQ_TEST_DSN not set")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = admin.Close(ctx) })
	main := fmt.Sprintf("cortexiq_acit_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+main); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		rows, err := admin.Query(ctx, "SELECT datname FROM pg_database WHERE starts_with(datname, $1)", main)
		if err != nil {
			t.Logf("list databases: %v", err)
			return
		}
		names, _ := pgx.CollectRows(rows, pgx.RowTo[string])
		for _, name := range names {
			if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
				t.Logf("drop %s: %v", name, err)
			}
		}
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	u.Path = "/" + main

	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/chat/completions") {
			_, _ = w.Write([]byte(`{"id":"x","object":"chat.completion","created":0,"model":"test","choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"Een antwoord."}}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/embeddings") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"object":"list","data":[{"object":"embedding","index":0,"embedding":[1,0,0,0]}],"model":"test","usage":{"prompt_tokens":1,"total_tokens":1}}`))
	}))
	t.Cleanup(models.Close)

	for k, v := range map[string]string{
		"CORTEXIQCONFIG":           "does-not-exist.env",
		"CORTEXIQ_POSTGRES_DSN":    u.String(),
		"CORTEXIQ_VECTOR_DIM":      "4",
		"CORTEXIQ_MAX_RESULT_SIZE": "50",
		"CORTEXIQ_OPENAI_API_KEY":  "test",
		"CORTEXIQ_OPENAI_BASE_URL": models.URL,
		"CORTEXIQ_EMBEDDING_MODEL": "test",
		"CORTEXIQ_REASONER_MODEL":  "test",
		"CORTEXIQ_CONTEXT_TTL":     "1h",
		"CORTEXIQ_HTTP_ADDR":       ":0",
		"CORTEXIQ_LOG_LEVEL":       "error",
		"CORTEXIQ_LOG_FORMAT":      "text",
		"CORTEXIQ_API_TOKEN":       "admin-secret",
		"CORTEXIQ_API_TOKENS":      "",
		"CORTEXIQ_PUBLIC_URL":      "https://memory.example.com",
		"CORTEXIQ_SMTP_HOST":       "smtp.example.com",
		"CORTEXIQ_SMTP_PASSWORD":   "unused",
		"CORTEXIQ_SMTP_FROM":       "cortex@example.com",
	} {
		t.Setenv(k, v)
	}

	mails := make(fakeMailer, 20)
	realMailer := newMailer
	newMailer = func(mailer.SMTP) webui.Mailer { return mails }
	t.Cleanup(func() { newMailer = realMailer })

	bc, err := bootstrap.New(ctx)
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	t.Cleanup(func() { _ = bc.Close() })

	accounts := account.NewStore(bc.Pool)
	spaces := []string{""}
	for _, email := range []string{"anna@example.com", "bram@example.com"} {
		a, err := accounts.Create(ctx, email)
		if err != nil {
			t.Fatalf("create account: %v", err)
		}
		spaces = append(spaces, a.Memoryspace)
	}
	if _, err := accounts.Create(ctx, " ANNA@example.com "); err == nil {
		t.Error("a second account for the same address was made")
	}
	for _, name := range spaces {
		space, err := bc.ForMemoryspace(ctx, name)
		if err != nil {
			t.Fatalf("open memoryspace %q: %v", name, err)
		}
		if _, err := space.Brain.CreateNamespace(ctx, "/zelfde/pad", "pad", ""); err != nil {
			t.Fatalf("create namespace in %q: %v", name, err)
		}
	}

	h := newHTTPMux(bc)
	do := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	form := func(path string, values url.Values, site string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", site)
		return do(req)
	}
	call := func(session *http.Cookie, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if session != nil {
			req.AddCookie(session)
		}
		return do(req)
	}
	ask := func(email string) {
		t.Helper()
		if rec := form("/ui/login", url.Values{"email": {email}}, "same-origin"); rec.Code != http.StatusOK {
			t.Fatalf("ask a link for %s: %d %s", email, rec.Code, rec.Body)
		}
	}
	nextMail := func() (sentMail, bool) {
		select {
		case m := <-mails:
			return m, true
		case <-time.After(time.Second):
			return sentMail{}, false
		}
	}
	linkPattern := regexp.MustCompile(`https://memory\.example\.com/ui/login/verify\?link=([\w-]+)`)
	link := func(email string) string {
		t.Helper()
		ask(email)
		m, ok := nextMail()
		if !ok || m.to != email {
			t.Fatalf("no mail to %s: %+v", email, m)
		}
		found := linkPattern.FindStringSubmatch(m.body)
		if found == nil {
			t.Fatalf("no link in the mail: %s", m.body)
		}
		return found[1]
	}
	signIn := func(email string) *http.Cookie {
		t.Helper()
		secret := link(email)
		// A mail scanner opening the link must not use it up.
		if rec := do(httptest.NewRequest(http.MethodGet, "/ui/login/verify?link="+secret, nil)); rec.Code != http.StatusOK || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("opening the link: %d, cookies %v", rec.Code, rec.Result().Cookies())
		}
		if rec := form("/ui/login/verify", url.Values{"link": {secret}}, "cross-site"); rec.Code != http.StatusForbidden || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("sign in from another site: %d", rec.Code)
		}
		rec := form("/ui/login/verify", url.Values{"link": {secret}}, "same-origin")
		cookies := rec.Result().Cookies()
		if rec.Code != http.StatusOK || len(cookies) != 1 {
			t.Fatalf("sign in: %d %s", rec.Code, rec.Body)
		}
		if c := cookies[0]; !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("session cookie is not protected: %+v", c)
		}
		if again := form("/ui/login/verify", url.Values{"link": {secret}}, "same-origin"); again.Code != http.StatusForbidden {
			t.Errorf("using the link twice: %d, want 403", again.Code)
		}
		return cookies[0]
	}

	anna, bram := signIn("anna@example.com"), signIn("bram@example.com")

	remember := func(session *http.Cookie, content string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"content": content, "namespace": "/zelfde/pad"})
		if rec := call(session, http.MethodPost, "/api/v1/remember", string(body)); rec.Code >= 300 {
			t.Fatalf("remember: %d %s", rec.Code, rec.Body)
		}
	}
	remember(anna, "Anna bakt zaterdag een appeltaart.")
	remember(bram, "Bram timmert een boomhut in de tuin.")
	bearer := httptest.NewRequest(http.MethodPost, "/api/v1/remember",
		strings.NewReader(`{"content":"De beheerder verlengt de domeinnaam in mei.","namespace":"/zelfde/pad"}`))
	bearer.Header.Set("Authorization", "Bearer admin-secret")
	if rec := do(bearer); rec.Code >= 300 {
		t.Fatalf("remember with the API token: %d %s", rec.Code, rec.Body)
	}

	for who, c := range map[string]struct {
		session *http.Cookie
		own     string
	}{"anna": {anna, "appeltaart"}, "bram": {bram, "boomhut"}} {
		got := call(c.session, http.MethodGet, "/api/v1/episodes?namespaces=/", "").Body.String()
		for _, word := range []string{"appeltaart", "boomhut", "domeinnaam"} {
			if strings.Contains(got, word) != (word == c.own) {
				t.Errorf("%s, %q: wrong visibility: %s", who, word, got)
			}
		}
	}

	// What all memoryspaces share belongs to the administrator.
	for _, path := range []string{"/api/v1/providers", "/api/v1/models", "/api/v1/prices", "/api/v1/metrics"} {
		if rec := call(anna, http.MethodGet, path, ""); rec.Code != http.StatusForbidden {
			t.Errorf("account asking %s: %d, want 403", path, rec.Code)
		}
	}
	if rec := call(anna, http.MethodGet, "/metrics", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("account asking /metrics: %d, want 401", rec.Code)
	}

	// Another site cannot write with the visitor's cookie.
	forged := httptest.NewRequest(http.MethodPost, "/api/v1/remember", strings.NewReader(`{"content":"x","namespace":"/zelfde/pad"}`))
	forged.Header.Set("Sec-Fetch-Site", "cross-site")
	forged.AddCookie(anna)
	if rec := do(forged); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site write: %d, want 403", rec.Code)
	}

	made := call(&http.Cookie{Name: anna.Name, Value: "made-up"}, http.MethodGet, "/api/v1/stats", "")
	if made.Code != http.StatusUnauthorized || made.Header().Get("X-CortexIQ-Login") != "/ui/login" {
		t.Errorf("made-up session: %d, header %q", made.Code, made.Header().Get("X-CortexIQ-Login"))
	}

	// An unknown address gets the same answer and no mail.
	ask("niemand@example.com")
	if m, ok := nextMail(); ok {
		t.Errorf("mail to an address without an account: %+v", m)
	}

	// Self-service: tokens and memoryspaces from the account page.
	post := func(session *http.Cookie, path, site string, values url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Sec-Fetch-Site", site)
		if session != nil {
			req.AddCookie(session)
		}
		return do(req)
	}
	withToken := func(secret, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+secret)
		return do(req)
	}
	secretPattern := regexp.MustCompile(`cxq_pat_[\w-]+`)
	newToken := func(session *http.Cookie, space string, extra url.Values) string {
		t.Helper()
		values := url.Values{"name": {"laptop"}, "space": {space}}
		for k, v := range extra {
			values[k] = v
		}
		rec := post(session, "/ui/account/tokens", "same-origin", values)
		secret := secretPattern.FindString(rec.Body.String())
		if rec.Code != http.StatusOK || secret == "" || !strings.Contains(rec.Body.String(), "https://memory.example.com/mcp") {
			t.Fatalf("make a token: %d %s", rec.Code, rec.Body)
		}
		return secret
	}
	annaSpace, bramSpace := spaces[1], spaces[2]

	if rec := do(httptest.NewRequest(http.MethodGet, "/ui/account", nil)); rec.Code != http.StatusSeeOther {
		t.Errorf("account page without a session: %d, want 303", rec.Code)
	}
	if rec := call(anna, http.MethodGet, "/ui/account", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "anna@example.com") {
		t.Errorf("account page: %d %s", rec.Code, rec.Body)
	}

	annaToken := newToken(anna, annaSpace, nil)
	got := withToken(annaToken, http.MethodGet, "/api/v1/episodes?namespaces=/", "")
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "appeltaart") ||
		strings.Contains(got.Body.String(), "boomhut") || strings.Contains(got.Body.String(), "domeinnaam") {
		t.Errorf("anna's token: %d %s", got.Code, got.Body)
	}
	if rec := withToken(annaToken, http.MethodGet, "/api/v1/providers", ""); rec.Code != http.StatusForbidden {
		t.Errorf("anna's token asking providers: %d, want 403", rec.Code)
	}
	// A token cannot make more tokens.
	viaToken := httptest.NewRequest(http.MethodPost, "/ui/account/tokens", strings.NewReader("name=x&space="+annaSpace))
	viaToken.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	viaToken.Header.Set("Authorization", "Bearer "+annaToken)
	if rec := do(viaToken); rec.Code != http.StatusSeeOther || secretPattern.MatchString(rec.Body.String()) {
		t.Errorf("token making a token: %d %s", rec.Code, rec.Body)
	}
	for _, space := range []string{bramSpace, "default", ""} {
		rec := post(anna, "/ui/account/tokens", "same-origin", url.Values{"name": {"x"}, "space": {space}})
		if rec.Code != http.StatusNotFound || secretPattern.MatchString(rec.Body.String()) {
			t.Errorf("anna making a token for %q: %d, want 404", space, rec.Code)
		}
	}
	if rec := post(anna, "/ui/account/tokens", "cross-site", url.Values{"name": {"x"}, "space": {annaSpace}}); rec.Code != http.StatusForbidden {
		t.Errorf("another site making a token: %d, want 403", rec.Code)
	}
	readOnly := newToken(anna, annaSpace, url.Values{"readonly": {"1"}})
	if rec := withToken(readOnly, http.MethodPost, "/api/v1/remember", `{"content":"x","namespace":"/zelfde/pad"}`); rec.Code != http.StatusForbidden {
		t.Errorf("writing with a read-only token: %d, want 403", rec.Code)
	}

	if rec := post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {"werk"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("create memoryspace: %d %s", rec.Code, rec.Body)
	}
	own, err := accounts.Spaces(ctx, 1)
	if err != nil || len(own) != 2 || own[1].Label != "werk" {
		t.Fatalf("anna's memoryspaces: %+v, %v", own, err)
	}
	work := own[1].Name
	opened := call(anna, http.MethodGet, "/spaces/werk", "")
	if opened.Code != http.StatusOK || len(opened.Result().Cookies()) != 1 {
		t.Fatalf("open memoryspace: %d %s", opened.Code, opened.Body)
	}
	sees := func(space *http.Cookie) string {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/episodes?namespaces=/", nil)
		req.AddCookie(anna)
		req.AddCookie(space)
		rec := do(req)
		if rec.Code != http.StatusOK {
			t.Fatalf("episodes: %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	chosen := opened.Result().Cookies()[0]
	if got := sees(chosen); strings.Contains(got, "appeltaart") {
		t.Errorf("a new memoryspace is not empty: %s", got)
	}
	// The cookie is only a wish: someone else's memoryspace is never opened.
	for _, name := range []string{bramSpace, "default"} {
		got := sees(&http.Cookie{Name: chosen.Name, Value: name})
		if !strings.Contains(got, "appeltaart") || strings.Contains(got, "boomhut") || strings.Contains(got, "domeinnaam") {
			t.Errorf("cookie naming %q: %s", name, got)
		}
	}
	// An address is looked up among the account's own memoryspaces only.
	for _, path := range []string{"/spaces/" + bramSpace, "/spaces/default", "/spaces/nergens"} {
		if rec := call(anna, http.MethodGet, path, ""); rec.Code != http.StatusNotFound || len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: %d, want 404 without a cookie", path, rec.Code)
		}
	}
	if rec := do(httptest.NewRequest(http.MethodGet, "/spaces/main", nil)); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/ui/login" {
		t.Errorf("memoryspace page without a session: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	for _, label := range []string{"default", ".", ".."} {
		if rec := post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {label}}); rec.Code != http.StatusBadRequest {
			t.Errorf("a memoryspace named %q: %d, want 400", label, rec.Code)
		}
	}
	if rec := post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {"werk"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a label used twice: %d, want 400", rec.Code)
	}
	post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {"derde"}})
	if rec := post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {"vierde"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("a fourth memoryspace: %d, want 400", rec.Code)
	}

	// The page per memoryspace after signing in, and managing memoryspaces from it.
	overview := func(session *http.Cookie) string {
		t.Helper()
		rec := call(session, http.MethodGet, "/spaces/main", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("overview: %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	if rec := do(httptest.NewRequest(http.MethodGet, "/ui/spaces", nil)); rec.Code != http.StatusSeeOther {
		t.Errorf("overview without a session: %d, want 303", rec.Code)
	}
	for _, path := range []string{"/spaces", "/ui/spaces"} {
		if rec := call(anna, http.MethodGet, path, ""); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/spaces/main" {
			t.Errorf("%s: %d %s, want /spaces/main", path, rec.Code, rec.Header().Get("Location"))
		}
	}
	factIn := func(space, content string) {
		t.Helper()
		c, err := bc.ForMemoryspace(ctx, space)
		if err != nil {
			t.Fatalf("open %q: %v", space, err)
		}
		if _, err := c.Pool.Exec(ctx,
			"INSERT INTO facts (namespace_id, content, embedding, embedding_model) SELECT id, $1, '[1,0,0,0]', 'test' FROM namespaces WHERE slug = '/zelfde/pad'", content,
		); err != nil {
			t.Fatalf("add fact: %v", err)
		}
	}
	factIn(annaSpace, "Anna houdt van appels.")
	factIn(bramSpace, "Bram houdt van hout.")
	if page := overview(anna); !strings.Contains(page, "Anna houdt van appels.") || strings.Contains(page, "Bram houdt van hout.") ||
		!strings.Contains(page, "main") || !strings.Contains(page, "werk") {
		t.Errorf("anna's overview: %s", page)
	}

	spaceList := func() []account.Space {
		t.Helper()
		list, err := accounts.Spaces(ctx, 1)
		if err != nil {
			t.Fatalf("memoryspaces: %v", err)
		}
		return list
	}
	third := spaceList()[2].Name
	rename := func(session *http.Cookie, space, label string) int {
		return post(session, "/ui/account/spaces/rename", "same-origin", url.Values{"space": {space}, "label": {label}}).Code
	}
	if code := rename(anna, third, "privé"); code != http.StatusSeeOther || spaceList()[2].Label != "privé" {
		t.Errorf("rename: %d %+v", code, spaceList())
	}
	for label, want := range map[string]int{"werk": http.StatusBadRequest, " ": http.StatusBadRequest} {
		if code := rename(anna, third, label); code != want {
			t.Errorf("rename to %q: %d, want %d", label, code, want)
		}
	}
	if code := rename(bram, third, "van bram"); code != http.StatusNotFound {
		t.Errorf("renaming someone else's memoryspace: %d, want 404", code)
	}

	remove := func(session *http.Cookie, space, typed string) int {
		return post(session, "/ui/account/spaces/delete", "same-origin", url.Values{"space": {space}, "confirm": {typed}}).Code
	}
	if code := remove(anna, third, "werk"); code != http.StatusBadRequest {
		t.Errorf("delete with the wrong name: %d, want 400", code)
	}
	if code := remove(bram, third, "privé"); code != http.StatusNotFound {
		t.Errorf("deleting someone else's memoryspace: %d, want 404", code)
	}
	if code := remove(bram, bramSpace, "main"); code != http.StatusBadRequest {
		t.Errorf("deleting the only memoryspace: %d, want 400", code)
	}
	if _, err := bc.ForMemoryspace(ctx, bramSpace); err != nil {
		t.Errorf("bram's memoryspace after refusing: %v", err)
	}
	thirdToken := newToken(anna, third, nil)
	if code := remove(anna, third, "privé"); code != http.StatusSeeOther || len(spaceList()) != 2 {
		t.Fatalf("delete memoryspace: %d %+v", code, spaceList())
	}
	if rec := withToken(thirdToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("token of a deleted memoryspace: %d, want 401", rec.Code)
	}
	// Deleting made room for a new one.
	if rec := post(anna, "/ui/account/spaces", "same-origin", url.Values{"label": {"nieuw"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("create after deleting: %d %s", rec.Code, rec.Body)
	}
	spare := spaceList()[2].Name
	if code := remove(anna, spare, "nieuw"); code != http.StatusSeeOther {
		t.Fatalf("delete the spare one: %d", code)
	}

	tokens, err := accounts.Tokens(ctx, 1)
	if err != nil || len(tokens) != 2 {
		t.Fatalf("anna's tokens: %+v, %v", tokens, err)
	}
	id := url.Values{"id": {fmt.Sprint(tokens[0].ID)}}
	if rec := post(bram, "/ui/account/tokens/revoke", "same-origin", id); rec.Code != http.StatusNotFound {
		t.Errorf("revoking someone else's token: %d, want 404", rec.Code)
	}
	if rec := post(anna, "/ui/account/tokens/revoke", "same-origin", id); rec.Code != http.StatusSeeOther {
		t.Errorf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := withToken(annaToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("revoked token: %d, want 401", rec.Code)
	}
	for range account.MaxTokens - 1 {
		newToken(anna, work, nil)
	}
	if rec := post(anna, "/ui/account/tokens", "same-origin", url.Values{"name": {"x"}, "space": {work}}); rec.Code != http.StatusBadRequest {
		t.Errorf("one token too many: %d, want 400", rec.Code)
	}
	bramToken := newToken(bram, bramSpace, nil)

	// Limits. They count over all memoryspaces of an account, and touch nobody
	// else.
	setSQL := func(query string, args ...any) {
		t.Helper()
		if _, err := bc.Pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	write := `{"content":"Anna koopt maandag nieuwe verf.","namespace":"/zelfde/pad"}`
	setSQL("UPDATE account_memoryspaces SET memories = $2 WHERE memoryspace = $1", work, account.MaxMemories-1)
	for _, body := range []string{write, `{"content":"Anna koopt maandag nieuwe verf.","namespace":"/zelfde/pad","async":true}`} {
		rec := call(anna, http.MethodPost, "/api/v1/remember", body)
		if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "limit") {
			t.Errorf("a memory over the limit: %d %s, want 429", rec.Code, rec.Body)
		}
	}
	if rec := call(bram, http.MethodPost, "/api/v1/remember", write); rec.Code != http.StatusCreated {
		t.Errorf("bram writing while anna is full: %d %s", rec.Code, rec.Body)
	}
	if rec := withToken("admin-secret", http.MethodPost, "/api/v1/remember", write); rec.Code != http.StatusCreated {
		t.Errorf("the administrator writing while anna is full: %d %s", rec.Code, rec.Body)
	}
	setSQL("UPDATE account_memoryspaces SET memories = 0 WHERE memoryspace = $1", work)
	if rec := call(anna, http.MethodPost, "/api/v1/remember", write); rec.Code != http.StatusCreated {
		t.Errorf("a memory under the limit: %d %s", rec.Code, rec.Body)
	}
	if u, err := accounts.Usage(ctx, 1); err != nil || u.Memories != 2 {
		t.Errorf("anna's memories: %+v, %v, want 2", u, err)
	}

	question := `{"query":"appeltaart","namespaces":["/"]}`
	setSQL("INSERT INTO account_llm_usage (account_id, day, calls) VALUES (1, (now() AT TIME ZONE 'utc')::date, $1)", account.MaxLLMCallsPerDay-1)
	if rec := call(anna, http.MethodPost, "/api/v1/reflect", question); rec.Code != http.StatusOK {
		t.Fatalf("the last AI call of the day: %d %s", rec.Code, rec.Body)
	}
	if rec := call(anna, http.MethodPost, "/api/v1/reflect", question); rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), "AI calls") {
		t.Errorf("one AI call too many: %d %s, want 429", rec.Code, rec.Body)
	}
	if rec := call(bram, http.MethodPost, "/api/v1/reflect", `{"query":"boomhut","namespaces":["/"]}`); rec.Code != http.StatusOK {
		t.Errorf("bram asking while anna is out of calls: %d %s", rec.Code, rec.Body)
	}
	if rec := withToken("admin-secret", http.MethodPost, "/api/v1/reflect", `{"query":"domeinnaam","namespaces":["/"]}`); rec.Code != http.StatusOK {
		t.Errorf("the administrator asking: %d %s", rec.Code, rec.Body)
	}
	wanted := fmt.Sprintf("%d of %d", account.MaxLLMCallsPerDay, account.MaxLLMCallsPerDay)
	if rec := call(anna, http.MethodGet, "/spaces/main", ""); !strings.Contains(rec.Body.String(), wanted) {
		t.Errorf("overview without %q: %s", wanted, rec.Body)
	}

	// An unlimited account is past every limit anna just ran into, and is still counted.
	if err := accounts.SetUnlimited(ctx, "anna@example.com", true); err != nil {
		t.Fatalf("set unlimited: %v", err)
	}
	setSQL("UPDATE account_memoryspaces SET memories = $2 WHERE memoryspace = $1", work, account.MaxMemories)
	if rec := call(anna, http.MethodPost, "/api/v1/remember", write); rec.Code != http.StatusCreated {
		t.Errorf("unlimited account over the memory limit: %d %s", rec.Code, rec.Body)
	}
	if rec := call(anna, http.MethodPost, "/api/v1/reflect", question); rec.Code != http.StatusOK {
		t.Errorf("unlimited account over the AI call limit: %d %s", rec.Code, rec.Body)
	}
	if u, err := accounts.Usage(ctx, 1); err != nil || u.LLMCallsToday != account.MaxLLMCallsPerDay+1 {
		t.Errorf("unlimited use is still counted: %+v, %v", u, err)
	}
	newToken(anna, work, nil) // one over MaxTokens
	if rec := call(anna, http.MethodGet, "/spaces/main", ""); !strings.Contains(rec.Body.String(), "of unlimited") {
		t.Errorf("overview of an unlimited account: %s", rec.Body)
	}
	if err := accounts.SetUnlimited(ctx, "anna@example.com", false); err != nil {
		t.Fatalf("limit again: %v", err)
	}
	if rec := call(anna, http.MethodPost, "/api/v1/reflect", question); rec.Code != http.StatusTooManyRequests {
		t.Errorf("limited again: %d %s, want 429", rec.Code, rec.Body)
	}

	// The default memoryspace is out of reach until the account is the administrator's.
	inDefault := func(content string) (n int) {
		t.Helper()
		if err := bc.Pool.QueryRow(ctx, "SELECT count(*) FROM episodes WHERE content = $1", content).Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}
	if rec := post(anna, "/ui/account/tokens", "same-origin", url.Values{"name": {"d"}, "space": {"default"}}); rec.Code != http.StatusNotFound {
		t.Errorf("token for default without being admin: %d, want 404", rec.Code)
	}
	if rec := call(anna, http.MethodGet, "/spaces/default", ""); rec.Code != http.StatusNotFound {
		t.Errorf("open default without being admin: %d, want 404", rec.Code)
	}
	if rec := call(anna, http.MethodGet, "/ui/admin", ""); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "bram@example.com") {
		t.Errorf("customer overview without being admin: %d %s, want 404", rec.Code, rec.Body)
	}
	if rec := call(nil, http.MethodGet, "/ui/admin", ""); rec.Code != http.StatusSeeOther {
		t.Errorf("customer overview without signing in: %d, want 303", rec.Code)
	}
	if err := accounts.SetAdmin(ctx, "anna@example.com", true); err != nil {
		t.Fatalf("set admin: %v", err)
	}
	if rec := call(anna, http.MethodPost, "/api/v1/remember", `{"content":"Anna beheert de gedeelde opslag.","namespace":"/zelfde/pad"}`); rec.Code != http.StatusCreated {
		t.Errorf("admin writing by sign-in: %d %s", rec.Code, rec.Body)
	}
	if n := inDefault("Anna beheert de gedeelde opslag."); n != 1 {
		t.Errorf("admin sign-in wrote %d rows to default, want 1", n)
	}
	page := call(anna, http.MethodGet, "/spaces/default", "").Body.String()
	if !strings.Contains(page, "Space: default") || !strings.Contains(page, `href="/spaces/main"`) || strings.Contains(page, `value="default"`) {
		t.Errorf("admin overview: %s", page)
	}
	if !strings.Contains(page, `href="/ui/admin"`) {
		t.Errorf("admin overview without a link to the customers: %s", page)
	}
	if _, err := bc.Pool.Exec(ctx, "INSERT INTO memoryspaces (name, database) VALUES ('los', 'unused_los')"); err != nil {
		t.Fatalf("register a memoryspace without an account: %v", err)
	}
	customers := call(anna, http.MethodGet, "/ui/admin", "")
	for _, wanted := range []string{"anna@example.com", "bram@example.com", "<code>" + spaces[1] + "</code>", "<code>" + spaces[2] + "</code>", "Memoryspaces without an account", "<b>los</b>"} {
		if customers.Code != http.StatusOK || !strings.Contains(customers.Body.String(), wanted) {
			t.Errorf("customer overview without %q: %d %s", wanted, customers.Code, customers.Body)
		}
	}
	if strings.Contains(customers.Body.String(), "Anna beheert de gedeelde opslag.") {
		t.Error("customer overview shows what is stored in a memoryspace")
	}
	if _, err := bc.Pool.Exec(ctx, "DELETE FROM memoryspaces WHERE name = 'los'"); err != nil {
		t.Fatalf("unregister: %v", err)
	}
	// As in production: the administrator is also unlimited, so tokens fit.
	if err := accounts.SetUnlimited(ctx, "anna@example.com", true); err != nil {
		t.Fatalf("set unlimited: %v", err)
	}
	adminToken := newToken(anna, "default", nil)
	if rec := withToken(adminToken, http.MethodPost, "/api/v1/remember", `{"content":"Anna schrijft met een token in de gedeelde opslag.","namespace":"/zelfde/pad"}`); rec.Code != http.StatusCreated {
		t.Errorf("admin token writing: %d %s", rec.Code, rec.Body)
	}
	if n := inDefault("Anna schrijft met een token in de gedeelde opslag."); n != 1 {
		t.Errorf("admin token wrote %d rows to default, want 1", n)
	}
	if err := accounts.SetAdmin(ctx, "anna@example.com", false); err != nil {
		t.Fatalf("unset admin: %v", err)
	}
	if rec := withToken(adminToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("default token after losing admin: %d, want 401", rec.Code)
	}

	if rec := form("/ui/logout", nil, "same-origin"); rec.Code != http.StatusSeeOther {
		t.Errorf("logout without a session: %d", rec.Code)
	}
	out := httptest.NewRequest(http.MethodPost, "/ui/logout", nil)
	out.Header.Set("Sec-Fetch-Site", "same-origin")
	out.AddCookie(anna)
	do(out)
	if rec := call(anna, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("after signing out: %d, want 401", rec.Code)
	}

	pending := link("bram@example.com")
	if err := accounts.Disable(ctx, "bram@example.com"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if rec := call(bram, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("disabled account: %d, want 401", rec.Code)
	}
	if rec := withToken(bramToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("token of a disabled account: %d, want 401", rec.Code)
	}
	if rec := form("/ui/login/verify", url.Values{"link": {pending}}, "same-origin"); rec.Code != http.StatusForbidden {
		t.Errorf("link of a disabled account: %d, want 403", rec.Code)
	}

	// One address cannot be flooded: three links per quarter of an hour, one of
	// which anna used above.
	link("anna@example.com")
	link("anna@example.com")
	ask("anna@example.com")
	if m, ok := nextMail(); ok {
		t.Errorf("a fourth link was sent: %+v", m)
	}

	// Nor can one caller keep asking.
	last := 0
	for range 12 {
		last = form("/ui/login", url.Values{"email": {"niemand@example.com"}}, "same-origin").Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("after many requests: %d, want 429", last)
	}

	// Signing up. Closed unless switched on: the unknown address above was sent
	// nothing.
	if m, ok := nextMail(); ok {
		t.Errorf("mail to someone without an account while signing up is closed: %+v", m)
	}
	signup := func(open bool) {
		bc.Config.SignupOpen = open
		h = newHTTPMux(bc)
	}
	count := func() (n int) {
		t.Helper()
		if err := bc.Pool.QueryRow(ctx, "SELECT count(*) FROM accounts").Scan(&n); err != nil {
			t.Fatalf("count accounts: %v", err)
		}
		return n
	}

	signup(true)
	before := count()
	first, second := link("nieuw@example.com"), link("nieuw@example.com")
	if rec := do(httptest.NewRequest(http.MethodGet, "/ui/login/verify?link="+first, nil)); rec.Code != http.StatusOK {
		t.Errorf("opening a signup link: %d", rec.Code)
	}
	if n := count(); n != before {
		t.Errorf("an account was made before the link was used: %d, want %d", n, before)
	}

	signup(false)
	if rec := form("/ui/login/verify", url.Values{"link": {first}}, "same-origin"); rec.Code != http.StatusForbidden || count() != before {
		t.Errorf("signup link after signing up closed: %d, want 403 and no account", rec.Code)
	}

	signup(true)
	made2 := form("/ui/login/verify", url.Values{"link": {first}}, "same-origin")
	if made2.Code != http.StatusOK || len(made2.Result().Cookies()) != 1 || count() != before+1 {
		t.Fatalf("sign up: %d %s", made2.Code, made2.Body)
	}
	newcomer := made2.Result().Cookies()[0]
	if rec := call(newcomer, http.MethodGet, "/api/v1/episodes", ""); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "verf") {
		t.Errorf("the new account's memories: %d %s, want an empty memoryspace of its own", rec.Code, rec.Body)
	}
	for _, used := range []string{first, second} {
		if rec := form("/ui/login/verify", url.Values{"link": {used}}, "same-origin"); rec.Code != http.StatusForbidden {
			t.Errorf("a signup link after the account was made: %d, want 403", rec.Code)
		}
	}
	// From now on the same form sends a login link.
	signIn("nieuw@example.com")
	// A disabled account cannot be made anew.
	ask("bram@example.com")
	if m, ok := nextMail(); ok {
		t.Errorf("mail to a disabled account: %+v", m)
	}

	// Deleting an account leaves nothing of it behind, and touches nobody else.
	nieuw := signIn("nieuw@example.com")
	if rec := post(nieuw, "/ui/account/spaces", "same-origin", url.Values{"label": {"werk"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("second memoryspace: %d %s", rec.Code, rec.Body)
	}
	// The memoryspace a sign-in opens can go too: another takes its place.
	var firstOfNew string
	if err := bc.Pool.QueryRow(ctx, "SELECT memoryspace FROM accounts WHERE email = 'nieuw@example.com'").Scan(&firstOfNew); err != nil {
		t.Fatalf("find memoryspace: %v", err)
	}
	if rec := post(nieuw, "/ui/account/spaces/delete", "same-origin", url.Values{"space": {firstOfNew}, "confirm": {"main"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("delete the first memoryspace: %d %s", rec.Code, rec.Body)
	}
	if rec := call(signIn("nieuw@example.com"), http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusOK {
		t.Errorf("signing in after deleting the first memoryspace: %d %s", rec.Code, rec.Body)
	}
	if rec := post(nieuw, "/ui/account/spaces", "same-origin", url.Values{"label": {"extra"}}); rec.Code != http.StatusSeeOther {
		t.Fatalf("another memoryspace: %d %s", rec.Code, rec.Body)
	}
	var nieuwID int64
	if err := bc.Pool.QueryRow(ctx, "SELECT id FROM accounts WHERE email = 'nieuw@example.com'").Scan(&nieuwID); err != nil {
		t.Fatalf("find account: %v", err)
	}
	owned, err := accounts.Spaces(ctx, nieuwID)
	if err != nil || len(owned) != 2 {
		t.Fatalf("memoryspaces: %v %v, want 2", owned, err)
	}
	nieuwToken := newToken(nieuw, owned[1].Name, nil)
	if rec := withToken(nieuwToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusOK {
		t.Fatalf("token before deleting: %d %s", rec.Code, rec.Body)
	}
	databases := func() (n int) {
		t.Helper()
		var names []string
		for _, s := range owned {
			names = append(names, main+"_ms_"+strings.ReplaceAll(s.Name, "-", "_"))
		}
		if err := admin.QueryRow(ctx, "SELECT count(*) FROM pg_database WHERE datname = ANY($1)", names).Scan(&n); err != nil {
			t.Fatalf("count databases: %v", err)
		}
		return n
	}
	if n := databases(); n != 2 {
		t.Fatalf("databases before deleting: %d, want 2", n)
	}

	// A background loop, as the write worker has, stops for a deleted one.
	oldPoll := memoryspacePoll
	memoryspacePoll = 50 * time.Millisecond
	loopCtx, stopLoop := context.WithCancel(ctx)
	started, stopped := make(chan string, 20), make(chan string, 20)
	loopDone := make(chan struct{})
	go func() {
		defer close(loopDone)
		forEachMemoryspace(loopCtx, bc, func(ctx context.Context, c *bootstrap.Context) {
			started <- c.Memoryspace
			<-ctx.Done()
			stopped <- c.Memoryspace
		})
	}()
	t.Cleanup(func() { stopLoop(); <-loopDone; memoryspacePoll = oldPoll })
	waitFor := func(ch chan string, what string) {
		t.Helper()
		want := map[string]bool{owned[0].Name: true, owned[1].Name: true}
		deadline := time.After(10 * time.Second)
		for len(want) > 0 {
			select {
			case name := <-ch:
				delete(want, name)
			case <-deadline:
				t.Fatalf("loop not %s for %v", what, want)
			}
		}
	}
	waitFor(started, "started")

	for _, typed := range []string{"", "anna@example.com"} {
		if rec := post(nieuw, "/ui/account/delete", "same-origin", url.Values{"confirm": {typed}}); rec.Code != http.StatusBadRequest {
			t.Errorf("delete confirmed with %q: %d, want 400", typed, rec.Code)
		}
	}
	confirm := url.Values{"confirm": {"nieuw@example.com"}}
	if rec := post(nieuw, "/ui/account/delete", "cross-site", confirm); rec.Code != http.StatusForbidden {
		t.Errorf("delete from another site: %d, want 403", rec.Code)
	}
	before = count()
	if rec := post(nieuw, "/ui/account/delete", "same-origin", confirm); rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body)
	}
	waitFor(stopped, "stopped")
	if n := databases(); n != 0 || count() != before-1 {
		t.Errorf("after deleting: %d databases left, %d accounts", n, count())
	}
	var left int
	if err := bc.Pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM memoryspaces WHERE name = ANY($1))
		     + (SELECT count(*) FROM api_tokens WHERE account_id = $2)
		     + (SELECT count(*) FROM sessions WHERE account_id = $2)`,
		[]string{owned[0].Name, owned[1].Name}, nieuwID,
	).Scan(&left); err != nil || left != 0 {
		t.Errorf("rows left behind: %d, %v", left, err)
	}
	if rec := call(nieuw, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("session after deleting: %d, want 401", rec.Code)
	}
	if rec := withToken(nieuwToken, http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("token after deleting: %d, want 401", rec.Code)
	}
	if rec := withToken("admin-secret", http.MethodGet, "/api/v1/stats", ""); rec.Code != http.StatusOK {
		t.Errorf("the administrator after a deletion: %d", rec.Code)
	}

	// The administrator can delete too, a disabled account included.
	if gone, err := accounts.Delete(ctx, "bram@example.com"); err != nil || len(gone) == 0 {
		t.Errorf("delete a disabled account: %v %v", gone, err)
	}
	if _, err := accounts.Delete(ctx, "bram@example.com"); !errors.Is(err, account.ErrNotFound) {
		t.Errorf("deleting twice: %v, want ErrNotFound", err)
	}
	if _, err := bc.ForMemoryspace(ctx, spaces[1]); err != nil {
		t.Errorf("anna's memoryspace after the deletions: %v", err)
	}
}
