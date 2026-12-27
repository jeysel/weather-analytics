// Entrypoint do frontend (Vite + TypeScript, code splitting para 5 páginas de dados — specs 042, 044).

import "@fontsource-variable/archivo/wdth.css";
import "./tokens.css";
import "./style.css";

import { initFooterHealth } from "./footer";
import { initNavbarToggle } from "./nav";
import { initThemeToggle } from "./theme";
import { slugifyCity } from "./format";

initThemeToggle();
initNavbarToggle();
initFooterHealth();

const page = document.body.dataset.page;

if (page === "404") {
  const input = document.getElementById("busca-404") as HTMLInputElement | null;
  if (input !== null) {
    const go = () => {
      const slug = slugifyCity(input.value);
      if (slug !== "") window.location.href = `/cidades/${slug}`;
    };
    input.addEventListener("change", go);
    input.addEventListener("keydown", (ev) => {
      if (ev.key === "Enter") {
        ev.preventDefault();
        go();
      }
    });
  }
}

const LOADERS: Record<string, () => Promise<void>> = {
  home: () => import("./pages/home").then((m) => m.initHome()),
  mapa: () => import("./pages/mapa").then((m) => m.initMapa()),
  cidades: () => import("./pages/cidades").then((m) => m.initCidades()),
  "cidade-detalhe": () => import("./pages/cidades").then((m) => m.initCidades()),
  comparativo: () => import("./pages/comparativo").then((m) => m.initComparativo()),
  alertas: () => import("./pages/alertas").then((m) => m.initAlertas()),
  metodologia: () => import("./pages/metodologia").then((m) => m.initMetodologia()),
};

if (page !== undefined && page in LOADERS) {
  void LOADERS[page]();
}
