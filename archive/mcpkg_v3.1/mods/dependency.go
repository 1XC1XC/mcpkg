package mods

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"mcpkg/minecraft"
	"mcpkg/modrinth"
	"mcpkg/profiles"
)

// A requirement names a project. Exact is a Modrinth release ID, not a
// Minecraft version or a developer-assigned release number.
type requirement struct {
	Exact string
	From  string
}

type solver struct {
	ctx       context.Context
	client    *modrinth.Client
	profile   *profiles.Profile
	roots     map[string]requirement
	preferred map[string]bool
	explicit  map[string]bool
	projects  map[string]modrinth.Project
	versions  map[string]modrinth.Version
	choices   map[string][]modrinth.Version
	attempts  int
	limit     int
	banned    map[string]map[string]bool
}

// Resolve evaluates the complete managed configuration, including mods that
// are not directly requested. It never mutates the profile or its JARs.
func Resolve(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request) ([]Planned, error) {
	return ResolveExcluding(ctx, client, p, requests, nil)
}

// ResolveExcluding allows evidenced incompatibilities from staged Fabric
// metadata or a launch log to eliminate specific releases and try alternatives.
func ResolveExcluding(ctx context.Context, client *modrinth.Client, p *profiles.Profile, requests []Request, banned map[string]map[string]bool) ([]Planned, error) {
	if _, err := minecraft.RequireFabric(p); err != nil {
		return nil, err
	}
	r := &solver{
		ctx: ctx, client: client, profile: p, limit: 5000, banned: banned,
		roots: map[string]requirement{}, preferred: map[string]bool{},
		explicit: map[string]bool{}, projects: map[string]modrinth.Project{},
		versions: map[string]modrinth.Version{}, choices: map[string][]modrinth.Version{},
	}
	for _, installed := range p.Mods {
		constraint := requirement{From: "installed " + installed.Slug}
		if installed.Pinned {
			constraint.Exact = installed.VersionID
			constraint.From = "pin on " + installed.Slug
		}
		r.roots[installed.ProjectID] = constraint
		r.preferred[installed.ProjectID] = true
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
	if err := ValidatePlan(p, plan); err != nil {
		return nil, err
	}
	return plan, nil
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
	// Intentional release selections may use alpha/beta labels: the ordinary
	// stable-only candidate pool must not interfere with explicit requests.
	versions, err := r.client.Versions(r.ctx, projectID, r.profile.MinecraftVersion, r.profile.Loader)
	if err != nil {
		return modrinth.Version{}, err
	}
	var matching []modrinth.Version
	for _, v := range versions {
		if v.ProjectID != projectID || v.Assess(r.profile.MinecraftVersion, r.profile.Loader) != modrinth.Compatible {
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
		return modrinth.Version{}, fmt.Errorf("release %q is ambiguous for Minecraft %s / %s; use a Modrinth version ID", requested, r.profile.MinecraftVersion, r.profile.Loader)
	}
	r.versions[matching[0].ID] = matching[0]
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
		if v.ProjectID != projectID || v.Assess(r.profile.MinecraftVersion, r.profile.Loader) != modrinth.Compatible {
			continue
		}
		if _, ok := v.PrimaryFile(); !ok {
			continue
		}
		candidates = append(candidates, v)
		r.versions[v.ID] = v
	}
	// Candidate discovery is stable-only. Explicit IDs resolve separately.
	stable := candidates[:0]
	for _, v := range candidates {
		if v.VersionType == "release" {
			stable = append(stable, v)
		}
	}
	candidates = stable
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].DatePublished > candidates[j].DatePublished
	})
	r.choices[projectID] = candidates
	return candidates, nil
}

