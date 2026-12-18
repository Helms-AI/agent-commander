package contributions

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
)

// AdmissionPolicy is a compiled, system-installed policy. Implementations
// must be deterministic, bounded, non-reentrant and perform no I/O. The
// registry does not derive authorization from these metadata checks.
type AdmissionPolicy interface {
	Inspect(owner Owner, point string, value json.RawMessage) (marker string, reason string)
	Group(entries []AdmissionEntry) map[AdmissionRef]string
}

type AdmissionRef struct {
	Owner, Point string
	Index        int
}
type AdmissionEntry struct {
	Ref      AdmissionRef
	Marker   string
	Accepted bool
	Held     bool
}
type admissionInfo struct {
	Marker, Reason string
	Fault          bool
}
type acceptedEntry struct {
	Index int
	Value json.RawMessage
}

const maxAdmissionEntriesPerOwner = 32
const maxAdmissionGroupEntries = 512
const maxAdmissionMarkerBytes = 512
const maxAdmissionReasonBytes = 512

func inspectAdmission(policy AdmissionPolicy, owner Owner, point string, raw json.RawMessage) (out admissionInfo) {
	defer func() {
		if recover() != nil {
			out = admissionInfo{Reason: "admission validator failed", Fault: true}
		}
	}()
	out.Marker, out.Reason = policy.Inspect(owner, point, raw)
	if len(out.Marker) > maxAdmissionMarkerBytes || len(out.Reason) > maxAdmissionReasonBytes {
		return admissionInfo{Reason: "admission validator exceeded limits", Fault: true}
	}
	return
}

