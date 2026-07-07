import { defineConfig } from "vite";

export default defineConfig({
  build: {
    target: "node22",
    outDir: "dist",
    emptyOutDir: false,
    lib: {
      entry: "src/preload/index.ts",
      formats: ["es"],
      fileName: () => "preload/index.js",
    },
    rollupOptions: {
      external: ["electron", /^node:/],
    },
  },
});
