/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP INSTALL SECRETS

 1. Role:
    - Gives a new installation its own random passwords and keys instead of the development values kept in Git.
 2. Invariants:
    - A secret already in the cluster is left exactly as it is: replacing it would lock the platform out of its own data.
    - Names such as the database and user stay. Zero inline comments below this header.
*/
package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

const secretBytes = 32

var secretField = regexp.MustCompile(`PASSWORD|SECRET|KEY|TOKEN`)

func secretExists(name string) (bool, error) {
	out, err := kubectlContextCmd("get", "secret", name, "-n", platformNamespace, "--ignore-not-found", "-o", "name").Output()
	if err != nil {
		return false, fmt.Errorf("look up secret %s: %w", name, err)
	}
	return strings.TrimSpace(string(out)) != "", nil
}

func prepareObjects(objects []map[string]any, drop map[string]bool, exists func(string) (bool, error)) ([]map[string]any, error) {
	var kept []map[string]any
	for _, object := range objects {
		if drop[objectKey(object)] {
			continue
		}
		if object["kind"] == "Secret" {
			metadata, _ := object["metadata"].(map[string]any)
			name, _ := metadata["name"].(string)
			present, err := exists(name)
			if err != nil {
				return nil, err
			}
			if present {
				continue
			}
			if err := randomiseSecret(object); err != nil {
				return nil, err
			}
		}
		kept = append(kept, object)
	}
	return kept, nil
}

func randomiseSecret(object map[string]any) error {
	for _, section := range []string{"data", "stringData"} {
		values, _ := object[section].(map[string]any)
		for key, value := range values {
			if !secretField.MatchString(key) {
				continue
			}
			text, _ := value.(string)
			if section == "data" {
				decoded, err := base64.StdEncoding.DecodeString(text)
				if err != nil {
					return fmt.Errorf("read secret field %s: %w", key, err)
				}
				text = string(decoded)
			}
			fresh, err := freshValue(key, text)
			if err != nil {
				return err
			}
			if section == "data" {
				fresh = base64.StdEncoding.EncodeToString([]byte(fresh))
			}
			values[key] = fresh
		}
	}
	return nil
}

// Webhook tokens are a comma list of tenant:token pairs, so the tenant names stay.
func freshValue(key, old string) (string, error) {
	if !strings.HasSuffix(key, "_TOKENS") {
		return randomHex()
	}
	pairs := strings.Split(old, ",")
	for i, pair := range pairs {
		tenant, _, _ := strings.Cut(pair, ":")
		token, err := randomHex()
		if err != nil {
			return "", err
		}
		pairs[i] = tenant + ":" + token
	}
	return strings.Join(pairs, ","), nil
}

func randomHex() (string, error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate secret: %w", err)
	}
	return hex.EncodeToString(raw), nil
}
