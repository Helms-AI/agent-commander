package contributions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"

	pluginapi "agentcommander/plugin-api"
)

// maxSchemaBytes caps a declared point's schema, as the manifest caps a
// plugin's settings_schema.
const maxSchemaBytes = 8192

// kernelSchemas names the contract schema for each kernel point, the keys of
// a manifest's contributes. A kernel entry is checked against it the same way
// a plugin-defined point's entry is checked against its owner's schema.
var kernelSchemas = map[string]string{
	"nav.modes":      "nav-mode",
	"nav.groups":     "nav-group",
	"nav.places":     "nav-place",
	"pages":          "page",
	"themes":         "theme",
	"layouts":        "layout",
	"commands":       "command",
	"routes":         "route",
	"events":         "event",
	"tools":          "tool",
	"state.sections": "state-section",
	// hooks.operations is the kernel's hooks point (item 6.6). Its key is
	// dotted, as the design requires of the catalog's one-word rows, so a
	// manifest carries it beside the plugin-defined points.
	"hooks.operations": "hook-entry",
}

// Point is an extension point that a plugin declares for others to
// contribute to.
type Point struct {
	// ID starts with the owner's plugin ID and a dot.
	ID string
	// Version is the point's contract version, from 1.
	Version int
	// Schema is a self-contained JSON Schema for one object entry, at most
	// 8192 bytes.
	Schema json.RawMessage
}

// Problem is one contribution entry the registry holds back from the
// snapshot. The owner's other entries are unaffected.
type Problem struct {
	Point string `json:"point"`
	// Entry is the entry's index in the owner's list for the point.
	Entry  int    `json:"entry"`
	Reason string `json:"reason"`
	// Waiting is true when no plugin has declared the point yet. The entry
	// is published once its owner declares the point and the entry matches.
	Waiting bool `json:"waiting,omitempty"`
	// Needs names the plugin, from the contributor's requires.plugins, that
	// owns the point and is missing or at a version outside the range. The
	// Plugins page says so; the entry returns once that plugin is enabled at
	// a version in range.
	Needs string `json:"needs,omitempty"`
}

func (p Problem) String() string {
	return fmt.Sprintf("%s entry %d: %s", p.Point, p.Entry, p.Reason)
}

// declared is a point in the registry's table.
type declared struct {
	owner string
	// system is true for a point a system plugin declares. Contributing to
	// one needs no requires entry.
	system   bool
	version  int
	schema   []byte
	resolved *jsonschema.Resolved
}

