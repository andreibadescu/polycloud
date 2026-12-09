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

- Kafka and RabbitMQ are required by the owner.
- Terraform for infrastructure as code (skill `terraform`); development work in containers (skill `dev-containers`).
- Nothing billable without an approved spend request; every billable resource carries expiry tags (COST-5).

## Checked facts

None yet.

## Gotchas

None yet. Add them from reviewed "proposed skill updates" in handbacks.
