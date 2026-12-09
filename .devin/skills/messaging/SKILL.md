---
name: messaging
description: "Messaging knowledge for Polycloud: scope, boundaries, decisions so far and checked facts. Load for any planning, coding, review or testing in this area."
---

# Messaging

- **Owner:** `messaging-engineer`.
- **Requirements:** DATA-1, DATA-6, DATA-8.

## Scope

- Kafka and RabbitMQ, self-hosted in clusters and on VMs
- Managed queues and streams in each cloud
- Replication between sites

## Not in scope

- The cloud side of managed services: the cloud engineers are consulted.

## Decisions so far

- Foundations: `docs/architecture/foundations.md`, with decision 0009 in `docs/decisions/`.
- Kafka and RabbitMQ are required by the owner.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request. Every cloud resource carries an `expires` tag: `utc-YYYYMMDD-HHMM` for session resources, `idle` for persistent ones (COST-5, 0003).
- `make create-all` builds the whole lab and `make destroy-all` destroys it; every stack joins them through its `stack.yaml`. After 7 days without a session, the idle wipe deletes everything the lab created in the clouds (0005, 0012).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
