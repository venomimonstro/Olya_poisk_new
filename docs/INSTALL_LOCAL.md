# Local VPS installation (no signing required)

The root operator builds a release from the reviewed GitHub checkout on the VPS.
The normal local workflow requires no PC, signing seed, signature file or public key.
Use a pinned SHA-256 of the locally generated ZIP, the manifest and locally built
olyctl. This is a trust decision about the GitHub checkout/build host; SHA-256
detects byte changes but does not authenticate an untrusted source.

Run package_release.py with a clean committed checkout, then build olyctl and
run install_server.py with --sha256 <ZIP SHA-256>, --manifest, --artifact,
--ctl, --minimum-version, --postgres-version, --dns-resolver, explicit
--blocked-prefix values and --confirm-fresh-private-host. Use root-owned
canonical files/directories. Do not fetch an arbitrary ZIP and trust a digest
provided by the same unknown source. Local mode uses the existing bounded
archive extraction, complete asset validation, stopped-service checks,
version floor and atomic activation. The receipt explicitly records
signed:false; no synthetic signature is generated. The legacy signed mode
remains optional for existing deployments.

Fresh installation only: existing installations must not rerun this script.
The lower-level olyctl install --sha256 supports a new version while services
are stopped; it does not migrate or restart existing installations.
An automated safe GitHub update/backup/migration workflow, local-mode rollback
and admin ZIP upload still require implementation and tests. Public access
is not automatically enabled. No live installation acceptance yet.

## Resume the initial index setup after a pre-data failure

If the first setup stopped after creating the dedicated index configuration,
systemd unit and credentials, but before creating any data/log/runtime
directories, run the corrected trusted checkout script (not the older
installed payload copy):

```sh
AIONET_PROVISION=REVIEWED_EMPTY_LOCAL_AUTHENTICATED_INDEX python3 -I scripts/manticore_setup.py resume
AIONET_TLS=REVIEWED_LOOPBACK_PRIVATE_TLS python3 -I /opt/oly/scripts/private_tls.py setup
AIONET_CORE_START=REVIEWED_PRIVATE_DB_INDEX_FIREWALL_AND_CONFIG python3 -I /opt/oly/scripts/core_start.py start
```

Run sequentially only after each preceding command succeeds. Resume validates
prepared configuration and credentials against the expected first-install
state; refuses an existing data, log or runtime directory, or active engine.
It does not delete data, reset users or print secrets. The HTTP module alias
fix removes the previous name shadowing exception. Initialization logs a fixed
phase label on failure. The resume path has not yet been accepted on a live VPS.
