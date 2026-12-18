package plugins

import (
	"os"
	"strings"
	"testing"

	pluginapi "agentcommander/plugin-api"
)

func TestOperationsV2ValidationAndCrossPointCollisions(t *testing.T) {
	raw, err := os.ReadFile("../../plugin-api/examples/operation-entry-v2/valid/array.json")
	if err != nil {
		t.Fatal(err)
	}
	array := string(raw)
	object := strings.Replace(array, `"type": "array"`, `"type": "object"`, 1)
	v2next := strings.Replace(array, `"version": 1`, `"version": 2`, 1)
	badUnicode := strings.Replace(array, `"List entries."`, `"\ud800"`, 1)
	duplicate := strings.Replace(array, `"type": "array"`, `"type": "array", "type": "array"`, 1)
	badRef := strings.Replace(array, `"type": "array"`, `"type": "array", "$ref": "https://example.invalid/schema"`, 1)
	cases := []struct {
		name    string
		entries []pluginapi.Contribution
		want    int
		problem bool
	}{
		{"v2 array", []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, array)}, 1, false},
		{"cross point collision", []pluginapi.Contribution{entry(OperationPoint, "acme.example", false, object), entry(OperationPointV2, "acme.example", false, array)}, 0, true},
		{"different operation version", []pluginapi.Contribution{entry(OperationPoint, "acme.example", false, object), entry(OperationPointV2, "acme.example", false, v2next)}, 2, false},
		{"duplicate schema keyword", []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, duplicate)}, 0, true},
		{"invalid unicode", []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, badUnicode)}, 0, true},
		{"external schema", []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, badRef)}, 0, true},
		{"oversize", []pluginapi.Contribution{entry(OperationPointV2, "acme.example", false, array+strings.Repeat(" ", 65536))}, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, problems := Operations(pluginapi.ContributionSnapshot{Contributions: tc.entries})
			if len(got) != tc.want || (len(problems) > 0) != tc.problem {
				t.Fatalf("got %+v, problems %+v", got, problems)
			}
			for _, c := range got {
				if c.Point != OperationPoint && c.Point != OperationPointV2 {
					t.Fatalf("lost point: %+v", c)
				}
			}
		})
	}
}
