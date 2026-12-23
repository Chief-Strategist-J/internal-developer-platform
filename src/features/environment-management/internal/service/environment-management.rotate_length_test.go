package service

import (
	"testing"

	"internal-developer-platform/src/features/environment-management/internal/contracts"
)

func TestRotateRefusesSecretLengthOutsideTheLimits(t *testing.T) {
	s := &EnvironmentRegistryService{appEnvParams: contracts.AppEnvParams{SecretGenMinLen: 16, SecretGenMaxLen: 256}}
	for length, ok := range map[int]bool{0: true, 16: true, 256: true, 15: false, 257: false, 1 << 40: false, -1: false} {
		req := contracts.RotateSecretsRequest{Keys: []string{"K"}, Generate: &contracts.SecretGenSpec{Length: length}}
		if err := s.validateRotateRequest(req); (err == nil) != ok {
			t.Errorf("length %d: err=%v", length, err)
		}
	}
}
