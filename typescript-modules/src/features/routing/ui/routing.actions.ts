/**
 * Routing row actions: what each mesh kind offers on one row.
 */
import type { Result } from "../../../shared/client-kernel/index";
import { ROUTING_ENDPOINTS as E } from "../../../shared/constants/routing.constants";
import type { RoutingController, Versioned } from "../controller/routing.controller";
import { CONNECTION_FIELDS, ROUTE_FIELDS, SUBSETS, toDraft, type Draft, type Field, type Kind, type RoutingRow } from "../models/routing.model";
import type { FormRequest } from "./routing.form.view";

export type Tools = Readonly<{
  controller: RoutingController; clusterId: string; token: string; kind: Kind;
  show: (title: string, result: Result<unknown, Error>) => void; open: (form: FormRequest) => void; done: (result: Result<unknown, Error>) => string;
}>;

export type Action = Readonly<{ label: string; run: () => void; confirm?: string }>;

const VIEWS: Record<string, readonly (readonly [string, string])[]> = {
  Gateways: [["Listeners", E.gatewayListeners], ["Routes", E.gatewayRoutes], ["Status", E.gatewayStatus], ["Addresses", E.gatewayAddresses]],
  "Virtual services": [["History", E.virtualServiceHistory]],
  "Destination rules": [["Subsets", E.destinationRuleSubsets]],
  "Service entries": [["Endpoints", E.serviceEntryEndpoints]]
};

type Edit = Readonly<{ title: string; fields: readonly Field[]; initial: Draft; send: (body: Draft) => Promise<Result<unknown, Error>> }>;

const form = (tools: Tools, { title, fields, initial, send }: Edit): Action => ({
  label: title,
  run: () => tools.open({ title, fields, initial: toDraft(fields, initial), submit: async (body) => tools.done(await send(body)) })
});

const submit = (tools: Tools, request: Versioned) => tools.controller.change(request, tools.token).then(tools.done);

function commonActions(tools: Tools, row: RoutingRow): Action[] {
  const { controller, kind, clusterId, token, show } = tools;
  const ids = { clusterId, id: row.id };
  const target = { path: kind.item, ids, version: row.version };
  const fields = kind.fields.filter((f) => kind.editable.includes(f.name));
  const actions: Action[] = [
    { label: "Details", run: () => void controller.read(kind.item, ids, token).then((r) => show(row.name!, r)) },
    form(tools, { title: "Edit", fields, initial: row, send: (body) => controller.change({ ...target, method: "PATCH", body }, token) }),
    { label: "Delete", confirm: `Plan deletion of ${row.name}?`, run: () => void submit(tools, { ...target, method: "DELETE" }) }
  ];
  if (kind.validate) actions.push({ label: "Validate", run: () => void controller.create(kind.validate!, ids, token).then((r) => show("Validation", r)) });
  return actions.concat((VIEWS[kind.label] ?? []).map(([label, path]) => ({ label, run: () => void controller.read(path, ids, token).then((r) => show(label, r)) })));
}

function ruleActions(tools: Tools, row: RoutingRow): Action[] {
  const { controller, clusterId, token } = tools;
  const target = { method: "PUT" as const, ids: { clusterId, id: row.id }, version: row.version };
  return [
    form(tools, { title: "Set subsets", fields: [SUBSETS], initial: row, send: (body) => controller.change({ ...target, path: E.destinationRuleSubsets, body: { subsets: body.subsets ?? [] } }, token) }),
    form(tools, { title: "Set traffic policy", fields: CONNECTION_FIELDS, initial: (row.trafficPolicy as Draft) ?? {}, send: (body) => controller.change({ ...target, path: E.destinationRuleTrafficPolicy, body }, token) })
  ];
}

function moveUp(order: readonly string[], index: number): string[] {
  return order.map((id, i) => (i === index - 1 ? order[index]! : i === index ? order[index - 1]! : id));
}

function routeActions(tools: Tools, row: RoutingRow): Action[] {
  const { controller, clusterId, token } = tools;
  const ids = { clusterId, id: row.id };
  const routes = (row.routes as (Draft & { id: string; name?: string })[]) ?? [];
  const add = form(tools, { title: "Add route", fields: ROUTE_FIELDS, initial: {}, send: (body) => controller.change({ method: "POST", path: E.virtualServiceRoutes, ids, version: row.version, body }, token) });
  return [add, ...routes.flatMap((route, index): Action[] => {
    const target = { path: E.virtualServiceRouteByID, ids: { ...ids, routeId: route.id }, version: row.version };
    const label = route.name || `route ${index + 1}`;
    const reorder = { method: "PUT" as const, path: E.virtualServiceRouteOrder, ids, version: row.version, body: { routeIds: moveUp(routes.map((r) => r.id), index) } };
    return [
      form(tools, { title: `Edit ${label}`, fields: ROUTE_FIELDS, initial: route, send: (body) => controller.change({ ...target, method: "PATCH", body }, token) }),
      { label: `Delete ${label}`, confirm: `Plan deletion of ${label} from ${row.name}?`, run: () => void submit(tools, { ...target, method: "DELETE" }) },
      ...(index > 0 ? [{ label: `Move ${label} up`, run: () => void submit(tools, reorder) }] : [])
    ];
  })];
}

export function rowActions(tools: Tools, row: RoutingRow): Action[] {
  const extra = tools.kind.label === "Virtual services" ? routeActions(tools, row) : tools.kind.label === "Destination rules" ? ruleActions(tools, row) : [];
  return [...commonActions(tools, row), ...extra];
}
