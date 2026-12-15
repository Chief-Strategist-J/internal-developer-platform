export const ROLLBACK_HINTS = {
  console: "A rollback puts the previous working version back in front of users when a release goes wrong.",
  broken: "Tells the platform which service to fix and which release to undo.",
  service: "The service that is misbehaving. The rollback only touches this service.",
  rollout: "The release that is being undone. It lets the platform find what was running before.",
  versions: "The version that caused the problem and the version to return to.",
  badCommit: "The code revision that is running now and should be removed.",
  goodCommit: "The last code revision that worked. Traffic is moved back to it.",
  why: "Records why the rollback happened and whether the release is still in its test phase or fully live.",
  reason: "The main category of the problem. It is stored in the audit log for later review.",
  notes: "Extra detail for the person on call and for the review after the incident.",
  when: "During the canary only a small part of traffic is affected. After full release all users are moved back.",
  oldReadsNew: "After a full release the old version must be able to read data the new one wrote, otherwise the rollback could break data.",
  recent: "Rollbacks that were started for your tenant and how they ended."
} as const;

export const ROLLBACK_RUN = {
  runLabel: "Deployment",
  runHint: "The deployment you want to undo. The service, the environment and both versions are found from it for you.",
  runDescription: "Choose a recent successful deployment",
  runPlaceholder: "Choose a deployment",
  runEmpty: "No successful deployments yet. Deploy a service first.",
  previewTitle: "What will change",
  previewHint: "Shows the version running now and the earlier good version that traffic will return to.",
  currentLabel: "Running now",
  targetLabel: "Will be restored",
  loading: "Checking the previous good version…",
  failed: "The previous good version could not be checked.",
  noTarget: "There is no earlier good version to go back to.",
  manualShow: "Enter the details manually",
  manualHide: "Hide manual entry",
  manualHint: "Use this only for a release that was not deployed through the platform."
} as const;

/** Plain-language messages for the rollback rules RB-13 to RB-15 (422). */
export const ROLLBACK_RULE_MESSAGES: Readonly<Record<string, string>> = {
  "RB-13": "That deployment was not found for your tenant.",
  "RB-14": "The values you typed do not match the chosen deployment. Clear them and let the platform fill them in.",
  "RB-15": "There is no earlier good version to roll back to."
};

export const ROLLBACK_CREATE_LABELS = {
  service: "+ Create new service",
  reason: "+ Create new reason",
  serviceTitle: "Create service",
  reasonTitle: "Add a rollback reason",
  noServices: "No services registered yet. Create one to continue.",
  noReasons: "No rollback reasons yet. Create one to continue."
} as const;

export const ROLLBACK_REASON_DIALOG = {
  code: "Reason code",
  label: "Reason name",
  category: "Category",
  submit: "Create",
  cancel: "Cancel"
} as const;
