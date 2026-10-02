# Installing Stratum

This is the install and first-run guide for the Stratum supervisor. It is
written to be handed to a tester along with the release zip.

---

## What you are installing

A single Windows service that polls BACnet/IP devices, stores point values and
history, and serves a web dashboard on the machine it runs on. There is no
separate web server, database server, or runtime to install — one `.exe`.

It talks to the Stratum cloud for two things: activating this instance once,
and reporting status afterwards. Neither is required for the station to keep
running. If the internet goes down the supervisor keeps polling, keeps logging,
and keeps serving its dashboard.

---

## Before you start

| | |
|---|---|
| OS | Windows 10 / Server 2016 or later, 64-bit |
| Rights | Local administrator (to install a service) |
| Ports | TCP 8080 inbound on the LAN; UDP 47808 for BACnet/IP |
| Outbound | HTTPS (443) to the Stratum cloud, for activation and status |
| Network | The machine must be on a subnet that can reach the BACnet devices |

You also need a **provisioning code** from your Stratum console
(Provisioning → Generate activation code). Codes are single-use and expire
after 15 minutes, so generate it when you are ready to install, not before.

If the machine has no internet access at all, stop here — activation currently
requires the cloud exactly once. Tell us; offline licensing is on the roadmap
and we want to know if you need it.

---

## Install

1. Extract the release zip somewhere local (not a network share).
2. Open PowerShell **as Administrator** in that folder.
3. Run:

```powershell
.\install.ps1
```

To use a different port:

```powershell
.\install.ps1 -Addr ":9000"
```

The script copies the binary, registers the `BASSupervisor` service, starts it,
and confirms it is answering. It prints the URL to open.

Re-running `install.ps1` from a newer zip is how you upgrade. It stops the
service, replaces the binary, re-registers, and restarts. Your license,
project, accounts and history are untouched.

---

## First run — activation

Open `https://localhost:8080/` on the machine, or `https://<its-lan-ip>:8080/`
from another machine on the same network.

### The certificate warning

Your browser will warn that the connection is not private. **This is expected.**
The supervisor generates its own certificate on first boot, because no public
certificate authority will issue one for a bare LAN address. The traffic is
encrypted; what the browser cannot do is vouch for who is on the other end.

Click through it (Advanced → Continue). If you want to verify you are talking
to the right machine, the certificate fingerprint is printed in the service log
on first boot.

### The wizard

Three steps, in this order:

1. **Sign in with your Stratum account.** This proves you are entitled to
   activate an instance. It is your cloud account, the same one you use for the
   console.

2. **Create the on-site account.** An email and password stored on this
   supervisor, not in the cloud.

   This is the **break-glass account**, and it is the reason anyone can get into
   this machine when the internet is down. It is always an owner, it cannot be
   deleted or disabled, and every time it is used the sign-in is logged and
   reported to your console.

   Store the password somewhere you can reach **without this building's
   network**. A password manager on your phone, not a note on the supervisor's
   desktop. If you lose it and cloud access is unavailable at the same time,
   there is currently no way back in.

   The email does not have to be a real mailbox — nothing is ever sent to it.
   It is just the sign-in name.

3. **Enter your provisioning code.** The instance registers with the cloud,
   receives its permanent license, writes the on-site account, and switches into
   licensed mode. You are signed in automatically.

---

## Signing in afterwards

One login form, two kinds of account:

- **Stratum accounts** — anyone you have granted access to this instance in the
  cloud console. Requires the supervisor to reach the internet.
- **Local accounts** — held on this supervisor. Work regardless.

Type the email; the supervisor works out which is which. If it cannot reach the
cloud it says so on the login page and tells you to use a local account.

An owner can add more local accounts from **Local Accounts** in the sidebar —
building operators, night shift, contractors — with viewer, technician, or owner
roles. Every local account and every local sign-in shows up in your cloud
console, so you can see across all your sites what exists and who used it.

---

## Where things live

| Path | Contents |
|---|---|
| `C:\Program Files\ecoLogik\Stratum\` | `supervisor.exe` |
| `C:\ProgramData\ecoLogik\Stratum\config\` | `license.jwt`, `instance.json`, TLS certificate, session signing key |
| `C:\ProgramData\ecoLogik\Stratum\data\` | `config.db` (project, accounts), `history.db` (trends) |

**Note:** the installer passes these data and config paths explicitly. Left to
its own defaults the runtime would put its databases under `%APPDATA%`, which
for a service running as LocalSystem lands inside
`C:\Windows\System32\config\systemprofile` — somewhere nobody thinks to look and
nobody thinks to back up. If you install by hand rather than with
`install.ps1`, pass `-data` and `-config` yourself.

---

## Backing up

Everything is plain SQLite files, so a backup is a file copy. There is no
built-in backup yet — this is manual.

```powershell
Stop-Service BASSupervisor
Copy-Item -Recurse "C:\ProgramData\ecoLogik\Stratum" "D:\backup\stratum-$(Get-Date -Format yyyyMMdd)"
Start-Service BASSupervisor
```

Stop the service first — copying a database that is being written to gives you
a file that may not open.

**Take one before every upgrade.** Upgrades migrate the database schema
forward, and there is no automatic downgrade: if you install an older build
over a newer database it will refuse to start rather than risk corrupting it,
and a backup is how you get back.

---

## Uninstalling

```powershell
.\uninstall.ps1            # remove the service and program files, keep your data
.\uninstall.ps1 -Purge     # also delete license, databases and accounts
```

Data is kept by default. `license.jwt` is tied to this instance and is not
re-issued on demand, so purging means re-provisioning with a fresh code.

---

## Troubleshooting

**The service will not start.**
Check the Windows Event Log (Application). The most common causes are port 8080
already in use, and a database written by a newer version of Stratum than the
binary you just installed — the latter says so explicitly and is fixed by
reinstalling the newer build or restoring a backup.

**The page will not load.**
Confirm the service is running (`Get-Service BASSupervisor`). Confirm you are
using `https://`, not `http://`. From another machine, confirm the firewall
allows inbound 8080.

**"The Stratum cloud is unreachable."**
Cloud sign-in is unavailable; use a local account. The station itself is
unaffected — polling, wire sheets, and history keep running. Check outbound
HTTPS from the machine.

**Nobody can sign in.**
If the cloud is down and you have lost the break-glass password, the supervisor
cannot currently be recovered without deleting the local accounts. Contact us
before doing anything destructive.

**Devices are not being discovered.**
BACnet/IP discovery is a broadcast; it does not cross subnets. If the devices
are on another subnet you need the BBMD address configured on the network. Check
the machine is not on a "Public" network profile, which blocks inbound UDP.

---

## Reporting a problem

Please include:

1. **The version.** Bottom of the sidebar, or Settings → it is also in
   `version.json` in the release zip.
2. **What you did, what happened, what you expected.**
3. **Diagnostics.** Admin → Diagnostics shows the recent log and system status.
   Copy it out.

Diagnostics are held in memory and are **lost when the service restarts**, so
grab them before restarting anything. (A persistent log file is coming.)
