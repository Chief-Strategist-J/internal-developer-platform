/*
ALGORITHM & ARCHITECTURE BLUEPRINT: IDP CLI CLUSTER-MANAGEMENT COMMANDS

 1. Role:
    - Runs `idp <resource> <action> [positional...] [flags]` for the cluster-management API (see cluster_commands.spec.go).
    - Authenticates like `idp deploy` (fetchAuthToken), sends the contract headers, prints data or the problem details with trace/request ids.
 2. Invariants:
    - Idempotency-Key is sent on every write the contract requires it for; If-Match only where the contract declares it.
    - Secret values are never printed: data, stringData and binaryData are redacted in every secret response.
    - Zero inline comments below this header.
*/
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"internal-developer-platform/src/infra/clients/resilience"
	"internal-developer-platform/src/infra/config"
	"internal-developer-platform/src/infra/observability/instrument"
	"internal-developer-platform/src/shared/constants"
)

const (
	flagTenant         = "tenant"
	flagJSON           = "json"
	flagBody           = "body"
	flagIdempotencyKey = "idempotency-key"
	flagIfMatch        = "if-match"
	flagDryRun         = "dry-run"
	flagIfNoneMatch    = "if-none-match"
	headerIfNoneMatch  = "If-None-Match"
	queryDryRun        = "dryRun"
	boolTrue           = "true"
	stdinMarker        = "-"
	filePrefix         = "@"
	redactedValue      = "<redacted>"
	envelopeSuccessKey = "success"
	envelopeDataKey    = "data"
	envelopeMetaKey    = "meta"
	metaPageKey        = "page"
	metaCorrelationKey = "correlationId"
	pageNextCursorKey  = "nextCursor"
	pageHasMoreKey     = "hasMore"
	pagePartialKey     = "partial"
	pageWarningsKey    = "warnings"
	logLinesKey        = "lines"
	infoPage           = "[INFO] page: next-cursor=%s has-more=%t partial=%t\n"
	infoWarning        = "[WARN] %s\n"
	infoNotModified    = "[SUCCESS] HTTP %d not modified (cached representation is current)%s\n"
	infoPosture        = "[INFO] posture: cluster=%v compliant=%v drift-count=%v failed-controls=%s\n"
	infoCluster        = "[INFO] cluster: id=%v status=%v version=%v\n"
	metaRequestIDKey   = "requestId"
	metaTraceIDKey     = "traceId"
	spanClusterHTTP    = "idp-cli.http.cluster_api"
	clusterHTTPTimeout = 60 * time.Second
	maxRawErrorBytes   = 512
	idempotencyFormat  = "idp-%s-%s-%d"
	pathParamPattern   = `\{([A-Za-z]+)\}`

	errActionRequired  = "usage: idp %s <action> (see 'idp help %s')"
	errActionUnknown   = "unknown action %q for 'idp %s' (see 'idp help %s')"
	errUsage           = "usage: %s"
	errUnexpectedArg   = "unexpected argument %q; flags must follow the positional arguments (usage: %s)"
	errIfMatchRequired = "--if-match is required for this command (contract: If-Match header; read the resource ETag first)"
	errBodyInvalid     = "invalid --body JSON object: %v"
	errFieldRequired   = "missing required field %q (%s)"
	errFieldRange      = "--%s must be between %d and %d"
	errFieldNegative   = "--%s must not be negative"
	errFieldEnum       = "--%s must be one of: %s"
	errFlagKV          = "expected key=value, got %q"
	errNothingToUpdate = "nothing to update: pass at least one field flag or --body"
	errPositionalEmpty = "argument <%s> must not be empty"
	infoResponse       = "[SUCCESS] HTTP %d%s\n"
	problemFormat      = "HTTP %d %s: %s"
)

var (
	secretValueKeys = map[string]bool{"data": true, "stringData": true, "binaryData": true}
	pathParamRegexp = regexp.MustCompile(pathParamPattern)
)

type kvFlag map[string]string

func (k *kvFlag) String() string { return "" }

