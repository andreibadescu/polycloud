# Objective

Polycloud is a public lab. It runs a fictional company's products on Azure, AWS, Google Cloud and bare metal
at the same time, then breaks them on purpose: zones, regions, whole clouds, the bare-metal site, the tools
that run everything, and attackers.

The objective is to show, with measurements anyone can check, that:

- the customer-facing services recover automatically and stay within their availability objectives while
  that happens;
- no data that matters is lost;
- the whole thing costs **no more than $100 a month**, because it only exists while it is being tested.

## Why

- Practise what large companies do to stay up (high availability, disaster recovery, SRE, platform
  engineering and security) at a realistic size, on every major cloud and on bare metal, with as many of the
  widely used technologies as the budget allows.
- Publish the evidence: this repository, write-ups and videos. Every claim points to a dashboard, a test
  result or a postmortem.

## Principles

1. **Cost first.** Free while credits and free tiers last, at most $100 in a normal month and $250 in a
   planned showcase month. Nothing runs between sessions.
2. **Evidence over claims.** Nothing counts as highly available until a failure test shows it. Results are
   labelled measured or estimated, real or simulated.
3. **Everything as code.** Infrastructure, configuration, policies, dashboards, experiments and attacks live
   in this repository. The whole system can be destroyed and rebuilt from the repository and the backups
   alone.
4. **Ephemeral by default.** A session builds what it needs, tests it and destroys it. So every session
   starts with a restore from backup, which is itself a disaster recovery test. After 7 days without a session,
   everything is deleted, backups included, and the next session starts from fresh synthetic data.
5. **Every technology earns its place.** Each one has a job and appears in at least one failure or attack
   scenario.
6. **Breadth.** Many clouds, many data stores, many languages. The more of what big companies run, the
   better, as long as principle 5 holds.

## What success looks like

- A game day in which a whole cloud is switched off under load. The critical journeys recover
  automatically within a minute, lose no data and stay within their error budget, with the statistical
  evidence to back the numbers.
- After every failure the money adds up: no lost or duplicated payments, the ledger balances, no lost orders.
- Every session's recovery from backup is timed, and the time comes down.
- Every month stays within budget, and each session's cost is reported next to its results.
- A write-up for each major result, failures included, and a video where it is worth one.

## Out of scope

- Running around the clock, real customers, real money and real personal data. All data is synthetic.
- Paid private links between clouds (ExpressRoute, Direct Connect, Cloud Interconnect).
- Attacking anything the project does not own, and any load that amounts to a denial-of-service test
  against a provider.
- Independent physical hardware at home, for now. The homelab is one machine, so the bare-metal site models
  a data centre's layout but not its independent power and hardware.
