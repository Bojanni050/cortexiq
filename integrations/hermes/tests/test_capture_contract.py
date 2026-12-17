"""Capture-contract van de Hermes-plugin (docs/design-hooks.md, "Data contract").

Draait zonder Hermes: de host-module `agent.memory_provider` wordt gestubd. Geen
netwerk; `_post` wordt vervangen door een recorder.

    py -m unittest discover -s integrations/hermes/tests -v
"""
import io
import sys
import types
import unittest
import urllib.error
from pathlib import Path
from unittest import mock

# -- stub van de host ---------------------------------------------------------
_agent = types.ModuleType("agent")
_mp = types.ModuleType("agent.memory_provider")


class _MemoryProvider:  # noqa: D401 - stub
    pass


class _RecallStatus:
    def __init__(self, provider_label="", count=0):
        self.provider_label, self.count = provider_label, count


_mp.MemoryProvider = _MemoryProvider
_mp.RecallStatus = _RecallStatus
_mp.spawn_context_thread = lambda fn, name="", args=(): types.SimpleNamespace(
    start=lambda: fn(*args))
sys.modules.setdefault("agent", _agent)
sys.modules["agent.memory_provider"] = _mp

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "src"))
import cortexiq_hermes as plugin  # noqa: E402

# Zelfde grenzen als internal/brain/external.go.
MAX_KEY = 200
MAX_REF = 200


def _valid_token(s: str, limit: int) -> bool:
    return bool(s) and len(s) <= limit and not any(c.isspace() or ord(c) < 32 for c in s)


class KeyAndRefs(unittest.TestCase):
    def test_key_is_stable_for_same_session_and_content(self):
        a = plugin._capture_key("turn", "s1", "user: hoi")
        self.assertEqual(a, plugin._capture_key("turn", "s1", "user: hoi"))

    def test_key_differs_by_session_content_and_source(self):
        base = plugin._capture_key("turn", "s1", "tekst")
        self.assertNotEqual(base, plugin._capture_key("turn", "s2", "tekst"))
        self.assertNotEqual(base, plugin._capture_key("turn", "s1", "andere tekst"))
        self.assertNotEqual(base, plugin._capture_key("builtin:memory", "s1", "tekst"))

    def test_key_shape_and_server_validity(self):
        key = plugin._capture_key("turn", "s1", "x")
        self.assertTrue(key.startswith("hermes:s1:"))
        self.assertTrue(_valid_token(key, MAX_KEY))

    def test_hostile_session_ids_stay_valid(self):
        for sid in ["met spatie\ten\nnewline", "x" * 500, "", "\x00\x01"]:
            key = plugin._capture_key("turn", sid, "x")
            self.assertTrue(_valid_token(key, MAX_KEY), repr(sid))
            for ref in plugin._capture_refs(sid):
                self.assertTrue(_valid_token(ref, MAX_REF), repr(ref))

    def test_missing_session_uses_placeholder_and_no_session_ref(self):
        self.assertTrue(plugin._capture_key("turn", "", "x").startswith("hermes:nosession:"))
        self.assertEqual(plugin._capture_refs(""), ["agent:hermes"])

    def test_refs_carry_session_and_agent(self):
        self.assertEqual(plugin._capture_refs("abc"), ["session:abc", "agent:hermes"])

    def test_tags_split_capture_from_mirror(self):
        self.assertEqual(plugin._capture_tags("turn"), ["capture", "hermes"])
        self.assertNotIn("capture", plugin._capture_tags("builtin:memory"))


class StorePayload(unittest.TestCase):
    def _provider(self):
        p = plugin.CortexIQProvider()
        p._session_id = "sess-9"
        return p

    def _store(self, source="turn", session="sess-9", content="user: hoi"):
        sent = []
        p = self._provider()
        with mock.patch.object(plugin, "_post", lambda path, payload, **kw: sent.append(payload) or {}), \
                mock.patch.object(plugin, "_ingest_namespace", lambda home=None: "/hermes/test"):
            p._store(content, source, session)
        return sent, p

    def test_payload_has_contract_fields(self):
        (payload,), _ = self._store()
        self.assertEqual(payload["tags"], ["capture", "hermes"])
        self.assertEqual(payload["external_refs"], ["session:sess-9", "agent:hermes"])
        self.assertEqual(payload["external_key"],
                         plugin._capture_key("turn", "sess-9", "user: hoi"))
        self.assertEqual(payload["namespace"], "/hermes/test")
        self.assertEqual(payload["content"], "user: hoi")

    def test_same_turn_twice_sends_same_key(self):
        a, _ = self._store()
        b, _ = self._store()
        self.assertEqual(a[0]["external_key"], b[0]["external_key"])

    def test_conflict_is_acknowledged_silently(self):
        p = self._provider()
        err = urllib.error.HTTPError("u", 409, "Conflict", {}, io.BytesIO(b"external_key exists"))
        with mock.patch.object(plugin, "_post", side_effect=err), \
                mock.patch.object(plugin, "_ingest_namespace", lambda home=None: "/hermes/test"):
            p._store("user: hoi", "turn", "sess-9")
        self.assertTrue(p._ingest_ok)        # capture blijft aan
        self.assertFalse(getattr(p, "_ingest_warned", False))   # geen waarschuwing waard

    def _store_with_first_error(self, code, body):
        p = self._provider()
        err = urllib.error.HTTPError("u", code, "err", {}, io.BytesIO(body))
        with mock.patch.object(plugin, "_post", side_effect=[err, {}]) as post, \
                mock.patch.object(plugin, "_ensure_namespace", return_value=True) as ensure, \
                mock.patch.object(plugin, "_write_status"), \
                mock.patch.object(plugin, "_counters_bump"), \
                mock.patch.object(plugin, "_ingest_namespace", lambda home=None: "/hermes/test"):
            p._store("user: hoi", "turn", "sess-9")
        return p, post, ensure

    def test_unknown_namespace_is_created_and_retried(self):
        body = b'{"error":"brain: namespace not found"}'
        for code in (404, 400):
            with self.subTest(code=code):
                p, post, ensure = self._store_with_first_error(code, body)
                ensure.assert_called_once_with("/hermes/test")
                self.assertEqual(post.call_count, 2)
                self.assertTrue(p._ingest_ok)

    def test_plain_404_still_disables_capture(self):
        p, post, ensure = self._store_with_first_error(404, b"404 page not found")
        ensure.assert_not_called()
        self.assertEqual(post.call_count, 1)
        self.assertFalse(p._ingest_ok)


if __name__ == "__main__":
    unittest.main()
