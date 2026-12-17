"""CortexIQ — memory provider voor Hermes Agent.

Automatische lus bovenop CortexIQ: recall vóór elke turn, capture erna.
De *tools* (goals, hypotheses, causal chains, ...) lopen via de MCP-koppeling die
al in `mcp_servers` staat — deze plugin voegt daar bewust GEEN tools aan toe, want
dat zou elke tool-definitie dubbel in elke request proppen.

Transport:
  - lezen    : POST http://127.0.0.1:18101/api/v1/recall    (recall-lus, hybrid RRF)
  - schrijven: POST <CORTEXIQ_INGEST_PATH> = /api/v1/remember (maakt een episode; de
               extractor consolideert die later tot facts, dus niet synchroon)

Over de namespace: recall mag '/' — dat is de root en betekent "zoek in alles".
Schrijven vereist een BESTAAND namespace, want '/' heeft geen rij in de
namespaces-tabel (remember geeft dan 400). Recall en capture hebben daarom elk
hun eigen variabele, zodat je globaal kunt blijven lezen.

Configuratie via omgevingsvariabelen (Hermes laadt ~/.hermes/.env):
  CORTEXIQ_API_TOKEN       verplicht
  CORTEXIQ_API_URL         default http://127.0.0.1:18101
  CORTEXIQ_RECALL_SCOPE    global | base | profile   (default global = alles)
  CORTEXIQ_NAMESPACE_BASE  default /hermes  waaronder de agent-profielen leven
  CORTEXIQ_NAMESPACE       zet één recall-namespace (wint van de scope)
  CORTEXIQ_INGEST_NAMESPACE default <base>/<profiel>; moet BESTAAN om te schrijven

Per profiel kan dit ook in <hermes_home>/cortexiq.json (of cortexiq/config.json),
wat `hermes profile clone` mee-copieert. De JSON wint van de omgeving:

  {"recall_scope": "profile", "base_namespace": "/hermes",
   "recall_limit": 8, "min_score": 0.65, "capture_assistant": true}

Zo bedient één proces meerdere profielen zonder dat ze in elkaars geheugen
schrijven: capture gaat naar <base>/<profiel>, en recall bepaalt de scope.
  CORTEXIQ_RECALL_LIMIT  default 5
  CORTEXIQ_MIN_SCORE     default 0.6    (gemeten: ruis plafonneert ~0.43,
                                         relevante treffers beginnen ~0.70)
  CORTEXIQ_MAX_CHARS     default 1400   (cap op wat er per turn in de prompt gaat)
  CORTEXIQ_GROUND_TRUTH  default true   autoriteitsregel in de system prompt
  CORTEXIQ_INGEST_PATH   default /api/v1/remember
  CORTEXIQ_CAPTURE_ASSISTANT  default false  ook het antwoord opslaan (rijkere episodes)
  CORTEXIQ_ASSISTANT_MAX_CHARS default 0     afkapgrens voor dat antwoord (0 = geen)
  CORTEXIQ_CAPTURE_MAX_CHARS  default 4000   harde grens op een hele episode
                                             (afkappen gebeurt op een zins- of
                                             paragraafgrens, bewaart kop en staart,
                                             en sluit een open code-blok)

Wijzigingen 2026-11-20 (robuuster — zie ook de skill cortexiq-ops):
  - is_available() doet een echte geauthenticeerde GET (/api/v1/stats, 2 s, 60 s
    gecached) i.p.v. alleen "staat er een token". memory status liegt niet meer.
  - tellers per uitkomst + waarschuwingen die zich hooguit 1×/uur herhalen, zodat
    een stukke hook lawaai BLIJFT maken in plaats van precies één keer.
  - <home>/cache/cortexiq-status.json met die tellers, voor de cron-watchdog.
"""

from __future__ import annotations

import hashlib
import json
import logging
import os
import re
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any, Optional

from agent.memory_provider import MemoryProvider, RecallStatus, spawn_context_thread

logger = logging.getLogger(__name__)

PROVIDER_NAME = "cortexiq"

# 18101 = de `serve`-http-listener (dashboard + /api/v1). NIET 18100: dat is de
# MCP-listener, en die heeft geen /api/v1-routes (daar kreeg ik 404).
_DEFAULT_API = "http://127.0.0.1:18101"
_RECALL_PATH = "/api/v1/recall"
_RECALL_TIMEOUT = 5.0   # warm ~5 ms, koud ~1800 ms (embedder); ruim genoeg
_INGEST_TIMEOUT = 8.0

_TOKEN_CACHE: dict[str, str] = {}


def _env(name: str, default: str = "") -> str:
    """Env-waarde, via de profiel-scope van Hermes als die er is.

    Een multiplex-gateway bedient meerdere profielen uit ÉÉN proces en zet de
    .env van een profiel bewust niet in os.environ — anders zouden de sleutels
    van profiel A in de turns van B lekken. get_secret() leest die context-local
    scope en valt bij één profiel gewoon terug op os.environ, dus dit is voor
    beide situaties de juiste route.
    """
    value = None
    try:
        from agent.secret_scope import get_secret

        value = get_secret(name)
    except Exception:
        pass                      # geen scope actief, of een oudere Hermes
    if value is None:
        value = os.environ.get(name)
    return (value or "").strip() or default


