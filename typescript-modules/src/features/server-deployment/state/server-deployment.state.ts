import { BaseState } from "../../../shared/client-kernel/index";
import type { LiveSettings } from "../../../shared/types/flow.types";
import {
  EMPTY_APP, EMPTY_CARD, EMPTY_DOMAIN, EMPTY_SETUP_HISTORY,
  type App, type AppCardModel, type AppForm, type Commit, type DomainModel, type Repository, type Server, type ServerForm, type SetupDraft, type SetupHistory, type SetupRun, type TestResult
} from "../models/server-deployment.model";

/** The single state of the feature. Errors and busy flags are kept per screen block, keyed by scope. */
export class ServerDeploymentState extends BaseState {
  public errors: Record<string, string> = {};
  public busy: Record<string, boolean> = {};

  public servers: readonly Server[] = [];
  public serversTruncated = false;
  /** Newest successful setup run of each server. */
  public lastSetups: Record<string, SetupRun> = {};
  public serverForm: ServerForm | null = null;
  public results: Record<string, TestResult> = {};
  public setupDrafts: Record<string, SetupDraft> = {};
  public histories: Record<string, SetupHistory> = {};
  public settings: LiveSettings | null = null;
  public settingsResets = 0;

  public apps: readonly App[] = [];
  public appsTruncated = false;
  public repositories: readonly Repository[] = [];
  public appForm: AppForm = EMPTY_APP;
  public formCommits: readonly Commit[] = [];
  public cards: Record<string, AppCardModel> = {};
  public domains: Record<string, DomainModel> = {};

  public card(appId: string): AppCardModel {
    return this.cards[appId] ?? EMPTY_CARD;
  }

  public domain(appId: string): DomainModel {
    return this.domains[appId] ?? EMPTY_DOMAIN;
  }

  public history(serverId: string): SetupHistory {
    return this.histories[serverId] ?? EMPTY_SETUP_HISTORY;
  }

  /** The web server preselected for a server: the draft, else what it runs, else the platform default setting. */
  public setupDraft(server: Server): SetupDraft {
    const preset = this.settings?.settings["default_web_server"]?.value;
    const webServer = server.activeWebServer || typeof preset !== "string" ? server.webServer : (preset as Server["webServer"]);
    return { webServer, installKubernetes: false, ...this.setupDrafts[server.id] };
  }

  public reset(): void {
    this.errors = {};
    this.busy = {};
    this.servers = [];
    this.serversTruncated = false;
    this.lastSetups = {};
    this.serverForm = null;
    this.results = {};
    this.setupDrafts = {};
    this.histories = {};
    this.settings = null;
    this.settingsResets = 0;
    this.apps = [];
    this.appsTruncated = false;
    this.repositories = [];
    this.appForm = EMPTY_APP;
    this.formCommits = [];
    this.cards = {};
    this.domains = {};
    this.isLoading = false;
    this.hasError = false;
    this.errorMessage = null;
  }
}
