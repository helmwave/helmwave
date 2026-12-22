package plan_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/helmwave/helmwave/pkg/plan"
	"github.com/helmwave/helmwave/pkg/release"
	"github.com/helmwave/helmwave/tests"
	"github.com/stretchr/testify/suite"
	releaseiface "helm.sh/helm/v4/pkg/release"
)

type DestroyTestSuite struct {
	suite.Suite

	ctx context.Context
}

func TestDestroyTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(DestroyTestSuite))
}

func (ts *DestroyTestSuite) SetupTest() {
	ts.ctx = tests.GetContext(ts.T())
}

func (ts *DestroyTestSuite) TestDestroy() {
	tmpDir := ts.T().TempDir()
	p := plan.New(filepath.Join(tmpDir, plan.Dir))

	mockedRelease := plan.NewMockReleaseConfig(ts.T())
	mockedRelease.On("Name").Return("redis")
	mockedRelease.On("Namespace").Return("defaultblabla")
	mockedRelease.On("KubeContext").Return("")
	mockedRelease.On("Uniq").Return()
	mockedRelease.On("Uninstall").Return(&releaseiface.UninstallReleaseResponse{}, nil)
	mockedRelease.On("DependsOn").Return([]*release.DependsOnReference{})

	p.SetReleases(mockedRelease)

	err := p.Down(ts.ctx)
	ts.Require().NoError(err)

	mockedRelease.AssertExpectations(ts.T())
}

func (ts *DestroyTestSuite) TestDestroyFailedRelease() {
	tmpDir := ts.T().TempDir()
	p := plan.New(filepath.Join(tmpDir, plan.Dir))

	mockedRelease := plan.NewMockReleaseConfig(ts.T())
	mockedRelease.On("Name").Return("redis")
	mockedRelease.On("Namespace").Return("defaultblabla")
	mockedRelease.On("KubeContext").Return("")
	mockedRelease.On("Uniq").Return()
	e := errors.New(ts.T().Name())
	mockedRelease.On("Uninstall").Return(&releaseiface.UninstallReleaseResponse{}, e)
	mockedRelease.On("DependsOn").Return([]*release.DependsOnReference{})

	p.SetReleases(mockedRelease)

	err := p.Down(ts.ctx)
	ts.Require().ErrorIs(err, e)

	mockedRelease.AssertExpectations(ts.T())
}

func (ts *DestroyTestSuite) TestDestroyNoReleases() {
	tmpDir := ts.T().TempDir()
	p := plan.New(filepath.Join(tmpDir, plan.Dir))
	p.NewBody()

	err := p.Down(ts.ctx)
	ts.Require().NoError(err)
}

// TestDestroyFailedDependantDoesNotHang checks that Down returns when a release fails to uninstall
// and its dependency is therefore skipped.
func (ts *DestroyTestSuite) TestDestroyFailedDependantDoesNotHang() {
	tmpDir := ts.T().TempDir()
	p := plan.New(filepath.Join(tmpDir, plan.Dir))

	// "app" depends on "db", so "app" is uninstalled first and "db" only after it succeeded.
	db := plan.NewMockReleaseConfig(ts.T())
	db.On("Name").Return("db")
	db.On("Namespace").Return("defaultblabla")
	db.On("KubeContext").Return("")
	db.On("Uniq").Return()
	db.On("DependsOn").Return([]*release.DependsOnReference{})

	app := plan.NewMockReleaseConfig(ts.T())
	app.On("Name").Return("app")
	app.On("Namespace").Return("defaultblabla")
	app.On("KubeContext").Return("")
	app.On("Uniq").Return()
	e := errors.New(ts.T().Name())
	app.On("Uninstall").Return(&releaseiface.UninstallReleaseResponse{}, e)
	app.On("DependsOn").Return([]*release.DependsOnReference{{Name: "db@defaultblabla"}})

	p.SetReleases(db, app)

	done := make(chan error, 1)
	go func() {
		done <- p.Down(ts.ctx)
	}()

	select {
	case err := <-done:
		ts.Require().ErrorIs(err, e)
	case <-time.After(5 * time.Second):
		ts.FailNow("Down is stuck: a skipped release was never marked as done")
	}

	// db must not be uninstalled while app is still there.
	db.AssertNotCalled(ts.T(), "Uninstall")
}
