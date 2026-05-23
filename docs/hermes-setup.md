# Hermes macOS host setup

Hermes is the macOS host bridge between Messages.app/iMessage and the BIMP backend. Run it on a dedicated Mac user session with a dedicated iCloud account. Do not run Hermes inside k3s: it depends on macOS Messages.app, user-scoped TCC permissions, and launchd, and it should not inherit cluster service account privileges.

## Prerequisites

- A Mac that stays signed in and awake enough for Messages.app automation.
- A dedicated iCloud account used only by the system Messages.app identity. Do not reuse a personal iCloud account.
- Messages.app signed into the dedicated account and able to send/receive iMessages manually before enabling Hermes.
- Full Disk Access granted to the Hermes executable or wrapper script in **System Settings → Privacy & Security → Full Disk Access**.
- Automation permission granted when macOS prompts Hermes to control Messages.app. Confirm under **System Settings → Privacy & Security → Automation** that Hermes is allowed to control Messages.
- Network reachability from the Mac host to the backend internal URL over the approved private network.

Hermes needs only the backend HTTPS endpoint, the shared secret, and the allowed iMessage handles. Do not grant Hermes DB, MinIO, filesystem media-store, camera, kubectl, kubeconfig, or cluster-admin access.

## Environment

Use placeholder values and replace them on the host only:

```sh
BIMP_INTERNAL_BASE_URL="https://REPLACE_WITH_INTERNAL_BIMP_HOST"
BIMP_HERMES_SHARED_SECRET="REPLACE_WITH_RANDOM_SHARED_SECRET"
BIMP_ALLOWED_IMESSAGE_HANDLES="REPLACE_WITH_ALLOWED_HANDLE_1,REPLACE_WITH_ALLOWED_HANDLE_2"
BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER="REPLACE_WITH_SYSTEM_ICLOUD_ID"
```

`BIMP_HERMES_SHARED_SECRET` is sent as `X-Hermes-Secret`. Incoming iMessage senders are forwarded as `X-IMessage-Sender` and must match `BIMP_ALLOWED_IMESSAGE_HANDLES` after trimming whitespace and lowercasing.

## launchd service

Install the Hermes binary and an environment file under a dedicated service directory, then load a user LaunchAgent. Example plist:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.example.bimp.hermes</string>

  <key>ProgramArguments</key>
  <array>
    <string>/usr/local/bin/hermes</string>
    <string>serve</string>
  </array>

  <key>EnvironmentVariables</key>
  <dict>
    <key>BIMP_INTERNAL_BASE_URL</key>
    <string>https://REPLACE_WITH_INTERNAL_BIMP_HOST</string>
    <key>BIMP_HERMES_SHARED_SECRET</key>
    <string>REPLACE_WITH_RANDOM_SHARED_SECRET</string>
    <key>BIMP_ALLOWED_IMESSAGE_HANDLES</key>
    <string>REPLACE_WITH_ALLOWED_HANDLE_1,REPLACE_WITH_ALLOWED_HANDLE_2</string>
    <key>BIMP_SYSTEM_ICLOUD_ID_PLACEHOLDER</key>
    <string>REPLACE_WITH_SYSTEM_ICLOUD_ID</string>
  </dict>

  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
  <key>ThrottleInterval</key>
  <integer>30</integer>

  <key>StandardOutPath</key>
  <string>/usr/local/var/log/hermes/stdout.log</string>
  <key>StandardErrorPath</key>
  <string>/usr/local/var/log/hermes/stderr.log</string>
</dict>
</plist>
```

Load it as the logged-in macOS user that owns the Messages.app session:

```sh
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.example.bimp.hermes.plist
launchctl kickstart -k gui/$(id -u)/com.example.bimp.hermes
```

## Restart and backoff

`KeepAlive` restarts Hermes after crashes or non-zero exits. `ThrottleInterval` limits restart loops; start at 30 seconds and increase if Messages.app or AppleScript automation needs more recovery time. Hermes should implement its own request retry policy with bounded exponential backoff for transient backend failures, but launchd remains responsible for process supervision.

For maintenance:

```sh
launchctl bootout gui/$(id -u)/com.example.bimp.hermes
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.example.bimp.hermes.plist
```

## Backend surface

The backend only exposes Hermes operations for:

- `SendMessage`
- `CreateUploadLink`
- `SubmitCommand`
- `GetHelp`

Every call must include `X-Hermes-Secret`, and every iMessage-originated call must include `X-IMessage-Sender`. Keep Hermes as a host-level bridge with no direct database, object storage, local media filesystem, camera, or Kubernetes access.
