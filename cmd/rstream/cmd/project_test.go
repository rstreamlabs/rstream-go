// See LICENSE file in the project root for license information.

package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/spf13/cobra"
)

func TestListProjectsParamsFromFlags(t *testing.T) {
	command := projectListFlagsCommand()
	for _, set := range [][2]string{
		{"q", "prod"},
		{"page", "2"},
		{"page-size", "50"},
		{"sort", "name"},
		{"order", "desc"},
	} {
		mustSetFlag(t, command, set[0], set[1])
	}
	params, sortRequested, err := listProjectsParamsFromFlags(command)
	if err != nil {
		t.Fatalf("listProjectsParamsFromFlags() error = %v", err)
	}
	if !sortRequested || params.Query != "prod" || params.Sort != "name" || params.Order != "desc" {
		t.Fatalf("unexpected params: %#v sort=%v", params, sortRequested)
	}
	if params.Page == nil || *params.Page != 2 || params.PageSize == nil || *params.PageSize != 50 {
		t.Fatalf("pagination flags not parsed: %#v", params)
	}
}

func TestListProjectsParamsFromFlagsValidation(t *testing.T) {
	cases := []struct {
		name  string
		flag  string
		value string
	}{
		{name: "page", flag: "page", value: "0"},
		{name: "page size", flag: "page-size", value: "101"},
		{name: "sort", flag: "sort", value: "region"},
		{name: "order", flag: "order", value: "sideways"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			command := projectListFlagsCommand()
			mustSetFlag(t, command, tt.flag, tt.value)
			if _, _, err := listProjectsParamsFromFlags(command); err == nil {
				t.Fatalf("expected validation error")
			}
		})
	}
}

func TestProjectListWorkspaceFromFlags(t *testing.T) {
	command := projectListFlagsCommand()
	workspaceID, err := projectListWorkspaceFromFlags(command)
	if err != nil {
		t.Fatalf("projectListWorkspaceFromFlags() error = %v", err)
	}
	if workspaceID != "" {
		t.Fatalf("unexpected workspace ID without flag: %q", workspaceID)
	}
	mustSetFlag(t, command, "workspace", " workspace-1 ")
	workspaceID, err = projectListWorkspaceFromFlags(command)
	if err != nil {
		t.Fatalf("projectListWorkspaceFromFlags() error = %v", err)
	}
	if workspaceID != "workspace-1" {
		t.Fatalf("workspace ID not trimmed: %q", workspaceID)
	}
	command = projectListFlagsCommand()
	mustSetFlag(t, command, "workspace", " ")
	if _, err := projectListWorkspaceFromFlags(command); err == nil {
		t.Fatalf("expected empty workspace validation error")
	}
}

func TestProjectContextHelpers(t *testing.T) {
	cfg := &config.Config{Contexts: []config.Context{
		{Name: "my-project", APIURL: "https://api.example.com", ProjectEndpoint: "demo.rstream.io"},
		{Name: "my-project-2"},
	}}
	if got := findContextByProjectEndpoint(cfg, "https://api.example.com", "demo.rstream.io"); got == nil || got.Name != "my-project" {
		t.Fatalf("project context lookup failed: %#v", got)
	}
	if got := uniqueContextName("my-project", cfg); got != "my-project-3" {
		t.Fatalf("uniqueContextName() = %q", got)
	}
	if got := slugifyName(" My Project: EU/West! "); got != "my-project-eu-west" {
		t.Fatalf("slugifyName() = %q", got)
	}
	if got := endpointPrefix("demo.rstream.io:443"); got != "demo" {
		t.Fatalf("endpointPrefix() = %q", got)
	}
	if !isAllowed("name", "id", "name") || isAllowed("region", "id", "name") {
		t.Fatalf("isAllowed returned unexpected result")
	}
}

