package servicecatalog

import "time"

type NetworkDomain struct {
	ID                string              `json:"id"`
	AppID             string              `json:"appId,omitempty"`
	Hostname          string              `json:"hostname"`
	Environment       string              `json:"environment"`
	TargetPort        int                 `json:"targetPort"`
	Status            string              `json:"status"`
	DNSProvider       string              `json:"dnsProvider,omitempty"`
	DNSZoneRef        string              `json:"dnsZoneRef,omitempty"`
	CloudConnectionID string              `json:"cloudConnectionId,omitempty"`
	GatewayID         string              `json:"gatewayId,omitempty"`
	Primary           bool                `json:"primary"`
	RedirectToHTTPS   bool                `json:"redirectToHttps"`
	Verification      *DomainVerification `json:"verification,omitempty"`
	Version           int64               `json:"version"`
	CreatedAt         time.Time           `json:"createdAt"`
	UpdatedAt         time.Time           `json:"updatedAt"`
}

type CreateNetworkDomainRequest struct {
	Hostname          string `json:"hostname"`
	Environment       string `json:"environment"`
	TargetPort        int    `json:"targetPort"`
	DNSProvider       string `json:"dnsProvider"`
	DNSZoneRef        string `json:"dnsZoneRef"`
	CloudConnectionID string `json:"cloudConnectionId,omitempty"`
	AppID             string `json:"appId,omitempty"`
	Primary           *bool  `json:"primary,omitempty"`
	RedirectToHTTPS   *bool  `json:"redirectToHttps,omitempty"`
}

type UpdateNetworkDomainRequest struct {
	TargetPort        *int    `json:"targetPort,omitempty"`
	DNSProvider       *string `json:"dnsProvider,omitempty"`
	DNSZoneRef        *string `json:"dnsZoneRef,omitempty"`
	CloudConnectionID *string `json:"cloudConnectionId,omitempty"`
	Primary           *bool   `json:"primary,omitempty"`
	RedirectToHTTPS   *bool   `json:"redirectToHttps,omitempty"`
}

type DNSRecord struct {
	ID        string   `json:"id"`
	DomainID  string   `json:"domainId"`
	Type      string   `json:"type"`
	Name      string   `json:"name"`
	TTL       int      `json:"ttl"`
	Values    []string `json:"values"`
	Ownership string   `json:"ownership"`
	State     string   `json:"state"`
	Version   int64    `json:"version"`
}

type CreateDNSRecordRequest struct {
	Type   string   `json:"type"`
	Name   string   `json:"name"`
	TTL    int      `json:"ttl"`
	Values []string `json:"values"`
}

type UpdateDNSRecordRequest struct {
	TTL    *int     `json:"ttl,omitempty"`
	Values []string `json:"values,omitempty"`
}

type AttachDomainGatewayRequest struct {
	GatewayID string `json:"gatewayId"`
}

type CertificateStatusView struct {
	DomainID       string     `json:"domainId"`
	Status         string     `json:"status"`
	NotAfter       *time.Time `json:"notAfter,omitempty"`
	FailureMessage string     `json:"failureMessage,omitempty"`
}
