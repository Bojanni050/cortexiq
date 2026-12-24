package hindsight_test

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/hindsight"
)

func archive(t *testing.T, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// dryRun feeds the output through the real import validation.
func dryRun(t *testing.T, out []byte) brain.ImportResult {
	t.Helper()
	res, err := (&brain.Brain{}).Import(context.Background(), bytes.NewReader(out), brain.ImportOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed != 0 {
		t.Fatalf("import rejects records: %v", res.Errors)
	}
	return res
}

func TestConvert(t *testing.T) {
	long := strings.Repeat("woord ", 2500)
	z := archive(t, map[string]string{
		"manifest.json": `{"source_bank_id":"b"}`,
		"documents/000000.json": `{"tags":["Project:Cortex IQ","!!"],"created_at":"2026-01-02T03:04:05Z","facts":[
			{"text":"Bo likes Go","fact_type":"world","occurred_start":"2025-05-01T00:00:00+02:00"},
			{"text":"Bo likes Go","fact_type":"experience"},
			{"text":"  ","fact_type":"world"},
			{"text":"` + long + `","fact_type":"experience"}]}`,
		"observations.json": `[{"text":"Bo prefers Go","tags":[]}]`,
	})

	var out bytes.Buffer
	st, err := hindsight.Convert(z, &out, hindsight.Options{Namespace: "/hindsight/b"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Episodes != 3 || st.Duplicates != 1 || st.EmptySkipped != 1 || st.SplitMemories != 1 || st.ObservationsSkipped != 1 {
		t.Fatalf("stats %+v", st)
	}
	if !strings.Contains(out.String(), `"occurred_at":"2025-04-30T22:00:00Z"`) {
		t.Error("event date not carried over")
	}
	if !strings.Contains(out.String(), `"tags":["hindsight","project:cortex-iq"]`) {
		t.Error("tags not normalised")
	}
	if res := dryRun(t, out.Bytes()); res.Episodes != 3 || res.Facts != 0 {
		t.Fatalf("import %+v", res)
	}

	out.Reset()
	if _, err := hindsight.Convert(z, &out, hindsight.Options{Namespace: "/hindsight/b", Observations: true}); err != nil {
		t.Fatal(err)
	}
	if res := dryRun(t, out.Bytes()); res.Facts != 1 {
		t.Fatalf("import %+v", res)
	}
}

func TestConvertSplit(t *testing.T) {
	z := archive(t, map[string]string{
		"manifest.json": `{"source_bank_id":"b"}`,
		"documents/000000.json": `{"id":"d","facts":[
			{"text":"song","fact_type":"world","tags":["a","b","c","d","e","f","g","h","Muziek"]},
			{"text":"client","fact_type":"world","tags":["muziek","klant-x"]},
			{"text":"other","fact_type":"world"}]}`,
		"observations.json": `[{"text":"likes songs","sources":[{"document_id":"d","fact_index":0}]}]`,
	})
	var routes []hindsight.Route
	for _, s := range []string{"klant-x=/projects/klant-x", "muziek=/projects/muziek"} {
		r, err := hindsight.ParseRoute(s)
		if err != nil {
			t.Fatal(err)
		}
		routes = append(routes, r)
	}
	var out bytes.Buffer
	st, err := hindsight.Convert(z, &out, hindsight.Options{Namespace: "/hindsight/b", Observations: true, Routes: routes})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"/projects/muziek": 2, "/projects/klant-x": 1, "/hindsight/b": 1}
	if !reflect.DeepEqual(st.Namespaces, want) {
		t.Fatalf("namespaces %v", st.Namespaces)
	}
	if !strings.Contains(out.String(), `"tags":["hindsight","muziek","a"`) {
		t.Error("routing tag fell off")
	}
	dryRun(t, out.Bytes())
	if _, err := hindsight.ParseRoute("muziek=Projects/x"); err == nil {
		t.Error("bad namespace accepted")
	}
}

func TestConvertList(t *testing.T) {
	list := "\ufeff" + `[
		{"text":"a","fact_type":"world","date":"2026-03-01T10:00:00+00:00","tags":["x"]},
		{"text":"b","fact_type":"experience","occurred_start":"2026-04-01T10:00:00Z","tags":null},
		{"text":"c","fact_type":"observation","proof_count":2}]`
	for _, in := range []string{list, `{"items":` + strings.TrimPrefix(list, "\ufeff") + `}`} {
		var out bytes.Buffer
		st, err := hindsight.ConvertList(strings.NewReader(in), &out, hindsight.Options{Namespace: "/h", Observations: true})
		if err != nil {
			t.Fatal(err)
		}
		if st.Episodes != 2 || st.ObservationFacts != 1 || st.Undated != 0 {
			t.Fatalf("stats %+v", st)
		}
		if !strings.Contains(out.String(), `"occurred_at":"2026-03-01T10:00:00Z"`) {
			t.Error("date not used as event date")
		}
		dryRun(t, out.Bytes())
	}
	if _, err := hindsight.ConvertList(strings.NewReader(`{"a":1}`), &bytes.Buffer{}, hindsight.Options{Namespace: "/h"}); err == nil {
		t.Error("non-list accepted")
	}
}

func TestConvertStrip(t *testing.T) {
	in := `[{"text":"Alex (AI agent) moved house.","fact_type":"world","date":"2026-03-01T10:00:00Z"}]`
	var out bytes.Buffer
	if _, err := hindsight.ConvertList(strings.NewReader(in), &out, hindsight.Options{Namespace: "/h", Strip: []string{" (AI agent)"}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"content":"Alex moved house."`) {
		t.Errorf("label not removed: %s", out.String())
	}
}

func TestConvertLastAndAccentedTags(t *testing.T) {
	in := `[{"text":"A song.","fact_type":"world","tags":["general","Längre än hit","a","b","c","d","e","f"]}]`
	var out bytes.Buffer
	st, err := hindsight.ConvertList(strings.NewReader(in), &out, hindsight.Options{Namespace: "/h", Last: []string{"General"}})
	if err != nil {
		t.Fatal(err)
	}
	want := `"tags":["hindsight","langre-an-hit","a","b","c","d","e","f"]`
	if !strings.Contains(out.String(), want) || st.TagsDropped != 1 {
		t.Fatalf("dropped %d, got %s", st.TagsDropped, out.String())
	}
}

// TestConvertArchive runs against a real archive when one is named.
func TestConvertArchive(t *testing.T) {
	path := os.Getenv("HINDSIGHT_ARCHIVE")
	if path == "" {
		t.Skip("HINDSIGHT_ARCHIVE not set")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	var out bytes.Buffer
	st, err := hindsight.Convert(&z.Reader, &out, hindsight.Options{Namespace: "/hindsight/test", Observations: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%+v", st)
	t.Logf("%+v", dryRun(t, out.Bytes()))
}
