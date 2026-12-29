import { defineConfig } from "vite";
import solid from "vite-plugin-solid";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [solid(), tailwindcss()],
  // @opencode/ui ships TSX/CSS sources. Keep it out of esbuild dependency
  // pre-bundling so the Solid plugin transforms its TSX through Vite.
  optimizeDeps: {
    exclude: ["@opencode/ui"],
  },
  resolve: {
    dedupe: ["solid-js", "@solidjs/meta", "@kobalte/core"],
  },
  server: {
    proxy: {
      "/api": {
        target: "http://127.0.0.1:3001",
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    target: "es2022",
  },
});
