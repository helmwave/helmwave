package release

import (
	"slices"
	"sync"
	"time"

	"github.com/helmwave/helmwave/pkg/helper"
	"github.com/helmwave/helmwave/pkg/hooks"
	"github.com/helmwave/helmwave/pkg/release/uniqname"
	log "github.com/sirupsen/logrus"
	"helm.sh/helm/v4/pkg/action"
	"helm.sh/helm/v4/pkg/chart/common"
	helm "helm.sh/helm/v4/pkg/cli"
	"helm.sh/helm/v4/pkg/postrenderer"
)

type configTests struct {
	Filters       map[string][]string `yaml:"filters,omitempty" json:"filters,omitempty" jsonschema:"description=Filter tests by attributes,default={}"`
	Enabled       bool                `yaml:"enabled,omitempty" json:"enabled,omitempty" jsonschema:"description=Whether to run helm tests,default=false"`
	ForceShowLogs bool                `yaml:"force_show_logs,omitempty" json:"force_show_logs,omitempty" jsonschema:"description=Always show tests logs, not only if they failed,default=false"`
}

type config struct {
	helm *helm.EnvSettings
	log  *log.Entry

	LifecycleF             hooks.Lifecycle `yaml:"lifecycle" json:"lifecycle" jsonschema:"description=Lifecycle hooks"`
	Store                  map[string]any  `yaml:"store,omitempty" json:"store,omitempty" jsonschema:"title=The Store,description=It allows to pass your custom fields from helmwave.yml to values"`
	ChartF                 Chart           `yaml:"chart" json:"chart" jsonschema:"title=Chart reference,description=Describes chart that release uses,oneof_type=string;object"`
	Tests                  configTests     `yaml:"tests" json:"tests" jsonschema:"description=Configuration for helm tests"`
	PendingReleaseStrategy PendingStrategy `yaml:"pending_release_strategy,omitempty" json:"pending_release_strategy,omitempty" jsonschema:"description=Strategy to handle releases in pending statuses (pending-install/pending-upgrade/pending-rollback)"`

	uniqName            uniqname.UniqName
	NameF               string `yaml:"name,omitempty" json:"name,omitempty" jsonschema:"required,title=Release name"`
	NamespaceF          string `yaml:"namespace,omitempty" json:"namespace,omitempty" jsonschema:"required,title=Kubernetes namespace"`
	DescriptionF        string `yaml:"description,omitempty" json:"description,omitempty" jsonschema:"default="`
	OfflineKubeVersionF string `yaml:"offline_kube_version,omitempty" json:"offline_kube_version,omitempty" jsonschema:"description=Kubernetes version for offline mode"`
	// BuildMode controls how helmwave build renders this release.
	// install always renders a fresh install, auto renders an upgrade when the release
	// already exists, and upgrade always renders an upgrade.
	BuildMode          string `yaml:"build_mode,omitempty" json:"build_mode,omitempty" jsonschema:"description=How build renders this release,enum=install,enum=auto,enum=upgrade,default=install"`
	KubeContextF       string `yaml:"context,omitempty" json:"context,omitempty"`
	DeletePropagation  string `yaml:"delete_propagation,omitempty" json:"delete_propagation,omitempty" jsonschema:"description=Selects the deletion cascading strategy for the dependents,enum=background,enum=orphan,enum=foreground,default=background"`
	ServerSideApply    string `yaml:"server_side_apply,omitempty" json:"server_side_apply,omitempty" jsonschema:"description=Whether to apply objects server-side,enum=true,enum=false,enum=auto,default=auto"`
	PostRenderStrategy string `yaml:"post_render_strategy,omitempty" json:"post_render_strategy,omitempty" jsonschema:"description=How hooks and templates are handed to the post_renderer,enum=combined,enum=separate,enum=nohooks,default=combined"`

	WaitStrategy WaitStrategy `yaml:"wait,omitempty" json:"wait,omitempty" jsonschema:"description=How to wait for resources to become ready: watcher, legacy or hookOnly,default=hookOnly"`

	DependsOnF    []*DependsOnReference `yaml:"depends_on,omitempty" json:"depends_on,omitempty" jsonschema:"title=Needs,description=List of dependencies that are required to succeed before this release"`
	MonitorsF     []MonitorReference    `yaml:"monitors,omitempty" json:"monitors,omitempty" jsonschema:"title=Monitors to execute after upgrade"`
	ValuesF       []ValuesReference     `yaml:"values,omitempty" json:"values,omitempty" jsonschema:"title=Values of the release"`
	TagsF         []string              `yaml:"tags,omitempty" json:"tags,omitempty" jsonschema:"description=Tags allows you choose releases for build"`
	Labels        map[string]string     `yaml:"labels,omitempty" json:"labels,omitempty" jsonschema:"Labels that would be added to release metadata on sync"`
	PostRendererF []string              `yaml:"post_renderer,omitempty" json:"post_renderer,omitempty" jsonschema:"description=List of post_renders to manipulate with manifests"`
	Timeout       time.Duration         `yaml:"timeout,omitempty" json:"timeout,omitempty" jsonschema:"oneof_type=string;integer,default=5m"`

	// Lock for parallel testing
	lock sync.RWMutex

	MaxHistory               int  `yaml:"max_history,omitempty" json:"max_history,omitempty" jsonschema:"default=0"`
	AllowFailureF            bool `yaml:"allow_failure,omitempty" json:"allow_failure,omitempty" jsonschema:"description=Whether to ignore errors and proceed with dependant releases,default=false"`
	RollbackOnFailure        bool `yaml:"atomic,omitempty" json:"atomic,omitempty" jsonschema:"description=Whether to roll the release back if it fails,default=false"`
	CleanupOnFail            bool `yaml:"cleanup_on_fail,omitempty" json:"cleanup_on_fail,omitempty" jsonschema:"default=false"`
	CreateNamespace          bool `yaml:"create_namespace,omitempty" json:"create_namespace,omitempty" jsonschema:"description=Whether to create namespace if it doesnt exist,default=false"`
	DisableHooks             bool `yaml:"disable_hooks,omitempty" json:"disable_hooks,omitempty" jsonschema:"default=false"`
	DisableOpenAPIValidation bool `yaml:"disable_open_api_validation,omitempty" json:"disable_open_api_validation,omitempty" jsonschema:"default=false"`
	EnableDNS                bool `yaml:"enable_dns,omitempty" json:"enable_dns,omitempty" jsonschema:"default=false"`
	ForceReplace             bool `yaml:"force,omitempty" json:"force,omitempty" jsonschema:"description=Whether to force resource updates by replacement,default=false"`
	ForceConflicts           bool `yaml:"force_conflicts,omitempty" json:"force_conflicts,omitempty" jsonschema:"description=Whether server-side apply forces changes against conflicts,default=false"`
	ResetValues              bool `yaml:"reset_values,omitempty" json:"reset_values,omitempty" jsonschema:"default=false"`
	ReuseValues              bool `yaml:"reuse_values,omitempty" json:"reuse_values,omitempty" jsonschema:"default=false"`
	ResetThenReuseValues     bool `yaml:"reset_then_reuse_values,omitempty" json:"reset_then_reuse_values,omitempty" jsonschema:"default=false"`
	SkipCRDs                 bool `yaml:"skip_crds,omitempty" json:"skip_crds,omitempty" jsonschema:"description=Skips installing CRDs when install flag is enabled during upgrade,default=false"`
	HideNotes                bool `yaml:"hide_notes,omitempty" json:"hide_notes,omitempty" jsonschema:"description=Output rendered chart notes after upgrade/install,default=true"`
	SubNotes                 bool `yaml:"sub_notes,omitempty" json:"sub_notes,omitempty" jsonschema:"description=Determines whether sub-notes are rendered in the chart,default=false"`
	WaitForJobs              bool `yaml:"wait_for_jobs,omitempty" json:"wait_for_jobs,omitempty" jsonschema:"description=Whether to wait for all jobs to become ready,default=false"`
	TakeOwnership            bool `yaml:"take_ownership,omitempty" json:"take_ownership,omitempty" jsonschema:"description=Will ignore the check for helm annotations and take ownership of the resources,default=false"`
	SkipSchemaValidation     bool `yaml:"skip_schema_validation,omitempty" json:"skip_schema_validation,omitempty" jsonschema:"description=Determines if JSON schema validation is disabled.,default=false"`

	// special field for templating and building
	dryRun     bool `jsonschema:"default=false,-"`
	hideSecret bool `jsonschema:"default=false,-"`
}

