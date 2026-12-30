package plan

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/helmwave/helmwave/pkg/hooks"
	"github.com/helmwave/helmwave/pkg/release"
	"github.com/helmwave/helmwave/pkg/release/uniqname"
	"github.com/stretchr/testify/suite"
	"gopkg.in/yaml.v3"
)

type BuildReleasesTestSuite struct {
	suite.Suite
}

func TestBuildReleasesTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(BuildReleasesTestSuite))
}

func (ts *BuildReleasesTestSuite) TestCheckTagInclusion() {
	cases := []struct {
		targetTags  []string
		releaseTags []string
		matchAll    bool
		result      bool
	}{
		{
			targetTags:  []string{},
			releaseTags: []string{"bla"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{},
			releaseTags: []string{"bla"},
			matchAll:    true,
			result:      true,
		},
		{
			targetTags:  []string{"bla"},
			releaseTags: []string{},
			matchAll:    false,
			result:      false,
		},
		{
			targetTags:  []string{"bla"},
			releaseTags: []string{},
			matchAll:    true,
			result:      false,
		},
		{
			targetTags:  []string{"bla"},
			releaseTags: []string{"abc"},
			matchAll:    false,
			result:      false,
		},
		{
			targetTags:  []string{"bla"},
			releaseTags: []string{"abc"},
			matchAll:    true,
			result:      false,
		},
		{
			targetTags:  []string{"bla"},
			releaseTags: []string{"bla"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "2"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "2"},
			matchAll:    true,
			result:      false,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"2"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"2"},
			matchAll:    true,
			result:      false,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "2", "1"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "2", "1"},
			matchAll:    true,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "4", "1", "2"},
			matchAll:    false,
			result:      true,
		},
		{
			targetTags:  []string{"1", "2", "3"},
			releaseTags: []string{"3", "4", "1", "2"},
			matchAll:    true,
			result:      true,
		},
	}

	for i := range cases {
		c := cases[i]
		res := checkTagInclusion(c.targetTags, c.releaseTags, c.matchAll)
		ts.Equal(c.result, res, c)
	}
}

func (ts *BuildReleasesTestSuite) TestBuildModeDefaultApplied() {
	dir := ts.T().TempDir()
	yml := filepath.Join(dir, "helmwave.yml")
	body := []byte(`
releases:
  - name: demo
    namespace: demo
    chart:
      name: ./demo
  - name: pinned
    namespace: demo
    chart:
      name: ./demo
    build_mode: install
  - name: forced
    namespace: demo
    chart:
      name: ./demo
    build_mode: upgrade
`)
	ts.Require().NoError(os.WriteFile(yml, body, 0o600))

	p := New(dir)
	parsed, err := NewBody(context.Background(), yml, false)
	ts.Require().NoError(err)
	p.body = parsed

	rels, err := p.buildReleases(context.Background(), BuildOptions{BuildMode: BuildModeAuto})
	ts.Require().NoError(err)
	ts.Require().Len(rels, 3)

	rendered := map[string]string{}
	for _, rel := range rels {
		raw, marshalErr := yaml.Marshal(rel)
		ts.Require().NoError(marshalErr)
		rendered[rel.Name()] = string(raw)
	}

	ts.Contains(rendered["demo"], "build_mode: auto")
	ts.Contains(rendered["pinned"], "build_mode: install")
	ts.Contains(rendered["forced"], "build_mode: upgrade")
}

func (ts *BuildReleasesTestSuite) TestNoReleases() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))
	p.NewBody()

	releases, err := p.buildReleases(context.Background(), BuildOptions{})

	ts.Require().NoError(err)
	ts.Empty(releases)
}

func (ts *BuildReleasesTestSuite) TestNoMatchingReleases() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	mockedRelease := NewMockReleaseConfig(ts.T())
	mockedRelease.On("Tags").Return([]string{"bla"})

	p.SetReleases(mockedRelease)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: []string{"abc"}, MatchAll: true})
	ts.Require().NoError(err)
	ts.Empty(releases)

	mockedRelease.AssertExpectations(ts.T())
}

