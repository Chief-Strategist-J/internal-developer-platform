package dns

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	route53Namespace = "https://route53.amazonaws.com/doc/2013-04-01/"
	route53ZonePath  = "/2013-04-01/hostedzone/"
	sigAlgorithm     = "AWS4-HMAC-SHA256"
	sigService       = "route53"
	sigRegion        = "us-east-1"
	sigTerminator    = "aws4_request"
	sigSignedHeaders = "host;x-amz-date;x-amz-security-token"
	sigDateLayout    = "20060102T150405Z"
	sigDayLayout     = "20060102"
	Route53Upsert    = "UPSERT"
	Route53Delete    = "DELETE"
)

type Route53 struct {
	transport
	now func() time.Time
}

func NewRoute53(s Settings) *Route53 { return &Route53{transport: newTransport(s), now: time.Now} }

type r53Set struct {
	Name    string   `xml:"Name"`
	Type    string   `xml:"Type"`
	TTL     int      `xml:"TTL"`
	Records []string `xml:"ResourceRecords>ResourceRecord>Value"`
}

type r53Change struct {
	XMLName xml.Name `xml:"ChangeResourceRecordSetsRequest"`
	Xmlns   string   `xml:"xmlns,attr"`
	Action  string   `xml:"ChangeBatch>Changes>Change>Action"`
	Set     r53Set   `xml:"ChangeBatch>Changes>Change>ResourceRecordSet"`
}

type r53List struct {
	Sets []r53Set `xml:"ResourceRecordSets>ResourceRecordSet"`
}

func (c *Route53) List(ctx context.Context, cred Credential, zone, name string) ([]Record, error) {
	query := url.Values{"name": {fqdn(name)}}
	raw, err := c.call(ctx, cred, http.MethodGet, route53ZonePath+url.PathEscape(zone)+"/rrset?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var out r53List
	if xml.Unmarshal(raw, &out) != nil {
		return nil, ErrUnavailable
	}
	records := []Record{}
	for _, set := range out.Sets {
		if strings.EqualFold(bare(set.Name), name) {
			records = append(records, Record{Name: name, Type: set.Type, TTL: set.TTL, Values: decodeValues(set.Type, set.Records)})
		}
	}
	return records, nil
}

func (c *Route53) Change(ctx context.Context, cred Credential, zone, action string, rec Record) error {
	body, err := xml.Marshal(r53Change{Xmlns: route53Namespace, Action: action, Set: r53Set{
		Name: fqdn(rec.Name), Type: rec.Type, TTL: rec.TTL, Records: encodeValues(rec.Type, rec.Values),
	}})
	if err != nil {
		return err
	}
	_, err = c.call(ctx, cred, http.MethodPost, route53ZonePath+url.PathEscape(zone)+"/rrset", body)
	return err
}

func (c *Route53) call(ctx context.Context, cred Credential, method, path string, body []byte) ([]byte, error) {
	if cred.AccessKey == "" || cred.SecretKey == "" || cred.Token == "" {
		return nil, ErrUnavailable
	}
	return c.do(ctx, true, func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.settings.BaseURL+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		signRoute53(req, cred, body, c.now().UTC())
		return req, nil
	})
}

func signRoute53(req *http.Request, cred Credential, body []byte, at time.Time) {
	date, day := at.Format(sigDateLayout), at.Format(sigDayLayout)
	req.Header.Set("x-amz-date", date)
	req.Header.Set("x-amz-security-token", cred.Token)
	canonical := strings.Join([]string{
		req.Method, req.URL.EscapedPath(), req.URL.RawQuery,
		"host:" + req.URL.Host, "x-amz-date:" + date, "x-amz-security-token:" + cred.Token, "",
		sigSignedHeaders, hashHex(body),
	}, "\n")
	scope := strings.Join([]string{day, sigRegion, sigService, sigTerminator}, "/")
	key := []byte("AWS4" + cred.SecretKey)
	for _, part := range []string{day, sigRegion, sigService, sigTerminator} {
		key = mac(key, part)
	}
	signature := hex.EncodeToString(mac(key, strings.Join([]string{sigAlgorithm, date, scope, hashHex([]byte(canonical))}, "\n")))
	req.Header.Set("Authorization", sigAlgorithm+" Credential="+cred.AccessKey+"/"+scope+", SignedHeaders="+sigSignedHeaders+", Signature="+signature)
}

func hashHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func mac(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(data))
	return h.Sum(nil)
}
