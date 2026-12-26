# vodex

vodex is a self-hosted tool for personal use. Paste a YouTube livestream or replay link to get a transcript, chapters, highlights, and timestamps for moments the streamer asks viewers to clip or mark. Share your picks as an editable HTML guide.

![Chapter timeline with summaries and playback links](./docs/preview.png)

## Runtime dependencies

- [Linux x86-64 with FFmpeg and Node.js](DEPLOY.md)
- yt-dlp (install or update it from the web UI)
- An oMLX API endpoint with speech-to-text and language models

## Development dependencies

- Go 1.26.10 or later
- Make for development builds and Git for release versioning
- Node.js (24 recommended) and npm
- sqlc (only for schema or query changes)
