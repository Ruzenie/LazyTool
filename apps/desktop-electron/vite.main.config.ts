import { defineConfig } from "vite";

export default defineConfig({
  build: {
    target: "node22",
    outDir: "dist",
    emptyOutDir: false,
    lib: {
      entry: "src/main/main.ts",
      formats: ["es"],
      fileName: () => "main/main.js",
    },
    rollupOptions: {
      external: ["electron", /^node:/],
    },
  },
});
