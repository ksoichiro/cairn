import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

export default defineConfig({
  // Relative URLs so the built index.html works wherever cairn serves it.
  base: "./",
  plugins: [react()],
  build: {
    // The Go binary embeds internal/webui/dist, so the build goes straight
    // there. emptyOutDir also deletes the tracked .gitkeep; the build script
    // restores it.
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
  },
  server: {
    host: "127.0.0.1",
    port: 5173,
    // The dev server only serves the UI; API calls go to a locally running
    // `cairn serve`, which keeps the browser on one origin.
    proxy: {
      "/api": "http://127.0.0.1:3840",
    },
  },
});
