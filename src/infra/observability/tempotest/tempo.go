/*
ALGORITHM & ARCHITECTURE BLUEPRINT: TRACE READ-BACK FOR END-TO-END TESTS (OB-90)

 1. Role:
    - Reads an exported trace back from the real trace store and returns its spans.
 2. Invariants:
    - A test without the real backends is skipped, never passed against a stand-in.
    - Zero inline comments below this header.
*/
package tempotest

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

const pollInterval = time.Second

type keyValue struct {
	Key   string
	Value struct {
		StringValue string
		IntValue    any
	}
}

type Span struct {
	ID, ParentID, Name, Kind string
	Attrs, Resource          map[string]string
	Exceptions               []map[string]string
	Links                    int
}

type payload struct {
	Batches []struct {
		Resource   struct{ Attributes []keyValue }
		ScopeSpans []struct {
			Spans []struct {
				SpanID, ParentSpanID, Name, Kind string
				Attributes                       []keyValue
				Events                           []struct {
					Name       string
					Attributes []keyValue
				}
				Links []struct{ TraceID string }
			}
		}
	}
}

func Env(t *testing.T, lookup func(string) string, names ...string) []string {
	t.Helper()
	values := make([]string, len(names))
	for i, name := range names {
		if values[i] = lookup(name); values[i] == "" {
			t.Skipf("%s not set", name)
		}
	}
	return values
}

func attrs(kvs []keyValue) map[string]string {
	out := map[string]string{}
	for _, kv := range kvs {
		out[kv.Key] = kv.Value.StringValue
		if kv.Value.IntValue != nil {
			raw, _ := json.Marshal(kv.Value.IntValue)
			var n json.Number
			_ = json.Unmarshal(raw, &n)
			out[kv.Key] = n.String()
		}
	}
	return out
}

func hexID(encoded string) string {
	raw, _ := base64.StdEncoding.DecodeString(encoded)
	return hex.EncodeToString(raw)
}

func (p payload) spans() (out []Span) {
	for _, batch := range p.Batches {
		for _, scope := range batch.ScopeSpans {
			for _, s := range scope.Spans {
				span := Span{ID: hexID(s.SpanID), ParentID: hexID(s.ParentSpanID), Name: s.Name, Kind: s.Kind,
					Attrs: attrs(s.Attributes), Resource: attrs(batch.Resource.Attributes), Links: len(s.Links)}
				for _, e := range s.Events {
					if e.Name == "exception" {
						span.Exceptions = append(span.Exceptions, attrs(e.Attributes))
					}
				}
				out = append(out, span)
			}
		}
	}
	return out
}

// Trace polls until every named span is stored, or fails shortly before the test deadline.
func Trace(t *testing.T, tempoURL, traceID string, names ...string) map[string]Span {
	t.Helper()
	deadline, ok := t.Deadline()
	for {
		found := map[string]Span{}
		res, err := http.Get(tempoURL + "/api/traces/" + traceID)
		if err == nil {
			var p payload
			if res.StatusCode == http.StatusOK && json.NewDecoder(res.Body).Decode(&p) == nil {
				for _, s := range p.spans() {
					found[s.Name] = s
				}
			}
			_ = res.Body.Close()
		}
		missing := ""
		for _, name := range names {
			if _, stored := found[name]; !stored {
				missing = name
			}
		}
		if missing == "" {
			return found
		}
		if ok && time.Until(deadline) < 2*pollInterval {
			t.Fatalf("trace %s is missing span %q; stored: %d spans, err: %v", traceID, missing, len(found), err)
		}
		time.Sleep(pollInterval)
	}
}
