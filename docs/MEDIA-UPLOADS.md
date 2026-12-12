# Media uploads

How admins upload media, which formats are accepted, how files travel and are
processed, how they are delivered, and what the owner must set up to move off
local storage onto Cloudflare R2.

Code: `server/internal/mediaupload` (rules and pipeline),
`server/internal/storage/multipart.go` (direct multipart on R2/S3 and the local
stand-in), `server/internal/api/media_uploads.go` (API and queue job),
`server/internal/store/media_uploads.go` + migration `0045_media_uploads.sql`,
`web/components/media-uploader.tsx` (drag and drop, upload engine, queue UI),
`web/components/media-library.tsx` (`/admin/media`), Voice Studio Recordings and
Rights tabs (`web/components/voice-studio.tsx`).

## What can be uploaded

The server owns this table and serves it at `GET /admin/media/config`, so the
browser checks the same rules before sending anything. The server checks again.

| Purpose | Who | Formats | Limit | What "publish" does |
|---|---|---|---|---|
| `voice_recording` | voice manager, audio producer | WAV, FLAC (best); MP3, M4A, AAC, OGG, Opus; MP4, MOV, MKV, WebM video (audio is extracted) | 4 GB | Registers a `voice_recordings` row and hands it to the feeder engine (digestion queued when a worker is configured) |
| `rights_document` | voice manager | PDF, JPG, PNG | 25 MB | Files a `voice_rights_documents` row with the SHA-256 the server computed |
| `audio` | content admin, audio producer, voice manager | WAV, FLAC, MP3, M4A, AAC, OGG, Opus | 1 GB | Media library |
| `image` | same | JPG, PNG, WebP | 25 MB | Media library |

Voice source media still needs the rights fields (title, a rights document on
file for that voice, source type) and the source attestation: the file came
from the rights holder, not a platform download. These are checked when the
upload starts, and rights are checked again at publish, so a voice suspended
while a large file is uploading is not fed.

## How a file travels

1. **Start** `POST /admin/media/uploads` with purpose, filename, size, and
   (for files up to 256 MB) the browser's SHA-256. The server validates, opens a
   multipart upload in object storage and records a `media_uploads` row
   (`pending`). The client never chooses the storage key.
2. **Parts** `POST /admin/media/uploads/{id}/parts` returns signed part URLs
   (1 hour). The browser PUTs 16 MB parts straight to R2/S3, four at a time,
   each retried up to five times with backoff; a refused signature is re-signed.
   No bytes pass through Render or Vercel.
3. **Resume** The upload id is remembered per file in the browser.
   `GET /admin/media/uploads/{id}` lists the parts storage already holds, and
   only the missing ones are sent. Pause, resume and cancel are in the UI.
   Unfinished uploads expire after 24 hours; a sweeper aborts them in storage.
4. **Complete** `POST /admin/media/uploads/{id}/complete` with every part's
   ETag. Storage joins the parts; the row moves to `processing` and a
   `media.process` job is queued.

With `STORAGE_PROVIDER=local` (development, and the Render preview today) the
signed part URLs point at the API's own `PUT /media/_uploads/{id}/{n}` handler,
4 MB parts, through the web app's `/media` proxy. Same browser code, same
signature and expiry rules. Files are still lost on every Render deploy until
R2 is on.

## Processing queue

The job runs on the durable PostgreSQL queue (4 attempts with backoff; a fault
in the file itself fails at once). Each step is recorded on the row and shown
live in the UI:

| Step | What it checks or makes |
|---|---|
| Verify | Streams the stored object once: SHA-256, exact size, and the file signature (magic bytes) must match the extension. If the browser sent a SHA-256 it must match, which proves the stored bytes are the bytes the admin picked. |
| Inspect | `ffprobe`: duration, codecs, sample rate, channels, video size. Audio and video must have an audio track. Images over 60 MP are refused. |
| Transcode | `ffmpeg`: audio and video get a mono 48 kHz AAC playback copy, loudness-normalised to -16 LUFS / -1.5 dBTP (64 kbps for voice source previews, 96 kbps for library audio), metadata stripped. Images get metadata-free JPEG display (1600 px) and thumbnail (480 px) copies. Originals are never altered; rights documents are never re-encoded. |
| Publish | Per purpose, as in the table above. |

