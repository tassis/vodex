# vodex implementation plan

This document defines the workflows, data model, interface and acceptance criteria for vodex. Update it when requirements change. See [deployment](DEPLOY.md) for installation and operation.

## 1. Organize work by video

The video page should answer three questions.

1. Which transcripts exist, which models produced them and how far along is each one?
2. Which analyses use each transcript? Which are waiting, failed or ready to read?
3. What can I reuse when I switch models? Do I need another download?

Each video owns transcript versions. Each transcript version can have multiple analyses. Versions keep their source, settings and results. Jobs track execution, progress, pauses, retries and recovery. Users can start with a URL without creating a project.

### Example video

```text
Late-night chat                                      11:54:59
Audio cached, 680 MiB               [New transcript] [New analysis]

T1  Whisper Large V3 Turbo                           Complete
  A1  qwen4       Chat highlights                    Complete, 12 events
  A2  Model B     Chat highlights                    Highlights 45/100

T2  Breeze ASR                                       Transcribing 108/143
  A3  qwen4       Rules only                         Waiting for T2
```

The library shows one row with one of two transcripts complete, one of three analyses complete and one waiting. Expand it to see each version's progress. Keep separate counts because the jobs have different units and durations.

## 2. Workflows

| User action | Expected behavior |
| --- | --- |
| Submit a new URL | Choose automatic detection, audio transcription or captions. Use the default models and profile unless overridden. Create the video, transcription and dependent analysis together. Transcript-only mode skips analysis. |
| Submit the same video | Normalize the YouTube ID across URL formats and playback offsets. Open the existing video with its progress and results. A repeated request ID must not schedule duplicate work. |
| Compare speech models | Add a transcript in audio mode and select a second model. Run it even if captions exist. Show completed chunks, speed, estimated time remaining and errors separately. |
| Compare analysis models | Copy A1's settings into A2, changing only the analysis model. Both read T1 without audio or another transcription. |
| Change analysis criteria | Start a new analysis from T1 with another profile or one-time settings. Keep earlier results. |
| Schedule A3 before T2 finishes | Show that A3 is waiting for T2. A completed T1 cannot satisfy that dependency. |
| Run the same settings again | Offer the existing result and the option to create a new version. Resume a failed job from its own checkpoints. |

Each analysis has exactly one source transcript. Only schedule the combinations the user selects. Batch selection and line-by-line comparisons are future work.

### Server settings and access

On first launch, show a browser setup page. The terminal link and `setup.token` provide the one-time token. Require an oMLX endpoint, secret and administrator password before opening the workspace and queue. Reuse existing settings.

Read `config.json` from the data directory or the path supplied by `--config`. `init-config` creates a mode `0600` file and preserves existing files. Accept legacy `base` and `key` as aliases for `endpoint` and `secret`. Validate settings at startup and apply changes on restart. Keep deployment credentials out of the binary.

The UI can show connection status, default models and retention count. Users can rescan models, select them per job and manage profiles. After setup the API cannot change server settings or test arbitrary endpoints. Keep the oMLX address and secret out of the UI and connection errors.

Listen on loopback by default. Support a configurable listener, port and additional hostnames. Require authentication locally and remotely. `set-password` sets or resets the shared `admin` account. Browser login uses an HttpOnly cookie. Administrators can also use HTTP Basic authentication. All administrators share the same jobs and data.

### Analysis profiles

Store each custom profile as one JSON file in `profiles/`. Update it in place without a revision history. Keep the default selection in a separate file so individual profiles are portable. At submission, save a complete settings snapshot in SQLite.

Let users inspect and choose a profile when submitting a URL or analyzing a transcript. Choose the language model independently to compare models against fixed rules. The transcription and audio retention workflows own their respective settings.

Use the optional `sharedPrompt` to supply names, background and wording preferences for chapters, highlights, rule extraction, chat and polishing. Combine it with section instructions from the job snapshot. Preserve the source transcript, quotations and timestamps.

