# AeroDesk protocol v1

Implementation contract for macOS 14+/Apple Silicon host, Go WebRTC engine,
public rendezvous service, and browser viewer. All network signaling is WSS in
production. The relay serves the embedded `web/` viewer. Video uses WebRTC
DTLS-SRTP; input uses WebRTC SCTP/DTLS. The signaling operator is trusted.

## Signaling (`/ws`)

First JSON message: `{ "type":"hello", "role":"host|viewer", "room":"32 lowercase hex",
"token":"64 lowercase hex", "hostKey":"host registration secret, host only" }`.
The host chooses fresh cryptographic room and token each sharing start. The relay
requires `AERODESK_HOST_KEY` (>=32 characters) to register hosts. Do not expose
this registration key to viewers. Relay hashes session tokens and compares in
constant time. One viewer per host. No room enumeration, cross-origin WebSockets,
or unauthenticated TURN credentials. Enforce auth timeout and message limits.

Both receive `{ "type":"ready", "iceServers":[{"urls":["stun:...","turn:..."],
"username":"...", "credential":"..."}] }`. TURN REST credentials are generated
using relay `AERODESK_TURN_SECRET` and `AERODESK_TURN_URLS` (comma-separated),
with bounded expiry. STUN config is `AERODESK_STUN_URLS` (comma-separated).

Viewer creates recvonly video transceiver and a reliable, ordered data channel
named `control`, then sends `{ "type":"offer", "sdp":"..." }`. Non-trickle ICE:
wait for gathering before sending offer and answer (bounded timeout). Host sends
`{ "type":"answer", "sdp":"..." }`. Relay only forwards the expected role's SDP.
It assigns a fresh 32-hex `session` ID to each viewer connection and sends host
`{"type":"peer-joined","session":"...","iceServers":[...]}` with fresh TURN
credentials when the viewer authenticates. Forwarded offers include this ID;
the host echoes it in its answer. The relay discards answers for an old session,
preventing late ICE negotiation from crossing into a replacement connection.
The relay sends `{"type":"peer-left","session":"..."}` on disconnect. Errors are
`{"type":"error","message":"..."}`. Reconnect requires a fresh offer/PeerConnection.
Host can send `{"type":"disconnect"}` to revoke the current viewer; relay must
close that viewer socket. Automatic failures include `session` so a delayed
failure cannot revoke a replacement viewer. Host disconnect removes room and closes viewer.

## Host engine

