## 2026-12-02 (Reflect in zijmenu)

- Findings: De Reflect-pagina bestond (`renderReflect`) maar ontbrak in `NAV_GROUPS`, dus er was geen menuknop.
- Conclusions: Alleen de tab-id toevoegen na `recall` in de groep Memory; verder niets aanpassen.
- Actions: `internal/webui/static/index.html` (`NAV_GROUPS`); validated met scriptsyntaxiscontrole en `go test ./internal/webui/...`.
