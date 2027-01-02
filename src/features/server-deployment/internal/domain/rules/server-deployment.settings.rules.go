/*
ALGORITHM & ARCHITECTURE BLUEPRINT: SERVER DEPLOYMENT TENANT SETTINGS RULES (V.3 role 05)

 1. Role:
    - Validates tenant overrides and lays them over the platform defaults.
*/
package rules

import (
	"cmp"
	"math"
	"net/mail"
	"net/url"
	"regexp"
	"time"

	"internal-developer-platform/src/features/server-deployment/internal/contracts"
)

const (
	minUnprivilegedPort = 1024
	// The longest window a time.Duration can hold.
	maxWindowDays = int(math.MaxInt64 / (24 * time.Hour))
)

var imageRefPattern = regexp.MustCompile(`^[a-z0-9][A-Za-z0-9._/:@-]{0,254}$`)

func Settings(o contracts.SettingOverrides) error {
	if o.ACMEDirectoryURL != "" {
		if u, err := url.Parse(o.ACMEDirectoryURL); err != nil || u.Scheme != "https" || u.Host == "" {
			return invalid("acme_directory_url", "must be an https URL")
		}
	}
	if o.ACMEEmail != "" {
		if a, err := mail.ParseAddress(o.ACMEEmail); err != nil || a.Address != o.ACMEEmail || o.ACMEEmail[0] == '-' {
			return invalid("acme_email", "must be an e-mail address")
		}
	}
	switch {
	case o.ACMEHTTPPort != 0 && (o.ACMEHTTPPort < minUnprivilegedPort || !validPort(o.ACMEHTTPPort)):
		return invalid("acme_http_port", "must be between 1024 and 65535")
	case o.TraefikImage != "" && !imageRefPattern.MatchString(o.TraefikImage):
		return invalid("traefik_image", "must be an image reference such as traefik:v3")
	case o.CertAlertWindowDays < 0 || o.CertAlertWindowDays > maxWindowDays:
		return invalid("cert_alert_window_days", "must be a positive number of days")
	case o.LogRetentionHours < 0 || o.LogRetentionHours > maxWindowDays:
		return invalid("log_retention_hours", "must be a positive number of hours")
	}
	return nil
}

// MergeSettings keeps every stored override the request leaves empty.
func MergeSettings(stored, next contracts.SettingOverrides) contracts.SettingOverrides {
	return contracts.SettingOverrides{
		ACMEDirectoryURL:    cmp.Or(next.ACMEDirectoryURL, stored.ACMEDirectoryURL),
		ACMEEmail:           cmp.Or(next.ACMEEmail, stored.ACMEEmail),
		ACMEHTTPPort:        cmp.Or(next.ACMEHTTPPort, stored.ACMEHTTPPort),
		TraefikImage:        cmp.Or(next.TraefikImage, stored.TraefikImage),
		CertAlertWindowDays: cmp.Or(next.CertAlertWindowDays, stored.CertAlertWindowDays),
		LogRetentionHours:   cmp.Or(next.LogRetentionHours, stored.LogRetentionHours),
	}
}

func ApplySettings(cfg contracts.Config, o contracts.SettingOverrides) contracts.Config {
	cfg.ACMEDirectoryURL = cmp.Or(o.ACMEDirectoryURL, cfg.ACMEDirectoryURL)
	cfg.ACMEEmail = cmp.Or(o.ACMEEmail, cfg.ACMEEmail)
	cfg.ACMEHTTPPort = cmp.Or(o.ACMEHTTPPort, cfg.ACMEHTTPPort)
	cfg.TraefikImage = cmp.Or(o.TraefikImage, cfg.TraefikImage)
	cfg.CertAlertWindowDays = cmp.Or(o.CertAlertWindowDays, cfg.CertAlertWindowDays)
	cfg.LogRetentionHours = cmp.Or(o.LogRetentionHours, cfg.LogRetentionHours)
	return cfg
}