Manage profiles in the event analysis page. Support creation, copying, editing, default selection and deletion. Protect the built-in standard profile against deletion and overwriting in both the UI and API. Allow copying it or returning to it later. Preserve custom profiles and default selection across upgrades.

The built-in profile enables all three sections with standard chapter detail. Users can disable sections independently. If none remain, suggest transcript-only mode. Keep one-time overrides local to the job unless the user saves a reusable profile.

| Section | Settings | Results |
| --- | --- | --- |
| Rule extraction | Add, edit, remove or disable rules. Each scenario supplies a label, color, minutes of context on either side, optional instructions and optional keywords. Any speaker can qualify. | Multiple tags, source quotation, summary, rationale, suggested clip boundaries, filtering and export by tag |
| Highlights | Event preferences and inclusion threshold | Title, time range, summary and reason to revisit |
| Chapters | Coarse, standard or detailed coverage with optional instructions | Chronological titles, start and end times, summaries and playback links |

Split chapters at topic changes. Aim for 20–30 minutes at coarse detail, 5–15 at standard and 1–5 at detailed. Treat durations as guidance. Merge continuous topics across chunk boundaries, mark transcript gaps and link each event to every chapter its time range covers.

#### Example profile for a chat stream

- Use full semantic analysis for clip requests, with three minutes before and two minutes after each request. Include requests to make Shorts or highlights, even an indirect request such as “save that bit” when the context is clear. Exclude quoted chat messages, discussions of other videos and withdrawn requests. Summarize what to save and mark uncertain speakers as unknown.
- Detect direct and indirect requests from whoever is hosting, including substitutes, to record timestamps for later viewing. Exclude ordinary questions about the time, duration or clipping alone. Keep both tags when the speaker requests both actions.
- Prefer surprising reversals, funny exchanges and unusual stories at the standard highlight threshold.
- Use detailed chapters to recover the surrounding topic.

#### Matching and evidence

The engine handles chunking, source alignment, output formatting, deduplication and validation. New rules and the built-in profile default to semantic analysis of the whole transcript. Evaluate every section even when no keywords match. Account for paraphrases and transcription errors while requiring supporting quotations.

Suggested or custom keywords can reduce inference work at the risk of missing paraphrases. Embedded OpenCC normalizes Chinese character variants for keyword matching and chat retrieval. Normalize case and character width for comparisons only. Keep source text, model input and quotations intact.

Engine v3 introduced normalized matching. Version 4 accepts a scenario alone and provides relative seconds to distinguish similar requests at different times. Preserve the prompts and chunk ordering of older snapshots on resume.

Allow up to 40 rules per profile. Keywords select candidate sections. Send at most six applicable rules per batch. A single utterance may match several rules. Preserve the legacy command workflow for its existing snapshots.

### Chat and revisions

For completed analyses, let users choose a model and focus on an event or time range. Retrieve relevant chapter, event and transcript lines for general questions. Display source quotations and the number of lines covered. Use the last six turns as context. All users share the conversation. For whole-stream extraction, turn the request into a rule for one-time use or save it to a new or existing profile. Use the normal queue for full analysis.

Show the model and elapsed wait time while chat or polishing is pending. Clear the indicator on success or failure. The model may suggest adding a chapter or highlight, modifying an event or removing one. Validate cited line numbers and reconstruct times from the transcript. Let users inspect the changes and apply or discard the draft.

Polishing changes only the selected title and summary. Show the original quotation and a before-and-after comparison. Preserve time ranges, quotations, tags and all other events. Batch corrections can preview replacements across titles, summaries and rationales without model inference.

Apply each draft at most once. Create a new analysis from the selected source and draft using the same transcript. Preserve older results and queued snapshots. Store one optional preferred analysis per transcript in `final_analyses`. Allow changing or clearing the selection.

Engine v6 writes natural Taiwanese Traditional Chinese. Give titles a specific subject and summarize what happened in one or two sentences. Avoid repeating the previous chapter, listing names, unnecessary English and guessing speaker identities. Keep existing jobs on their original prompts.

## 3. Workspace

