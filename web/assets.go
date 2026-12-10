package web

import "embed"

// Assets are compiled into the relay binary; no frontend build tool is needed.
//
//go:embed index.html style.css input.js recovery.js telemetry.js resolution.js turn-credentials.js app.js
var Assets embed.FS
