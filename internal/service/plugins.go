package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"agentcommander/internal/contributions"
	"agentcommander/internal/events"
	"agentcommander/internal/plugins"
	pluginapi "agentcommander/plugin-api"
)

// pluginLogTail bounds how much of plugin.log the cockpit receives.
const pluginLogTail = 16 << 10

// pluginRoutes serve the owner's cockpit Plugins page. Installs, grants and
// revokes reuse internal/plugins, so the CLI and the cockpit share one store.
// The tool binding loads each change while the service runs; the routes
// compare the files with what it bound.
type pluginRoutes struct {
	stateDir string
	// mu serializes grant changes made through the API.
	mu      sync.Mutex
	binding *toolBinding
	// sync binds any change to the files before a response is built.
	sync func()
	// contributions holds what the bound plugins contribute.
	contributions *contributions.Registry
	contributedMu sync.Mutex
	contributed   map[string]bool
	// contributionProblems reports feature-specific problems the schema cannot express.
	contributionProblems func(pluginapi.ContributionSnapshot) map[string][]string
	// github runs gh for release installs; the zero value finds gh on PATH.
	github plugins.GitHub
	// events delivers the bus's topics to the plugins that subscribe.
	events *pluginEvents
	// bus wakes the notice stream after a release or update change.
	bus *events.Bus
	// device holds the pages remote peers read open for a while.
	device deviceHolds
}

// bindPluginRoutes binds the current plugins and every later load. bus is the
// service's event bus, which plugin subscriptions read.
func bindPluginRoutes(stateDir string, binding *toolBinding, sync func(), bus *events.Bus,
	registry *contributions.Registry,
	contributionProblems func(pluginapi.ContributionSnapshot) map[string][]string,
) *pluginRoutes {
	p := &pluginRoutes{
		stateDir: stateDir, binding: binding, sync: sync,
		contributions: registry, contributed: map[string]bool{},
		events: newPluginEvents(bus, binding.host), bus: bus,
		contributionProblems: contributionProblems,
	}
	if binding.host != nil {
		binding.host.SetExtensions(p.contributions.Snapshot)
	}
	current, _ := binding.state()
	p.bind(current)
	binding.onLoad = p.bind
	return p
}

// bind applies one loaded generation: its contributions and its plugins'
// event subscriptions.
func (p *pluginRoutes) bind(g *toolGeneration) {
	p.syncContributions(g)
	p.events.sync(g)
}

func grantKey(g plugins.ProjectGrant) string { return g.Project + "\x00" + g.Tool }

func grantValue(g plugins.ProjectGrant) string {
	settings := []byte(g.Settings)
	var compact bytes.Buffer
	if len(settings) != 0 && json.Compact(&compact, settings) == nil {
		settings = compact.Bytes()
	}
	raw, _ := json.Marshal(struct {
		V int
		S string
	}{g.Version, string(settings)})
	return string(raw)
}

func (p *pluginRoutes) register(mux *routeMux) {
	mux.handle("GET /v1/plugins", ownerOnly, p.reportErrors(p.list))
	mux.handle("POST /v1/plugins/grants", ownerOnly, p.reportErrors(p.grant))
	mux.handle("POST /v1/plugins/grants/revoke", ownerOnly, p.reportErrors(p.revoke))
	mux.handle("GET /v1/plugins/{id}/log", ownerOnly, p.reportErrors(p.log))
	mux.handle("POST /v1/plugins/{id}/enable", ownerOnly, p.reportErrors(p.setEnabled(true)))
	mux.handle("POST /v1/plugins/{id}/disable", ownerOnly, p.reportErrors(p.setEnabled(false)))
	mux.handle("GET /v1/plugins/contributions", ownerOnly, p.reportErrors(p.listContributions))
	mux.handle("GET /v1/plugins/contributions/events", ownerOnly, p.reportErrors(p.streamContributions))
	p.registerPages(mux)
	p.registerDevice(mux)
	p.registerReleases(mux)
	p.registerContributed(mux)
}

