// Entrypoint do frontend (Vite + TypeScript, code splitting por página — spec 042).

import "@fontsource-variable/archivo/wdth.css";
import "tom-select/dist/css/tom-select.css";
import "./tokens.css";
import "./style.css";

import { initFooterHealth } from "./footer";
import { initNavSubmenu, initNavbarToggle } from "./nav";
import { initThemeToggle } from "./theme";
import { slugifyCity } from "./format";

initThemeToggle();
initNavbarToggle();
initNavSubmenu();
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
  temperatura: () => import("./pages/temperatura").then((m) => m.initTemperatura()),
  precipitacao: () => import("./pages/precipitacao").then((m) => m.initPrecipitacao()),
  alertas: () => import("./pages/alertas").then((m) => m.initAlertas()),
  horario: () => import("./pages/horario").then((m) => m.initHorario()),
  cidades: () => import("./pages/cidades").then((m) => m.initCidades()),
  "cidade-detalhe": () => import("./pages/cidades").then((m) => m.initCidades()),
  comparativo: () => import("./pages/comparativo").then((m) => m.initComparativo()),
  "relatorio-cidade": () => import("./pages/relatorio-cidade").then((m) => m.initRelatorioCidade()),
  "relatorio-mensal": () => import("./pages/relatorio-mensal").then((m) => m.initRelatorioMensal()),
  "relatorio-macrorregiao": () =>
    import("./pages/relatorio-macrorregiao").then((m) => m.initRelatorioMacrorregiao()),
  metodologia: () => import("./pages/metodologia").then((m) => m.initMetodologia()),
};

if (page !== undefined && page in LOADERS) {
  void LOADERS[page]();
}