func (k *kvFlag) Set(raw string) error {
	key, val, ok := strings.Cut(raw, "=")
	if !ok || key == "" {
		return fmt.Errorf(errFlagKV, raw)
	}
	if *k == nil {
		*k = kvFlag{}
	}
	(*k)[key] = val
	return nil
}

type listFlag []string

func (l *listFlag) String() string { return "" }

func (l *listFlag) Set(raw string) error {
	*l = append(*l, raw)
	return nil
}

type clusterRequest struct {
	Spec           clusterCommand
	Target         string
	Body           []byte
	Tenant         string
	IdempotencyKey string
	IfMatch        string
	IfNoneMatch    string
	AsJSON         bool
}

type clusterResponse struct {
	Status int
	Body   []byte
	Header http.Header
}

type problemFieldError struct {
	Field   string `json:"field"`
	Pointer string `json:"pointer"`
	Detail  string `json:"detail"`
	Issue   string `json:"issue"`
}

type problemBody struct {
	Title         string              `json:"title"`
	Detail        string              `json:"detail"`
	Code          string              `json:"code"`
	Retryable     bool                `json:"retryable"`
	RetryAfter    int                 `json:"retryAfter"`
	TraceID       string              `json:"traceId"`
	RequestID     string              `json:"requestId"`
	CorrelationID string              `json:"correlationId"`
	Errors        []problemFieldError `json:"errors"`
}

type clusterFlags struct {
	fs      *flag.FlagSet
	tenant  *string
	asJSON  *bool
	body    *string
	idem    *string
	ifMatch *string
	noMatch *string
	dry     *bool
	query   map[string]any
	fields  map[string]any
}

func kebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('-')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func pathParams(path string) []string {
	var names []string
	for _, m := range pathParamRegexp.FindAllStringSubmatch(path, -1) {
		names = append(names, m[1])
	}
	return names
}

func findClusterCommand(resource, action string) (clusterCommand, bool) {
	for _, c := range clusterCommands {
		if c.Resource == resource && c.Action == action {
			return c, true
		}
	}
	return clusterCommand{}, false
}

func isResourceCommand(resource string) bool {
	for _, c := range clusterCommands {
		if c.Resource == resource {
			return true
		}
	}
	return false
}

func declareClusterFlags(spec clusterCommand) *clusterFlags {
	f := &clusterFlags{fs: flag.NewFlagSet(spec.Resource+" "+spec.Action, flag.ContinueOnError), query: map[string]any{}, fields: map[string]any{}}
	f.fs.SetOutput(io.Discard)
	f.tenant = f.fs.String(flagTenant, config.LoadCLISettings().TenantID, "")
	f.asJSON = f.fs.Bool(flagJSON, false, "")
	f.declareHeaderFlags(spec)
	f.declareQueryFlags(spec)
	for _, b := range spec.Body {
		f.declareField(b)
	}
	return f
}

func (f *clusterFlags) declareHeaderFlags(spec clusterCommand) {
	if spec.HasBody {
		f.body = f.fs.String(flagBody, "", "")
	}
	if spec.Idempotent {
		f.idem = f.fs.String(flagIdempotencyKey, "", "")
	}
	if spec.IfMatch != ifMatchNone {
		f.ifMatch = f.fs.String(flagIfMatch, "", "")
	}
	if spec.Conditional {
		f.noMatch = f.fs.String(flagIfNoneMatch, "", "")
	}
	if spec.DryRun {
		f.dry = f.fs.Bool(flagDryRun, false, "")
	}
}

func (f *clusterFlags) declareQueryFlags(spec clusterCommand) {
	for _, q := range spec.Query {
		if q.Bool {
			f.query[q.Name] = f.fs.Bool(kebab(q.Name), false, "")
		} else {
			f.query[q.Name] = f.fs.String(kebab(q.Name), "", "")
		}
	}
}