func (ts *BuildReleasesTestSuite) TestDuplicateReleases() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	tags := []string{"bla"}
	u, _ := uniqname.New(ts.T().Name(), "", "")

	rel1 := NewMockReleaseConfig(ts.T())
	rel1.On("Tags").Return(tags)
	rel1.On("Uniq").Return(u)
	rel1.On("DependsOn").Return([]*release.DependsOnReference{})
	rel1.On("SetDependsOn", []*release.DependsOnReference{}).Return()

	rel2 := NewMockReleaseConfig(ts.T())
	rel2.On("Tags").Return(tags)
	rel2.On("Uniq").Return(u)

	p.SetReleases(rel1, rel2)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: tags, MatchAll: true, EnableDependencies: true})

	var e *release.DuplicateError
	ts.Require().ErrorAs(err, &e)
	ts.Equal(u, e.Uniq)

	ts.Empty(releases)

	rel1.AssertExpectations(ts.T())
	rel2.AssertExpectations(ts.T())
}

func (ts *BuildReleasesTestSuite) TestMissingRequiredDependency() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	tags := []string{"bla"}
	u, _ := uniqname.New(ts.T().Name(), "", "")

	rel := NewMockReleaseConfig(ts.T())
	rel.On("Tags").Return(tags)
	rel.On("Uniq").Return(u)
	rel.On("DependsOn").Return([]*release.DependsOnReference{{Name: "blabla", Optional: false}})

	p.SetReleases(rel)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: tags, MatchAll: true, EnableDependencies: true})
	ts.ErrorIs(err, release.ErrDepFailed)
	ts.Empty(releases)

	rel.AssertExpectations(ts.T())
}

func (ts *BuildReleasesTestSuite) TestMissingOptionalDependency() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	tags := []string{"bla"}
	u, _ := uniqname.New(ts.T().Name(), "", "")

	rel := NewMockReleaseConfig(ts.T())
	rel.On("Tags").Return(tags)
	rel.On("Uniq").Return(u)
	rel.On("DependsOn").Return([]*release.DependsOnReference{{Name: "blabla", Optional: true}})
	rel.On("SetDependsOn", []*release.DependsOnReference{}).Return()
	rel.On("Lifecycle").Return(hooks.Lifecycle{})

	p.SetReleases(rel)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: tags, MatchAll: true, EnableDependencies: true})
	ts.Require().NoError(err)
	ts.Len(releases, 1)
	ts.Contains(releases, rel)

	rel.AssertExpectations(ts.T())
}

func (ts *BuildReleasesTestSuite) TestUnmatchedDependency() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	tags := []string{"bla"}
	u1, _ := uniqname.New(ts.T().Name(), "", "")
	u2, _ := uniqname.New("blabla", "", "")
	deps := []*release.DependsOnReference{{Name: u2.String()}}

	rel1 := NewMockReleaseConfig(ts.T())
	rel1.On("Tags").Return(tags)
	rel1.On("Uniq").Return(u1)
	rel1.On("DependsOn").Return(deps)
	rel1.On("SetDependsOn", deps).Return()
	rel1.On("Lifecycle").Return(hooks.Lifecycle{})

	rel2 := NewMockReleaseConfig(ts.T())
	rel2.On("Tags").Return([]string{})
	rel2.On("Uniq").Return(u2)
	rel2.On("DependsOn").Return([]*release.DependsOnReference{})
	rel2.On("SetDependsOn", []*release.DependsOnReference{}).Return()
	rel2.On("Lifecycle").Return(hooks.Lifecycle{})

	p.SetReleases(rel1, rel2)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: tags, MatchAll: true, EnableDependencies: true})
	ts.Require().NoError(err)
	ts.Len(releases, 2)
	ts.Contains(releases, rel1)
	ts.Contains(releases, rel2)

	rel1.AssertExpectations(ts.T())
	rel2.AssertExpectations(ts.T())
}

func (ts *BuildReleasesTestSuite) TestDisabledDependencies() {
	tmpDir := ts.T().TempDir()
	p := New(filepath.Join(tmpDir, Dir))

	tags := []string{"bla"}
	u1, _ := uniqname.NewFromString(ts.T().Name())

	rel1 := NewMockReleaseConfig(ts.T())
	rel1.On("Tags").Return(tags)
	rel1.On("Uniq").Return(u1)
	rel1.On("SetDependsOn", []*release.DependsOnReference{}).Return()
	rel1.On("Lifecycle").Return(hooks.Lifecycle{})

	rel2 := NewMockReleaseConfig(ts.T())
	rel2.On("Tags").Return([]string{})

	p.SetReleases(rel1, rel2)

	releases, err := p.buildReleases(context.Background(), BuildOptions{Tags: tags, MatchAll: true, EnableDependencies: false})
	ts.Require().NoError(err)
	ts.Len(releases, 1)
	ts.Contains(releases, rel1)

	rel1.AssertExpectations(ts.T())
	rel2.AssertExpectations(ts.T())
}
