// Package contributions is the service's contribution registry: every
// extension point's entries, each with the plugin that owns it and that
// plugin's version. Owners add and remove their entries while the service
// runs. Readers take a versioned snapshot; subscribers are woken after each
// change and read a fresh snapshot, so a slow reader never holds up a writer
// and never needs the changes it missed.
//
// Every entry is checked against its point's schema: a kernel point's
// contract schema, or the schema the point's owner declared. The snapshot
// publishes only entries that match. The registry keeps the rest, with the
// reason, and Problems reports them; the owner's other entries stay
// published. An entry for a point nobody has declared waits, and is
// published once a plugin declares that point. An entry for a point another
// third-party plugin owns also needs that plugin in the contributor's
// requires.plugins, at a version in range.
package contributions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	pluginapi "agentcommander/plugin-api"
)

// The same rules as plugin-api/contribution.schema.json.
var (
	pointPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	ownerPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)
)

// Owner is the plugin that registers a set of contributions.
type Owner struct {
	ID      string
	Version string
	// System is true for a plugin compiled into Commander.
	System bool
}

// Registry holds contributions by owner. It is safe for concurrent use.
type Registry struct {
	mu                    sync.Mutex
	revision              int
	owners                map[string]*set
	points                map[string]declared
	watchers              map[chan struct{}]struct{}
	admission             AdmissionPolicy
	admissionOwner        Owner
	admissionPoints       map[string]bool
	admissionStrict       string
	admissionGeneration   uint64
	admissionBlocks       map[AdmissionRef]string
	admissionFailed       bool
	admissionOwners       map[string]bool
	admissionStrictOwners map[string]bool
}

// set is one owner's registration.
type set struct {
	owner Owner
	// byPoint is every entry the owner put, valid or not.
	byPoint map[string][]json.RawMessage
	// declares lists the points the owner declared, sorted.
	declares []string
	// requires is the owner's requires.plugins: plugin ID to version range.
	requires map[string]string
	// accepted holds the entries that match their point's schema; problems
	// lists the others.
	accepted  map[string][]acceptedEntry
	problems  []Problem
	admission map[string][]admissionInfo
}

// New returns an empty registry at revision 0.
func New() *Registry {
	return &Registry{owners: map[string]*set{}, points: map[string]declared{}, watchers: map[chan struct{}]struct{}{}}
}

// Put replaces every contribution of owner with byPoint, keyed by extension
// point, in one change. Entries keep their order within a point. An empty
// byPoint removes the owner. Put returns the revision after the call; it does
// not advance the revision when nothing changes. It refuses the whole call,
// changing nothing, when any point, owner or value is malformed, or when a
// third-party owner uses a system plugin's ID. An entry that does not match
// its point's schema is not a refusal of the call: Put keeps it out of the
// snapshot and Problems reports it.
func (r *Registry) Put(owner Owner, byPoint map[string][]json.RawMessage) (int, error) {
	return r.PutRequiring(owner, byPoint, nil)
}

// PutRequiring is Put for a plugin that names other plugins in its
// manifest's requires.plugins, as plugin ID to version range. An entry for a
// point another third-party plugin declared is published only while that
// plugin is named here and registered at a version in range; Problems
// reports the entry otherwise. A range the host cannot read refuses the call.
func (r *Registry) PutRequiring(owner Owner, byPoint map[string][]json.RawMessage, requires map[string]string) (int, error) {
	r.mu.Lock()
	policy, generation, points, strict := r.admission, r.admissionGeneration, r.admissionPoints, r.admissionStrict
	r.mu.Unlock()
	next, admissions, err := normalizeAdmission(owner, byPoint, policy, points, strict)
	if err != nil {
		return r.Revision(), err
	}
	for id, want := range requires {
		if !ownerPattern.MatchString(id) || id == owner.ID {
			return r.Revision(), fmt.Errorf("%s: requires.plugins names %q, which is not another plugin's ID", owner.ID, id)
		}
		if err := CheckRange(want); err != nil {
			return r.Revision(), fmt.Errorf("%s: requires.plugins %s: %w", owner.ID, id, err)
		}
	}
	requires = maps.Clone(requires)
	r.mu.Lock()
	defer r.mu.Unlock()
	if generation != r.admissionGeneration {
		return r.revision, fmt.Errorf("admission policy changed; retry registration")
	}
	current := r.owners[owner.ID]
	switch {
	case current == nil && len(next) == 0:
		return r.revision, nil
	case current == nil:
		current = &set{owner: owner}
	case current.owner.System && !owner.System:
		return r.revision, fmt.Errorf("%s is a system plugin", owner.ID)
	case current.owner == owner && equal(current.byPoint, next) && equalAdmission(current.admission, admissions) && maps.Equal(current.requires, requires):
		return r.revision, nil
	}
	versionChanged := current.owner.Version != owner.Version
	current.owner, current.byPoint, current.requires = owner, next, requires
	current.admission = admissions
	r.check(current)
	r.store(current)
	r.trackAdmission(current)
	if versionChanged && len(current.declares) > 0 {
		// A new version of a point's owner can move contributors into or out
		// of their requires ranges.
		for _, other := range r.owners {
			r.check(other)
		}
	}
	r.recomputeAdmission()
	r.changed()
	return r.revision, nil
}

