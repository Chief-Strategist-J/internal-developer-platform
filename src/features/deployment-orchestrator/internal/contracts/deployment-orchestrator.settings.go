/*
ALGORITHM & ARCHITECTURE BLUEPRINT: DEPLOYMENT ORCHESTRATOR BUILD SETTINGS CONTRACT (V.3 role 04)

 1. Role:
    - Defines the requirement items the portal shows for deploying (level, whether met, why it is required, how to fix it, whether it can be edited), the per-tenant build settings, and the failure guide catalog that explains a failed run in plain language.
 2. Invariants:
    - All user-facing text lives here so the portal never invents explanations; a guide matches on the rule id or message text the run already carries.
    - Zero inline comments below this header.
*/
package contracts

import "slices"

const (
	SettingLevelCritical    = "critical"
	SettingLevelRecommended = "recommended"
	SettingLevelOptional    = "optional"

	SettingSourceTenant   = "tenant"
	SettingSourcePlatform = "platform"
	SettingSourceUnset    = "unset"

	SettingValueOn  = "on"
	SettingValueOff = "off"

	SettingGroupBuild    = "Build"
	SettingGroupSecurity = "Security"

	SettingKeyServerBuild  = "server_build"
	SettingKeyExecutor     = "build_executor"
	SettingKeyImagePrefix  = "image_repository_prefix"
	SettingKeyKeepImages   = "keep_images"
	SettingKeyImageGate    = "image_security_gate"
	SettingKeyCIBuild      = "ci_build"
	SettingMaxPrefixLength = 255
)

type SettingOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type SettingItem struct {
	Key            string          `json:"key"`
	Title          string          `json:"title"`
	Group          string          `json:"group"`
	Level          string          `json:"level"`
	Met            bool            `json:"met"`
	Value          string          `json:"value"`
	Source         string          `json:"source"`
	Editable       bool            `json:"editable"`
	Why            string          `json:"why"`
	Fix            string          `json:"fix"`
	ReadOnlyReason string          `json:"readOnlyReason,omitempty"`
	Options        []SettingOption `json:"options,omitempty"`
}

type FailureGuide struct {
	Match string `json:"match"`
	Stage string `json:"stage,omitempty"`
	Title string `json:"title"`
	Why   string `json:"why"`
	Fix   string `json:"fix"`
}

type BuildSettingsView struct {
	Version int64          `json:"version"`
	Items   []SettingItem  `json:"items"`
	Guides  []FailureGuide `json:"guides"`
}

type TenantBuildSettings struct {
	TenantID              string
	ImageRepositoryPrefix string
	KeepImages            *bool
	Version               int64
}

type UpdateBuildSettingsRequest struct {
	ImageRepositoryPrefix string `json:"image_repository_prefix,omitempty"`
	KeepImages            *bool  `json:"keep_images,omitempty"`
	Version               int64  `json:"version"`
}

const (
	TitleKeepImages = "Keep built images"
	WhyKeepImages   = "On keeps each built image on the build host, which sending a built image to your own server needs. Off removes it after it reaches the cluster and saves disk."
	FixKeepImages   = "Turn it on before building an image you want to send to a server."

	TitleServerBuild = "Build images on this platform"
	WhyServerBuild   = "The platform turns your Dockerfile into an image and loads it into the cluster. If this is off, only images that are already built can be deployed."
	FixServerBuild   = "Local run: start the platform with scripts/run/dev.sh, which turns it on. Shared environment: an administrator sets build.server_enabled to true and chooses a build executor."
	ReadOnlyPlatform = "Set by the platform administrator in the platform configuration, because it decides where code runs and cannot be changed per tenant from here."

	TitleExecutor = "Where builds run"
	WhyExecutor   = "Host runs Docker on the machine that hosts the platform (development only). Isolated runs each build as a locked-down Kubernetes Job. Without one of them, no build can start."
	FixExecutor   = "Set build.server_executor to host for local development or isolated for a shared cluster."

	TitleImagePrefix = "Image repository prefix"
	WhyImagePrefix   = "Every built image is named prefix/service:run. The prefix decides where the cluster looks for the image: a plain name such as idp-local keeps it on the local node, a registry address such as registry.example.com/team pulls it from your registry. Without a prefix the image cannot be named and the build is refused."
	FixImagePrefix   = "Enter a lowercase name. Use idp-local for the local kind cluster, or your registry path for a shared cluster."
	OptionLocalLabel = "idp-local (local cluster, no registry)"
	OptionLocalValue = "idp-local"

	TitleImageGate = "Image security check"
	WhyImageGate   = "Every built image is checked before it can be deployed, so images with blocked findings never reach the cluster. If the check is not available the platform refuses to deploy built images."
	FixImageGate   = "Make sure the image-security feature is running and configured, then retry. The check is also run for the target environment, so choose an environment first."

	TitleCIBuild = "Build with GitHub Actions"
	WhyCIBuild   = "Optional. Lets GitHub build the image on its own runners and hand it to the platform through a registry."
	FixCIBuild   = "An administrator enables build.ci_enabled and lists the allowed registries in build.allowed_registries."

	MsgPrefixInvalid  = "image repository prefix must be lowercase letters, digits and . _ - / only, with no spaces, and at most 255 characters"
	MsgSettingsStale  = "build settings changed since you opened them, reload and try again"
	MsgPrefixRequired = "send image_repository_prefix, keep_images or both"
)