| Tab | Content and actions |
| --- | --- |
| Dashboard | Show progress for source retrieval, ASR, live capture, rule extraction, highlights and chapters. Submit a URL, import subtitles, follow a live stream or inspect the queue and recent results. Filter by category, inspect chunks and retries, pause, resume or open the video. |
| Videos | Show one row per video with title or thumbnail, duration, version counts and cache status. Group analyses by transcript. Start a new version, inspect progress, pin or release audio. |
| Transcripts | Search by video, source or model. Show version, model, line count and duration. Switch versions, read and search text, open the original video, download VTT or start analysis. |
| Event analysis | Navigate from video to transcript to analysis. Show the profile, model and settings snapshot. Browse rules, highlights and chapters. Manage profiles, inspect quotations and context, switch versions, copy results and export HTML or CSV. |

### Progress

- Count running, waiting, failed and paused jobs. Each category counts completed and total work across jobs still visible on the dashboard. One job may count in several categories. Count automatic ASR only after the audio path is chosen. Reanalysis contributes only to enabled analysis sections. A completed search with zero results counts as complete.
- Show download progress, subtitle retrieval stage, saved chunks, processed duration, measured transcription speed and estimated remaining time. Make committed chunks readable during long runs. For live streams, show elapsed capture and reconnect status. Omit percentages when duration is unknown.
- Track each enabled section independently. Show processed batches for rule extraction and judged candidates for legacy keyword mode. Distinguish disabled, running, failed and empty results. Open an enabled section with available results. Keep completed live chapters visible while waiting for more context.
- When switching T1 and T2 or A1 and A2, keep the source, model and settings visible. Preserve playback position on the same timeline. Show cache status in job and video details. Redirect legacy bookmarks to the corresponding video, job or version.

### Offline HTML guide

Preview or download a standalone HTML guide for one analysis or a filtered selection. Include completed sections only. Lead with chapters and list highlights and rule matches separately. Support search, hourly filters, collapsible summaries and timestamped YouTube playback. Preserve relative times when no video URL exists. Include selected events and relevant quotations. Omit full transcripts, model settings and chat history.

Let readers select items across lists, edit timestamps, titles, categories and summaries, add entries, merge, undo, sort and preview grouped comments. They can copy a comment or save the original analysis and draft together in a new HTML file. Editing works without a platform account. It leaves the server unchanged and never publishes comments automatically.

## 4. Storage and scheduling

Ship a Go server with an embedded Svelte and TypeScript UI, SQLite and an oMLX client. Resolve FFmpeg and Node.js from configured absolute paths or the service account's `PATH`. Manage yt-dlp through the web tool check or CLI. Fall back to the system installation until a managed copy exists. Share path and version checks between both interfaces.

| Resource | Storage | Relationship |
| --- | --- | --- |
| Video | `videos` | Source, YouTube ID and title. A live session can continue under a new URL. |
| Transcript version | `transcript_versions` | Parent video, producer job, actual source and published content ID |
| Audio cues | `audio-events/<fingerprint>.json.gz` | Process original audio alongside VAD. Record reactions on the recording timeline. Analysis can consider cues with surrounding text. Keep model annotations out of source transcripts and VTT. |
| Transcript content | `transcripts` and `transcripts/<fingerprint>.json.gz` | SQLite holds metadata. Files hold text, timestamps and word alignment. Identical content for a video can be shared. |
| Profile | `profiles/*.json`, `profiles/default` | Custom rules and selected filename. The executable supplies the built-in profile. |
| Analysis | `analyses`, `final_analyses` | Each analysis refers to one exact transcript version with its own preferred result. |
| Chat and drafts | `chat_turns` | Questions, replies, citations, proposals and application status |
| Job | `jobs`, `job_progress` | Model snapshot, state, retries, live continuity and section progress. The `job_sources` view resolves dependencies. |
| Event | `events` | Ordered results per analysis. Commit changes with progress and derive counts from stored events. |
| Checkpoints | `work/<job-id>/` | Imported subtitles, temporary audio, recognized segments and unfinished analysis. Clean up after completion. |
| Audio cache | `recordings` and `recordings/` | SQLite tracks files and retention order. Retention rules govern file cleanup. |

