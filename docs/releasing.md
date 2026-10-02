# Releasing

How a supervisor build gets from this repo onto a tester's machine.

Everything runs from a developer machine. There is no CI yet — see the end of
this document for what would change if that becomes worth having.

---

## The three steps

```powershell
.\build.ps1 -Release                              # build, embed the dashboard
.\build.ps1 -Release -Package                     # ...and zip it with the installer
.\build.ps1 -Release -Publish -Version 0.2.0      # ...and upload it to S3
```

`-Publish` implies `-Package` and requires `-Release` — there is no point
publishing a binary with no dashboard in it, so the script refuses.

---

## What gets published

Builds go to a **private** S3 bucket created by the `StratumReleases` CDK stack.
Deploy it once before the first publish:

```powershell
cd cloud/backend
cdk deploy StratumReleases --profile ecologik
```

`build.ps1` resolves the bucket name from that stack's `ReleasesBucketName`
output, so nothing hardcodes it. Pass `-Bucket <name>` to override.

A publish writes four objects:

```
releases/0.2.0/stratum-0.2.0.zip           the package
releases/0.2.0/stratum-0.2.0.zip.sha256    checksum
releases/0.2.0/manifest.json               what this version is
manifests/beta.json                        pointer: which version this channel serves
```

The manifest:

```json
{
  "channel": "beta",
  "version": "0.2.0",
  "key": "releases/0.2.0/stratum-0.2.0.zip",
  "filename": "stratum-0.2.0.zip",
  "sha256": "…",
  "size_bytes": 20504576,
  "schema_version": 1,
  "cloud_url": "https://…",
  "platform": "windows/amd64",
  "released_at": "2026-09-03T15:03:08Z"
}
```

Every field comes from asking the binary itself (`supervisor.exe -version`),
not from restating the build parameters. The published metadata and the shipped
exe therefore cannot drift apart — and if the ldflags silently fail to apply,
the packaging step catches the mismatch and stops.

---

## Two rules the script enforces

**Published versions are immutable.** Publishing over a version that already
exists is refused. Once a tester has downloaded `0.2.0`, changing what `0.2.0`
means turns every bug report about it into guesswork — you no longer know what
bytes they are running. Bump the version instead. `-Force` exists only for the
case where you published something nobody has fetched and want the version
string back; the bucket keeps object versions for 90 days so a forced overwrite
is still recoverable.

**The channel manifest is a pointer, not a copy.** Promoting a build is a small
JSON write; rolling a channel back is writing the previous version into it. No
re-upload, and the build you rolled away from is still exactly where it was.
`manifests/<channel>.json` is uploaded with `Cache-Control: no-cache` because a
stale pointer means someone downloads a build you have already replaced.

Channels are just names — `-Channel beta` (default), `-Channel stable`, or
whatever a staged rollout needs later.

---

## Getting a build to a tester today

The bucket is private and there is no download endpoint yet, so hand out a
presigned URL. `build.ps1` prints the exact command after publishing:

```powershell
aws s3 presign s3://<bucket>/releases/0.2.0/stratum-0.2.0.zip --expires-in 604800 --profile ecologik
```

Seven days is the maximum for a SigV4 presigned URL.

Tell them to check the download before installing:

```powershell
Get-FileHash .\stratum-0.2.0.zip -Algorithm SHA256
```

and compare against the `sha256` in the manifest, or against the `.sha256`
object beside the zip.

---

## What this is groundwork for

Two things in the backlog read from exactly this layout, which is why it exists
in this shape rather than as a flat pile of zips:

- **`GET /downloads/installer/latest`** (see `docs/specs/bas-licensing-spec.md`)
  — the API Lambda already has read access to the bucket and its name in
  `RELEASES_BUCKET`, so the endpoint is a handler change with no infrastructure
  behind it. It reads `manifests/<channel>.json` and returns a presigned URL,
  gated on an active subscription.
- **Auto-update** (see "Versioning & Auto-Update" in `docs/backlog.md`) — the
  manifest is the version manifest that design calls for: current version,
  download location, and a checksum to verify before swapping a binary.
  `schema_version` is in there deliberately, so an updater can tell that moving
  from one build to another crosses a schema change and take a backup first.

---

## If this moves to CI

Nothing here assumes a developer machine except the AWS credentials. A GitHub
Actions workflow would need:

- an OIDC role in the AWS account with write access to the releases bucket and
  nothing else (never long-lived keys in repo secrets)
- Node and Go toolchains, then the same `build.ps1 -Release -Publish`
- the version from a git tag rather than a `-Version` argument

That is worth doing once releases are frequent enough that building on a laptop
is the bottleneck. Until then it is a second thing to keep working, and the
immutability guard matters far more than the automation does.
