// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/controlplane"
	"github.com/spf13/cobra"
)

var projectCmd = &cobra.Command{
	GroupID:      "management",
	Use:          "project",
	Short:        "Manage projects",
	SilenceUsage: true,
	RunE:         func(cmd *cobra.Command, args []string) error { return cmd.Help() },
}

var projectListCmd = &cobra.Command{
	Use:          "list",
	Aliases:      []string{"ls"},
	Short:        "List projects",
	SilenceUsage: true,
	Args:         cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		runtime, err := resolveRuntime(cmd, false, true)
		if err != nil {
			return err
		}
		client := newRuntimeControlPlaneClient(runtime.Resolved)
		if err := client.RequireToken(); err != nil {
			return err
		}
		params, sortRequested, err := listProjectsParamsFromFlags(cmd)
		if err != nil {
			return err
		}
		workspaceID, err := projectListWorkspaceFromFlags(cmd)
		if err != nil {
			return err
		}
		var resp controlplane.ListProjectsResponse
		if workspaceID == "" {
			resp, err = client.ListProjects(cmd.Context(), params)
		} else {
			resp, err = client.ListWorkspaceProjects(cmd.Context(), workspaceID, params)
		}
		if err != nil {
			return mapControlPlaneError(err)
		}
		output, _ := cmd.Flags().GetString("output")
		switch output {
		case "table":
			projects := append([]controlplane.Project(nil), resp.Projects...)
			if !sortRequested {
				sort.SliceStable(projects, func(i, j int) bool {
					if projects[i].Name == projects[j].Name {
						return projects[i].Endpoint < projects[j].Endpoint
					}
					return projects[i].Name < projects[j].Name
				})
			}
			return writeProjectsTable(cmd.OutOrStdout(), projects)
		case "json", "yaml":
			return writeStructuredOutput(output, resp)
		default:
			return validateOutputMode(output, "table", "json", "yaml")
		}
	},
}

var projectUseCmd = &cobra.Command{
	Use:          "use <endpoint|id|name>",
	Short:        "Set the default context from a project",
	SilenceUsage: true,
	Args:         cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		runtime, err := resolveRuntime(cmd, false, true)
		if err != nil {
			return err
		}
		client := newRuntimeControlPlaneClient(runtime.Resolved)
		if err := client.RequireToken(); err != nil {
			return err
		}
		workspace, err := projectListWorkspaceFromFlags(cmd)
		if err != nil {
			return err
		}
		project, err := resolveProjectReference(cmd.Context(), client, args[0], workspace)
		if err != nil {
			return mapControlPlaneError(err)
		}
		regionValue, _ := cmd.Flags().GetString("region")
		region, err := controlplane.NormalizeRegion(regionValue)
		if err != nil {
			return err
		}
		if region != "" {
			if _, err := project.EngineAddressForRegion(region); err != nil {
				return err
			}
		}
		apiURL := runtime.Resolved.APIURL
		nameFlag, _ := cmd.Flags().GetString("name")
		ctx, err := persistProjectContext(runtime.ConfigPath, apiURL, project, nameFlag, region, true)
		if err != nil {
			return err
		}
		output, _ := cmd.Flags().GetString("output")
		return writeOptionalStructuredOutput(output, map[string]any{
			"project": project,
			"context": redactContext(ctx),
			"default": true,
		})
	},
}

var projectRenameCmd = &cobra.Command{
	Use:          "rename <name>",
	Short:        "Rename a project",
	SilenceUsage: true,
	Args:         cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := strings.TrimSpace(args[0])
		if name == "" {
			return errors.New("project name is required")
		}
		client, projectID, err := projectResourceClient(cmd)
		if err != nil {
			return err
		}
		project, err := client.UpdateProject(cmd.Context(), projectID, controlplane.UpdateProjectRequest{Name: name})
		if err != nil {
			return mapControlPlaneError(err)
		}
		return writeProjectResourceResult(cmd, project)
	},
}

