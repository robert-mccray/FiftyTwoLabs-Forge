package infrastructure

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/catalog"
)

const (
	planVersion     = "forge.deploy-plan/v1"
	lifetime        = time.Hour
	namespacePrefix = "forge-"
	port            = 8080 // the approved sample listens here
)

var (
	digest = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Kubernetes names allow 63 characters, including the namespace prefix, and
	// must not end in a hyphen. Service IDs are a little less strict.
	resourceName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,55}[a-z0-9])?$`)
)

type object = map[string]any

// Plan lists everything a deployment would create. It is a proposal: nothing
// has been approved or applied.
type Plan struct {
	Version     string   `json:"version"`
	Service     string   `json:"service"`
	Environment string   `json:"environment"`
	Target      Target   `json:"target"`
	Fingerprint string   `json:"template_sha256"`
	Created     string   `json:"created"`
	Expires     string   `json:"expires"`
	Resources   []object `json:"resources"`
}

// NewPlan builds the fixed resources for a service whose project matched the
// approved template.
func NewPlan(service, fingerprint string, target Target, now time.Time) (Plan, error) {
	if !catalog.ValidID(service) || !digest.MatchString(fingerprint) || target.Context != Context || !localServer(target.Server) {
		return Plan{}, errors.New("invalid plan input")
	}
	if !resourceName.MatchString(service) {
		return Plan{}, errors.New("service ID cannot be used in Kubernetes: it is over 57 characters or ends in a hyphen")
	}
	now = now.UTC().Truncate(time.Second)
	return Plan{
		Version:     planVersion,
		Service:     service,
		Environment: "local",
		Target:      target,
		Fingerprint: fingerprint,
		Created:     now.Format(time.RFC3339),
		Expires:     now.Add(lifetime).Format(time.RFC3339),
		Resources:   resources(service, fingerprint),
	}, nil
}

// ID is the SHA-256 of the plan's compact JSON, so any change gives another ID.
func (p Plan) ID() (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func resources(service, fingerprint string) []object {
	namespace := namespacePrefix + service
	selector := object{"app.kubernetes.io/name": service}
	labels := func(extra object) object {
		all := object{"app.kubernetes.io/name": service, "app.kubernetes.io/managed-by": "forge"}
		for key, value := range extra {
			all[key] = value
		}
		return all
	}
	probe := object{"httpGet": object{"path": "/health", "port": "http"}, "periodSeconds": 10, "timeoutSeconds": 3}
	container := object{
		"name": "service",
		// The tag names the approved template. The image is never pulled.
		"image":           "forge.local/sample-http-service:" + fingerprint,
		"imagePullPolicy": "Never",
		"ports":           []object{{"name": "http", "containerPort": port}},
		"readinessProbe":  probe,
		"livenessProbe":   probe,
		"resources": object{
			"requests": object{"cpu": "50m", "memory": "64Mi"},
			"limits":   object{"cpu": "250m", "memory": "128Mi"},
		},
		"securityContext": object{
			"allowPrivilegeEscalation": false,
			"readOnlyRootFilesystem":   true,
			"capabilities":             object{"drop": []string{"ALL"}},
		},
	}
	pod := object{
		"automountServiceAccountToken": false,
		"enableServiceLinks":           false,
		"securityContext": object{
			"runAsNonRoot":   true,
			"runAsUser":      10001,
			"runAsGroup":     10001,
			"seccompProfile": object{"type": "RuntimeDefault"},
		},
		"containers": []object{container},
	}
	return []object{
		{
			"apiVersion": "v1",
			"kind":       "Namespace",
			// The cluster itself then refuses pods that ask for more.
			"metadata": object{"name": namespace, "labels": labels(object{"pod-security.kubernetes.io/enforce": "restricted"})},
		},
		{
			"apiVersion": "apps/v1",
			"kind":       "Deployment",
			"metadata":   object{"name": service, "namespace": namespace, "labels": labels(nil)},
			"spec": object{
				"replicas": 1,
				"selector": object{"matchLabels": selector},
				"template": object{"metadata": object{"labels": labels(nil)}, "spec": pod},
			},
		},
		{
			"apiVersion": "v1",
			"kind":       "Service",
			"metadata":   object{"name": service, "namespace": namespace, "labels": labels(nil)},
			"spec": object{
				"type":     "ClusterIP",
				"selector": selector,
				"ports":    []object{{"name": "http", "port": 80, "targetPort": "http"}},
			},
		},
	}
}
