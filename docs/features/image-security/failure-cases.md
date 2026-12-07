# Image Security — Failure Cases & Runbooks

## FC-01: Scanner or Attestor Unavailable (`#runbook-scanner-unavailable`)
- **Trigger**: OCI/Artifact Analysis or Cosign/BinAuthz endpoint returns 5xx, times out, redirects cross-host (`I-146`), or exceeds 4 MiB response cap (`I-147`).
- **Behavior**: Fail-closed (`errors.NewDownstreamUnavailableError`); admission verdict is `Admitted: false`, `ScanStatus: BLOCKED`.
- **Kill Switch**: `enable_image_security_scanner`, `enable_image_security_verifier` (disabling forces fail-closed block).

## FC-02: Unattested Pod Slot or Tag-Only Reference (`#runbook-slot-violation`)
- **Trigger**: Any `initContainer`, `nativeSidecar`, or `imageVolume` uses a mutable tag or lacks verifier attestation in production.
- **Behavior**: Rejected with `IMG-02` / `A01` violation details.

## FC-03: Expired Waiver or Unresolved `PRIO_0`/`PRIO_1` (`#runbook-cve-block`)
- **Trigger**: Active-in-the-wild (`PRIO_0`), public-POC (`PRIO_1`), or embedded secret without valid non-expired waiver/VEX.
- **Behavior**: Blocked at admission and recorded in `image_security.image_scans` + `image_security.image_scan_transitions`.

## FC-04: Scanner Redirect Block (`I-146`) or Idempotency Store Unavailable (`#2026-12-07`)
- **Trigger**: External OCI/Artifact Analysis scanner issues HTTP 3xx redirect (`resilience.NewHTTPClient` `BlockRedirects`) or `PostgresIdempotencyStore` DB is unreachable during write mutations.
- **Behavior**: Scanner request fails closed without following redirect; mutating API requests return `503` instead of falling back to process memory.