`aerodesk-engine relay --listen 127.0.0.1:3000` serves HTTP behind an HTTPS proxy.
`aerodesk-engine host` connects outbound using env `AERODESK_RELAY_URL`
(full wss://.../ws), `AERODESK_ROOM`, `AERODESK_TOKEN`, `AERODESK_HOST_KEY`.
Plain ws:// only for loopback development. Host reconnects with bounded backoff.
`AERODESK_FORCE_RELAY=1` forces the host's ICE policy to TURN for diagnostics.
The browser also offers a TURN-only option. TURN credentials last 12 hours;
reconnect a long-running session before they expire.

Swift starts the engine subprocess. stdin: uint32 big-endian packet length
(including type byte), uint8 type, payload. Max packet 8 MiB.
- type 1: uint32 BE duration in microseconds, uint64 BE frame ID, uint64 BE
  ScreenCaptureKit-callback-to-VideoToolbox-output duration in nanoseconds,
  uint64 BE VideoToolbox-submit-to-output-callback duration in nanoseconds,
  then one H.264 Annex-B access unit.
  Include SPS/PPS on every IDR. Codec constrained baseline, packetization-mode=1.
  Bounded queues: drop dependent frames until next IDR after overflow; request IDR.
- type 2: UTF-8 JSON command: `{"type":"disconnect"}` or
  `{"type":"clipboard-text","text":"..." }`. Commands are bounded to 16 KiB;
  clipboard text is bounded to 8 KiB of UTF-8.
- type 3: exactly 3,840 bytes of 48 kHz, stereo, signed 16-bit little-endian PCM
  (one 20 ms audio frame). This is accepted only from the explicit macOS
  system-audio capture option. The host bounds queued audio to eight frames and
  drops the oldest frame under overload. The Go engine encodes each frame as
  48 kHz stereo Opus at 128 kbit/s and sends it as an `audio` RTP track. The
  video tracks and audio track share the `aerodesk-session` WebRTC stream ID.

The host shares system audio only after the host user opts in. Disabling audio
stops forwarding captured samples and sends silence frames to preserve the audio
RTP clock. Viewers start locally muted and unmute only after a user action. The
browser and Windows WebView attach audio to the primary video element so the
browser can synchronize both tracks. Native macOS playback decodes Opus in the
viewer engine and schedules the resulting PCM through AVAudioEngine. No remote
microphone, recording, or full OS audio-device redirection is included.

On the viewer control data channel, the viewer may send sampled telemetry
`{"type":"frame-presented","rtpTimestamp":123}`. The host resolves that RTP
timestamp to its bounded recent frame-ID map and replies with
`{"type":"frame-presented-ack","rtpTimestamp":123,"matched":true,"frameId":7}`.
The viewer sends one report per four `requestVideoFrameCallback` callbacks when the
browser exposes an RTP timestamp. This message does not perform remote input.

Type 1 is an internal pipe between the bundled Mac app and engine. Timing durations
use the host process's monotonic clock; they are diagnostics, not network or display
timestamps. The Go `frame-sent` event forwards them as
`captureToEncodeCallbackNs` and `encodeCallbackLatencyNs`.
The first duration uses `UINT64_MAX` when a cached buffer is re-encoded for a keyframe
and no fresh ScreenCaptureKit callback is associated with that encode.
The viewer callback records `rtpTimestamp`, `receiveTime`, `processingDuration`,
`presentationTime`, and `expectedDisplayTime` when the browser provides them. Matched
frame IDs are attached to those local viewer records. The host's
`displayAckRoundTripNs` measures from the first RTP packet writer call through the
viewer presentation callback and the returning telemetry message. It is a round trip,
not a one-way display delay or a physical panel photon measurement.

The native viewer helper stdout uses the same length-prefixed framing with
direction-specific packet kinds: type 3 contains a screen index, a uint32 BE
frame duration and an H.264 access unit; type 4 contains newline-delimited JSON
events; type 5 contains one 3,840-byte 48 kHz stereo s16le PCM frame. The native
viewer uses Opus packet-loss concealment for gaps of up to five RTP packets and
discards duplicate or late packets. Browser playback relies on the WebRTC audio
jitter buffer. Audio device permission and measured audiovisual latency remain
platform validation items.

Engine stdout is newline-delimited JSON only (logs to stderr):
- `{"type":"status","state":"connecting|ready|connected|disconnected|error","message":"..."}`
- `{"type":"keyframe"}` requests IDR.
- `{"type":"bitrate","bps":6000000}` updates encoder target (500000–20000000).
- validated input events below; emit `release` on disconnect.

## Input / viewer control

All objects have `type`. Input sizes/rates/numbers must be bounded at host.
- pointer: `{"type":"pointer","action":"move|down|up","x":0.5,"y":0.5,"button":0}`.
  Coordinates normalized to the captured display, within [0,1]. Buttons 0 left,
  1 middle, 2 right (DOM convention). Never send letterbox coordinates.
- key: `{"type":"key","action":"down|up","code":"KeyA"}` (DOM physical code).
- wheel: `{"type":"wheel","dx":0,"dy":20}` (pixel deltas, bounded).
- release: `{"type":"release"}`. Viewer sends on blur/hidden/control-off.
- quality: `{"type":"quality","bitrate":6000000}` (500000–20000000 bps).
- ping: `{"type":"ping","id":123}` echoed over data channel as `pong` for RTT.
- clipboard-get: `{"type":"clipboard-get"}` asks the host for its plain-text
  pasteboard. The host replies with `{"type":"clipboard-text","text":"..." }`.
- clipboard-set: `{"type":"clipboard-set","text":"..." }` replaces the host's
  plain-text pasteboard. Both directions require viewer control and macOS
  accessibility trust; rich text, images, files and automatic OS clipboard
  synchronization are not supported. The viewer explicitly requests
  `clipboard-get` after a remote Cmd/Ctrl+C or Cmd/Ctrl+X key sequence, with a
  short delay for the host application to finish copying.

Viewer starts view-only; user explicitly enables control. Host also has local
Allow Control toggle, stop sharing, and a clear active-session indicator. Tokens
live in memory, arrive via URL fragment `/#room=...&token=...`, are removed from
address history after reading, and are never included in HTTP query/access logs.

## Initial limitations

Mirror the logged-in user's selected display; no separate login session, kernel
extension, FileVault pre-login, remote microphone, recording, full audio-device
or file transfer. Clipboard support is
explicit plain-text transfer only, not automatic OS clipboard sync. Initial
video is H.264 4:2:0, bounded to 1920x1080 and up to 60 fps; text quality differs
from RDP AVC444. Mac capture/permissions/encoding/input require hardware validation.
