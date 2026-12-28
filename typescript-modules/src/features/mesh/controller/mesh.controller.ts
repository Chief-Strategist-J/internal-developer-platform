/**
 * Mesh controller: handles actions and mutates state.
 */
import { BaseController, type Result } from "../../../shared/client-kernel/index";
import { NETWORK_ENDPOINTS as E } from "../../../shared/constants/network.constants";
import type { MeshApiPort } from "../adapter/mesh.adapter";
import { fromDraft, SETTINGS_PATH, type MeshSettingsDraft, meshUrl, type MeshPanel, type MeshTarget } from "../models/mesh.model";
import type { MeshState } from "../state/mesh.state";

export class MeshController extends BaseController<MeshState> {
  constructor(state: MeshState, private readonly api: MeshApiPort) {
    super(state);
  }

  public reset(): void {
    this.state.reset();
  }

  public choose(target: MeshTarget): void {
    this.state.target = target;
  }

  public settings(token: string): Promise<Result<unknown, Error>> {
    return this.api.read(SETTINGS_PATH, token);
  }

  public saveSettings(draft: MeshSettingsDraft, version: number, token: string): Promise<Result<unknown, Error>> {
    return this.api.put(SETTINGS_PATH, token, fromDraft(draft, version));
  }

  public load(panel: MeshPanel, target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.read(meshUrl(panel.path, target, panel.time), token);
  }

  public trace(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.read(meshUrl(E.meshObsTraceByID, target), token);
  }

  public namespaces(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.read(meshUrl(E.meshNamespaces, target), token);
  }

  public services(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.read(meshUrl(E.meshServices, target), token);
  }

  public validate(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.post(meshUrl(E.meshNamespaceValidate, target), token);
  }

  public enroll(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    const body = { confirmNamespace: target.namespace };
    return this.api.post(meshUrl(E.meshNamespaceEnroll, target), token, body, true);
  }

  public unenroll(target: MeshTarget, token: string): Promise<Result<unknown, Error>> {
    return this.api.post(meshUrl(E.meshNamespaceUnenroll, target), token, undefined, true);
  }
}
