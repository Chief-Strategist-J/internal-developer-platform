package dns

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

type CloudDNS struct{ transport }

func NewCloudDNS(s Settings) *CloudDNS { return &CloudDNS{transport: newTransport(s)} }

type cloudSet struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	TTL     int      `json:"ttl"`
	RRDatas []string `json:"rrdatas"`
}

type cloudList struct {
	RRSets []cloudSet `json:"rrsets"`
}

type cloudCall struct {
	method string
	path   string
	body   any
}

func setPath(rec Record) string {
	return "/" + url.PathEscape(fqdn(rec.Name)) + "/" + url.PathEscape(rec.Type)
}

func (c *CloudDNS) List(ctx context.Context, cred Credential, zone, name string) ([]Record, error) {
	query := url.Values{"name": {fqdn(name)}}
	raw, err := c.call(ctx, cred, zone, cloudCall{method: http.MethodGet, path: "?" + query.Encode()})
	if err != nil {
		return nil, err
	}
	var out cloudList
	if json.Unmarshal(raw, &out) != nil {
		return nil, ErrUnavailable
	}
	records := []Record{}
	for _, set := range out.RRSets {
		records = append(records, Record{Name: bare(set.Name), Type: set.Type, TTL: set.TTL, Values: decodeValues(set.Type, set.RRDatas)})
	}
	return records, nil
}

func (c *CloudDNS) Create(ctx context.Context, cred Credential, zone string, rec Record) error {
	_, err := c.call(ctx, cred, zone, cloudCall{method: http.MethodPost, body: toCloudSet(rec)})
	return err
}

func (c *CloudDNS) Patch(ctx context.Context, cred Credential, zone string, rec Record) error {
	_, err := c.call(ctx, cred, zone, cloudCall{method: http.MethodPatch, path: setPath(rec), body: toCloudSet(rec)})
	return err
}

func (c *CloudDNS) Delete(ctx context.Context, cred Credential, zone string, rec Record) error {
	_, err := c.call(ctx, cred, zone, cloudCall{method: http.MethodDelete, path: setPath(rec)})
	return err
}

func toCloudSet(rec Record) cloudSet {
	return cloudSet{Name: fqdn(rec.Name), Type: rec.Type, TTL: rec.TTL, RRDatas: encodeValues(rec.Type, rec.Values)}
}

func (c *CloudDNS) call(ctx context.Context, cred Credential, zone string, in cloudCall) ([]byte, error) {
	if cred.Token == "" || cred.ProjectID == "" {
		return nil, ErrUnavailable
	}
	var body []byte
	if in.body != nil {
		raw, err := json.Marshal(in.body)
		if err != nil {
			return nil, err
		}
		body = raw
	}
	target := c.settings.BaseURL + "/dns/v1/projects/" + url.PathEscape(cred.ProjectID) + "/managedZones/" + url.PathEscape(zone) + "/rrsets" + in.path
	return c.do(ctx, cred, in.method == http.MethodGet, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, in.method, target, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+cred.Token)
		req.Header.Set("Content-Type", "application/json")
		return req, nil
	})
}