func (p *pluginRoutes) reportErrors(next func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := next(w, r); err != nil {
			respondError(w, err)
		}
	}
}

// PluginGrant is one project grant of a plugin tool.
type PluginGrant struct {
	Project  string          `json:"project"`
	Version  int             `json:"version"`
	Settings json.RawMessage `json:"settings,omitempty"`
	// Active is true when the running service has bound this grant as
	// written, so the next coordinator in the project can call the tool.
	Active bool `json:"active"`
}

// PluginTool is one contributed tool with its grants.
type PluginTool struct {
	ID          string        `json:"id"`
	Version     int           `json:"version"`
	MCPTool     string        `json:"mcp_tool"`
	Description string        `json:"description,omitempty"`
	Grants      []PluginGrant `json:"grants"`
}

// PluginView is one installed plugin as the cockpit shows it.
type PluginView struct {
	ID             string          `json:"id"`
	Version        string          `json:"version"`
	Name           string          `json:"name"`
	Description    string          `json:"description,omitempty"`
	InstalledAt    string          `json:"installed_at"`
	Digest         string          `json:"digest"`
	SettingsSchema json.RawMessage `json:"settings_schema,omitempty"`
	// Problem names why the service refuses the plugin, such as a digest mismatch.
	Problem string `json:"problem,omitempty"`
	// State is enabled, running, degraded or disabled; see plugins.State.
	State plugins.State `json:"state"`
	// Loaded is true when the running service has applied this record as
	// written: it binds this version, or it has withdrawn a disabled plugin.
	Loaded bool         `json:"loaded"`
	Tools  []PluginTool `json:"tools"`
	// Source is the GitHub release and pinned publisher key of a version
	// installed from a release; a local folder install has none.
	Source *plugins.ReleaseSource `json:"source,omitempty"`
	// Consented lists what the person consented to for this version.
	Consented []plugins.ConsentItem `json:"consented_capabilities"`
	// PreviousVersion is the version a rollback returns to, if one is kept.
	PreviousVersion string `json:"previous_version,omitempty"`
	// SharePages is the owner's choice on this device to let friends with a
	// Watch grant read the plugin's declarative pages. Off by default.
	SharePages bool `json:"share_pages"`
}

// PluginList is the body of GET /v1/plugins and of every grant change.
type PluginList struct {
	Plugins []PluginView `json:"plugins"`
	// RestartRequired is true only when installed plugins differ from what a
	// service without live plugin binding loaded. Grants never need a restart.
	RestartRequired bool `json:"restart_required"`
	// LoadError says why the files on disk are not bound, such as a file that
	// does not parse. The service keeps the tools it bound before.
	LoadError string `json:"load_error,omitempty"`
}