func TestUpsertProjectContextReusesAndRefreshesContext(t *testing.T) {
	apiURL := "https://api.example.com"
	cfg := &config.Config{Contexts: []config.Context{{Name: "existing", APIURL: apiURL + "/", ProjectEndpoint: "project", Engine: "old.example:443"}}}
	project := controlplane.Project{
		Name:       "Project",
		Endpoint:   "project",
		Domain:     "new.example",
		EnginePort: 8443,
		Routing:    "global",
		TurnDomain: "relay.example",
		TurnPort:   3478,
		TurnRealm:  "realm.example",
		TurnsPort:  5349,
		RegionalEndpoints: []controlplane.ProjectRegionalEndpoint{{
			Region:     "us-east-1",
			Domain:     "us.example",
			EnginePort: 8443,
		}},
	}
	contextValue, err := upsertProjectContext(cfg, apiURL, project, "", "us-east-1", true)
	if err != nil {
		t.Fatalf("upsertProjectContext() error = %v", err)
	}
	if len(cfg.Contexts) != 1 || contextValue.Name != "existing" || contextValue.Engine != "project.new.example:8443" {
		t.Fatalf("upserted context = %#v config=%#v", contextValue, cfg)
	}
	if contextValue.Region != "us-east-1" {
		t.Fatalf("context region = %q, want us-east-1", contextValue.Region)
	}
	if contextValue.TURNDomain != "relay.example" || contextValue.TURNRealm != "realm.example" {
		t.Fatalf("TURN target = %q realm %q", contextValue.TURNDomain, contextValue.TURNRealm)
	}
	if cfg.Defaults.Context == nil || cfg.Defaults.Context.Name != "existing" {
		t.Fatalf("default context = %#v, want existing", cfg.Defaults.Context)
	}
}

func TestUpsertProjectContextClearsRegionForAutomaticSelection(t *testing.T) {
	apiURL := "https://api.example.com"
	cfg := &config.Config{Contexts: []config.Context{{Name: "existing", APIURL: apiURL, ProjectEndpoint: "project", Region: "us-east-1"}}}
	project := controlplane.Project{Name: "Project", Endpoint: "project", Domain: "global.example", EnginePort: 443}
	contextValue, err := upsertProjectContext(cfg, apiURL, project, "", "auto", true)
	if err != nil {
		t.Fatalf("upsertProjectContext() error = %v", err)
	}
	if contextValue.Region != "" {
		t.Fatalf("context region = %q, want automatic selection", contextValue.Region)
	}
}

func TestUpsertProjectContextRejectsUnavailableRegion(t *testing.T) {
	project := controlplane.Project{
		Name:       "Project",
		Endpoint:   "project",
		Domain:     "global.example",
		EnginePort: 443,
		Routing:    "global",
		RegionalEndpoints: []controlplane.ProjectRegionalEndpoint{{
			Region:     "eu-west-3",
			Domain:     "eu.example",
			EnginePort: 8443,
		}},
	}
	_, err := upsertProjectContext(&config.Config{}, "https://api.example", project, "project-us", "us-east-1", true)
	if err == nil || !strings.Contains(err.Error(), "available: eu-west-3") {
		t.Fatalf("upsertProjectContext() error = %v, want unavailable region", err)
	}
}

func TestUpsertProjectContextValidatesInputs(t *testing.T) {
	project := controlplane.Project{Name: "Project", Endpoint: "project"}
	if _, err := upsertProjectContext(nil, "https://api.example", project, "", "", true); err == nil {
		t.Fatal("upsertProjectContext() accepted nil config")
	}
	if _, err := upsertProjectContext(&config.Config{}, "", project, "", "", true); err == nil {
		t.Fatal("upsertProjectContext() accepted empty API URL")
	}
	if _, err := upsertProjectContext(&config.Config{}, "https://api.example", project, "", "", true); err == nil {
		t.Fatal("upsertProjectContext() accepted project without engine address")
	}
}