Without ffmpeg on the host, Inspect and Transcode are recorded as skipped and
the upload still completes. The Docker image installs ffmpeg.
`MEDIA_TRANSCODER=none` turns it off.

A failed upload can be retried from the queue (`POST .../retry`) or removed.
`/admin/media` shows the whole queue with counts and filters; each voice's
Recordings tab shows its own.

## Delivery

Everything uploaded here is private (`media/` and `voice-private/` are stored
`private, no-store`). Playback is a short-lived signed URL (15 minutes) from
`GET /admin/media/uploads/{id}/playback?copy=playback|display|thumb|original`.
On R2 that is an S3-style presigned GET served by Cloudflare's network; on AWS
with CloudFront configured it is a CloudFront signed URL. Listener-facing
catalogue audio keeps its existing path (`audio/`, cacheable, signed by the
playback resolver); publishing a library upload into the listener catalogue is
a follow-up.

## Turning on Cloudflare R2 (owner checklist)

Nothing here can be done from a Claude session: it needs the Cloudflare and
Render dashboards.

1. **Bucket.** Cloudflare dashboard → R2 → Create bucket, e.g.
   `iconfess-media`, location automatic. Leave **Public access off** (no r2.dev
   URL, no custom domain): every read is a signed URL.
2. **CORS** (bucket → Settings → CORS policy), so the browser can PUT parts
   and read the ETag:

   ```json
   [
     {
       "AllowedOrigins": ["https://iconfessmain.vercel.app", "http://localhost:3000"],
       "AllowedMethods": ["PUT", "GET", "HEAD"],
       "AllowedHeaders": ["content-type"],
       "ExposeHeaders": ["ETag"],
       "MaxAgeSeconds": 3600
     }
   ]
   ```

   Add any other web origin you use (a custom domain). Without `ExposeHeaders:
   ETag` every upload stops after its first part with "Storage did not expose
   the ETag header".
3. **Lifecycle rule** (bucket → Settings → Object lifecycle rules): abort
   incomplete multipart uploads after 1 day. The API's sweeper does this too;
   the rule is the backstop.
4. **API token.** R2 → Manage R2 API Tokens → Create API token, permission
   **Object Read & Write**, scoped to **only this bucket**. Copy the Access Key
   ID and Secret Access Key (shown once) and your **Account ID**.
5. **Render** (service `iconfess-api` → Environment), then redeploy:

   | Key | Value |
   |---|---|
   | `STORAGE_PROVIDER` | `s3` |
   | `S3_BUCKET` | `iconfess-media` |
   | `S3_REGION` | `auto` |
   | `S3_ENDPOINT` | `https://<ACCOUNT_ID>.r2.cloudflarestorage.com` |
   | `S3_ACCESS_KEY` | the Access Key ID |
   | `S3_SECRET_KEY` | the Secret Access Key |

   `MEDIA_DIR` is then unused. Also change `STORAGE_PROVIDER` in `render.yaml`
   (it is pinned to `local` there and the Blueprint syncs from `main`).
6. **Check.** `/admin/media` should say "Files go straight to object storage".
   Upload a short WAV and watch it reach Ready, then press Listen.
   `docs/R2-STAGING-PLAYBACK.md` has the stricter signed-URL check.

Existing audio on the Render disk is not migrated: it is the bootstrap tones
and is recreated at boot.

## Limits and known gaps

- Processing runs inside the API process and is bounded by the queue's stale
  threshold (`JOB_STALE_AFTER_MINUTES`, 15 by default). A multi-gigabyte video
  on Render's free instance may not finish inside it; such a job is retried and
  then fails with a timeout. A separate media worker is the fix if that happens.
- The browser computes the SHA-256 only for files up to 256 MB (it has to read
  the whole file). Larger files are still hashed by the server on Verify.
- Speaker similarity, voice activity detection and transcripts happen later, in
  the intake worker (`VOICE_WORKER_URL`); without one, recordings wait in the
  feeder as held.