func (p *pluginRoutes) snapshot() (PluginList, error) {
	records, err := plugins.List(p.stateDir)
	if err != nil {
		return PluginList{}, &apiError{http.StatusServiceUnavailable, "read installed plugins: " + err.Error()}
	}
	grants, err := plugins.Grants(p.stateDir)
	if err != nil {
		return PluginList{}, &apiError{http.StatusServiceUnavailable, "read tool grants: " + err.Error()}
	}
	generation, loadErr := p.binding.state()
	loaded := map[string]string{}
	if generation.plugins != nil {
		for _, r := range generation.plugins.Records {
			loaded[r.ID] = r.Version + "\x00" + r.Digest
		}
	}
	bound := map[string]string{}
	for _, g := range generation.registry.Grants() {
		grant := plugins.ProjectGrant{Project: g.Project, Tool: g.Tool, Version: g.Version, Settings: g.Settings}
		bound[grantKey(grant)] = grantValue(grant)
	}
	byTool := map[string][]plugins.ProjectGrant{}
	for _, g := range grants {
		byTool[g.Tool] = append(byTool[g.Tool], g)
	}
	var contributionProblems map[string][]string
	if p.contributionProblems != nil {
		contributionProblems = p.contributionProblems(p.contributions.Snapshot())
	}
	pluginsDiffer := false
	list := PluginList{Plugins: make([]PluginView, 0, len(records))}
	if loadErr != nil {
		list.LoadError = loadErr.Error()
	}
	for _, r := range records {
		view := PluginView{
			ID: r.ID, Version: r.Version, Name: r.Name, Description: r.Description,
			InstalledAt: r.InstalledAt.UTC().Format("2006-01-02T15:04:05Z"), Digest: r.Digest,
			SettingsSchema: r.SettingsSchema, Loaded: (loaded[r.ID] == r.Version+"\x00"+r.Digest) != r.Disabled,
			Tools: make([]PluginTool, 0, len(r.Tools)), Source: r.Source, Consented: r.Consented(),
			SharePages: plugins.SharesPages(p.stateDir, r),
		}
		if r.Previous != nil {
			view.PreviousVersion = r.Previous.Version
		}
		if err := r.Verify(p.stateDir); err != nil {
			view.Problem = "plugin " + r.ID + " " + r.Version + " refused: " + err.Error()
		}
		if view.Problem == "" {
			var refused []string
			for _, problem := range p.contributions.Problems(r.ID) {
				if problem.Needs != "" {
					refused = append(refused, problem.Point+" entry "+strconv.Itoa(problem.Entry)+" is disabled: "+neededPlugin(records, problem))
				} else if !problem.Waiting {
					refused = append(refused, problem.String())
				}
			}
			refused = append(refused, contributionProblems[r.ID]...)
			if len(refused) > 0 {
				view.Problem = "plugin " + r.ID + " " + r.Version + " contributions refused: " + strings.Join(refused, "; ")
			}
		}
		view.State = plugins.StateOf(r, view.Problem, p.binding.host.Live(r))
		pluginsDiffer = pluginsDiffer || !view.Loaded
		for _, t := range r.Tools {
			tool := PluginTool{ID: t.ID, Version: t.Version, MCPTool: t.MCPTool, Description: t.Description, Grants: []PluginGrant{}}
			for _, g := range byTool[t.ID] {
				active := view.Loaded && !r.Disabled && t.Version == g.Version && bound[grantKey(g)] == grantValue(g)
				tool.Grants = append(tool.Grants, PluginGrant{Project: g.Project, Version: g.Version, Settings: g.Settings, Active: active})
			}
			view.Tools = append(view.Tools, tool)
		}
		list.Plugins = append(list.Plugins, view)
	}
	for id := range loaded {
		if !installed(records, id) {
			pluginsDiffer = true
		}
	}
	// Grants always bind live. Plugins bind live with a plugin host; without
	// one, the plugins the service started with stay until it restarts.
	list.RestartRequired = p.binding.host == nil && pluginsDiffer
	return list, nil
}

// neededPlugin says why a plugin that a contributor requires does not hold
// the point: it is not installed, disabled, refused or at another version.
func neededPlugin(records []plugins.Record, problem contributions.Problem) string {
	if !problem.Waiting {
		return problem.Reason
	}
	for _, r := range records {
		if r.ID != problem.Needs {
			continue
		}
		if r.Disabled {
			return "it needs plugin " + r.ID + ", which is disabled"
		}
		return "it needs plugin " + r.ID + ", which is refused or does not declare the point"
	}
	return "it needs plugin " + problem.Needs + ", which is not installed"
}

func installed(records []plugins.Record, id string) bool {
	for _, r := range records {
		if r.ID == id {
			return true
		}
	}
	return false
}

func (p *pluginRoutes) respond(w http.ResponseWriter) error {
	list, err := p.snapshot()
	if err != nil {
		return err
	}
	writeJSON(w, list)
	return nil
}

func (p *pluginRoutes) list(w http.ResponseWriter, _ *http.Request) error {
	p.sync()
	return p.respond(w)
}

func decodePluginBody(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return bad("invalid request body: " + err.Error())
	}
	return nil
}

func pluginError(err error) error {
	if strings.HasPrefix(err.Error(), "no installed plugin provides ") {
		return missing("plugin tool")
	}
	return bad(err.Error())
}

