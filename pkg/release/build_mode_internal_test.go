package release

import (
	"testing"

	"github.com/stretchr/testify/suite"
	"gopkg.in/yaml.v3"
)

type BuildModeInternalTestSuite struct {
	suite.Suite
}

func TestBuildModeInternalTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(BuildModeInternalTestSuite))
}

func (s *BuildModeInternalTestSuite) TestUpgradeDoesNotAskTheCluster() {
	s.True(releaseRendersAsUpgrade(BuildModeUpgrade, func() bool {
		s.Fail("upgrade mode must not query the cluster")

		return false
	}))
}

func (s *BuildModeInternalTestSuite) TestInstallDoesNotAskTheCluster() {
	ask := func() bool {
		s.Fail("install mode must not query the cluster")

		return true
	}

	s.False(releaseRendersAsUpgrade("", ask))
	s.False(releaseRendersAsUpgrade(BuildModeInstall, ask))
}

func (s *BuildModeInternalTestSuite) TestAutoUsesInstalled() {
	s.True(releaseRendersAsUpgrade(BuildModeAuto, func() bool { return true }))
	s.False(releaseRendersAsUpgrade(BuildModeAuto, func() bool { return false }))
}

func (s *BuildModeInternalTestSuite) TestValidate() {
	for _, mode := range []string{"", BuildModeInstall, BuildModeAuto, BuildModeUpgrade} {
		s.Require().NoError(ValidateBuildMode(mode), mode)
	}

	var err *InvalidBuildModeError
	s.Require().ErrorAs(ValidateBuildMode("sideways"), &err)
	s.Equal("sideways", err.Mode)
}

func (s *BuildModeInternalTestSuite) TestConfigValidate() {
	rel := NewConfig()
	s.Require().NoError(rel.Validate())

	rel.BuildMode = BuildModeAuto
	s.Require().NoError(rel.Validate())

	rel.BuildMode = "sideways"
	var err *InvalidBuildModeError
	s.Require().ErrorAs(rel.Validate(), &err)
	s.Equal("sideways", err.Mode)
}

func (s *BuildModeInternalTestSuite) TestApplyDefaultKeepsExplicitMode() {
	plain := NewConfig()
	pinned := NewConfig()
	pinned.BuildMode = BuildModeInstall
	forced := NewConfig()
	forced.BuildMode = BuildModeUpgrade

	ApplyDefaultBuildMode([]Config{plain, pinned, forced}, BuildModeAuto)

	s.Equal(BuildModeAuto, plain.BuildMode)
	s.Equal(BuildModeInstall, pinned.BuildMode)
	s.Equal(BuildModeUpgrade, forced.BuildMode)
}

func (s *BuildModeInternalTestSuite) TestApplyDefaultInstallLeavesReleasesUnset() {
	rel := NewConfig()

	ApplyDefaultBuildMode([]Config{rel}, BuildModeInstall)
	s.Empty(rel.BuildMode)

	ApplyDefaultBuildMode([]Config{rel}, "")
	s.Empty(rel.BuildMode)

	ApplyDefaultBuildMode([]Config{rel}, "sideways")
	s.Empty(rel.BuildMode)
}

func (s *BuildModeInternalTestSuite) TestUnmarshal() {
	var releases Configs
	raw := []byte("" +
		"- name: demo\n" +
		"  namespace: demo\n" +
		"  build_mode: upgrade\n")

	s.Require().NoError(yaml.Unmarshal(raw, &releases))
	s.Require().Len(releases, 1)
	s.Equal(BuildModeUpgrade, releases[0].(*config).BuildMode)
}
