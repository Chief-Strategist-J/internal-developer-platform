package rules

import (
	"bytes"
	"encoding/json"
)

func (r *Redactor) RedactJSON(raw []byte) ([]byte, Result, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, Result{}, err
	}
	res := r.Redact(v)
	out, err := json.Marshal(res.Payload)
	if err != nil {
		return nil, Result{}, err
	}
	return out, res, nil
}
