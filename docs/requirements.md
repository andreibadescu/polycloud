# Requirements

What Polycloud must do, survive and cost. Why it exists is in [objective.md](objective.md).

These are requirements, not a design. Tools are named only where the owner chose them. The candidates at the
end are options, not decisions. Each requirement has an ID, so tests, game days and write-ups can point to it.

## Terms

| Term | Meaning |
|---|---|
| Site | One place the system runs: a cloud region, or the bare-metal cluster |
| Failure domain | Anything that can fail as one unit: a zone, a region, a cloud, a site, a shared service |
| Journey | Something a customer does end to end, such as checking out or sending money |
| Session | One working period: build, test, destroy |
| Game day | A planned session that combines load, failures and attacks, with the results recorded |

## 1. Cost

- **COST-1** A normal month costs at most **$100** across all providers, after credits. Target: $0 while
  credits and free tiers last.
- **COST-2** A showcase month may cost up to **$250**, only when it is planned in advance.
- **COST-3** Nothing billable runs between sessions. A session creates what it needs and destroys it at the
  end. After 7 days without a session, everything else the lab created is deleted too (COST-5).
- **COST-4** What must persist between sessions (code, state, backups, images, DNS) costs at most **$5 a
  month**. It persists only while sessions keep happening: after 7 days without a session, everything in the
  clouds is deleted (COST-5), and only the repository (with its settings and variables), its images and the local
  Terraform state remain, plus, after an unattended idle deletion, the two inert cleanup objects named in COST-5.
- **COST-5** Guardrails stop a forgotten resource from becoming a bill:
  - budgets and alerts in every cloud;
  - an expiry on every cloud resource, with automatic deletion after it. Session resources expire with their
    session. Everything else expires when the lab goes idle;
  - a check after each teardown that nothing billable is left;
  - after 7 days without a session (a value in the cost policy), automatic deletion of everything the lab created
    at every cloud provider:
    - session and persistent resources, budgets, alerts, cost exports and policies;
    - last, the cleanup job's own identity and trust. The two exceptions: an unattended idle deletion leaves the AWS
      cleanup role inert (no permissions, and a trust whose principals no longer exist), and the Azure cleanup
      identity's custom role definition unassigned. Both are free and grant nothing, and `destroy-all` removes
      them. Objects a provider creates and owns itself, such as AWS service-linked roles, aren't lab resources
      and aren't exceptions.

    The repository, its settings and variables, and its images stay.
- **COST-6** The cost of each session is measured and reported per site, next to its results.
- **COST-7** Free tiers, spot capacity and the cheapest suitable regions come first. A paid feature is
  switched on only for the test that needs it, and switched off afterwards.
- **COST-8** A provider's credit period starts only when the code that uses it is ready. Azure's credit lasts
  30 days, Google Cloud's 90 days and AWS's 6 months.

**Budget check (estimate, December 2026 list and spot prices):**

- The full topology (section 4) costs about **$2 an hour** while it runs.
- A typical month is about $50: four 5-hour game days plus smaller single-cloud sessions. That meets COST-1.
- The first months are close to $0 on credits.
- Running the same system around the clock would cost about $1,400 a month.

## 2. Availability

Every journey belongs to a tier. The tier sets its objectives for availability, data loss and recovery
time. Availability objectives are for a 30-day month.

| Tier | Examples | Availability | RPO (data loss) | RTO (recovery time) |
|---|---|---|---|---|
| 0 Critical | Checkout, payment, card authorisation, money transfer, login, start playback, publish a post | **99.99%** | 0 | ≤ 1 min |
| 1 Important | Browse the catalogue, feeds, search, account history | 99.95% | ≤ 5 s | ≤ 5 min |
| 2 Supporting | Recommendations, reviews, notifications, analytics | 99.9%, degrading gracefully | ≤ 1 h | ≤ 30 min |
| 3 Rebuildable | Caches, search indexes, derived views | Not measured on its own | Rebuilt from the source | ≤ 1 h |

- **AV-1** Availability is the share of valid requests that succeed.
  - It is measured at the client, by load generators outside whatever is being failed.
  - A request fails on a server error, a timeout, a dropped connection or throttling.
  - Requests rejected because their input was invalid are excluded.