def _truthy(value: str) -> bool:
    """Env-vlag -> bool. Alleen deze waarden gelden als aan."""
    return value.strip().lower() in ("1", "true", "yes", "on")


# -- configuratie per profiel ------------------------------------------------
#
# Hermes' eigen conventie: provider-config in <hermes_home>/cortexiq.json (of
# <hermes_home>/cortexiq/config.json). `hermes profile clone` copieert dat mee,
# dus een gekloond profiel neemt zijn instellingen mee. Volgorde: JSON ->
# omgeving (profiel-scoped) -> default.

_JSON_KEYS: dict[str, str] = {
    "api_url": "CORTEXIQ_API_URL",
    "base_namespace": "CORTEXIQ_NAMESPACE_BASE",
    "namespace": "CORTEXIQ_NAMESPACE",
    "ingest_namespace": "CORTEXIQ_INGEST_NAMESPACE",
    "ingest_path": "CORTEXIQ_INGEST_PATH",
    "recall_scope": "CORTEXIQ_RECALL_SCOPE",
    "recall_limit": "CORTEXIQ_RECALL_LIMIT",
    "min_score": "CORTEXIQ_MIN_SCORE",
    "max_chars": "CORTEXIQ_MAX_CHARS",
    "ground_truth": "CORTEXIQ_GROUND_TRUTH",
    "turn_importance": "CORTEXIQ_TURN_IMPORTANCE",
    "capture_assistant": "CORTEXIQ_CAPTURE_ASSISTANT",
    "assistant_max_chars": "CORTEXIQ_ASSISTANT_MAX_CHARS",
    "capture_max_chars": "CORTEXIQ_CAPTURE_MAX_CHARS",
}

_CONFIG_CACHE: dict[str, dict] = {}


def _home(home: str | Path | None = None) -> Path:
    """De home van dit profiel. Bij voorkeur de geïnjecteerde, niet HERMES_HOME:
    in een multiplex-gateway is die laatste de home van het proces, niet van het
    profiel dat deze turn bedient."""
    return Path(home or _env("HERMES_HOME") or (Path.home() / ".hermes"))


def _config(home: str | Path | None = None) -> dict:
    """De cortexiq.json van dit profiel, of {}."""
    base = _home(home)
    key = str(base)
    if key in _CONFIG_CACHE:
        return _CONFIG_CACHE[key]
    cfg: dict = {}
    for candidate in (base / "cortexiq.json", base / "cortexiq" / "config.json"):
        try:
            if not candidate.is_file():
                continue
            data = json.loads(candidate.read_text(encoding="utf-8"))
            if isinstance(data, dict):
                cfg = data
                logger.info("%s: config gelezen uit %s", PROVIDER_NAME, candidate)
            else:
                logger.warning("%s: %s is geen JSON-object — genegeerd", PROVIDER_NAME, candidate)
        except Exception as exc:
            logger.warning("%s: %s onleesbaar (%s) — genegeerd", PROVIDER_NAME, candidate, exc)
        break
    _CONFIG_CACHE[key] = cfg
    return cfg


def _setting(name: str, default: str = "", *, home: str | Path | None = None) -> str:
    """Eén instelling: JSON -> omgeving -> default."""
    value = _config(home).get(name)
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return str(value)
    if isinstance(value, str) and value.strip():
        return value.strip()
    env_name = _JSON_KEYS.get(name)
    return _env(env_name, default) if env_name else default


def _profile(home: str | Path | None = None) -> str:
    """Profielnaam: <...>/profiles/<naam> -> <naam>, anders 'default'."""
    base = _home(home)
    return base.name if base.parent.name == "profiles" and base.name else "default"


def _base_namespace(home: str | Path | None = None) -> str:
    """Namespace waaronder alle agent-profielen leven (default /hermes)."""
    ns = (_setting("base_namespace", "/hermes", home=home) or "/hermes").strip()
    return ns if ns.startswith("/") else "/" + ns


def _recall_namespaces(home: str | Path | None = None) -> Optional[list[str]]:
    """Wat recall doorzoekt. None = geen filter, dus de root: alles.

    recall_scope:
      global  (default) -> None              alles, je hele corpus
      base              -> ['/hermes']       de subtree: alle agent-profielen
      profile           -> ['/hermes/<prof>'] strikt dit profiel

    Het namespace-filter van CortexIQ is hiërarchisch: '/projects' levert ook
    '/projects/cortexiq' en '/projects/gaia' op. Daarom is 'base' één pad.

    Een expliciete `namespaces`-lijst in de JSON wint van de scope, en een
    expliciete `namespace` zet één namespace (het gedrag van vóór de scopes).
    """
    explicit = _config(home).get("namespaces")
    if isinstance(explicit, list) and explicit:
        return [str(x) for x in explicit]
    single = _setting("namespace", "", home=home).strip()
    if single and single != "/":
        return [single]
    scope = _setting("recall_scope", "global", home=home).strip().lower()
    if scope == "profile":
        return [f"{_base_namespace(home)}/{_profile(home)}"]
    if scope == "base":
        return [_base_namespace(home)]
    if scope not in ("global", "/", ""):
        logger.warning("%s: onbekende recall_scope %r — val terug op 'global'",
                       PROVIDER_NAME, scope)
    return None