// InstallSystemAdmission installs a policy from trusted compiled composition.
// Reinstalling the same stateless value, owner and scope is a no-op. Stateful
// or different policies cannot be replaced through this API.
// Existing strict-point values were already normalized: hold them until the
// contributor resubmits original input. Existing other points retain behavior.
func (r *Registry) InstallSystemAdmission(owner Owner, points []string, strict string, policy AdmissionPolicy) error {
	if !owner.System || checkOwner(owner) != nil || policy == nil {
		return fmt.Errorf("admission policy requires a system owner")
	}
	if len(points) == 0 || len(points) > 8 || strict == "" {
		return fmt.Errorf("invalid admission scope")
	}
	scope := map[string]bool{}
	for _, point := range points {
		if !pointPattern.MatchString(point) || scope[point] {
			return fmt.Errorf("invalid admission point %q", point)
		}
		scope[point] = true
	}
	if !scope[strict] {
		return fmt.Errorf("strict admission point missing from scope")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.admission != nil {
		installedType, nextType := reflect.TypeOf(r.admission), reflect.TypeOf(policy)
		if r.admissionOwner == owner && r.admissionStrict == strict && maps.Equal(r.admissionPoints, scope) &&
			installedType == nextType && nextType.Kind() == reflect.Struct && nextType.Size() == 0 {
			return nil
		}
		return fmt.Errorf("system admission already installed")
	}
	if len(r.owners) > maxAdmissionGroupEntries {
		return fmt.Errorf("too many existing owners for bounded admission installation")
	}
	count := 0
	for _, s := range r.owners {
		if len(s.byPoint) > maxAdmissionGroupEntries {
			return fmt.Errorf("too many existing points for bounded admission installation")
		}
		for _, values := range s.byPoint {
			count += len(values)
			if count > maxAdmissionGroupEntries {
				return fmt.Errorf("too many existing entries for bounded admission installation")
			}
		}
	}
	r.admission = policy
	r.admissionOwner = owner
	r.admissionPoints = scope
	r.admissionStrict = strict
	r.admissionOwners = map[string]bool{}
	r.admissionStrictOwners = map[string]bool{}
	r.admissionGeneration++
	for _, s := range r.owners {
		r.trackAdmission(s)
		if s.admission == nil {
			s.admission = map[string][]admissionInfo{}
		}
		for point := range scope {
			values := s.byPoint[point]
			if len(values) == 0 {
				continue
			}
			if point == strict {
				if len(values) > maxAdmissionEntriesPerOwner {
					s.byPoint[point] = []json.RawMessage{nil}
					s.admission[point] = []admissionInfo{{Reason: "admission limit exceeded; resubmit", Fault: true}}
					continue
				}
				markers := make([]admissionInfo, len(values))
				for i := range values {
					values[i] = nil
					markers[i] = admissionInfo{Reason: "original input unavailable; resubmit"}
				}
				s.admission[point] = markers
			} else {
				count := min(len(values), maxAdmissionGroupEntries+1)
				markers := make([]admissionInfo, count)
				for i, value := range values[:count] {
					markers[i] = inspectAdmission(policy, s.owner, point, value)
				}
				s.admission[point] = markers
			}
		}
	}
	r.recheckAll()
	r.changed()
	return nil
}

func (r *Registry) trackAdmission(s *set) {
	if r.admission == nil {
		return
	}
	if len(s.byPoint[r.admissionStrict]) > 0 {
		r.admissionStrictOwners[s.owner.ID] = true
	} else {
		delete(r.admissionStrictOwners, s.owner.ID)
	}
	for point := range r.admissionPoints {
		if len(s.byPoint[point]) > 0 {
			r.admissionOwners[s.owner.ID] = true
			return
		}
	}
	delete(r.admissionOwners, s.owner.ID)
}

func (r *Registry) admissionBlocked(ref AdmissionRef) bool {
	if r.admissionFailed && r.admissionPoints[ref.Point] {
		return true
	}
	_, ok := r.admissionBlocks[ref]
	return ok
}

// recheckAll is called with r.mu held. Scope is capped before invoking the
// policy; a failure withholds the group until the offending state is repaired.
func (r *Registry) recheckAll() {
	for _, s := range r.owners {
		r.check(s)
	}
	r.recomputeAdmission()
}

func (r *Registry) recomputeAdmission() {
	r.admissionBlocks = nil
	r.admissionFailed = false
	if r.admission == nil {
		return
	}
	var entries []AdmissionEntry
	if len(r.admissionStrictOwners) == 0 {
		return
	} // preserve legacy v1 snapshot behavior
	for id := range r.admissionOwners {
		s := r.owners[id]
		accepted := map[AdmissionRef]bool{}
		for point := range r.admissionPoints {
			values := s.accepted[point]
			if len(values) > maxAdmissionGroupEntries {
				r.admissionFailed = true
				return
			}
			for _, v := range values {
				accepted[AdmissionRef{s.owner.ID, point, v.Index}] = true
			}
		}
		for point := range r.admissionPoints {
			values := s.byPoint[point]
			for i := range values {
				if len(entries) >= maxAdmissionGroupEntries {
					r.admissionFailed = true
					return
				}
				infos := s.admission[point]
				info := admissionInfo{Reason: "admission metadata unavailable", Fault: true}
				if i < len(infos) {
					info = infos[i]
				}
				if info.Fault {
					r.admissionFailed = true
					return
				}
				ref := AdmissionRef{s.owner.ID, point, i}
				entries = append(entries, AdmissionEntry{Ref: ref, Marker: info.Marker, Accepted: accepted[ref], Held: !accepted[ref]})
			}
		}
	}
	func() {
		defer func() {
			if recover() != nil {
				r.admissionFailed = true
			}
		}()
		r.admissionBlocks = r.admission.Group(entries)
	}()
	if r.admissionFailed {
		r.admissionBlocks = nil
		return
	}
	if len(r.admissionBlocks) > len(entries) {
		r.admissionFailed = true
		r.admissionBlocks = nil
		return
	}
	valid := make(map[AdmissionRef]bool, len(entries))
	for _, entry := range entries {
		valid[entry.Ref] = true
	}
	for ref, reason := range r.admissionBlocks {
		if !valid[ref] || reason == "" || len(reason) > maxAdmissionReasonBytes {
			r.admissionFailed = true
			r.admissionBlocks = nil
			return
		}
	}
}
