package mods

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"mcpkg/internal/minecraft"
	"mcpkg/internal/modrinth"
	"mcpkg/internal/profiles"
)

// A requirement names a project. Exact is a Modrinth release ID, not a
// Minecraft version or a developer-assigned release number.
type requirement struct {
	Exact string
	From  string
}

type lookupKey struct{ project, exact string }
type solver struct {
	selection  UpgradeSelection
	observe    MetadataObserver
	prefetched map[lookupKey]error
	ctx        context.Context
	client     *modrinth.Client
	profile    *profiles.Profile
	roots      map[string]requirement
	preferred  map[string]bool
	explicit   map[string]bool
	projects   map[string]modrinth.Project
	versions   map[string]modrinth.Version
	choices    map[string][]modrinth.Version
	attempts   int
	limit      int
	banned     map[string]map[string]bool
}

// Resolve evaluates the complete managed configuration, including mods that
// are not directly requested. It never mutates the profile or its JARs.
func Resolve(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request) ([]Planned, error) {
	return ResolveExcluding(ctx, client, p, requests, nil)
}

// ResolveExcluding allows evidenced incompatibilities from staged Fabric
// metadata or a launch log to eliminate specific releases and try alternatives.
func ResolveExcluding(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request, banned map[string]map[string]bool) ([]Planned, error) {
	return resolve(ctx, client, p, requests, banned, false, nil, UpgradeSelection{})
}

func ResolveUpgrade(ctx context.Context, client *modrinth.Client, p *profiles.Profile, banned map[string]map[string]bool) ([]Planned, error) {
	return ResolveUpgradeObserved(ctx, client, p, banned, nil)
}

// MetadataObserver reports provisional candidates. Dependency resolution may revise them.
type MetadataObserver func(slug string, candidate *modrinth.Version)

func ResolveUpgradeObserved(ctx context.Context, client *modrinth.Client, p *profiles.Profile, banned map[string]map[string]bool, observe MetadataObserver) ([]Planned, error) {
	return ResolveSelectedUpgrade(ctx, client, p, banned, observe, UpgradeSelection{})
}

// UpgradeSelection contains temporary decisions for one upgrade invocation.
type UpgradeSelection struct {
	StableOnly map[string]bool
	Held       map[string]bool
}

func ResolveSelectedUpgrade(ctx context.Context, client *modrinth.Client, p *profiles.Profile, banned map[string]map[string]bool, observe MetadataObserver, selection UpgradeSelection) ([]Planned, error) {
	return resolve(ctx, client, p, nil, banned, true, observe, selection)
}

func IsReleaseConflict(err error) bool {
	var issue *releaseConflict
	return errors.As(err, &issue)
}

func resolve(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request, banned map[string]map[string]bool, upgrade bool, observe MetadataObserver, selection UpgradeSelection) ([]Planned, error) {
	if _, err := minecraft.RequireFabric(p); err != nil {
		return nil, err
	}
	r := &solver{
		selection: selection, ctx: ctx, client: client, profile: p, limit: 5000, banned: banned,
		roots: map[string]requirement{}, preferred: map[string]bool{},
		explicit: map[string]bool{}, projects: map[string]modrinth.Project{},
		versions: map[string]modrinth.Version{}, choices: map[string][]modrinth.Version{},
	}
	if upgrade {
		for _, entry := range p.Registrations {
			exact := entry.VersionID
			if selection.Held[entry.ProjectID] {
				i := p.Index(entry.ProjectID)
				if i < 0 {
					continue
				}
				exact = p.Mods[i].VersionID
			}
			r.roots[entry.ProjectID] = requirement{Exact: exact, From: "the pin on " + entry.Slug}
			r.explicit[entry.ProjectID] = true
		}
		r.observe = observe
		r.prefetched = map[lookupKey]error{}
	} else {
		r.addInstalledRoots()
	}
	for _, request := range requests {
		if err := r.addRoot(request); err != nil {
			return nil, err
		}
	}
	result, err := r.search(map[string]Planned{})
	if err != nil {
		return nil, err
	}
	plan, err := r.order(result)
	if err != nil {
		return nil, err
	}
	if err := validatePlan(p, plan, upgrade); err != nil {
		return nil, err
	}
	return plan, nil
}

