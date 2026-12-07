package certificates

import (
	"fmt"
	"strings"
	"time"

	"internal-developer-platform/src/shared/errors"
)

type resolvedCertificateParams struct {
	issuerKind  IssuerKind
	keyAlgo     KeyAlgorithm
	keySize     int
	duration    time.Duration
	renewBefore time.Duration
	dnsList     string
}

func GenerateCertificateYAML(spec CertificateSpec) (string, error) {
	if err := validateCertificateSpec(spec); err != nil {
		return "", err
	}
	params := resolveCertificateParams(spec)

	return fmt.Sprintf(`apiVersion: %s
kind: Certificate
metadata:
  name: %s
  namespace: %s
spec:
  secretName: %s
  duration: %dh
  renewBefore: %dh
  dnsNames:
%s  issuerRef:
    name: %s
    kind: %s
    group: %s
  privateKey:
    algorithm: %s
    size: %d
`,
		CertManagerAPIVersion, spec.Name, spec.Namespace, spec.SecretName,
		int(params.duration.Hours()), int(params.renewBefore.Hours()), params.dnsList,
		spec.IssuerName, params.issuerKind, CertManagerGroup, params.keyAlgo, params.keySize,
	), nil
}

func validateCertificateSpec(spec CertificateSpec) error {
	if spec.Name == "" || spec.Namespace == "" || spec.SecretName == "" {
		return errors.NewValidationError("name, namespace, and secretName are required")
	}
	if len(spec.DNSNames) == 0 {
		return errors.NewValidationError("at least one DNS name is required")
	}
	if spec.IssuerName == "" {
		return errors.NewValidationError("issuerName is required")
	}
	return nil
}

func resolveCertificateParams(spec CertificateSpec) resolvedCertificateParams {
	issuerKind := spec.IssuerKind
	if issuerKind == "" {
		issuerKind = IssuerKindCluster
	}
	keyAlgo, keySize := resolveKeyParams(spec.KeyAlgorithm, spec.KeySize)
	duration := spec.Duration
	if duration <= 0 {
		duration = DefaultCertDuration
	}
	renewBefore := spec.RenewBefore
	if renewBefore <= 0 {
		renewBefore = DefaultRenewBefore
	}
	return resolvedCertificateParams{
		issuerKind:  issuerKind,
		keyAlgo:     keyAlgo,
		keySize:     keySize,
		duration:    duration,
		renewBefore: renewBefore,
		dnsList:     formatDNSNames(spec.DNSNames),
	}
}

func resolveKeyParams(keyAlgo KeyAlgorithm, keySize int) (KeyAlgorithm, int) {
	if keyAlgo == "" {
		keyAlgo = KeyAlgorithmECDSA
	}
	if keySize == 0 {
		if keyAlgo == KeyAlgorithmECDSA {
			return keyAlgo, DefaultECDSASize
		}
		return keyAlgo, DefaultRSASize
	}
	return keyAlgo, keySize
}

func formatDNSNames(names []string) string {
	var dnsList strings.Builder
	for _, dns := range names {
		dnsList.WriteString(fmt.Sprintf("    - %s\n", dns))
	}
	return dnsList.String()
}

func GenerateIssuerYAML(spec IssuerSpec) (string, error) {
	if spec.Name == "" || spec.Namespace == "" {
		return "", errors.NewValidationError("name and namespace are required")
	}

	if spec.Type == IssuerTypeACME {
		return generateACMEIssuerYAML(spec)
	}
	if spec.Type == IssuerTypeCA {
		return generateCAIssuerYAML(spec)
	}

	return "", errors.NewValidationError("unsupported issuer type: " + string(spec.Type))
}

func generateACMEIssuerYAML(spec IssuerSpec) (string, error) {
	if spec.ServerURL == "" || spec.Email == "" {
		return "", errors.NewValidationError("serverURL and email are required for ACME issuer")
	}
	return fmt.Sprintf(`apiVersion: %s
kind: Issuer
metadata:
  name: %s
  namespace: %s
spec:
  acme:
    server: %s
    email: %s
    privateKeySecretRef:
      name: %s-acme-account-key
    solvers:
      - http01:
          ingress:
            class: %s
`,
		CertManagerAPIVersion, spec.Name, spec.Namespace, spec.ServerURL, spec.Email, spec.Name, DefaultIngressClass,
	), nil
}

func generateCAIssuerYAML(spec IssuerSpec) (string, error) {
	if spec.CAServerSecretName == "" {
		return "", errors.NewValidationError("caServerSecretName is required for CA issuer")
	}
	return fmt.Sprintf(`apiVersion: %s
kind: Issuer
metadata:
  name: %s
  namespace: %s
spec:
  ca:
    secretName: %s
`,
		CertManagerAPIVersion, spec.Name, spec.Namespace, spec.CAServerSecretName,
	), nil
}