Allocate version IDs when scheduling. Save the full effective settings, custom prompts, built-in prompt version and parameters. Use the same snapshot for queued work, retries, restarts and history. Changing or deleting a profile must leave earlier jobs and results intact. Keep the API secret in server configuration only.

### Job lifecycle

1. In one transaction, find or create the video, allocate T1 and its transcription job, and optionally create A1 with a waiting analysis job. Deduplicate resubmissions by request ID.
2. Resolve subtitles, cached audio or a new download. Reuse available audio across jobs for the same video. Save progress after each five-minute chunk with four seconds of overlap at boundaries.
3. Write the compressed transcript to a temporary file and rename it atomically. In one SQLite transaction, index it, attach it to the version, complete transcription and release all analyses waiting for that version. Release working audio after commit. Reconcile dependencies at startup without duplicating jobs.
4. Read the complete selected transcript for archives and committed segments for live analysis. Build chapters first when enabled. Related chapter summaries can inform event decisions. Derive quotes and timing from transcript lines. If chapters are disabled or fail, other sections can continue from the transcript. Save results, progress and errors by section. Mark the analysis complete once every enabled section finishes.
5. Schedule live capture, live analysis, archive transcription and regular analysis independently in creation order among runnable jobs. Waiting for context consumes no worker slot. Both analysis queues share one inference slot and release it during retry delays. Prioritize live speech recognition while letting in-flight requests finish.
6. Offer transcript-only live capture or analysis every 10, 15 or 20 minutes. Use saved recording time and each rule's required following context. Wait for at least two minutes of actual coverage, excluding outages. Chapters and highlights use three preceding and two following minutes. Assign each event to the segment containing its focus line. Preserve visible results while waiting, show capture and analysis times separately and finish the remaining tail on publication.

### Failures, recovery and deletion

| Condition | Expected behavior |
| --- | --- |
| Transcription pauses or fails | Keep audio and completed chunks. Show the waiting reason on dependent analyses. Other versions remain usable. |
| Recoverable inference error | Retry each chunk or decision up to three times after 3, 10 and 30 seconds. Allow manual resume afterward. Prompt immediately for credential errors. |
| Partial analysis failure | Keep completed sections and resume missing steps. Changing models or rules creates a new analysis using the same transcript. |
| Service restart | Resume from persisted checkpoints. Preserve manual pauses and unresolved dependencies. |
| Clear a completed job | Remove disposable job state and checkpoints while retaining the video, published transcripts and analyses. |
| Delete a version | Identify downstream analyses and waiting jobs first. Prevent orphaned results. Remove shared content only after its final reference disappears. Deleting one analysis leaves the others intact. |

### Speech detection and transcript quality

Use embedded Silero VAD v6 before archive and live ASR to skip long stretches without speech. Preserve each segment's starting offset and map sentence and word timestamps back to the video or recording timeline. Snapshot the VAD option at submission and reuse it on resume. Skip VAD for existing captions and reused transcripts.

Flag suspicious repetitions and unusually concentrated word timings in the transcript library. Let users hide these lines while keeping the full original and VTT intact. Starting with engine v5, analysis and chat skip flagged lines. Keep historical results unchanged.

## 5. Audio retention and integration

Keep the most recent completed recording by default. Set `retainAudio` in `config.json` to change the count or use zero to disable automatic retention. Pinned recordings remain separate. Count a shared file only once.

Active, queued reuse, paused and resumable failed jobs must retain readable work files. Prune after the full transcript commits. Audio can be released before analysis finishes. If cleanup fails, report the problem and keep the transcript complete.

When a new transcription needs a fresh download, indicate that on the video page. Existing transcripts remain readable and analyzable even when the original video disappears. Subtitle imports and live capture do not create archive cache entries.

### Submission and export API