var failureGuides = []FailureGuide{
	{Match: "namespace must not be empty", Stage: "image_gate", Title: "The image check has no target environment",
		Why: "The image security check is run for the environment the image will be deployed to, and this run reached it without one.",
		Fix: "Pick an Environment on the Deploy form before deploying, then retry."},
	{Match: RuleBuildServerOff, Title: "Building on the platform is switched off",
		Why: "The platform is not allowed to build Dockerfiles right now.",
		Fix: "Start it with scripts/run/dev.sh for local builds, or ask an administrator to enable build.server_enabled. You can also deploy an image that is already built."},
	{Match: RuleBuildGateOff, Title: "The image security check is not available",
		Why: "The platform will not deploy an image it could not check.",
		Fix: "Start the image-security feature and retry."},
	{Match: RuleBuildGate, Title: "The image security check refused this image",
		Why: "The built image has findings your security policy blocks.",
		Fix: "Open the image's scan result, fix or update the flagged packages in your Dockerfile, then deploy again."},
	{Match: MsgBuildStalled, Title: "The build was interrupted",
		Why: "The platform stopped working on this run, for example the backend was stopped or could not reach its database, and the time limit passed before it could resume.",
		Fix: "Check that one backend is running and can reach the database, then retry."},
	{Match: RuleBuildTimeout, Title: "The build took too long",
		Why: "Builds stop at a time limit so one stuck build cannot block the others.",
		Fix: "Check the Build logs for a slow step such as a large download, then retry. An administrator can raise build.total_deadline_seconds."},
	{Match: RuleBuildProvenance, Title: "The source details are incomplete",
		Why: "The platform needs to know which repository and commit it is building so the image can be traced back.",
		Fix: "Pick the repository, branch and commit from the source picker instead of typing them."},
	{Match: "unable to prepare context", Stage: "build", Title: "The build folder was not found",
		Why: "The context directory you chose does not exist at this commit.",
		Fix: "Choose a context directory that exists in the repository at the selected commit."},
	{Match: "Cannot connect to the Docker daemon", Stage: "build", Title: "Docker is not running",
		Why: "Building locally needs the Docker engine on this machine.",
		Fix: "Start Docker, then deploy again."},
	{Match: "pull access denied", Stage: "build", Title: "Docker could not pull a base image",
		Why: "The Dockerfile starts from an image that is private or does not exist.",
		Fix: "Check the FROM line in the Dockerfile, or log in to that registry on this machine."},
	{Match: "exit status", Stage: "build", Title: "The Docker build failed",
		Why: "A step in the Dockerfile returned an error.",
		Fix: "Open Build logs, find the last failing step near the end, fix it in the Dockerfile, and deploy again."},
	{Match: "namespace quota", Title: "The environment has no room left",
		Why: "The namespace resource quota does not have enough free CPU or memory for this deployment.",
		Fix: "Lower the replicas or resource requests, or ask an administrator to raise the quota."},
}

func BuildFailureGuides() []FailureGuide {
	return slices.Clone(failureGuides)
}