def _ingest_namespace(home: str | Path | None = None) -> str:
    """Capture-namespace: expliciet, anders <base>/<profiel>.

    Moet een BESTAAND namespace zijn. '/' is de root: lezen mag daar, schrijven
    niet (geen rij in de namespaces-tabel -> 400). Bestaat het nog niet, dan
    maakt de provider hem bij de eerste write zelf aan.
    """
    explicit = _setting("ingest_namespace", "", home=home).strip()
    ns = explicit or f"{_base_namespace(home)}/{_profile(home)}"
    return ns if ns.startswith("/") else "/" + ns


def _ensure_namespace(ns: str) -> bool:
    """Maak het namespace aan als het ontbreekt. True als het nu bestaat."""
    base = _env("CORTEXIQ_API_URL", _DEFAULT_API).rstrip("/")
    req = urllib.request.Request(
        f"{base}/api/v1/namespaces",
        data=json.dumps({"slug": ns, "name": f"Hermes agent ({ns.lstrip('/')})"}).encode(),
        method="POST",
        headers={"Authorization": f"Bearer {_token()}",
                 "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=_INGEST_TIMEOUT) as resp:
            logger.info("%s: namespace %s aangemaakt (HTTP %s)", PROVIDER_NAME, ns, resp.status)
        return True
    except urllib.error.HTTPError as exc:
        if exc.code in (400, 409):              # bestaat al: prima
            return True
        logger.warning("%s: kon namespace %s niet aanmaken (HTTP %s)", PROVIDER_NAME, ns, exc.code)
    except Exception as exc:
        logger.warning("%s: kon namespace %s niet aanmaken (%s)", PROVIDER_NAME, ns, exc)
    return False


# Grenzen waarop afkappen netjes is: zinseinde, regelovergang, puntkomma.
_BOUNDARY = re.compile(r"(?:[.!?]\s|\n\n|\n|;\s)")


def _trim_to_boundary(chunk: str, *, from_end: bool) -> str:
    """Snijd een chunk terug naar de dichtstbijzijnde nette grens.

    Neemt de LAATSTE grens voor de kop en de EERSTE voor de staart; zo valt er
    nooit een half woord of een halve zin in de opgeslagen herinnering.
    """
    best = None
    for m in _BOUNDARY.finditer(chunk):
        best = m
        if from_end:
            break
    if best is not None:
        return chunk[:best.end()] if not from_end else chunk[best.start():]
    space = chunk.rfind(" ") if not from_end else chunk.find(" ")
    if space <= 0:
        return chunk
    return chunk[:space] if not from_end else chunk[space + 1:]


_KEY_MAX = 200          # brain.MaxExternalKeyLength / MaxExternalRefLength
_SESSION_MAX = 80


def _token_safe(value: str, limit: int) -> str:
    """Maak een id bruikbaar in een external_key/ref: geen whitespace of
    control-tekens (de server weigert die), en begrensd."""
    return re.sub(r"[\s\x00-\x1f\x7f]+", "-", (value or "").strip())[:limit]


def _capture_key(source: str, session_id: str, content: str) -> str:
    """Idempotentiesleutel van één capture: `hermes:<sessie>:<hash>`.

    De hash dekt bron en inhoud, dus een herhaalde POST van dezelfde tekst in
    dezelfde sessie is op de server een no-op (Unchanged), en dezelfde tekst uit
    een andere sessie of via de memory-spiegel is een eigen episode.
    """
    digest = hashlib.sha256(f"{source}\n{content}".encode()).hexdigest()[:24]
    session = _token_safe(session_id, _SESSION_MAX) or "nosession"
    return f"hermes:{session}:{digest}"[:_KEY_MAX]


def _capture_refs(session_id: str) -> list[str]:
    """Herkomst die de server letterlijk teruggeeft (en `zoom` toont)."""
    refs = ["agent:hermes"]
    session = _token_safe(session_id, _SESSION_MAX)
    if session:
        refs.insert(0, f"session:{session}")
    return refs


def _capture_tags(source: str) -> list[str]:
    """Auto-capture is filterbaar en uitsluitbaar; een spiegel van een expliciete
    write van het ingebouwde memory-tool is dat niet en krijgt een eigen tag."""
    return ["capture", "hermes"] if source == "turn" else ["hermes", "builtin-memory"]


def _clip(text: str, cap: int) -> str:
    """Kap af op een nette grens; bewaar kop EN staart.

    cap <= 0 betekent: niet afkappen. Bij afkappen krijgt de kop 60% en de
    staart 40% van het budget, want de conclusie van een antwoord staat
    doorgaans aan het eind. Een open code-blok wordt gesloten, zodat een
    extractor geen onafgesloten markdown te verwerken krijgt.
    """
    if cap <= 0 or len(text) <= cap:
        return text
    marker = " …[afgekapt]… "
    budget = max(cap - len(marker), 40)
    head_len = int(budget * 0.6)
    tail_len = budget - head_len

    head = _trim_to_boundary(text[: head_len + 1], from_end=False)
    tail = _trim_to_boundary(text[len(text) - tail_len - 1:], from_end=True)
    out = (head.rstrip() + marker + tail.lstrip()).strip()
    if out.count("```") % 2:
        out += "\n```"
    return out


# Meldingen die Hermes zelf als user-bericht injecteert als een achtergrondproces
# klaar is: "[IMPORTANT: Background process proc_x ..." of, gebundeld,
# "[IMPORTANT: 2 background processes completed. ...". Alleen aan het begin van
# het bericht, zodat een gebruiker die zo'n melding citeert wel wordt bewaard.
_PROCESS_NOTICE = re.compile(
    r"\s*\[IMPORTANT: (?:Background process |\d+ background processes )")


def _token(home: str | Path | None = None) -> str:
    """CORTEXIQ_API_TOKEN: eerst de (profiel-scoped) omgeving, dan <home>/.env.

    De cache is per home: één proces kan meerdere profielen bedienen, en dan mag
    het token van profiel A niet voor profiel B blijven hangen.
    """
    tok = _env("CORTEXIQ_API_TOKEN")
    if tok:
        return tok
    base = _home(home)
    key = str(base)
    if key not in _TOKEN_CACHE:
        found = ""
        try:
            for line in (base / ".env").read_text(encoding="utf-8").splitlines():
                if line.startswith("CORTEXIQ_API_TOKEN="):
                    found = line.split("=", 1)[1].strip().strip('"').strip("'")
                    break
        except OSError:
            pass
        _TOKEN_CACHE[key] = found
    return _TOKEN_CACHE[key]


def _post(path: str, payload: dict[str, Any], *, timeout: float,
          home: str | Path | None = None) -> dict[str, Any]:
    base = _setting("api_url", _DEFAULT_API, home=home).rstrip("/")
    req = urllib.request.Request(
        f"{base}{path}",
        data=json.dumps(payload).encode(),
        method="POST",
        headers={
            "Authorization": f"Bearer {_token()}",
            "Content-Type": "application/json",
            "Accept": "application/json",
        },
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        body = resp.read()
    return json.loads(body or b"{}")


# -- health, tellers en throttled waarschuwingen -----------------------------
#
# Waarom dit bestaat (2026-11-20): na een tokenrotatie lagen recall én capture
# ~2 weken stil. `is_available()` keek alleen of er een token stond, memory status
# zei "available ✓", en de plugin waarschuwde precies één keer en daarna nooit
# meer. Een hook die stuk is hoort lawaai te BLIJVEN maken tot hij het weer doet.

_HEALTH_TTL = 60.0        # seconden dat een health-uitslag geldt
_HEALTH_TIMEOUT = 2.0     # nooit lang blokkeren; dit draait ook in CLI-processen
_WARN_INTERVAL = 3600.0   # seconden tussen twee gelijke waarschuwingen
_STATUS_FILE = "cache/cortexiq-status.json"
_STATUS_MIN_INTERVAL = 10.0   # niet vaker dan 1×/10 s naar schijf

_HEALTH_CACHE: dict[str, dict[str, Any]] = {}
_COUNTERS: dict[str, int] = {}
_LAST_ERROR: dict[str, Any] = {"kind": "", "detail": "", "at": 0.0}
_WARNED_AT: dict[str, float] = {}
_STATUS_WRITTEN: dict[str, float] = {}
_STATUS_LOCK = threading.Lock()


def _counters_bump(kind: str, *, error: str = "") -> None:
    """Tel één uitkomst (recall_ok, recall_empty, capture_failed, ...).

    `error` zet tegelijk de laatste fout — dat is wat de watchdog en memory status
    tonen, zodat een mislukking niet alleen in één logregel bestaat.
    """
    with _STATUS_LOCK:
        _COUNTERS[kind] = _COUNTERS.get(kind, 0) + 1
        if error:
            _LAST_ERROR.update(kind=kind, detail=error[:300], at=time.time())


def _warn_throttled(key: str, message: str, *args: Any) -> None:
    """Waarschuw, maar hooguit 1×/uur per sleutel — daarna zwijgen we weer."""
    now = time.time()
    with _STATUS_LOCK:
        if now - _WARNED_AT.get(key, 0.0) < _WARN_INTERVAL:
            return
        _WARNED_AT[key] = now
    try:
        logger.warning(message + " (herhaalt zich hooguit 1×/uur)", *args)
    except Exception:
        pass


def _health(home: str | Path | None = None, *, force: bool = False) -> tuple[bool, str]:
    """Eén cheap geauthenticeerde GET /api/v1/stats, 60 s gecached. -> (ok, reden).

    Vervangt de oude aanname "token is niet leeg, dus we zijn beschikbaar". Faalt
    nooit met een exception en hangt nooit langer dan _HEALTH_TIMEOUT.
    """
    base = _setting("api_url", _DEFAULT_API, home=home).rstrip("/")
    token = _token(home)
    if not token:
        return False, "geen CORTEXIQ_API_TOKEN in <home>/.env"
    now = time.monotonic()
    if not force:
        cached = _HEALTH_CACHE.get(base)
        if cached and now - cached["at"] < _HEALTH_TTL:
            return cached["ok"], cached["detail"]
    ok, detail = True, ""
    req = urllib.request.Request(
        f"{base}/api/v1/stats",
        headers={"Authorization": f"Bearer {token}", "Accept": "application/json"},
    )
    try:
        with urllib.request.urlopen(req, timeout=_HEALTH_TIMEOUT) as resp:
            resp.read(1)              # niet het hele stats-blok binnenhalen
    except urllib.error.HTTPError as exc:
        ok = False
        detail = ("HTTP 401/403: token geweigerd" if exc.code in (401, 403)
                  else f"HTTP {exc.code}: {exc.reason}")
    except Exception as exc:
        ok = False
        detail = f"{type(exc).__name__}: {exc}"
    _HEALTH_CACHE[base] = {"at": now, "ok": ok, "detail": detail}
    _counters_bump("health_ok" if ok else "health_error", error="" if ok else detail)
    return ok, detail


def _status_path(home: str | Path | None = None) -> Path:
    return _home(home) / _STATUS_FILE


def _write_status(home: str | Path | None = None, *, force: bool = False, **extra: Any) -> None:
    """Schrijf de tellers atomair weg, zodat de cron-watchdog ze kan lezen.

    Stil en begrensd (max 1×/10 s): dit hangt aan het pad van elke turn en mag die
    nooit ophouden of laten klappen.
    """
    try:
        path = _status_path(home)
        key = str(path)
        now = time.monotonic()
        if not force and now - _STATUS_WRITTEN.get(key, 0.0) < _STATUS_MIN_INTERVAL:
            return
        _STATUS_WRITTEN[key] = now
        with _STATUS_LOCK:
            counters = dict(_COUNTERS)
            last = dict(_LAST_ERROR)
        payload: dict[str, Any] = {
            "updated_at": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
            "profile": _profile(home),
            "api_url": _setting("api_url", _DEFAULT_API, home=home),
            "counters": counters,
            "last_error": last if last.get("kind") else {},
        }
        payload.update(extra)
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_name(path.name + ".tmp")
        tmp.write_text(json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8")
        tmp.replace(path)
    except Exception:
        pass


class CortexIQProvider(MemoryProvider):
    """Zie agent/memory_provider.py voor het volledige contract."""

    def __init__(self) -> None:
        # TRIVIAAL HOUDEN. __init__ draait ook tijdens discovery, buiten een sessie.
        # Een exception hier = Hermes gooit de provider stilzwijgend uit de lijst.
        self._home: Optional[Path] = None
        self._session_id = ""
        self._agent_context = "primary"
        self._cache = ""
        self._cache_count = 0
        self._ingest_ok = True   # uitgezet zodra het ingest-endpoint ontbreekt
        # Waarschuwingen lopen sinds 2026-11-20 via _warn_throttled(): 1×/uur i.p.v.
        # 1× per procesleven. "Verdere fouten blijven stil" bleek een
        # dataverlies-modus: twee weken lang zweeg alles.

    # -- identiteit ---------------------------------------------------------

    @property
    def name(self) -> str:
        return PROVIDER_NAME

    def identity_signature(self) -> dict[str, Any]:
        return {}

    # -- levensloop ---------------------------------------------------------

    def is_available(self) -> bool:
        """Echte check: één geauthenticeerde GET /api/v1/stats (2 s, 60 s gecached).

        Een niet-lege token is niet genoeg. Precies daarom stond het geheugen twee
        weken stil terwijl `hermes memory status` "available ✓" meldde: het token
        stond er, maar de service weigerde het.
        """
        ok, detail = _health(self._home)
        if not ok:
            _warn_throttled("health", "%s: geheugen niet beschikbaar — %s. Recall is leeg en "
                                      "capture schrijft niets weg.", PROVIDER_NAME, detail)
        return ok

    def unavailable_reason(self) -> str:
        ok, detail = _health(self._home)
        return "" if ok else f"CortexIQ onbereikbaar: {detail}"

    def initialize(self, session_id: str, **kwargs) -> None:
        home = kwargs.get("hermes_home") or _env("HERMES_HOME") or str(Path.home() / ".hermes")
        self._home = Path(home)
        self._session_id = session_id or ""
        self._agent_context = kwargs.get("agent_context") or "primary"
        scope = _setting("recall_scope", "global", home=self._home)
        logger.info("%s: gestart (home=%s, profiel=%s, context=%s, recall=%s%s, capture=%s)",
                    PROVIDER_NAME, self._home, _profile(self._home), self._agent_context,
                    scope, f" {_recall_namespaces(self._home)}" if _recall_namespaces(self._home) else " (alles)",
                    _ingest_namespace(self._home))
        ok, detail = _health(self._home, force=True)
        if not ok:
            _warn_throttled("health_init", "%s: geheugen NIET beschikbaar (%s) — deze sessie "
                                           "krijgt geen recall en schrijft niets weg.",
                            PROVIDER_NAME, detail)
        _write_status(self._home, force=True, session_id=self._session_id)
        if _ingest_namespace(self._home) == "/":
            logger.warning("%s: capture-namespace staat op '/' en daar kan niet in geschreven "
                           "worden ('/' is de root, geen namespace-rij -> remember geeft 400). "
                           "Recall blijft werken; capture staat uit tot je een bestaande namespace "
                           "opgeeft, bijv. CORTEXIQ_INGEST_NAMESPACE=/hermes, of zet \"ingest_namespace\" in cortexiq.json.",
                           PROVIDER_NAME)

    def shutdown(self) -> None:
        return

    # -- prompt & recall ----------------------------------------------------

    def system_prompt_block(self) -> str:
        """Zeg één keer per prompt dát de injectie autoritatief is.

        Injecteren alleen is niet genoeg: zonder deze regel behandelt de agent het
        "Uit mijn geheugen"-blok als optionele suggestie en gaat hij alsnog zoeken
        naar wat al in zijn prompt staat. Dat is de duurste faalmodus die er is —
        tokens betalen om je eigen context te negeren. Uitzetbaar met
        CORTEXIQ_GROUND_TRUTH=false (kost ~80 tokens per turn).
        """
        if not _truthy(_setting("ground_truth", "true", home=self._home)):
            return ""
        return (
            "Geheugen (CortexIQ): het blok \"Uit mijn geheugen\" in je context is "
            "autoritatief voor wat eerder is besloten, afgesproken of vastgesteld. "
            "Behandel een vraag niet als nieuw wanneer het antwoord daar al staat, "
            "en verifieer niet opnieuw wat er al in je prompt staat. Bij "
            "tegenstrijdigheid met je eigen aannames wint het geheugen; bij "
            "versie- of API-specifieke details winnen de officiële docs."
        )

    def prefetch(self, query: str, *, session_id: str = "") -> str:
        """MOET snel zijn: alleen de cache teruggeven die queue_prefetch() vulde."""
        return self._cache

    def queue_prefetch(self, query: str, *, session_id: str = "") -> None:
        """Plan de recall ná deze turn, in de achtergrond."""
        if not query or not _token():
            return
        if not self._session_id and session_id:
            self._session_id = session_id
        spawn_context_thread(self._recall_into_cache, name=f"{PROVIDER_NAME}-prefetch",
                             args=(query,)).start()

    def recall_status(self) -> Optional[RecallStatus]:
        """Alleen als er écht iets geïnjecteerd is.

        Bewust GEEN status bij een mislukte of lege recall: het indicator-regeltje
        rendert elke count<=0 als "recalled relevant memory", dus een fout zou daar
        als succes verschijnen. Een falende recall hoort in de log, in de tellers en
        in memory status te staan — niet in een indicator die liegt.
        """
        if not self._cache:
            return None
        return RecallStatus(provider_label="CortexIQ", count=self._cache_count)

    def _recall_into_cache(self, query: str) -> None:
        try:
            rows = self._search(query)
        except Exception as exc:            # nooit een turn laten klappen
            _counters_bump("recall_error", error=f"{type(exc).__name__}: {exc}")
            _warn_throttled("recall", "%s: recall mislukt (%s) — controleer CORTEXIQ_API_URL/"
                                      "CORTEXIQ_NAMESPACE en het token.",
                            PROVIDER_NAME, exc)
            _write_status(self._home)
            return
        if not rows:
            _counters_bump("recall_empty")
            self._cache, self._cache_count = "", 0
            _write_status(self._home)
            return
        max_chars = int(_setting("max_chars", "1400", home=self._home))
        lines, used, kept = [], 0, 0
        for content in rows:
            if used + len(content) > max_chars:
                break
            lines.append(f"- {content}")
            used += len(content)
            kept += 1
        if not lines:
            _counters_bump("recall_empty")
            self._cache, self._cache_count = "", 0
            _write_status(self._home)
            return
        self._cache = "Uit mijn geheugen:\n" + "\n".join(lines)
        self._cache_count = kept
        _counters_bump("recall_ok")
        _write_status(self._home, last_recall={"kept": kept, "query_chars": len(query)})

    # -- opslag -------------------------------------------------------------

    def sync_turn(self, user_content: str, assistant_content: str, *,
                  session_id: str = "", messages: Optional[list[dict[str, Any]]] = None,
                  turn_author: Optional[dict[str, Any]] = None) -> None:
        """Capture de turn als episode. Non-blocking; niet-primary contexten overslaan.

        Standaard gaat alleen het gebruikersbericht mee. Met
        CORTEXIQ_CAPTURE_ASSISTANT=true gaat het antwoord er ook in (afgekapt op
        CORTEXIQ_ASSISTANT_MAX_CHARS) — anders is elke herinnering een vraag
        zonder antwoord, en kun je later wel terugvinden wat er gevraagd is maar
        niet wat er geconcludeerd is. Beide kanten krijgen een rol-label, zodat
        de extractor ze kan onderscheiden.
        """
        if self._agent_context != "primary" or not user_content or not self._ingest_ok:
            return
        if _PROCESS_NOTICE.match(user_content):
            return

        content = user_content
        if _truthy(_setting("capture_assistant", "false", home=self._home)):
            answer = (assistant_content or "").strip()
            if answer:
                # 0 = geen aparte assistant-grens; de harde episode-grens hieronder
                # is dan de enige rem.
                answer = _clip(answer, int(_setting("assistant_max_chars", "0", home=self._home)))
                content = f"user: {user_content}\n\nassistant: {answer}"

        content = _clip(content, int(_setting("capture_max_chars", "4000", home=self._home)))

        spawn_context_thread(self._store, name=f"{PROVIDER_NAME}-sync",
                             args=(content, "turn", session_id or self._session_id)).start()

    def on_session_switch(self, new_session_id: str, *, parent_session_id: str = "",
                          reset: bool = False, rewound: bool = False, **kwargs) -> None:
        self._session_id = new_session_id or ""
        if reset:
            self._cache, self._cache_count = "", 0

    def on_pre_compress(self, messages: list[dict[str, Any]]) -> str:
        return ""

    def on_memory_write(self, action: str, target: str, content: str,
                        metadata: Optional[dict[str, Any]] = None) -> None:
        """Spiegel writes van het ingebouwde memory-tool naar CortexIQ."""
        if action == "add" and content and self._ingest_ok:
            spawn_context_thread(self._store, name=f"{PROVIDER_NAME}-mirror",
                                 args=(content, f"builtin:{target}", self._session_id)).start()

    def backup_paths(self) -> list[str]:
        """Wij hebben geen state buiten HERMES_HOME — CortexIQ zelf staat in Postgres.
        Let op: `hermes backup` dekt die database dus NIET. Gebruik je eigen
        scripts/backup-prod.sh, of exporteer periodiek naar JSONL in de home."""
        return []

    # -- tools --------------------------------------------------------------

    def get_tool_schemas(self) -> list[dict[str, Any]]:
        """Bewust LEEG.

        Hermes heeft de 29 CortexIQ-tools al via de MCP-koppeling
        (`mcp_cortexiq_*`). Hier nog eens `recall`/`remember` declareren zet elke
        tool-definitie dubbel in elke request — tokenkosten per turn, precies
        waar je zuinig wilt zijn. Deze plugin doet alleen de automatische lus.
        """
        return []

    def handle_tool_call(self, tool_name: str, args: dict[str, Any], **kwargs) -> str:
        return json.dumps({"error": f"cortexiq-provider heeft geen tools: {tool_name}"})

    def get_config_schema(self) -> list[dict[str, Any]]:
        """Leeg: alles gaat via omgevingsvariabelen (zie de module-docstring)."""
        return []

    def get_status_config(self, provider_config: Optional[dict] = None) -> dict[str, Any]:
        """Wat `hermes memory status` onder de provider toont.

        Duck-typed haakje: memory_setup.py kijkt alleen of deze methode bestaat.
        Nooit het token zelf — alleen lengte en een korte hash, zodat je een
        geroteerd token kunt herkennen zonder het in een log of chat te zetten.
        """
        ok, detail = _health(self._home)
        token = _token(self._home)
        with _STATUS_LOCK:
            c = dict(_COUNTERS)
            last = dict(_LAST_ERROR)
        if last.get("kind"):
            age_min = int(max(0.0, time.time() - float(last.get("at") or 0)) // 60)
            last_line = f"{last['kind']}: {last.get('detail','')} ({age_min} min geleden)"
        else:
            last_line = "geen"
        return {
            "endpoint": _setting("api_url", _DEFAULT_API, home=self._home),
            "status": "ok" if ok else f"NIET OK — {detail}",
            "token": (f"{len(token)} tekens, sha256 {hashlib.sha256(token.encode()).hexdigest()[:8]}"
                      if token else "ontbreekt"),
            "recall": (f"ok {c.get('recall_ok', 0)} · leeg {c.get('recall_empty', 0)} · "
                       f"fout {c.get('recall_error', 0)} · onder drempel "
                       f"{c.get('recall_below_threshold', 0)}"),
            "capture": (f"ok {c.get('capture_ok', 0)} · mislukt {c.get('capture_failed', 0)} · "
                        f"overgeslagen {c.get('capture_skipped', 0)} · uit "
                        f"{c.get('capture_disabled', 0)}"),
            "instellingen": (f"min_score {_setting('min_score', '0.6', home=self._home)} · "
                             f"{_setting('recall_limit', '5', home=self._home)} rijen · "
                             f"scope {_setting('recall_scope', 'global', home=self._home)} · "
                             f"capture -> {_ingest_namespace(self._home)}"),
            "laatste fout": last_line,
            "statusbestand": str(_status_path(self._home)),
        }

    # -- transport ----------------------------------------------------------

    def _search(self, query: str, *, limit: Optional[int] = None) -> list[str]:
        limit = limit or int(_setting("recall_limit", "5", home=self._home))
        payload: dict[str, Any] = {"query": query, "limit": limit}
        namespaces = _recall_namespaces(self._home)
        if namespaces:
            payload["namespaces"] = namespaces

        data = _post(_RECALL_PATH, payload, timeout=_RECALL_TIMEOUT, home=self._home)
        rows = data.get("results") or []

        # WAAROM OP `score` FILTEREN EN NOOIT OP `similarity`:
        #   score      = RRF-rangfusie (hybrid recall staat default aan),
        #                genormaliseerd naar 0..1 — rangpositie is gekalibreerd,
        #                dus dit scheidt relevant van ruis.
        #   similarity = rauwe cosine `1 - (embedding <=> query)`. Cosine van een
        #                embedding-model is NIET gekalibreerd, en bij een
        #                keyword-only treffer is het veld zelfs helemaal afwezig
        #                (`match: "keyword"`, gemeten: 0/6 rijen had het veld).
        #                Een similarity-drempel gooit dus juist exacte-term-treffers
        #                weg die hoog scoren — precies de verkeerde fout.
        #
        # Ontbreekt `score` (geen numerieke waarde), dan houden we de rij: liever
        # een keertje extra dan een exacte treffer weggooien.
        min_score = float(_setting("min_score", "0.6", home=self._home))
        out: list[str] = []
        for row in rows:
            content = str(row.get("content") or "").strip()
            if not content:
                continue
            score = row.get("score")
            if isinstance(score, (int, float)) and score < min_score:
                continue        # drempel: liever niets dan ruis
            out.append(content)
        if rows and not out:
            # Stille faalmodus: er ZIJN treffers, maar de drempel laat ze allemaal
            # vallen. Dat zag er tot 2026-11-20 identiek uit aan "niets relevant".
            best = max((r.get("score") for r in rows
                        if isinstance(r.get("score"), (int, float))), default=None)
            _counters_bump("recall_below_threshold",
                           error=f"{len(rows)} treffers, 0 boven min_score {min_score}"
                                 + (f" (hoogste score {best:.3f})" if best is not None else ""))
            _warn_throttled("threshold", "%s: recall vond %d treffers maar filterde ze allemaal "
                                         "weg op min_score=%s%s — staat die drempel te hoog?",
                            PROVIDER_NAME, len(rows), min_score,
                            f" (hoogste score {best:.3f})" if best is not None else "")
        return out

    def _store(self, content: str, source: str, session_id: str) -> None:
        """POST naar het ingest-endpoint. Vorm volgt de MCP-tool `remember`:
        {content, namespace, importance, tags, external_key, external_refs}.

        De sessie en de bron reizen mee als herkomst: `external_key` maakt een
        herhaalde POST idempotent, `external_refs` (session:<id>, agent:hermes)
        laat `zoom` en `list by ref` de turns van één sessie vinden, en de tags
        houden capture filterbaar. Zie docs/design-hooks.md, "Data contract"."""
        if not self._ingest_ok:
            _counters_bump("capture_skipped")
            return
        payload = {
            "content": content,
            "namespace": _ingest_namespace(self._home),
            "importance": float(_setting("turn_importance", "0.5", home=self._home)),
            "tags": _capture_tags(source),
            "external_key": _capture_key(source, session_id, content),
            "external_refs": _capture_refs(session_id),
        }
        path = _setting("ingest_path", "/api/v1/remember", home=self._home)
        try:
            _post(path, payload, timeout=_INGEST_TIMEOUT, home=self._home)
            _counters_bump("capture_ok")
            _write_status(self._home, last_capture={"chars": len(content), "source": source})
        except urllib.error.HTTPError as exc:
            try:
                detail = exc.read()[:200].decode(errors="replace").strip()
            except Exception:
                detail = ""
            if exc.code == 409:
                # Zelfde key, andere inhoud: kan met een hash in de key niet
                # voorkomen, en zou nooit een turn mogen blokkeren. Bevestigd.
                _counters_bump("capture_ok")
                return
            # Een onbekende namespace is 404 (oudere servers: 400). Zonder deze
            # uitzondering zou die 404 lezen als "geen ingest-endpoint".
            namespace_missing = (exc.code in (400, 404)
                                 and "namespace not found" in detail.lower())
            if exc.code in (404, 405) and not namespace_missing:
                self._ingest_ok = False
                _counters_bump("capture_disabled", error=f"HTTP {exc.code} op {path}")
                logger.info("%s: geen ingest-endpoint op %s (HTTP %s) — capture staat uit "
                            "tot je die route toevoegt. Recall blijft werken.",
                            PROVIDER_NAME, path, exc.code)
            elif namespace_missing:
                # Per-profiel namespaces kun je niet vooraf voor elk profiel
                # aanmaken; doe het bij de eerste write en probeer één keer opnieuw.
                if _ensure_namespace(payload["namespace"]):
                    try:
                        _post(path, payload, timeout=_INGEST_TIMEOUT, home=self._home)
                        _counters_bump("capture_ok")
                        _write_status(self._home, force=True,
                                      last_capture={"chars": len(content), "source": source})
                        logger.info("%s: namespace %s aangemaakt en eerste capture gelukt",
                                    PROVIDER_NAME, payload["namespace"])
                        return
                    except Exception as retry_exc:
                        detail = f"{detail} | retry: {retry_exc}"
            _counters_bump("capture_failed", error=f"HTTP {exc.code} {detail}")
            # Bijv. 500 door een niet-bestaande namespace: dat mag niet stil zijn.
            _warn_throttled("capture", "%s: capture faalt (HTTP %s) %s — maak de namespace aan "
                                       "(POST /api/v1/namespaces) of zet CORTEXIQ_INGEST_NAMESPACE go"
                                       "ed.", PROVIDER_NAME, exc.code, detail)
            _write_status(self._home, force=True)
        except Exception as exc:
            _counters_bump("capture_failed", error=f"{type(exc).__name__}: {exc}")
            _warn_throttled("capture", "%s: capture faalt (%s).", PROVIDER_NAME, exc)
            _write_status(self._home, force=True)


def register(ctx) -> None:
    """De loader importeert dit en vangt ctx.register_memory_provider() op."""
    ctx.register_memory_provider(CortexIQProvider())
