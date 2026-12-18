package plugins

import (
	"encoding/json"
	"testing"

	"agentcommander/internal/contributions"
)

func TestOperationAdmissionIdentityRejectsFoldedKeys(t *testing.T) {
	owner := contributions.Owner{ID: "acme.foo", Version: "1"}
	cases := []struct {
		name, raw string
		want      operationIdentity
	}{
		{"id lowercase then alias", `{"id":"acme.foo.safe","ID":"acme.foo.target","version":1}`, operationIdentity{}},
		{"id alias then lowercase", `{"ID":"acme.foo.target","id":"acme.foo.safe","version":1}`, operationIdentity{}},
		{"escaped id alias", `{"id":"acme.foo.safe","\u0049D":"acme.foo.target","version":1}`, operationIdentity{}},
		{"id alias only", `{"ID":"acme.foo.target","version":1}`, operationIdentity{}},
		{"version lowercase then alias", `{"id":"acme.foo.target","version":2,"Version":1}`, operationIdentity{ID: "acme.foo.target"}},
		{"version alias then lowercase", `{"id":"acme.foo.target","Version":1,"version":2}`, operationIdentity{ID: "acme.foo.target"}},
		{"unicode simple fold", `{"id":"acme.foo.target","version":2,"ver\u017fion":1}`, operationIdentity{ID: "acme.foo.target"}},
		{"unicode simple fold reverse", `{"id":"acme.foo.target","ver\u017fion":1,"version":2}`, operationIdentity{ID: "acme.foo.target"}},
		{"exact identity", `{"id":"acme.foo.target","version":1}`, operationIdentity{ID: "acme.foo.target", Version: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := operationAdmissionIdentity(owner, []byte(tc.raw)); got != tc.want {
				t.Fatalf("identity %+v, want %+v", got, tc.want)
			}
			var binding struct {
				ID      string `json:"id"`
				Version int    `json:"version"`
			}
			if err := json.Unmarshal([]byte(tc.raw), &binding); err != nil {
				t.Fatal(err)
			}
			// A folded alias is observable to Go's ordinary typed binding; the
			// admission identity must never rely on a different single effective key.
			if tc.name == "unicode simple fold" && binding.Version != 1 {
				t.Fatalf("unexpected Go fold semantics: %+v", binding)
			}
		})
	}
}
