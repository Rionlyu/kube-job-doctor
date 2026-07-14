package cli

import (
	"context"
	"fmt"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/collect"
	"github.com/Rionlyu/kube-job-doctor/internal/kubeconfig"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	"github.com/Rionlyu/kube-job-doctor/internal/version"
)

type snapshotCollector interface {
	Collect(context.Context, lineage.Subject, collect.Options) (v1alpha1.WorkloadSnapshot, error)
}

type liveSession struct {
	collector     snapshotCollector
	namespace     string
	contextMarker string
}

type liveFactory func(*kubeconfig.Flags) (liveSession, error)

type dependencies struct {
	newLive liveFactory
}

func defaultDependencies() dependencies {
	return dependencies{newLive: newLiveSession}
}

func newLiveSession(flags *kubeconfig.Flags) (liveSession, error) {
	config, err := flags.Load()
	if err != nil {
		return liveSession{}, err
	}
	reader, err := collect.NewReader(config.RESTConfig, version.Version)
	if err != nil {
		return liveSession{}, err
	}
	collector, err := collect.New(reader, time.Now)
	if err != nil {
		return liveSession{}, fmt.Errorf("create collector: %w", err)
	}
	return liveSession{
		collector:     collector,
		namespace:     config.Namespace,
		contextMarker: config.ContextMarker,
	}, nil
}
