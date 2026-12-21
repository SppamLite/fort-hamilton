package project

import (
	"maps"
	"slices"
)

// ServiceReview pairs the original image reference with its inspected SHA-256
// ID and digest (hex without prefixes) and the service's managed secrets.
type ServiceReview struct {
	Name, Image, ImageID, Digest string
	Secrets                      []SecretReview
}

// Review returns a detached snapshot sorted by service name. Secret mappings
// retain their order in each service's Compose secrets list.
func (p *LaunchPlan) Review() []ServiceReview {
	services := make([]ServiceReview, 0, len(p.config.services))
	for _, name := range slices.Sorted(maps.Keys(p.config.services)) {
		plan := p.config.services[name]
		image := p.images[plan.image]
		services = append(services, ServiceReview{
			Name: name, Image: plan.image, ImageID: image.id, Digest: image.digest,
			Secrets: slices.Clone(plan.secrets),
		})
	}
	return services
}