// HideSecret can be set to true when DryRun is enabled in order to hide
// Kubernetes Secrets in the output. It cannot be used outside DryRun.
func (rel *config) HideSecret(b bool) {
	if rel.dryRun {
		rel.hideSecret = b
	}
}

func (rel *config) DryRun(b bool) {
	rel.dryRun = b
}

// Uniq like redis@my-namespace.
func (rel *config) Uniq() uniqname.UniqName {
	if rel.uniqName.Empty() {
		var err error
		rel.uniqName, err = uniqname.New(rel.Name(), rel.Namespace(), rel.KubeContext())
		if err != nil {
			rel.Logger().WithFields(log.Fields{
				"name":       rel.Name(),
				"namespace":  rel.Namespace(),
				"context":    rel.KubeContext(),
				log.ErrorKey: err,
			}).Error("failed to generate valid uniqname")
		}
	}

	return rel.uniqName
}

func (rel *config) Equal(a Config) bool {
	return rel.Uniq().Equal(a.Uniq())
}

func (rel *config) Name() string {
	return rel.NameF
}

func (rel *config) Namespace() string {
	return rel.NamespaceF
}

func (rel *config) Description() string {
	return rel.DescriptionF
}

func (rel *config) Chart() *Chart {
	rel.lock.RLock()
	defer rel.lock.RUnlock()

	return &rel.ChartF
}

