# Deploy vodex

Run vodex on Linux x86-64. The release was tested on Ubuntu 24.04. A separate oMLX server provides speech and language models and can stay on your Mac.

## Build from source

Skip this step if you have a release binary. On Linux x86-64, install Go 1.26.10 or later, Node.js and npm.

| Command | Output |
| --- | --- |
| `make` or `make build` | Build the frontend and a local `./vodex` with version `dev`. |
| `make release` or `./build.sh` | Reinstall frontend dependencies, build the UI, run tests and write the release binary to `./vodex`. |
| `make package` or `./package.sh` | Build the release and create `release/vodex-linux-amd64.tar.gz` with deployment notes and checksums. |

Release builds embed the nearest tag reachable from `HEAD` using `git describe --tags --abbrev=0`. The version preserves the tag name, including any `v` prefix. Without Git or a reachable tag it defaults to `dev`. Check the result with `./vodex version`, `./vodex --version` or `./vodex -v`.

## 1. Check the release and tools

For the release archive, extract it and verify the checksums on the target host.

```sh
tar -xzf vodex-linux-amd64.tar.gz
cd vodex-linux-amd64
sha256sum -c SHA256SUMS
```

If you received a standalone binary, start in its directory. Check that `uname -m` returns `x86_64`. ARM and macOS need a different build.

The static executable includes the web UI, SQLite, Silero VAD and the audio event model. Allow several GB for long recordings and temporary files. Install the media tools on the **vodex host**.

