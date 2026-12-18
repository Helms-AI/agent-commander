package service

import (
	"fmt"
	"net/http"

	"agentcommander/internal/contributions"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

// OperationBinding is a verified association between a system plugin's
// operation description and a registered service route. It is discovery
// metadata, not an authorization decision or an executable handler.
type OperationBinding struct {
	Owner        string            `json:"owner"`
	OwnerVersion string            `json:"owner_version"`
	Operation    plugins.Operation `json:"operation"`
	Route        string            `json:"route"`
}

type operationRoute struct {
	owner   contributions.Owner
	id      string
	version int
	pattern string
}

// operationRoutes is built once, during service startup. The feature that
// owns a handler registers its operation at the same site as that handler.
type operationRoutes struct{ routes []operationRoute }

func (o *operationRoutes) handle(mux *routeMux, owner contributions.Owner, id string, version int, pattern string, auth routeAuth, handler http.HandlerFunc) {
	// Keep the existing admission and handler path. No callable handler is
	// retained by the operation catalog.
	mux.handle(pattern, auth, handler)
	o.routes = append(o.routes, operationRoute{owner: owner, id: id, version: version, pattern: pattern})
}

// verified joins untrusted, validated descriptions to trusted registrations.
// A duplicate, missing or mismatched entry is omitted rather than guessed.
// Third-party executable bindings need a separate scoped-host contract.
func (o *operationRoutes) verified(snapshot pluginapi.ContributionSnapshot) ([]OperationBinding, map[string][]string) {
	operations, problems := plugins.Operations(snapshot)
	type key struct {
		id      string
		version int
	}
	byKey := map[key][]operationRoute{}
	byRoute := map[string]int{}
	for _, binding := range o.routes {
		k := key{binding.id, binding.version}
		byKey[k] = append(byKey[k], binding)
		byRoute[binding.pattern]++
	}
	seen := map[key]bool{}
	var verified []OperationBinding
	for _, contribution := range operations {
		entry := contribution.Entry
		k := key{entry.ID, entry.Version}
		seen[k] = true
		// Until bindings and inventory retain the point identity, a v2
		// descriptor cannot safely be joined to a v1 route registration.
		if contribution.Point != plugins.OperationPoint {
			problems[contribution.Owner] = append(problems[contribution.Owner], fmt.Sprintf("operation %s version %d: v2 binding is not supported", entry.ID, entry.Version))
			continue
		}
		if !contribution.System {
			problems[contribution.Owner] = append(problems[contribution.Owner], fmt.Sprintf("operation %s version %d: third-party binding is not supported", entry.ID, entry.Version))
			continue
		}
		bindings := byKey[k]
		if len(bindings) != 1 {
			problems[contribution.Owner] = append(problems[contribution.Owner], fmt.Sprintf("operation %s version %d: expected one route binding, found %d", entry.ID, entry.Version, len(bindings)))
			continue
		}
		binding := bindings[0]
		if !binding.owner.System || binding.owner.ID != contribution.Owner || binding.owner.Version != contribution.OwnerVersion ||
			binding.pattern == "" || byRoute[binding.pattern] != 1 {
			problems[contribution.Owner] = append(problems[contribution.Owner], fmt.Sprintf("operation %s version %d: route binding owner, version or route is incompatible", entry.ID, entry.Version))
			continue
		}
		verified = append(verified, OperationBinding{Owner: contribution.Owner, OwnerVersion: contribution.OwnerVersion, Operation: entry, Route: binding.pattern})
	}
	for k, bindings := range byKey {
		if seen[k] {
			continue
		}
		for _, binding := range bindings {
			problems[binding.owner.ID] = append(problems[binding.owner.ID], fmt.Sprintf("operation %s version %d: route binding has no valid description", k.id, k.version))
		}
	}
	return verified, problems
}

// operationHandler preserves the route mux and gives in-process consumers a
// fresh validated view. It does not add an HTTP endpoint or dispatch path.
type operationHandler struct {
	*routeMux
	operations    *operationRoutes
	contributions *contributions.Registry
}

// OperationBindings returns only verified system route bindings for the
// handler New returned. Descriptions alone do not confer access or authority.
func OperationBindings(handler http.Handler) ([]OperationBinding, map[string][]string) {
	h, ok := handler.(*operationHandler)
	if !ok {
		return nil, map[string][]string{"commander.operations": {"operation bindings unavailable for this handler"}}
	}
	return h.operations.verified(h.contributions.Snapshot())
}