func (rel *config) DependsOn() []*DependsOnReference {
	rel.lock.RLock()
	defer rel.lock.RUnlock()

	return rel.DependsOnF
}

func (rel *config) SetDependsOn(deps []*DependsOnReference) {
	rel.lock.Lock()
	defer rel.lock.Unlock()

	rel.DependsOnF = deps
}

func (rel *config) Tags() []string {
	return rel.TagsF
}

func (rel *config) Values() []ValuesReference {
	return rel.ValuesF
}

func (rel *config) Logger() *log.Entry {
	if rel.log == nil {
		rel.log = log.WithField("release", rel.Uniq())
	}

	return rel.log
}

func (rel *config) AllowFailure() bool {
	return rel.AllowFailureF
}

func (rel *config) HelmWait() bool {
	return rel.WaitStrategy.Enabled()
}

// serverSideApply returns the apply mode for helm, defaulting to what helm's own CLI defaults to.
func (rel *config) serverSideApply() string {
	if rel.ServerSideApply == "" {
		return "auto"
	}

	return rel.ServerSideApply
}

// postRenderStrategy returns how the post-renderer is fed, defaulting to helm's own default.
// combined feeds hooks through the post-renderer too; set nohooks to exclude them.
func (rel *config) postRenderStrategy() action.PostRenderStrategy {
	if rel.PostRenderStrategy == "" {
		return action.PostRenderStrategyCombined
	}

	return action.PostRenderStrategy(rel.PostRenderStrategy)
}

func (rel *config) buildAfterUnmarshal(allReleases []*config) {
	rel.buildAfterUnmarshalDependsOn(allReleases)

	// set default timeout
	if rel.Timeout <= 0 {
		rel.Logger().Debug("timeout is not set, defaulting to 5m")
		rel.Timeout = 5 * time.Minute
	}

	// Uniqname is default tag
	rel.TagsF = append(rel.TagsF, rel.Uniq().String())
}

func (rel *config) buildAfterUnmarshalDependsOn(allReleases []*config) {
	newDeps := make([]*DependsOnReference, 0)

	for _, dep := range rel.DependsOn() {
		l := rel.Logger().WithField("dependency", dep)
		switch dep.Type() {
		case DependencyRelease:
			err := rel.buildAfterUnmarshalDependency(dep)
			if err != nil {
				rel.Logger().WithField("dependency", dep).WithError(err).Error("can't parse dependency")
			} else {
				newDeps = append(newDeps, dep)
			}
		case DependencyTag:
			for _, r := range allReleases {
				if !slices.Contains(r.Tags(), dep.Tag) {
					continue
				}

				newDep := &DependsOnReference{
					Name:     r.Uniq().String(),
					Optional: dep.Optional,
				}
				newDeps = append(newDeps, newDep)
			}
		case DependencyInvalid:
			l.Warn("invalid dependency, skipping")
		}
	}

	rel.lock.Lock()
	rel.DependsOnF = newDeps
	rel.lock.Unlock()
}

// buildAfterUnmarshalDependency generates full uniqname for dependency if it was short using release as default.
func (rel *config) buildAfterUnmarshalDependency(dep *DependsOnReference) error {
	// skipping error as it may fail due to missing namespace
	u, _ := uniqname.NewFromString(dep.Name)

	if u.Namespace == "" {
		u.Namespace = rel.Namespace()
	}

	if u.Context == "" {
		u.Context = rel.KubeContext()
	}

	dep.Name = u.String()

	return u.Validate()
}

func (rel *config) PostRenderer() (postrenderer.PostRenderer, error) {
	if len(rel.PostRendererF) < 1 {
		return nil, nil //nolint:nilnil
	}

	return newExecPostRenderer(rel.PostRendererF[0], rel.PostRendererF[1:]...)
}

func (rel *config) KubeContext() string {
	if rel.KubeContextF == "" {
		rel.KubeContextF = helper.Helm.KubeContext
	}

	return rel.KubeContextF
}

// MarshalYAML is a marshaller for gopkg.in/yaml.v3.
// It is required to avoid data race with getting read lock.
//
//nolint:govet // we don't care about mutex copying during marshaling
func (rel *config) MarshalYAML() (any, error) {
	rel.lock.RLock()
	defer rel.lock.RUnlock()

	type raw config
	r := raw(*rel)

	return r, nil
}

func (rel *config) HooksDisabled() bool {
	return rel.DisableHooks
}

func (rel *config) OfflineKubeVersion() *common.KubeVersion {
	if rel.OfflineKubeVersionF != "" {
		v, err := common.ParseKubeVersion(rel.OfflineKubeVersionF)
		if err != nil {
			log.Fatalf("invalid kube version %q: %s", rel.OfflineKubeVersionF, err)

			return nil
		}

		return v
	}

	return nil
}

func (rel *config) Monitors() []MonitorReference {
	rel.lock.RLock()
	defer rel.lock.RUnlock()

	return rel.MonitorsF
}

func (rel *config) Lifecycle() hooks.Lifecycle {
	return rel.LifecycleF
}
