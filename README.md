# Nexus

**Your machines. One cluster.**

A personal distributed computing platform for running independent tasks across trusted laptops, desktops, and servers, with resource-aware scheduling, durable job state, failure recovery, and distributed observability.

> **Status: In development — runnable scaffold, not a distributed executor.** A loopback-only Go controller status service, read-only CLI, worker configuration checks, tested domain/scheduling foundations, and React development console are implemented. No jobs execute, workers enroll, or durable state is stored. No execution, recovery, or performance result is claimed.

**Design revision:** v0.2 · 2026-12-08 · service version `0.2.0-dev`

**First usable target:** one Go controller dispatching bounded Linux process tasks to explicitly enrolled, trusted workers.

## Contents

- [Implemented scaffold](#implemented-scaffold)
- [Local development](#local-development)
- [Scaffold verification](#scaffold-verification)
- [Product scope](#product-scope)
- [Architecture](#architecture)
- [Trust and execution boundaries](#trust-and-execution-boundaries)
- [Worker identity and connectivity](#worker-identity-and-connectivity)
- [Job and attempt model](#job-and-attempt-model)
- [Scheduling and resource accounting](#scheduling-and-resource-accounting)
- [Leases, fencing, and retries](#leases-fencing-and-retries)
- [Execution and artifact lifecycle](#execution-and-artifact-lifecycle)
- [Persistence and controller recovery](#persistence-and-controller-recovery)
- [Proposed interfaces](#proposed-interfaces)
- [Failure semantics](#failure-semantics)
- [Security](#security)
- [Observability](#observability)
- [Deployment and operations](#deployment-and-operations)
- [Validation strategy](#validation-strategy)
- [Implementation milestones](#implementation-milestones)
- [Proposed repository layout](#proposed-repository-layout)
- [Relationship to Neuron](#relationship-to-neuron)
- [Architecture decisions and evolution](#architecture-decisions-and-evolution)

## Implemented scaffold

- **Controller:** finite HTTP/shutdown timeouts, loopback-only binding, JSON process logs, and graceful shutdown. `GET /healthz`, `/version`, and `/api/v1/status` report `service: "nexus-controller"`, `live: true`, `ready: false`, and `status: "development"`. `/readyz` returns `503 not_ready`. Product APIs and metrics return `501`; no work is accepted.
- **CLI:** `nexus status` queries the real controller with a finite deadline and strict response validation. It rejects remote URLs and redirects, does not use proxy settings, and bounds response size. `--require-ready` returns nonzero for the scaffold.
- **Worker:** version and configuration validation only. Starting without `--validate` explicitly fails as unimplemented; it never enrolls or launches tasks.
- **Domain/scheduling:** bounded task validation, overflow-safe resource accounting, legal local state transitions with separate cancellation intent, retry predicates, fencing/lease value checks, and pure eligibility/CPU-memory pressure ranking with stable worker-ID ties.
- **Protocol:** `api/proto/nexus/v1/worker.proto` is a provisional contract skeleton validated by `protoc`, not generated clients, a complete wire-stable specification, or a running gRPC service.
- **Console and checks:** React/TypeScript real-controller status, refresh/outage/recovery handling, responsive layout, unit/race/executable/browser tests, Make targets, and Linux CI.

The pure scheduler does **not** reserve resources or run a scheduling loop. State/lease helpers validate local values, not durable authority, actual termination, or clock behavior across suspended hosts. Store/executor/artifact/worker interfaces do not provide SQLite, execution, blob transfer, enrollment/mTLS, dispatch, retries, or recovery. Metrics and traces are deferred.

The architecture sections after these development instructions describe the **target system**, not additional shipped behavior.

## Local development

Requires Go **1.27+**, Node **22.12+**, npm, and Make. Use Go on `PATH`, or supply `GO=/absolute/path/to/go` to Make. `make check` additionally requires `protoc` (validated with **36.2**); override its path with `PROTOC=/absolute/path/to/protoc`. The scaffold needs no database, credentials, cgroups, or worker hosts and runs locally on macOS as well as Linux.

From the repository root:

```sh
make web-install build
./bin/nexus-controller --validate
./bin/nexus-worker --validate
./bin/nexus-controller
```

In a second terminal:

```sh
./bin/nexus status
make web-dev
```

Open **http://127.0.0.1:5174**. The backend defaults to **127.0.0.1:8090**. A live controller must still display **Not ready**. `./bin/nexus status --require-ready` intentionally exits nonzero; `./bin/nexus-worker` intentionally fails without starting execution.

For custom ports, run `./bin/nexus-controller --listen 127.0.0.1:8092 --shutdown-timeout 5s`, query with `./bin/nexus status --controller http://127.0.0.1:8092 --timeout 3s`, and start the console with `NEXUS_API_TARGET=http://127.0.0.1:8092 npm --prefix web run dev -- --port 5176`. Controller shutdown timeout must be positive and at most `30s`.

Backend listeners require literal loopback IPs and explicit ports. CLI/API-target URLs must use loopback HTTP origins with explicit ports and no credentials, path, query, or fragment. Vite dev/preview listeners reject public-host overrides. These restrictions do **not** implement authentication; do not publish or reverse-proxy this development service.

`npm --prefix web run build` checks TypeScript and creates `web/dist`. `npm --prefix web run preview` serves those assets locally on port **4174**, using the same API-target setting. Preview is a verification server, not a production deployment.

## Scaffold verification

Install dependencies and Playwright's Chromium once, then run the complete repeatable checks:

```sh
make web-install
npm exec --prefix web -- playwright install chromium
make check integration
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./...
```

`make check` checks Go formatting, vets/builds all three commands, runs uncached Go tests with the race detector, validates the protobuf descriptor, and runs frontend unit tests, TypeScript checks, and production builds. `make integration` runs executable integration tests and the browser suite. The race detector requires a supported native Go/C toolchain. On Linux, Playwright may require `playwright install --with-deps chromium`; CI installs those dependencies.

If Chrome is already installed, `PLAYWRIGHT_CHANNEL=chrome make integration` uses it instead. `make proto-check` writes the ignored descriptor to `build/nexus.pb`; no generated Go code is checked in. `make fmt` formats Go sources; `make test` runs Go tests without the race detector.

Executable tests build the real controller, worker, and CLI and verify status/readiness, disabled operations, listener/URL restrictions, CLI errors, and graceful process shutdown. Browser tests launch the real backend and Vite, check status/refresh, 1440/390/320px layouts, backend outage/restart, invalid readiness responses, and production preview. Processes and temporary binaries are cleaned up. This suite does **not** test a functioning worker cluster, cgroups, durable recovery, or job/artifact execution.

## Product scope

Nexus should make spare compute on machines you own usable through one explicit job interface. An operator submits independent work, the controller selects a compatible worker, and the result remains inspectable even if a worker disconnects.

Useful initial workloads include test shards, batch data conversion, parameter sweeps, offline evaluations, and independent inference batches. A workload must already be independent or explicitly divided into separate tasks.

### Intended capabilities

- Explicit worker enrollment, identity, capabilities, and heartbeats.
- Durable jobs and attempts with bounded execution, cancellation, and retries.
- CPU/memory-aware placement with clear reasons when work cannot be scheduled.
- Streamed progress/logs and verified output artifacts.
- A shared control API for a CLI and later React/TypeScript dashboard.
- A recovery model that admits uncertainty instead of claiming exactly-once execution.

### Non-goals for the first release

- Automatically splitting arbitrary programs into distributed work.
- Shared RAM, transparent filesystem coherence, distributed GPU memory, or arbitrary remote code from untrusted users.
- Multi-controller consensus, high availability, autoscaling cloud fleets, or a Kubernetes replacement.
- Arbitrary workflow DAGs, preemption, live process migration, or long-lived services.
- Exactly-once side effects in external systems.

Open-source distribution is the product direction. A license has not yet been selected; this README does not grant an unstated license.

## Architecture

```mermaid
flowchart LR
  User["CLI / React dashboard"] --> API["Controller HTTP API<br/>authentication and validation"]
  API --> Scheduler["Scheduler and reconciler"]
  Scheduler --> DB[("Local SQLite<br/>jobs, attempts, leases, events")]
  API --> Artifacts["Controller artifact store<br/>bounded local filesystem"]
  Worker["Go worker<br/>outbound mTLS connection"] --> RPC["Controller gRPC API"]
  RPC --> Scheduler
  Worker --> Runner["Process executor<br/>limits and cancellation"]
  Runner --> Task["Trusted task process"]
  Worker --> Artifacts
  API --> Telemetry["Metrics, traces, structured events"]
  RPC --> Telemetry
```

The control API, scheduler, lease reconciler, worker RPC service, and metadata store run in one Go controller. Each worker is a separate Go process on an enrolled machine.

The controller is authoritative for desired task state, placement, attempt generations, lease grants, and accepted results. A worker is authoritative only about its local observations. Worker reports do not overwrite durable controller decisions.

### Control and data paths

- **Control:** bounded HTTP/JSON for operators and Protocol Buffers/gRPC for workers.
- **Execution:** local process launch, monitoring, resource enforcement, and termination on the worker.
- **Artifacts:** authenticated, quota-limited transfer to controller-managed local storage, kept outside SQLite.
- **Observability:** structured events, OpenTelemetry traces, and Prometheus metrics; none is the source of scheduling truth.

The initial task executor targets Linux so resource and process-tree cleanup can have a concrete contract. macOS/Windows workers and GPU execution are later capability-specific work, not implied cross-platform support.

## Trust and execution boundaries

The initial cluster has one trusted operator or team controlling both task submission and worker enrollment.

**A worker can read task inputs and execute task code. A submitted process may access anything allowed by its OS identity.** Transport authentication does not make an untrusted machine safe, and the initial process executor is not a hostile-code sandbox.

Initial executor constraints:

- Run under a dedicated, non-root worker account.
- Use an explicit executable and argument array, not implicit shell command interpolation.
- Execute inside a per-attempt directory with an explicit environment allowlist.
- Reject arbitrary host paths, privileged operations, and inherited controller/worker credentials.
- Use Linux cgroups v2 for resource enforcement and process-tree termination; workers lacking the required delegation do not advertise the bounded-process capability.
- Do not launch a task whose requested isolation or limit cannot be enforced.

Filesystem/network isolation beyond ordinary OS permissions needs a separate container/sandbox executor. It is not provided by a working-directory convention. Mutually untrusted users and public job submission are outside this baseline.

Environment filtering also does not hide files readable by the worker's OS identity. Trusted task code must not be treated as credential-isolated; a stronger executor requires separate identities or a sandbox and an explicit secret boundary.

## Worker identity and connectivity

### Enrollment

1. An administrator issues a short-lived, single-use enrollment token bound to a worker record.
2. The worker generates its private key locally and submits a certificate request over server-authenticated TLS.
3. The controller atomically consumes the token and issues a short-lived worker certificate.
4. The worker reconnects using mutual TLS. The certificate identity must match its worker ID.
5. The controller validates protocol version and reported executor capabilities before making the worker eligible.

Store token verifiers, certificate metadata, and revocation state, not reusable plaintext enrollment tokens. Private CA and worker keys live in restricted files outside the repository and database.

### Connectivity and health

Workers initiate outbound connections; the controller does not SSH into hosts or require inbound worker ports. An authenticated worker control stream carries heartbeats, task offers, acknowledgments, lease renewals, cancellation, and reconciliation messages.

Messages carry a protocol version, worker ID, session ID, controller epoch, and correlation/message ID. Duplicate delivery must be safe. Session replacement fences the previous connection.

Initial timing defaults to validate during implementation:

- Heartbeat every **5 seconds**, with jitter.
- Mark a worker suspect after **15 seconds** without a valid heartbeat.
- Attempt lease duration **30 seconds**, renewed every **10 seconds**.
- Task termination grace **5 seconds**, followed by process-tree kill.

These are proposed defaults, not tested availability guarantees. Enforce valid timing relationships and finite bounds. A heartbeat is evidence of connectivity, not authorization to extend a task lease; lease renewal requires an explicit durable grant.

Ordinary RPCs need explicit deadlines, and stream sessions need heartbeat/reconnect policies. [gRPC deadlines](https://grpc.io/docs/guides/deadlines/) do not stop child processes automatically; the worker must implement that cleanup.

## Job and attempt model

Keep user intent separate from individual executions.

- **Job:** a submission grouping one or more independent tasks, owner, idempotency key, and aggregate state.
- **Task:** immutable executable/args, input manifest, output declarations, resource request, timeout, worker constraints, and retry policy.
- **Attempt:** one placement of one task on one worker, identified by a unique attempt ID and monotonically increasing task generation.
- **Lease:** authorization for that attempt to continue until its bounded expiry; tied to controller epoch, worker session, and attempt generation.
- **Artifact:** an immutable blob with digest, size, owner, and staged/committed state.
- **Event:** an append-only record of an accepted state transition and its sequence.

### Task state

```mermaid
stateDiagram-v2
  [*] --> QUEUED
  QUEUED --> LEASED: transactional placement
  LEASED --> RUNNING: worker start accepted
  RUNNING --> SUCCEEDED: verified result committed
  LEASED --> RETRY_WAIT: safe retry permitted
  RUNNING --> RETRY_WAIT: safe retry permitted
  RETRY_WAIT --> QUEUED: backoff elapsed
  LEASED --> UNKNOWN: lease lost / ambiguous execution
  RUNNING --> UNKNOWN: lease lost / ambiguous execution
  UNKNOWN --> RETRY_WAIT: explicit retry authorization
  UNKNOWN --> FAILED: operator resolves
  UNKNOWN --> CANCELLED: cancelled intent and stop confirmed
  LEASED --> FAILED: rejected / attempts exhausted
  RUNNING --> FAILED: non-retryable failure
  QUEUED --> CANCELLED
  RETRY_WAIT --> CANCELLED
  LEASED --> CANCELLING
  RUNNING --> CANCELLING
  CANCELLING --> CANCELLED: stop confirmed
  CANCELLING --> UNKNOWN: stop unconfirmed
  SUCCEEDED --> [*]
  FAILED --> [*]
  CANCELLED --> [*]
```

`UNKNOWN` is an execution-outcome state requiring an explicit policy or operator decision; it must not be disguised as a confirmed failure or cancellation. Attempt history additionally distinguishes rejection, exit failure, lease loss, timeout, and cancellation.

Terminal task state is immutable. Retry creates a new attempt; it never rewrites a previous attempt as if it had not happened.

A job is successful only when every task succeeds. Otherwise expose active work, unresolved `UNKNOWN` tasks, and final failures/cancellations separately; a partially completed job is not success. Persist cancellation intent independently of attempt state so lease-loss recovery cannot accidentally retry cancelled work.

A submission idempotency key is scoped to the owner and retained with the submission. Reusing the key with the same normalized specification returns the existing job; a different specification returns `409`. This prevents duplicate submissions, not duplicate execution after a failure.

## Scheduling and resource accounting

### Initial policy

Use oldest-runnable-first scheduling among independent tasks. Skip tasks that cannot currently fit, recording the reason; FIFO is not a promise that an oversized task can never starve.

Filter workers by:

- Current enrolled identity, healthy session, accepted protocol, and non-draining status.
- OS/architecture and executor capabilities.
- Required operator-managed labels and local policy.
- Allocatable CPU, memory, workspace capacity, and active-attempt limit.

Then choose the worker with the lowest reserved-to-allocatable resource pressure, using a stable worker-ID tie-breaker. Compute pressure from the maximum of reserved CPU and memory fractions; do not compare raw bytes with CPU units.

### Reservations and enforcement

In one short SQLite transaction:

1. Recheck task eligibility and worker session/generation.
2. Recheck resource availability against committed reservations.
3. Increment task generation and create its attempt, lease, and reservations.
4. Persist the dispatch event/outbox entry.
5. Commit before sending a task offer.

Reservations include offered-but-not-yet-started attempts. Concurrent scheduling cannot oversubscribe the same advertised capacity through a read-then-write race.

Workers independently validate local capacity and enforce accepted limits using their executor. CPU requests are admission units; configure CPU quota and memory limits explicitly, including whether CPU bursting is allowed. Reserve headroom for the OS and worker.

Host free-memory telemetry is advisory and cannot be added to already reserved capacity as though it were new capacity. External host processes can still create contention; report resource-enforcement exits distinctly.

Reject an unsatisfiable specification or leave it pending with a precise reason; never silently reduce requested resources. Initially there is no preemption, overcommit, fractional GPU sharing, or automatic cloud provisioning.

GPU tasks require a later executor contract with exclusive device allocation, runtime compatibility, and enforceable visibility. Do not infer GPU support from a machine having a GPU.

## Leases, fencing, and retries

### Lease mechanics

The controller commits a lease grant before sending it. A worker may start only with a current epoch/session/attempt-generation tuple and an unexpired local lease budget.

Lease exchanges use a worker-initiated poll/renew request. The worker starts its local monotonic timer when sending that request and measures the returned grant duration from that point, not from receipt. The controller returns no more than the remaining duration of the committed lease; redelivering an older offer must not reset it to a full lease duration. Match each grant to its initiating request, and reject it if it arrives after that budget.

The controller stores the corresponding durable expiry and uses local monotonic timers while running; persisted wall-clock timestamps are for recovery/audit, not permission to extend a live grant after a clock jump. Worker clock and controller clock values are not directly compared. Lease renewal updates durability before its acknowledgment is sent.

If renewal stops, the worker must terminate the entire attempt process group/cgroup when its local budget expires. A lost network connection is not permission to run indefinitely.

Suspend/resume, long host pauses, and timer drift require conservative expiry checks before resuming local work. The implementation must document its clock/host assumptions and test them; no timer protocol can prove immediate termination on a frozen or compromised host.

### Fencing and result acceptance

Every start, renewal, status update, artifact publication, and completion carries the tuple:

`controller_epoch / task_id / attempt_generation / worker_session_id`

The controller accepts a mutation only if the tuple matches current durable state and the lease is valid. Stale or duplicated messages are acknowledged as stale/idempotent as appropriate; they cannot overwrite a newer result.

Fencing protects **controller-managed state**. It cannot revoke a write already made to an external database, stop a physically paused host instantaneously, or guarantee two process lifetimes never overlap. External systems need their own idempotency keys or fencing support.

### Retry policy

- Default `max_attempts` is **1**. Automatic retries require an explicit retry-safe task declaration and a finite attempt budget.
- Retry eligible failures with bounded exponential backoff and jitter.
- Do not retry user cancellation, invalid specifications, incompatible environments, or deterministic non-retryable failures.
- For ambiguous execution, retain `UNKNOWN` unless the task explicitly authorizes retry after lease loss and has remaining attempts.
- Before an ambiguous retry, wait out the old lease and termination grace; retain reservations until stop is confirmed or that quarantine passes.
- Mark possible duplicate execution in attempt history even when retry is allowed.

**Retries use an at-least-once attempt model, not exactly-once execution.** A task can execute more than once; finite retry budgets and persistent failures do not guarantee eventual execution or completion. Without retries, a task can remain unresolved after a failure rather than completing. Side-effecting jobs should use application-level deduplication or manual resolution.

## Execution and artifact lifecycle

```mermaid
sequenceDiagram
  participant U as User
  participant C as Controller
  participant D as SQLite
  participant W as Worker
  U->>C: Submit job with idempotency key
  C->>D: Persist tasks
  C->>D: Commit attempt, lease, reservation, outbox
  W->>C: Poll with authenticated session
  C-->>W: Offer leased attempt
  W->>W: Validate, stage inputs, start bounded process
  W->>C: Start acknowledgment and lease renewals
  W->>C: Bounded log batches and progress
  W->>C: Stage output blobs with digests
  W->>C: Complete with current fencing tuple
  C->>D: Atomically accept result and release reservation
  C-->>W: Completion acknowledgment
  W->>W: Clean up local attempt directory
  U->>C: Inspect result and download artifacts
```

### Inputs and execution

Initial inputs are uploaded immutable files, referenced by digest and declared relative destination. The controller authorizes access to each blob; knowing a digest does not grant access.

The worker verifies digests and sizes, materializes only safe relative paths, and rejects traversal and symlink escapes. Start with individual files rather than arbitrary archive extraction. Executables must be available through an operator-approved task environment; Nexus does not initially install arbitrary dependencies.

Apply one total attempt timeout covering input staging, execution, and output upload, plus bounded termination cleanup. A heartbeat does not extend the task's requested runtime budget.

### Logs

Tag chunks with attempt ID, stream, and monotonic sequence. Bound chunk size, upload rate, per-attempt retained bytes, and local spool size. On reconnect, resume from the last accepted sequence; report gaps/truncation rather than claiming a complete log.

Separate log/event retention from task-state durability. A slow dashboard or log consumer must not stall lease renewal or create unbounded worker memory.

### Output publication

1. Upload to an attempt-scoped staging location with owner authorization and quotas.
2. Verify byte count and content digest; never trust only the worker's supplied hash.
3. Flush verified blob contents, atomically promote them into immutable storage on the same filesystem, and synchronize the containing directory before publishing a durable manifest.
4. In one database transaction, check current fencing/lease state, commit the result manifest, mark success, and release the reservation.
5. Acknowledge completion only after the transaction commits.

Blob promotion and SQLite are not one cross-filesystem transaction. Unreferenced verified blobs after a crash are garbage-collection candidates; a result manifest must never reference an unverified/missing blob. Garbage collection must exclude active staging/finalization and use a grace period.

A repeated completion with the same accepted tuple/manifest returns the existing result. A conflicting or superseded completion is rejected. Artifacts are immutable per attempt; a retry cannot overwrite the earlier attempt's outputs.

The idempotent acknowledgment path checks an already committed result before requiring a currently live lease. It may confirm that prior result after lease expiry; it must not accept a new result from an expired attempt.

### Cancellation

For queued work, commit cancellation without dispatch. For active work, persist `CANCELLING`, stop renewals, send cancellation, and request graceful termination followed by cgroup kill.

Report `CANCELLED` only after no-start or process-tree termination is confirmed. If contact is lost, report an unknown outcome and the lease/quarantine state. If success committed before cancellation, return the already terminal result instead of rewriting history.

Cancellation intent suppresses all automatic retries, including after an unconfirmed stop. Retrying intentionally cancelled work requires a new user submission.

## Persistence and controller recovery

### Durable storage

Use one local SQLite database for jobs, tasks, attempts, workers/sessions, leases, reservations, artifact manifests, submission keys, ordered events, and a dispatch outbox.

Enable foreign keys, migrations, WAL mode, `synchronous=FULL`, a bounded busy timeout, and short write transactions. One active controller owns the database and its storage. [SQLite WAL](https://sqlite.org/wal.html) is not supported as a multi-host coordination database over a shared network filesystem.

Events describe accepted changes; they are not a separate event-sourced authority. Update state, its event, and any outbox entry in the same transaction.

The dispatcher reads committed outbox records and delivers at least once. Workers deduplicate offers by attempt identity. Unacknowledged offers are retried within the existing lease, not converted into new attempts automatically.

### Restart and reconciliation

1. Acquire exclusive controller ownership; do not permit two schedulers against the same state.
2. Apply migrations and create a new durable controller epoch.
3. Fence all earlier-epoch mutations. Mark their active attempts as recovering/uncertain; do not trust an old completion as a new result.
4. Rebuild reservations from durable active/uncertain attempts, not live heartbeat totals.
5. Re-enroll sessions on authenticated reconnect; require workers to stop/fence old-epoch work and reconcile local attempts before accepting new placements.
6. Quarantine old assignments for at least one full maximum lease interval plus termination grace from restart, unless stop is positively confirmed. This avoids relying solely on a possibly jumped persisted wall clock.
7. Resolve lost attempts to retry-wait or `UNKNOWN` according to their explicit retry policy.

Workers receiving a new epoch abandon old lease renewal and terminate old attempts. If a host is frozen, isolated, or compromised, the controller cannot prove immediate physical termination; fencing still rejects its later state/artifact commits.

A controller outage pauses new scheduling and eventually stops worker tasks through lease expiry. Initial recovery favors explicit failure/retry over transparent continuation. High availability and surviving a controller outage without interrupting tasks require a different authority protocol.

## Proposed interfaces

**These are target contracts.** Development status/readiness routes exist only with the scaffold semantics documented above. The provisional protobuf skeleton is not a generated implementation; operator mutations and worker RPCs remain unimplemented.

### Operator HTTP API

- `POST /api/v1/jobs`: validate and persist a job; require a submission idempotency key.
- `GET /api/v1/jobs/{id}`: aggregate state, task attempts, and unresolved outcomes.
- `POST /api/v1/jobs/{id}/cancel`: idempotent cancellation request.
- `POST /api/v1/tasks/{id}/resolve`: authorized resolution of `UNKNOWN`, with reason and revision check; retry only within the original policy/budget and never after cancellation intent.
- `GET /api/v1/tasks/{id}/events`: cursor-based ordered transitions.
- `GET /api/v1/attempts/{id}/logs`: bounded, cursor-based retained logs.
- `GET /api/v1/workers`: capabilities, reserved capacity, health age, and drain state.
- `POST /api/v1/workers/enrollment-tokens`: admin-only scoped enrollment.
- `POST /api/v1/artifacts` and `GET /api/v1/artifacts/{digest}`: authenticated, size-limited upload/download.
- `GET /healthz`, `GET /readyz`, and protected `GET /metrics`.

Authorization applies to every job, log, event, worker-management operation, and artifact. Pagination and body/upload limits are mandatory.

### Worker gRPC contract

Separate enrollment from the mTLS-authenticated worker session. Define explicit protobuf messages for `OpenSession`, `PollWork`, `Heartbeat`, `AcknowledgeStart`, `RenewLease`, `AppendLogs`, `CompleteAttempt`, and `Reconcile`.

Payloads contain stable IDs, protocol version, fencing tuple, bounded resource/specification fields, and explicit acknowledgment status. Artifact bytes use the separate authenticated transfer path, not unlimited messages on the lease/control stream.

Use separate bounded queues/priorities for liveness/leases, state updates, and logs. Lease traffic must not wait behind a large log upload.

## Failure semantics

- **Offer lost:** redeliver the same committed attempt while valid; do not reserve capacity twice.
- **Start acknowledgment lost:** worker deduplicates the offer and reports the same local attempt.
- **Worker rejection:** record the reason, release only the matching reservation, and reschedule only if the policy/attempt budget allows.
- **Network partition:** no new leases; worker self-terminates at expiry. Controller marks uncertainty and applies quarantine before allowed retry.
- **Worker process/host crash:** local work may or may not have stopped; reconcile on reconnect and use lease-loss policy, not optimistic success.
- **Completion acknowledgment lost:** replay the same completion; the accepted manifest is idempotent.
- **Late success after replacement:** reject stale fencing generation; never overwrite the current task outcome.
- **Controller/database unavailable:** do not acknowledge state changes or renewals that were not durably committed.
- **Disk full:** reject submissions/uploads; tasks unable to publish results do not become successful. Preserve the last durable state for inspection.
- **Resource limit/OOM/timeout:** retain an explicit attempt reason and any bounded logs that arrived; retry only under the declared policy.
- **Output missing or digest mismatch:** fail finalization; exit code zero alone is not success when required outputs are absent.

On worker restart, inspect tracked cgroups/attempt directories before advertising capacity. Terminate or quarantine orphaned task processes; losing the worker process must not make a still-running child disappear from accounting.

## Security

- Bind controller interfaces to loopback by default; private remote access requires explicit TLS and address configuration.
- Authenticate operator access and separate submit/read privileges from enrollment, revocation, and worker administration.
- Use mTLS identities for worker RPCs and authenticated artifact transfer. A private network is not a substitute for identity.
- Restrict enrollment token lifetime and single-use semantics; support worker revocation, certificate renewal, and CA rotation before a remote-use release.
- Keep secrets in restricted files or process environments. Do not put secrets in job specifications, task arguments, logs, artifacts, URLs, or metric labels.
- Do not propagate arbitrary worker environment variables into task processes. Secret injection is deferred until there is a scoped delivery/redaction contract.
- Restrict artifact paths, sizes, ownership, and retention; prevent traversal, symlink escapes, and unauthorized digest-based reads.
- Treat task logs/artifacts as untrusted display content; escape dashboard rendering and do not execute it.
- Apply per-owner submission/concurrency/storage quotas and per-worker message limits.
- Audit enrollment, revocation, submissions, cancellation, retry authorization, and accepted result changes.

Compromised workers can falsify computation results even when transport and digests are correct. Digests verify transferred bytes, not that the computation was honest. This baseline assumes trusted hosts and does not implement verifiable computation.

## Observability

Use OpenTelemetry traces, structured logs/events, Prometheus metrics, and a React/TypeScript dashboard.

### Operational views

- Cluster: eligible/suspect/draining workers, reserved resources, pending work, and unschedulable reasons.
- Job: submission, queue wait, attempt timeline, execution/upload duration, outcome, and artifacts.
- Worker: heartbeat age, capability versions, resource headroom, active leases, and recent failures.
- Recovery: expired leases, rejected stale messages, uncertain outcomes, retries, and quarantine duration.

Track scheduling throughput, task latency, lease-renewal delay, state-store latency, failure rate, log truncation, and artifact transfer failures.

Use bounded metric labels such as executor, outcome class, and configured worker pool. Job/attempt IDs belong in logs and traces, not high-cardinality metric labels. Correlate across hosts without subtracting unrelated monotonic timestamps.

The dashboard reads controller snapshots/events. It cannot repair state by independently deciding that a worker or task succeeded.

## Deployment and operations

### Intended first topology

One Linux controller with local persistent SQLite/artifact volumes, plus one or more Linux workers with delegated cgroup v2 support and bounded workspace storage. Operator access is private. No Redis, external broker, Kubernetes, or cloud account is required by the baseline.

The worker environment and task dependencies are installed by the operator. Heterogeneous OS/architecture support comes through explicit capabilities later, not silent fallback.

### Operational expectations

- Drain a worker by stopping new offers while allowing existing leases to finish; force removal follows cancellation/lease-loss semantics.
- Stop new submissions/placements during graceful controller shutdown, request active attempts to stop, and drain for a finite grace period. Unconfirmed stops remain uncertain and fall back to lease expiry/quarantine rather than successful cancellation.
- Keep versioned database migrations and reject incompatible worker protocol versions.
- Back up metadata with SQLite online backup or a stopped controller. Include all referenced immutable artifact blobs, plus required configuration and protected identity material through an appropriate secure backup process.
- Coordinate garbage collection with backup snapshots; a metadata snapshot alone cannot restore deleted artifact bytes.
- On restore, create a new controller epoch, revoke prior sessions, reconcile workers, and treat earlier active work as uncertain.
- Define retention and quotas for logs, terminal attempts, staging blobs, and result artifacts before enabling unattended operation.

The local scaffold startup commands are documented above. Production installation, persistent controller storage, enrolled workers, cgroup delegation, and authenticated remote operation are not implemented yet.

## Validation strategy

### State-machine and concurrency tests

- No terminal task is reopened or completed by an older attempt.
- Duplicate submissions, task offers, log batches, and completion messages are idempotent.
- Reservations are created/released transactionally and never made negative by duplicates.
- Stale epoch/session/generation tuples cannot mutate current state or publish visible results.
- Cancellation races preserve the first committed terminal decision.
- All queues, message sizes, logs, uploads, retries, and execution times have finite bounds.

### Integration and fault tests

The executable/browser tests above cover only the current scaffold. For the future execution product, use a controllable clock and transport in unit tests, then a real controller and at least two worker processes for integration tests.

Inject lost/delayed/duplicated messages, disconnections, a worker crash with surviving children, controller restart during dispatch/finalization, disk exhaustion, corrupted artifacts, cgroup limit failures, and credential revocation.

Verify the difference between logical fencing and physical process termination. Test side-effecting fixtures with application-level deduplication; do not use a successful retry as evidence of exactly-once execution.

### Performance evaluation

Measure scheduler throughput, controller CPU/memory, queue wait, completion throughput, log/artifact overhead, and recovery delay across documented worker counts and task-size distributions.

Compare direct local execution against Nexus execution, including transfer/staging time. Record hardware, OS, network, runtime versions, workload seeds, concurrency, warm-up, repeat count, and failures.

Do not claim linear speedup or a universal benefit: small tasks may cost more to stage than to execute, and the controller/network/artifact store can become bottlenecks. No scale or availability result is measured yet.

## Implementation milestones

The v0.2 scaffold establishes package boundaries and local verification before milestone 1. None of the product milestones below is complete.

### 1. Durable single-worker execution

Build the controller, SQLite migrations, CLI submission, Linux process executor, and one-task lifecycle with explicit limits. Keep this development topology loopback-only; remote workers are not enabled before authenticated enrollment and leases in milestone 2.

**Acceptance:** submit an independent task, observe its attempt, retain logs/output, and query the terminal result after controller restart. This establishes storage and execution, not yet automatic failure recovery.

### 2. Authenticated worker protocol and leases

Add enrollment/mTLS, sessions, lease renewal, attempt fencing, orphan cleanup, cancellation, and controller-restart quarantine.

**Acceptance:** dropped/duplicated messages and stale workers cannot overwrite results; partitioned workers terminate bounded work when local leases expire, subject to documented host assumptions.

### 3. Multi-worker scheduling and artifacts

Add transactional CPU/memory reservations, constraints, bounded retry policy, verified artifact transfer, and unschedulable reasons.

**Acceptance:** at least two workers run independent tasks without reservation races; ambiguous execution stays visible and unsafe retries are not automatic.

### 4. Operational product

Add the dashboard, protected observability endpoints, quotas, backup/restore tests, compatibility checks, and reproducible performance harness.

**Acceptance:** another operator can install from tested instructions, enroll workers, inspect/recover a failed run, and reproduce the documented workload results.

Nexus is the first implementation priority before optional cross-project integration. These milestones are ordered work, not implemented features or delivery-date promises.

## Proposed repository layout

```text
cmd/nexus-controller/       # Controller entry point
cmd/nexus-worker/           # Worker entry point
cmd/nexus/                  # Operator CLI
api/proto/                  # Versioned worker protocol
internal/controller/       # API, authority, reconciliation
internal/scheduler/        # Eligibility, placement, reservations
internal/worker/           # Sessions, leases, local reconciliation
internal/executor/         # Bounded Linux process lifecycle
internal/artifact/         # Verified transfer and manifests
internal/store/            # SQLite repositories and migrations
internal/telemetry/        # Metrics, tracing, structured events
web/                       # React/TypeScript dashboard
tests/                     # Integration, state-machine, fault tests
bench/                     # Repeatable scheduling/execution workloads
```

This is the target layout. Command entry points, the protobuf skeleton, `internal/` boundaries (plus `config/`, `domain/`, and `cli/`), `web/`, and `tests/integration/` now exist with the limited scaffold behavior described above. Layout comments describe eventual responsibilities; `bench/`, SQLite migrations, live worker RPCs, and executor/artifact implementations do not exist yet.

## Relationship to Neuron

[Neuron](https://github.com/Aaryan-MK7/Neuron) routes live inference requests to existing model runtimes. Nexus schedules independent compute tasks. They are independently usable products, not mandatory layers of one deployment.

A later service-executor extension could let Nexus reserve host capacity and supervise inference runtimes. Neuron would receive ready endpoint metadata and remain responsible for request-level routing and streaming.

That extension requires a different lifecycle from finite batch tasks: readiness, restart policy, endpoint registration, draining, and ownership of capacity must be designed together. Initial Nexus does not run a permanent inference server as an endlessly retried batch task.

## Architecture decisions and evolution

### Decisions in baseline v0.1

- **One authoritative controller:** make consistency and recovery understandable before introducing leader election or distributed state.
- **Go and gRPC workers:** explicit versioned contracts and cancellable networking; processes still need separate cleanup logic.
- **SQLite plus local immutable blobs:** simple installation and transactional metadata; one controller/storage host remains a failure and scale boundary.
- **Independent tasks first:** real usefulness without pretending arbitrary programs can be parallelized transparently.
- **Leases plus fencing:** bound stale authority and protect accepted results while admitting ambiguous physical execution.
- **No automatic unsafe retry:** at-least-once behavior is an explicit opt-in, not an invisible source of duplicate side effects.
- **Linux bounded-process executor first:** a concrete enforcement target instead of unsupported cross-platform isolation claims.

### Updating the design

This README is the living architecture source of truth. Change the design when code, tests, measurements, or a new requirement justify it.

For each material change:

1. State the problem/evidence, alternatives, and selected trade-off.
2. Identify effects on identity, protocol/schema compatibility, persistent state, resource accounting, failure semantics, and security.
3. Update diagrams, contracts, milestones, and operating instructions with the implementation.
4. Add migration/recovery guidance and automated tests for changed invariants.
5. Bump the design revision/date and record the decision below. Only mark a capability implemented when checked-in code and reproducible validation support it.

Changing lease authority, retry guarantees, controller count, or artifact consistency requires an explicit design review; it is not an internal refactor. Larger decisions may move into linked design records while this README retains an accurate system overview.

### Design history

- **v0.2 · 2026-12-08:** runnable loopback-only controller/console, real read-only status CLI, explicit worker start rejection, domain/scheduler value foundations, provisional protobuf skeleton, and repeatable Go/frontend/browser validation with CI. Durable authority and execution remain deferred.
- **v0.1 · 2026-12-08:** initial documentation-only baseline; trusted Linux workers, single-controller authority, durable leases/reservations, explicit uncertain outcomes, and independently usable batch execution.