func (f *clusterFlags) declareField(b bodyField) {
	name, id := fieldName(b), fieldID(b)
	switch b.Kind {
	case kindString:
		f.fields[id] = f.fs.String(name, "", "")
	case kindInt:
		f.fields[id] = f.fs.Int(name, 0, "")
	case kindBool:
		f.fields[id] = f.fs.Bool(name, false, "")
	case kindMap:
		v := &kvFlag{}
		f.fs.Var(v, name, "")
		f.fields[id] = v
	case kindList:
		v := &listFlag{}
		f.fs.Var(v, name, "")
		f.fields[id] = v
	}
}

func (f *clusterFlags) queryValues(spec clusterCommand, set map[string]bool) (url.Values, error) {
	vals := url.Values{}
	for _, q := range spec.Query {
		name := kebab(q.Name)
		if !set[name] {
			continue
		}
		switch p := f.query[q.Name].(type) {
		case *bool:
			vals.Set(q.Name, strconv.FormatBool(*p))
		case *string:
			if len(q.Enum) > 0 && !containsString(q.Enum, *p) {
				return nil, fmt.Errorf(errFieldEnum, name, strings.Join(q.Enum, ", "))
			}
			if q.Int {
				n, err := strconv.Atoi(*p)
				if err != nil || n < q.Min || n > q.Max {
					return nil, fmt.Errorf(errFieldRange, name, q.Min, q.Max)
				}
			}
			vals.Set(q.Name, *p)
		}
	}
	if f.dry != nil && *f.dry {
		vals.Set(queryDryRun, boolTrue)
	}
	return vals, nil
}

func loadBodyObject(raw string) (map[string]any, error) {
	var data []byte
	var err error
	switch {
	case raw == stdinMarker:
		data, err = io.ReadAll(os.Stdin)
	case strings.HasPrefix(raw, filePrefix):
		data, err = os.ReadFile(strings.TrimPrefix(raw, filePrefix))
	default:
		data = []byte(raw)
	}
	if err != nil {
		return nil, fmt.Errorf(errBodyInvalid, err)
	}
	obj := map[string]any{}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil {
		return nil, fmt.Errorf(errBodyInvalid, err)
	}
	return obj, nil
}

func fieldValue(ptr any) any {
	switch p := ptr.(type) {
	case *string:
		return *p
	case *int:
		return *p
	case *bool:
		return *p
	case *kvFlag:
		return map[string]string(*p)
	case *listFlag:
		return []string(*p)
	}
	return nil
}

func checkField(b bodyField, value any) error {
	if s, ok := value.(string); ok && len(b.Enum) > 0 && !containsString(b.Enum, s) {
		return fmt.Errorf(errFieldEnum, fieldName(b), strings.Join(b.Enum, ", "))
	}
	n, ok := value.(int)
	if !ok {
		return nil
	}
	if b.Max > 0 && (n < b.Min || n > b.Max) {
		return fmt.Errorf(errFieldRange, fieldName(b), b.Min, b.Max)
	}
	if n < 0 {
		return fmt.Errorf(errFieldNegative, fieldName(b))
	}
	return nil
}

