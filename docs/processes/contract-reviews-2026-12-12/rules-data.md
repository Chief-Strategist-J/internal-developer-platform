# Data Contract v2.0 rule list (all MUST; contract has no SHOULD; waivers per Integration Contract 0.5 - not read)
Severity mapping used by this review (contract defines only: broken INV-xx = S1 incident, DC-176 drift = S1; everything else MUST blocks merge):
S1 = tenant isolation / security / integrity-invariant (INV-01..14, DC-52,65,72-74,170,171,176 etc.); S2 = other MUST structural/data rule; S3 = process/evidence artifacts.
DC-01 three gates: every rule exists at DB (gate 3) | check: constraint exists for each rule
DC-02 representable==valid | DC-03 reject never repair | DC-04 readers trust contract | DC-05 one owner/writer/truth
DC-10 declare entity in context.yml before migration/type/query
DC-11 every column declares type,null(+reason),default,normalize,constraints,mutability,data_class
DC-12 every invariant names enforcer (constraint/trigger/_transition/FLOW_CHECK_*)
DC-13 domain types/ingress/error maps generated from declaration (no hand parallel defs)
DC-14 entity declares nature (entity|value|ledger|lookup|projection)
DC-15 criticality classification (money, identity, audit, tenant placement, provisioning, personal/secret => critical)
DC-16 authoring order (field contract, invariants, negative tests first, DDL, security, error map, FLOW_CHECK, migration bundle, review, prod-shaped run)
DC-17 canonical DDL order for critical tables (identity, natural key, business, lifecycle ts, trace/audit, keys, refs, checks, indexes, triggers, RLS+grants, COMMENTs)
DC-18 critical tables: no CASCADE; no jsonb business field; sync replication RPO 0; writes via conditional update/owning service; history not current-only; every column negative-tested; canary wave
DC-19 review checklist signed by two reviewers
DC-20 five id roles: id uuidv7 (internal), public_id (prefix+random, not derived from id), tenant_id (from verified identity), source+external_id UNIQUE(tenant,source,external_id), correlation_id
DC-21 immutability trigger on id, public_id, tenant_id, correlation_id
DC-22 UNIQUE(tenant_id,id) on every tenant-scoped table
DC-23 one role per identifier; no concatenated ids
DC-24 no sequences for distributed entities (lookup natural codes exempt)
DC-25 identifiers don't encode location | DC-26 big ints as strings in JSON | DC-27 idempotent generation | DC-28 routing key before query
DC-30 NOT NULL default; nullable has reason; no magic values (-1,0,'',N/A,infinity dates)
DC-31 exact types: timestamptz, date, tstzrange [) + NOT isempty, boolean NOT NULL, uuid, no floats for money/count/id
DC-32 money bigint minor units + char(3) currency + currency lookup FK
DC-34 text: len_ck, trim_ck, nonempty_ck, nfc where supported; no structured data in text
DC-35 enums: lookup FK or CHECK IN; stable codes; unknown tolerated by readers
DC-36 no flag clusters, tagged unions need variant CHECK, together-fields num_nulls CHECK, no overloaded fields
DC-37 jsonb: only declared optional ext data; jsonb_typeof='object' CHECK; schema_version key
DC-38 DOMAIN types for reused rules | DC-39 derived values generated/trigger columns
DC-40 normalizer declared in context.yml | DC-41 one owner per normalizer | DC-42 {key}_raw,{key},{key}_norm_version + UNIQUE(tenant,key) | DC-43 pure idempotent | DC-44 binary collation on identity cols | DC-45 hash keys named alg | DC-46 no fuzzy identity | DC-47 security keys exact constant-time | DC-48 normalizer change = new version | DC-49 caches key on tenant+canonical+version
DC-50 every table PK; every natural key UNIQUE; constraint names {table}_{cols}_{pk|uk|fk|ck|ex}; no auto names; PK/UK include partition/shard key
DC-51 tenant-safe composite FKs (tenant_id,parent_id) ON DELETE RESTRICT + leading index; CASCADE only true ownership listed in field contract
DC-52 no cross-feature FK; store b_public_id; local projection {b}_ref; FLOW_CHECK_*_ORPHAN_*; on_target_deleted declared
DC-53 M:N join table composite PK | DC-54 time-bound EXCLUDE | DC-55 hierarchies | DC-56 no polymorphic refs (num_nonnulls)
DC-57 derived copies declared with source, mechanism, rebuild, staleness + invariant query
DC-58 declared max fan-out | DC-59 unbounded entities partitioned + keyset pagination
DC-60 states in lookup/CHECK; transitions in {entity}_transition table; trigger rejects unlisted; parity test
DC-61 transition = conditional UPDATE (status=$from AND version=$expected)
DC-62 every mutable table version bigint NOT NULL incremented by trigger; update states version; 0 rows = conflict (412)
DC-63 created_at/updated_at by trigger (tx timestamp); created_by/updated_by from session setting
DC-64 history model declared; critical => not current-only
DC-65 ledgers append-only: UPDATE/DELETE revoked from app roles AND trigger raises; corrections as new entries; stored balance = sum invariant check
DC-66 soft delete: uniform deleted_at, partial unique indexes WHERE deleted_at IS NULL
DC-70 tiers pooled/dedicated/cell; no schema-per-tenant
DC-71 local tenant_ref(tenant_id,status) projection; tenant tables FK to it ON DELETE RESTRICT; writes check status='active'
DC-72 RLS ENABLE+FORCE on every tenant table with USING + WITH CHECK policy {table}_tenant_isolation on current_setting('app.tenant_id')::uuid
DC-73 SET LOCAL app.tenant_id per transaction (not session); missing setting fails (cast raises)
DC-74 app roles don't own tables, no BYPASSRLS; migration/platform roles separate
DC-75 global-reference tables no tenant_id, read-only to features
DC-76 no multi-tenant reads in one tx; support role audited
DC-77 placement map | DC-78 residency | DC-79 per-tenant limits
DC-80 partitioning when large / retention by drop; partition key in every PK/UK; no default-partition rows
DC-81 shard key tenant_id | DC-82 co-location | DC-83 no distributed tx | DC-84 directory routing | DC-85 no cross-shard queries | DC-86 global uniqueness registry | DC-87 reference data on every shard | DC-88 tenant move | DC-89 capacity/skew
DC-90 each read path declares strong|session|bounded (default strong) | DC-91 lag measured | DC-92 replicas read-only | DC-93 replay conflicts declared | DC-94 opaque commit positions | DC-95 durability per class (ledger/audit sync replication) | DC-96 single writer failover | DC-97 multi-region | DC-98 other read copies
DC-100 fromApi Result, strict, unknown fields rejected | DC-101 declared normalizers at ingress | DC-102 staging+quarantine tables per external source | DC-103 tenant from verified binding | DC-104 one definition of valid (generated/tested) | DC-105 constraint-name -> domain error map; CI fails for unmapped constraint | DC-106 upsert conflict target = one unique constraint, only if newer, never clear absent col
DC-110 expand/migrate/contract | DC-111 NOT VALID then VALIDATE with deadline
DC-112 backfills batched/resumable/idempotent/post-check
DC-113 migration bundle: up (lock_timeout+statement_timeout), down or forward-only, data check, lock impact, replica impact, backfill plan, compat N/N-1
DC-114 wave rollout | DC-115 replica-aware schema changes | DC-116 normalizer upgrade
DC-117 migration file layout {ts}_{verb}_{object}.up/.down/.check/.meta.yaml; reference/ and seeds/ dirs; one concern per file; immutable once applied; up sets lock_timeout/statement_timeout; non-tx files marked transactional:false; schema-qualified names
DC-118 lock-safe recipes (NOT VALID FK/CHECK, CREATE INDEX CONCURRENTLY, no type change in place, ...)
DC-119 runner: advisory lock, schema.lock checksum compare, .check.sql run, refuse seeds in prod, no auto down in prod
DC-119a reference seeds = migrations idempotent upsert by code; env seeds dev/test never prod; factories; fixtures; masked snapshots
DC-120 FLOW_CHECK_{ENTITY}_{INVARIANT} returning violating rows: orphan, state/data disagreement, derived drift, ledger balance, canonical dup, directory, placement, tenant ref
DC-121 replica results confirmed on primary | DC-122 interval M-111 | DC-123 fix = constraint + negative test | DC-124 reconciliation
DC-130 data_class on every column; personal/secret never in keys; secrets never stored (refs to secret manager) ; personal in immutable stores per-subject-key encrypted
DC-131 retention.period + source + mechanism per entity
DC-132 erasure list from registries | DC-133 legal holds | DC-134 tenant offboarding
DC-140 test tiers: negative test per named constraint (direct insert bypassing app), round-trip, valid/invalid generators, state parity, concurrency, migration, scale
DC-141 tenancy tests: A cannot read/write B; no-context tx fails; connection reuse; app roles cannot bypass RLS
DC-142 sharding tests | DC-143 replica tests | DC-144 deletion tests
DC-150 cache: no write-behind; no write-through for critical; invalidate after commit via outbox
DC-151 cache policy per entity in field contract; no secrets/strong reads cached
DC-152..155 cache keys tenant-scoped, versioned values/tombstones, TTL+jitter, stampede protection | DC-156..161 cache capacity/failure/security/verify
DC-170 role model {f}_owner,{f}_migrator,{f}_app,{f}_reader,{f}_support,cdc_{f},backup,platform_breakglass; svc_<feature> login holds _app; svc_outbox_relay holds cdc_; no superuser
DC-171 REVOKE ALL on schema public from PUBLIC; REVOKE CREATE on every schema except migrator; default privileges; secret cols via column privileges/views; grants only in migrations
DC-172 fixed search_path per role; SECURITY INVOKER default; SECURITY DEFINER sets search_path with pg_temp last; extension allow-list
DC-173 bound params only; dynamic identifiers allow-listed + quoted; raw SQL only in queries/
DC-174 TLS verify-full; SCRAM; no public endpoints | DC-175 encryption at rest; envelope enc per subject/tenant
DC-176 audit DDL/grant changes to append-only store outside DB; drift check roles/grants/RLS/functions/extensions (diff = S1)
DC-177 no param logging for classified columns; no SELECT *; no prod personal data in non-prod
DC-178 per-role connection limit, statement_timeout, lock_timeout, idle_in_transaction_session_timeout
INV-01..INV-14 invariants (tenant_id=tenant_ref + RLS; one owner; no cross-schema FK; id immutable; natural key unique; state change follows transition + version++; ledger append-only + balance=sum; state change has outbox row same tx; one writable copy; cache bound; derived rebuildable; constraints named+validated+mapped; erasure proof; roles only migration-granted privileges). Broken = S1 incident.
XVI.4 edge: migration version prefix unique across feature (H-76a); runner refuses older-than-applied; previous release treats unknown value as unknown.
Part XV matrix: how each is checked (catalog check, lint, CI).
Appendix A/B/C: formulas M-160..170, E-01..E-80 - measurement equations, not persistence-layer checkable (grep-skimmed only).
