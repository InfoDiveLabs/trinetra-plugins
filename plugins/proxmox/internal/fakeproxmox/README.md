# fakeproxmox

A fake Proxmox VE and Proxmox Backup Server API for testing the `proxmox` plugin. Requests and responses are validated against the official API schemas in `testdata/schema.json` (see `testdata/README.md`): unknown or mistyped query parameters get 400, wrong auth headers get 401, and the test suite checks every generated response against the schema `returns`.

Auth (exact formats from the Proxmox docs):

- PVE: `Authorization: PVEAPIToken=monitor@pve!trinetra=<secret-uuid>`
- PBS: `Authorization: PBSAPIToken=monitor@pbs!trinetra:<secret-uuid>`

In Go tests: `fakeproxmox.NewPVE(fakeproxmox.DefaultData(now), fakeproxmox.Options{}).StartTLS()` (same for `NewPBS`); `Update` mutates data, `Requests` lists the URIs seen.

Standalone (for Docker live checks):

    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o fakeproxmox ./plugins/proxmox/internal/fakeproxmox/cmd/fakeproxmox
    ./fakeproxmox -pve :8006 -pbs :8007 -ca-out /tmp/fakeproxmox-ca.pem

It serves HTTPS with a generated self-signed certificate (`-tls=false` for plain HTTP). The secrets are `PVESecret` and `PBSSecret` in `data.go`. Plugin settings: `url=https://<host>:8006`, `token_id=monitor@pve!trinetra`, `token_secret=<secret-uuid>`, `pbs_url=https://<host>:8007`, `pbs_token_id=monitor@pbs!trinetra`, `pbs_token_secret=<secret-uuid>`, and either `verify_tls=false` or `ca_pem` set to the `-ca-out` file. `-pbs-no-system-audit` makes the PBS token see only its own tasks, like a token without Sys.Audit on `/system/tasks`.

Default data: nodes pve1, pve2 online and pve3 offline; qemu 100, 101, 102 (stopped), 900 (template), 300 (on the offline node); lxc 200, 201, 202 (stopped); storages `local`, `local-lvm` and shared `nfs-shared` per node; PBS datastores `main` and `offsite` (95% full) with verified, verify-failed and unverified snapshots; backup tasks that are ok, WARNINGS, failed (`main:vm/101`, `offsite:ct/200`) and one running. Times are relative to server start.
