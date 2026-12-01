package event

// Event used to represent info needed by providers to send messages
type Event struct {
	PodName       string
	ContainerName string
	Namespace     string
	Reason        string
	Events        string
	Logs          string
	Labels        map[string]string

	// ArgoCDApp and ArgoCDURL name and link to the Argo CD application
	// that manages the crashed workload. Both are empty when there is none.
	ArgoCDApp string
	ArgoCDURL string
}
