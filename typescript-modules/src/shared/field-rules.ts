/** Formats and limits copied from the backend validation rules; spread onto the input they guard. */
export const FIELD_RULES = {
  // gitops, slo and workload rules: rxAppName, rxK8sName, dnsLabelPattern
  dnsLabel: { pattern: "[a-z0-9]([a-z0-9\\-]{0,61}[a-z0-9])?", title: "Use 1 to 63 lowercase letters, digits or hyphens, starting and ending with a letter or digit." },
  // gitops rxRevision
  revision: { pattern: "[a-zA-Z0-9_\\-.\\/]{1,128}", title: "Use up to 128 letters, digits, dot, underscore, hyphen or slash." },
  // workload rxCPUQuantity, rxMemoryQuantity, rxImageRef
  cpu: { pattern: "[0-9]+m?", title: "Enter cores or millicores, such as 2 or 500m." },
  memory: { pattern: "[0-9]+(Mi|Gi|Ki|M|G|K)?", title: "Enter a size such as 512Mi or 1Gi." },
  imageRef: { pattern: "[a-zA-Z0-9_.\\-\\/]+(:[a-zA-Z0-9_.\\-]+)?(@sha256:[a-f0-9]{64})?", title: "Enter a valid container image reference." },
  // workload image: a mutable :latest tag is refused (workload rule IMG-001)
  stableImageRef: { pattern: "(?!.*:latest$)[a-zA-Z0-9_.\\-\\/]+(:[a-zA-Z0-9_.\\-]+)?(@sha256:[a-f0-9]{64})?", title: "Enter an image with a version tag or digest, not :latest." },
  // service-catalog domainHostRe
  hostname: { pattern: "(\\*\\.)?([a-zA-Z0-9]([a-zA-Z0-9\\-]{0,61}[a-zA-Z0-9])?\\.)+[a-zA-Z]{2,63}", title: "Enter a DNS hostname, such as api.example.com." },
  // environment application reference: an app ID or name, never free text
  appRef: { pattern: "[A-Za-z0-9]([A-Za-z0-9._\\-]*[A-Za-z0-9])?", title: "Use letters, digits, dot, underscore or hyphen, starting and ending with a letter or digit." },
  // image-security digestFilterRe
  imageDigest: { pattern: "sha256:[0-9a-f]{64}", title: "Enter sha256: followed by 64 lowercase hexadecimal characters." },
  // slo periodMonthPattern
  month: { pattern: "[0-9]{4}-(0[1-9]|1[0-2])", title: "Enter the month as YYYY-MM." },
  // secrets pathPattern
  secretPath: { pattern: "[a-z0-9]([a-z0-9._\\/\\-]*[a-z0-9])?", title: "Use lowercase letters, digits, dot, underscore, hyphen or slash, starting and ending with a letter or digit.", maxLength: 255 },
  // secrets openapi CreateSecretRequest.value
  secretValue: { maxLength: 65536 },
  // cluster provisioning sspClusterName, sspIDTokenRe
  clusterId: { pattern: "[a-z0-9]([a-z0-9\\-]{0,98}[a-z0-9])?", title: "Use lowercase letters, digits or hyphens, starting and ending with a letter or digit." },
  cloudToken: { pattern: "[A-Za-z0-9._:\\-]{1,128}", title: "Use letters, digits, dot, underscore, colon or hyphen." },
  kmsKeyName: { pattern: "projects\\/[^\\/ ]+\\/locations\\/[^\\/ ]+\\/keyRings\\/[^\\/ ]+\\/cryptoKeys\\/[^\\/ ]+", title: "Enter projects/PROJECT/locations/LOCATION/keyRings/RING/cryptoKeys/KEY." },
  // cloud connector rules (iac.connector.rules.go)
  awsAccountId: { pattern: "[0-9]{12}", title: "Enter the 12 digit account ID." },
  awsRoleArn: { pattern: "arn:aws:iam::[0-9]{12}:role\\/[\\w+=,.@\\/\\-]{1,512}", title: "Enter arn:aws:iam::ACCOUNT:role/NAME." },
  gcpProjectId: { pattern: "[a-z][a-z0-9\\-]{4,28}[a-z0-9]", title: "Enter a Google Cloud project ID." },
  gcpServiceAccount: { pattern: "[a-z][a-z0-9\\-]{4,28}[a-z0-9]@[a-z][a-z0-9\\-]{4,28}[a-z0-9]\\.iam\\.gserviceaccount\\.com", title: "Enter a service account email ending in .iam.gserviceaccount.com." },
  host: { pattern: "[A-Za-z0-9.\\-]+(:[0-9]{1,5})?", title: "Enter a host or host:port, without https:// or a path." },
  // mesh window choices: whole minutes above zero
  positiveIntList: { pattern: "\\s*[1-9][0-9]*(\\s*,\\s*[1-9][0-9]*)*\\s*", title: "Enter whole numbers above zero, separated by commas." },
  // cost allocation currencyPattern and minor-unit amounts
  currency: { pattern: "[A-Z]{3}", title: "Enter a three letter currency code, such as USD." },
  minorAmount: { pattern: "[0-9]+", title: "Enter a whole number of minor units, zero or more." },
  // policy-as-code limits
  policyName: { maxLength: 256 },
  policyExternalId: { maxLength: 128 },
  policyRule: { maxLength: 4096 },
  policyJustification: { minLength: 10 },
  policyNamespace: { maxLength: 63 },
  policyWorkload: { maxLength: 256 }
} as const;

/** Recovery objective ceilings in seconds per incident tier (disaster-recovery tier floors). */
export const DR_TIER_LIMITS = {
  TIER_0: { rto: 300, rpo: 0 },
  TIER_1: { rto: 1800, rpo: 300 },
  TIER_2: { rto: 14400, rpo: 3600 }
} as const;
