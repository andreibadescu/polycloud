---
name: plan-work-package
description: "Procedure for engineers in plan mode. Turns one work package from the architecture into an implementation plan precise enough for a coder to follow without guessing."
---

# Plan a work package

## Output

Write `docs/plans/<id>.md` in the package's worktree, with these sections:

1. **Goal, requirement IDs, done when:** copied from the brief.
2. **Inputs relied on:** contracts from the design, and outputs of other packages, by name.
3. **Approach:** the components or modules and what each does, the resources, the files to create or change (all
   within the brief's paths), and the interfaces and outputs others will rely on.
4. **Choices and values:** each one is a decision with a reason, not code:
   - versions, pinned exactly to releases at least 7 days old, with the release date checked at the source;
   - sizes, settings, names and tags.
5. **Skills the coder must load.**
6. **Verification:** the exact checks QA will run (commands, tests, what to look for), locally or in the cloud, and
   which evidence proves each requirement ID and done-when criterion.
7. **Cost:**
   - whether anything is billable;
   - its estimated cost per hour (labelled as an estimate);
   - whether QA needs a spend request;
   - teardown.
8. **Security:** identities and permissions, secrets, exposure, supply chain.
9. **Risks and open questions:** decision requests go in the handback as well.

## Rules

- **Decisions, not code.** A snippet of at most 10 lines is fine where it removes ambiguity.
- **Check facts against official sources** (provider docs, release pages, registries) and cite them. Don't rely on
  memory for versions or features.
- **Stay within the design.** If the design is wrong or missing something, say so in the handback rather than
  redesigning.
- **Everything runs in containers** (skill `dev-containers`). Terraform follows skill `terraform`.
- **A coder should finish it in one fresh context.** If it's bigger than that, propose a split in the handback.
