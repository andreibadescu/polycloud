# Plan: address-plan

- **Owner:** network-engineer. **Consulted:** security-engineer, bare-metal-engineer, kubernetes-platform-engineer,
  mesh-engineer, gcp-engineer, azure-engineer.
- **Design:** [foundations](../architecture/foundations.md), sections 2.6, 3.1, 3.2, 3.5, 3.10 and 6; decisions 0001,
  0002, 0004, 0007 and 0009; dev-images plan 3.2, 3.7 and 3.14; repo-skeleton plan 3.3, 3.6 and 3.12; the `Makefile`
  header.
- **Facts checked** at the sources listed at the end, in December 2026. **No new version is pinned:** the package runs
  in the `go` image already in `containers/images.lock` (Go 1.27.4), its Go module has no dependencies, and its workflow
  reuses the `actions/checkout` commit that `lint.yml` already pins.
- **Revised** in fix round 1 (2026-12-10) for the round-1 findings of the plan reviewer, the security engineer, the
  mesh engineer and the Kubernetes platform engineer, and for `.work/address-plan/owner-decisions-1.md` items 1 to 3:
  the Google Cloud cluster subnet (3.7), the `bm1` and `mac1` load-balancer pools inside their `/24`s (section 4), and
  EKS pod addressing (section 9).
- **Revised** in fix round 2 (2026-12-10) for the round-2 findings of the plan reviewer, the security engineer, the
  mesh, Kubernetes platform, bare-metal, GCP and Azure engineers: missing keys inside `ranges` and `cluster` (3.4), a
  documentation address in the extra-exclusion fixture, Cilium on EKS (3.7), Cilium LB IPAM as the only user of the
  pools and pools that stop before the broadcast address (3.4, 3.7, section 4), Google Cloud standard zones, and the
  Azure zone mapping (section 4, section 9).
- **Revised** in fix round 3 (2026-12-10) for the plan reviewer's two round-3 findings: V6 checks types with `type()`,
  and `network` on a reserved site is a `reserved-allocated` finding (3.4).

## 1. Goal, requirement IDs, done when

**Goal:** contracts/sites.yaml with every site from section 3.2 (provider, slot, region and zone names per decision
0009, and address blocks with per-zone subnets inside the section 3.5 split), plus a checker that proves it

**Requirement IDs:** NET-5, TOP-1, TOP-2, TOP-3, TOP-6, SEC-9, CON-3

**Done when:**

- D1. the checker passes on contracts/sites.yaml in the go container, and fails on fixtures with an overlap, a range
  outside its site block, and a range inside each homelab exclusion
- D2. sites az1, az2, aws1, aws2, gcp1 and gcp2 each have node subnets in three distinct zones inside their node block,
  and slots 3 to 4 are reserved but not allocated
- D3. the checker enforces the provider rules in section 3.5, each shown failing on a fixture
- D4. 192.168.1.0/24, 10.244.0.0/16, 10.96.0.0/12 and 100.64.0.0/10 are listed as exclusions, and no allocation
  overlaps them

**Paths this package may change:** `contracts/sites.yaml`, `tools/address-plan-check/**`, `make/address-plan.mk`,
`.github/workflows/address-plan.yml`. Nothing else: no README, no placeholder, no change to the `Makefile`,
`.yamllint.yaml`, `containers/` or another package's fragment.

## 2. Inputs relied on

- **Design 3.2:** the site codes (provider code plus slot), the 24 sites and their use, regions and zone counts;
  zone indexes `z1`–`z3` map to provider zone names in `contracts/sites.yaml`.
- **Design 3.5 and decision 0004:** `10.0.0.0/8` only; the sixteen `/12`s and their use; a `/14` per site slot split
  into nodes (+0), pods (+1), services (+2) and reserve (+3) `/16`s; the provider rules; `bm1` nodes on a lab-only
  network from `10.64.0.0/16`; Mac clusters take their ranges from `mac1`–`mac4`.
- **Design 2.6:** every cluster sets its pod and service ranges explicitly; pod and service ranges are unique across
  all sites; a `/16` of pods fits 256 nodes at a `/24` per node.
- **Decision 0009:** the slot 1 and slot 2 regions; three zones per site, chosen by AZ ID on AWS; moving a slot later
  changes only the region and zone fields of `contracts/sites.yaml`. So the checker never pins a region or zone name.
- **Decision 0002:** region and zone names are a mapping in `contracts/sites.yaml`, never part of a name.
- **Design 3.1:** this package owns `contracts/sites.yaml`, read by the naming module, stacks and the address checker;
  deliberately broken fixtures live under a `testdata/` directory in the package's paths, which `pin-check` and
  `tools-build` skip.
- **Design 3.10 and decision 0007:** a project tool is one Go module under `tools/`, built and tested in the `go`
  image; every main package sits in `cmd/<name>/`, with names unique across `tools/`.