- **AV-2** The system is off between sessions, so availability can't be measured over a real month.
  - Instead, each session reports its failed requests as a share of a month's error budget, assuming the
    session's traffic rate ran all month.
  - For example, Tier 0's 99.99% lets 0.01% of a month's requests fail.
- **AV-3** Every reported ratio comes with its 95% confidence bound. An objective counts as met only if the
  bound meets it. For example, with no failures in *n* requests the failure rate is below 3/*n*, so showing
  99.99% with no failures needs at least 30,000 requests.
- **AV-4** Every journey also has a latency objective, a high percentile and a threshold, set when the journey
  is defined.
- **AV-5** No single point of failure.
  - Losing any one zone, region, cloud, site or shared service is handled automatically, within the tier's
    RTO.
  - Each such loss uses at most a quarter of the tier's monthly error budget.
  - Shared services include DNS and the front door, the management plane, CI, identity, secrets and
    monitoring.
  - Anything that cannot be duplicated within budget is listed as an accepted risk, with its blast radius.
- **AV-6** Static stability: serving traffic never depends on the management plane (GitOps, cluster
  management, CI) being up.
- **AV-7** Every objective has an error budget and burn-rate alerts. An error-budget policy says what happens
  when a budget runs out.

## 3. Disaster recovery

- **DR-1** Every data store has a tier (section 2), and therefore a stated RPO and RTO.
- **DR-2** The system survives, and recovers from:
  - the loss of a zone, a region, a whole cloud, the bare-metal site or the management plane;
  - as a stretch goal, the loss of the DNS or front-door provider;
  - logical disasters: deleted data, a bad migration, corrupted writes, ransomware.
- **DR-3** Backups follow 3-2-1-1-0:
  - three copies, on two kinds of storage;
  - one copy with another provider, one immutable;
  - zero errors, proven by restoring;
  - after 7 days without a session, every copy is deleted with the rest of the lab (COST-5). So the immutable
    copy's retention is no longer than that.
- **DR-4** Restores are tested by using them. Every session starts by restoring its data from backup, and the
  time it takes is recorded. The first session after an idle deletion (COST-5) starts from freshly generated
  synthetic data instead.
- **DR-5** Relational data can be restored to any point in time within its retention.
- **DR-6** Failback is tested as often as failover.
- **DR-7** Every disaster scenario has a runbook in this repository. Steps are automated; any step that is not
  is written down and timed.
- **DR-8** The whole system can be rebuilt in empty accounts from this repository and the backups alone, with
  no knowledge that is not written down. After an idle deletion (COST-5), there are no backups, so the rebuild
  starts from freshly generated synthetic data.
- **DR-9** Correctness is checked automatically after every failure: no lost or duplicated payments, the
  ledger balances, no lost orders or posts (APP-6).

## 4. Sites and topology

- **TOP-1** Four providers: Azure with AKS, AWS with EKS, Google Cloud with GKE, and bare metal with Talos
  Linux.
- **TOP-2** Each cloud runs in at least two regions, and each region spreads across at least three
  availability zones.
- **TOP-3** The bare-metal site is a Talos cluster on the homelab, separate from the personal homelab cluster
  (CON-3). The MacBook is a development and edge site, and no Tier 0 or Tier 1 journey depends on it.
- **TOP-4** Sites run active-active wherever the data allows. Active-passive needs a recorded reason, such as
  a store with a single writer.
- **TOP-5** Some data stores and brokers run on plain virtual machines, configured as code, like the older
  estate most companies still have.
- **TOP-6** Free extra sites, such as Oracle Cloud's free tier, may be added as quorum witnesses or outside
  vantage points.

## 5. Workloads

- **APP-1** A fictional company runs several business units on one shared platform, each one a separate
  tenant. The shop comes first; streaming, social and the neobank follow. Each brings a different
  reliability problem:

  | Business unit | Journeys | What it tests |
  |---|---|---|
  | Shop | Browse, cart, checkout, payment | Flash sales, stock that must not oversell, a payment taken exactly once |
  | Streaming | Catalogue, start playback, continue watching | Read-heavy traffic, large objects at the edge, bandwidth cost (media stays small and synthetic) |
  | Social | Post, feed, follow, notifications | Fan-out, hot keys (one account with millions of followers), eventual consistency people notice |
  | Neobank | Login, balance, transfer, card authorisation | Strong consistency, a double-entry ledger, idempotency, an audit trail, RPO 0 |

- **APP-2** Services are written in many languages: at least Java, .NET, Go, Python, JavaScript or
  TypeScript, Rust and C++.
- **APP-3** Open-source reference applications may be reused and extended. Services on Tier 0 money paths are
  written in this repository, so their correctness can be proven.
- **APP-4** Resilience patterns are built in, and each one is shown working under failure:
  - timeouts, and retries with budgets and jitter;
  - idempotency keys, the outbox pattern and sagas;
  - circuit breakers, bulkheads, load shedding and hedged requests;
  - graceful degradation.
- **APP-5** Third parties (payment provider, card network, email and SMS) are simulated, with latency and
  failures that can be switched on.
- **APP-6** Each business unit has correctness invariants, checked automatically after every test.
- **APP-7** All data is synthetic: no real personal data, no real money.

## 6. Data and messaging

- **DATA-1** Each data capability is available in up to three forms, behind one contract, so one form can
  take over from another:
  - managed by a cloud;
  - self-hosted in Kubernetes;
  - self-hosted on virtual machines.
- **DATA-2** PostgreSQL in all three forms. The managed form includes Azure Database for PostgreSQL Flexible
  Server and the other clouds' managed equivalents.
- **DATA-3** A distributed SQL store that keeps RPO 0 across clouds, for Tier 0 money.
- **DATA-4** NoSQL, both the clouds' managed services and self-hosted.
- **DATA-5** Redis, or a compatible fork, for caching and fast state.
- **DATA-6** Kafka and RabbitMQ, self-hosted both in clusters and on virtual machines, alongside managed queues
  and streams, with replication between sites.
- **DATA-7** Object storage at several providers, including an immutable copy for backups.
- **DATA-8** Replication and migration are shown between forms and providers: managed to self-hosted, cloud
  to cloud, and cloud to bare metal and back.

## 7. Platform

- **PLAT-1** Kubernetes at every site: AKS, EKS, GKE and Talos.
- **PLAT-2** Cluster API manages the clusters wherever a provider supports it. The cluster that runs Cluster
  API can itself be rebuilt or moved.
- **PLAT-3** GitOps with Argo CD. Git holds the desired state of every cluster, and drift is detected and
  corrected.
- **PLAT-4** Infrastructure as code with Terraform for every cloud resource, and configuration as code for
  every virtual machine.
- **PLAT-5** Platform engineering through golden paths. A business unit gets what it needs (a new service,
  database, topic, queue or bucket) by declaring it, without touching infrastructure code.
- **PLAT-6** Multi-tenancy with hard isolation between business units: namespaces, quotas, network, identity
  and policy. Tenants that need a whole cluster get a virtual cluster.
- **PLAT-7** Policy as code with Kyverno, the same in every cluster.
- **PLAT-8** Progressive delivery. Canary releases roll back automatically on objective signals, and feature
  flags act as kill switches.
- **PLAT-9** Autoscaling for pods, nodes and event-driven workloads.

## 8. Networking and traffic

- **NET-1** Global traffic management sends customers to healthy sites and fails over between clouds and
  regions. A vendor-neutral alternative is shown as well.
- **NET-2** Istio across clusters and clouds, with mutual TLS everywhere and failover that prefers the nearest
  healthy instance.
- **NET-3** Cilium as the network layer in every cluster, with default-deny policies and flow visibility.
- **NET-4** Private connections between sites go through an encrypted overlay, not paid interconnects.
- **NET-5** One address plan, with no overlaps across all sites.
- **NET-6** The front door has a web application firewall, rate limiting and DDoS protection.

## 9. Observability and SRE practice

- **OBS-1** OpenTelemetry carries traces, metrics and logs from every service and platform component.
- **OBS-2** Prometheus and Grafana, with dashboards as code and one view across all sites.
- **OBS-3** Monitoring sits outside every failure domain it watches.
  - An outside watcher alerts if the whole system, or its monitoring, goes quiet.
  - Synthetic checks from outside test the journeys.
- **OBS-4** Objectives are code, alerts use multi-window burn rates, and every alert links to a runbook.
- **OBS-5** Incident practice:
  - alerts reach the phone;
  - each incident has a timeline;
  - each game day and each real incident gets a blameless postmortem in this repository.
- **OBS-6** A public status page.
- **OBS-7** Cost is visible per site and per tenant.

## 10. Resilience testing

- **CH-1** Failure experiments are code. Each one states a hypothesis, the steady state, the blast radius,
  the abort conditions and the expected result against the objectives.
- **CH-2** Failures at every level:

  | Level | Examples |
  |---|---|
  | Process and pod | A crashed process, a killed pod |
  | Infrastructure | A node, including real spot reclaims; a zone; a region; a cloud; a site |
  | Dependencies | A managed database failover, a broker losing quorum, a third party failing |
  | Network | Latency, loss, partition, DNS |
  | Time | Clock skew |
  | Resources | CPU, memory, disk |
  | Control planes | API server, GitOps, cluster management |
  | People | A bad deploy, a bad config, deleted data |

- **CH-3** Real outages from published postmortems are recreated, and the system is shown to survive them.
- **CH-4** Game days combine load, failures and attacks, and record the objectives and invariants.
- **CH-5** Both open-source chaos tools and the clouds' fault-injection services are used, where affordable.

## 11. Scale and load

- **SC-1** Realistic traffic: steady load, daily cycles, and flash-sale spikes of ten times normal or more.
  Load is generated in the same cloud as its target, to avoid data transfer costs.
- **SC-2** Real scale in short bursts: tens to around a hundred nodes and thousands of pods, within quotas
  and budget.
- **SC-3** Simulated scale for the control planes: thousands of nodes, tens of thousands of pods, hundreds of
  tenants and thousands of GitOps applications. It is always labelled as simulated.
- **SC-4** For each journey, the first component to break under load is found and recorded.

## 12. Security

- **SEC-1** Zero trust: mutual TLS between services, authorisation by workload identity, default-deny
  networking.
- **SEC-2** No long-lived credentials. CI and workloads use federated identity. Secrets live in a secret
  manager, and in Git only encrypted.
- **SEC-3** Supply chain: images are signed and come with SBOMs, vulnerability scans and provenance.
  Admission refuses unsigned images and images with known critical vulnerabilities.
- **SEC-4** Runtime threat detection and response in every cluster, plus the clouds' threat-detection and
  posture tools on their free tiers.
- **SEC-5** Benchmarks (CIS for Kubernetes and the cloud accounts) are run, and their findings tracked.
- **SEC-6** Attacks are simulated. Each one has its expected detection and containment, and a measured time
  to detect and to contain:
  - leaked credentials, lateral movement, privilege escalation;
  - container escape attempts, crypto-mining;
  - ransomware against the backups;
  - web attacks (the OWASP Top 10) and abusive traffic.
- **SEC-7** Tenant isolation is proved by attempted escapes from one business unit into another.
- **SEC-8** Rules of engagement:
  - attack only what the project owns;
  - follow each provider's penetration-testing policy;
  - never run denial-of-service tests against provider infrastructure. Load tests are not attacks.
- **SEC-9** The lab is isolated from the personal homelab, and from any employer's accounts and credentials.

## 13. Repository and delivery

- **REPO-1** A public GitHub repository.
- **REPO-2** Every commit is signed and authored by Andrei Badescu, the only contributor. There are no other
  authors or co-authors, no bot commits, and no AI attribution in commits or pull requests.
- **REPO-3** Everything that runs, and every setting that has an API, is defined here as code. That includes
  account-level settings, budgets, identities and GitHub repository settings. The only manual steps are those
  with no API at all, and each is listed in the design with a source showing there is none.
- **REPO-4** Tool and dependency versions are pinned, to releases at least 7 days old, except fixes for
  critical vulnerabilities.
- **REPO-5** No secret is ever committed, and the full history is scanned.
- **REPO-6** The results of each game day are kept here as evidence for the write-ups: the objectives, the
  measured RPO and RTO, the cost and the postmortem.
- **REPO-7** Development work happens only in containers. Package installs, builds, tests and running apps
  never run on the Mac itself, and containers never get credentials, SSH keys or the signing key. The one
  exception is the deploy container, started for one run at a time (a session, building or destroying the lab,
  or a cost read):
  - it gets short-lived credentials for the clouds, and for GitHub's repository settings, held only inside that
    container and deleted with it;
  - it mounts the Terraform state of the stacks the run applies.
- **REPO-8** One command builds the whole lab from empty accounts, and one command destroys all of it, back to
  empty accounts. Forms for one cloud or one site may exist on top. The idle deletion (COST-5) uses the same
  destroy path.

## 14. Constraints

- **CON-1** Hardware:
  - MacBook Pro, M4 Pro, 24 GB RAM, 500 GB SSD. It is used for development, local clusters and the edge
    site. It is arm64, so images are built for both arm64 and amd64.
  - Homelab: Dell Latitude 5550, Intel Core i7 (U series), 32 GB RAM, 500 GB SSD. It is a single node that
    already runs personal services, using about 8 GB.
- **CON-2** Accounts: a new customer at Azure, AWS and Google Cloud.
  - Azure gives $200 for 30 days, Google Cloud $300 for 90 days, and AWS up to $200 for 6 months.
  - AWS needs its Paid plan, because the Free plan does not allow multi-region features.
  - New accounts have low vCPU quotas, which cap real scale until they are raised.
- **CON-3** The lab gets a fixed share of the homelab and never disturbs the personal services on it. No
  chaos, attacks or load tests touch the personal cluster.
- **CON-4** Work happens in sessions, so the time to build and destroy everything is part of the cost, and
  it is measured.
- **CON-5** Terraform state stays on the Mac, outside the repository and unencrypted. It is never committed
  or pushed. If it is lost, the expiry tags and the cleanup job (COST-5) still find what it tracked.

## Technology coverage

Named by the owner, and therefore required:

- **Providers and clusters:** Azure, AWS, Google Cloud and Talos Linux; AKS, EKS and GKE.
- **Platform:** Cluster API, Argo CD, Istio, Cilium, Kyverno.
- **Observability:** OpenTelemetry, Prometheus, Grafana.
- **Data:** PostgreSQL, including Azure Database for PostgreSQL Flexible Server; a NoSQL database; Redis;
  Kafka; RabbitMQ.
- **Practices:** infrastructure as code with Terraform, configuration as code, GitOps.
- **Languages:** Java, .NET, Go, Python, JavaScript, C++, Rust.

Candidates are added when they earn a place (principle 5). They are options, not decisions:

| Area | Candidates |
|---|---|
| Infrastructure and configuration | Terragrunt, Crossplane, Ansible |
| Data | CloudNativePG, Patroni, YugabyteDB, Cassandra (K8ssandra), MongoDB, Valkey, Strimzi, Aurora, Cloud SQL, Cosmos DB, DynamoDB, Firestore, Event Hubs, Service Bus, SQS and SNS, Pub/Sub, Velero, Cloudflare R2 |
| Delivery and platform | Argo Rollouts, OpenFeature, KEDA, Karpenter, vcluster, Capsule, Backstage |
| Networking | Cloudflare, k8gb, ExternalDNS, Hubble, Cilium Cluster Mesh, WireGuard or Tailscale, cert-manager |
| Observability | OpenTelemetry Collector, OpenTelemetry eBPF Instrumentation, Loki, Tempo, Thanos or Mimir, Pyroscope, Sloth or Pyrra, Gatus, Grafana Cloud free tier, healthchecks.io, ntfy, OpenCost, Infracost |
| Security | OpenBao, External Secrets, SOPS, cosign, Trivy, Tetragon, Falco, Kubescape, kube-bench, Stratus Red Team, OWASP ZAP |
| Testing | Chaos Mesh, LitmusChaos, AWS Fault Injection Service, Azure Chaos Studio, Toxiproxy, k6, KWOK, kube-burner |
| Workloads | OpenTelemetry Astronomy Shop, Bank of Anthos |
