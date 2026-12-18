package service

import (
	"agentcommander/internal/buildinfo"
	"agentcommander/internal/contributions"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

const operationPoint = plugins.OperationPoint

// registerOperationPoints declares the shared descriptor contract. Entries
// describe operations; they do not register handlers or grant authority.
func registerOperationPoints(registry *contributions.Registry) error {
	schema, err := pluginapi.SchemaSource("operation-entry")
	if err != nil {
		return err
	}
	schemaV2, err := pluginapi.SchemaSource("operation-entry-v2")
	if err != nil {
		return err
	}
	owner := contributions.Owner{ID: "commander.operations", Version: buildinfo.Current(), System: true}
	if err := registry.InstallSystemAdmission(owner, []string{plugins.OperationPoint, plugins.OperationPointV2}, plugins.OperationPointV2, plugins.OperationAdmission{}); err != nil {
		return err
	}
	_, err = registry.Declare(owner, []contributions.Point{{ID: operationPoint, Version: 1, Schema: schema}, {ID: plugins.OperationPointV2, Version: 2, Schema: schemaV2}})
	return err
}

func operationContributionProblems(snapshot pluginapi.ContributionSnapshot) map[string][]string {
	_, problems := plugins.Operations(snapshot)
	return problems
}
