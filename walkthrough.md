## 2026-12-16 (Klantenoverzicht voor de beheerder)

- Findings: Er was geen scherm om alle accounts en hun memoryspaces samen te zien; dat kon alleen via de CLI of de database.
- Conclusions: Een alleen-lezen pagina op de bestaande `accounts.admin`-vlag is genoeg: geen migratie, en door alleen tellingen uit de hoofddatabase te lezen blijft de inhoud van klantgeheugen buiten beeld en hoeft er geen database per klant open.
- Actions: `internal/account/overview.go` (query), `internal/webui/admin.go` (pagina `/ui/admin`), links in `internal/webui/account.go` en `internal/webui/spaces.go`, tests in `cmd/cli/account_integration_test.go`; validated.
