package plugins

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"agentcommander/internal/contributions"
	pluginapi "agentcommander/plugin-api"
)

// OperationAdmission is installed once by the compiled system composition.
// It produces metadata only; existing handlers retain authority.
type OperationAdmission struct{}

type operationIdentity struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

// identity tolerates invalid non-identity fields but accepts identity only when
// its top-level occurrence is unambiguous and within the contributor namespace.
func operationAdmissionIdentity(owner contributions.Owner, raw []byte) operationIdentity {
	if len(raw) > 64<<10 || !utf8.Valid(raw) {
		return operationIdentity{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return operationIdentity{}
	}
	var id string
	var version int
	ids, versions := 0, 0
	idAlias, versionAlias := false, false
	for dec.More() {
		token, err := dec.Token()
		if err != nil {
			return operationIdentity{}
		}
		key, ok := token.(string)
		if !ok {
			return operationIdentity{}
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return operationIdentity{}
		}
		switch {
		case strings.EqualFold(key, "id"):
			ids++
			if key != "id" {
				idAlias = true
			}
			if key == "id" && json.Unmarshal(value, &id) != nil {
				id = ""
			}
		case strings.EqualFold(key, "version"):
			versions++
			if key != "version" {
				versionAlias = true
			}
			if key == "version" && json.Unmarshal(value, &version) != nil {
				version = 0
			}
		}
	}
	if _, err = dec.Token(); err != nil {
		return operationIdentity{}
	}
	if _, err = dec.Token(); err != io.EOF {
		return operationIdentity{}
	}
	if ids != 1 || idAlias || !pluginID.MatchString(id) || len(id) > 64 || (id != owner.ID && !strings.HasPrefix(id, owner.ID+".")) {
		return operationIdentity{}
	}
	if versions != 1 || versionAlias || version < 1 {
		version = 0
	}
	return operationIdentity{ID: id, Version: version}
}

func (OperationAdmission) Inspect(owner contributions.Owner, point string, value json.RawMessage) (string, string) {
	identity := operationAdmissionIdentity(owner, value)
	marker, _ := json.Marshal(identity)
	if point != OperationPointV2 {
		return string(marker), ""
	}
	if len(value) > 64<<10 {
		return string(marker), "operation v2 input exceeds 65536 bytes"
	}
	// Missing compiled contracts are validator failures, not bad input. The
	// registry catches a panic and quarantines the entire affected group.
	if _, err := pluginapi.Schema("operation-entry"); err != nil {
		panic(err)
	}
	if _, err := pluginapi.Schema("operation-entry-v2"); err != nil {
		panic(err)
	}
	if _, err := operationMeta(); err != nil {
		panic(err)
	}
	got, problems := Operations(pluginapi.ContributionSnapshot{Contributions: []pluginapi.Contribution{{Point: point, Owner: owner.ID, OwnerVersion: owner.Version, System: owner.System, Value: value}}})
	if len(got) != 1 || len(problems) != 0 {
		return string(marker), "invalid operation v2 input"
	}
	return string(marker), ""
}

func namespacesOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}
func identityInNamespace(id, owner string) bool {
	return id == owner || strings.HasPrefix(id, owner+".")
}
func possibleOperationCollision(a contributions.AdmissionEntry, ai operationIdentity, b contributions.AdmissionEntry, bi operationIdentity) bool {
	if ai.ID != "" && bi.ID != "" {
		return ai.ID == bi.ID && (ai.Version == 0 || bi.Version == 0 || ai.Version == bi.Version)
	}
	if ai.ID != "" {
		return identityInNamespace(ai.ID, b.Ref.Owner)
	}
	if bi.ID != "" {
		return identityInNamespace(bi.ID, a.Ref.Owner)
	}
	return namespacesOverlap(a.Ref.Owner, b.Ref.Owner)
}
func (OperationAdmission) Group(entries []contributions.AdmissionEntry) map[contributions.AdmissionRef]string {
	blocked := map[contributions.AdmissionRef]string{}
	ids := make([]operationIdentity, len(entries))
	for i, e := range entries {
		if e.Marker != "" && json.Unmarshal([]byte(e.Marker), &ids[i]) != nil {
			panic("invalid admission marker")
		}
	}
	for i, a := range entries {
		if a.Ref.Point != OperationPointV2 {
			continue
		}
		reason := fmt.Sprintf("operation contribution may collide with %s entry %d", a.Ref.Point, a.Ref.Index)
		for j, b := range entries {
			if i == j || (b.Ref.Point != OperationPoint && b.Ref.Point != OperationPointV2) {
				continue
			}
			if possibleOperationCollision(a, ids[i], b, ids[j]) {
				if b.Accepted {
					blocked[b.Ref] = reason
				}
				if a.Accepted {
					blocked[a.Ref] = "operation contribution may collide across points or versions"
				}
			}
		}
	}
	return blocked
}