func (r *solver) candidates(projectID string, req requirement) ([]modrinth.Version, error) {
	if req.Exact != "" {
		version, err := r.version(req.Exact)
		if err != nil {
			return nil, fmt.Errorf("%s requires %s: %w", req.From, req.Exact, err)
		}
		if version.ProjectID != projectID {
			return nil, fmt.Errorf("%s: version %s belongs to another project", req.From, req.Exact)
		}
		return []modrinth.Version{version}, nil
	}
	candidates, err := r.candidateList(projectID)
	if err != nil {
		return nil, err
	}
	if !r.preferred[projectID] {
		// Updating does not silently downgrade an installed prerelease to a
		// stable release published earlier. Explicit @VERSION bypasses this.
		if i := r.profile.Index(projectID); i >= 0 {
			installed, err := r.version(r.profile.Mods[i].VersionID)
			if err == nil && installed.VersionType != "release" {
				newer := make([]modrinth.Version, 0, len(candidates)+1)
				for _, candidate := range candidates {
					if candidate.DatePublished >= installed.DatePublished && candidate.DatePublished != "" {
						newer = append(newer, candidate)
					}
				}
				newer = append(newer, installed)
				return newer, nil
			}
		}
		return candidates, nil
	}
	index := r.profile.Index(projectID)
	if index < 0 {
		return candidates, nil
	}
	installed, err := r.version(r.profile.Mods[index].VersionID)
	if err != nil || installed.ProjectID != projectID {
		return candidates, nil
	}
	result := []modrinth.Version{installed}
	for _, candidate := range candidates {
		if candidate.ID != installed.ID {
			result = append(result, candidate)
		}
	}
	return result, nil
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
				return nil, fmt.Errorf("%s requires %s release %s, selected %s", req.From, entry.Slug, req.Exact, entry.Version.ID)
			}
			continue
		}
		pending = append(pending, id)
	}
	if len(pending) == 0 {
		return selected, nil
	}
	sort.Slice(pending, func(i, j int) bool {
		if r.explicit[pending[i]] != r.explicit[pending[j]] {
			return r.explicit[pending[i]]
		}
		return pending[i] < pending[j]
	})
	id := pending[0]
	candidates, err := r.candidates(id, required[id])
	if err != nil {
		return nil, err
	}
	var lastErr error
	for _, version := range candidates {
		if r.banned[id][version.ID] {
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
		next := make(map[string]Planned, len(selected)+1)
		for k, v := range selected {
			next[k] = v
		}
		next[id] = Planned{ProjectID: id, Slug: project.Slug, File: file, Version: version, Explicit: r.explicit[id]}
		if found, err := r.search(next); err == nil {
			return found, nil
		} else {
			lastErr = err
		}
		if r.attempts > r.limit {
			break
		}
	}
	if lastErr != nil {
		return nil, fmt.Errorf("cannot resolve %s: %w", id, lastErr)
	}
	return nil, fmt.Errorf("no compatible release of %s for Minecraft %s / %s", id, r.profile.MinecraftVersion, r.profile.Loader)
}

func (r *solver) constraints(selected map[string]Planned) (map[string]requirement, error) {
	required := make(map[string]requirement, len(r.roots)+len(selected))
	for id, c := range r.roots {
		required[id] = c
	}
	for _, entry := range selected {
		for _, dependency := range entry.Version.Dependencies {
			switch dependency.Type {
			case "required":
				projectID, err := r.dependencyProject(dependency)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", entry.Slug, err)
				}
				if projectID == "" {
					return nil, fmt.Errorf("%s: required external file dependency %q is not automatically resolvable", entry.Slug, dependency.FileName)
				}
				req := required[projectID]
				if req.Exact != "" && dependency.VersionID != "" && req.Exact != dependency.VersionID {
					return nil, fmt.Errorf("%s requires %s release %s, but %s requires %s", entry.Slug, projectID, dependency.VersionID, req.From, req.Exact)
				}
				if req.Exact == "" {
					req = requirement{Exact: dependency.VersionID, From: entry.Slug}
				}
				required[projectID] = req
			case "incompatible":
				projectID, err := r.dependencyProject(dependency)
				if err != nil {
					return nil, err
				}
				other, ok := selected[projectID]
				if ok && (dependency.VersionID == "" || dependency.VersionID == other.Version.ID) {
					return nil, fmt.Errorf("%s declares %s (%s) incompatible", entry.Slug, other.Slug, other.Version.VersionNumber)
				}
			case "optional", "embedded":
				// Recorded, but neither a hard installation nor a conflict.
			default:
				return nil, fmt.Errorf("%s: unknown Modrinth dependency type %q", entry.Slug, dependency.Type)
			}
		}
	}
	return required, nil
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
		if index >= 0 {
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