- **dev-images plan 3.2, 3.7 and 3.14:** the `go` image (uid 10001, `GOTOOLCHAIN=local`, `CGO_ENABLED=0`, `GOCACHE`
  under `/cache/go/build` in the image's own filesystem); `RO_RUN`, `GO_IMAGE` and the `CONTAINER_CLI` arch convention
  from `make/containers.mk`; the mount rule (worktree read-only at `/work`, `--network none` wherever nothing is
  downloaded); the flag allowlist; runs without a volume stay unnamed.
- **repo-skeleton plan 3.3, 3.6 and 3.12 and the `Makefile` header:** the fragment convention, the host-tool rule, the
  lexical rules, GNU Make 3.81; yamllint's `default` rules with 120 columns and every `testdata/` directory ignored;
  `make lint` checks every YAML file and workflow.
- **Consumers (design section 6):** `naming-tags` reads every site in `contracts/sites.yaml` for names and tags; the
  later network and cluster increments read regions, zones, blocks and subnets; the overlay increment allocates inside
  the cross-site block reserved here. `plan-check` enforces custom-mode Google Cloud networks on plans independently.

## 3. Approach

### 3.1 Files

| File | What |
|---|---|
| `contracts/sites.yaml` | The site registry and address plan (3.2, 3.3, section 4) |
| `tools/address-plan-check/go.mod` | Module `github.com/andreibadescu/polycloud/tools/address-plan-check`, `go 1.27`, no `require`, so no `go.sum` |
| `tools/address-plan-check/subset.go` | The strict YAML-subset parser (3.2) |
| `tools/address-plan-check/registry.go` | The design's fixed tables as Go values (3.4) |
| `tools/address-plan-check/check.go` | Decoding and the rules, returning findings (3.4) |
| `tools/address-plan-check/cli.go` | `Run(args, stdout, stderr) int`: flags, output and exit codes (3.4) |
| `tools/address-plan-check/cmd/address-plan-check/main.go` | Calls `addressplan.Run(os.Args[1:], os.Stdout, os.Stderr)` and exits with its code |
| `tools/address-plan-check/subset_test.go`, `registry_test.go`, `check_test.go`, `cli_test.go` | Tests (3.4) |
| `tools/address-plan-check/testdata/mutations/<name>.txt` | One file per fixture, 64 in all (3.4) |
| `tools/address-plan-check/check.sh` | The container entry script, run with `sh`, mode 100644 (3.5) |
| `make/address-plan.mk` | `address-plan-check` and `address-plan-evidence` (3.5) |
| `.github/workflows/address-plan.yml` | CI (3.6) |

The Go package at the module root is named `addressplan`. Only the standard library is used (`bytes`, `errors`,
`flag`, `fmt`, `io`, `net/netip`, `os`, `path/filepath`, `regexp`, `sort`, `strings`, and `testing` in tests). No
`bufio` (3.2 says why), no `os/exec`, no `net` or `net/http`: the tool reads one file and prints text.

### 3.2 The contract's format: a strict YAML subset

**Decision:** `contracts/sites.yaml` uses only block mappings and scalars, and the checker parses it with its own
small parser that rejects everything else, instead of a YAML library.

**Why:**

- A YAML library is a third-party module. It would need a `go.sum`, a one-shot networked download target on its own
  volume (a new networked make line, reviewed like a mount under dev-images plan 3.14) and the same in CI. With the
  standard library alone, every run is offline (`--network none`, `GOPROXY=off`) and there's no supply chain beyond the
  pinned image.
- Full YAML has features that parsers disagree on: anchors and merge keys, tags, duplicate keys, YAML 1.1 versus 1.2
  typing (`yes`, `on`, `010`, `1e3`). Terraform's `yamldecode` reads this file in `naming-tags` and the stacks. A
  subset whose every accepted document means the same thing in YAML 1.1 and 1.2 closes the gap where the checker
  passes one reading and a consumer uses another.
- The contract needs nothing more. Every list in it is a mapping keyed by a name, a zone index or a role.

**Alternatives:** `gopkg.in/yaml.v3` or its successor (supply chain and the download target above, and full YAML's
ambiguities stay open); writing the file as JSON, which is valid YAML (unreadable for people, and yamllint's flow
rules would fight it).

**Reading.** The CLI reads the whole file into memory (at most 1 MiB, 3.4), and the parser splits that buffer on LF
with `bytes.Split` and walks every line, with no line-length limit. It never uses `bufio.Scanner`, whose default
64 KiB token limit would end the scan early and leave the rest of the file unchecked, while Terraform still reads it.

**Grammar.** The file is ASCII printable characters and LF only: no tab, CR, NUL, byte-order mark or other byte. Each
line is one of:

```text
blank    : an empty line (a line of spaces is rejected)
comment  : ^ *#([ -~]*[!-~])?$
entry    : ^( *)(KEY):( +(SCALAR))?( +#([ -~]*[!-~])?)?$
KEY      : [a-z][a-z0-9-]*      and not a reserved word
SCALAR   : INT | NAME | CIDRISH | "QUOTED"
INT      : 0|[1-9][0-9]*
NAME     : [a-z][a-z0-9-]*      and not a reserved word
CIDRISH  : [0-9][0-9.]*/[0-9]+
QUOTED   : [a-z0-9./-]+ between double quotes, no escapes
```

- **Reserved words** (YAML 1.1 booleans and null in lowercase): `y`, `n`, `yes`, `no`, `on`, `off`, `true`, `false`,
  `null`. They are rejected as keys and as values.
- **Structure:** the first entry has indent 0 and the root is a mapping. An entry with no scalar opens a mapping, and the
  next entry (skipping blanks and comments) must be indented exactly 2 more. An entry with a scalar has no children:
  the next entry is indented the same or less. Indents are even. An entry with no scalar and no children is rejected
  (it would be null). A key repeated in one mapping is rejected.
- **Types:** INT is an integer; NAME, CIDRISH and QUOTED are strings. Each of them resolves the same way in YAML 1.1 and
  1.2: a NAME starts with a letter and isn't a boolean or null word; a CIDRISH holds a `/`, which no int, float,
  boolean, null or timestamp pattern of either version allows; an INT has no leading zero, so it isn't octal in 1.1
  [Y1][Y2].
- **Trailing spaces:** no line ends in a space. A comment ends in a printable non-space character or is a bare `#`, and
  nothing follows a scalar or a key's `:` but an optional comment.
- **Errors:** the parser stops at the first offending line and reports one `syntax` finding. Its message gives only the
  line, the column and the kind of rejection, from a fixed list in the code: for example `byte 0x1b` (the hex value of
  a byte outside printable ASCII), `tab`, `carriage return`, `trailing space`, `odd indent`, `unexpected indent`,
  `not a key`, `not a scalar`, `duplicate key (first on line 7)`, `empty value`, `child under a scalar`, or
  `reserved word yes`. It never repeats text from the line, apart from a word of the reserved list, so control bytes
  and anything pasted by mistake never reach a terminal or a public CI log.
- **The tree:** a node is a mapping (keys in file order) or a scalar (kind INT or string, whether it was quoted, and its
  line). The checker and the tests work on this tree.

The parser tests in 3.4 cover each class of rejection, for example: `- item`, `{a: b}`, `[a]`, `&a`, `*a`, `<<:`,
`!!str`, `|`, `>`, `---`, `...`, `%YAML`, `'single'`, `"esc\"ape"`, `key:value`, `Key:`, a tab, a trailing space after
a scalar or a comment, `yes`, `010`, `1e3`, `1.5`, `0x10`, `~`.

### 3.3 The contract's structure

Top-level keys, all required, and no others:

| Key | Content |
|---|---|
| `version` | INT `1` |
| `supernet` | `10.0.0.0/8` |
| `exclusions` | Name → CIDR: exactly the eight ranges the lab must never use, by the names of section 4 |
| `providers` | Provider code → `name` and, except `gh`, `block` (the provider's `/12`) |
| `reserved` | Name → CIDR: the unallocated top-level `/12`s (section 4) |
| `sites` | Site code → site, in the order of design 3.2 |

**Site keys by kind** (the kind and status come from the registry, 3.4):

| Kind | Sites | Keys, all required |
|---|---|---|
| Account | `az0`, `aws0` | `provider`, `slot`, `status`, `region` |
| Network account | `gcp0` | `provider`, `slot`, `status`, `network` (holding only `mode`; its absence is a `gcp-global-network` finding) |
| Settings | `gh0` | `provider`, `slot`, `status` |
| Region, active | `az1`, `az2`, `aws1`, `aws2`, `gcp1`, `gcp2` | `provider`, `slot`, `status`, `region`, `zones`, `block`, `ranges`, `cluster`, `subnets` |
| Machine, active | `bm1`, `mac1` | `provider`, `slot`, `status`, `block`, `ranges`, `cluster`, `subnets`, `pools` |
| Reserved | `az3`, `az4`, `aws3`, `aws4`, `gcp3`, `gcp4`, `bm2`–`bm4`, `mac2`–`mac4` | `provider`, `slot`, `status`, `block` |

- `provider` is the code, `slot` an INT, `status` `active` or `reserved`, `region` the provider's region name.
- `zones`: exactly `z1`, `z2`, `z3` → zone name (string; Azure's are quoted, such as `"1"`).
- `ranges`: exactly `nodes`, `pods`, `services`, `reserve` → the four `/16`s of the block. On AWS and Azure, `nodes` is
  the VPC or VNet address space.
- `cluster`: `pods` and `services` → the site's first cluster's ranges, carved from `ranges.pods` and
  `ranges.services`. On a Google Cloud region site, also `subnet` → the zone key (`z1`) of the node subnet that is the
  GKE cluster's default subnet and holds `pods` and `services` as its secondary ranges (3.7). No other site has
  `subnet`.
- `subnets` on a region site: exactly the roles `nodes`, `lb`, `endpoints`, `cplane`, each → `z1`, `z2`, `z3` → CIDR.
  On a machine site: exactly `nodes` → CIDR (one machine, no zones).
- `pools` on a machine site: exactly `lb` → CIDR, the pool Cilium LB IPAM assigns LoadBalancer addresses from, a range
  *inside* `subnets.nodes` on the same L2 network (owner decision 2) that holds neither the subnet's first (network)
  nor its last (broadcast) address. A pool isn't a leaf: it is checked against its own subnet by `pool-range`, not by
  `overlap`.
- Key order in the file is `provider`, `slot`, `status`, `region`, `zones`, `block`, `ranges`, `cluster` (`pods`,
  `services`, `subnet`), `subnets`, `pools`, `network`, and roles `nodes`, `lb`, `endpoints`, `cplane`. The checker
  doesn't enforce order.

Example, the start of `az1` and of its subnets:

```yaml
  az1:
    provider: az
    slot: 1
    status: active
    region: eastus2
    zones:
      z1: "1"
```

```yaml
    subnets:
      nodes:
        z1: 10.16.0.0/19
```

**Comments in the file:** a header of at most four lines (what the file is, the design sections and decisions, that it
is a strict YAML subset checked by `make address-plan-check`), one comment line on each exclusion saying what it
protects, and one comment line above each provider's group of sites (its `/12`; for AWS, that zones are AZ IDs with
`use1-az3` left out because EKS can't use it; for Google Cloud, that GKE nodes use the `cluster.subnet` subnet in every
zone). Inline comments have two spaces before `#` (yamllint). Nothing else: the plan and the checker hold the reasons.

### 3.4 The checker

**Order:** parse (3.2), then decode against the structure in 3.3, then the registry rules, then the address rules. All
findings are collected and printed, sorted by path, then rule, then other.

**The registry** (`registry.go`) holds the design's fixed tables, which change only with the design:

- the supernet `10.0.0.0/8`;
- the eight exclusions by name and CIDR (section 4). The contract's `exclusions` must be exactly these, so no extra
  range, such as a host `/32`, can enter the public contract and pass the gate. The `exclusion` rule compares against
  the registry's values;
- the providers: code, name and block (`az` azure `10.16.0.0/12`, `aws` aws `10.32.0.0/12`, `gcp` google-cloud
  `10.48.0.0/12`, `bm` bare-metal `10.64.0.0/12`, `mac` macbook `10.80.0.0/12`, `gh` github with no block);
- the reserved blocks by name and CIDR (section 4);
- the 24 sites with provider, slot, kind and status (3.3);
- the role list, the zone keys, and the provider constants: AKS's reserved ranges `169.254.0.0/16`, `172.30.0.0/16`,
  `172.31.0.0/16`, `192.0.2.0/24` [S16]; RFC 1918's three blocks; EKS's service prefix `/12`–`/24` [S15]; AWS's VPC
  prefix `/16`–`/28` [S15]; AKS's service range smaller than `/12` [S16]; 256 nodes at a `/24` each for pods (design
  2.6, [S16][S17]); the AZ IDs where EKS can't place a cluster, `use1-az3`, `usw1-az2`, `cac1-az3` [A1]; `aws0`'s region
  `us-east-1` (design 3.2).

Each site's expected block is the provider's block plus `(slot − 1)` `/14`s, and its expected ranges are that block's
first to fourth `/16`. These derived values, never the contract's own `providers` or `block`, are what the site rules
compare against, so one wrong value can't cascade.

**Address values** are every CIDR in the file except `supernet` and the exclusions: provider and reserved blocks, site
blocks, ranges, cluster ranges, subnets and pools. **Leaves** are the subnets and cluster ranges of active sites: 90
in this contract (six region sites with 12 subnets and 2 cluster ranges each, and `bm1` and `mac1` with one subnet and
2 cluster ranges each). Pools aren't leaves, because each lies inside its own site's node subnet.

**Rules.** Each finding has a rule ID, a path (keys joined by `.`, such as `sites.aws1.subnets.nodes.z2`; for a missing
key, the path it should have), an other (empty unless the table says), a line number (the node's, or the parent's for
a missing key) and a message naming the values involved.

| Rule | Fails when | Path | Other |
|---|---|---|---|
| `syntax` | The parser rejects a line (3.2) | – | – |
| `schema` | A top-level key is unknown or missing; a site lacks a required key of its kind (3.3), or has a key its kind doesn't have, except `network` (reported by `gcp-global-network`) and any extra key on a reserved site (reported by `reserved-allocated`); a key inside `ranges`, `cluster`, `pools` or `network` is unknown (`cluster.subnet` counts as unknown everywhere except on a Google Cloud region site) or missing (any of the four `ranges`, `cluster.pods`, `cluster.services`, `pools.lb`, `network.mode`; a missing `cluster.subnet` is reported only by `gcp-cluster-subnet`), or a role inside `subnets` is unknown (on a machine site, anything but `nodes`); a mapping stands where a scalar belongs, or the reverse; `version` isn't INT 1; `slot` isn't an INT; `status`, `provider`, `region` or `cluster.subnet` isn't a NAME; a zone name or CIDR field is an INT | The key | – |
| `cidr` | A CIDR field's string isn't a canonical IPv4 prefix: `netip.ParsePrefix` accepts it, `Addr().Is4()` is true, and `Masked().String()` equals the text [G1] | The value | – |
| `supernet` | `supernet` isn't `10.0.0.0/8`, or an address value isn't inside `10.0.0.0/8` | The value | – |
| `top-level` | `providers` isn't exactly the registry's codes, names and blocks, or `reserved` isn't exactly its names and CIDRs (missing, extra or different) | The key | – |
| `exclusion-set` | `exclusions` isn't exactly the registry's eight names, each with its CIDR written exactly as the registry writes it: a name is missing, an extra name is present, or a value differs | `exclusions.<name>` | – |
| `exclusion` | An address value overlaps one of the registry's eight exclusions | The value | `exclusions.<name>` |
| `site-missing` | A registry site is absent | `sites.<code>` | – |
| `site-unknown` | A site code isn't in the registry | `sites.<code>` | – |
| `site-identity` | `provider` or `slot` doesn't match the code | That field | – |
| `site-status` | `status` isn't the registry's | `status` | – |
| `reserved-allocated` | A registry-reserved site has any key besides `provider`, `slot`, `status`, `block` | That key | – |
| `gcp-global-network` | `gcp0` has no `network`, or an active site other than `gcp0` has one | The `network` key | – |
| `gcp-custom-mode` | `sites.gcp0.network.mode` isn't `custom` | `mode` | – |
| `gcp-cluster-subnet` | On a Google Cloud region site, `cluster.subnet` is missing, or isn't `z1`, `z2` or `z3` | `cluster.subnet` | – |
| `home-region` | `az0`'s region isn't `az1`'s, or `aws0`'s isn't `us-east-1` | The slot-0 region | `sites.az1.region` for Azure, else empty |
| `distinct-regions` | A cloud's slot-1 and slot-2 regions are equal | `sites.<p>2.region` | `sites.<p>1.region` |
| `zones` | `zones` lacks `z1`, `z2` or `z3`, or has another key; a zone name repeats in the site; a name breaks the form the plan allows for its provider: Azure a digit `1`–`9`, AWS an AZ ID `[a-z]+[0-9]+-az[0-9]+` [A2], Google Cloud a standard zone, the region, `-` and one letter [A4]. Google Cloud AI zones (`<region>-ai<n><letter>`) are rejected on purpose: each shares fate with a parent standard zone, so it can't count as one of three zones (TOP-2) | The missing, extra or malformed key, or the higher-index duplicate | For a duplicate, the lower-index key |
| `eks-zone` | An AWS zone is one of the AZ IDs where EKS can't place a cluster | The zone key | – |
| `subnet-set` | A region site's `subnets` lacks a role, or a role lacks `z1`–`z3` or has another key; a machine site's lacks `nodes` | The missing or extra key | – |
| `site-block` | `block` isn't the derived block | `block` | – |
| `split` | A range isn't the derived `/16` | The range | – |
| `outside-block` | A subnet isn't inside the derived nodes `/16`, or `cluster.pods` or `cluster.services` isn't inside the derived pods or services `/16` | The leaf | `sites.<code>.ranges.<nodes, pods or services>` |
| `pool-range` | A machine site's `pools.lb` isn't inside its `subnets.nodes` (the contract's value), or holds that subnet's first (network) or last (broadcast) address. Cilium LB IPAM hands out every address of a CIDR block by default [C9], and hosts treat the broadcast address as broadcast | `pools.lb` | `sites.<code>.subnets.nodes` |
| `overlap` | Two leaves overlap, across all active sites | The greater path, in byte order | The smaller path |
| `aws-vpc-size` | On an AWS region site, `ranges.nodes` isn't `/16` to `/28` | `ranges.nodes` | – |
| `eks-service-range` | On an AWS region site, `cluster.services` is outside `/12`–`/24`, isn't inside an RFC 1918 block, or overlaps `ranges.nodes` (the contract's value: the VPC). One finding per site, however many conditions fail | `cluster.services` | – |
| `aks-reserved` | On an Azure region site, any address value of the site overlaps an AKS reserved range | The value | The reserved CIDR |
| `aks-service-range` | On an Azure region site, `cluster.services` is `/12` or larger | `cluster.services` | – |
| `pod-capacity` | An active site's `cluster.pods` holds fewer than 256 `/24`s (prefix longer than `/16`) | `cluster.pods` | – |

**Skips, so one defect gives only the findings the fixture table lists:** a rule never reads a value that is missing,
of the wrong kind or failed `cidr`; the content of unknown sites, of reserved sites' extra keys, and of extra zone or
role keys is not read; `network` on an active site other than `gcp0` is reported by `gcp-global-network` and nothing
else (on a reserved site it is a `reserved-allocated` finding, like any other extra key);
exclusion values are compared as text by `exclusion-set` only (never by `cidr`, `supernet` or `exclusion`); rules that
compare two values (`home-region`, `distinct-regions`, `zones` duplicates) skip when either is unusable.

**Provider rules of design 3.5 and where they are enforced:**

| Design 3.5 rule | Rule ID | Fixtures |
|---|---|---|
| An AWS VPC block is at most `/16` | `aws-vpc-size` | `aws-vpc-too-big` |
| EKS service range `/24`–`/12`, RFC 1918, outside the VPC | `eks-service-range` | `eks-service-too-small`, `eks-service-public`, `eks-service-in-vpc` |
| AKS avoids its four reserved ranges | `aks-reserved` | `aks-reserved-range` |
| AKS service range smaller than `/12` | `aks-service-range` | `aks-service-too-big` |
| GKE takes a `/24` of the pod range per node | `pod-capacity` (all clusters, design 2.6) | `gke-pods-too-small` |
| Google Cloud's VPC is global, named by `gcp0`; each region slot's subnets come from its own `/14` | `gcp-global-network`, `outside-block` | `gcp-network-missing`, `gcp-network-elsewhere`, `gcp-subnet-other-slot` |
| Google Cloud VPCs are custom mode | `gcp-custom-mode` | `gcp-auto-mode` |

**CLI** (`cli.go`):

- `address-plan-check [-list] <file>`, flags parsed with a `flag.FlagSet` in `ContinueOnError` mode; exactly one
  argument.
- Exit 0 with no findings, 1 with findings, 2 on usage errors, an unreadable file or one larger than 1 MiB (read
  through `io.LimitReader` with one byte to spare).
- Each finding is one line, `<file>:<line>: <rule>: <path>: <message>`, without `<line>:` when the line is 0. Then
  `address-plan-check: <file>: <n> findings`. On success, one line:
  `address-plan-check: <file>: ok, 12 active and 12 reserved sites, 90 leaf ranges` (counts computed).
- `-list`, only after a pass: every exclusion and address value as `<cidr> <path>`, sorted by address, then by prefix
  length (shorter first), then by path.
- No environment variable, network, subprocess or file other than the one named.

**Tests:**

- **`subset_test.go`**, table-driven with inline documents:
  - `TestSubsetAccepts`: a small document with whole-line and inline comments, a bare `#`, a quoted scalar, an INT and
    three levels of nesting yields the expected tree, kinds and line numbers;
  - `TestSubsetRejects`, one subtest per case, each with its expected line: a tab; CR; NUL; a byte-order mark; a
    non-ASCII byte; a line of spaces; a trailing space after a scalar (`a: b `), after a comment line (`# c `), after an
    inline comment (`a: b  # c `) and after a key that opens a mapping (`a: `); an odd indent; an indent of +4; an
    indented first entry; `- item`; `{a: b}`; `[a]`; `&a`; `*a`; `<<: *a`; `!!str x`; `|`; `>`; `---`; `...`;
    `%YAML 1.2`; `'single'`; `"a\"b"`; `"A"`; `key:value`; `Key: a`; `my key: a`; a duplicate key; an entry with no
    value and no children; a child under a scalar entry; a continuation line; the values `yes`, `on`, `null`, `~`,
    `010`, `1e3`, `1.5`, `0x10`; the key `on`; an empty file;
  - `TestSubsetLongLine`: a valid comment line of 100 KiB, then a line with a tab, yields `syntax` on the second line,
    so nothing after a long line goes unread;
  - `TestSubsetMessages`: a line holding an ESC byte (`0x1b`) and an upper-case token (`SECRETTOKEN`) yields a message
    that contains neither, only the line, the column and `byte 0x1b`; a line holding the value `yes` yields
    `reserved word yes`.
- **`registry_test.go`**, `TestRegistry`: the in-supernet exclusions (`10.0.0.0/12`, `10.96.0.0/12`,
  `10.240.0.0/12`), the provider blocks and the reserved blocks tile `10.0.0.0/8` exactly, with no gap or overlap;
  every derived site block lies in its provider's block and none overlaps another; there are 24 sites, 12 active and
  12 reserved, as design 3.2 lists.
- **`check_test.go`:**
  - `TestContract`: `../../contracts/sites.yaml` (the real contract, relative to the module) has no findings, 12
    active and 12 reserved sites, and 90 leaves;
  - `TestFixtures`: one subtest per `testdata/mutations/*.txt`, in sorted order (below);
  - `TestRuleCoverage`: every rule ID except `syntax` is expected by at least one fixture, every fixture has at least
    one change and one `expect`, and no fixture expects an unknown rule.
- **`cli_test.go`**, `TestRun`: exit 0 and the ok line on the real contract; exit 1 on a copy with one defect written
  to `t.TempDir()`; exit 2 with no argument, two arguments, a missing file and a file of 1 MiB + 1 byte; `-list` output
  contains the eight exclusions and the two pools, and is sorted.

**Fixture format.** A fixture is a set of changes to the real contract and the exact findings they must produce, so
fixtures never drift from the contract and each stays a few lines long. Lines:

- blank, or a comment starting with `#` (the first line says what the fixture breaks);
- `set <path> <scalar>`: the scalar is read with the parser's scalar rules, quotes included. It replaces a scalar, or
  adds the key, and any missing parent mappings, at the end of its mapping;
- `delete <path>`: removes a key and everything under it;
- `expect <rule> <path> [<other>]`.

An unknown verb, a wrong field count, a `delete` of a missing path or a `set` through a scalar fails the subtest. The
subtest parses the real contract afresh, applies the changes, runs the checker on the tree, compares the findings as
(rule, path, other) triples with the `expect` lines as exact multisets, and logs each finding in the CLI's format, so
`go test -v` shows them.

**The fixtures,** each with its changes and its exact findings, written `rule path [other]`:

| Fixture | Change | Findings |
|---|---|---|
| `overlap-in-site` | set `sites.aws1.subnets.nodes.z2` `10.32.16.0/20` | `overlap sites.aws1.subnets.nodes.z2 sites.aws1.subnets.nodes.z1` |
| `overlap-across-sites` | set `sites.az2.subnets.nodes.z1` `10.16.0.0/19` | `overlap sites.az2.subnets.nodes.z1 sites.az1.subnets.nodes.z1`; `outside-block sites.az2.subnets.nodes.z1 sites.az2.ranges.nodes` |
| `outside-site-block` | set `sites.gcp1.subnets.lb.z2` `10.56.97.0/24` (in `gcp3`'s block) | `outside-block sites.gcp1.subnets.lb.z2 sites.gcp1.ranges.nodes` |
| `outside-node-range` | set `sites.gcp1.subnets.lb.z2` `10.51.97.0/24` (in its own reserve) | `outside-block sites.gcp1.subnets.lb.z2 sites.gcp1.ranges.nodes` |
| `outside-service-range` | set `sites.bm1.cluster.services` `10.67.0.0/20` | `outside-block sites.bm1.cluster.services sites.bm1.ranges.services` |
| `exclusion-home-lan` | set `sites.bm1.subnets.nodes` `192.168.1.0/24` | `supernet sites.bm1.subnets.nodes`; `outside-block sites.bm1.subnets.nodes sites.bm1.ranges.nodes`; `exclusion sites.bm1.subnets.nodes exclusions.home-lan`; `exclusion sites.bm1.subnets.nodes exclusions.mac-networks-192`; `pool-range sites.bm1.pools.lb sites.bm1.subnets.nodes` (the pool is no longer inside the moved subnet) |
| `exclusion-homelab-pods` | set `sites.aws2.cluster.pods` `10.244.0.0/16` | `exclusion sites.aws2.cluster.pods exclusions.homelab-pods`; `exclusion sites.aws2.cluster.pods exclusions.homelab-pods-block`; `outside-block sites.aws2.cluster.pods sites.aws2.ranges.pods` |
| `exclusion-homelab-services` | set `sites.az1.cluster.services` `10.96.0.0/16` | `exclusion sites.az1.cluster.services exclusions.homelab-services`; `outside-block sites.az1.cluster.services sites.az1.ranges.services` |
| `exclusion-tailnet` | set `sites.mac1.cluster.pods` `100.64.0.0/16` | `supernet sites.mac1.cluster.pods`; `outside-block sites.mac1.cluster.pods sites.mac1.ranges.pods`; `exclusion sites.mac1.cluster.pods exclusions.tailnet` |
| `exclusion-defaults` | set `sites.gcp2.cluster.services` `10.0.0.0/16` | `exclusion sites.gcp2.cluster.services exclusions.defaults`; `outside-block sites.gcp2.cluster.services sites.gcp2.ranges.services` |
| `exclusion-homelab-pods-block` | set `sites.gcp1.cluster.pods` `10.240.0.0/16` | `exclusion sites.gcp1.cluster.pods exclusions.homelab-pods-block`; `outside-block sites.gcp1.cluster.pods sites.gcp1.ranges.pods` |
| `exclusion-mac-networks` | set `sites.aws1.subnets.endpoints.z3` `172.17.0.0/24` | `supernet sites.aws1.subnets.endpoints.z3`; `outside-block sites.aws1.subnets.endpoints.z3 sites.aws1.ranges.nodes`; `exclusion sites.aws1.subnets.endpoints.z3 exclusions.mac-networks-172` |
| `exclusion-missing` | delete `exclusions.tailnet` | `exclusion-set exclusions.tailnet` |
| `exclusion-extra` | set `exclusions.extra-host` `198.51.100.10/32` (an RFC 5737 documentation address) | `exclusion-set exclusions.extra-host` |
| `exclusion-changed` | set `exclusions.home-lan` `198.51.100.0/24` (RFC 5737) | `exclusion-set exclusions.home-lan` |
| `pool-outside-node-subnet` | set `sites.bm1.pools.lb` `10.64.1.0/26` | `pool-range sites.bm1.pools.lb sites.bm1.subnets.nodes` |
| `pool-broadcast` | set `sites.mac1.pools.lb` `10.80.0.192/26` (holds `10.80.0.255`) | `pool-range sites.mac1.pools.lb sites.mac1.subnets.nodes` |
| `aws-vpc-too-big` | set `sites.aws1.ranges.nodes` `10.32.0.0/15` | `aws-vpc-size sites.aws1.ranges.nodes`; `split sites.aws1.ranges.nodes` |
| `eks-service-too-small` | set `sites.aws2.cluster.services` `10.38.0.0/25` | `eks-service-range sites.aws2.cluster.services` |
| `eks-service-in-vpc` | set `sites.aws1.cluster.services` `10.32.128.0/20` | `eks-service-range sites.aws1.cluster.services`; `outside-block sites.aws1.cluster.services sites.aws1.ranges.services` |
| `eks-service-public` | set `sites.aws2.cluster.services` `11.0.0.0/16` | `eks-service-range sites.aws2.cluster.services`; `supernet sites.aws2.cluster.services`; `outside-block sites.aws2.cluster.services sites.aws2.ranges.services` |
| `aks-reserved-range` | set `sites.az1.cluster.services` `172.31.0.0/16` | `aks-reserved sites.az1.cluster.services 172.31.0.0/16`; `supernet sites.az1.cluster.services`; `outside-block sites.az1.cluster.services sites.az1.ranges.services`; `exclusion sites.az1.cluster.services exclusions.mac-networks-172` |
| `aks-service-too-big` | set `sites.az2.cluster.services` `10.144.0.0/12` | `aks-service-range sites.az2.cluster.services`; `outside-block sites.az2.cluster.services sites.az2.ranges.services` |
| `gke-pods-too-small` | set `sites.gcp1.cluster.pods` `10.49.0.0/17` | `pod-capacity sites.gcp1.cluster.pods` |
| `gcp-network-missing` | delete `sites.gcp0.network` | `gcp-global-network sites.gcp0.network` |
| `gcp-network-elsewhere` | set `sites.gcp1.network.mode` `custom` | `gcp-global-network sites.gcp1.network` |
| `gcp-auto-mode` | set `sites.gcp0.network.mode` `auto` | `gcp-custom-mode sites.gcp0.network.mode` |
| `gcp-subnet-other-slot` | set `sites.gcp2.subnets.nodes.z1` `10.48.128.0/19` (in `gcp1`'s node range) | `outside-block sites.gcp2.subnets.nodes.z1 sites.gcp2.ranges.nodes` |
| `gcp-cluster-subnet-missing` | delete `sites.gcp2.cluster.subnet` | `gcp-cluster-subnet sites.gcp2.cluster.subnet` |
| `gcp-cluster-subnet-unknown` | set `sites.gcp1.cluster.subnet` `z4` | `gcp-cluster-subnet sites.gcp1.cluster.subnet` |
| `cluster-subnet-elsewhere` | set `sites.az1.cluster.subnet` `z1` | `schema sites.az1.cluster.subnet` |
| `site-missing` | delete `sites.gcp2` | `site-missing sites.gcp2` |
| `site-unknown` | set `sites.oci1.provider` `oci` | `site-unknown sites.oci1` |
| `site-identity` | set `sites.aws2.slot` `3` | `site-identity sites.aws2.slot` |
| `site-status` | set `sites.aws4.status` `active` | `site-status sites.aws4.status` |
| `reserved-subnets` | set `sites.gcp3.subnets.nodes.z1` `10.56.0.0/19` | `reserved-allocated sites.gcp3.subnets` |
| `reserved-region` | set `sites.az4.region` `westus2` | `reserved-allocated sites.az4.region` |
| `reserved-network` | set `sites.gcp3.network.mode` `custom` | `reserved-allocated sites.gcp3.network` |
| `home-region-azure` | set `sites.az0.region` `centralus` | `home-region sites.az0.region sites.az1.region` |
| `home-region-aws` | set `sites.aws0.region` `us-east-2` | `home-region sites.aws0.region` |
| `same-region` | set `sites.aws2.region` `us-east-1` | `distinct-regions sites.aws2.region sites.aws1.region` |
| `zones-duplicate` | set `sites.az2.zones.z3` `"2"` | `zones sites.az2.zones.z3 sites.az2.zones.z2` |
| `zones-wrong-region` | set `sites.gcp1.zones.z1` `us-central1-a` | `zones sites.gcp1.zones.z1` |
| `zones-az-name` | set `sites.aws1.zones.z2` `us-east-1b` | `zones sites.aws1.zones.z2` |
| `zones-missing` | delete `sites.aws1.zones.z3` | `zones sites.aws1.zones.z3` |
| `zones-unquoted` | set `sites.az1.zones.z1` `1` | `schema sites.az1.zones.z1` |
| `eks-zone` | set `sites.aws1.zones.z3` `use1-az3` | `eks-zone sites.aws1.zones.z3` |
| `subnet-missing-zone` | delete `sites.gcp2.subnets.nodes.z3` | `subnet-set sites.gcp2.subnets.nodes.z3` |
| `subnet-missing-role` | delete `sites.az1.subnets.cplane` | `subnet-set sites.az1.subnets.cplane` |
| `subnet-extra-zone` | set `sites.aws2.subnets.lb.z4` `10.36.99.0/24` | `subnet-set sites.aws2.subnets.lb.z4` |
| `schema-unknown-key` | set `sites.aws1.colour` `blue` | `schema sites.aws1.colour` |
| `schema-missing-key` | delete `sites.az1.region` | `schema sites.az1.region` |
| `ranges-nodes-missing` | delete `sites.aws1.ranges.nodes` | `schema sites.aws1.ranges.nodes` (`aws-vpc-size`, `split` and the VPC part of `eks-service-range` skip the missing value) |
| `cluster-services-missing` | delete `sites.gcp1.cluster.services` | `schema sites.gcp1.cluster.services` |
| `cluster-pods-missing` | delete `sites.bm1.cluster.pods` | `schema sites.bm1.cluster.pods` |
| `schema-version` | set `version` `2` | `schema version` |
| `schema-slot-type` | set `sites.gcp1.slot` `one` | `schema sites.gcp1.slot` |
| `cidr-host-bits` | set `sites.aws1.subnets.nodes.z1` `10.32.0.1/19` | `cidr sites.aws1.subnets.nodes.z1` |
| `cidr-leading-zero` | set `sites.az2.cluster.pods` `10.021.0.0/16` | `cidr sites.az2.cluster.pods` |
| `supernet-value` | set `supernet` `10.0.0.0/9` | `supernet supernet` |
| `top-level-provider` | set `providers.aws.block` `10.48.0.0/12` | `top-level providers.aws.block` |
| `top-level-reserved` | delete `reserved.future-sites` | `top-level reserved.future-sites` |
| `site-block` | set `sites.bm1.block` `10.68.0.0/14` | `site-block sites.bm1.block` |
| `split` | set `sites.mac1.ranges.services` `10.83.0.0/16` | `split sites.mac1.ranges.services` |

If a fixture's findings differ from this table when coded, the coder stops and reports rather than editing the
expectation, because the difference means a rule or a skip doesn't match this plan.

### 3.5 `make/address-plan.mk` and `check.sh`

The fragment follows the convention in the `Makefile` header in full: two documented targets, both in `.PHONY`, one
recipe line each, comments only as whole lines in column 1, no `#` elsewhere, no `define`, no trailing `\`, no
`$(MAKE)`, no `shell`, and no variables besides its two `HELP.*` lines.

```make
address-plan-check:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/address-plan-check/check.sh check

address-plan-evidence:
	$(CONTAINER_CLI) run $(RO_RUN) --network none --cpus 2 --memory 2G $(GO_IMAGE) sh tools/address-plan-check/check.sh evidence
```

- `HELP.address-plan-check := Check contracts/sites.yaml and run the checker's tests, in the go image, offline` and
  `HELP.address-plan-evidence := Print every test and fixture result and the address plan's ranges, in the go image`.
- **Read order gotcha:** make includes fragments in sorted order, so this file is read *before* `containers.mk`.
  `RO_RUN` and `GO_IMAGE` are therefore used only inside recipes, which make expands after reading every makefile,
  and never in a parse-time `:=`, `ifeq` or prerequisite. The fragment's header comment says so.
- Every flag is on dev-images plan 3.14's allowlist: `RO_RUN` (`--rm`, `--user 10001:10001`,
  `--volume $(ROOT):/work:ro`, `--workdir /work`), `--network none`, `--cpus`, `--memory`, then the validated image
  variable. No volume, so the containers stay unnamed (dev-images plan 3.7). The words after the image are the
  container's command; the only path is the fixed `tools/address-plan-check/check.sh`.
- `GO_IMAGE` is the lock digest by default (`IMAGES=auto`); `IMAGES=local` uses a local build.

**`check.sh`** (POSIX `sh`, `set -eu`, two-space indent):

- `cd /work/tools/address-plan-check`; export `GOPROXY=off`, `GOWORK=off` and
  `GOFLAGS='-mod=readonly -buildvcs=false'` (the image's `-buildvcs=false` kept), so an accidental dependency fails at
  once instead of trying the network.
- `check`: `gofmt -l .` must print nothing (if it prints file names, the script shows them and exits 1, since `gofmt`
  itself exits 0); `go vet ./...`; `go test -count=1 ./...`;
  `go run ./cmd/address-plan-check /work/contracts/sites.yaml`.
- `evidence`: `go test -count=1 -v ./...`, which prints a `--- PASS` line for every test and subtest, with each
  fixture's logged findings; then `go run ./cmd/address-plan-check -list /work/contracts/sites.yaml`.
- Anything else: a usage line on stderr, exit 2.
- Nothing is written under `/work`: the test binaries, build cache and `go run` output go to `/tmp` and the image's
  `/cache/go/build`, both in the container's own filesystem.

### 3.6 `.github/workflows/address-plan.yml`

- `name: address-plan`. Triggers `push` and `pull_request`, each with the same `paths`: `contracts/sites.yaml`,
  `tools/address-plan-check/**`, `make/address-plan.mk`, `make/containers.mk`, `containers/images.lock`, `Makefile`,
  `.github/workflows/address-plan.yml`. No `pull_request_target`, `workflow_run` or `workflow_dispatch`.
- `permissions: contents: read` at the top level only; no `id-token`, no `secrets.` reference.
- One job, `address-plan`: `runs-on: ubuntu-24.04`, `timeout-minutes: 15`. Steps:
  1. `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1  # v7.0.1` with `persist-credentials: false`, the
     commit `lint.yml` pins;
  2. `run: make address-plan-check CONTAINER_CLI=docker IMAGES=lock`. `IMAGES=lock` makes CI run the same digest as the
     Mac, pulled anonymously (design 3.11), and fail clearly if the lock were ever empty. No `${{ }}` in any `run:`.
- Inline comments have two spaces before `#`; sequences indented consistently (yamllint).

### 3.7 Interfaces others rely on

- **Reading the contract:** Terraform reads it with `yamldecode(file(...))`. Every value decodes to a string except
  `version` and `slot`, which are numbers. Sites are found by code (`sites.aws1`), never by position.
- **What each consumer takes:**
  - the naming module: site codes, `provider`, `slot`, `status`;
  - region stacks: `region`, `zones`, `ranges.nodes` (the VPC or VNet space), `subnets.<role>.<zone>`; on Google Cloud
    also `cluster.subnet`, `cluster.pods` and `cluster.services`, to create the two secondary ranges on that subnet;
  - cluster definitions: `cluster.pods` and `cluster.services`, set explicitly on every cluster (design 2.6), with the
    DNS service address taken as host 10 of `cluster.services` where a provider needs one (AKS's `dns_service_ip`).
    GKE Standard 1.29 and later puts Services in `34.118.224.0/20` unless a services secondary range is given [A7], and
    AKS overlay and kind default pods to `10.244.0.0/16` [A5][S20], so the explicit ranges are required, not optional;
  - **Cilium** (NET-3) reads `cluster.pods` in every cluster whose pods it addresses. Its default IPAM, cluster-pool,
    allocates from its own pool, which defaults to `10.0.0.0/8` and ignores the Kubernetes pod CIDR; that pool holds
    every lab node network, and Cilium warns that a node network inside it loses node-to-node connectivity [C1]. So
    Cilium's pool is either set from `cluster.pods` (`ipam.operator.clusterPoolIPv4PodCIDRList`, with
    `clusterPoolIPv4MaskSize` 24), or Cilium follows the cluster's own pod CIDR (`ipam.mode=kubernetes`, or the
    provider's IPAM on AKS and GKE). It never uses its default. **On EKS only,** Cilium may instead run in ENI mode
    (its default there [C8]) or chained on the VPC CNI, with pods in the zone's `subnets.nodes.<zone>` (section 9).
    AWS then manages pod addresses [C6][C7], and that cluster doesn't use `cluster.pods`;
  - the bare-metal and Mac cluster definitions: `subnets.nodes` (the lab-only network or the Docker network) and
    `pools.lb`, the pool Cilium LB IPAM assigns LoadBalancer addresses from, announced with Cilium L2 announcements on
    that same network [C9], on both `bm1` and `mac1`. The node network keeps the pool out of DHCP, static node
    addresses and Docker's container allocation. Every address of the pool is usable, because `pool-range` keeps the
    subnet's network and broadcast addresses out of it, so Cilium's default of handing out a block's first and last
    addresses [C9] is safe. Cloud Provider KIND isn't a user of the pool: it gives each Service the Docker-assigned
    address of its own container, outside the pool, and it runs on the host or with the container runtime's socket,
    which design 2.1 and skill `dev-containers` don't allow [K1];
  - the overlay increment: `reserved.cross-site`.
- **Before an apply:** stacks that the deploy container applies with credentials will read this contract, and CI runs
  only after a push. The package that owns the session and lab tooling should refuse to apply while
  `make address-plan-check` fails (a note from the security engineer's review, for that package).
- **Roles and zones as name parts:** role codes (`nodes`, `lb`, `endpoints`, `cplane`) are lowercase letters of at most
  9 characters and zone keys are `z1`–`z3`, so a name such as `pc-aws1-nodes-z1` fits design 3.3. The component list
  itself belongs to `naming-tags`.
- **How each cloud uses the per-zone subnets** (owner decision 1):
  - **AWS:** subnets are zonal, so each zone's node pool uses that zone's `subnets.nodes.<zone>`.
  - **Azure:** subnets are regional, and AKS gives each node pool its own subnet in the VNet [A5], so each zone's node
    pool uses that zone's subnet. With AKS overlay, pods come from the cluster-wide pod CIDR, not from any subnet [A5],
    so every node pool draws from the one `cluster.pods`.
  - **Google Cloud:** subnets are regional too, but on GKE a node pool on an additional subnet takes its node *and*
    pod addresses from that subnet's own ranges, and those ranges serve one cluster [A6]. So per-zone node pools on
    per-zone subnets would each need their own pod range. Instead, `cluster.subnet` names one node subnet, `z1`, as the
    GKE cluster's default subnet. It holds `cluster.pods` and `cluster.services` as its two secondary ranges. Every
    GKE node pool, the ones node auto-provisioning creates included (PLAT-9), uses that subnet and spreads across
    `z1`–`z3` with node locations. `nodes.z2` and `nodes.z3` aren't assigned to the cluster: they hold the zone's VMs
    (TOP-5). `cplane` ranges may stay unused.
- **Why one GKE subnet, not per-zone pod ranges:** it is GKE's native layout; it keeps the whole pods `/16` for one
  cluster, so `pod-capacity`'s 256-node floor holds; node auto-provisioning picks a subnet by free addresses, not by
  zone [A6], so per-zone pod ranges wouldn't stay zone-aligned anyway; and it changes neither design 3.5 (per-zone
  subnets remain in every node `/16`) nor decision 0004, nor D2. A `/19` holds about 8,190 nodes, far above 256.
- **Changing the contract later:** moving a region or zone is an edit to `contracts/sites.yaml` only (0009); adding a
  site, a role or a new kind of allocation (overlay addresses, a pod range for a GKE node pool on another subnet, an AWS
  secondary VPC range) also changes the checker's registry, so the package that does it needs both paths.
- **`make address-plan-check`** is the gate every later change to the contract passes, locally and in CI.

## 4. Choices and values

**Exclusions** (exactly these eight names and CIDRs, as the checker requires; design 2.6 and 3.5, decision 0004):

| Name | CIDR | Protects |
|---|---|---|
| `defaults` | `10.0.0.0/12` | Provider and tool defaults (AKS's documented `10.0.0.0/16`, Talos in Docker's `10.5.0.0/24`) |
| `homelab-services` | `10.96.0.0/12` | The personal homelab's services; also the Kubernetes and kind default |
| `homelab-pods-block` | `10.240.0.0/12` | The `/12` holding the homelab's pods |
| `homelab-pods` | `10.244.0.0/16` | The personal homelab's pods; also the AKS overlay and kind default |
| `mac-networks-172` | `172.16.0.0/12` | The Mac's container networks (Docker's defaults) |
| `mac-networks-192` | `192.168.0.0/16` | The Mac's container networks, and the home LAN's block |
| `home-lan` | `192.168.1.0/24` | The home LAN |
| `tailnet` | `100.64.0.0/10` | The personal tailnet |

Only ranges already public in decision 0004 appear. No host address, router or tailnet node address is ever written
in the contract (dev-images owner decision 2.4).

**Providers:** `az` azure `10.16.0.0/12`; `aws` aws `10.32.0.0/12`; `gcp` google-cloud `10.48.0.0/12`; `gh` github
(no block); `bm` bare-metal `10.64.0.0/12`; `mac` macbook `10.80.0.0/12`.

**Reserved:** `future-sites` `10.112.0.0/12` (TOP-6, four `/14`s for free extra sites); `cross-site` `10.128.0.0/12`
(overlay and other ranges between sites, assigned in the overlay increment); `reserve-1` to `reserve-6`:
`10.144.0.0/12`, `10.160.0.0/12`, `10.176.0.0/12`, `10.192.0.0/12`, `10.208.0.0/12`, `10.224.0.0/12`.

**Slot-0 and settings sites:** `az0` region `eastus2` (home: as `az1`); `aws0` region `us-east-1` (global services'
endpoints); `gcp0` with `network: mode: custom` (the global VPC is `gcp0`'s); `gh0` with no addresses.

**Active region and machine sites.** `cluster.pods` is the whole pods `/16` in every site. `gcp1` and `gcp2` also
have `cluster.subnet: z1`.

| Site | Region | `z1`, `z2`, `z3` | Block | nodes | pods | services | reserve | `cluster.services` |
|---|---|---|---|---|---|---|---|---|
| `az1` | `eastus2` | `"1"`, `"2"`, `"3"` | `10.16.0.0/14` | `10.16.0.0/16` | `10.17.0.0/16` | `10.18.0.0/16` | `10.19.0.0/16` | `10.18.0.0/20` |
| `az2` | `centralus` | `"1"`, `"2"`, `"3"` | `10.20.0.0/14` | `10.20.0.0/16` | `10.21.0.0/16` | `10.22.0.0/16` | `10.23.0.0/16` | `10.22.0.0/20` |
| `aws1` | `us-east-1` | `use1-az1`, `use1-az2`, `use1-az4` | `10.32.0.0/14` | `10.32.0.0/16` | `10.33.0.0/16` | `10.34.0.0/16` | `10.35.0.0/16` | `10.34.0.0/20` |
| `aws2` | `us-east-2` | `use2-az1`, `use2-az2`, `use2-az3` | `10.36.0.0/14` | `10.36.0.0/16` | `10.37.0.0/16` | `10.38.0.0/16` | `10.39.0.0/16` | `10.38.0.0/20` |
| `gcp1` | `us-east4` | `us-east4-a`, `us-east4-b`, `us-east4-c` | `10.48.0.0/14` | `10.48.0.0/16` | `10.49.0.0/16` | `10.50.0.0/16` | `10.51.0.0/16` | `10.50.0.0/20` |
| `gcp2` | `us-central1` | `us-central1-a`, `us-central1-b`, `us-central1-c` | `10.52.0.0/14` | `10.52.0.0/16` | `10.53.0.0/16` | `10.54.0.0/16` | `10.55.0.0/16` | `10.54.0.0/20` |
| `bm1` | – | – | `10.64.0.0/14` | `10.64.0.0/16` | `10.65.0.0/16` | `10.66.0.0/16` | `10.67.0.0/16` | `10.66.0.0/20` |
| `mac1` | – | – | `10.80.0.0/14` | `10.80.0.0/16` | `10.81.0.0/16` | `10.82.0.0/16` | `10.83.0.0/16` | `10.82.0.0/20` |

**Subnets of a region site,** with `N` the second octet of its nodes `/16` (16, 20, 32, 36, 48 or 52):

| Role | `z1` | `z2` | `z3` |
|---|---|---|---|
| `nodes` | `10.N.0.0/19` | `10.N.32.0/19` | `10.N.64.0/19` |
| `lb` | `10.N.96.0/24` | `10.N.97.0/24` | `10.N.98.0/24` |
| `endpoints` | `10.N.100.0/24` | `10.N.101.0/24` | `10.N.102.0/24` |
| `cplane` | `10.N.104.0/28` | `10.N.104.16/28` | `10.N.104.32/28` |

Left free in each node `/16`: `10.N.99.0/24`, `10.N.103.0/24`, `10.N.104.48`–`10.N.127.255` and `10.N.128.0/17`.

**Subnets and pools of the machine sites:** `bm1` `subnets.nodes: 10.64.0.0/24` (the lab-only node network, never the
home LAN, design 3.5) with `pools.lb: 10.64.0.128/26`; `mac1` `subnets.nodes: 10.80.0.0/24` (the Docker network of the
first local cluster) with `pools.lb: 10.80.0.128/26`. Each pool ends at `.191`, below the segment's broadcast address
`.255`.

**Reserved sites,** with only `provider`, `slot`, `status: reserved` and `block`: `az3` `10.24.0.0/14`, `az4`
`10.28.0.0/14`, `aws3` `10.40.0.0/14`, `aws4` `10.44.0.0/14`, `gcp3` `10.56.0.0/14`, `gcp4` `10.60.0.0/14`, `bm2`
`10.68.0.0/14`, `bm3` `10.72.0.0/14`, `bm4` `10.76.0.0/14`, `mac2` `10.84.0.0/14`, `mac3` `10.88.0.0/14`, `mac4`
`10.92.0.0/14`.

**Why these values:**

- **Zones.**
  - **Azure:** East US 2 lists four zones and Central US three [A3a]. Logical zone numbers map to physical zones per
    subscription, and the mapping is fixed when the subscription is created; a zone added later keeps its number only
    in subscriptions that existed before it [A3]. The lab's subscription doesn't exist yet (design 2.12 step 2), so in
    `eastus2` its logical `"1"`–`"3"` may include the newest physical zone. `"1"`, `"2"`, `"3"` is therefore a default,
    checked once the subscription exists (section 9), not a fact.
  - **AWS:** zones are AZ IDs, which name the same place in every account (0009) [A2]; `aws1` leaves out `use1-az3`,
    where EKS can't place a cluster [A1], and takes the lowest three of the rest.
  - **Google Cloud:** standard zone names are the region, `-` and one letter [A4]; `gcp2` takes `a`, `b`, `c` of its
    four standard zones, matching `gcp1`. AI zones, such as `us-central1-ai1a` in Lincoln, Nebraska, are left out on
    purpose: each shares fate with a parent standard zone and needs reserved capacity [A4a], so it can't be one of a
    site's three zones (TOP-2). The `zones` rule's one-letter form rejects them.
- **Every subnet is allocated now, for every role and zone.** The three cloud network packages of a later increment
  will run in parallel. If they had to add subnets, they would all edit `contracts/sites.yaml`, which design 3.1
  forbids (one owner per file). With every allocation here, they only read.
- **Node subnets `/19` per zone:** about 8,190 addresses each, eksctl's default size and what EKS calls suitable for
  most workloads [A8]. That holds SC-2's hundred nodes, the TOP-5 VMs and internal load-balancer addresses, and still
  thousands of pods if the mesh increment chooses a mode where pods take VPC addresses on AWS (Cilium ENI mode, or the
  VPC CNI chained under Cilium, section 9).
- **`lb` `/24` per zone:** an ALB needs a subnet of at least `/27` with eight free addresses in each zone, per load
  balancer [A9]; a `/24` holds several.
- **`endpoints` `/24` per zone:** private and interface endpoints take one address per zone each.
- **`cplane` `/28` per zone:** EKS recommends at least a `/28` for the subnets of its control-plane interfaces [A8], and
  AKS's API server subnet needs at least a `/28` [A10].
- **`cluster.services` `/20`:** the first `/20` of the services `/16`, leaving fifteen more for later clusters, as
  design 3.5's "carved from it" intends. It fits EKS (`/24`–`/12`), AKS (smaller than `/12`), and GKE's default
  services size of `/20` [A7].
- **`cluster.pods` the whole `/16`:** 256 nodes at a `/24` each (design 2.6); the 256-node floor gives SC-2's hundred
  nodes room for surge during upgrades.
- **`bm1` and `mac1` nodes `/24` with the pool inside** (owner decision 2, which the bare-metal and Kubernetes platform
  engineers agreed): one machine each holds the gateway, a control-plane VIP, a few node VMs or kind nodes plus one for
  each rolling upgrade, and the TOP-5 VMs, well under 100 addresses. On both sites, Cilium LB IPAM assigns
  LoadBalancer addresses from the pool, and Cilium L2 announcements answer ARP for them on the node segment [C9], so
  the pool sits inside the `/24`. A `/26` (64 addresses) is plenty for the ingress, the Istio east-west gateways and
  `clustermesh-apiserver`. The pool is `.128/26`, not the top `/26`, so it holds neither the network address `.0` nor
  the broadcast address `.255`: Cilium LB IPAM hands out a block's first and last addresses by default [C9], and a
  Service on `.255` would be unreachable, because hosts treat that address as broadcast. `.0`–`.127` hold the nodes
  and VMs, and `.192`–`.254` stay free. The node network keeps the pool out of DHCP, static node addresses and Docker's
  own container allocation (3.7).
- **`cluster.subnet: z1` on Google Cloud:** the reasons are in 3.7 (owner decision 1).
- **The four roles and their names:** design 3.5's "load balancers, endpoints and control-plane subnets" plus nodes.

## 5. Skills the coder must load

`network`, `dev-containers` and `developer-platform` (make 3.81 limits and the fragment gotchas).

## 6. Verification

Everything runs on the Mac with the host tools of design 2.1 and the Apple `container` CLI; nothing needs an account.

**V1. Lint.** `make lint` exits 0: yamllint passes `contracts/sites.yaml` and actionlint passes
`.github/workflows/address-plan.yml`.

**V2. The check.** `make address-plan-check` exits 0. The output shows `gofmt` printing nothing, `go vet` clean,
`ok  github.com/andreibadescu/polycloud/tools/address-plan-check` and
`?  github.com/andreibadescu/polycloud/tools/address-plan-check/cmd/address-plan-check  [no test files]` from
`go test`, and last
`address-plan-check: /work/contracts/sites.yaml: ok, 12 active and 12 reserved sites, 90 leaf ranges`.

**V3. Evidence.** `make address-plan-evidence` exits 0 and shows, from `go test -v`, a `--- PASS` line for each of
`TestSubsetAccepts`, `TestSubsetRejects` (with a subtest per case of 3.4), `TestSubsetLongLine`, `TestSubsetMessages`,
`TestRegistry`, `TestContract`, `TestFixtures` (with `--- PASS: TestFixtures/<name>` for all 64 fixtures in the table
of 3.4, each with its logged findings), `TestRuleCoverage` and `TestRun`, then the `-list` output. QA checks:

- D1: `overlap-in-site` and `overlap-across-sites` show `overlap`; `outside-site-block` shows `outside-block`; each
  homelab exclusion has a fixture whose findings include `exclusion` naming it: `exclusion-home-lan`
  (`192.168.1.0/24`), `exclusion-homelab-pods` (`10.244.0.0/16`), `exclusion-homelab-services` (`10.96.0.0/12`),
  `exclusion-tailnet` (`100.64.0.0/10`);
- D3: every row of the provider-rules table in 3.4 has a fixture listed and passing with its rule;
- D4: the `-list` output holds the four exclusions, `exclusion-missing`, `exclusion-extra` and `exclusion-changed` show
  that the list must stay exactly as it is, and V2 passed, so no allocation overlaps them;
- owner decisions 1 and 2: `gcp-cluster-subnet-*`, `cluster-subnet-elsewhere`, `pool-outside-node-subnet` and
  `pool-broadcast` pass, and the `-list` output holds both pools inside their node subnets;
- every required key is checked: `schema-missing-key`, `ranges-nodes-missing`, `cluster-services-missing` and
  `cluster-pods-missing` pass.

**V4. The contract, by reading `contracts/sites.yaml`:**

- the 24 sites of design 3.2, with the providers, slots, statuses, regions, zones and values of section 4;
- D2: `az1`, `az2`, `aws1`, `aws2`, `gcp1` and `gcp2` each have `subnets.nodes.z1`–`z3` inside `ranges.nodes`, and
  three distinct names in `zones`; `az3`, `az4`, `aws3`, `aws4`, `gcp3` and `gcp4` (and `bm2`–`bm4`, `mac2`–`mac4`) have
  only `provider`, `slot`, `status: reserved` and `block`;
- exactly the eight exclusions of section 4;
- `gcp1` and `gcp2` with `cluster.subnet: z1`; `bm1` and `mac1` with `pools.lb` as the `.128/26` of their node `/24`,
  ending at `.191`;
- regions and zones as decision 0009 says: slot 1 `eastus2`, `us-east-1`, `us-east4`; slot 2 `centralus`, `us-east-2`,
  `us-central1`; AWS zones as AZ IDs, without `use1-az3`;
- no host addresses or other personal data; comments only as 3.3 allows.

**V5. Independent probes (QA as a penetration tester of the checker).** In the `go` image, with no network, QA copies
the contract to `/tmp`, makes its own edits with `sed` or a heredoc, and runs the checker on the copy:

```sh
container run --rm --network none --user 10001:10001 --cpus 2 --memory 2G --volume "$PWD":/work:ro \
  --workdir /work/tools/address-plan-check <POLYCLOUD_GO_IMAGE from containers/images.lock> sh -c '<edit, then
  GOPROXY=off go run ./cmd/address-plan-check /tmp/sites.yaml>'
```

Each probe must exit 1 with the stated finding:

- an anchor and alias (`x: &a` ... `y: *a`), a merge key `<<:`, a tab indent, a duplicate `aws1:` block, a flow mapping
  `{}`, the value `yes`, the key `on:`, a trailing space after a comment → `syntax` with the right line, and a message
  that repeats nothing from the line but a reserved word;
- a comment line of 100 KiB near the top, then a duplicate `aws1:` block further down → `syntax` on the duplicate's
  line, so the long line doesn't hide what follows;
- an extra exclusion `extra-host: 198.51.100.10/32` (an RFC 5737 documentation address) → `exclusion-set`;
- `sites.aws2.cluster.services` deleted → `schema`;
- `mac1`'s `pools.lb` set to `10.80.0.224/27` (holds the broadcast address) → `pool-range`;
- `aws1`'s `nodes.z3` moved to `10.48.0.0/19` → `overlap` with `gcp1`'s `nodes.z1`, and `outside-block`;
- `mac1`'s `cluster.services` set to `10.96.0.0/20` → `exclusion` (`homelab-services`) and `outside-block`;
- a subnet written `10.32.0.1/19` → `cidr`;
- `aws1`'s `zones.z1` set to `use1-az3` → `eks-zone`;
- `gcp0`'s `mode` set to `auto` → `gcp-custom-mode`.

**V6. Another parser reads the same values.** In the `infra` image, with no network, Terraform decodes the contract.
With piped input, `terraform console` prints only the result of the last expression [T1], so the one container runs
`terraform console` once per expression, printing each expression before its result:

```sh
container run --rm --network none --user 10001:10001 --cpus 1 --memory 1G --volume "$PWD":/work:ro --workdir /tmp \
  <POLYCLOUD_INFRA_IMAGE from containers/images.lock> sh -c '
  s="yamldecode(file(\"/work/contracts/sites.yaml\")).sites"
  for e in "$s.az1.zones" "length(keys($s))" "type($s.aws1.slot)" "type($s.az1.zones.z1)" "$s.aws1.subnets.nodes.z1"
  do printf "== %s\n" "$e"; printf "%s\n" "$e" | terraform console || exit 1; done'
```

Expected, after the five `==` lines in turn: the `az1` zones as the strings `"1"`, `"2"`, `"3"`; `24`; `number` (so
`slot` decodes as a number, not a string Terraform would convert in arithmetic); `string` (so an Azure zone decodes as
a string); `"10.32.0.0/19"`. The `type` function exists only in `terraform console` and isn't meant to be nested in a
larger expression [T2], which is why each check is its own run.
yamllint in V1 is a second, YAML 1.1 parser. If `terraform console` refuses to run in an empty directory, QA records
that and reports it; the rest of V6 stands on V1.

**V7. Make conventions.** On the Mac's GNU Make 3.81:

- `make help` lists `address-plan-check` and `address-plan-evidence` with their help lines;
- `make -n address-plan-check address-plan-evidence` prints exactly two `container run` lines, each with only
  `--rm --user 10001:10001 --volume <worktree>:/work:ro --workdir /work --network none --cpus 2 --memory 2G`, the
  `go` image digest from `containers/images.lock`, and `sh tools/address-plan-check/check.sh check` or `evidence`;
- in `make/address-plan.mk`, a search finds no `#` outside column 1, no `define`, no line ending in `\`, no `MAKE`, no
  `shell`, and no `RO_RUN` or `GO_IMAGE` outside recipe and comment lines.

**V8. Hygiene.**

- `git diff --name-only` against the base branch lists only the four paths of section 1 (and this plan);
- `tools/address-plan-check/go.mod` has no `require` and no `go.sum` exists;
- a search of `tools/address-plan-check` for `"os/exec"`, `"net"`, `"net/http"` and `os.Getenv` finds nothing;
- `check.sh` exports `GOPROXY=off`.

**V9. CI, after the owner pushes.** The `address-plan` workflow runs on the push and passes. Reading it confirms
section 3.6: top-level `contents: read` only, the checkout pinned by full commit SHA with `persist-credentials: false`,
no `${{ }}` in `run:`.

**Evidence for each requirement and done-when criterion:**

| Item | Evidence |
|---|---|
| D1 | V2 (passes in the `go` container), V3 (overlap, outside-block and the four homelab exclusion fixtures) |
| D2 | V4, and the fixtures `zones-*`, `subnet-*`, `reserved-*`, `site-status` in V3 |
| D3 | V3, the provider-rules table of 3.4 |
| D4 | V4, V3 (`exclusion-missing`, `exclusion-extra`, `exclusion-changed` and the `-list` output), V2 |
| NET-5 | V2 (one plan, every leaf checked against every other), V3 (`overlap-in-site`, `overlap-across-sites`), V5 |
| TOP-1 | V4 (providers `azure`, `aws`, `google-cloud`, `bare-metal`, with their sites), V3 (`site-missing`, `top-level-provider`) |
| TOP-2 | V4 (two regions per cloud, three zones each, room for slots 3–4), V3 (`same-region`, `zones-*`, `subnet-*`) |
| TOP-3 | V4 (`bm1` and `mac1` own blocks), V3 (`exclusion-home-lan` on `bm1`, the homelab exclusions) |
| TOP-6 | V4 (`reserved.future-sites`), V3 (`top-level-reserved`) |
| SEC-9 | V4 and V3 (every homelab range excluded, `exclusion-missing`, `exclusion-extra`), V5 |
| CON-3 | V3 (`exclusion-homelab-pods`, `exclusion-homelab-services`), V7 (no target touches the homelab) |

## 7. Cost

- **Billable:** nothing. No cloud account, resource or paid service is touched.
- **Per hour:** $0 (estimate).
- **Spend request:** none needed for QA.
- **Teardown:** none. Both targets use `--rm` containers with no volume. A cold `make address-plan-check` compiles the
  standard library each time, estimated at one to two minutes on the Mac.

## 8. Security

- **Identities and secrets:** none. The containers get no credentials and no environment from the host; CI's token is
  read-only and not persisted.
- **Exposure:** the tool reads one named file and writes only to stdout and stderr. No network (`--network none`,
  `GOPROXY=off`), no subprocess, no environment reads. The worktree is mounted read-only.
- **Supply chain:** only the standard library; no `require`, no `go.sum`, no download step, no new networked make line.
  The image is the lock digest; the only action is the already-pinned `actions/checkout` commit.
- **Input as an attack surface:** `contracts/sites.yaml` crosses a trust boundary between packages, so the parser
  rejects every YAML feature outside the subset (anchors, aliases, merge keys, tags, flow style, duplicate keys,
  ambiguous scalars), caps the size at 1 MiB, and walks every line of the whole buffer with no line-length limit, so
  no long line can end the parse early (`TestSubsetLongLine`). That stops a document that the checker reads one way
  and Terraform another. V5 probes this.
- **SEC-9 and CON-3:** every homelab range is a required exclusion, checked against every address value, with a
  fixture per range. The lab's overlay gets its own block, never the personal tailnet's range.
- **Public repository:** the contract holds only private ranges and the homelab ranges already published in decision
  0004. `exclusions` must be exactly the registry's eight, so a host, router or tailnet node address can't be added as
  an extra exclusion and pass the gate (`exclusion-extra`). Findings other than `syntax` print paths and CIDRs that
  have passed the subset's character sets; a `syntax` message gives only the line, the column and the kind of
  rejection, never text from the line (`TestSubsetMessages`). So the output is safe for a terminal and a public CI
  log.

## 9. Risks and open questions

- **Google Cloud uses one node subnet for GKE (owner decision 1, decided in 3.7).** Per-zone node subnets stay in
  every node `/16`, as design 3.5 and D2 ask. On Google Cloud, GKE uses only the `cluster.subnet` one, which holds the
  cluster's pod and service ranges; `nodes.z2` and `nodes.z3` hold VMs. This changes neither design 3.5 nor decision
  0004, so there is no decision request; the GCP and Azure engineers confirmed this in round 2. A GKE node pool pinned
  to another node subnet would need its own pod range: a contract and checker change.
- **Later allocations need this package's paths.** Overlay addresses in `cross-site`, a Google Cloud private-services
  range, a pod range for a GKE node pool on another subnet, or an AWS secondary VPC range from a site's reserve each
  change `contracts/sites.yaml` and the registry. The orchestrator gives those packages both paths, never two in
  parallel.
- **EKS pod addressing (owner decision 3, answered by the mesh engineer).** The contract supports both modes the mesh
  increment may pick, and neither needs anything more from this package:
  - Cilium cluster-pool IPAM, with pods in `cluster.pods`, encapsulated inside the VPC (3.7 names Cilium as a reader
    of `cluster.pods`);
  - Cilium ENI mode, or the VPC CNI chained under Cilium (NET-3 allows the VPC CNI only chained [C6]), with pods in the
    zone's `subnets.nodes.<zone>`, picked by subnet ID or tag. ENI mode takes pod addresses from subnets in the
    instance's own AZ and VPC [C3], which the zonal node subnets are.

  Pods in a secondary VPC range would need three zonal pod subnets, which the contract doesn't allocate: that would be
  a later contract and registry change, under the previous item. `eks-service-range` holds in both modes, because
  services stay outside `ranges.nodes`. For the mesh and cluster increments to weigh (the Kubernetes platform
  engineer's note): with cluster-pool overlay on EKS, the managed control plane can't reach pod addresses, so
  admission webhooks and the metrics-server API need host networking, or ENI mode. No contract change follows.
- **The subset constrains editors:** a later edit using anchors or flow style fails the checker by design. The file's
  header says so.
- **AZ constraints change.** EKS's excluded AZ IDs are hard-coded from AWS's documentation [A1]; if AWS changes the
  list, the registry changes with it.
- **Azure's zone mapping is fixed only when the subscription is created.** In East US 2, which now has four zones, the
  lab's logical `"1"`–`"3"` may include the newest physical zone, and that zone's support is still partial: in
  October 2026 one subscription's `Microsoft.Compute` listed `eastus2` zones 1–4 while `Microsoft.Network` accepted
  only 1–3 for public IPs [A3b]. Once the subscription exists, an Azure package reads its `availabilityZoneMappings`
  (`az account list-locations`) and the `eastus2` zone lists of `Microsoft.Network` and `Microsoft.Compute`. If one of
  `"1"`–`"3"` is a zone that a resource type the site uses doesn't support, only `sites.az1.zones` changes (decision
  0009); the checker accepts any distinct digits.
- **Accepted in the design:** a public Wi-Fi network using `10.x` can collide with the Mac's routes (design section 5).
- **Size:** one Go module of roughly 1,100 lines with tests, a contract of about 480 lines and 64 small fixtures. It
  fits one coder in one fresh context.
- **Decision requests:** none.

## Sources

Design sources reused: [S15] AWS VPC blocks and EKS service range, [S16] AKS reserved ranges and service range, [S17]
GKE `/24` per node, [S20] kind and Talos defaults and Tailscale's range, [S52] Google Cloud auto mode, all in the
foundations design.

| Ref | Fact | Source |
|---|---|---|
| A1 | EKS rejects cluster subnets in `use1-az3`, `usw1-az2` and `cac1-az3` (`UnsupportedAvailabilityZoneException`) | https://repost.aws/knowledge-center/eks-cluster-creation-errors, https://docs.aws.amazon.com/eks/latest/userguide/ml-cluster-setup-cli.html |
| A2 | AZ IDs (`use1-az1`–`use1-az6`, `use2-az1`–`use2-az3`) name the same place in every account; form: region prefix, `-az`, number | https://docs.aws.amazon.com/global-infrastructure/latest/regions/aws-availability-zones.html, https://docs.aws.amazon.com/global-infrastructure/latest/regions/az-ids.html |
| A3 | Azure maps physical zones to logical zone numbers per subscription, fixed when the subscription is created; a zone added later keeps its number only in subscriptions that already existed | https://learn.microsoft.com/en-us/azure/reliability/availability-zones-overview |
| A3a | East US 2 lists four zones, Central US three | https://learn.microsoft.com/en-us/azure/reliability/regions-list |
| A3b | In `eastus2`, one subscription's `Microsoft.Compute` listed zones 1–4 while `Microsoft.Network` accepted 1–3 for public IPs (October 2026) | https://github.com/Azure/AKS/issues/6044 |
| A4 | Google Cloud standard zone names are the region plus a letter; standard zones `us-east4-a`–`c`, `us-central1-a`, `b`, `c`, `f` | https://docs.cloud.google.com/compute/docs/regions-zones, https://docs.cloud.google.com/compute/docs/regions-zones/gpu-regions-zones |
| A4a | Google Cloud AI zones (such as `us-central1-ai1a`, Lincoln, Nebraska) share fate with a parent standard zone and need reserved capacity | https://docs.cloud.google.com/compute/docs/regions-zones/ai-zones |
| A5 | AKS node pools can each have their own subnet in the VNet; AKS overlay gives each node a `/24` and defaults pods to `10.244.0.0/16` | https://learn.microsoft.com/en-us/azure/aks/node-pool-unique-subnet, https://learn.microsoft.com/en-us/azure/aks/azure-cni-overlay, https://learn.microsoft.com/en-us/azure/aks/concepts-network-azure-cni-overlay |
| A6 | GKE multi-subnet clusters: up to eight additional subnets for new node pools, GKE 1.30.3-gke.1211000 and later; a node pool on an additional subnet takes its node and pod addresses from that subnet's ranges, which serve one cluster; GKE picks a node pool's subnet by free addresses unless one is named | https://docs.cloud.google.com/kubernetes-engine/docs/how-to/multi-subnet-cluster, https://cloud.google.com/blog/products/networking/multi-subnet-support-for-gke-clusters-increases-scalability |
| A7 | GKE Standard 1.29+ uses `34.118.224.0/20` for Services unless a secondary range is set; default services size `/20` | https://docs.cloud.google.com/kubernetes-engine/docs/concepts/alias-ips, https://docs.cloud.google.com/kubernetes-engine/docs/how-to/alias-ips |
| A8 | eksctl creates `/19` subnets by default; EKS recommends at least `/28` for cluster subnets | https://docs.aws.amazon.com/eks/latest/best-practices/ip-opt.html, https://docs.aws.amazon.com/eks/latest/userguide/network-reqs.html |
| A9 | ALB subnets need at least a `/27` with eight free addresses | https://docs.aws.amazon.com/elasticloadbalancing/latest/application/application-load-balancers.html |
| A10 | AKS API server subnet: at least `/28` | https://learn.microsoft.com/en-us/azure/aks/api-server-vnet-integration, https://learn.microsoft.com/en-us/azure/aks/automatic/quick-automatic-custom-network |
| C1 | Cilium's default IPAM is cluster-pool; `clusterPoolIPv4PodCIDRList` defaults to `10.0.0.0/8` with a `/24` mask; a node network inside the pool loses connectivity to other nodes | https://docs.cilium.io/en/stable/network/concepts/ipam/cluster-pool/, https://docs.cilium.io/en/stable/network/kubernetes/ipam-cluster-pool/ |
| C3 | Cilium ENI IPAM takes pod addresses from ENIs in subnets of the instance's AZ and VPC, optionally filtered by subnet ID or tag | https://docs.cilium.io/en/stable/network/concepts/ipam/eni/ |
| C6 | AWS VPC CNI chaining: the VPC CNI does IPAM, and Cilium adds policy and visibility | https://docs.cilium.io/en/latest/installation/cni-chaining-aws-cni/ |
| C7 | Cilium IPAM modes: in AWS ENI mode the pod CIDRs are managed externally, by AWS | https://docs.cilium.io/en/stable/network/concepts/ipam/ |
| C8 | Cilium's default configuration on EKS uses AWS ENI IPAM | https://docs.cilium.io/en/stable/installation/k8s-install-helm/, https://docs.cilium.io/en/stable/installation/requirements-eks/ |
| C9 | Cilium LB IPAM assigns LoadBalancer addresses from `CiliumLoadBalancerIPPool` blocks and, by default since 1.16, uses every address of a CIDR block, first and last included (`allowFirstLastIPs`); L2 announcements answer ARP for those addresses on the local network | https://docs.cilium.io/en/stable/network/lb-ipam/, https://docs.cilium.io/en/stable/network/l2-announcements/ |
| K1 | Cloud Provider KIND gives each LoadBalancer Service the Docker-assigned address of its own container on the kind network, unless the Service sets a static IP, and runs on the host or with access to the container runtime | https://kind.sigs.k8s.io/docs/user/loadbalancer, https://github.com/kubernetes-sigs/cloud-provider-kind |
| T1 | With piped input, `terraform console` prints only the final command's result unless an error occurs earlier | https://developer.hashicorp.com/terraform/cli/commands/console |
| T2 | `type` is available only in `terraform console` and isn't meant for use inside more complex expressions | https://developer.hashicorp.com/terraform/language/functions/type |
| G1 | `netip.ParsePrefix` keeps host bits (use `Masked`); `Addr.Is4` is false for IPv4-mapped IPv6; `Prefix.Overlaps`, `Prefix.Contains` | https://pkg.go.dev/net/netip |
| Y1 | YAML 1.1 types: booleans (`y`, `yes`, `on`, …), null (`~`, `null`), int (leading `0` is octal), float | https://yaml.org/type/bool.html, https://yaml.org/type/null.html, https://yaml.org/type/int.html, https://yaml.org/type/float.html |
| Y2 | YAML 1.2 core schema tag resolution | https://yaml.org/spec/1.2.2/#1032-tag-resolution |
