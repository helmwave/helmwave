package plan

import (
	"context"
	"slices"

	"github.com/helmwave/helmwave/pkg/release"
	log "github.com/sirupsen/logrus"
)

type BuildOptions struct {
	Yml                string
	Templater          string
	Tags               []string
	GraphWidth         int
	MatchAll           bool
	EnableDependencies bool
	BuildMode          BuildMode
}

// BuildMode selects how build renders releases that do not set build_mode.
// The zero value renders them as a fresh install.
type BuildMode uint8

const (
	// BuildModeInstall renders every release as a fresh install.
	BuildModeInstall BuildMode = iota

	// BuildModeAuto renders a release as an upgrade when it is already installed.
	BuildModeAuto

	// BuildModeUpgrade always renders a release as an upgrade.
	BuildModeUpgrade
)

// ParseBuildMode converts a CLI value into a BuildMode. Empty means install.
func ParseBuildMode(mode string) (BuildMode, error) {
	switch mode {
	case "", release.BuildModeInstall:
		return BuildModeInstall, nil
	case release.BuildModeAuto:
		return BuildModeAuto, nil
	case release.BuildModeUpgrade:
		return BuildModeUpgrade, nil
	default:
		return BuildModeInstall, release.NewInvalidBuildModeError(mode)
	}
}

// String returns the helmwave.yml value for this mode.
func (m BuildMode) String() string {
	switch m {
	case BuildModeAuto:
		return release.BuildModeAuto
	case BuildModeUpgrade:
		return release.BuildModeUpgrade
	default:
		return release.BuildModeInstall
	}
}

// Build plan with yml and tags/matchALL options.
func (p *Plan) Build(ctx context.Context, o BuildOptions) (err error) {
	p.templater = o.Templater

	// Create Body
	var body *planBody
	body, err = NewBody(ctx, o.Yml, false)
	if err != nil {
		return
	}
	p.body = body

	// Calculate tags
	tags := o.Tags
	if len(tags) == 0 {
		for _, rel := range p.body.Releases {
			tags = append(tags, rel.Tags()...)
		}
		slices.Sort(tags)
		tags = slices.Compact(tags)
	}
	p.tags = tags

	// Run Pre hooks
	err = p.body.Lifecycle.RunPreBuild(ctx)
	if err != nil {
		return
	}

	err = p.build(ctx, o)
	if err != nil {
		return
	}

	// Run Post hooks
	err = p.body.Lifecycle.RunPostBuild(ctx)
	if err != nil {
		return
	}

	return
}

func (p *Plan) build(ctx context.Context, o BuildOptions) (err error) {
	p.body.Releases, err = p.buildReleases(ctx, o)
	if err != nil {
		return err
	}

	p.body.Repositories, err = p.buildRepositories()
	if err != nil {
		return err
	}

	err = p.syncRepositories(ctx)
	if err != nil {
		return err
	}

	p.body.Registries, err = p.buildRegistries()
	if err != nil {
		return err
	}

	err = p.syncRegistries(ctx)
	if err != nil {
		return err
	}

	err = p.buildCharts()
	if err != nil {
		return err
	}

	err = p.body.Validate()
	if err != nil {
		return err
	}

	if err := p.ValidateValuesBuild(); err != nil {
		return err
	}

	err = p.buildManifest(ctx)
	if err != nil {
		return err
	}

	if o.GraphWidth != 1 {
		log.Info("🔨 Building graphs...")
		p.graphMD = buildGraphMD(p.body.Releases)
		log.Infof("show graph:\n%s", p.BuildGraphASCII(o.GraphWidth))
	}

	return nil
}