// Each worker owns its caches until the deterministic solver takes over.
func (r *solver) prefetch(ids []string, required map[string]requirement) error {
	var jobs []lookupKey
	for _, id := range ids {
		key := lookupKey{id, required[id].Exact}
		if _, ok := r.prefetched[key]; !ok {
			jobs = append(jobs, key)
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	caches := make([]solver, len(jobs))
	failures := make([]error, len(jobs))
	err := parallel(r.ctx, len(jobs), func(ctx context.Context, i int) error {
		key := jobs[i]
		w := *r
		w.ctx = ctx
		w.choices = map[string][]modrinth.Version{}
		w.versions = map[string]modrinth.Version{}
		w.projects = map[string]modrinth.Project{}
		if v, ok := r.versions[key.exact]; ok {
			w.versions[key.exact] = v
		}
		if project, ok := r.projects[key.project]; ok {
			w.projects[key.project] = project
		}
		w.prefetched = nil
		failures[i] = w.fetchCandidates(key, required[key.project])
		var response *modrinth.ResponseError
		if errors.As(failures[i], &response) && response.StatusCode == http.StatusTooManyRequests {
			return failures[i]
		}
		caches[i] = w
		return ctx.Err()
	})
	if err != nil {
		return err
	}
	for i, w := range caches {
		maps.Copy(r.projects, w.projects)
		maps.Copy(r.choices, w.choices)
		maps.Copy(r.versions, w.versions)
		r.prefetched[jobs[i]] = failures[i]
	}
	return nil
}

func (r *solver) fetchCandidates(key lookupKey, req requirement) error {
	name := ""
	if i := r.profile.RegistrationIndex(key.project); i >= 0 {
		name = r.profile.Registrations[i].Slug
	}
	if name == "" {
		if i := r.profile.Index(key.project); i >= 0 {
			name = r.profile.Mods[i].Slug
		}
	}
	if name != "" && r.observe != nil {
		r.observe(name, nil)
	}
	candidates, err := r.candidates(key.project, req)
	if err != nil || len(candidates) == 0 {
		return err
	}
	project, err := r.project(key.project)
	if err != nil || r.observe == nil {
		return err
	}
	for _, candidate := range candidates {
		if r.banned[key.project][candidate.ID] || !r.selectedChannel(key.project, candidate) || !candidate.Compatible(r.profile.MinecraftVersion, r.profile.Loader) {
			continue
		}
		r.observe(project.Slug, &candidate)
		break
	}
	return nil
}

func (r *solver) addInstalledRoots() {
	for _, installed := range r.profile.Mods {
		constraint := requirement{From: "installed " + installed.Slug}
		if exact := installedConstraint(r.profile, installed); exact != "" {
			constraint.Exact = exact
			constraint.From = "pin on " + installed.Slug
		}
		r.roots[installed.ProjectID] = constraint
		r.preferred[installed.ProjectID] = true
	}
}

func installedConstraint(p *profiles.Profile, installed profiles.InstalledMod) string {
	if p.Registrations == nil && installed.Pinned {
		return installed.VersionID
	}
	if p.Constraint(installed.ProjectID) != "" {
		// Launch diagnostics operate on the installed snapshot. A pending pin takes
		// effect only during a deliberate upgrade.
		return installed.VersionID
	}
	return ""
}

func (r *solver) addRoot(req Request) error {
	if strings.TrimSpace(req.Project) == "" {
		return errors.New("mod ID or slug is required")
	}
	project, err := r.project(req.Project)
	if err != nil {
		return err
	}
	if project.ProjectType != "mod" {
		return fmt.Errorf("%s is not a mod", req.Project)
	}
	wanted := requirement{From: "explicit selection of " + project.Slug}
	if req.Version != "" {
		version, err := r.namedVersion(project.ID, req.Version)
		if err != nil {
			return err
		}
		wanted.Exact = version.ID
	}
	prior := r.roots[project.ID]
	if prior.Exact != "" && wanted.Exact != "" && prior.Exact != wanted.Exact {
		return fmt.Errorf("%s is pinned to %s; requested %s (unpin first)", project.Slug, prior.Exact, wanted.Exact)
	}
	if prior.Exact != "" {
		wanted = prior
	}
	r.roots[project.ID] = wanted
	r.explicit[project.ID] = true
	r.preferred[project.ID] = false // explicit upgrade/add chooses newest eligible release
	return nil
}

func (r *solver) project(id string) (modrinth.Project, error) {
	if cached, ok := r.projects[id]; ok {
		return cached, nil
	}
	project, err := r.client.Project(r.ctx, id)
	if err != nil {
		return project, fmt.Errorf("Modrinth project %s: %w", id, err)
	}
	if project.ID == "" {
		return project, fmt.Errorf("Modrinth project %s has no ID", id)
	}
	r.projects[id], r.projects[project.ID] = project, project
	return project, nil
}

func (r *solver) version(id string) (modrinth.Version, error) {
	if cached, ok := r.versions[id]; ok {
		return cached, nil
	}
	v, err := r.client.Version(r.ctx, id)
	if err != nil {
		return v, err
	}
	if v.ID == "" || v.ProjectID == "" {
		return v, fmt.Errorf("Modrinth release %s has incomplete identity", id)
	}
	r.versions[id] = v
	return v, nil
}

func (r *solver) namedVersion(projectID, requested string) (modrinth.Version, error) {
	if v, err := r.version(requested); err == nil {
		if v.ProjectID != projectID {
			return v, fmt.Errorf("version %s belongs to project %s, not %s", requested, v.ProjectID, projectID)
		}
		return v, nil
	}
	// Intentional release selections may use alpha/beta labels: the automatic
	// release preference must not interfere with explicit requests.
	versions, err := r.client.Versions(r.ctx, projectID, r.profile.MinecraftVersion, r.profile.Loader)
	if err != nil {
		return modrinth.Version{}, err
	}
	match, err := matchVersion(r.profile, projectID, requested, versions)
	if err == nil {
		r.versions[match.ID] = match
	}
	return match, err
}

func matchVersion(p *profiles.Profile, projectID, requested string, versions []modrinth.Version) (modrinth.Version, error) {
	var matching []modrinth.Version
	for _, v := range versions {
		if v.ProjectID != projectID || v.Assess(p.MinecraftVersion, p.Loader) != modrinth.Compatible {
			continue
		}
		if modrinth.MatchesRelease(v.VersionNumber, requested) {
			matching = append(matching, v)
		}
	}
	if len(matching) == 0 {
		return modrinth.Version{}, fmt.Errorf("release %q not found for project %s", requested, projectID)
	}
	var exact []modrinth.Version
	for _, v := range matching {
		if v.VersionNumber == requested {
			exact = append(exact, v)
		}
	}
	if len(exact) > 0 {
		matching = exact
	}
	if len(matching) > 1 {
		var stable []modrinth.Version
		for _, v := range matching {
			if v.VersionType == "release" {
				stable = append(stable, v)
			}
		}
		if len(stable) > 0 {
			matching = stable
		}
	}
	if len(matching) != 1 {
		return modrinth.Version{}, fmt.Errorf("release %q is ambiguous for Minecraft %s / %s; use a Modrinth version ID", requested, p.MinecraftVersion, p.Loader)
	}
	return matching[0], nil
}

func (r *solver) candidateList(projectID string) ([]modrinth.Version, error) {
	if candidates, ok := r.choices[projectID]; ok {
		return candidates, nil
	}
	versions, err := r.client.Versions(r.ctx, projectID, r.profile.MinecraftVersion, r.profile.Loader)
	if err != nil {
		return nil, err
	}
	candidates := make([]modrinth.Version, 0, len(versions))
	for _, v := range versions {
		if v.ProjectID != projectID || !v.AutomaticChannel() || !v.Compatible(r.profile.MinecraftVersion, r.profile.Loader) {
			continue
		}
		if _, ok := v.PrimaryFile(); !ok {
			continue
		}
		candidates = append(candidates, v)
		r.versions[v.ID] = v
	}
	slices.SortStableFunc(candidates, modrinth.ComparePreferred)
	r.choices[projectID] = candidates
	return candidates, nil
}

func (r *solver) candidates(projectID string, req requirement) ([]modrinth.Version, error) {
	if err := r.prefetched[lookupKey{projectID, req.Exact}]; err != nil {
		return nil, err
	}
	if req.Exact != "" {
		version, err := r.version(req.Exact)
		if err != nil {
			if releaseUnavailable(err) {
				return nil, conflict("%s: the exact release selected for %s is no longer listed. Use 'mcpkg mod versions %s --all' to find a replacement", req.From, r.label(projectID), r.label(projectID))
			}
			return nil, fmt.Errorf("could not look up the exact release of %s requested by %s: %w", r.label(projectID), req.From, err)
		}
		if version.ProjectID != projectID {
			return nil, conflict("%s requires an exact release of %s that belongs to %s", req.From, r.label(projectID), r.label(version.ProjectID))
		}
		return []modrinth.Version{version}, nil
	}
	candidates, err := r.candidateList(projectID)
	if err != nil {
		return nil, fmt.Errorf("could not load releases for %s: %w", r.label(projectID), err)
	}
	index := r.profile.Index(projectID)
	if index < 0 {
		return candidates, nil
	}
	installed, err := r.version(r.profile.Mods[index].VersionID)
	if err != nil || installed.ProjectID != projectID {
		return candidates, nil
	}
	if !r.preferred[projectID] {
		return updateCandidates(candidates, installed), nil
	}
	result := []modrinth.Version{installed}
	for _, candidate := range candidates {
		if candidate.ID != installed.ID {
			result = append(result, candidate)
		}
	}
	return result, nil
}

// Prefer newer candidates over an installed prerelease, keeping older
// candidates available for backtracking when constraints require them.
func updateCandidates(candidates []modrinth.Version, installed modrinth.Version) []modrinth.Version {
	if installed.VersionType == "release" || !installed.AutomaticChannel() {
		return candidates
	}
	ordered := make([]modrinth.Version, 0, len(candidates)+1)
	for _, candidate := range candidates {
		if candidate.ID != installed.ID && candidate.DatePublished >= installed.DatePublished {
			ordered = append(ordered, candidate)
		}
	}
	ordered = append(ordered, installed)
	for _, candidate := range candidates {
		if candidate.ID != installed.ID && candidate.DatePublished < installed.DatePublished {
			ordered = append(ordered, candidate)
		}
	}
	return ordered
}

type releaseConflict struct{ message string }

func (e *releaseConflict) Error() string { return e.message }

func conflict(format string, args ...any) error {
	return &releaseConflict{message: fmt.Sprintf(format, args...)}
}

func (r *solver) label(id string) string {
	if project, ok := r.projects[id]; ok && project.Slug != "" {
		return project.Slug
	}
	for _, entry := range r.profile.Registrations {
		if entry.ProjectID == id && entry.Slug != "" {
			return entry.Slug
		}
	}
	if i := r.profile.Index(id); i >= 0 && r.profile.Mods[i].Slug != "" {
		return r.profile.Mods[i].Slug
	}
	if project, err := r.project(id); err == nil && project.Slug != "" {
		return project.Slug
	}
	return id
}

func (r *solver) unavailable(id string, req requirement, candidates []modrinth.Version) error {
	label := r.label(id)
	target := fmt.Sprintf("Minecraft %s / %s", r.profile.MinecraftVersion, r.profile.Loader)
	if req.Exact != "" && len(candidates) == 1 {
		v := candidates[0]
		reason := "has no downloadable file"
		switch {
		case r.banned[id][v.ID]:
			reason = "failed the local Fabric compatibility check"
		case v.Assess(r.profile.MinecraftVersion, r.profile.Loader) == modrinth.Undetermined:
			reason = "has incomplete compatibility metadata"
		case !v.Compatible(r.profile.MinecraftVersion, r.profile.Loader):
			reason = "does not support " + target
		}
		return conflict("%s requires %s %s, which %s", req.From, label, v.VersionNumber, reason)
	}
	if len(candidates) > 0 {
		return conflict("%s: available releases failed the local Fabric compatibility check for %s", label, target)
	}
	if req.From != r.roots[id].From {
		return conflict("%s requires %s, but it has no downloadable release marked compatible with %s (stable, beta, or alpha). Check 'mcpkg mod versions %s --all --all-games' for published targets", req.From, label, target, label)
	}
	return conflict("%s has no downloadable release marked compatible with %s (stable, beta, or alpha). Check 'mcpkg mod versions %s --all --all-games' or remove it from this profile", label, target, label)
}

func (r *solver) selectedChannel(id string, v modrinth.Version) bool {
	if !r.selection.StableOnly[id] || v.VersionType == "release" {
		return true
	}
	i := r.profile.Index(id)
	return i >= 0 && r.profile.Mods[i].VersionID == v.ID
}

func (r *solver) search(selected map[string]Planned) (map[string]Planned, error) {
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	r.attempts++
	if r.attempts > r.limit {
		return nil, fmt.Errorf("dependency search limit (%d candidates) reached; compatibility is undetermined", r.limit)
	}
	required, err := r.constraints(selected)
	if err != nil {
		return nil, err
	}
	var pending []string
	for id, req := range required {
		if entry, ok := selected[id]; ok {
			if req.Exact != "" && req.Exact != entry.Version.ID {
				return nil, conflict("%s requires %s %s, but the selected release is %s", req.From, entry.Slug, r.versions[req.Exact].VersionNumber, entry.Version.VersionNumber)
			}
			continue
		}
		pending = append(pending, id)
	}
	if len(pending) == 0 {
		return selected, nil
	}
	sort.Slice(pending, func(i, j int) bool {
		leftFixed, rightFixed := required[pending[i]].Exact != "", required[pending[j]].Exact != ""
		if leftFixed != rightFixed {
			return leftFixed
		}
		leftRequired := required[pending[i]].From != r.roots[pending[i]].From
		rightRequired := required[pending[j]].From != r.roots[pending[j]].From
		if leftRequired != rightRequired {
			return leftRequired
		}
		if r.explicit[pending[i]] != r.explicit[pending[j]] {
			return r.explicit[pending[i]]
		}
		return pending[i] < pending[j]
	})
	if r.prefetched != nil {
		if err := r.prefetch(pending, required); err != nil {
			return nil, err
		}
	}
	id := pending[0]
	candidates, err := r.candidates(id, required[id])
	if err != nil {
		return nil, err
	}
	var firstConflict error
	for _, version := range candidates {
		if r.banned[id][version.ID] || !r.selectedChannel(id, version) {
			continue
		}
		if version.Assess(r.profile.MinecraftVersion, r.profile.Loader) != modrinth.Compatible {
			continue
		}
		file, ok := version.PrimaryFile()
		if !ok {
			continue
		}
		project, err := r.project(id)
		if err != nil {
			return nil, err
		}
		selected[id] = Planned{ProjectID: id, Slug: project.Slug, File: file, Version: version, Explicit: r.explicit[id]}
		found, err := r.search(selected)
		if err == nil {
			return found, nil
		}
		delete(selected, id)
		var issue *releaseConflict
		if !errors.As(err, &issue) {
			return nil, err
		}
		if firstConflict == nil {
			firstConflict = err
		}
	}
	if firstConflict != nil {
		return nil, firstConflict
	}
	return nil, r.unavailable(id, required[id], candidates)
}

func (r *solver) constraints(selected map[string]Planned) (map[string]requirement, error) {
	required := make(map[string]requirement, len(r.roots)+len(selected))
	for id, c := range r.roots {
		required[id] = c
	}
	ids := make([]string, 0, len(selected))
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		entry := selected[id]
		for _, dep := range entry.Version.Dependencies {
			if err := r.constrain(required, selected, entry.Slug, dep); err != nil {
				return nil, err
			}
		}
	}
	return required, nil
}

func (r *solver) constrain(required map[string]requirement, selected map[string]Planned, slug string, dep modrinth.Dependency) error {
	switch dep.Type {
	case "required":
		return r.requireDependency(required, slug, dep)
	case "incompatible":
		projectID, err := r.dependencyProject(dep)
		if err != nil {
			return err
		}
		other, found := selected[projectID]
		if found && (dep.VersionID == "" || dep.VersionID == other.Version.ID) {
			return conflict("%s declares %s %s incompatible. Review the selected versions or remove one of the conflicting mods", slug, other.Slug, other.Version.VersionNumber)
		}
		return nil
	case "optional", "embedded":
		return nil
	default:
		return conflict("%s: unknown Modrinth dependency type %q", slug, dep.Type)
	}
}

func releaseUnavailable(err error) bool {
	var response *modrinth.ResponseError
	return errors.As(err, &response) && (response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone)
}

func (r *solver) requireDependency(required map[string]requirement, slug string, dep modrinth.Dependency) error {
	id, err := r.dependencyProject(dep)
	if releaseUnavailable(err) {
		name := "a dependency"
		if dep.ProjectID != "" {
			name = r.label(dep.ProjectID)
		}
		return conflict("%s requires a release of %s that Modrinth no longer lists", slug, name)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", slug, err)
	}
	if id == "" {
		return conflict("%s: required external file dependency %q is not automatically resolvable", slug, dep.FileName)
	}
	req := required[id]
	if req.Exact != "" && dep.VersionID != "" && req.Exact != dep.VersionID {
		prior, err := r.version(req.Exact)
		if err != nil {
			return err
		}
		return conflict("%s requires %s %s, but %s requires %s. Review exact version selections with 'mcpkg mod list'", slug, r.label(id), r.versions[dep.VersionID].VersionNumber, req.From, prior.VersionNumber)
	}
	if req.From == "" || (req.Exact == "" && (dep.VersionID != "" || req.From == r.roots[id].From)) {
		required[id] = requirement{Exact: dep.VersionID, From: slug}
	}
	return nil
}

func (r *solver) dependencyProject(dep modrinth.Dependency) (string, error) {
	if dep.VersionID == "" {
		return dep.ProjectID, nil
	}
	v, err := r.version(dep.VersionID)
	if err != nil {
		return "", err
	}
	if dep.ProjectID != "" && dep.ProjectID != v.ProjectID {
		return "", fmt.Errorf("dependency version %s belongs to %s, not %s", dep.VersionID, v.ProjectID, dep.ProjectID)
	}
	return v.ProjectID, nil
}

func (r *solver) order(selected map[string]Planned) ([]Planned, error) {
	ordered := make([]Planned, 0, len(selected))
	visited := map[string]bool{}
	active := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visited[id] || active[id] { // cyclic required dependencies are installed as a group
			return nil
		}
		entry := selected[id]
		active[id] = true
		for _, dep := range entry.Version.Dependencies {
			if dep.Type != "required" {
				continue
			}
			projectID, err := r.dependencyProject(dep)
			if err != nil {
				return err
			}
			if _, ok := selected[projectID]; ok {
				if err := visit(projectID); err != nil {
					return err
				}
			}
		}
		delete(active, id)
		visited[id] = true
		index := r.profile.Index(id)
		if index >= 0 && r.preferred[id] {
			entry.Explicit = !r.profile.Mods[index].Automatic
		}
		ordered = append(ordered, entry)
		return nil
	}
	ids := make([]string, 0, len(selected))
	for id := range selected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}