func TestWriteProjectsTableIncludesWorkspaceID(t *testing.T) {
	var out bytes.Buffer
	err := writeProjectsTable(&out, []controlplane.Project{{
		ID:          "project-1",
		WorkspaceID: "workspace-1",
		Name:        "Prod",
		Endpoint:    "prod",
		Status:      "active",
		Plan:        "pro",
		Deployment:  "cloud",
		Provider:    "aws",
		Routing:     "global",
		Region:      "eu-west-3",
		RegionalEndpoints: []controlplane.ProjectRegionalEndpoint{{
			Region: "us-east-1",
		}},
	}})
	if err != nil {
		t.Fatalf("writeProjectsTable() error = %v", err)
	}
	got := out.String()
	for _, want := range []string{"ROUTING", "REGIONS", "global", "eu-west-3, us-east-1", "WORKSPACE ID", "workspace-1", "project-1"} {
		if !strings.Contains(got, want) {
			t.Fatalf("project table missing %q:\n%s", want, got)
		}
	}
}

func TestUpsertProjectContextRejectsRegionForRegionalProject(t *testing.T) {
	project := controlplane.Project{
		Name:       "Project",
		Endpoint:   "project",
		Domain:     "regional.example",
		EnginePort: 443,
		Routing:    "regional",
		RegionalEndpoints: []controlplane.ProjectRegionalEndpoint{{
			Region:     "eu-west-3",
			Domain:     "regional.example",
			EnginePort: 443,
		}},
	}
	_, err := upsertProjectContext(&config.Config{}, "https://api.example", project, "", "eu-west-3", true)
	if err == nil || !strings.Contains(err.Error(), "only available for global projects") {
		t.Fatalf("upsertProjectContext() error = %v, want regional project rejection", err)
	}
}

func TestProjectUseHelpDescribesDefaultContext(t *testing.T) {
	if projectUseCmd.Short != "Set the default context from a project" {
		t.Fatalf("project use help = %q", projectUseCmd.Short)
	}
}

func TestProjectRenameHelpAndValidation(t *testing.T) {
	if projectRenameCmd.Short != "Rename a project" {
		t.Fatalf("project rename help = %q", projectRenameCmd.Short)
	}
	if err := projectRenameCmd.RunE(projectRenameCmd, []string{" "}); err == nil || err.Error() != "project name is required" {
		t.Fatalf("project rename empty name error = %v", err)
	}
}

func TestMapControlPlaneError(t *testing.T) {
	err := mapControlPlaneError(controlplane.ErrAccessProtection)
	if err == nil || !strings.Contains(err.Error(), "deployment protection") || !strings.Contains(err.Error(), "control-plane headers") {
		t.Fatalf("access protection error not mapped: %v", err)
	}
	err = mapControlPlaneError(controlplane.ErrUnauthorized)
	if err == nil || !strings.Contains(err.Error(), "not authenticated") {
		t.Fatalf("unauthorized error not mapped: %v", err)
	}
	err = mapControlPlaneError(controlplane.ErrForbidden)
	if err == nil || !strings.Contains(err.Error(), "not authorized") {
		t.Fatalf("forbidden error not mapped: %v", err)
	}
	other := errors.New("boom")
	if got := mapControlPlaneError(other); got != other {
		t.Fatalf("non-Control plane API error should be returned as-is")
	}
}

func projectListFlagsCommand() *cobra.Command {
	command := &cobra.Command{Use: "test"}
	command.Flags().String("workspace", "", "")
	command.Flags().String("q", "", "")
	command.Flags().Int("page", 0, "")
	command.Flags().Int("page-size", 0, "")
	command.Flags().String("sort", "", "")
	command.Flags().String("order", "", "")
	return command
}