func init() {
	projectCmd.Flags().SortFlags = false
	projectCmd.PersistentFlags().SortFlags = false
	projectCmd.AddCommand(projectListCmd)
	projectCmd.AddCommand(projectRenameCmd)
	projectCmd.AddCommand(projectUseCmd)
	projectListCmd.Flags().SortFlags = false
	projectListCmd.Flags().String("workspace", "", "workspace ID")
	projectListCmd.Flags().String("q", "", "search query")
	projectListCmd.Flags().Int("page", 0, "page number (>= 1)")
	projectListCmd.Flags().Int("page-size", 0, "page size (1-100)")
	projectListCmd.Flags().String("sort", "", "sort by (id, name, endpoint, status, plan, deployment)")
	projectListCmd.Flags().String("order", "", "sort order (asc, desc)")
	projectListCmd.Flags().StringP("output", "o", "table", "output mode (table, json, yaml)")
	projectUseCmd.Flags().SortFlags = false
	projectUseCmd.Flags().String("workspace", "", "restrict the project selection to this workspace ID")
	projectUseCmd.Flags().String("name", "", "context name (defaults to a derived name)")
	projectUseCmd.Flags().StringP("output", "o", "none", "output mode (none, json, yaml)")
	projectRenameCmd.Flags().SortFlags = false
	addProjectSelectionFlags(projectRenameCmd)
	projectRenameCmd.Flags().StringP("output", "o", "table", "output mode (table, json, yaml)")
	rootCmd.AddCommand(projectCmd)
}

func writeProjectsTable(out io.Writer, projects []controlplane.Project) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "NAME\tENDPOINT\tSTATUS\tPLAN\tDEPLOYMENT\tPROVIDER\tROUTING\tREGIONS\tWORKSPACE ID\tID")
	for _, project := range projects {
		_, _ = fmt.Fprintf(
			w,
			"%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			terminalSafeDefault(project.Name),
			terminalSafeDefault(project.Endpoint),
			terminalSafeDefault(project.Status),
			terminalSafeDefault(project.Plan),
			terminalSafeDefault(project.Deployment),
			terminalSafeDefault(project.Provider),
			terminalSafeDefault(projectRouting(project)),
			terminalSafeDefault(strings.Join(projectRegions(project), ", ")),
			terminalSafeDefault(project.WorkspaceID),
			terminalSafeDefault(project.ID),
		)
	}
	return w.Flush()
}

func projectRouting(project controlplane.Project) string {
	switch value := strings.ToLower(strings.TrimSpace(project.Routing)); value {
	case "global", "regional":
		return value
	default:
		return "-"
	}
}

func projectRegions(project controlplane.Project) []string {
	regions := make(map[string]struct{}, len(project.RegionalEndpoints)+1)
	if region := strings.ToLower(strings.TrimSpace(project.Region)); region != "" {
		regions[region] = struct{}{}
	}
	for _, endpoint := range project.RegionalEndpoints {
		if region := strings.ToLower(strings.TrimSpace(endpoint.Region)); region != "" {
			regions[region] = struct{}{}
		}
	}
	if len(regions) == 0 {
		return []string{"-"}
	}
	values := make([]string, 0, len(regions))
	for region := range regions {
		values = append(values, region)
	}
	sort.Strings(values)
	return values
}

func listProjectsParamsFromFlags(cmd *cobra.Command) (controlplane.ListProjectsParams, bool, error) {
	var params controlplane.ListProjectsParams
	if q, _ := cmd.Flags().GetString("q"); q != "" {
		params.Query = q
	}
	sortRequested := cmd.Flags().Changed("sort")
	if cmd.Flags().Changed("page") {
		page, _ := cmd.Flags().GetInt("page")
		if page < 1 {
			return params, sortRequested, errors.New("--page must be >= 1")
		}
		params.Page = &page
	}
	if cmd.Flags().Changed("page-size") {
		pageSize, _ := cmd.Flags().GetInt("page-size")
		if pageSize < 1 || pageSize > 100 {
			return params, sortRequested, errors.New("--page-size must be between 1 and 100")
		}
		params.PageSize = &pageSize
	}
	if cmd.Flags().Changed("sort") {
		value, _ := cmd.Flags().GetString("sort")
		if !isAllowed(value, "id", "name", "endpoint", "status", "plan", "deployment") {
			return params, sortRequested, fmt.Errorf("invalid --sort %q", value)
		}
		params.Sort = value
	}
	if cmd.Flags().Changed("order") {
		value, _ := cmd.Flags().GetString("order")
		if !isAllowed(value, "asc", "desc") {
			return params, sortRequested, fmt.Errorf("invalid --order %q", value)
		}
		params.Order = value
	}
	return params, sortRequested, nil
}

