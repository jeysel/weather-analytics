// Página Comparar (/comparativo) — 3 cidades nas cores A/B/C com rótulo direto, Quando choveu e Dia vs 30d (spec 043).

import { attachChartA11y, clearChart, setChartOption } from "../charts";
import { renderMetricStrip } from "../components/metric-comparison";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { renderTable } from "../components/table";
import { initTabs } from "../components/tabs";
import { fmt1, fmtSigned, formatarDataISO, formatarDiaMesISO, slugifyCity } from "../format";
import { RAIN_SCALE } from "../labels";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface SerieRow {
  date: string;
  city_name: string;
  valor: number | null;
}
interface ResumoCidade {
  city_name: string;
  min: number | null;
  max: number | null;
  mean: number | null;
}
interface ChuvaRow {
  date: string;
  city_name: string;
  precipitation_mm: number | null;
}
interface DiaVsHistResponse {
  atual: { hour: number; temp: number | null; humidity: number | null }[];
  historico: { hour: number; avg_temp: number | null; avg_humidity: number | null }[];
  desvio: { medio: number | null; maximo: number | null; minimo: number | null } | null;
}

export function initComparativo(): void {
  const selA = document.getElementById("cmp-a") as HTMLSelectElement | null;
  const selB = document.getElementById("cmp-b") as HTMLSelectElement | null;
  const selC = document.getElementById("cmp-c") as HTMLSelectElement | null;
  const selMetric = document.getElementById("cmp-metrica") as HTMLSelectElement | null;
  const selMeso = document.getElementById("cmp-meso") as HTMLSelectElement | null;
  const selDiaCity = document.getElementById("cmp-dia-cidade") as HTMLSelectElement | null;
  const selDiaDate = document.getElementById("cmp-dia-data") as HTMLSelectElement | null;

  const ctrlCidades = createRequestController();
  const ctrlChuva = createRequestController();
  const ctrlDia = createRequestController();

  const initParams = readUrlParams();
  let activeTab = initParams.get("aba") || "cidades";
  let daysCidades = [7, 30, 90].includes(Number(initParams.get("days"))) ? Number(initParams.get("days")) : 30;
  let daysChuva = [14, 30, 60].includes(Number(initParams.get("chuva_days"))) ? Number(initParams.get("chuva_days")) : 30;
  let metric = initParams.get("metric") || "temp_max";
  if (selMetric) selMetric.value = metric;

  const syncURL = () => {
    syncUrlParams(
      {
        aba: activeTab === "cidades" ? "" : activeTab,
        a: selA?.value || "",
        b: selB?.value || "",
        c: selC?.value || "",
        metric: metric === "temp_max" ? "" : metric,
        days: String(daysCidades),
      },
      "push",
    );
  };

  const tabs = initTabs(document, (name) => {
    activeTab = name;
    syncURL();
    window.dispatchEvent(new Event("resize"));
    if (name === "chuva") void loadChuva();
    if (name === "dia") void loadDia();
  });

  const periodCidades = mountPeriodControl(document.getElementById("cmp-periodo"), {
    options: [7, 30, 90],
    initial: daysCidades,
    onChange: (d) => {
      daysCidades = d;
      syncURL();
      void loadCidades();
    },
  });

  mountPeriodControl(document.getElementById("cmp-chuva-periodo"), {
    options: [14, 30, 60],
    initial: daysChuva,
    onChange: (d) => {
      daysChuva = d;
      void loadChuva();
    },
  });

  const loadCidades = async () => {
    if (!selA || !selB) return;
    const stateEl = document.getElementById("cmp-cidades-state");
    const cities = [selA.value, selB.value, selC?.value ?? ""].filter(Boolean);
    const unique = [...new Set(cities)];
    if (unique.length < 2) {
      renderEmptyState(stateEl, "Escolha pelo menos dois municípios diferentes para comparar.");
      return;
    }

    const signal = ctrlCidades.nextSignal();
    renderSkeleton(stateEl, 2, false);
    const qs = new URLSearchParams({ metric, days: String(daysCidades) });
    for (const c of unique) qs.append("cities", c);

    try {
      const res = await fetch(`/api/v1/comparativo/cidades-serie?${qs.toString()}`, { signal });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as { rows: SerieRow[]; resumo: ResumoCidade[] };
      if (data.rows.length === 0) {
        clearChart("chart-cmp-cidades");
        renderEmptyState(stateEl, "Sem registros para os municípios selecionados.");
        return;
      }

      const isDark = document.documentElement.dataset.theme === "dark";
      const colors = isDark ? ["#F0805F", "#7DB8DE", "#D9B44A"] : ["#A8321C", "#1B5F92", "#7A5C00"];
      const unit = metric === "precip" ? "mm" : "°C";
      const dates = [...new Set(data.rows.map((r) => r.date))].sort();
      const byCity = new Map<string, Map<string, number | null>>();
      for (const r of data.rows) {
        let m = byCity.get(r.city_name);
        if (!m) {
          m = new Map();
          byCity.set(r.city_name, m);
        }
        m.set(r.date, r.valor);
      }

      setChartOption("chart-cmp-cidades", {
        tooltip: {
          trigger: "axis",
          formatter: (params: { seriesName: string; value: number | null; axisValue: string }[]) => {
            const head = `<strong>${params[0]?.axisValue ?? ""}</strong>`;
            return [head, ...params.map((p) => `${p.seriesName}: ${fmt1(p.value)} ${unit}`)].join("<br/>");
          },
        },
        grid: { left: 48, right: 120, top: 18, bottom: 32 },
        xAxis: { type: "category", data: dates.map(formatarDiaMesISO), boundaryGap: false },
        yAxis: {
          type: "value",
          scale: metric !== "precip",
          min: metric === "precip" ? 0 : undefined,
          axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} ${unit}` },
        },
        series: unique.map((c, idx) => ({
          name: c,
          type: metric === "precip" ? "bar" : "line",
          showSymbol: false,
          lineStyle: { width: 2.5, color: colors[idx % 3] },
          itemStyle: { color: colors[idx % 3] },
          endLabel: metric !== "precip"
            ? { show: true, formatter: c, color: colors[idx % 3], fontWeight: 700, distance: 8 }
            : undefined,
          data: dates.map((d) => byCity.get(c)?.get(d) ?? null),
        })),
      });

      attachChartA11y(
        "chart-cmp-cidades",
        `Comparação entre ${unique.join(", ")}.`,
        ["Município", `Mínimo (${unit})`, `Média (${unit})`, `Máximo (${unit})`],
        data.resumo.map((r) => [r.city_name, fmt1(r.min), fmt1(r.mean), fmt1(r.max)]),
      );

      const tbl = document.getElementById("tabela-cmp-resumo") as HTMLTableElement | null;
      if (tbl) {
        renderTable(
          tbl,
          data.resumo.map((r) => ({
            cells: [
              { text: r.city_name, href: `/cidades/${slugifyCity(r.city_name)}` },
              `${fmt1(r.min)} ${unit}`,
              `${fmt1(r.mean)} ${unit}`,
              `${fmt1(r.max)} ${unit}`,
            ],
          })),
        );
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar a comparação entre municípios.", () => void loadCidades());
    }
  };

  const loadChuva = async () => {
    if (!selMeso || !selMeso.value) return;
    const stateEl = document.getElementById("cmp-chuva-state");
    const signal = ctrlChuva.nextSignal();
    renderSkeleton(stateEl, 2, false);
    try {
      const res = await fetch(
        `/api/v1/comparativo/chuva-heatmap?meso=${encodeURIComponent(selMeso.value)}&days=${daysChuva}`,
        { signal },
      );
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as { rows: ChuvaRow[] };
      if (data.rows.length === 0) {
        clearChart("chart-cmp-chuva");
        renderEmptyState(stateEl, "Sem dados de precipitação para esta macrorregião.");
        return;
      }

      const allDates = [...new Set(data.rows.map((r) => r.date))].sort();
      const isMobile = window.innerWidth <= 720;
      const dates = isMobile && allDates.length > 10 ? allDates.slice(-10) : allDates;
      const sub = document.getElementById("cmp-chuva-sub");
      if (sub) {
        sub.textContent = isMobile && allDates.length > 10
          ? "Exibindo os últimos 10 dias fechados para leitura confortável na tela menor."
          : "Precipitação diária acumulada por município, em mm.";
      }

      const cities = [...new Set(data.rows.map((r) => r.city_name))].sort();
      const dIdx = new Map(dates.map((d, i) => [d, i]));
      const cIdx = new Map(cities.map((c, i) => [c, i]));
      const pts: [number, number, number][] = [];
      let maxVal = 10;
      for (const r of data.rows) {
        const xi = dIdx.get(r.date);
        const yi = cIdx.get(r.city_name);
        if (xi === undefined || yi === undefined || r.precipitation_mm === null) continue;
        pts.push([xi, yi, r.precipitation_mm]);
        maxVal = Math.max(maxVal, r.precipitation_mm);
      }

      const container = document.getElementById("chart-cmp-chuva");
      if (container) container.style.height = `${Math.max(360, cities.length * 20 + 80)}px`;

      const chart = setChartOption("chart-cmp-chuva", {
        tooltip: {
          position: "top",
          formatter: (p: { value: [number, number, number] }) =>
            `<strong>${cities[p.value[1]] ?? ""}</strong><br/>${formatarDataISO(dates[p.value[0]])}: ${fmt1(p.value[2])} mm`,
        },
        grid: { left: 12, right: 20, top: 12, bottom: 56, containLabel: true },
        xAxis: { type: "category", data: dates.map(formatarDiaMesISO) },
        yAxis: { type: "category", data: cities },
        visualMap: {
          min: 0,
          max: Math.ceil(maxVal),
          orient: "horizontal",
          left: "center",
          bottom: 0,
          text: [`${Math.ceil(maxVal)}\u00A0mm`, "0\u00A0mm"],
          inRange: { color: [...RAIN_SCALE] },
          formatter: (v: number) => `${fmt1(v)}\u00A0mm`,
        },
        series: [{ type: "heatmap", data: pts }],
      });
      attachChartA11y(
        "chart-cmp-chuva",
        `Precipitação diária acumulada em ${selMeso.value}.`,
        ["Município", "Último dia", "Chuva (mm)"],
        cities.map((c) => {
          const lastDate = dates[dates.length - 1];
          const row = data.rows.find((r) => r.city_name === c && r.date === lastDate);
          return [c, formatarDataISO(lastDate), fmt1(row?.precipitation_mm)];
        }),
      );
      if (chart) {
        chart.resize();
        chart.off("click");
        chart.on("click", (p: { value?: unknown }) => {
          if (Array.isArray(p.value)) {
            const c = cities[Number(p.value[1])];
            if (c) window.location.href = `/cidades/${slugifyCity(c)}`;
          }
        });
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar o mapa de calor de chuva.", () => void loadChuva());
    }
  };

  const loadDatesForCity = async (city: string) => {
    if (!selDiaDate || !city) return;
    const res = await fetch(`/api/v1/comparativo/datas-disponiveis?city=${encodeURIComponent(city)}`);
    if (!res.ok) return;
    const data = (await res.json()) as { dates: string[] };
    selDiaDate.replaceChildren();
    for (const d of data.dates) {
      const opt = document.createElement("option");
      opt.value = d;
      opt.textContent = formatarDataISO(d);
      selDiaDate.appendChild(opt);
    }
    if (activeTab === "dia") void loadDia();
  };

  const loadDia = async () => {
    if (!selDiaCity?.value || !selDiaDate?.value) return;
    const stateEl = document.getElementById("cmp-dia-state");
    const signal = ctrlDia.nextSignal();
    renderSkeleton(stateEl, 2, false);
    try {
      const res = await fetch(
        `/api/v1/comparativo/dia-vs-historico?city=${encodeURIComponent(selDiaCity.value)}&date=${encodeURIComponent(selDiaDate.value)}`,
        { signal },
      );
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as DiaVsHistResponse;
      if (data.atual.length === 0) {
        clearChart("chart-cmp-dia");
        renderEmptyState(stateEl, "Sem dados horários para o dia selecionado.");
        return;
      }

      if (data.desvio) {
        renderMetricStrip(document.getElementById("cmp-dia-kpis"), [
          { label: "Desvio médio do dia", value: `${fmtSigned(data.desvio.medio)} °C` },
          { label: "Maior desvio positivo", value: `${fmtSigned(data.desvio.maximo)} °C` },
          { label: "Maior desvio negativo", value: `${fmtSigned(data.desvio.minimo)} °C` },
        ]);
      }

      const isDark = document.documentElement.dataset.theme === "dark";
      const horas = Array.from({ length: 24 }, (_, h) => `${String(h).padStart(2, "0")}h`);
      const atualMap = new Map(data.atual.map((r) => [r.hour, r.temp]));
      const histMap = new Map(data.historico.map((r) => [r.hour, r.avg_temp]));

      setChartOption("chart-cmp-dia", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const h = p[0]?.dataIndex ?? 0;
            return `<strong>${String(h).padStart(2, "0")}h (hora local)</strong><br/>Dia escolhido: ${fmt1(atualMap.get(h))} °C<br/>Média 30 dias anteriores: ${fmt1(histMap.get(h))} °C`;
          },
        },
        legend: { top: 0 },
        grid: { left: 48, right: 20, top: 34, bottom: 32 },
        xAxis: { type: "category", data: horas, boundaryGap: false },
        yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} °C` } },
        series: [
          {
            name: formatarDataISO(selDiaDate.value),
            type: "line",
            lineStyle: { width: 3, color: isDark ? "#F0805F" : "#A8321C" },
            itemStyle: { color: isDark ? "#F0805F" : "#A8321C" },
            data: horas.map((_, h) => atualMap.get(h) ?? null),
          },
          {
            name: "Média dos 30 dias anteriores",
            type: "line",
            symbol: "none",
            lineStyle: { width: 1.8, type: "dashed", color: isDark ? "#8FA39E" : "#5F736E" },
            itemStyle: { color: isDark ? "#8FA39E" : "#5F736E" },
            data: horas.map((_, h) => histMap.get(h) ?? null),
          },
        ],
      });
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar a comparação do dia.", () => void loadDia());
    }
  };

  void (async () => {
    renderSkeleton(document.getElementById("cmp-cidades-state"), 2, false);
    const [metaRes, cidadesRes, mesosRes] = await Promise.all([
      fetch("/api/v1/ref/daily-meta"),
      fetch("/api/v1/ref/cidades"),
      fetch("/api/v1/ref/mesorregioes"),
    ]);
    if (metaRes.ok) {
      const m = (await metaRes.json()) as { max_date: string | null };
      setPageMetaDate("cmp-caption", m.max_date);
    }
    const cidades: string[] = cidadesRes.ok ? ((await cidadesRes.json()) as string[]) : [];
    const mesos: string[] = mesosRes.ok ? ((await mesosRes.json()) as string[]) : [];

    const fill = (el: HTMLSelectElement | null, list: string[], keepFirst = false) => {
      if (!el) return;
      if (!keepFirst) el.replaceChildren();
      for (const v of list) {
        const opt = document.createElement("option");
        opt.value = v;
        opt.textContent = v;
        el.appendChild(opt);
      }
    };

    fill(selA, cidades);
    fill(selB, cidades);
    fill(selC, cidades, true);
    fill(selDiaCity, cidades);
    fill(selMeso, mesos);

    const defA = initParams.get("a") || "Florianópolis";
    const defB = initParams.get("b") || "Chapecó";
    const defC = initParams.get("c") || "São Joaquim";
    if (selA && cidades.includes(defA)) selA.value = defA;
    if (selB && cidades.includes(defB)) selB.value = defB;
    if (selC && cidades.includes(defC)) selC.value = defC;
    if (selDiaCity && cidades.includes(defA)) selDiaCity.value = defA;

    tabs.select(activeTab, false);
    void loadCidades();
    if (selDiaCity?.value) void loadDatesForCity(selDiaCity.value);
    if (activeTab === "chuva") void loadChuva();
  })();

  selA?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selB?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selC?.addEventListener("change", () => { syncURL(); void loadCidades(); });
  selMetric?.addEventListener("change", () => { metric = selMetric.value; syncURL(); void loadCidades(); });
  selMeso?.addEventListener("change", () => void loadChuva());
  selDiaCity?.addEventListener("change", () => void loadDatesForCity(selDiaCity.value));
  selDiaDate?.addEventListener("change", () => void loadDia());

  onUrlPop((params) => {
    activeTab = params.get("aba") || "cidades";
    daysCidades = [7, 30, 90].includes(Number(params.get("days"))) ? Number(params.get("days")) : 30;
    periodCidades.setValue(daysCidades);
    tabs.select(activeTab, false);
    void loadCidades();
  });
}
