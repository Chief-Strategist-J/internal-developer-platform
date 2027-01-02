/*
ALGORITHM & ARCHITECTURE BLUEPRINT: CENTRALIZED OBSERVABILITY TELEMETRY SERVICE (V.3 role 06)

 1. Role:
    - Runs one telemetry route against the tenant's saved source and cuts the vendor answer into keyed list items.
 2. Invariants:
    - Caller names are allow-listed and path values escaped by bindOperation. Items come back ordered by key; equal keys are numbered so a cursor never repeats a page.
    - An unreadable vendor answer is a 503, never an empty list. Zero inline comments below this header.
*/
package service

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"internal-developer-platform/src/features/centralized-observability/internal/contracts"
	"internal-developer-platform/src/features/centralized-observability/internal/infrastructure/queries"
	sharedErrors "internal-developer-platform/src/shared/errors"
)

type KeyedItem struct {
	Key   string
	Value contracts.TelemetryItem
}

func (s *MonitoringService) TelemetryRoutes() []contracts.TelemetryRoute {
	return contracts.TelemetryRoutes(queries.NetworkLatency, queries.NetworkProbes, queries.NetworkDNS, queries.NetworkErrors)
}

func (s *MonitoringService) Telemetry(ctx context.Context, tenantID string, route contracts.TelemetryRoute, given url.Values, pageLimit int) (contracts.SourceResponse, error) {
	path, query, err := bindOperation(route.Operation, given)
	if err != nil {
		return contracts.SourceResponse{}, err
	}
	maps.Copy(query, route.Fixed)
	if route.PageLimit && pageLimit > 0 {
		query.Set("limit", strconv.Itoa(pageLimit))
	}
	out, err := s.call(ctx, tenantID, route.Operation.Source, contracts.SourceRequest{Method: methodRead, Path: path, Query: query})
	if err != nil && len(given) == 0 && ourFault(err) {
		return out, sharedErrors.NewInternalError(contracts.MsgSourceRejected)
	}
	if err != nil || len(route.Pick) == 0 {
		return out, err
	}
	return pickFields(out, route.Pick)
}

func ourFault(err error) bool {
	appErr, ok := sharedErrors.AsApplicationError(err)
	return ok && (appErr.RuleID == contracts.RuleSourceRejected || appErr.CanonicalCode == "NOT_FOUND")
}

func pickFields(response contracts.SourceResponse, names []string) (contracts.SourceResponse, error) {
	var body struct {
		Data map[string]string `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &body); err != nil {
		return contracts.SourceResponse{}, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	picked := map[string]string{}
	for _, name := range names {
		picked[name] = body.Data[name]
	}
	raw, err := json.Marshal(picked)
	return contracts.SourceResponse{ContentType: response.ContentType, Body: raw}, err
}

func (s *MonitoringService) Target(ctx context.Context, tenantID, id string) (contracts.MonitoringTarget, error) {
	targets, err := s.Targets(ctx, tenantID)
	if err != nil {
		return contracts.MonitoringTarget{}, err
	}
	for _, target := range targets {
		if target.Job+"/"+target.Instance == id {
			return target, nil
		}
	}
	return contracts.MonitoringTarget{}, sharedErrors.NewNotFoundError(contracts.MsgTargetNotFound)
}

func (s *MonitoringService) TelemetryItems(ctx context.Context, tenantID string, route contracts.TelemetryRoute, given url.Values, pageLimit int) ([]KeyedItem, error) {
	response, err := s.Telemetry(ctx, tenantID, route, given, pageLimit)
	if err != nil {
		return nil, err
	}
	values, err := walkItems(response.Body, route.Items)
	if err != nil {
		return nil, sharedErrors.NewDownstreamUnavailableError(contracts.MsgSourceUnreadable)
	}
	return keyItems(values, route.Keys), nil
}

func walkItems(raw json.RawMessage, path []string) ([]json.RawMessage, error) {
	if len(path) == 0 {
		var list []json.RawMessage
		err := json.Unmarshal(raw, &list)
		return list, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, err
	}
	next, ok := object[path[0]]
	if !ok {
		return nil, nil
	}
	if len(path) == 1 {
		return walkItems(next, nil)
	}
	var parents []json.RawMessage
	if err := json.Unmarshal(next, &parents); err != nil {
		return walkItems(next, path[1:])
	}
	return walkEach(parents, path[1:])
}

func itemKey(value json.RawMessage, keys []string) string {
	var object map[string]json.RawMessage
	if len(keys) == 0 || json.Unmarshal(value, &object) != nil {
		return string(value)
	}
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, string(object[key]))
	}
	return strings.Join(parts, "|")
}

func keyItems(values []json.RawMessage, keys []string) []KeyedItem {
	out := make([]KeyedItem, 0, len(values))
	for _, value := range values {
		out = append(out, KeyedItem{Key: itemKey(value, keys), Value: value})
	}
	slices.SortStableFunc(out, func(a, b KeyedItem) int { return strings.Compare(a.Key, b.Key) })
	seen := map[string]int{}
	for i := range out {
		key := out[i].Key
		out[i].Key = key + "#" + strconv.Itoa(seen[key])
		seen[key]++
	}
	return out
}

func walkEach(parents []json.RawMessage, path []string) ([]json.RawMessage, error) {
	out := []json.RawMessage{}
	for _, parent := range parents {
		children, err := walkItems(parent, path)
		if err != nil {
			return nil, err
		}
		out = append(out, children...)
	}
	return out, nil
}
