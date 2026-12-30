export interface FormFieldText {
  readonly hint: string;
  readonly description: string;
  readonly empty: string;
  readonly create?: string;
  readonly createTitle?: string;
}

/** Texts for API-backed fields of generic create forms, keyed by form path and field name. */
export const FORM_FIELD_TEXTS: Readonly<Record<string, Readonly<Record<string, FormFieldText>>>> = {
  "/api/v1/deployments": {
    service_name: {
      hint: "The registered service that receives the new version. It links the release to its owner and history.",
      description: "Choose a registered service.",
      empty: "No services are registered yet. Use Create new service.",
      create: "+ Create new service",
      createTitle: "Create service"
    },
    environment: {
      hint: "The place where the version will run. It decides which rules and approvals apply.",
      description: "Choose an existing environment.",
      empty: "No environments exist yet. Use Create new environment.",
      create: "+ Create new environment",
      createTitle: "Create environment"
    },
    namespace: {
      hint: "The cluster space the application is placed in. It keeps this application apart from others.",
      description: "Choose a namespace visible to your tenant.",
      empty: "No namespaces are visible yet. Use Create new namespace.",
      create: "+ Create new namespace",
      createTitle: "Create namespace"
    },
    image_repository: {
      hint: "Where the built image is stored. The platform pulls the new version from here.",
      description: "Choose a repository used by an earlier deployment.",
      empty: "No earlier deployment has used an image repository yet. Deploy from a repository in the Deployment screen first."
    },
    image_digest: {
      hint: "The exact fingerprint of the image. It guarantees that exactly this build is released and nothing else.",
      description: "Choose a version of the selected repository.",
      empty: "Choose a repository first. It lists the versions that were deployed from it before."
    },
    strategy: {
      hint: "The recipe for how the release goes out, for example slowly to a few users first.",
      description: "Choose a saved strategy plan.",
      empty: "No strategy plans exist yet. Create one in Deployment strategies."
    },
    port: {
      hint: "The port the application listens on. Traffic is sent to it.",
      description: "Filled from the last deployment of this service. You can change it.",
      empty: ""
    },
    replicas: {
      hint: "How many copies of the application run. It follows the chosen strategy plan.",
      description: "Set by the strategy plan.",
      empty: ""
    },
    wait: {
      hint: "When on, the request returns only after the release finished instead of right away.",
      description: "Wait for the release to finish.",
      empty: ""
    }
  }
};
