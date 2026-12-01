package argocd

import (
	"testing"

	"github.com/abahmed/kwatch/config"
	"github.com/stretchr/testify/assert"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

const ns = "payments"

func argocdCM(url string) *corev1.ConfigMap {
	return &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "argocd-cm", Namespace: "argocd"},
		Data:       map[string]string{"url": url},
	}
}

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

func newResolver(cfg config.ArgoCD, objects ...runtime.Object) *Resolver {
	cfg.Enabled = true
	return NewResolver(fake.NewSimpleClientset(objects...), cfg)
}

func TestDisabled(t *testing.T) {
	r := NewResolver(fake.NewSimpleClientset(), config.ArgoCD{})
	assert.Nil(t, r)
	assert.Nil(t, r.Find(ns, owner("apps/v1", "Deployment", "api")))
}

func TestNilOwner(t *testing.T) {
	r := newResolver(config.ArgoCD{}, argocdCM("https://argocd.example.com"))
	assert.Nil(t, r.Find(ns, nil))
}

func TestLinkFromConfigMap(t *testing.T) {
	r := newResolver(config.ArgoCD{},
		argocdCM("https://argocd.example.com"),
		deployment("api", "payments-api:apps/Deployment:payments/api"))

	assert.Equal(t, &Link{
		App: "payments-api",
		URL: "https://argocd.example.com/applications/argocd/payments-api",
	}, r.Find(ns, owner("apps/v1", "Deployment", "api")))
}

func TestConfigURLOverridesConfigMap(t *testing.T) {
	r := newResolver(config.ArgoCD{URL: "https://cd.example.com/argo/"},
		argocdCM("https://argocd.example.com"),
		deployment("api", "payments-api:apps/Deployment:payments/api"))

	link := r.Find(ns, owner("apps/v1", "Deployment", "api"))
	if assert.NotNil(t, link) {
		assert.Equal(t,
			"https://cd.example.com/argo/applications/argocd/payments-api",
			link.URL)
	}
}

func TestCustomNamespace(t *testing.T) {
	cm := argocdCM("https://argocd.example.com")
	cm.Namespace = "gitops"
	r := newResolver(config.ArgoCD{Namespace: "gitops"}, cm,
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
		argocdCM("https://argocd.example.com"),
		deployment("api", "team-a_payments-api:apps/Deployment:payments/api"))

	assert.Equal(t, &Link{
		App: "team-a/payments-api",
		URL: "https://argocd.example.com/applications/team-a/payments-api",
	}, r.Find(ns, owner("apps/v1", "Deployment", "api")))
}

func TestOtherWorkloadKinds(t *testing.T) {
	cm := argocdCM("https://argocd.example.com")
	objects := []runtime.Object{cm,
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
	r := newResolver(config.ArgoCD{},
		argocdCM("https://argocd.example.com"), job, cronJob)

	link := r.Find(ns, owner("batch/v1", "Job", "report-29012345"))
	if assert.NotNil(t, link) {
		assert.Equal(t, "reports", link.App)
	}
}

func TestNoLink(t *testing.T) {
	cm := argocdCM("https://argocd.example.com")
	api := owner("apps/v1", "Deployment", "api")

	for name, tc := range map[string]struct {
		objects []runtime.Object
		owner   *metav1.OwnerReference
	}{
		"no tracking ID": {
			[]runtime.Object{cm, deployment("api", "")}, api},
		"workload not found": {
			[]runtime.Object{cm}, api},
		"unsupported kind": {
			[]runtime.Object{cm},
			owner("argoproj.io/v1alpha1", "Rollout", "api")},
		// The Deployment controller copies the Deployment's annotations to
		// its ReplicaSets.
		"tracking ID copied from another object": {
			[]runtime.Object{cm, &appsv1.ReplicaSet{ObjectMeta: meta(
				"api-7d9f8b6c4", "payments-api:apps/Deployment:payments/api")}},
			owner("apps/v1", "ReplicaSet", "api-7d9f8b6c4")},
		"tracking ID of another namespace": {
			[]runtime.Object{cm, deployment(
				"api", "payments-api:apps/Deployment:other/api")}, api},
		"malformed tracking ID": {
			[]runtime.Object{cm, deployment("api", "payments-api")}, api},
		"invalid app name": {
			[]runtime.Object{cm, deployment(
				"api", "Payments](x):apps/Deployment:payments/api")}, api},
		"job without CronJob": {
			[]runtime.Object{cm,
				&batchv1.Job{ObjectMeta: meta("migrate", "")}},
			owner("batch/v1", "Job", "migrate")},
		"no argocd-cm": {
			[]runtime.Object{deployment(
				"api", "payments-api:apps/Deployment:payments/api")}, api},
		"argocd-cm without url": {
			[]runtime.Object{argocdCM(""), deployment(
				"api", "payments-api:apps/Deployment:payments/api")}, api},
		"url not http": {
			[]runtime.Object{argocdCM("javascript:alert(1)"), deployment(
				"api", "payments-api:apps/Deployment:payments/api")}, api},
	} {
		r := newResolver(config.ArgoCD{}, tc.objects...)
		assert.Nil(t, r.Find(ns, tc.owner), name)
	}
}
