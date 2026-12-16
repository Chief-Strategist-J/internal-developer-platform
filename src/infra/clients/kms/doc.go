/*
Package kms provides envelope encryption (AES-256-GCM DEK wrapped by a KMS KEK).

Invariants:
  - AAD is mandatory on every encrypt/decrypt; build it with BuildAAD (tenant, secret, version).
  - DEKs and engine-owned buffers are zeroized after use; callers must call DecryptedPayload.Zeroize.
  - Time comes from an injected Clock; the engine never reads the wall clock.

shortcut: zeroization is best-effort; Go's GC may have copied buffers before they are wiped and
string/base64 forms of key material cannot be wiped, upgrade to an mlock'd arena or an HSM-held DEK
if the threat model includes process memory disclosure.
*/
package kms