// Remove withdraws every contribution and every declared point of the owner
// with this ID. Entries other owners made to its points wait until a plugin
// declares them again. It returns the revision after the call and whether
// the owner had any.
func (r *Registry) Remove(ownerID string) (int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.owners[ownerID]
	if s == nil {
		return r.revision, false
	}
	delete(r.owners, ownerID)
	delete(r.admissionOwners, ownerID)
	delete(r.admissionStrictOwners, ownerID)
	if len(s.declares) > 0 {
		for _, id := range s.declares {
			delete(r.points, id)
		}
		for _, other := range r.owners {
			r.check(other)
		}
	}
	r.recomputeAdmission()
	r.changed()
	return r.revision, true
}

// IsSystem reports whether the owner with this ID is a system plugin the
// registry holds. Put refuses a third-party owner with that ID.
func (r *Registry) IsSystem(ownerID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.owners[ownerID]
	return s != nil && s.owner.System
}

// store keeps the set, or drops it when it holds nothing. The caller holds
// r.mu.
func (r *Registry) store(s *set) {
	if len(s.byPoint) == 0 && len(s.declares) == 0 {
		delete(r.owners, s.owner.ID)
		return
	}
	r.owners[s.owner.ID] = s
}

// Revision is the number of changes since New.
func (r *Registry) Revision() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.revision
}

// Snapshot returns every contribution, sorted by point, then owner, then the
// owner's order. The caller may keep or change it.
func (r *Registry) Snapshot() pluginapi.ContributionSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := pluginapi.ContributionSnapshot{Revision: r.revision, Contributions: []pluginapi.Contribution{}}
	for _, id := range slices.Sorted(maps.Keys(r.owners)) {
		s := r.owners[id]
		for point, values := range s.accepted {
			for _, value := range values {
				if r.admissionBlocked(AdmissionRef{Owner: id, Point: point, Index: value.Index}) {
					continue
				}
				out.Contributions = append(out.Contributions, pluginapi.Contribution{
					Point: point, Owner: s.owner.ID, OwnerVersion: s.owner.Version, System: s.owner.System,
					Value: bytes.Clone(value.Value),
				})
			}
		}
	}
	// Owners are already in order and the sort is stable, so this keeps
	// owner order and each owner's own order within a point.
	slices.SortStableFunc(out.Contributions, func(a, b pluginapi.Contribution) int {
		if c := strings.Compare(a.Point, b.Point); c != 0 {
			return c
		}
		return strings.Compare(a.Owner, b.Owner)
	})
	return out
}

// Subscribe returns a channel that receives a value after each change, and a
// function that ends the subscription. Wakes coalesce: a reader that falls
// behind gets one wake, then reads the current Snapshot. Subscribe before
// taking the first snapshot so no change falls between them.
func (r *Registry) Subscribe() (<-chan struct{}, func()) {
	wake := make(chan struct{}, 1)
	r.mu.Lock()
	r.watchers[wake] = struct{}{}
	r.mu.Unlock()
	var once sync.Once
	return wake, func() {
		once.Do(func() {
			r.mu.Lock()
			delete(r.watchers, wake)
			r.mu.Unlock()
		})
	}
}

