export const STRATEGY_HINTS = {
  createPlan: "A rollout plan is a reusable recipe for releasing a new version: how traffic moves, how long to wait and when to stop.",
  planName: "A short name that lets people recognise this recipe later.",
  strategyType: "Canary sends a small share of traffic to the new version first. Blue-Green switches everything at once after checking the new copy. Progressive Mesh shifts traffic step by step through the service mesh.",
  weight: "The share of requests the new version receives in the first step.",
  pause: "How long the release waits and watches the metrics before moving to the next step.",
  metrics: "The measurements that are compared between the old and the new version, for example error rate or response time.",
  failureThreshold: "The highest error ratio that is still accepted. Above it the release is stopped and rolled back automatically.",
  minSamples: "How many requests must be seen before the metrics are trusted enough to decide.",
  replicas: "How many copies of the service run during and after the release. Deployments that use this plan take their copy count from here.",
  startRollout: "Starts a release of a deployed version by following a saved plan.",
  plan: "The saved plan that decides how the release is carried out.",
  deployRun: "The deployment whose image is released. Its service and image are filled in for you from the deployment record.",
  manual: "Use these boxes only when the version was not deployed through the platform.",
  derivedTitle: "Taken from the deployment",
  derived: "The service and the image are read from the chosen deployment by the platform, so they cannot be edited here.",
  pickRun: "Choose a deployment run, or enter the workload and image manually.",
  rollouts: "Releases that were started and their current progress."
} as const;

export const STRATEGY_CREATE_LABELS = {
  plan: "+ Create new plan",
  planTitle: "Create rollout plan"
} as const;