var (
	projectDatabaseID    = regexp.MustCompile(`^c[a-z0-9]{24}$`)
	projectEndpointLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
)

func resolveProjectReference(ctx context.Context, client *controlplane.Client, reference, workspace string) (controlplane.Project, error) {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return controlplane.Project{}, errors.New("project reference is required")
	}
	if projectEndpointLabel.MatchString(reference) {
		resolve := client.ResolveProjectByEndpoint
		if projectDatabaseID.MatchString(reference) {
			resolve = client.ResolveProjectByID
		}
		project, err := resolve(ctx, reference)
		if err == nil {
			if workspace != "" && project.WorkspaceID != workspace {
				return controlplane.Project{}, fmt.Errorf("project %q is outside the selected workspace", reference)
			}
			return project, nil
		}
		var status *controlplane.APIError
		if !errors.As(err, &status) || status.StatusCode != http.StatusNotFound {
			return controlplane.Project{}, err
		}
	}
	var matches []controlplane.Project
	for page := 1; ; page++ {
		params := controlplane.ListProjectsParams{Query: reference, Page: &page, PageSize: intPtr(100), Sort: "id", Order: "asc"}
		var result controlplane.ListProjectsResponse
		var err error
		if workspace == "" {
			result, err = client.ListProjects(ctx, params)
		} else {
			result, err = client.ListWorkspaceProjects(ctx, workspace, params)
		}
		if err != nil {
			return controlplane.Project{}, err
		}
		for _, project := range result.Projects {
			if workspace != "" && project.WorkspaceID != workspace {
				continue
			}
			if project.ID == reference || project.Endpoint == reference {
				return project, nil
			}
			if project.Name == reference {
				matches = append(matches, project)
			}
		}
		if page >= result.TotalPages || len(result.Projects) == 0 {
			break
		}
	}
	switch len(matches) {
	case 0:
		return controlplane.Project{}, fmt.Errorf("project %q was not found; run rstream project list to see available projects", reference)
	case 1:
		return matches[0], nil
	default:
		options := make([]string, 0, len(matches))
		for _, project := range matches {
			options = append(options, fmt.Sprintf("%s (workspace %s)", project.Endpoint, project.WorkspaceID))
		}
		sort.Strings(options)
		return controlplane.Project{}, fmt.Errorf("project name %q is ambiguous; use an endpoint: %s", reference, strings.Join(options, ", "))
	}
}

func projectListWorkspaceFromFlags(cmd *cobra.Command) (string, error) {
	if !cmd.Flags().Changed("workspace") {
		return "", nil
	}
	workspaceID, _ := cmd.Flags().GetString("workspace")
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return "", errors.New("--workspace must not be empty")
	}
	return workspaceID, nil
}

func isAllowed(value string, allowed ...string) bool {
	for _, v := range allowed {
		if value == v {
			return true
		}
	}
	return false
}

func mapControlPlaneError(err error) error {
	if errors.Is(err, controlplane.ErrAccessProtection) {
		return errors.New("control plane access was intercepted by deployment protection (configure the required control-plane headers for this context)")
	}
	if errors.Is(err, controlplane.ErrUnauthorized) {
		return errors.New("not authenticated (run rstream login or set RSTREAM_AUTHENTICATION_TOKEN)")
	}
	if errors.Is(err, controlplane.ErrForbidden) {
		return errors.New("not authorized (check token permissions and project access)")
	}
	return err
}

func findContextByProjectEndpoint(cfg *config.Config, apiURL, endpoint string) *config.Context {
	for i := range cfg.Contexts {
		ctx := &cfg.Contexts[i]
		if config.NormalizeAPIURL(ctx.APIURL) == config.NormalizeAPIURL(apiURL) && ctx.ProjectEndpoint == endpoint {
			return ctx
		}
	}
	return nil
}