func containsString(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func fieldName(b bodyField) string {
	if b.Flag != "" {
		return b.Flag
	}
	return kebab(b.Key)
}

func fieldID(b bodyField) string {
	return b.Parent + "." + b.Key
}

func fieldTarget(obj map[string]any, b bodyField) map[string]any {
	if b.Parent == "" {
		return obj
	}
	inner, ok := obj[b.Parent].(map[string]any)
	if !ok {
		inner = map[string]any{}
		obj[b.Parent] = inner
	}
	return inner
}

func fieldPresent(obj map[string]any, b bodyField) bool {
	if b.Parent == "" {
		_, ok := obj[b.Key]
		return ok
	}
	inner, ok := obj[b.Parent].(map[string]any)
	if !ok {
		return false
	}
	_, ok = inner[b.Key]
	return ok
}

func (f *clusterFlags) bodyBytes(spec clusterCommand, set map[string]bool) ([]byte, error) {
	if !spec.HasBody {
		return nil, nil
	}
	obj := map[string]any{}
	if *f.body != "" {
		loaded, err := loadBodyObject(*f.body)
		if err != nil {
			return nil, err
		}
		obj = loaded
	}
	for _, b := range spec.Body {
		if ptr, ok := f.fields[fieldID(b)]; ok && set[fieldName(b)] {
			value := fieldValue(ptr)
			if err := checkField(b, value); err != nil {
				return nil, err
			}
			fieldTarget(obj, b)[b.Key] = value
		}
		if b.Required && !fieldPresent(obj, b) {
			return nil, fmt.Errorf(errFieldRequired, b.Key, requiredHint(b))
		}
	}
	if len(obj) == 0 {
		return nil, bodyEmptyError(spec)
	}
	return json.Marshal(obj)
}

func requiredHint(b bodyField) string {
	if b.Kind == kindBodyOnly {
		return "pass it inside --" + flagBody
	}
	return "flag --" + fieldName(b)
}

func bodyEmptyError(spec clusterCommand) error {
	if spec.Method == methodPatch {
		return fmt.Errorf(errNothingToUpdate)
	}
	return nil
}

func buildClusterRequest(spec clusterCommand, args []string) (clusterRequest, error) {
	params := pathParams(spec.Path)
	usage := fmt.Sprintf(errUsage, usageLine(spec))
	if len(args) < len(params) {
		return clusterRequest{}, fmt.Errorf("%s", usage)
	}
	target := spec.Path
	for i, name := range params {
		if args[i] == "" || strings.HasPrefix(args[i], "-") {
			return clusterRequest{}, fmt.Errorf("%s", usage)
		}
		target = strings.Replace(target, "{"+name+"}", url.PathEscape(args[i]), 1)
	}
	f := declareClusterFlags(spec)
	if err := f.fs.Parse(args[len(params):]); err != nil {
		return clusterRequest{}, fmt.Errorf("%w (%s)", err, usage)
	}
	if rest := f.fs.Args(); len(rest) > 0 {
		return clusterRequest{}, fmt.Errorf(errUnexpectedArg, rest[0], usageLine(spec))
	}
	set := map[string]bool{}
	f.fs.Visit(func(fl *flag.Flag) { set[fl.Name] = true })
	return f.assemble(spec, target, set)
}

func (f *clusterFlags) assemble(spec clusterCommand, target string, set map[string]bool) (clusterRequest, error) {
	vals, err := f.queryValues(spec, set)
	if err != nil {
		return clusterRequest{}, err
	}
	body, err := f.bodyBytes(spec, set)
	if err != nil {
		return clusterRequest{}, err
	}
	req := clusterRequest{Spec: spec, Target: target, Body: body, Tenant: *f.tenant, AsJSON: *f.asJSON}
	if len(vals) > 0 {
		req.Target += "?" + vals.Encode()
	}
	if f.idem != nil {
		req.IdempotencyKey = *f.idem
		if req.IdempotencyKey == "" {
			req.IdempotencyKey = fmt.Sprintf(idempotencyFormat, spec.Resource, spec.Action, time.Now().UnixNano())
		}
	}
	if f.noMatch != nil {
		req.IfNoneMatch = *f.noMatch
	}
	if f.ifMatch != nil {
		req.IfMatch = *f.ifMatch
		if spec.IfMatch == ifMatchRequired && req.IfMatch == "" {
			return clusterRequest{}, fmt.Errorf(errIfMatchRequired)
		}
	}
	return req, nil
}

func runResourceCommand(ctx context.Context, resource string, args []string) error {
	if len(args) == 0 {
		text, _ := resourceHelp(resource)
		fmt.Print(text)
		return fmt.Errorf(errActionRequired, resource, resource)
	}
	spec, ok := findClusterCommand(resource, args[0])
	if !ok {
		return fmt.Errorf(errActionUnknown, args[0], resource, resource)
	}
	req, err := buildClusterRequest(spec, args[1:])
	if err != nil {
		return err
	}
	if err := ensureAPIReachable(); err != nil {
		return err
	}
	token, err := fetchAuthToken(ctx, req.Tenant)
	if err != nil {
		return err
	}
	resp, err := sendClusterRequest(ctx, token, req)
	if err != nil {
		return err
	}
	return printClusterResponse(req, resp)
}

func sendClusterRequest(ctx context.Context, token string, r clusterRequest) (clusterResponse, error) {
	return instrument.ClientSpanResult(ctx, spanClusterHTTP, func(spanCtx context.Context) (clusterResponse, error) {
		req, err := newClusterHTTPRequest(spanCtx, token, r)
		if err != nil {
			return clusterResponse{}, err
		}
		resp, err := resilience.NewHTTPClient(resilience.HTTPClientConfig{Timeout: clusterHTTPTimeout}).Do(req)
		if err != nil {
			return clusterResponse{}, err
		}
		defer func() { _ = resp.Body.Close() }()
		raw, err := io.ReadAll(resp.Body)
		return clusterResponse{Status: resp.StatusCode, Body: raw, Header: resp.Header}, err
	})
}

func newClusterHTTPRequest(ctx context.Context, token string, r clusterRequest) (*http.Request, error) {
	var reader io.Reader
	if r.Body != nil {
		reader = bytes.NewReader(r.Body)
	}
	req, err := http.NewRequestWithContext(ctx, r.Spec.Method, apiURL()+r.Target, reader)
	if err != nil {
		return nil, err
	}
	setClusterHeaders(req.Header, token, r)
	instrument.InjectHTTPHeaders(ctx, req.Header)
	return req, nil
}

func setClusterHeaders(h http.Header, token string, r clusterRequest) {
	h.Set(constants.HeaderAuthorization, "Bearer "+token)
	h.Set(constants.HeaderAccept, constants.ContentTypeJSON)
	h.Set(constants.HeaderXTenantID, r.Tenant)
	if r.Body != nil {
		h.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	}
	for name, value := range map[string]string{
		constants.HeaderIdempotencyKey: r.IdempotencyKey,
		constants.HeaderIfMatch:        r.IfMatch,
		headerIfNoneMatch:              r.IfNoneMatch,
	} {
		if value != "" {
			h.Set(name, value)
		}
	}
}

type responseIdentity struct {
	RequestID     string
	TraceID       string
	CorrelationID string
}

func responseIDs(resp clusterResponse) responseIdentity {
	id := responseIdentity{
		RequestID:     resp.Header.Get(constants.HeaderXRequestID),
		TraceID:       resp.Header.Get(constants.HeaderXTraceID),
		CorrelationID: resp.Header.Get(constants.HeaderXCorrelationID),
	}
	var doc map[string]any
	if json.Unmarshal(resp.Body, &doc) != nil {
		return id
	}
	source := doc
	if meta, ok := doc[envelopeMetaKey].(map[string]any); ok {
		source = meta
	}
	id.RequestID = firstNonEmpty(stringField(source, metaRequestIDKey), id.RequestID)
	id.TraceID = firstNonEmpty(stringField(source, metaTraceIDKey), id.TraceID)
	id.CorrelationID = firstNonEmpty(stringField(source, metaCorrelationKey), id.CorrelationID)
	return id
}

func stringField(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func idSummary(resp clusterResponse) string {
	id := responseIDs(resp)
	var b strings.Builder
	for _, kv := range [][2]string{{"request-id", id.RequestID}, {"trace-id", id.TraceID}, {"correlation-id", id.CorrelationID}, {"etag", resp.Header.Get(constants.HeaderETag)}} {
		if kv[1] != "" {
			b.WriteString(" " + kv[0] + "=" + kv[1])
		}
	}
	return b.String()
}

func printPageMeta(raw []byte) {
	var doc struct {
		Meta struct {
			Page map[string]any `json:"page"`
		} `json:"meta"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Meta.Page == nil {
		return
	}
	page := doc.Meta.Page
	hasMore, _ := page[pageHasMoreKey].(bool)
	partial, _ := page[pagePartialKey].(bool)
	fmt.Fprintf(os.Stderr, infoPage, stringField(page, pageNextCursorKey), hasMore, partial)
	if warnings, ok := page[pageWarningsKey].([]any); ok {
		for _, w := range warnings {
			fmt.Fprintf(os.Stderr, infoWarning, sanitizeProblemText(fmt.Sprint(w)))
		}
	}
}

func printDataSummary(raw []byte) {
	var doc struct {
		Data map[string]any `json:"data"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Data == nil {
		return
	}
	if checks, ok := doc.Data["checks"].([]any); ok {
		var failed []string
		for _, c := range checks {
			if m, isMap := c.(map[string]any); isMap && m["passed"] == false {
				failed = append(failed, stringField(m, "controlId"))
			}
		}
		fmt.Fprintf(os.Stderr, infoPosture, doc.Data["clusterId"], doc.Data["compliant"], doc.Data["driftCount"], strings.Join(failed, ","))
		return
	}
	if spec, ok := doc.Data["spec"].(map[string]any); ok {
		fmt.Fprintf(os.Stderr, infoCluster, spec["clusterId"], doc.Data["status"], doc.Data["version"])
	}
}

func printClusterResponse(r clusterRequest, resp clusterResponse) error {
	if resp.Status == http.StatusNotModified {
		fmt.Fprintf(os.Stderr, infoNotModified, resp.Status, idSummary(resp))
		return nil
	}
	if resp.Status < http.StatusOK || resp.Status >= http.StatusMultipleChoices {
		return clusterProblemError(resp)
	}
	fmt.Fprintf(os.Stderr, infoResponse, resp.Status, idSummary(resp))
	printPageMeta(resp.Body)
	printDataSummary(resp.Body)
	if out := renderClusterBody(r.Spec, resp.Body, r.AsJSON); len(out) > 0 {
		fmt.Println(string(out))
	}
	return nil
}

func redactSecretValues(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, val := range t {
			if inner, ok := val.(map[string]any); ok && secretValueKeys[k] {
				for ik := range inner {
					inner[ik] = redactedValue
				}
				continue
			}
			t[k] = redactSecretValues(val)
		}
		return t
	case []any:
		for i := range t {
			t[i] = redactSecretValues(t[i])
		}
		return t
	}
	return v
}

func redactEnvelope(doc any) any {
	if m, ok := doc.(map[string]any); ok {
		if _, isEnvelope := m[envelopeSuccessKey]; isEnvelope {
			m[envelopeDataKey] = redactSecretValues(m[envelopeDataKey])
			return m
		}
	}
	return redactSecretValues(doc)
}

func renderClusterBody(spec clusterCommand, raw []byte, asJSON bool) []byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		if spec.Resource == resSecret {
			return []byte(redactedValue)
		}
		return raw
	}
	if spec.Resource == resSecret {
		doc = redactEnvelope(doc)
	} else if asJSON {
		return raw
	}
	doc = unwrapData(doc, asJSON)
	if out, ok := plainText(doc, asJSON); ok {
		return out
	}
	return indentJSON(doc, raw)
}

