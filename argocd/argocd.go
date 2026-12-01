// Package argocd finds the Argo CD application that manages a workload, so
// alerts can link to it.
package argocd

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/abahmed/kwatch/config"
	"github.com/sirupsen/logrus"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"
)

const (
	// TrackingIDAnnotation is the annotation Argo CD puts on each resource
	// it applies when it uses annotation tracking, the default since Argo CD
	// 3.0. Its value is "<app>:<group>/<kind>:<namespace>/<name>".
	TrackingIDAnnotation = "argocd.argoproj.io/tracking-id"

	// configMapName is the Argo CD ConfigMap whose url key holds the
	// address of the Argo CD UI.
	configMapName = "argocd-cm"

	defaultNamespace = "argocd"

	// timeout bounds the API calls for one alert.
	timeout = 5 * time.Second
)

// Link is an Argo CD application and the address of its page.
type Link struct {
	// App is the application name. It has the form <namespace>/<name> when
	// the application is not in the Argo CD namespace.
	App string
	URL string
}

// Resolver finds the Argo CD application of a workload.
type Resolver struct {
	client    kubernetes.Interface
	url       string
	namespace string
}

// NewResolver returns a Resolver, or nil when the feature is off. The
// methods of a nil Resolver find nothing.
func NewResolver(client kubernetes.Interface, cfg config.ArgoCD) *Resolver {
	if !cfg.Enabled {
		return nil
	}

	namespace := cfg.Namespace
	if len(namespace) == 0 {
		namespace = defaultNamespace
	}

	logrus.Infof("linking alerts to Argo CD applications")
	return &Resolver{
		client:    client,
		url:       cfg.URL,
		namespace: namespace,
	}
}

// Find returns the Argo CD application that manages owner, the top-level
// owner of a pod in namespace, or nil when there is none.
func (r *Resolver) Find(namespace string, owner *metav1.OwnerReference) *Link {
	if r == nil || owner == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	link, err := r.find(ctx, namespace, owner)
	if err != nil {
		logf(err)("cannot find the Argo CD application of %s %s/%s: %s",
			owner.Kind, namespace, owner.Name, err)
		return nil
	}
	return link
}

func (r *Resolver) find(
	ctx context.Context,
	namespace string,
	owner *metav1.OwnerReference) (*Link, error) {
	ref := objectRef{
		group:     groupOf(owner.APIVersion),
		kind:      owner.Kind,
		namespace: namespace,
		name:      owner.Name,
	}
	obj, err := r.get(ctx, ref)
	if err != nil || obj == nil {
		return nil, err
	}

	// A CronJob does not copy its own annotations to the Jobs it creates,
	// so look at the CronJob when the Job has no tracking ID.
	if _, ok := obj.GetAnnotations()[TrackingIDAnnotation]; !ok &&
		ref.group == "batch" && ref.kind == "Job" {
		parent := metav1.GetControllerOf(obj)
		if parent == nil || parent.Kind != "CronJob" {
			return nil, nil
		}
		ref = objectRef{
			group:     groupOf(parent.APIVersion),
			kind:      parent.Kind,
			namespace: namespace,
			name:      parent.Name,
		}
		if obj, err = r.get(ctx, ref); err != nil || obj == nil {
			return nil, err
		}
	}

	appNamespace, app, ok := r.parseTrackingID(
		obj.GetAnnotations()[TrackingIDAnnotation], ref)
	if !ok {
		return nil, nil
	}

	base, err := r.baseURL(ctx)
	if err != nil {
		return nil, err
	}

	link := &Link{App: app, URL: appURL(base, appNamespace, app)}
	if appNamespace != r.namespace {
		link.App = appNamespace + "/" + app
	}
	return link, nil
}

// objectRef names a namespaced object.
type objectRef struct {
	group, kind, namespace, name string
}

// get returns the metadata of the workload kinds that own pods, or nil for
// other kinds.
func (r *Resolver) get(
	ctx context.Context, ref objectRef) (metav1.Object, error) {
	opts := metav1.GetOptions{}
	apps := r.client.AppsV1()
	batch := r.client.BatchV1()

	switch ref.group + "/" + ref.kind {
	case "apps/Deployment":
		return apps.Deployments(ref.namespace).Get(ctx, ref.name, opts)
	case "apps/StatefulSet":
		return apps.StatefulSets(ref.namespace).Get(ctx, ref.name, opts)
	case "apps/DaemonSet":
		return apps.DaemonSets(ref.namespace).Get(ctx, ref.name, opts)
	case "apps/ReplicaSet":
		return apps.ReplicaSets(ref.namespace).Get(ctx, ref.name, opts)
	case "batch/Job":
		return batch.Jobs(ref.namespace).Get(ctx, ref.name, opts)
	case "batch/CronJob":
		return batch.CronJobs(ref.namespace).Get(ctx, ref.name, opts)
	}
	return nil, nil
}

// parseTrackingID returns the application in a tracking ID, if the ID names
// ref. A tracking ID can name another object when it was copied, e.g. from a
// Deployment to its ReplicaSets; Argo CD ignores such copies too.
func (r *Resolver) parseTrackingID(
	id string, ref objectRef) (appNamespace, app string, ok bool) {
	app, rest, found := strings.Cut(id, ":")
	if !found {
		return "", "", false
	}
	groupKind, namespacedName, found := strings.Cut(rest, ":")
	if !found {
		return "", "", false
	}
	want := ref.group + "/" + ref.kind
	if groupKind != want || namespacedName != ref.namespace+"/"+ref.name {
		return "", "", false
	}

	// An application outside the Argo CD namespace is <namespace>_<name>.
	// Kubernetes names cannot contain "_".
	appNamespace = r.namespace
	if ns, name, found := strings.Cut(app, "_"); found {
		appNamespace, app = ns, name
	}
	if len(validation.IsDNS1123Subdomain(app)) > 0 ||
		len(validation.IsDNS1123Label(appNamespace)) > 0 {
		return "", "", false
	}
	return appNamespace, app, true
}

// baseURL returns the address of the Argo CD UI, from the config or from
// argocd-cm.
func (r *Resolver) baseURL(ctx context.Context) (*url.URL, error) {
	raw := r.url
	if len(raw) == 0 {
		cm, err := r.client.CoreV1().ConfigMaps(r.namespace).Get(
			ctx, configMapName, metav1.GetOptions{})
		if err != nil {
			return nil, err
		}
		raw = cm.Data["url"]
		if len(raw) == 0 {
			return nil, fmt.Errorf("%s/%s has no url", r.namespace, configMapName)
		}
	}

	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, fmt.Errorf("invalid Argo CD url: %w", err)
	}
	if (u.Scheme != "https" && u.Scheme != "http") || len(u.Host) == 0 {
		return nil, errors.New("invalid Argo CD url: not an http(s) address")
	}
	return u, nil
}

// appURL returns the address of the application page in the Argo CD UI.
func appURL(base *url.URL, appNamespace, app string) string {
	u := url.URL{
		Scheme: base.Scheme,
		Host:   base.Host,
		Path: strings.TrimRight(base.Path, "/") +
			"/applications/" + appNamespace + "/" + app,
	}
	return u.String()
}

// groupOf returns the API group of an apiVersion such as "apps/v1".
func groupOf(apiVersion string) string {
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return ""
	}
	return gv.Group
}

// logf logs expected errors, such as a deleted workload or a cluster
// without Argo CD, at debug level, and other errors as warnings.
func logf(err error) func(string, ...interface{}) {
	if apierrors.IsNotFound(err) {
		return logrus.Debugf
	}
	return logrus.Warnf
}
