## 2026-12-16 (Klantenoverzicht voor de beheerder)

- Findings: Er was geen scherm om alle accounts en hun memoryspaces samen te zien; dat kon alleen via de CLI of de database.
- Conclusions: Een alleen-lezen pagina op de bestaande `accounts.admin`-vlag is genoeg: geen migratie, en door alleen tellingen uit de hoofddatabase te lezen blijft de inhoud van klantgeheugen buiten beeld en hoeft er geen database per klant open.
- Actions: `internal/account/overview.go` (query), `internal/webui/admin.go` (pagina `/ui/admin`), links in `internal/webui/account.go` en `internal/webui/spaces.go`, tests in `cmd/cli/account_integration_test.go`; validated.

## 2026-12-17 (Termen die een namespace niet opslaat)

- Findings: Uitsluiten op term (bijvoorbeeld een klantnaam) kon alleen lokaal in een capture-hook, dus niet door een klant zelf en niet voor MCP of andere clients.
- Conclusions: Filter op de server als namespace-instelling, zodat het voor elke client geldt. Lijsten tellen op over de ouders, anders kan een kindnamespace een verbod van de ouder laten vervallen.
- Actions: `internal/brain/namespace_config.go` (`remember.skip_terms`, `mergeOverrides`, `checkSkipTerms`), `internal/brain/episode.go`, `internal/brain/write_jobs.go`, `internal/brain/write_filter.go` (`ErrSkipTerm`), `internal/webui/static/app.js`, tests in `internal/brain/skip_terms_test.go`; unit tests en dashboard gevalideerd, integratietest draait in CI.