func TestResolveProjectReference(t *testing.T) {
	const projectID = "c123456789012345678901234"
	const projects = "/api/projects/tunnels"
	p1 := controlplane.Project{ID: projectID, WorkspaceID: "one", Name: "Prod Service", Endpoint: "fa004e00", Routing: "regional"}
	p2 := controlplane.Project{ID: "different", WorkspaceID: "two", Name: p1.Name, Endpoint: "fa004e01", Routing: "regional"}
	for _, test := range []struct {
		name, ref, workspace, failure string
		directStatus                  int
		paths                         []string
		pages                         [][]controlplane.Project
	}{
		{name: "endpoint", ref: p1.Endpoint, paths: []string{projects + "/resolve/" + p1.Endpoint}},
		{name: "id", ref: projectID, paths: []string{projects + "/" + projectID}},
		{name: "outside workspace", ref: p1.Endpoint, workspace: "two", paths: []string{projects + "/resolve/" + p1.Endpoint}, failure: "outside"},
		{name: "name", ref: p1.Name, paths: []string{projects}, pages: [][]controlplane.Project{{p1}}},
		{name: "workspace", ref: p1.Name, workspace: "one", paths: []string{"/api/workspaces/one/projects/tunnels"}, pages: [][]controlplane.Project{{p1}}},
		{name: "homonym on later page", ref: p1.Name, paths: []string{projects, projects}, pages: [][]controlplane.Project{{p1}, {p2}}, failure: p2.Endpoint},
		{name: "partial name", ref: "Prod", paths: []string{projects}, pages: [][]controlplane.Project{{p1}}, failure: "was not found"},
		{name: "fallback after missing endpoint", ref: "prod", directStatus: 404, paths: []string{projects + "/resolve/prod", projects}, pages: [][]controlplane.Project{{{ID: projectID, Name: "prod", Routing: "global"}}}},
		{name: "permission", ref: p1.Endpoint, directStatus: 403, paths: []string{projects + "/resolve/" + p1.Endpoint}, failure: "not authorized"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var paths []string
			page := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				paths = append(paths, r.URL.Path)
				if r.URL.Query().Has("page") {
					if page >= len(test.pages) || r.URL.Query().Get("q") != test.ref || r.URL.Query().Get("page") != strconv.Itoa(page+1) {
						t.Errorf("unexpected list request %s", r.URL)
						w.WriteHeader(400)
						return
					}
					_ = json.NewEncoder(w).Encode(controlplane.ListProjectsResponse{Projects: test.pages[page], TotalPages: len(test.pages)})
					page++
					return
				}
				if test.directStatus != 0 {
					w.WriteHeader(test.directStatus)
					return
				}
				_ = json.NewEncoder(w).Encode(p1)
			}))
			defer server.Close()
			got, err := resolveProjectReference(t.Context(), controlplane.NewClient(server.URL, "token"), test.ref, test.workspace)
			if test.failure == "" && (err != nil || got.ID != projectID) {
				t.Fatalf("project=%v err=%v", got, err)
			}
			if test.failure != "" && (err == nil || !strings.Contains(err.Error(), test.failure)) {
				t.Fatalf("err=%v, want %q", err, test.failure)
			}
			if !slices.Equal(paths, test.paths) {
				t.Errorf("paths=%v, want %v", paths, test.paths)
			}
		})
	}
}

func TestResourceProjectSelectionFlags(t *testing.T) {
	t.Setenv("RSTREAM_CONFIG", filepath.Join(t.TempDir(), "config.yaml"))
	t.Setenv("RSTREAM_AUTHENTICATION_TOKEN", "fixture-token")
	t.Setenv("RSTREAM_CONTEXT", "")
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/projects/tunnels/resolve/demo" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(controlplane.Project{ID: "project-id", Endpoint: "demo", Routing: "regional"})
	}))
	defer server.Close()
	t.Setenv("RSTREAM_API_URL", server.URL)
	for _, test := range []struct {
		flag, ref, want string
		calls           int
	}{
		{"project-id", "project-id", "project-id", 0},
		{"project", "demo", "project-id", 1},
		{"project-id", " ", "", 0},
	} {
		cmd := &cobra.Command{Use: "resource"}
		cmd.SetContext(t.Context())
		addProjectSelectionFlags(cmd)
		mustSetFlag(t, cmd, test.flag, test.ref)
		before := calls
		_, id, err := projectResourceClient(cmd)
		if id != test.want || (err != nil) != (test.want == "") || calls-before != test.calls {
			t.Errorf("%s %q: id=%q err=%v requests=%d", test.flag, test.ref, id, err, calls-before)
		}
	}
	cmd := &cobra.Command{Use: "resource"}
	addProjectSelectionFlags(cmd)
	mustSetFlag(t, cmd, "project", "demo")
	mustSetFlag(t, cmd, "project-id", "id")
	if err := cmd.ValidateFlagGroups(); err == nil {
		t.Fatal("accepted both selectors")
	}
}
