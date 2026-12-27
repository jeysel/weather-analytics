import { defineConfig } from "vite";
import { writeFileSync } from "node:fs";
import { resolve } from "node:path";

const outDir = resolve(import.meta.dirname, "../api/internal/web/static");

export default defineConfig({
  // Servido sob /static/api/ (spec 090): o Ingress roteia esse prefixo para a
  // API; /static/ puro é namespace do bundle do Streamlit durante a coexistência.
  base: "/static/api/",
  plugins: [
    {
      name: "preserve-gitkeep",
      closeBundle() {
        writeFileSync(resolve(outDir, ".gitkeep"), "\n");
      },
    },
  ],
  build: {
    outDir: "../api/internal/web/static",
    emptyOutDir: true,
    manifest: true,
    rollupOptions: {
      input: resolve(import.meta.dirname, "src/main.ts"),
    },
  },
});