func indentJSON(doc any, fallback []byte) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fallback
	}
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func unwrapData(doc any, asJSON bool) any {
	if m, ok := doc.(map[string]any); ok && !asJSON {
		if _, isEnvelope := m[envelopeSuccessKey]; isEnvelope {
			return m[envelopeDataKey]
		}
	}
	return doc
}

func plainText(doc any, asJSON bool) ([]byte, bool) {
	if asJSON {
		return nil, false
	}
	if s, ok := doc.(string); ok {
		return []byte(s), true
	}
	text, ok := logLines(doc)
	return []byte(text), ok
}

func logLines(doc any) (string, bool) {
	m, ok := doc.(map[string]any)
	if !ok {
		return "", false
	}
	lines, ok := m[logLinesKey].([]any)
	if !ok {
		return "", false
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, fmt.Sprint(l))
	}
	return strings.Join(out, "\n"), true
}

func sanitizeProblemText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}

func clusterProblemError(resp clusterResponse) error {
	var p problemBody
	if json.Unmarshal(resp.Body, &p) != nil || (p.Title == "" && p.Code == "" && p.Detail == "") {
		raw := sanitizeProblemText(string(resp.Body))
		if len(raw) > maxRawErrorBytes {
			raw = raw[:maxRawErrorBytes]
		}
		return fmt.Errorf(problemFormat+"%s", resp.Status, http.StatusText(resp.Status), raw, idSummary(resp))
	}
	ids := responseIDs(resp)
	msg := fmt.Sprintf(problemFormat, resp.Status, sanitizeProblemText(p.Code), sanitizeProblemText(p.Title))
	if p.Detail != "" {
		msg += ": " + sanitizeProblemText(p.Detail)
	}
	msg += fmt.Sprintf(" [request-id=%s trace-id=%s retryable=%t", firstNonEmpty(p.RequestID, ids.RequestID), firstNonEmpty(p.TraceID, ids.TraceID), p.Retryable)
	if corr := firstNonEmpty(p.CorrelationID, ids.CorrelationID); corr != "" {
		msg += " correlation-id=" + sanitizeProblemText(corr)
	}
	if p.RetryAfter > 0 {
		msg += " retry-after=" + strconv.Itoa(p.RetryAfter) + "s"
	} else if h := resp.Header.Get(constants.HeaderRetryAfter); h != "" {
		msg += " retry-after=" + sanitizeProblemText(h) + "s"
	}
	msg += "]"
	for _, e := range p.Errors {
		msg += fmt.Sprintf("\n  - %s: %s", sanitizeProblemText(firstNonEmpty(e.Field, e.Pointer)), sanitizeProblemText(firstNonEmpty(e.Detail, e.Issue)))
	}
	return fmt.Errorf("%s", msg)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func fieldSignature(b bodyField) string {
	name := "--" + fieldName(b)
	switch b.Kind {
	case kindBodyOnly:
		return "(--" + flagBody + " " + b.Key + ")"
	case kindBool:
		name += "[=bool]"
	case kindMap:
		name += " <key=value>..."
	case kindList:
		name += " <value>..."
	case kindInt:
		name += " <int>"
	default:
		name += " <value>"
	}
	if b.Required {
		return name
	}
	return "[" + name + "]"
}

func usageLine(spec clusterCommand) string {
	parts := []string{"idp", spec.Resource, spec.Action}
	for _, p := range pathParams(spec.Path) {
		parts = append(parts, "<"+p+">")
	}
	parts = append(parts, "[--"+flagTenant+" <id>]", "[--"+flagJSON+"]")
	if spec.HasBody {
		parts = append(parts, "[--"+flagBody+" <json|@file|->]")
	}
	if spec.Idempotent {
		parts = append(parts, "[--"+flagIdempotencyKey+" <key>]")
	}
	if spec.IfMatch != ifMatchNone {
		parts = append(parts, ifMatchSignature(spec.IfMatch))
	}
	if spec.Conditional {
		parts = append(parts, "[--"+flagIfNoneMatch+" <etag>]")
	}
	if spec.DryRun {
		parts = append(parts, "[--"+flagDryRun+"]")
	}
	for _, q := range spec.Query {
		parts = append(parts, "[--"+kebab(q.Name)+" <value>]")
	}
	for _, b := range spec.Body {
		parts = append(parts, fieldSignature(b))
	}
	return strings.Join(parts, " ")
}

func ifMatchSignature(mode ifMatchMode) string {
	if mode == ifMatchRequired {
		return "--" + flagIfMatch + " <etag>"
	}
	return "[--" + flagIfMatch + " <etag>]"
}

func resourceHelp(resource string) (string, bool) {
	var b strings.Builder
	for _, c := range clusterCommands {
		if c.Resource == resource {
			b.WriteString("  " + usageLine(c) + "\n")
		}
	}
	if b.Len() == 0 {
		return "", false
	}
	return fmt.Sprintf("Usage: idp %s <action> [args] [flags]\n\n%s", resource, b.String()), true
}
