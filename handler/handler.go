package handler

import (
	"github.com/abahmed/kwatch/alertmanager"
	"github.com/abahmed/kwatch/argocd"
	"github.com/abahmed/kwatch/config"
	"github.com/abahmed/kwatch/event"
	"github.com/abahmed/kwatch/filter"
	"github.com/abahmed/kwatch/storage"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
)

type Handler interface {
	ProcessPod(evType string, obj runtime.Object)
	ProcessNode(evType string, obj runtime.Object)
}

type handler struct {
	kclient          kubernetes.Interface
	config           *config.Config
	memory           storage.Storage
	podFilters       []filter.Filter
	containerFilters []filter.Filter
	alertManager     *alertmanager.AlertManager
	argocd           *argocd.Resolver
}

func NewHandler(
	cli kubernetes.Interface,
	cfg *config.Config,
	mem storage.Storage,
	alertManager *alertmanager.AlertManager) Handler {
	// Order is important
	podFilters := []filter.Filter{
		filter.NamespaceFilter{},
		filter.PodNameFilter{},
		filter.PodStatusFilter{},
		filter.PodEventsFilter{},
		filter.PodOwnersFilter{},
	}

	containersFilters := []filter.Filter{
		filter.NamespaceFilter{},
		filter.PodNameFilter{},
		filter.ContainerNameFilter{},
		filter.ContainerRestartsFilter{},
		filter.ContainerStateFilter{},
		filter.ContainerKillingFilter{},
		filter.ContainerReasonsFilter{},
		filter.ContainerLogsFilter{},
		filter.PodOwnersFilter{},
	}

	return &handler{
		kclient:          cli,
		config:           cfg,
		podFilters:       podFilters,
		containerFilters: containersFilters,
		memory:           mem,
		alertManager:     alertManager,
		argocd:           argocd.NewResolver(cli, cfg.ArgoCD),
	}
}

// notify sends ev, with a link to the Argo CD application that manages the
// pod's workload when there is one
func (h *handler) notify(ctx *filter.Context, ev event.Event) {
	if link := h.argocd.Find(ctx.Pod.Namespace, ctx.Owner); link != nil {
		ev.ArgoCDApp = link.App
		ev.ArgoCDURL = link.URL
	}
	h.alertManager.NotifyEvent(ev)
}