func (p *pluginRoutes) grant(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Tool     string          `json:"tool"`
		Version  int             `json:"version"`
		Project  string          `json:"project"`
		Settings json.RawMessage `json:"settings"`
	}
	if err := decodePluginBody(r, &body); err != nil {
		return err
	}
	if body.Tool == "" || body.Version < 1 || body.Project == "" {
		return bad(`a grant needs {"tool": string, "version": int, "project": absolute path, "settings"?: object}`)
	}
	if string(body.Settings) == "null" {
		body.Settings = nil
	}
	p.mu.Lock()
	err := plugins.Grant(p.stateDir, body.Tool, body.Version, body.Project, body.Settings)
	p.mu.Unlock()
	if err != nil {
		return pluginError(err)
	}
	p.sync()
	return p.respond(w)
}

func (p *pluginRoutes) revoke(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Tool    string `json:"tool"`
		Project string `json:"project"`
	}
	if err := decodePluginBody(r, &body); err != nil {
		return err
	}
	if body.Tool == "" || body.Project == "" {
		return bad(`a revoke needs {"tool": string, "project": absolute path}`)
	}
	// Revoke only tools an installed plugin provides; compiled tool grants
	// are not this page's to change.
	records, err := plugins.List(p.stateDir)
	if err != nil {
		return &apiError{http.StatusServiceUnavailable, "read installed plugins: " + err.Error()}
	}
	if !providesTool(records, body.Tool) {
		return missing("plugin tool")
	}
	p.mu.Lock()
	err = plugins.Revoke(p.stateDir, body.Tool, body.Project)
	p.mu.Unlock()
	if err != nil {
		return pluginError(err)
	}
	p.sync()
	return p.respond(w)
}

// setEnabled enables or disables one installed plugin, binds the change and
// answers with the plugin list. Disabling keeps the plugin's files, data and
// grants; a coordinator already running keeps the tools it started with.
func (p *pluginRoutes) setEnabled(enabled bool) func(http.ResponseWriter, *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		p.mu.Lock()
		_, err := plugins.SetEnabled(p.stateDir, r.PathValue("id"), enabled)
		p.mu.Unlock()
		if errors.Is(err, plugins.ErrNotInstalled) {
			return missing("plugin")
		}
		if err != nil {
			return &apiError{http.StatusServiceUnavailable, "update installed plugins: " + err.Error()}
		}
		p.sync()
		return p.respond(w)
	}
}

func providesTool(records []plugins.Record, tool string) bool {
	for _, r := range records {
		for _, t := range r.Tools {
			if t.ID == tool {
				return true
			}
		}
	}
	return false
}

// PluginLog is the tail of one plugin's stderr log.
type PluginLog struct {
	Path      string `json:"path"`
	Text      string `json:"text"`
	Size      int64  `json:"size"`
	Truncated bool   `json:"truncated"`
}

func (p *pluginRoutes) log(w http.ResponseWriter, r *http.Request) error {
	records, err := plugins.List(p.stateDir)
	if err != nil {
		return &apiError{http.StatusServiceUnavailable, "read installed plugins: " + err.Error()}
	}
	id := r.PathValue("id")
	for _, record := range records {
		if record.ID != id {
			continue
		}
		out := PluginLog{Path: record.LogPath(p.stateDir)}
		file, err := os.Open(out.Path)
		if errors.Is(err, os.ErrNotExist) {
			writeJSON(w, out)
			return nil
		}
		if err != nil {
			return err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil {
			return err
		}
		out.Size = info.Size()
		start := max(out.Size-pluginLogTail, 0)
		raw, err := io.ReadAll(io.NewSectionReader(file, start, out.Size-start))
		if err != nil {
			return err
		}
		if start > 0 {
			out.Truncated = true
			// Start at a line boundary so the tail does not begin mid-line.
			if i := bytes.IndexByte(raw, '\n'); i >= 0 && i < len(raw)-1 {
				raw = raw[i+1:]
			}
		}
		out.Text = strings.ToValidUTF8(string(raw), "�")
		writeJSON(w, out)
		return nil
	}
	return missing("plugin")
}
