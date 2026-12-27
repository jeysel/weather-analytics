// Entrypoint do frontend (Vite + TypeScript, code splitting por página — spec 042).

import "@fontsource-variable/archivo/wdth.css";
import "tom-select/dist/css/tom-select.css";
import "./tokens.css";
import "./style.css";

import { initNavSubmenu, initNavbarToggle } from "./nav";
import { initThemeToggle } from "./theme";

initThemeToggle();
initNavbarToggle();
initNavSubmenu();

const page = document.body.dataset.page;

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
