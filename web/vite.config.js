// The SPA is served from the same origin as the API (Cloud Run), so base stays at the default "/". Change this if you ever serve from a CDN subpath.
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
// Mobile-first wedding RSVP SPA. Single page, single route.
export default defineConfig({
    plugins: [react()],
    server: {
        // Bind to 0.0.0.0 so the dev server is reachable from phones on the LAN
        // (e.g. http://<laptop-LAN-IP>:5173), not just localhost.
        host: true,
        port: 5173,
        // Forward API calls to the Go backend so the phone only ever talks to the
        // Vite origin (single origin, no CORS). Backend runs on :8080 (PORT in .env).
        proxy: {
            "/api": "http://localhost:8080",
        },
    },
});
