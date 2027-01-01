// Página Comparar ("/comparativo"): até 3 municípios, 1 indicador, 1 gráfico,
// tabela-resumo com datas dos extremos e tabela diária com CSV (spec 044).

import { attachChartA11y, clearChart, setChartOption } from "../charts";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, createLoadingFeedback, renderEmptyState, renderErrorState } from "../components/states";
import { downloadCSV, renderTable } from "../components/table";
import { fmt1, formatarDataISO, formatarDiaMesISO, slugifyCity } from "../format";
import { onThemeChange } from "../theme";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface SerieRow {
  date: string;
  city_name: string;
  valor: number | null;
}

interface CidadesSerieResponse {
  rows: SerieRow[];
}

const METRIC_UNIT: Record<string, string> = {
  temp_max: "°C",
  temp_min: "°C",
  precip: "mm",
  wind: "km/h",
};

export function initComparativo(): void {
  const selA = document.getElementById("cmp-cidade-a") as HTMLSelectElement | null;
  const selB = document.getElementById("cmp-cidade-b") as HTMLSelectElement | null;
  const selC = document.getElementById("cmp-cidade-c") as HTMLSelectElement | null;
  const selMetric = document.getElementById("cmp-metric") as HTMLSelectElement | null;
  const avisoEl = document.getElementById("cmp-aviso");
  const stateEl = document.getElementById("cmp-cidades-state");
  const csvBtn = document.getElementById("cmp-csv-btn") as HTMLButtonElement | null;

  const initParams = readUrlParams();
  let days = [7, 30, 90].includes(Number(initParams.get("days"))) ? Number(initParams.get("days")) : 30;
  let metric = initParams.get("metric") || "temp_max";
  if (selMetric && [...selMetric.options].some((o) => o.value === metric)) selMetric.value = metric;

  if (avisoEl && initParams.get("aviso") === "limite3") {
    avisoEl.hidden = false;
    avisoEl.textContent = "A comparação aceita até três municípios por vez. Exibindo os três primeiros informados no link anterior.";
  }

  const ctrl = createRequestController();
  let lastCities: string[] = [];
  let lastDates: string[] = [];
  let lastByCity = new Map<string, Map<string, number | null>>();

  const selectedCities = (): string[] =>
    [selA?.value, selB?.value, selC?.value].filter((v): v is string => Boolean(v && v.trim() !== ""));

  const syncURL = (mode: "push" | "replace" = "push") => {
    syncUrlParams(
      {
        a: selA?.value || null,
        b: selB?.value || null,
        c: selC?.value || null,
        metric: metric === "temp_max" ? null : metric,
        days: String(days),
      },
      mode,
    );
  };

  const periodCtrl = mountPeriodControl(document.getElementById("cmp-cidades-periodo"), {
    options: [7, 30, 90],
    initial: days,
    onChange: (d) => {
      days = d;
      syncURL();
      void loadCidades();
    },
  });

  const renderAll = (cities: string[], rows: SerieRow[]) => {
    const unit = METRIC_UNIT[metric] ?? "°C";
    const isDark = document.documentElement.dataset.theme === "dark";
    const palette = isDark ? ["#F0805F", "#7DB8DE", "#D9B44A"] : ["#A8321C", "#1B5F92", "#7A5C00"];

    const dates = [...new Set(rows.map((r) => r.date))].sort();
    const byCity = new Map<string, Map<string, number | null>>();
    for (const c of cities) byCity.set(c, new Map());
    for (const r of rows) {
      let m = byCity.get(r.city_name);
      if (!m) {
        m = new Map();
        byCity.set(r.city_name, m);
      }
      m.set(r.date, r.valor);
    }
    lastCities = cities;
    lastDates = dates;
    lastByCity = byCity;

    const isBar = metric === "precip";
    const isMobile = window.innerWidth <= 720;

    setChartOption("chart-cmp-cidades", {
      tooltip: { trigger: "axis" },
      legend: isMobile || isBar ? { top: 0 } : undefined,
      grid: { left: 52, right: isMobile || isBar ? 20 : 150, top: isMobile || isBar ? 34 : 20, bottom: 32 },
      xAxis: { type: "category", data: dates.map(formatarDiaMesISO), boundaryGap: isBar },
      yAxis: {
        type: "value",
        min: isBar ? 0 : undefined,
        scale: !isBar,
        axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}\u00A0${unit}` },
      },
      series: cities.map((c, idx) => ({
        name: c,
        type: isBar ? "bar" : "line",
        showSymbol: false,
        lineStyle: isBar ? undefined : { width: 2.6, color: palette[idx % 3] },
        itemStyle: { color: palette[idx % 3] },
        endLabel: !isBar && !isMobile
          ? { show: true, formatter: c, color: palette[idx % 3], fontWeight: 700, distance: 8 }
          : undefined,
        data: dates.map((d) => byCity.get(c)?.get(d) ?? null),
      })),
    });

    attachChartA11y(
      "chart-cmp-cidades",
      `Comparação de ${cities.join(", ")} nos últimos ${days} dias.`,
      ["Data", ...cities.map((c) => `${c} (${unit})`)],
      dates.map((d) => [formatarDataISO(d), ...cities.map((c) => fmt1(byCity.get(c)?.get(d) ?? null))]),
    );

    // Tabela-resumo: média, maior (com data) e menor (com data)
    const resumoTbl = document.getElementById("tabela-cmp-resumo") as HTMLTableElement | null;
    if (resumoTbl) {
      renderTable(
        resumoTbl,
        cities.map((c) => {
          const map = byCity.get(c);
          let sum = 0;
          let cnt = 0;
          let maxV: number | null = null;
          let maxD: string | null = null;
          let minV: number | null = null;
          let minD: string | null = null;
          for (const d of dates) {
            const v = map?.get(d) ?? null;
            if (v === null) continue;
            sum += v;
            cnt++;
            if (maxV === null || v >= maxV) { maxV = v; maxD = d; }
            if (minV === null || v <= minV) { minV = v; minD = d; }
          }
          const avgTxt = cnt > 0 ? `${fmt1(sum / cnt)}\u00A0${unit}` : "—";
          const maxTxt = maxV !== null
            ? (metric === "precip" && maxV === 0 ? "sem chuva no período" : `${fmt1(maxV)}\u00A0${unit} (${formatarDataISO(maxD)})`)
            : "—";
          const minTxt = minV !== null ? `${fmt1(minV)}\u00A0${unit} (${formatarDataISO(minD)})` : "—";
          return {
            cells: [
              { text: c, href: `/cidades/${slugifyCity(c)}` },
              avgTxt,
              maxTxt,
              minTxt,
            ],
          };
        }),
      );
    }

    // Tabela diária completa
    const headTr = document.getElementById("tabela-cmp-diaria-head");
    const diariaTbl = document.getElementById("tabela-cmp-diaria") as HTMLTableElement | null;
    if (headTr && diariaTbl) {
      headTr.replaceChildren();
      const thDate = document.createElement("th");
      thDate.textContent = "Data";
      headTr.appendChild(thDate);
      for (const c of cities) {
        const th = document.createElement("th");
        th.className = "col-num";
        th.textContent = `${c} (${unit})`;
        headTr.appendChild(th);
      }
      const ok = renderTable(
        diariaTbl,
        [...dates].reverse().map((d) => ({
          cells: [formatarDataISO(d), ...cities.map((c) => fmt1(byCity.get(c)?.get(d) ?? null))],
        })),
      );
      if (csvBtn) csvBtn.hidden = !ok;
    }
  };

  const mainEl = document.getElementById("cmp-main");
  const loading = createLoadingFeedback(mainEl);
  const loadCidades = async () => {
    const cities = [...new Set(selectedCities())];
    if (cities.length < 2) {
      ctrl.abort();
      clearChart("chart-cmp-cidades");
      renderEmptyState(stateEl, "Escolha pelo menos dois municípios distintos para comparar.");
      loading.setBusy(false);
      return;
    }
    const req = ctrl.begin((busy) => loading.setBusy(busy));
    const { signal } = req;
    const qs = new URLSearchParams({ metric, days: String(days) });
    for (const c of cities) qs.append("cities", c);

    try {
      const res = await fetch(`/api/v1/comparativo/cidades-serie?${qs.toString()}`, { signal });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as CidadesSerieResponse;
      if (data.rows.length === 0) {
        clearChart("chart-cmp-cidades");
        renderEmptyState(stateEl, "Sem dados para os municípios escolhidos no período.");
        return;
      }
      renderAll(cities, data.rows);
    } catch (err) {
      if (isAbortError(err) || !req.isCurrent()) return;
      renderErrorState(stateEl, "Não foi possível carregar a comparação entre municípios.", () => void loadCidades());
    } finally {
      req.finish();
    }
  };

  csvBtn?.addEventListener("click", () => {
    const unit = METRIC_UNIT[metric] ?? "°C";
    downloadCSV(
      ["Data", ...lastCities.map((c) => `${c} (${unit})`)],
      lastDates.map((d) => [formatarDataISO(d), ...lastCities.map((c) => lastByCity.get(c)?.get(d) ?? null)]),
      `weather-analytics-comparar-${metric}-${days}d.csv`,
    );
  });

  const initSelects = async () => {
    mainEl?.setAttribute("aria-busy", "true");
    try {
      const [metaRes, cidadesRes] = await Promise.all([
        fetch("/api/v1/ref/daily-meta"),
        fetch("/api/v1/ref/cidades"),
      ]);
      if (metaRes.ok) {
        const m = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("cmp-caption", m.max_date);
      } else {
        const cap = document.getElementById("cmp-caption");
        if (cap) cap.textContent = "Dados diários fechados";
      }
      if (!cidadesRes.ok) throw new Error(`HTTP ${cidadesRes.status}`);
      const cidades = (await cidadesRes.json()) as string[];

      const fill = (el: HTMLSelectElement | null, keepFirst = false) => {
        if (!el) return;
        if (!keepFirst) el.replaceChildren();
        for (const v of cidades) {
          const opt = document.createElement("option");
          opt.value = v;
          opt.textContent = v;
          el.appendChild(opt);
        }
      };
      fill(selA);
      fill(selB);
      fill(selC, true);

      if (cidades.length === 0) {
        renderEmptyState(stateEl, "Nenhum município disponível para comparação.");
        mainEl?.removeAttribute("aria-busy");
        return;
      }

      const defA = initParams.get("a") || "Florianópolis";
      const defB = initParams.get("b") || "Chapecó";
      const defC = initParams.get("c") || "São Joaquim";
      if (selA && cidades.includes(defA)) selA.value = defA;
      if (selB && cidades.includes(defB)) selB.value = defB;
      if (selC && cidades.includes(defC)) selC.value = defC;

      await loadCidades();
    } catch {
      const cap = document.getElementById("cmp-caption");
      if (cap) cap.textContent = "Dados diários fechados";
      for (const el of [selA, selB]) {
        if (el) {
          el.replaceChildren();
          const opt = document.createElement("option");
          opt.value = "";
          opt.textContent = "Indisponível";
          el.appendChild(opt);
        }
      }
      renderErrorState(stateEl, "Não foi possível carregar a lista de municípios.", () => void initSelects());
      mainEl?.removeAttribute("aria-busy");
    }
  };

  void initSelects();

  selA?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selB?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selC?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selMetric?.addEventListener("change", () => { metric = selMetric.value; syncURL(); void loadCidades(); });

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [7, 30, 90].includes(d) ? d : 30;
    metric = params.get("metric") || "temp_max";
    if (selMetric) selMetric.value = metric;
    periodCtrl.setValue(days);
    void loadCidades();
  });

  onThemeChange(() => {
    if (lastCities.length >= 2) void loadCidades();
  });
}
