# Working in this repository

This file is for people and AI agents alike. Start with [README.md](README.md), then
[docs/objective.md](docs/objective.md) and [docs/requirements.md](docs/requirements.md). Every change
must fit them; a change that doesn't updates them first, with the owner's agreement.

- **Commits:**
  - Author and committer are `Andrei Badescu <andrei@andreibadescu.com>`, the only contributor
    (REPO-2).
  - No AI or bot attribution anywhere. That means no "Generated with" and no "Co-Authored-By", in commits
    or in pull requests.
  - Pass the identity per command (`git -c user.name=... -c user.email=...`). Never change git
    configuration.
- **Signed commits:** sign every commit with Andrei's SSH key, per command:
  `-c gpg.format=ssh -c user.signingkey="$HOME/.ssh/id_ed25519.pub" -c commit.gpgsign=true`.
- **Public repository:**
  - Never commit, print or log a secret value.
  - Treat agents' tool output as public.
- **Destructive steps** need the owner's explicit OK first. These include force-pushing, rewriting history,
  and deleting repositories or data.
- **Docs:** they live in `docs/`. Describe the general pattern and let the code be the source of truth for
  exact behaviour, so the docs don't go stale.