| Tool | Purpose | Tested version |
| --- | --- | --- |
| [FFmpeg](https://ffmpeg.org/download.html) | Decode audio for transcription, cached recordings and live capture | n9.0.2 |
| [Node.js](https://nodejs.org/) | Run YouTube player scripts for yt-dlp | v24.15.0 |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp#installation) | Fetch metadata, subtitles, audio and live stream URLs | 2026.12.12 |

vodex looks for `ffmpeg` and `node` (then `nodejs`) on the service account's `PATH`. Set `ffmpegPath` or `nodePath` to an absolute executable path to override this. Restart after changing the config or service environment.

Use the web UI's tool check or run `./vodex update-yt-dlp` as the service account with the same data directory. The installer needs GitHub access and permission to write and execute `data/bin/yt-dlp`. It checks the [official stable release](https://github.com/yt-dlp/yt-dlp#release-files) signature, SHA-256 digest and version before replacing the managed copy. A failed update keeps the old copy. The next invocation uses the new version.

Until installation, vodex uses yt-dlp from `PATH`. System tools stay untouched. Starting the service or checking versions never triggers an update. Use a yt-dlp build with `--js-runtimes` and YouTube EJS support.

Importing local SRT or VTT files and reading or reanalyzing transcripts do not require media tools. AI analysis still needs oMLX.

## 2. First installation

Use the account that will run the service. For an existing installation, read [Upgrades and rollback](#6-upgrades-and-rollback) first.

```sh
app="$HOME/.local/opt/vodex"
mkdir -p "$app"
install -m 0755 ./vodex "$app/vodex"
cd "$app"
./vodex serve
```

### Browser setup

1. Open the one-time link printed in the terminal, or enter the setup token at [the local web UI](http://127.0.0.1:8787/). With systemd, read the token as the service account using `cat "$HOME/.local/opt/vodex/data/setup.token"`. Restarting invalidates the previous token.
2. Enter the oMLX endpoint and API secret. Set and confirm the `admin` password, then save. Keep the link and token private. Use SSH forwarding or HTTPS for remote setup.
3. Saving removes the token and starts the queue. Sign in as `admin` and scan for models. Setup checks required fields and URL syntax. Scanning tests the connection.

Existing settings carry over. If a password already exists, sign in before completing setup. Tasks, data and automation endpoints remain unavailable until setup finishes.

### Unattended setup

The default data directory is `data/` beside the executable. Run `./vodex init-config` to create a mode `0600` configuration file. Fill in `endpoint` and `secret` in `data/config.json` and run `./vodex set-password`. With both credentials configured, vodex skips the setup screen.

```json
{
  "listen": "127.0.0.1",
  "allowedHosts": [],
  "ffmpegPath": "",
  "nodePath": "",
  "endpoint": "https://omlx.example.com/v1",
  "secret": "",
  "asr": "whisper-large-v3-turbo-asr-fp16",
  "llm": "qwen4",
  "disableVAD": false,
  "disableAudioEvents": false,
  "retainAudio": 1
}
```

- `listen` defaults to loopback. Use a specific LAN address or `0.0.0.0` for all IPv4 interfaces. Use `::` for IPv6. Specify the port with `--port`.
- `allowedHosts` accepts additional HTTP hostnames or IP addresses. Leave it empty for direct access by server IP. For a domain, use a value such as `["vodex.home.arpa"]` without scheme, port or path. This setting does not filter client IP addresses.
- `endpoint` must be reachable from the vodex host. vodex adds `/v1` if missing. Supply the raw `secret` without a Bearer prefix. Legacy fields `base` and `key` are accepted. The secret is stored in plaintext. Keep configuration, databases and backups private.
- Set `asr` and `llm` to model IDs returned by the model scan. Restart to apply configuration changes.
- `disableAudioEvents` defaults to `false`. Audio transcription and live capture detect reactions such as laughter on the local CPU. Caption imports have no audio cues. Choose audio transcription or send `"mode":"audio"` to require audio.
- `disableVAD` controls speech detection independently. `retainAudio` keeps the most recent completed recording by default. Pinned files are separate.

## 3. Start and verify

Run `./vodex --help` and `./vodex serve --help` for the command and flag lists. Running `./vodex` starts the service. Legacy single-dash flags remain supported.

Use `--data /path/to/data`, `--config /path/to/config.json` or `--port 8788` for custom paths and ports. Create an explicitly specified config file before starting. Run only one instance per data directory.

`./vodex check-tools` checks executable paths and versions without creating a data directory. It exits with 0 on success and 1 if a tool is missing or unusable. The web UI can start with missing tools. Its tool check also verifies support for `--js-runtimes`. Check YouTube access, EJS and model connectivity separately.

### Network access

After local setup, stop the foreground instance before changing the listener.

```sh
cd "$HOME/.local/opt/vodex"
./vodex serve --listen 0.0.0.0 --port 8787
```

Open the server's LAN address, for example `http://192.168.1.30:8787/`. The flag applies to this launch. Set `listen` in the configuration for a persistent change. All authenticated administrators share the same tasks and can modify or delete records.

Keep the HTTP port private. Use HTTPS or a VPN across networks. A local reverse proxy can forward the entire site to `http://127.0.0.1:8787` with the original `Host` and `Authorization` headers. Add the public hostname to `allowedHosts`. For private access, run `ssh -N -L 8787:127.0.0.1:8787 USER@SERVER` on the client and open the local URL.

### Administrator access

Sign in at `/login` with cookies enabled. Browser sessions last 12 hours and end on sign-out or restart. HTTP Basic authentication is available to administrators. Keep the administrator password separate from the oMLX secret and the automation key.

Run `./vodex set-password` and restart to reset the password. It must be nonempty and at most 72 UTF-8 bytes. The hash is stored in `web-password.bcrypt` with mode `0600`. For automation, pass one line on standard input with `./vodex set-password < /secure/path/password`. Avoid passwords in command arguments.

### Smoke test

In a second terminal, run the following commands and enter the administrator password when prompted. Adjust the address and port to match your listener.

```sh
curl -fsS -u admin http://127.0.0.1:8787/api/config
curl -fsS -u admin http://127.0.0.1:8787/api/models
```

The first response should show `configured` as true. The second should list your models. Submit a short video, open the completed transcript and check the analysis.

### Automation API

Set the oMLX connection, default models and default analysis profile first. Each task saves a snapshot at submission.

Run `./vodex api-key generate` as the service account using the same `--data` directory. Store the key in the caller's secret manager. The command prints it once and saves only `task-key.sha256`. Generating a replacement or running `./vodex api-key revoke` takes effect on the next request without stopping the queue.

Send `Authorization: Bearer <task-key>` on each request. The shared key grants access to all automation tasks and `GET /api/openapi.json`. It cannot sign in to the UI, read the transcript library, edit settings or update tools. Keep the administrator password and oMLX secret on the server.

| Request | Behavior |
| --- | --- |
| `POST /api/tasks` | Send JSON with `url` and optional `mode`. Include `X-Vodex: 1`. HTTP 202 returns a task ID, a `Location` header and `statusUrl`. |
| `GET /api/tasks/{id}` | Returns `taskId`, `analysisId`, `phase`, `state`, `stage`, `progress` and `eventCount`. Completed tasks with events include `htmlUrl`. |
| `GET /api/tasks/{id}/guide.html` | Downloads a standalone guide. HTTP 409 means it is still processing. HTTP 404 means the task or export is unavailable. |

Submit public YouTube videos or archived streams. The default `auto` mode tries Chinese captions first and falls back to audio. Use `audio` to force transcription or `subs` for captions only. Start active live captures in the UI.

This Bash example uses curl and jq. Set `VODEX_URL` to the server root and `VODEX_AUTH_FILE` to a mode `0600` file containing one line, `Authorization: Bearer <task-key>`. Set `VIDEO_URL` on first submission. Set `VODEX_TASK_ID` to resume polling.

```bash
set -euo pipefail
base=${VODEX_URL:-http://127.0.0.1:8787}
base=${base%/}
args=(--fail-with-body --silent --show-error --header "@${VODEX_AUTH_FILE:?Set the authorization header file}")
if [[ -n ${VODEX_TASK_ID:-} ]]; then
  [[ $VODEX_TASK_ID =~ ^[1-9][0-9]*$ ]] || exit 2
  task=$(curl "${args[@]}" "$base/api/tasks/$VODEX_TASK_ID")
else
  request=$(jq -nc --arg url "${VIDEO_URL:?Set the video URL}" '{url:$url}')
  task=$(curl "${args[@]}" -H 'Content-Type: application/json' -H 'X-Vodex: 1' \
    --data "$request" "$base/api/tasks")
fi
id=$(jq -er '.taskId' <<<"$task")
status_url=$(jq -er '.statusUrl' <<<"$task")
echo "Task $id  $base$status_url"
while true; do
  jq -r '"\(.phase)  \(.progress)%  \(.stage)"' <<<"$task"
  case $(jq -er '.state' <<<"$task") in
    done) break ;;
    failed|cancelled) exit 1 ;;
  esac
  sleep 10
  task=$(curl "${args[@]}" "$base$status_url")
done
html_url=$(jq -r '.htmlUrl // empty' <<<"$task")
if [[ -n $html_url ]]; then
  curl "${args[@]}" "$base$html_url" -o "task-$id.html"
  echo "Downloaded task-$id.html"
else
  echo "Analysis complete. No events to export."
fi
```

Progress resets when the phase changes from transcription to analysis. Resume with the original task ID after a restart or an interrupted poll. Repeating the POST creates a new task. Reanalysis, chat edits and final selections leave the original export unchanged. Removing the source job removes the task ID. Removing the first analysis marks the task as failed.

## 4. Optional systemd user service

Wait for test tasks to finish and stop the foreground service with Ctrl+C. Run `mkdir -p "$HOME/.config/systemd/user"` and save this unit as `$HOME/.config/systemd/user/vodex.service`.

```ini
[Unit]
Description=vodex

[Service]
Type=simple
Environment="PATH=%h/.local/bin:/usr/local/bin:/usr/bin:/bin"
WorkingDirectory=%h/.local/opt/vodex
ExecStart=%h/.local/opt/vodex/vodex serve
Restart=on-failure
RestartSec=5
UMask=0077

[Install]
WantedBy=default.target
```

```sh
systemctl --user daemon-reload
systemctl --user enable --now vodex.service
systemctl --user status vodex.service
journalctl --user -u vodex.service -n 50 --no-pager
```

Include any mise or nvm executable directories in the unit's `PATH`. Run `systemctl --user daemon-reload` after unit changes. For capture outside login sessions, check that the service account has lingering enabled. After configuration changes, wait for active jobs and streams to finish before running `systemctl --user restart vodex.service`.

## 5. Troubleshooting

| Symptom | Check |
| --- | --- |
| UI unreachable | Listener, port, service status, firewall and the server address used by the client |
| HTTP 401 | Password or task key and forwarding of the Authorization header |
| HTTP 403 | Hostname, credential scope and `X-Vodex: 1` on writes |
| Empty model list | oMLX reachability, endpoint, secret, installed models and service restart after changes |
| Data directory locked | Another service or foreground process using the same directory |
| YouTube failure | Tool paths and versions, EJS, video visibility, network access and free disk space |

## 6. Upgrades and rollback

1. Wait for transcription, analysis, live capture and reconnect attempts to finish. Stop the service with `systemctl --user stop vodex.service` if using systemd.
2. Back up the executable, **entire data directory** and any external configuration to a private location.
3. Verify the new archive and run its `check-tools` command. Install the binary with `install -m 0755 ./vodex "$HOME/.local/opt/vodex/vodex"`. Keep the existing data and settings.
4. Start the service with `systemctl --user start vodex.service` or the original foreground command. Sign in again and check models, task counts, transcripts and events.
5. To roll back, stop the service and save the newer data separately. Restore the binary and all data from the same backup before restarting.

Restore `marker.sqlite` together with `transcripts/`, `audio-events/`, `work/`, `recordings/` and `profiles/`. Startup runs embedded migrations and removes unreferenced working files and transcripts.

### Migration notes

- From YT Marker with `marker.sqlite`, reuse the full data directory. Preserve `--data`, `--config`, listener and port. Update the old unit or disable it before enabling the new one. `VODEX_DATA` takes precedence over `YT_DATA`. Existing clients can send `X-YT-Marker: 1`.
- Older `tasks.sqlite` installations start with an empty workspace. You can reuse `config.json` and `web-password.bcrypt`. Legacy jobs, audio, transcripts, events, chats, custom profiles and versioned tool directories are ignored.
- The profile migration exports custom profiles to `profiles/*.json`, preserves the default and drops `analysis_profiles` after success. A conflicting file stops migration. Move the file named in the log to a safe location before retrying.
- To share a profile, copy its UTF-8 JSON file under a unique name and reopen the profile manager. To preserve the default, copy the entire directory with filenames intact. `profiles/default` contains the selected filename and is absent for the built-in default. Invalid JSON files are logged and skipped. Repair an invalid default or choose another before submitting API tasks.
