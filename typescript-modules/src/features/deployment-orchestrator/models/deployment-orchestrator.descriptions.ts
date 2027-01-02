export const DEPLOYMENT_HINTS = {
  deployForm: "Pick where the code comes from, how it is built, and where it should run. The platform then builds the image, rolls it out and shows the progress here.",
  repository: "The registered source repository the code is taken from. Register repositories under Source Control first.",
  branch: "The branch the deployment follows. Choosing a branch selects its latest commit unless you pick another one.",
  commit: "The exact revision that will be built and deployed, so the running version can always be traced back to code.",
  services: "A service is something that can be deployed on its own. It is found automatically in the chosen commit, either from a Compose file or from a Dockerfile.",
  dockerfile: "A Dockerfile is the recipe that turns the source code into a container image. The details below show what the recipe contains.",
  composeService: "A Compose service is one application described in a Compose file. Each one can be deployed separately.",
  buildMode: "Server build makes the platform build the image from the commit. CI build (premium) runs the build in your repository's own CI. Local means you build on your machine with the idp command line and deploy the result.",
  service: "The catalog service that receives this deployment. It ties the deployment to its owner, its history and its rollbacks.",
  environment: "The place the service runs, for example a test or a production area. The environment also decides the namespace.",
  imageRepository: "The container registry location that holds the built image. Only needed for a local build, because the platform produces it for server and CI builds.",
  imageDigest: "The unique fingerprint of the image. It guarantees the exact same bytes are deployed every time.",
  port: "The port the application listens on inside its container. It is filled in from the Dockerfile or Compose file when detected.",
  strategy: "A strategy plan says how a new version is released, for example gradually or all at once, and how many copies run. Releases without a plan use the platform default.",
  replicas: "The number of copies of the service that run at the same time. It comes from the chosen strategy plan and cannot be changed here.",
  activeRun: "The latest deployment and its progress. It refreshes by itself until the deployment finishes.",
  recentRuns: "Earlier deployments of this tenant. Open one for its full source, build and deployment details.",
  runSource: "Where the deployed code came from: repository, branch, commit and the build file used.",
  runBuild: "How the image was produced and which image was deployed.",
  runDeployment: "Where and how the image was rolled out, who started it and how long it took.",
  runStatus: "The overall result and the progress of each step of the deployment.",
  buildProcess: "End-to-end 4-stage pipeline from source and Dockerfile through image build, security and policy gates, and cluster rollout."
} as const;

export const DEPLOYMENT_TABS = {
  fromCode: "Build from your code", fromImage: "Deploy a ready image", deploy: "Build and deploy",
  process: "Build & Run Process",
  history: "Run History"
} as const;

export const DEPLOYMENT_PIPELINE = {
  title: "Build & run process",
  emptyTitle: "No deployment run selected",
  emptyDetail: "Start a deployment from the Deploy tab or pick a past run from Run History to inspect its 4-stage pipeline.",
  goToDeploy: "Go to Deploy",
  goToHistory: "View Run History",
  viewProcess: "View process & details",
  showActiveRun: "Show active run"
} as const;

export const DEPLOYMENT_CREATE_LABELS = {
  service: "+ Create new service",
  serviceTitle: "Create service",
  serviceField: "Service name",
  environment: "+ Create new environment",
  environmentTitle: "Create environment",
  noServices: "No services registered yet. Create one to continue.",
  noReasons: "No rollback reasons yet. Create one under Automated rollback.",
  noEnvironments: "No environments yet. Create one to continue.",
  strategy: "+ Create new strategy plan"
} as const;

export const DEPLOYMENT_RUN_ACTIONS = {
  deployAgain: "Start / restart",
  edit: "Edit and redeploy",
  deployAgainTitle: "Start or restart",
  rebuildConfirm: "The image is built again from the stored commit and Dockerfile, so it works even when the old image is gone. The running version is replaced.",
  deployAgainConfirm: "The stored image is deployed again. It must still be available to the cluster; this run has no source to rebuild it from."
} as const;

export const DEPLOYMENT_SEARCH_NOTICE = {
  title: "Search stopped early: some folders were skipped",
  detail: "The list below may be incomplete. The reasons reported by the search are:"
} as const;

export const DEPLOYMENT_ROLLBACK = {
  action: "Roll back to the previous good version",
  title: "Roll back to the previous good version",
  hint: "Starts a new deployment of the last version of this service that worked. The current version is replaced.",
  reasonLabel: "Reason",
  reasonHint: "Why the rollback is needed. It is stored on the new run for later review.",
  reasonPlaceholder: "Choose a reason",
  reasonErrors: {
    required: "Choose a reason.",
    tooLong: "The reason is too long.",
    multiline: "The reason must be on a single line."
  },
  currentLabel: "Running now",
  targetLabel: "Will be restored",
  noTarget: "Checking the previous good version…",
  unavailable: "The previous good version could not be checked.",
  confirm: "Roll back",
  cancel: "Cancel",
  existing: "A rollback of this run already existed. It is shown now."
} as const;

export const DEPLOYMENT_KUBERNETES_LINK = {
  label: "View in Kubernetes",
  hint: "Opens the Cluster overview focused on what this deployment created, so you can check that it is running."
} as const;

export const DEPLOYMENT_RULE_MESSAGES: Readonly<Record<string, string>> = {
  "DO-RB-01": "There is no earlier good version of this service to go back to.",
  "DO-ST-01": "The chosen strategy plan is not valid. Choose another plan.",
  "DO-BUILD-SERVER-DISABLED": "Server builds are switched off on this platform. Ask an administrator to enable them, or use another build mode.",
  "DO-BUILD-MODE-PREMIUM": "CI builds are a premium option and are not enabled for your account.",
  "DO-BUILD-SOURCE": "The source for this build is not valid. Check the repository, commit, Dockerfile and folder you selected.",
  "DO-BUILD-NAME": "The service name cannot be used. Use lowercase letters, numbers and dashes only.",
  "DO-BUILD-FAILED": "The image build failed. Open the run details to see which step stopped and why.",
  "DO-BUILD-ARTIFACT": "The build finished but the image could not be found or collected.",
  "DO-BUILD-TIMEOUT": "The build took too long and was stopped. Try again or simplify the build.",
  "DO-BUILD-IMAGE-GATE": "The built image was stopped by the image checks. Open the run details for the reason.",
  "DO-BUILD-PROVENANCE": "The request included repository details the platform works out itself for server and CI builds. Select the repository and commit again and retry.",
  "DO-BUILD-IMAGE-GATE-OFF": "Image checks are switched off on this platform, so the built image cannot be released. Ask an administrator to enable them.",
  "DO-BUILD-CLAIM-LOST": "Another worker took over this build, so this run was stopped. Start the deployment again.",
  "DO-BUILD-TRANSIENT": "The build hit a temporary problem and was not completed. Try again in a moment."
};

export const DEPLOYMENT_REQUEST_PROBLEMS = {
  commit: "Select a commit so the full revision is known.",
  dockerfile: "Select the service or Dockerfile to build.",
  branch: "Select a branch. A CI build needs it to start the build."
} as const;

export const DEPLOYMENT_STAGE_NOTES = {
  scanSkipped: "Image scan skipped by policy",
  running: "In progress"
} as const;

export const DEPLOYMENT_POLLING = {
  stalled: "This run has been in progress for a long time, so live updates were stopped. It may be stuck.",
  resume: "Resume live updates"
} as const;
