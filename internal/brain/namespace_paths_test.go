package brain

import (
	"encoding/json"
	"testing"
)

func TestAnnotateNamespaces(t *testing.T) {
	lookup := func([]int64) (map[int64]string, error) {
		return map[int64]string{7: "/projects/demo", 9: "/self"}, nil
	}
	for name, tc := range map[string]struct{ in, want string }{
		"list": {
			`[{"id":1,"namespace_id":7,"status":"corroborated"}]`,
			`[{"id":1,"namespace":"/projects/demo","namespace_id":7,"status":"corroborated"}]`,
		},
		"nested, both spellings": {
			`{"sources":[{"namespace_id":7}],"facts":[{"NamespaceID":9}]}`,
			`{"facts":[{"NamespaceID":9,"namespace":"/self"}],"sources":[{"namespace":"/projects/demo","namespace_id":7}]}`,
		},
		"large numbers and markup survive": {
			`{"namespace_id":9,"id":9007199254740993,"content":"a <b> & c"}`,
			`{"content":"a <b> & c","id":9007199254740993,"namespace":"/self","namespace_id":9}`,
		},
		"existing field is kept":  {`{"namespace_id":7,"namespace":"x"}`, `{"namespace_id":7,"namespace":"x"}`},
		"unknown id":              {`{"namespace_id":99}`, `{"namespace_id":99}`},
		"nothing to add":          {`{"answer":"yes"}`, `{"answer":"yes"}`},
		"not json":                {`error: "namespace_id" is required`, `error: "namespace_id" is required`},
		"trailing text untouched": {`{"namespace_id":7} {"namespace_id":9}`, `{"namespace_id":7} {"namespace_id":9}`},
	} {
		t.Run(name, func(t *testing.T) {
			got := string(annotateNamespaces([]byte(tc.in), lookup))
			if got != tc.want {
				t.Fatalf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// reflect is where the namespace was missing altogether.
func TestReflectSourceCarriesItsNamespace(t *testing.T) {
	ns := int64(7)
	b, err := json.Marshal(ReflectSource{Type: "fact", ID: 1, NamespaceID: &ns})
	if err != nil {
		t.Fatal(err)
	}
	out := annotateNamespaces(b, func([]int64) (map[int64]string, error) {
		return map[int64]string{7: "/projects/demo"}, nil
	})
	var got map[string]any
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got["namespace"] != "/projects/demo" {
		t.Fatalf("source = %s", out)
	}
}
