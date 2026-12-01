package argocd

import (
	"testing"

	"github.com/abahmed/kwatch/config"
	"github.com/stretchr/testify/assert"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	ns      = "payments"
	testURL = "https://argocd.example.com"
)

func meta(name, trackingID string) metav1.ObjectMeta {
	m := metav1.ObjectMeta{Name: name, Namespace: ns}
	if len(trackingID) > 0 {
		m.Annotations = map[string]string{TrackingIDAnnotation: trackingID}
	}
	return m
}

func deployment(name, trackingID string) *appsv1.Deployment {
	return &appsv1.Deployment{ObjectMeta: meta(name, trackingID)}
}

func owner(apiVersion, kind, name string) *metav1.OwnerReference {
	return &metav1.OwnerReference{APIVersion: apiVersion, Kind: kind, Name: name}
}

// newResolver returns a Resolver for testURL, unless cfg sets another URL
func newResolver(cfg config.ArgoCD, objects ...runtime.Object) *Resolver {
	if len(cfg.URL) == 0 {
		cfg.URL = testURL
	}
	return NewResolver(fake.NewSimpleClientset(objects...), cfg)
}

func TestNoURL(t *testing.T) {
	api := deployment("api", "payments-api:apps/Deployment:payments/api")
	for name, url := range map[string]string{"empty": "", "blank": "  "} {
		r := NewResolver(fake.NewSimpleClientset(api), config.ArgoCD{URL: url})
		assert.Nil(t, r, name)
		assert.Nil(t, r.Find(ns, owner("apps/v1", "Deployment", "api")), name)
	}
}

func TestInvalidURL(t *testing.T) {
	for _, url := range []string{
		"javascript:alert(1)",
		"argocd.example.com",
		"ftp://argocd.example.com",
		"https://",
		"https://argocd.example.com/%zz",
	} {
		r := NewResolver(fake.NewSimpleClientset(), config.ArgoCD{URL: url})
		assert.Nil(t, r, url)
	}
}

func TestNilOwner(t *testing.T) {
	assert.Nil(t, newResolver(config.ArgoCD{}).Find(ns, nil))
}

func TestLink(t *testing.T) {
	r := newResolver(config.ArgoCD{},
		deployment("api", "payments-api:apps/Deployment:payments/api"))

	assert.Equal(t, &Link{
		App: "payments-api",
		URL: "https://argocd.example.com/applications/argocd/payments-api",
	}, r.Find(ns, owner("apps/v1", "Deployment", "api")))
}

func TestURLWithPath(t *testing.T) {
	r := newResolver(config.ArgoCD{URL: " https://cd.example.com/argo/ "},
		deployment("api", "payments-api:apps/Deployment:payments/api"))

	link := r.Find(ns, owner("apps/v1", "Deployment", "api"))
	if assert.NotNil(t, link) {
		assert.Equal(t,
			"https://cd.example.com/argo/applications/argocd/payments-api",
			link.URL)
	}
}

func TestCustomNamespace(t *testing.T) {
	r := newResolver(config.ArgoCD{Namespace: "gitops"},
		deployment("api", "payments-api:apps/Deployment:payments/api"))

	link := r.Find(ns, owner("apps/v1", "Deployment", "api"))
	if assert.NotNil(t, link) {
		assert.Equal(t, "payments-api", link.App)
		assert.Equal(t,
			"https://argocd.example.com/applications/gitops/payments-api",
			link.URL)
	}
}

func TestAppInAnyNamespace(t *testing.T) {
	r := newResolver(config.ArgoCD{},
		deployment("api", "team-a_payments-api:apps/Deployment:payments/api"))

	assert.Equal(t, &Link{
		App: "team-a/payments-api",
		URL: "https://argocd.example.com/applications/team-a/payments-api",
	}, r.Find(ns, owner("apps/v1", "Deployment", "api")))
}

func TestOtherWorkloadKinds(t *testing.T) {
	objects := []runtime.Object{
		&appsv1.StatefulSet{ObjectMeta: meta("db", "db:apps/StatefulSet:payments/db")},
		&appsv1.DaemonSet{ObjectMeta: meta("agent", "agent:apps/DaemonSet:payments/agent")},
		&appsv1.ReplicaSet{ObjectMeta: meta("bare", "bare:apps/ReplicaSet:payments/bare")},
		&batchv1.Job{ObjectMeta: meta("migrate", "migrate:batch/Job:payments/migrate")},
	}

	for _, tc := range []struct {
		owner *metav1.OwnerReference
		app   string
	}{
		{owner("apps/v1", "StatefulSet", "db"), "db"},
		{owner("apps/v1", "DaemonSet", "agent"), "agent"},
		{owner("apps/v1", "ReplicaSet", "bare"), "bare"},
		{owner("batch/v1", "Job", "migrate"), "migrate"},
	} {
		link := newResolver(config.ArgoCD{}, objects...).Find(ns, tc.owner)
		if assert.NotNil(t, link, tc.owner.Kind) {
			assert.Equal(t, tc.app, link.App, tc.owner.Kind)
		}
	}
}

func TestJobOfCronJob(t *testing.T) {
	controller := true
	job := &batchv1.Job{ObjectMeta: meta("report-29012345", "")}
	job.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: "batch/v1",
		Kind:       "CronJob",
		Name:       "report",
		Controller: &controller,
	}}
	cronJob := &batchv1.CronJob{
		ObjectMeta: meta("report", "reports:batch/CronJob:payments/report"),
	}
	r := newResolver(config.ArgoCD{}, job, cronJob)

	link := r.Find(ns, owner("batch/v1", "Job", "report-29012345"))
	if assert.NotNil(t, link) {
		assert.Equal(t, "reports", link.App)
	}
}

func TestNoLink(t *testing.T) {
	api := owner("apps/v1", "Deployment", "api")

	for name, tc := range map[string]struct {
		objects []runtime.Object
		owner   *metav1.OwnerReference
	}{
		"no tracking ID": {
			[]runtime.Object{deployment("api", "")}, api},
		"workload not found": {nil, api},
		"unsupported kind": {
			nil, owner("argoproj.io/v1alpha1", "Rollout", "api")},
		// The Deployment controller copies the Deployment's annotations to
		// its ReplicaSets.
		"tracking ID copied from another object": {
			[]runtime.Object{&appsv1.ReplicaSet{ObjectMeta: meta(
				"api-7d9f8b6c4", "payments-api:apps/Deployment:payments/api")}},
			owner("apps/v1", "ReplicaSet", "api-7d9f8b6c4")},
		"tracking ID of another namespace": {
			[]runtime.Object{deployment(
				"api", "payments-api:apps/Deployment:other/api")}, api},
		"malformed tracking ID": {
			[]runtime.Object{deployment("api", "payments-api")}, api},
		"invalid app name": {
			[]runtime.Object{deployment(
				"api", "Payments](x):apps/Deployment:payments/api")}, api},
		"job without CronJob": {
			[]runtime.Object{&batchv1.Job{ObjectMeta: meta("migrate", "")}},
			owner("batch/v1", "Job", "migrate")},
	} {
		r := newResolver(config.ArgoCD{}, tc.objects...)
		assert.Nil(t, r.Find(ns, tc.owner), name)
	}
}
