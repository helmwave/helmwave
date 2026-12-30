package release

const (
	// BuildModeInstall renders every release as a fresh install. This is the default.
	BuildModeInstall = "install"

	// BuildModeAuto renders a release as an upgrade when it is already installed.
	BuildModeAuto = "auto"

	// BuildModeUpgrade always renders a release as an upgrade.
	// It does not ask the cluster whether the release exists, so it works offline.
	BuildModeUpgrade = "upgrade"
)

// ValidateBuildMode reports whether mode is empty or one of install, auto, upgrade.
// Empty means install.
func ValidateBuildMode(mode string) error {
	switch mode {
	case "", BuildModeInstall, BuildModeAuto, BuildModeUpgrade:
		return nil
	default:
		return NewInvalidBuildModeError(mode)
	}
}

// ApplyDefaultBuildMode sets mode on releases that do not set build_mode themselves.
// An explicit per-release value wins. install is not written back, so plans stay unchanged.
func ApplyDefaultBuildMode(releases []Config, mode string) {
	if mode == "" || mode == BuildModeInstall || ValidateBuildMode(mode) != nil {
		return
	}

	for _, rel := range releases {
		cfg, ok := rel.(*config)
		if !ok || cfg.BuildMode != "" {
			continue
		}

		cfg.BuildMode = mode
	}
}

// releaseRendersAsUpgrade decides how a dry run renders .Release.IsUpgrade.
// installed is consulted only for auto, so upgrade mode stays offline.
func releaseRendersAsUpgrade(mode string, installed func() bool) bool {
	switch mode {
	case BuildModeUpgrade:
		return true
	case BuildModeAuto:
		return installed()
	default:
		return false
	}
}

func (rel *config) renderAsUpgrade() bool {
	upgrade := releaseRendersAsUpgrade(rel.BuildMode, rel.isInstalled)
	if upgrade && rel.BuildMode == BuildModeAuto {
		rel.Logger().Debug("release is already installed, rendering it as an upgrade")
	}

	return upgrade
}