func persistProjectContext(path, apiURL string, project controlplane.Project, name, region string, setDefault bool) (config.Context, error) {
	var persisted config.Context
	err := config.UpdateAtomic(path, func(cfg *config.Config) error {
		ctx, err := upsertProjectContext(cfg, apiURL, project, name, region, setDefault)
		if err != nil {
			return err
		}
		persisted = *ctx
		return nil
	})
	return persisted, err
}

func upsertProjectContext(cfg *config.Config, apiURL string, project controlplane.Project, name, region string, setDefault bool) (*config.Context, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}
	apiURL = config.NormalizeAPIURL(apiURL)
	if apiURL == "" {
		return nil, errors.New("project context requires a Control Plane API URL")
	}
	region, err := controlplane.NormalizeRegion(region)
	if err != nil {
		return nil, err
	}
	if region != "" {
		if _, err := project.EngineAddressForRegion(region); err != nil {
			return nil, err
		}
	}
	engine := project.EngineAddress()
	if engine == "" {
		return nil, fmt.Errorf("project %q does not expose an engine address", project.Name)
	}
	cfg.EnsureEnvironment(apiURL)
	ctx, err := selectProjectContextForUpsert(cfg, apiURL, project, name)
	if err != nil {
		return nil, err
	}
	ctx.APIURL = apiURL
	ctx.ProjectEndpoint = project.Endpoint
	ctx.Engine = engine
	ctx.Region = region
	ctx.TURNDomain = projectTURNDomain(project)
	ctx.TURNRealm = strings.TrimSpace(project.TurnRealm)
	ctx.TURNPort = project.TurnPort
	ctx.TURNSPort = project.TurnsPort
	if setDefault {
		cfg.Defaults.Context = &config.DefaultContext{Name: ctx.Name}
	}
	return ctx, nil
}

func projectTURNDomain(project controlplane.Project) string {
	if domain := strings.TrimSpace(project.TurnDomain); domain != "" {
		return domain
	}
	return strings.TrimSpace(project.Domain)
}

func selectProjectContextForUpsert(cfg *config.Config, apiURL string, project controlplane.Project, name string) (*config.Context, error) {
	name = strings.TrimSpace(name)
	if name != "" {
		existing, _, err := cfg.FindContextByName(name)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			if config.NormalizeAPIURL(existing.APIURL) != apiURL {
				if strings.TrimSpace(existing.APIURL) == "" {
					return nil, fmt.Errorf("context %q already exists (unlinked)", name)
				}
				return nil, fmt.Errorf("context %q already exists for API URL %q", name, existing.APIURL)
			}
			return existing, nil
		}
		cfg.Contexts = append(cfg.Contexts, config.Context{Name: name, APIURL: apiURL})
		return &cfg.Contexts[len(cfg.Contexts)-1], nil
	}
	if existing := findContextByProjectEndpoint(cfg, apiURL, project.Endpoint); existing != nil {
		return existing, nil
	}
	baseName := slugifyName(project.Name)
	if baseName == "" {
		baseName = slugifyName(endpointPrefix(project.Endpoint))
	}
	if baseName == "" {
		baseName = "project"
	}
	uniqueName := uniqueContextName(baseName, cfg)
	cfg.Contexts = append(cfg.Contexts, config.Context{Name: uniqueName, APIURL: apiURL})
	return &cfg.Contexts[len(cfg.Contexts)-1], nil
}

func uniqueContextName(base string, cfg *config.Config) string {
	if base == "" {
		base = "context"
	}
	if !contextNameExists(cfg, base) {
		return base
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", base, i)
		if !contextNameExists(cfg, candidate) {
			return candidate
		}
	}
}

func contextNameExists(cfg *config.Config, name string) bool {
	for i := range cfg.Contexts {
		ctx := cfg.Contexts[i]
		if ctx.Name == name {
			return true
		}
	}
	return false
}

func slugifyName(value string) string {
	lower := strings.ToLower(value)
	var b strings.Builder
	lastDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func endpointPrefix(endpoint string) string {
	if endpoint == "" {
		return ""
	}
	idx := strings.IndexAny(endpoint, ".:")
	if idx == -1 {
		return endpoint
	}
	return endpoint[:idx]
}
