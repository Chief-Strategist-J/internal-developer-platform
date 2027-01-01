/*
ALGORITHM & ARCHITECTURE BLUEPRINT: Mesh SCHEMA

  - Anti-corruption layer: validates names and the opaque service id (namespace and name).
  - Decoded parts are DNS labels, so they are safe inside label selectors and PromQL.
*/
package contracts

import (
	"encoding/base64"
	"regexp"
	"strings"

	sharedErrors "internal-developer-platform/src/shared/errors"
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

type ServiceRef struct {
	Namespace string
	Name      string
}

func ValidateName(field, value string) error {
	if !dnsLabel.MatchString(value) {
		return sharedErrors.NewValidationError(field + " must be a DNS label of at most 63 characters").At(field)
	}
	return nil
}

func EncodeServiceID(namespace, name string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(namespace + "/" + name))
}

func DecodeServiceID(id string) (ServiceRef, error) {
	raw, err := base64.RawURLEncoding.DecodeString(id)
	namespace, name, found := strings.Cut(string(raw), "/")
	if err != nil || !found || !dnsLabel.MatchString(namespace) || !dnsLabel.MatchString(name) {
		return ServiceRef{}, sharedErrors.NewNotFoundError("service not found")
	}
	return ServiceRef{Namespace: namespace, Name: name}, nil
}
