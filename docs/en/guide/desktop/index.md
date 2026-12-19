# CCX Desktop

CCX Desktop is a local management client for end users. You can complete installation, key setup, service management, channel setup, and client integration from the desktop app.

Recommended user path:

**Install → Configure key → Start service → Agent configuration → Add channels → Verify requests**

## Install

### System requirements

| Platform | Requirement                                                                                                                                                                       |
| -------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| macOS    | macOS 13 Ventura or later, Apple Silicon or Intel                                                                                                                                 |
| Windows  | Windows 10 1809 or later, x64 or ARM64; requires the Microsoft Edge WebView2 Runtime (the GitHub installer installs it when missing)                                              |
| Linux    | x86_64 or ARM64 with glibc 2.39 or later (for example Ubuntu 24.04, Debian 13, or newer); if startup reports missing WebKitGTK, install your distribution's WebKitGTK 6.0 package |

### Download

Windows users are recommended to search for **CCX Desktop** in the Microsoft Store to install. The Store handles signing and auto updates.

macOS users can also install via Homebrew:

```bash
brew tap BenedictKing/ccx
brew install --cask ccx-desktop
```

If you are a developer or cannot use the Store / Homebrew, download the platform package from [GitHub Releases](https://github.com/BenedictKing/ccx/releases):

| Platform              | File name pattern                                 |
| --------------------- | ------------------------------------------------- |
| macOS (Apple Silicon) | `CCX-Desktop-{version}-darwin-arm64.dmg`          |
| macOS (Intel)         | `CCX-Desktop-{version}-darwin-amd64.dmg`          |
| Windows (GitHub)      | `CCX-Desktop-{version}-windows-{arch}-setup.exe`  |
| Windows (Store/MSIX)  | `CCX-Desktop-{version}-windows-{arch}-store.msix` |
| Linux                 | `CCX-Desktop-{version}-linux-{arch}.AppImage`     |

`{arch}` is `amd64` (x86_64) or `arm64`. The `*-store.msix` package is mainly for Microsoft Store submission and verification. Public installs should prefer the Store. Direct sideloading of `.msix` may still require a trusted signing environment.

You can verify downloads with the platform checksum manifest from the same release. Run this in your download folder:

```bash
# macOS
shasum -a 256 --ignore-missing -c checksums-macos.txt

# Linux
sha256sum --ignore-missing -c checksums-linux.txt
```

On Windows, run `Get-FileHash .\CCX-Desktop-*-setup.exe` in PowerShell and compare the result with the value in the matching `.sha256` file. To verify the manifest signature itself, see [Release artifact verification](../verification).

### Installation steps

#### macOS

1. Open the `.dmg` file.
2. Drag `CCX Desktop` into `Applications`.
3. Open `CCX Desktop` from `Applications`. The macOS build is signed with Apple Developer ID and notarized, so it should launch directly under normal conditions.

#### Windows

1. Search for **CCX Desktop** in the Microsoft Store to install. Signing and updates are handled by the Store.
2. If you use the GitHub installer, run the `-setup.exe` file and follow the setup wizard.
3. If SmartScreen appears, choose **More info → Run anyway**.

#### Linux

```bash
chmod +x CCX-Desktop-*.AppImage
./CCX-Desktop-*.AppImage
```

The AppImage does not install updates in the app. When a new version is available, the sidebar shows an update notice; click it to open the release page, then download the new AppImage for your architecture and replace the old file.

## Configure key

When you open CCX Desktop, the first-run wizard generates and writes `PROXY_ACCESS_KEY`.

![CCX Desktop first-run wizard](/images/desktop/setup-wizard.png)

### What `PROXY_ACCESS_KEY` is used for

- It is the proxy key clients use to access CCX.
- CCX Desktop writes it into client configuration when you apply agent settings.
- If you configure a client manually, set the client API key to the same `PROXY_ACCESS_KEY`.

### Key types to understand

| Key                | Purpose                                          |
| ------------------ | ------------------------------------------------ |
| `PROXY_ACCESS_KEY` | Client proxy key for accessing CCX               |
| `ADMIN_ACCESS_KEY` | Admin key used by the web UI and admin endpoints |
| Upstream API key   | Provider key configured only inside CCX channels |

You can copy the current `PROXY_ACCESS_KEY` from the tray menu or **Gateway Monitor**, then paste it into the client configuration or shell environment.

## Start service

Open **Gateway Monitor** and click **Start service**.

![Gateway Monitor](/images/desktop/gateway-monitor.png)

If CCX Desktop reports that the binary is missing, build the backend first:

```bash
cd backend-go && make build
```

After startup, check:

- The status indicator is green.
- The gateway port and uptime are visible.
- **Log Viewer** shows no obvious errors.

Gateway Monitor also supports:

- Stop / restart service.
- Live log output.
- Copying the web UI address.

## Agent configuration

Open **Agent Config** to apply local CCX configuration to supported agent tools:

![Agent Config](/images/desktop/agent-config.png)

- **Claude Code**
- **Codex**
- **OpenCode**

Using CCX as the provider is recommended because requests go through the local gateway and can use channel scheduling and failover.

CCX Desktop typically writes:

- The CCX address the client should use.
- The proxy key (`PROXY_ACCESS_KEY`).
- Related model or provider settings.

After applying configuration, restart the matching client so the new settings take effect.

For protocol and Base URL details by client, see:

- [Connect Claude Code to CCX](/en/guide/clients/claude-code)
- [Connect Codex CLI / Codex App to CCX](/en/guide/clients/codex)
- [Connect OpenCode to CCX](/en/guide/clients/opencode)

## Add channels

Open **Channel Center** and add at least one working channel for the target endpoint:

![Channel Center](/images/desktop/channel-center.png)

- Messages channel: for Claude Code
- Responses channel: for Codex CLI / Codex App
- Chat channel: for OpenCode

You can start from preset templates and then fill in:

- Upstream API key
- Base URL
- Model name or model mapping
- Compatibility options

::: tip
The upstream API key is configured only in the channel. The client API key should be set to CCX `PROXY_ACCESS_KEY`.
:::

After adding a channel, confirm that it is healthy in the web UI or logs.

## Verify requests

After completing installation, key setup, service startup, agent configuration, and channel setup, verify the end-to-end path.

### Verify with a client

1. Start CCX Desktop and confirm the service is running.
2. Restart the client (Claude Code / Codex / OpenCode).
3. Send a test prompt such as `hello`.
4. Confirm the request appears in the CCX Desktop **Log Viewer** or web UI.

### Verify from the command line

You can first check the models endpoint:

```bash
curl http://localhost:3688/v1/models \
  -H "Authorization: Bearer your-ccx-proxy-key"
```

Then confirm the request path expected by each client:

- Claude Code requests should target `/v1/messages`
- Codex requests should target `/v1/responses`
- OpenCode requests should target `/v1/chat/completions`

## Environment configuration

Open **Environment Params** to edit the `.env` file. Common settings:

![Environment Params](/images/desktop/env-params.png)

When installed as CCX Desktop, `.env` is stored in the CCX Desktop data directory, not in the source-tree `backend-go/.env`. You can find and open that directory from **Data dir** in **Gateway Monitor**. To enable local HTTPS for Claude Desktop, see [Environment - Local HTTPS](../environment#local-https) and use expanded absolute paths for `TLS_CERT_FILE` / `TLS_KEY_FILE`.

| Variable           | Default | Description                                                                      |
| ------------------ | ------- | -------------------------------------------------------------------------------- |
| `PORT`             | 3688    | Gateway port                                                                     |
| `BIND_HOST`        | unset   | Bind host; unset listens on all interfaces, `127.0.0.1` allows local-only access |
| `PROXY_ACCESS_KEY` | -       | Client proxy key for accessing CCX                                               |
| `ADMIN_ACCESS_KEY` | -       | Admin key                                                                        |
| `LOG_LEVEL`        | info    | Log level                                                                        |

After changing `.env`, restart the service to apply changes.

## Web UI and system tray

### Web UI

You can open the embedded web UI from **Gateway Monitor** to manage channels, inspect logs, and verify service status.

### System tray

After the window is closed, CCX Desktop minimizes to the system tray.

![CCX Desktop sidebar and daemon panel](/images/desktop/sidebar.png)

Common tray actions:

- View service status, port, and PID
- Start / stop / restart service
- Open web UI
- Copy web UI address and `PROXY_ACCESS_KEY`
- Launch-at-login toggle
- Update entry: macOS GitHub / Homebrew builds show **Check for updates…**; other distributions show where updates come from

## Auto update

CCX Desktop checks GitHub for stable releases about 8 seconds after launch and then every 4 hours. Results are cached for 4 hours. Only stable releases are offered, never prereleases (`v2.11.0-rc2` is offered `v2.11.0`).

When a new version is available, the bottom of the sidebar shows an update notice. Without a notice, **click the version number** to check again; a result from the last 4 hours is reused.

| Distribution                      | How it updates                                                                                                   |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| macOS (GitHub / Homebrew install) | Click the sidebar notice or **Check for updates…** in the tray; the app downloads, verifies SHA256, and installs |
| Windows (GitHub installer)        | Click the notice to open the release page, then download and run the new `-setup.exe`                            |
| Linux (AppImage)                  | Click the notice to open the release page, then download the new AppImage and replace the old file               |
| Microsoft Store                   | The Store updates the app; the sidebar shows no GitHub notice and the tray shows that the Store handles updates  |

Homebrew users can also run `brew upgrade --cask ccx-desktop`.

## First-run checklist

Your desktop setup is ready when all of these are true:

- [ ] `PROXY_ACCESS_KEY` has been generated and copied
- [ ] The gateway is running and the **Gateway Monitor** status looks healthy
- [ ] At least one target channel has been added and enabled
- [ ] Agent configuration has been applied and the client has been restarted
- [ ] A client request appears in the CCX Desktop logs

For startup failures, update issues, or agent configuration problems, see [Troubleshooting](./troubleshooting).