// changed advances the revision and wakes every subscriber without waiting.
// The caller holds r.mu.
func (r *Registry) changed() {
	r.revision++
	for wake := range r.watchers {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

// normalize checks a registration and returns compact copies of its values,
// leaving out points with no entries.
func normalize(owner Owner, byPoint map[string][]json.RawMessage) (map[string][]json.RawMessage, error) {
	if err := checkOwner(owner); err != nil {
		return nil, err
	}
	out := map[string][]json.RawMessage{}
	for point, values := range byPoint {
		if !pointPattern.MatchString(point) || len(point) > 64 {
			return nil, fmt.Errorf("%s: extension point %q is malformed", owner.ID, point)
		}
		for i, value := range values {
			var compact bytes.Buffer
			if err := json.Compact(&compact, value); err != nil {
				return nil, fmt.Errorf("%s: %s entry %d is not JSON: %w", owner.ID, point, i, err)
			}
			if compact.Len() == 0 || compact.Bytes()[0] != '{' {
				return nil, fmt.Errorf("%s: %s entry %d is not a JSON object", owner.ID, point, i)
			}
			out[point] = append(out[point], compact.Bytes())
		}
	}
	return out, nil
}

func normalizeAdmission(owner Owner, byPoint map[string][]json.RawMessage, policy AdmissionPolicy, points map[string]bool, strict string) (map[string][]json.RawMessage, map[string][]admissionInfo, error) {
	if policy == nil {
		next, err := normalize(owner, byPoint)
		return next, nil, err
	}
	if err := checkOwner(owner); err != nil {
		return nil, nil, err
	}
	next := map[string][]json.RawMessage{}
	infos := map[string][]admissionInfo{}
	for point, values := range byPoint {
		if !pointPattern.MatchString(point) || len(point) > 64 {
			return nil, nil, fmt.Errorf("%s: extension point %q is malformed", owner.ID, point)
		}
		if point == strict && len(values) > maxAdmissionEntriesPerOwner {
			next[point] = []json.RawMessage{nil}
			infos[point] = []admissionInfo{{Reason: "admission entry limit exceeded", Fault: true}}
			continue
		}
		for i, value := range values {
			var info admissionInfo
			if points[point] && (point == strict || i <= maxAdmissionGroupEntries) {
				info = inspectAdmission(policy, owner, point, value)
			}
			if point == strict && info.Marker == "" && info.Reason == "" {
				info = admissionInfo{Reason: "admission validator returned no marker", Fault: true}
			}
			if point == strict && (info.Reason != "" || info.Fault) {
				next[point] = append(next[point], nil)
				infos[point] = append(infos[point], info)
				continue
			}
			var compact bytes.Buffer
			if err := json.Compact(&compact, value); err != nil {
				return nil, nil, fmt.Errorf("%s: %s entry %d is not JSON: %w", owner.ID, point, i, err)
			}
			if compact.Len() == 0 || compact.Bytes()[0] != '{' {
				return nil, nil, fmt.Errorf("%s: %s entry %d is not a JSON object", owner.ID, point, i)
			}
			next[point] = append(next[point], compact.Bytes())
			if points[point] && (point == strict || i <= maxAdmissionGroupEntries) {
				infos[point] = append(infos[point], info)
			}
		}
	}
	return next, infos, nil
}

func equalAdmission(a, b map[string][]admissionInfo) bool {
	return maps.EqualFunc(a, b, func(x, y []admissionInfo) bool { return slices.Equal(x, y) })
}

func checkOwner(owner Owner) error {
	if !ownerPattern.MatchString(owner.ID) || len(owner.ID) > 64 {
		return fmt.Errorf("owner %q is not a plugin ID", owner.ID)
	}
	if owner.Version == "" || len(owner.Version) > 64 {
		return fmt.Errorf("owner %s needs a version of 1 to 64 characters", owner.ID)
	}
	return nil
}

func equal(a, b map[string][]json.RawMessage) bool {
	return maps.EqualFunc(a, b, func(x, y []json.RawMessage) bool {
		return slices.EqualFunc(x, y, func(p, q json.RawMessage) bool { return bytes.Equal(p, q) })
	})
}
