[![Go](https://github.com/bakito/adguardhome-sync/actions/workflows/go.yml/badge.svg)](https://github.com/bakito/adguardhome-sync/actions/workflows/go.yml)
[![e2e tests](https://github.com/bakito/adguardhome-sync/actions/workflows/e2e.yaml/badge.svg)](https://github.com/bakito/adguardhome-sync/actions/workflows/e2e.yaml)
[![Coverage Status](https://coveralls.io/repos/github/bakito/adguardhome-sync/badge.svg?branch=main&service=github)](https://coveralls.io/github/bakito/adguardhome-sync?branch=main)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/bakito/adguardhome-sync/badge)](https://scorecard.dev/viewer/?uri=github.com/bakito/adguardhome-sync)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/17367/badge)](https://www.bestpractices.dev/projects/17367)

# <img src="./media/adguardhome-sync.svg" alt="AdGuardHome sync" width="50"/> AdGuardHome sync

Synchronize [AdGuardHome](https://github.com/AdguardTeam/AdGuardHome) config to replica instances.

## FAQ & Deprecations

Please check the wiki
for [FAQ](https://github.com/bakito/adguardhome-sync/wiki/FAQ)
and [Deprecations](https://github.com/bakito/adguardhome-sync/wiki/Deprecations).

## Current sync features

- General Settings
- Filters
- Rewrites
- Services
- Clients
- DNS Config
- DHCP Config
- Theme

By default, all features are enabled. Single features can be disabled in the config.

In a `features.filters` map, omitted options default to `true`. For example, `filters: {userRules: false}` still syncs
the blacklist and whitelist. To sync only custom rules, use
`filters: {blacklist: false, whitelist: false, userRules: true}`.

Versions v0.9.1 through v0.10.4 disabled omitted categories in partial filter maps. **Before upgrading**, explicitly
set any filter categories you want to keep local to `false`.

### Keep DNS settings local to a replica

A smaller replica can use load balancing while the origin sends parallel requests. Exclude `upstream_mode`
on that replica, restart adguardhome-sync, then choose load balancing in its AdGuard Home settings.
Both replicas below still receive the origin's upstream servers and other DNS settings.

```yaml
replicas:
  - url: http://small-replica:3000
    dnsConfigExcludedFields: [upstream_mode]
  - url: http://other-replica:3000
```

Use the AdGuard Home API field names. You can exclude `upstream_mode`, `upstream_timeout` and
`cache_optimistic` individually. Exclude `cache_enabled` with `cache_size` and `cache_ttl_min` with
`cache_ttl_max` so each pair stays consistent. Unknown names and incomplete pairs cause a configuration error.

For the first entry in `replicas`, use `REPLICA1_DNS_CONFIG_EXCLUDED_FIELDS=upstream_mode,upstream_timeout`
to replace the YAML list. For `replica` or `REPLICA_URL`, use `REPLICA_DNS_CONFIG_EXCLUDED_FIELDS`.
An empty environment variable leaves the YAML list unchanged. Omit the list or use `[]` to sync as before.
Disabling `features.dns.serverConfig` still skips all DNS server settings.

### Setup of initial instances

New AdGuardHome replica instances can be automatically installed if enabled via the config autoSetup. During automatic
installation, the admin interface will be listening on port 3000 in runtime.

To skip automatic setup

## Install

Get from [releases](https://github.com/bakito/adguardhome-sync/releases) or install from source

```bash
go install github.com/bakito/adguardhome-sync@latest
```

### Brew

```bash
# Add the tap
brew tap bakito/tap
brew trust bakito/tap

# install
brew install --cask adguardhome-sync
```

### Verify release artifacts

Release archives and container images are built on GitHub Actions and carry
[SLSA build provenance attestations](https://docs.github.com/en/actions/concepts/security/artifact-attestations).
They can be verified with the [GitHub CLI](https://cli.github.com/):

```bash
# release archive
gh attestation verify adguardhome-sync_<version>_linux_amd64.tar.gz --repo bakito/adguardhome-sync

# container image
gh attestation verify oci://ghcr.io/bakito/adguardhome-sync:<version> --repo bakito/adguardhome-sync
```

### 🦠 VirusTotal report for Windows binaries 🔎

The Windows binaries of every release are scanned with [VirusTotal](https://www.virustotal.com/), and the release
notes link to the report of each binary. From time to time a few of the 70+ scan engines flag a binary as
malicious. In most cases these are false positives:

- **Heuristics and machine learning instead of signatures**: The detections usually have generic names like
  `Trojan.Generic`, `Wacatac` or `AI.DetectMalware`. They come from a statistical guess about the file, not from a
  match with known malware.
- **Go binaries look unusual**: A Go program is one large, statically linked executable that contains the Go runtime
  and its own network and TLS stack. This layout differs from typical C/C++ programs. As a lot of malware is written
  in Go as well, some engines have learned to distrust Go binaries in general.
- **Stripped binaries**: The release binaries are built without symbol and debug information (`-s -w`) to keep them
  small. Scan engines can read this as an attempt to hide something.
- **No Authenticode signature and no reputation**: The Windows binaries are not signed with a Windows code-signing
  certificate, and every release produces new files with new hashes that no engine has seen before. Reputation-based
  engines rate such unknown files as suspicious.
- **What the application does**: adguardhome-sync opens connections to other hosts, sends credentials and runs an
  HTTP server. Behavioral heuristics can match this with the pattern of a bot or a backdoor.

The Windows binaries are intentionally not compressed with UPX, as packed executables trigger even more detections.

A finding by one or a few lesser-known engines, while the major vendors report the file as clean, is a strong sign of
a false positive. If you are in doubt, [verify the release artifacts](#verify-release-artifacts) to make sure the file
was built by this repository's GitHub Actions workflow, or build the binary from source.

## Prerequisites

Both the origin instance and replica(s) must be initially set up with AdguardHome via the AdguardHome installation
wizard.


## Config via environment variables

Replace `#` with the replica number, starting at 1. Numbers can have gaps.
If you set any `REPLICA#_URL` variables, only those replicas are selected for sync.
For example, `REPLICA3_URL` uses `REPLICA3_*` settings and inherits defaults from the third YAML replica, if present.
Without numbered URLs, overrides apply to the configured replicas by position.
<!-- env-doc-start -->
| Name                                                         | Type   | Description                                                                                          |
| :----------------------------------------------------------- | ------ | :--------------------------------------------------------------------------------------------------- |
| CRON (string)                                                | string | Cron expression for the sync interval (leave empty for one-shot mode; see runOnStart and api.port)   |
| RUN_ON_START (bool)                                          | bool   | Run the sync on startup (required for one-shot mode with empty cron and api.port=0)                  |
| PRINT_CONFIG_ONLY (bool)                                     | bool   | Print current config only and stop the application                                                   |
| CONTINUE_ON_ERROR (bool)                                     | bool   | Continue sync on errors                                                                              |
| SYNC_TRIGGER_FILE (string)                                   | string | Path to a file to watch; when modified, a re-sync is triggered                                       |
| HTTP_CLIENT_TIMEOUT (string)                                 | string | Define a custom http client timeout ^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$                        |
| ORIGIN_URL (string)                                          | string | URL of adguardhome instance                                                                          |
| ORIGIN_WEB_URL (string)                                      | string | Web URL of adguardhome instance                                                                      |
| ORIGIN_API_PATH (string)                                     | string | API Path                                                                                             |
| ORIGIN_USERNAME (string)                                     | string | Adguardhome username                                                                                 |
| ORIGIN_PASSWORD (string)                                     | string | Adguardhome password                                                                                 |
| ORIGIN_COOKIE (string)                                       | string | Adguardhome cookie                                                                                   |
| ORIGIN_REQUEST_HEADERS (map)                                 | map    | Request Headers 'key1:value1,key2:value2'                                                            |
| ORIGIN_INSECURE_SKIP_VERIFY (bool)                           | bool   | Skip TLS verification                                                                                |
| ORIGIN_AUTO_SETUP (bool)                                     | bool   | Automatically setup the instance if it is not initialized                                            |
| ORIGIN_INTERFACE_NAME (string)                               | string | Network interface name                                                                               |
| ORIGIN_DHCP_SERVER_ENABLED (bool)                            | bool   | Enable DHCP server                                                                                   |
| REPLICA#_URL (string)                                        | string | URL of adguardhome instance                                                                          |
| REPLICA#_WEB_URL (string)                                    | string | Web URL of adguardhome instance                                                                      |
| REPLICA#_API_PATH (string)                                   | string | API Path                                                                                             |
| REPLICA#_USERNAME (string)                                   | string | Adguardhome username                                                                                 |
| REPLICA#_PASSWORD (string)                                   | string | Adguardhome password                                                                                 |
| REPLICA#_COOKIE (string)                                     | string | Adguardhome cookie                                                                                   |
| REPLICA#_REQUEST_HEADERS (map)                               | map    | Request Headers 'key1:value1,key2:value2'                                                            |
| REPLICA#_INSECURE_SKIP_VERIFY (bool)                         | bool   | Skip TLS verification                                                                                |
| REPLICA#_AUTO_SETUP (bool)                                   | bool   | Automatically setup the instance if it is not initialized                                            |
| REPLICA#_INTERFACE_NAME (string)                             | string | Network interface name                                                                               |
| REPLICA#_DHCP_SERVER_ENABLED (bool)                          | bool   | Enable DHCP server                                                                                   |
| REPLICA#_DNS_CONFIG_EXCLUDED_FIELDS (slice)                  | slice  | DNS server settings to keep local on this replica                                                    |
| REPLICA#_FEATURES_DNS_ACCESS_LISTS (bool)                    | bool   | Sync DNS access lists                                                                                |
| REPLICA#_FEATURES_DNS_SERVER_CONFIG (bool)                   | bool   | Sync DNS server config                                                                               |
| REPLICA#_FEATURES_DNS_REWRITES (bool)                        | bool   | Sync DNS rewrites                                                                                    |
| REPLICA#_FEATURES_DHCP_SERVER_CONFIG (bool)                  | bool   | Sync DHCP server config                                                                              |
| REPLICA#_FEATURES_DHCP_STATIC_LEASES (bool)                  | bool   | Sync DHCP static leases                                                                              |
| REPLICA#_FEATURES_GENERAL_SETTINGS (bool)                    | bool   | Sync general settings                                                                                |
| REPLICA#_FEATURES_PROTECTION_STATUS (bool)                   | bool   | Sync the protection status (disabled if generalSettings is disabled)                                 |
| REPLICA#_FEATURES_QUERY_LOG_CONFIG (bool)                    | bool   | Sync query log config                                                                                |
| REPLICA#_FEATURES_STATS_CONFIG (bool)                        | bool   | Sync stats config                                                                                    |
| REPLICA#_FEATURES_CLIENT_SETTINGS (bool)                     | bool   | Sync client settings                                                                                 |
| REPLICA#_FEATURES_SERVICES (bool)                            | bool   | Sync services                                                                                        |
| REPLICA#_FEATURES_FILTERS_FEATURES_FILTERS_BLACKLIST (bool)  | bool   | Sync blacklist filters                                                                               |
| REPLICA#_FEATURES_FILTERS_FEATURES_FILTERS_WHITELIST (bool)  | bool   | Sync whitelist filters                                                                               |
| REPLICA#_FEATURES_FILTERS_FEATURES_FILTERS_USER_RULES (bool) | bool   | Sync user rules                                                                                      |
| REPLICA#_FEATURES_THEME (bool)                               | bool   | Sync the web UI theme                                                                                |
| REPLICA#_FEATURES_TLS_CONFIG (bool)                          | bool   | Sync the TLS config (Note: cannot sync inline private keys, only settings and certificate/key paths) |
| API_ALLOW_UNAUTHENTICATED (bool)                             | bool   | Allow management access without credentials (disabled by default)                                    |
| API_PORT (int)                                               | int    | API port (disabled if 0; set to 0 for one-shot mode with empty cron and runOnStart=true)             |
| API_USERNAME (string)                                        | string | API username                                                                                         |
| API_PASSWORD (string)                                        | string | API password                                                                                         |
| API_DARK_MODE (bool)                                         | bool   | Dashboard dark mode (enabled by default)                                                             |
| API_METRICS_ENABLED (bool)                                   | bool   | Enable metrics                                                                                       |
| API_METRICS_SCRAPE_INTERVAL (int64)                          | int64  | Interval for metrics scraping                                                                        |
| API_METRICS_QUERY_LOG_LIMIT (int)                            | int    | Metrics log query limit                                                                              |
| API_TLS_CERT_DIR (string)                                    | string | API TLS certificate directory                                                                        |
| API_TLS_CERT_NAME (string)                                   | string | API TLS certificate file name                                                                        |
| API_TLS_KEY_NAME (string)                                    | string | API TLS key file name                                                                                |
| FEATURES_DNS_ACCESS_LISTS (bool)                             | bool   | Sync DNS access lists                                                                                |
| FEATURES_DNS_SERVER_CONFIG (bool)                            | bool   | Sync DNS server config                                                                               |
| FEATURES_DNS_REWRITES (bool)                                 | bool   | Sync DNS rewrites                                                                                    |
| FEATURES_DHCP_SERVER_CONFIG (bool)                           | bool   | Sync DHCP server config                                                                              |
| FEATURES_DHCP_STATIC_LEASES (bool)                           | bool   | Sync DHCP static leases                                                                              |
| FEATURES_GENERAL_SETTINGS (bool)                             | bool   | Sync general settings                                                                                |
| FEATURES_PROTECTION_STATUS (bool)                            | bool   | Sync the protection status (disabled if generalSettings is disabled)                                 |
| FEATURES_QUERY_LOG_CONFIG (bool)                             | bool   | Sync query log config                                                                                |
| FEATURES_STATS_CONFIG (bool)                                 | bool   | Sync stats config                                                                                    |
| FEATURES_CLIENT_SETTINGS (bool)                              | bool   | Sync client settings                                                                                 |
| FEATURES_SERVICES (bool)                                     | bool   | Sync services                                                                                        |
| FEATURES_FILTERS_BLACKLIST (bool)                            | bool   | Sync blacklist filters                                                                               |
| FEATURES_FILTERS_WHITELIST (bool)                            | bool   | Sync whitelist filters                                                                               |
| FEATURES_FILTERS_USER_RULES (bool)                           | bool   | Sync user rules                                                                                      |
| FEATURES_THEME (bool)                                        | bool   | Sync the web UI theme                                                                                |
| FEATURES_TLS_CONFIG (bool)                                   | bool   | Sync the TLS config (Note: cannot sync inline private keys, only settings and certificate/key paths) |
<!-- env-doc-end -->

### Docker secrets (`_FILE`)

Every variable in the table above can also be set with a `_FILE` suffix. The value is then read from the file the
variable points to (trailing newlines are removed). This works with Docker / Compose secrets.
Setting a variable and its `_FILE` variant at the same time is an error.

```yaml
services:
  adguardhome-sync:
    image: ghcr.io/bakito/adguardhome-sync
    environment:
      ORIGIN_URL: http://192.168.1.2:3000
      ORIGIN_USERNAME_FILE: /run/secrets/origin_username
      ORIGIN_PASSWORD_FILE: /run/secrets/origin_password
      REPLICA1_URL: http://192.168.1.3
      REPLICA1_COOKIE_FILE: /run/secrets/replica1_cookie
    secrets:
      - origin_username
      - origin_password
      - replica1_cookie

secrets:
  origin_username:
    file: ./secrets/origin_username.txt
  origin_password:
    file: ./secrets/origin_password.txt
  replica1_cookie:
    file: ./secrets/replica1_cookie.txt
```

`LOG_LEVEL`, `LOG_FORMAT` and `REDIRECT_POLICY_NO_OF_REDIRECTS` are not part of the table and do not support `_FILE`.

### YAML Configuration file

location: $HOME/.adguardhome-sync.yaml

<!-- yaml-doc-start -->
```yaml
# Cron expression for the sync interval (leave empty for one-shot mode; see runOnStart and api.port) (string)
cron:
# Run the sync on startup (required for one-shot mode with empty cron and api.port=0) (bool)
runOnStart:
# Print current config only and stop the application (bool)
printConfigOnly:
# Continue sync on errors (bool)
continueOnError:
# Path to a file to watch; when modified, a re-sync is triggered (string)
syncTriggerFile:
# Define a custom http client timeout ^([0-9]+(\.[0-9]+)?(ns|us|µs|ms|s|m|h))+$ (string)
httpClientTimeout:
# Origin instance (struct)
origin:
  # URL of adguardhome instance (string)
  url:
  # Web URL of adguardhome instance (string)
  webURL:
  # API Path (string)
  apiPath:
  # Adguardhome username (string)
  username:
  # Adguardhome password (string)
  password:
  # Adguardhome cookie (string)
  cookie:
  # Request Headers 'key1:value1,key2:value2' (map[string:string])
  requestHeaders:
  # Skip TLS verification (bool)
  insecureSkipVerify:
  # Automatically setup the instance if it is not initialized (bool)
  autoSetup:
  # Network interface name (string)
  interfaceName:
  # Enable DHCP server (bool)
  dhcpServerEnabled:
# Single or replica instance (don't use in combination with replicas') (struct)
replica:
  # URL of adguardhome instance (string)
  url:
  # Web URL of adguardhome instance (string)
  webURL:
  # API Path (string)
  apiPath:
  # Adguardhome username (string)
  username:
  # Adguardhome password (string)
  password:
  # Adguardhome cookie (string)
  cookie:
  # Request Headers 'key1:value1,key2:value2' (map[string:string])
  requestHeaders:
  # Skip TLS verification (bool)
  insecureSkipVerify:
  # Automatically setup the instance if it is not initialized (bool)
  autoSetup:
  # Network interface name (string)
  interfaceName:
  # Enable DHCP server (bool)
  dhcpServerEnabled:
  # DNS server settings to keep local on this replica ([]string)
  dnsConfigExcludedFields:
  # Feature flags for this replica (struct)
  features:
    #  (struct)
    dns:
      # Sync DNS access lists (bool)
      accessLists:
      # Sync DNS server config (bool)
      serverConfig:
      # Sync DNS rewrites (bool)
      rewrites:
    #  (struct)
    dhcp:
      # Sync DHCP server config (bool)
      serverConfig:
      # Sync DHCP static leases (bool)
      staticLeases:
    # Sync general settings (bool)
    generalSettings:
    # Sync the protection status (disabled if generalSettings is disabled) (bool)
    protectionStatus:
    # Sync query log config (bool)
    queryLogConfig:
    # Sync stats config (bool)
    statsConfig:
    # Sync client settings (bool)
    clientSettings:
    # Sync services (bool)
    services:
    # Sync filters (use sub-fields for granular control) (struct)
    filters:
      # Sync blacklist filters (bool)
      blacklist:
      # Sync whitelist filters (bool)
      whitelist:
      # Sync user rules (bool)
      userRules:
    # Sync the web UI theme (bool)
    theme:
    # Sync the TLS config (Note: cannot sync inline private keys, only settings and certificate/key paths) (bool)
    tlsConfig:
# List or replica instances (don't use in combination with replicas') (struct)
replicas:
    # URL of adguardhome instance (string)
  - url:
    # Web URL of adguardhome instance (string)
    webURL:
    # API Path (string)
    apiPath:
    # Adguardhome username (string)
    username:
    # Adguardhome password (string)
    password:
    # Adguardhome cookie (string)
    cookie:
    # Request Headers 'key1:value1,key2:value2' (map[string:string])
    requestHeaders:
    # Skip TLS verification (bool)
    insecureSkipVerify:
    # Automatically setup the instance if it is not initialized (bool)
    autoSetup:
    # Network interface name (string)
    interfaceName:
    # Enable DHCP server (bool)
    dhcpServerEnabled:
    # DNS server settings to keep local on this replica ([]string)
    dnsConfigExcludedFields:
    # Feature flags for this replica (struct)
    features:
      #  (struct)
      dns:
        # Sync DNS access lists (bool)
        accessLists:
        # Sync DNS server config (bool)
        serverConfig:
        # Sync DNS rewrites (bool)
        rewrites:
      #  (struct)
      dhcp:
        # Sync DHCP server config (bool)
        serverConfig:
        # Sync DHCP static leases (bool)
        staticLeases:
      # Sync general settings (bool)
      generalSettings:
      # Sync the protection status (disabled if generalSettings is disabled) (bool)
      protectionStatus:
      # Sync query log config (bool)
      queryLogConfig:
      # Sync stats config (bool)
      statsConfig:
      # Sync client settings (bool)
      clientSettings:
      # Sync services (bool)
      services:
      # Sync filters (use sub-fields for granular control) (struct)
      filters:
        # Sync blacklist filters (bool)
        blacklist:
        # Sync whitelist filters (bool)
        whitelist:
        # Sync user rules (bool)
        userRules:
      # Sync the web UI theme (bool)
      theme:
      # Sync the TLS config (Note: cannot sync inline private keys, only settings and certificate/key paths) (bool)
      tlsConfig:
#  (struct)
api:
  # Allow management access without credentials (disabled by default) (bool)
  allowUnauthenticated:
  # API port (disabled if 0; set to 0 for one-shot mode with empty cron and runOnStart=true) (int)
  port:
  # API username (string)
  username:
  # API password (string)
  password:
  # Dashboard dark mode (enabled by default) (bool)
  darkMode:
  #  (struct)
  metrics:
    # Enable metrics (bool)
    enabled:
    # Interval for metrics scraping (int64)
    scrapeInterval:
    # Metrics log query limit (int)
    queryLogLimit:
  #  (struct)
  tls:
    # API TLS certificate directory (string)
    certDir:
    # API TLS certificate file name (string)
    certName:
    # API TLS key file name (string)
    keyName:
#  (struct)
features:
  #  (struct)
  dns:
    # Sync DNS access lists (bool)
    accessLists:
    # Sync DNS server config (bool)
    serverConfig:
    # Sync DNS rewrites (bool)
    rewrites:
  #  (struct)
  dhcp:
    # Sync DHCP server config (bool)
    serverConfig:
    # Sync DHCP static leases (bool)
    staticLeases:
  # Sync general settings (bool)
  generalSettings:
  # Sync the protection status (disabled if generalSettings is disabled) (bool)
  protectionStatus:
  # Sync query log config (bool)
  queryLogConfig:
  # Sync stats config (bool)
  statsConfig:
  # Sync client settings (bool)
  clientSettings:
  # Sync services (bool)
  services:
  # Sync filters (use sub-fields for granular control) (struct)
  filters:
    # Sync blacklist filters (bool)
    blacklist:
    # Sync whitelist filters (bool)
    whitelist:
    # Sync user rules (bool)
    userRules:
  # Sync the web UI theme (bool)
  theme:
  # Sync the TLS config (Note: cannot sync inline private keys, only settings and certificate/key paths) (bool)
  tlsConfig:
```
<!-- yaml-doc-end -->

## Username / Password vs. Cookie

Some instances of AdGuard Home do not support basic authentication. For instance, many routers with built-in Adguard
Home support do not. If this is the case, a valid cookie may be provided instead. If the router protects the AdGuard
instance behind its own authentication, the cookie from an authenticated request may allow the sync to succeed.

- This has been tested successfully against GL.Inet routers with AdGuard Home.
- Note: due to the short validity of cookies, this approach is likely only suitable for one-time syncs

### Integrate adguardhome-sync with GL.iNet Routers

See [wiki](https://github.com/bakito/adguardhome-sync/wiki/Integration%E2%80%90GL.iNet)

## Run modes

The sync behavior depends on the cron expression, `runOnStart`, and the API port:

- **Run once and exit:** leave `cron` empty, set `runOnStart: true`, and set `api.port: 0`. The sync runs on startup and the process exits afterward.
- **Keep the API server running:** with the default API port (`8080`), the API server starts even when `cron` is empty. If `runOnStart` is enabled, a sync also runs asynchronously on startup; the process does not exit after that sync.
- **Run on a schedule:** set a cron expression. Scheduled syncs keep the process running, with or without the API server. `runOnStart` controls whether an additional sync runs at startup.
- **Do not sync on startup:** when `cron` is empty and `api.port` is `0`, setting `runOnStart: false` exits without running a sync.

A configured `syncTriggerFile` is watched while the API server or cron keeps the process running; the one-shot path does not start the file watcher.

The `--api-port 0` option is therefore required for the one-shot command examples below; for environment-based configuration, set `API_PORT=0`. `runOnStart` defaults to `true`.

## Run Linux/Mac

```bash

export LOG_LEVEL=info
export ORIGIN_URL=https://192.168.1.2:3000
export ORIGIN_USERNAME=username
export ORIGIN_PASSWORD=password
# export ORIGIN_COOKIE=Origin-Cookie-Name=CCCOOOKKKIIIEEE
export REPLICA1_URL=http://192.168.1.3
export REPLICA1_USERNAME=username
export REPLICA1_PASSWORD=password
# export REPLICA_COOKIE=Replica-Cookie-Name=CCCOOOKKKIIIEEE

# run once (requires runOnStart=true, empty cron, and api.port=0)
adguardhome-sync run --api-port 0

# run as daemon
adguardhome-sync run --cron "0 */2 * * *"
```

### Run as Linux Service via Systemd

> Verified on Ubuntu Linux 24.04

Assume you have downloaded the `adguardhome-sync` binary to `/opt/adguardhome-sync`.

Create systemd service file `/opt/adguardhome-sync/adguardhome-sync.service`:

```
[Unit]
Description = AdGuardHome Sync
After = network.target

[Service]
ExecStart = /opt/adguardhome-sync/adguardhome-sync --config /opt/adguardhome-sync/adguardhome-sync.yaml run

[Install]
WantedBy = multi-user.target

```

Create a configuration file `/opt/adguardhome-sync/adguardhome-sync.yaml`, please follow [Config file](#config-file-1)
section below for details.

Install and enable service:

```bash
sudo cp /opt/adguardhome-sync/adguardhome-sync.service /etc/systemd/system/

sudo systemctl enable adguardhome-sync.service

sudo systemctl start adguardhome-sync.service

```

Then you can check the status:

```bash
sudo systemctl status adguardhome-sync.service

```

If web UI has been enabled in configuration (default port is 8080), can also check the status via
`http://<server-IP>:8080`

## Run Windows

```bash
@ECHO OFF
@TITLE AdGuardHome-Sync

REM set LOG_LEVEL=debug
set LOG_LEVEL=info
REM set LOG_LEVEL=warn
REM set LOG_LEVEL=error

set ORIGIN_URL=http://192.168.1.2:3000
set ORIGIN_USERNAME=username
set ORIGIN_PASSWORD=password
# set ORIGIN_COOKIE=Origin-Cookie-Name=CCCOOOKKKIIIEEE

set REPLICA1_URL=http://192.168.2.2:3000
set REPLICA1_USERNAME=username
set REPLICA1_PASSWORD=password
# set REPLICA1_COOKIE=Replica-Cookie-Name=CCCOOOKKKIIIEEE

set FEATURES_DHCP_SERVER_CONFIG=false
set FEATURES_DHCP_STATIC_LEASES=false

# run once (requires runOnStart=true, empty cron, and api.port=0)
adguardhome-sync run --api-port 0

# run as daemon
adguardhome-sync run --cron "0 */2 * * *"
```

## docker cli

```bash
docker run -d \
  --name=adguardhome-sync \
  -p 8080:8080 \
  -v /path/to/appdata/config/adguardhome-sync.yaml:/config/adguardhome-sync.yaml \
  --restart unless-stopped \
  ghcr.io/bakito/adguardhome-sync:latest
```

## docker compose

### config file

```yaml
---
version: "2.1"
services:
  adguardhome-sync:
    image: ghcr.io/bakito/adguardhome-sync
    container_name: adguardhome-sync
    command: run --config /config/adguardhome-sync.yaml
    volumes:
      - /path/to/appdata/config/adguardhome-sync.yaml:/config/adguardhome-sync.yaml
    ports:
      - 8080:8080
    restart: unless-stopped
    healthcheck:
      test: ["CMD", "/opt/go/adguardhome-sync", "healthcheck"]
      interval: 30s
      timeout: 5s
      retries: 3
```

## Easypanel

[Easypanel](https://easypanel.io/) can deploy adguardhome-sync with one click using its [official template](https://easypanel.io/templates/adguardhome-sync), which mounts a starter `adguardhome-sync.yaml` config for you.

![adguardhome-sync deployed on Easypanel](docs/easypanel_deployed.png)

## Unraid

⚠️ Disclaimer: There exists an unraid template for this application. This project does not manage this template.
Also, as unraid is not known to me, I cannot give any support on unraid templates.

Note when running the Docker container in Unraid please remove unneeded env variables.
If replica2 isn't used, this can cause sync errors.

## Home Assistant AdGuard Home Add-on users

To enable syncing with a Home Assistant instance using
the [AdGuard Home Add-on](https://github.com/hassio-addons/addon-adguard-home), you will need to enable the disabled
ports, under the Network heading

![show-disabled-ports](https://github.com/user-attachments/assets/1df5f352-37a2-4508-82ec-7f270087d0b4)

And then set the port of your choice for the Web interface

![web-interface-port](https://github.com/user-attachments/assets/286ed030-4831-4f49-8b29-53e8802129c3)

Don't forget to save and restart the add-on.

Depending on your setup, you may also need to disable SSL for the add-on.

The username:password required for the Home Assistant replica is the one you use to login to your instance, however it's
recommended to setup a new local only user with minimal permissions.

All credit for this method goes to [Brunty](https://github.com/brunty) who has a far
more [detailed write up](https://brunty.me/post/replicate-adguard-home-settings-into-home-assistant-adguard-home-addon/)
about this on his blog.

Home Assistant OS users can run adguardhome-sync using the
[community-maintained Home Assistant app](https://github.com/systemedomotiqueresilient/ha-apps/tree/main/adguardhome-sync).
Please report app-specific issues to the app's repository.

## Log Level

The log level can be set with the environment variable: `LOG_LEVEL`

The following log levels are supported (default: info)

- debug
- info
- warn
- error

Debug logs include HTTP methods, paths and response status codes. The client omits HTTP bodies and
the startup configuration log omits custom request headers. Keep `PRINT_CONFIG_ONLY` output private
because it includes the original configuration and environment variables.

## Log Format

Default log format is `console`.
It can be changed to `json` by setting the environment variable: `LOG_FORMAT=json`.

## API Documentation

### Overview
The API provides endpoints for synchronization management, status monitoring, metrics collection, and log retrieval.

### Base URL
```
http://localhost:<port>
https://localhost:<port>  (if TLS enabled)
```

### Authentication

**Upgrading an installation without API credentials?** By default the HTTP server now serves only
health checks until you configure management access. Startup, scheduled and file-triggered syncs
continue to run. The dashboard, `/api/v1/*` and `/metrics` return 404 in this mode.

Set both `api.username` and `api.password` (or `API_USERNAME` and `API_PASSWORD`) to enable management
access. Supplying only one prevents startup when the API port is enabled.

If a reverse proxy handles authentication, you can explicitly set `api.allowUnauthenticated: true`
or `API_ALLOW_UNAUTHENTICATED=true` and omit both credentials. Restrict direct access to the listener
to the proxy. Anyone who can reach it can manage Sync. A complete credential pair always takes precedence.

Sign in to the dashboard with these Sync credentials. See the [desktop](docs/login.png) and
[mobile](docs/login-mobile.png) previews.
The sun or moon button below the form changes the theme for both the sign-in page and the dashboard.
Browser sessions expire after one hour, when you **Sign out**, or when Sync restarts.
After five failed sign-ins, the form pauses for up to a minute.

Use HTTPS to protect credentials and session cookies. If a reverse proxy terminates TLS, preserve the
public `Host` and set `X-Forwarded-Proto` to `https` so Sync marks the cookie `Secure`.

Scripts and Prometheus can keep using HTTP Basic authentication for `/api/v1/*` and `/metrics`.
Health checks at `/livez`, `/readyz`, `/healthz`, `/liveness` and `/readiness` remain public.

### Endpoints

#### Liveness Check

**`GET /livez`** | **`HEAD /livez`** (aliases: `/liveness`, `/healthz`)

Liveness check endpoint to verify that the application process is running and responsive.

- **Authentication**: Not required
- **Response**: `200 OK`

```bash
curl http://localhost:5000/livez
```

You can also use the built-in CLI command for container health checks:

```bash
adguardhome-sync healthcheck
```

#### Readiness Check

**`GET /readyz`** | **`HEAD /readyz`** (alias: `/readiness`)

Check the current status of the origin and replicas. During a sync, only the origin needs to be reachable.
Both methods and paths share one check at a time and reuse the result for one second.
The entire check has a four-second deadline, even when no HTTP client timeout is configured.
Shorter configured timeouts still apply to each request.

- **Authentication**: Not required
- **Response**:
  - `200 OK` - The origin reports `success` and every replica reports `success` or `info`.
  - `503 Service Unavailable` - The origin check failed or a replica reports `warning` or `danger`.

```bash
curl http://localhost:5000/readyz
```

You can check readiness with the CLI command using the `--ready` (or `-r`) flag:

```bash
adguardhome-sync healthcheck --ready
```

#### Synchronization

**`POST /api/v1/sync`**

Trigger a manual synchronization across all configured instances. Only one sync runs at a time.
If a sync is already running, the worker skips additional triggers from the API, cron, startup or the file watcher.

- **Authentication**: See [management access](#authentication)
- The API returns `200 OK` even when it skips an overlapping request.

```bash
curl -u "$API_USERNAME" -X POST http://localhost:5000/api/v1/sync
```

#### Status

**`GET /api/v1/status`**

Get the current synchronization and replica status. After checking all instances, the worker reads `syncRunning` once.
When it is `true`, all replicas report `info`. When it is `false`, each replica reports its own check result.
The origin always reports its own check result.
Dashboard links use `webURL` when configured and otherwise default to the instance `url`.
Sync removes the username and password from both kinds of links.

- **Authentication**: See [management access](#authentication)
- **Response** (`200 OK`):

```json
{
  "syncRunning": false,
  "origin": {
    "host": "origin.example.com",
    "url": "http://origin.example.com:80",
    "status": "success",
    "error": "",
    "protection_enabled": true
  },
  "replicas": [
    {
      "host": "replica1.example.com",
      "url": "http://replica1.example.com:80",
      "status": "success",
      "error": "",
      "protection_enabled": true
    }
  ]
}
```

#### Logs

**`GET /api/v1/logs`**

Retrieve application logs.

- **Authentication**: See [management access](#authentication)
- **Response** (`200 OK`): Plain text logs

```bash
curl -u "$API_USERNAME" http://localhost:5000/api/v1/logs
```

**`POST /api/v1/clear-logs`**

Clear all application logs.

- **Authentication**: See [management access](#authentication)
- **Response**: `200 OK` - Logs cleared successfully

```bash
curl -u "$API_USERNAME" -X POST http://localhost:5000/api/v1/clear-logs
```

#### Metrics

**`GET /metrics`**

Prometheus-compatible metrics endpoint.

- **Authentication**: See [management access](#authentication)
- **Availability**: Only available if `API.Metrics.Enabled` is `true`
- **Response** (`200 OK`): Prometheus format metrics

```bash
curl -u "$API_USERNAME" http://localhost:5000/metrics
```

#### Web Dashboard

**`GET /`**

Open the dashboard to check the origin and replicas, follow their links to AdGuard Home,
or start a manual sync. **Online** means the instance answered a status check.
Expand an activity log entry to see its full text, including the timestamp and any errors.
Search and level filters apply to the displayed entries and **Copy visible logs**.
**Clear all logs** clears the server's entire in-memory log after confirmation.

The dashboard defaults to dark mode. Set `api.darkMode: false`, `API_DARK_MODE=false`
or `--api-dark-mode=false` for a light default. The theme button remembers a preference
in the current browser. The dashboard works without external assets or a frontend build.
DNS charts have been removed. The optional [Prometheus endpoint](#metrics) remains available.

![Sync dashboard with one origin, two replicas and the activity log](docs/dashboard.png)

[View the mobile dashboard](docs/dashboard-mobile.png)

- **Authentication**: See [management access](#authentication)
- **Response** (`200 OK`): HTML dashboard. When authentication is enabled, signed-out visitors receive a `303` redirect to `login`.

## Metrics

Each top list (queried domains, blocked domains, clients, upstream responses
and upstream response times) exports at most 100 series per host. A new
sample replaces that host's previous list, so entries that drop out disappear
from `/metrics`.

`adguard_query_types` counts queries by question type in each host's latest
query log sample. A query counts once whether it returns zero, one or many
answer records. Sync requests up to `api.metrics.queryLogLimit` entries
(default 10,000). Types that leave the sample disappear from `/metrics`.
An empty sample clears that host's counts. If the query log request fails,
the last successful sample remains.

If enabled, the following metrics are available:

<!-- metrics-doc-start -->
| Metric | Description |
| ------ | ----------- |
| adguard_average_upstream_response_time | This represent the average response time of each upstream in s |
| adguard_avg_processing_time | This represent the average processing time for a DNS query in s |
| adguard_home_sync_sync_count_total | Total number of started sync runs |
| adguard_home_sync_sync_duration_seconds | This represents the duration of the last sync in seconds |
| adguard_home_sync_sync_successful | This represents the whether the last sync was successful |
| adguard_num_blocked_filtering | This represent the number of domains blocked |
| adguard_num_dns_queries | Number of DNS queries |
| adguard_num_replaced_parental | This represent the number of domains blocked (parental) |
| adguard_num_replaced_safebrowsing | This represent the number of domains blocked (safe browsing) |
| adguard_num_replaced_safesearch | This represent the number of domains blocked (safe search) |
| adguard_protection_enabled | This represent if Adguard Protection is enabled |
| adguard_query_types | Number of DNS queries by question type in the latest query log sample |
| adguard_running | This represent if Adguard is running |
| adguard_top_blocked_domains | This represent the top bloacked domains |
| adguard_top_clients | This represent the top clients |
| adguard_top_queried_domains | This represent the top queried domains |
| adguard_top_upstreams | This represent the top upstreams |
<!-- metrics-doc-end -->

## Video Tutorials

- [Como replicar la configuración de tu servidor DNS Adguard automáticamente - Tu servidor Part #12](https://www.youtube.com/watch?v=1LPeu_JG064) (
  Spanish) by [Jonatan Castro](https://github.com/jcastro)
- [Dual AdGuard Home Tutorial/Walkthrough for High Availability](https://www.youtube.com/watch?v=lhj-dp2EcEk) (English) by [Dad, the engineer](https://www.youtube.com/@Dad-The-Engineer)
- [100% Ausfallsicherheit für dein Homelab: AdGuard & NetBird Failover](https://www.youtube.com/watch?v=JzzrlgpAO_o) (German) by [Smart Home Nerd](https://www.youtube.com/@SmartHomeNerd)

## Contributing

Contributions are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md). All commits
must be signed off (`git commit -s`) under the
[Developer Certificate of Origin](https://developercertificate.org/).
