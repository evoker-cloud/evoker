# ARTEX hosted port

This directory contains source patches and overlays for the revision pinned in
`source.json`. It is part of Evoker's Security Testing implementation. The
customer feature remains disabled until the release gates in
`docs/security-testing-implementation.md` pass.

## Build

From the Evoker repository root, run:

```sh
node integrations/artex/prepare.mjs /tmp/evoker-artex-build
```

The destination must not exist. The script verifies the local artifact hashes,
checks out the exact upstream revision, copies Norma into a private directory,
applies both patches, and builds `cmd/evoker`. It does not execute the harness.
The build checks the complete Norma compaction file against pinned digests
before and after patching. A skipped patch fails the build even if the patch
command exits successfully. The module cache stays read-only.
Do not use the original `cmd/artex` application for hosted assessments.

`cmd/evoker` accepts a plan JSON path and private data directory. It initializes
the per-run database and emits `ready`. The trusted runtime sends `activate` on
standard input only after Evoker commits run activation. Termination signals
and the plan deadline stop the harness. Standard output contains normalized
events; raw agent traces remain outside the customer event stream.

The trusted provisioner must supply an isolated database, an unprivileged OS
sandbox, resource limits, an independent deadline watchdog, and network rules
that permit only the assessment broker and its database. Environment variables
are `EVOKER_HOSTED=true`, `EVOKER_MODEL_BASE_URL`, `EVOKER_RUN_CREDENTIAL`, and
`ARTEX_PG_DSN`. Never supply a customer API key, Modal credentials, Cloudflare
credentials, or access to Evoker's application database.

The first profile retains ARTEX's goal, planner, worker, graph and reporter
logic, but exposes only graph operations and fixed read-only inspection tools.
Shell commands, filesystem tools, arbitrary HTTP, MCP discovery, automatic
network enrichment, the original web frontend, and admin endpoints are not
available through this entrypoint. Application tool filtering does not replace
OS and network isolation.

## Mailbox compatibility and regression checks

The controller requires mailbox version 2 before activation. The supervisor
accepts one outstanding request and returns HTTP 429 immediately to concurrent
callers. It drops a disconnected caller before dispatch. If the caller leaves
after dispatch, the next poll reports abandonment so the controller can stop
the run and cancel pending charges. This does not reverse settled usage.

A controller release does not replace the sandbox image. Keep admissions closed
until the corresponding image, source offer and qualification have been verified.
Earlier image receipts describe the earlier build and must stay intact.

Run the following checks from the repository root with Node, Git, Go and Python.
They use a private copy of the pinned module and a loopback HTTP server.

```sh
node --test integrations/artex/norma-copy.test.mjs
python3 -B -m unittest discover -s integrations/artex/runtime -v
```

## Updates

1. Review the candidate upstream revision and its provenance.
2. Rebase the patches in a disposable source checkout; preserve the upstream
   agent orchestration rather than creating a second implementation.
3. Review changed tool registrations, model transports, database migrations,
   startup hooks and dependencies.
4. Regenerate `patches/hosted.patch` from the pinned revision, copy reviewed
   overlay changes, and update SHA-256 values in `source.json`.
5. Build from a new directory and run the hosted boundary checks in an OS
   sandbox. Recheck dependency advisories against the resolved module graph
   and actual compiler version.
6. Run scope, cancellation, lease, billing and controlled real-model tests.
   A source, model, provider, price or runtime-image change requires renewed
   qualification before admission.

The upstream repository is a reviewed source candidate; the original repository
was unavailable during research. Provenance remains a release gate. ARTEX is
AGPL-3.0-only; Norma is Apache-2.0. Retain the included license notices and offer
the complete corresponding source of the modified running ARTEX version to
network users before enabling customer access. A patch directory alone is not
the complete source offer.

## Current isolated runtime

ARTEX CPU execution uses Appset's existing gVisor runtime. Modal supplies GPU
inference only. Each assessment gets a separate Kubernetes Job in
`evoker-security`: one CPU, 2 GiB RAM, no network, no credentials, no retries,
and at most 15 minutes. Admission policies enforce the pinned private image,
read-only root, non-root identity, capability restrictions and scratch volume.
The supervisor starts a private PostgreSQL Unix socket and relays fixed
model/inspection operations through a loopback mailbox. The trusted controller
uses a short-lived Kubernetes service-account token for the exec channel;
workers never receive it. The earlier Modal CPU adapter is retained solely for
explicit rollback and historical qualification, never automatic fallback.

`appset-image.json` records the exact image and source inputs; the private image
is preloaded on Appset, not pushed to a public registry. Build its layer with:

```sh
python3 integrations/artex/package-appset.py /path/to/linux-binary /path/to/python-install /tmp/artex-layer.tgz
```

Append this layer to the pinned PostgreSQL base with `crane mutate --output`,
using `/usr/local/bin/python3 -I /opt/evoker/supervisor.py` as entrypoint, user
`1000:1000` and working directory `/work`. Verify the archive checksum and the
imported config/layer digests. K3s converts archive manifest media types on
import, so pin the verified imported manifest digest. Never trust a mutable tag.
See `docs/artex-appset-migration-2026-11-10.md` for qualification and rollback.

Build the corresponding-source archive with:

```sh
python3 integrations/artex/package-source.py /tmp/evoker-artex-build /tmp/evoker-artex-runtime-image.json /tmp/evoker-artex-source.tar.gz
```

Use the source directory and image manifest from the exact reviewed build.
The packager rejects changed revisions, patches, overlays and artifact hashes.
Publish the resulting archive and a visible source link before customer access;
generating an archive locally does not fulfill that publication requirement.

## Worker and mailbox release checks

The hosted worker uses existing verified assets. The entrypoint registers their
service IDs before the first model call. The registry rejects missing or unknown
IDs at the write boundary, and export fails if a stored finding cannot be
associated with an approved resource. The hosted worker has no asset insertion
or trace search tools. Model and inspection requests share a cancellation-aware
permit held until the response is consumed or closed.

Before rollout run `node scripts/check-engine-release.mjs` in the Cloud checkout.
It compares the verified image receipt with the source files and deployment pins.
Keep qualification evidence tied to the exact runtime. Verify a real worker can
return a version 2 ready response before activating it.