External tools supply URLs and scheduling. Use `vodex api-key generate` to issue a shared Bearer key for submission, status queries, HTML downloads and OpenAPI access. Rotation and revocation take effect immediately.

Accept a single public YouTube archive URL at `POST /api/tasks`. Use server defaults and the selected default profile. Create transcription, analysis and the `task_runs` link in one transaction. Return HTTP 202, a task ID and status path. `GET /api/tasks/{id}` reports phase, progress and errors. Once analysis finishes with events, `htmlUrl` points to `GET /api/tasks/{id}/guide.html`. Preserve the original analysis link through reanalysis and revisions.

### Package ownership

- `cmd/vodex` contains the entry point and Cobra commands. `internal/server` connects configuration, providers, services and workers. `internal/api` uses chi for the workspace and humachi for automation and OpenAPI.
- `internal/app` coordinates scheduling, live continuity, retries, audio retention and transcript publication. `internal/service/` separates captions, transcription, sound detection, analysis, profiles, chat and library operations. `internal/domain` defines shared types including `Cue` and `Word`.
- `internal/provider` defines source, caption and inference interfaces. The YouTube provider uses yt-dlp for metadata, captions, audio and live URLs. The oMLX provider owns HTTP calls, authorization and error classification. It receives the secret at startup and model IDs per job.
- `internal/prompt` assembles prompts and factory rules from localized assets. `internal/export` renders offline guides with HTML, CSS and JavaScript from `assets/guide/`. The Svelte UI lives in `web/`.

## 6. Data format and delivery

Use `marker.sqlite` for a new workspace. Reuse server configuration and passwords. Ignore legacy `tasks.sqlite` data, work directories and audio. Preserve profiles when upgrading an existing `marker.sqlite` installation as described in [deployment](DEPLOY.md).

Embed goose migrations from `internal/store/migrations/`. Generate Go accessors from `internal/store/queries/` with `sqlc generate`. Before publication, expose only chunks with committed progress. Afterward, page through the shared transcript by time. Retain content referenced by other versions.

Stop the service before backups or moves and preserve the entire data directory. The Linux x86-64 archive contains the executable, deployment instructions and checksums.

## 7. Release acceptance checklist

- [ ] Submit two URL formats for one video and see one library entry. Verify a single submission can complete transcription and analysis.
- [ ] Create T1 and T2 with different ASR models. Keep distinct versions even with identical text and timestamps. Download once when audio can be shared.
- [ ] Analyze T1 with two models as A1 and A2, and T2 as A3. Verify only those three analyses exist. Switching versions must preserve their sources and results.
- [ ] Use a profile twice with a one-time override on the second job. Keep the first result and saved profile unchanged. Edit or delete the profile and verify waiting jobs and retries after restart retain their snapshots.
- [ ] Include an indirect request such as “save that bit” without default keywords. Verify full semantic scanning sends it and a custom rule distinguishes host requests from quoted chat.
- [ ] Generate chapters alone without a custom prompt. Check all detail levels, cross-segment topics and gaps. Rules alone should make no chapter requests.
- [ ] Enable all sections and fail chapter generation. Verify the other two finish and remain readable. Retry chapters without rerunning completed decisions.
- [ ] Fail T2 on chunk 109. Exhaust three retries and retain 108 chunks. Keep A3 waiting and T1, A1 and A2 usable. Resume at chunk 109.
- [ ] Restart between transcript publication and analysis scheduling. Check for missing or duplicate work. Resume failed analysis without additional ASR or downloads.
- [ ] Reject legacy writes to server settings and arbitrary endpoint tests. Scan only the configured endpoint. Keep the endpoint and secret out of connection errors.
- [ ] Test retention counts 0, 1 and 2, pinning and manual release. Start a new analysis after releasing cached audio.
- [ ] Verify subtitle import, live reconnection, search, event context, VTT, HTML and CSV exports and legacy links.
- [ ] Use mock oMLX responses and an isolated SQLite copy. Check frontend types and build, run Go tests and static checks, then verify the embedded UI in a browser.
