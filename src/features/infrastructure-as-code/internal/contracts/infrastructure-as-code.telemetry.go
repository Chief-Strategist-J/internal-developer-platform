/*
ALGORITHM & ARCHITECTURE BLUEPRINT: INFRASTRUCTURE AS CODE TELEMETRY NAMES (OB v4.0 II.2, V.1, VI.2, IX.2)

1. Purpose:
   - Single home for span, event and attribute names of the IaC edge, use-cases, pipeline steps, repository,
     outbound adapters and async continuation (runner drive, outbox relay).
2. Invariants:
   - Names are low-cardinality templates; identifiers (run id, stack key) go into attributes, never into names.
   - Only ids and enumerations are recorded: never inputs, plan documents, configs, tokens or error text.
   - Zero inline comments below this header.
*/

package contracts

const (
	TelemetryFeature     = "infrastructure-as-code"
	RoleService          = "service"
	RoleWorkflow         = "workflow"
	RoleRepository       = "repository"
	RoleAdapter          = "adapter"
	SpanServicePrefix    = TelemetryFeature + ".service."
	SpanHandlerRequest   = "infrastructure-as-code.handler.request"
	SpanRunnerRun        = "infrastructure-as-code.lifecycle.runner.run"
	SpanRunDrive         = "infrastructure-as-code.workflow.run.drive"
	SpanOutboxRelayRun   = "infrastructure-as-code.lifecycle.outbox_relay.run"
	SpanOutboxPublish    = "publish infrastructure-as-code.outbox"
	SpanDBTx             = "db.transaction infrastructure_as_code"
	SpanEnginePlan       = "POST iac-runner plan"
	SpanEngineApply      = "POST iac-runner apply"
	SpanEngineVerify     = "POST iac-runner verify"
	SpanEngineDrift      = "POST iac-runner drift"
	PeerSCM              = "iac-scm"
	SpanPublisherDeliver = "POST iac-publisher deliver"
	OpPreview            = "preview"
	OpCreateRun          = "create_run"
	OpApprove            = "approve"
	OpCancel             = "cancel"
	OpRelayOutbox        = "relay_outbox"
	OpDriveActive        = "drive_active"
	AttrRunID            = "iac.run.id"
	AttrRunStatus        = "iac.run.status"
	AttrStackKey         = "iac.stack.key"
	AttrCloud            = "iac.cloud"
	AttrEventType        = "event.type"
	AttrEventID          = "event.id"
	AttrRelayBatch       = "outbox.batch.size"
	AttrRelayRelayed     = "outbox.relayed"
	AttrDBSystem         = "db.system"
	AttrDBSystemValue    = "postgresql"
	AttrDBNamespace      = "db.namespace"
	AttrDBOperation      = "db.operation.name"
	AttrDBOperationTx    = "TRANSACTION"
	AttrDBNamespaceValue = "infrastructure_as_code"
	AttrAppRole          = "app.role"
	AttrAppFeature       = "app.feature"
	AttrPeerService      = "peer.service"
	PeerRunner           = "iac-runner"
	PeerPublisher        = "iac-publisher"
	EventStepOutcome     = "workflow.step"
	AttrStepName         = "step"
	AttrStepNext         = "next_status"
)