// Declare replaces the extension points owner declares, in one change, and
// checks every contribution to an added, changed or withdrawn point again.
// A system plugin uses the design's catalog names; a third-party plugin's
// point starts with its own ID and a dot. It refuses the whole call, changing
// nothing, when any point is malformed or another owner declared it. It
// returns the revision after the call; unchanged declarations do not
// advance it.
func (r *Registry) Declare(owner Owner, points []Point) (int, error) {
	if err := checkOwner(owner); err != nil {
		return r.Revision(), err
	}
	next := map[string]declared{}
	for _, p := range points {
		d, err := compilePoint(owner, p)
		if err != nil {
			return r.Revision(), fmt.Errorf("%s: extension point %q: %w", owner.ID, p.ID, err)
		}
		if _, repeated := next[p.ID]; repeated {
			return r.Revision(), fmt.Errorf("%s: extension point %q is declared twice", owner.ID, p.ID)
		}
		next[p.ID] = d
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id := range next {
		if d, taken := r.points[id]; taken && d.owner != owner.ID {
			return r.revision, fmt.Errorf("%s: extension point %q is declared by %s", owner.ID, id, d.owner)
		}
	}
	current := r.owners[owner.ID]
	if current == nil {
		current = &set{owner: owner}
	}
	if current.owner.System && !owner.System {
		return r.revision, fmt.Errorf("%s is a system plugin", owner.ID)
	}
	if current.owner == owner && r.sameDeclarations(current.declares, next) {
		return r.revision, nil
	}
	for _, id := range current.declares {
		delete(r.points, id)
	}
	maps.Copy(r.points, next)
	current.owner, current.declares = owner, slices.Sorted(maps.Keys(next))
	r.store(current)
	for _, s := range r.owners {
		r.check(s)
	}
	r.recomputeAdmission()
	r.changed()
	return r.revision, nil
}

// Problems lists the entries of the owner with this ID that the registry
// holds back, sorted by point and entry. It is empty when every entry is
// published.
func (r *Registry) Problems(ownerID string) []Problem {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.owners[ownerID]; s != nil {
		out := slices.Clone(s.problems)
		if r.admissionFailed {
			for point, values := range s.byPoint {
				if r.admissionPoints[point] && len(values) > 0 {
					out = append(out, Problem{Point: point, Entry: -1, Reason: "admission group unavailable"})
				}
			}
			slices.SortFunc(out, compareAdmissionProblems)
			return out
		}
		for point, values := range s.accepted {
			for _, value := range values {
				ref := AdmissionRef{Owner: ownerID, Point: point, Index: value.Index}
				if reason, ok := r.admissionBlocks[ref]; ok {
					out = append(out, Problem{Point: point, Entry: value.Index, Reason: reason})
				}
			}
		}
		slices.SortFunc(out, compareAdmissionProblems)
		return out
	}
	return nil
}

func compareAdmissionProblems(a, b Problem) int {
	if n := strings.Compare(a.Point, b.Point); n != 0 {
		return n
	}
	if a.Entry < b.Entry {
		return -1
	}
	if a.Entry > b.Entry {
		return 1
	}
	return strings.Compare(a.Reason, b.Reason)
}

func compilePoint(owner Owner, p Point) (declared, error) {
	switch {
	// System plugins use the design's catalog names, such as wall.tiles.
	// Third-party points must also start with their plugin's ID.
	case !pointPattern.MatchString(p.ID) || len(p.ID) > 64:
		return declared{}, errors.New("the ID must be a lowercase name of at most 64 characters")
	case kernelSchemas[p.ID] != "" || strings.HasPrefix(p.ID, "nav.") || strings.HasPrefix(p.ID, "state.") || strings.HasPrefix(p.ID, "hooks."):
		return declared{}, errors.New("the kernel owns this name")
	// A manifest's contributes keys outside the kernel's are dotted, so an
	// undotted point could never receive a third-party entry.
	case !strings.Contains(p.ID, "."):
		return declared{}, errors.New("the ID must be dotted, such as harnesses.entries; single-word names belong to the kernel")
	case !owner.System && !strings.HasPrefix(p.ID, owner.ID+"."):
		return declared{}, fmt.Errorf("the ID must start with the plugin ID %q", owner.ID+".")
	case p.Version < 1:
		return declared{}, errors.New("the version must be 1 or more")
	case len(p.Schema) > maxSchemaBytes:
		return declared{}, fmt.Errorf("the schema exceeds %d bytes", maxSchemaBytes)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, p.Schema); err != nil {
		return declared{}, fmt.Errorf("the schema is not JSON: %w", err)
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal(compact.Bytes(), &schema); err != nil || schema.Type != "object" {
		return declared{}, errors.New("the schema must describe a JSON object")
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return declared{}, fmt.Errorf("the schema must be self-contained: %w", err)
	}
	return declared{owner: owner.ID, system: owner.System, version: p.Version, schema: compact.Bytes(), resolved: resolved}, nil
}

// sameDeclarations reports whether next declares exactly the points in ids,
// with the versions and schemas already in the table. The caller holds r.mu.
func (r *Registry) sameDeclarations(ids []string, next map[string]declared) bool {
	return len(ids) == len(next) && !slices.ContainsFunc(ids, func(id string) bool {
		n, held := next[id]
		return !held || r.points[id].version != n.version || r.points[id].system != n.system || !bytes.Equal(r.points[id].schema, n.schema)
	})
}

// schemaFor returns the schema the set's entries of point must match, or a
// reason they are held back. The caller holds r.mu.
//
// An entry to a point another third-party plugin declared needs that plugin
// in the contributor's requires.plugins, at a version in its range. An entry
// waiting for a point that a required plugin would own names that plugin, so
// the Plugins page can say which plugin is missing.
func (r *Registry) schemaFor(s *set, point string) (*jsonschema.Resolved, *Problem) {
	if name := kernelSchemas[point]; name != "" {
		resolved, err := pluginapi.Schema(name)
		if err != nil {
			return nil, &Problem{Reason: "the contract schema does not load: " + err.Error()}
		}
		return resolved, nil
	}
	d, held := r.points[point]
	if !held {
		p := &Problem{Reason: "no plugin declares this extension point", Waiting: true}
		for _, id := range slices.Sorted(maps.Keys(s.requires)) {
			if strings.HasPrefix(point, id+".") {
				p.Needs = id
				p.Reason = fmt.Sprintf("needs plugin %s %s, which is not enabled", id, s.requires[id])
			}
		}
		return nil, p
	}
	if d.system || d.owner == s.owner.ID {
		return d.resolved, nil
	}
	want, named := s.requires[d.owner]
	if !named {
		return nil, &Problem{Reason: fmt.Sprintf("the point belongs to plugin %s, which requires.plugins does not name", d.owner)}
	}
	if have := r.owners[d.owner].owner.Version; !Satisfies(have, want) {
		return nil, &Problem{Needs: d.owner, Reason: fmt.Sprintf("needs plugin %s %s; version %s is enabled", d.owner, want, have)}
	}
	return d.resolved, nil
}

// check sorts the set's entries into those it publishes and those it holds
// back. The caller holds r.mu.
func (r *Registry) check(s *set) {
	s.accepted, s.problems = map[string][]acceptedEntry{}, nil
	for _, point := range slices.Sorted(maps.Keys(s.byPoint)) {
		schema, refused := r.schemaFor(s, point)
		for i, value := range s.byPoint[point] {
			if point == r.admissionStrict && i < len(s.admission[point]) && s.admission[point][i].Reason != "" {
				s.problems = append(s.problems, Problem{Point: point, Entry: i, Reason: s.admission[point][i].Reason})
				continue
			}
			if refused == nil {
				var document any
				err := json.Unmarshal(value, &document)
				if err == nil {
					err = schema.Validate(document)
				}
				if err == nil {
					s.accepted[point] = append(s.accepted[point], acceptedEntry{Index: i, Value: value})
					continue
				}
				s.problems = append(s.problems, Problem{Point: point, Entry: i, Reason: "does not match the point's schema: " + err.Error()})
				continue
			}
			p := *refused
			p.Point, p.Entry = point, i
			s.problems = append(s.problems, p)
		}
	}
}
