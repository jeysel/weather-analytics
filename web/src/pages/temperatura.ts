// Página Temperatura — mapa, recordes 30d, rankings, tendência com destaque, desvio 30d e altitude (spec 043).

import { attachChartA11y, clearChart, setChartOption } from "../charts";
import { renderMetricStrip } from "../components/metric-comparison";
import { setPageMetaDate } from "../components/page-header";
import { mountPeriodControl } from "../components/period-control";
import { renderSCMap, type MapPiece } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { fmt1, fmtInt, fmtSigned, formatarDataISO, formatarDiaMesISO, slugifyCity } from "../format";
import { DIVERGING_SCALE, HEAT_SCALE } from "../labels";
import { onThemeChange } from "../theme";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface RankingItem {
  city_name: string;
  mesoregion: string | null;
  media: number | null;
}
interface RankingsResponse {
  quentes: RankingItem[];
  frios: RankingItem[];
}
interface TendenciaRow {
  date: string;
  mesoregion: string | null;
  temp_avg: number | null;
}
interface AnomaliaRow {
  date: string;
  mesoregion: string | null;
  anomaly: number | null;
}
interface MapaRow {
  city_name: string;
  mesoregion: string | null;
  altitude_m: number | null;
  temp_avg: number | null;
  temp_max: number | null;
  temp_min: number | null;
}
interface ExtremoRow {
  indicador: string;
  valor: number | null;
  city_name: string | null;
  date: string | null;
}

type TempMapMetric = "temp_max" | "temp_avg" | "temp_min";

function tempMapPieces(metric: TempMapMetric): MapPiece[] {
  if (metric === "temp_min") {
    return [
      { lt: 10, label: "menos de 10", color: "#10405F" },
      { gte: 10, lt: 14, label: "10 a 14", color: "#33779F" },
      { gte: 14, lt: 18, label: "14 a 18", color: "#74A9C9" },
      { gte: 18, lt: 22, label: "18 a 22", color: "#B4D2E2" },
      { gte: 22, label: "22 ou mais °C", color: "#E3EEF3" },
    ];
  }
  if (metric === "temp_avg") {
    return [
      { lt: 16, label: "menos de 16", color: HEAT_SCALE[0] },
      { gte: 16, lt: 20, label: "16 a 20", color: HEAT_SCALE[1] },
      { gte: 20, lt: 24, label: "20 a 24", color: HEAT_SCALE[2] },
      { gte: 24, lt: 28, label: "24 a 28", color: HEAT_SCALE[3] },
      { gte: 28, label: "28 ou mais °C", color: HEAT_SCALE[4] },
    ];
  }
  return [
    { lt: 20, label: "menos de 20", color: HEAT_SCALE[0] },
    { gte: 20, lt: 25, label: "20 a 25", color: HEAT_SCALE[1] },
    { gte: 25, lt: 30, label: "25 a 30", color: HEAT_SCALE[2] },
    { gte: 30, lt: 35, label: "30 a 35", color: HEAT_SCALE[3] },
    { gte: 35, label: "35 ou mais °C", color: HEAT_SCALE[4] },
  ];
}

export function initTemperatura(): void {
  const mesoSelect = document.getElementById("temp-meso") as HTMLSelectElement | null;
  const stateEl = document.getElementById("temp-state");
  const reqCtrl = createRequestController();

  const initialParams = readUrlParams();
  let days = [7, 30, 90].includes(Number(initialParams.get("days"))) ? Number(initialParams.get("days")) : 30;
  let meso = initialParams.get("meso") ?? "Todas";
  let mapMetric: TempMapMetric = "temp_max";
  let lastMapaRows: MapaRow[] = [];

  const periodCtrl = mountPeriodControl(document.getElementById("temp-periodo"), {
    options: [7, 30, 90],
    initial: days,
    onChange: (d) => {
      days = d;
      syncUrlParams({ days: String(days), meso: meso === "Todas" ? "" : meso }, "push");
      void loadAll();
    },
  });

  const renderRanking = (chartId: string, emptyId: string, items: RankingItem[], color: string, title: string) => {
    const emptyEl = document.getElementById(emptyId);
    const valid = items.filter((i) => i.media !== null);
    if (valid.length === 0) {
      clearChart(chartId);
      renderEmptyState(emptyEl, "Sem dados no período selecionado.");
      return;
    }
    clearState(emptyEl);
    const ordered = [...valid].reverse();
    const chart = setChartOption(chartId, {
      tooltip: {
        trigger: "axis",
        axisPointer: { type: "shadow" },
        formatter: (params: { dataIndex: number }[]) => {
          const r = ordered[params[0]?.dataIndex ?? -1];
          if (!r) return "";
          return `<strong>${r.city_name}</strong> (${r.mesoregion ?? "SC"})<br/>${fmt1(r.media)} °C`;
        },
      },
      grid: { left: 12, right: 48, top: 12, bottom: 28, containLabel: true },
      xAxis: {
        type: "value",
        axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}°` },
      },
      yAxis: { type: "category", data: ordered.map((r) => r.city_name) },
      series: [
        {
          type: "bar",
          data: ordered.map((r) => r.media),
          itemStyle: { color },
          label: {
            show: true,
            position: "right",
            formatter: (p: { value: number }) => `${fmt1(p.value)} °C`,
          },
        },
      ],
    });
    if (chart !== null) {
      chart.off("click");
      chart.on("click", (p: { name?: string }) => {
        if (p.name) window.location.href = `/cidades/${slugifyCity(p.name)}`;
      });
    }
    attachChartA11y(
      chartId,
      title,
      ["Município", "Macrorregião", "Temperatura (°C)"],
      valid.map((r) => [r.city_name, r.mesoregion ?? "—", fmt1(r.media)]),
    );
  };

  const renderTendencia = (rows: TendenciaRow[], highlightMeso: string) => {
    if (rows.length === 0) {
      clearChart("chart-tendencia");
      return;
    }
    const isDark = document.documentElement.dataset.theme === "dark";
    const dates = [...new Set(rows.map((r) => r.date))].sort();
    const mesos = [...new Set(rows.map((r) => r.mesoregion).filter((m): m is string => m !== null))].sort();
    const focusMeso = highlightMeso !== "Todas" && mesos.includes(highlightMeso) ? highlightMeso : (mesos[0] ?? "");

    const sub = document.getElementById("temp-tendencia-sub");
    if (sub !== null && focusMeso !== "") {
      sub.textContent = `Em destaque: ${focusMeso}. As demais macrorregiões aparecem em cinza para comparação.`;
    }

    const byMeso = new Map<string, Map<string, number | null>>();
    for (const r of rows) {
      if (!r.mesoregion) continue;
      let m = byMeso.get(r.mesoregion);
      if (!m) {
        m = new Map();
        byMeso.set(r.mesoregion, m);
      }
      m.set(r.date, r.temp_avg);
    }

    const highlightColor = isDark ? "#F0805F" : "#A8321C";
    const mutedColor = isDark ? "#394E49" : "#CBD6D3";
    const lastIdx = dates.length - 1;

    const isMobile = window.innerWidth <= 720;
    setChartOption("chart-tendencia", {
      tooltip: {
        trigger: "axis",
        formatter: (params: { seriesName: string; value: number | null; axisValue: string }[]) => {
          const head = `<strong>${params[0]?.axisValue ?? ""}</strong>`;
          const sorted = [...params].sort((a, b) => (b.value ?? -999) - (a.value ?? -999));
          return [
            head,
            ...sorted.map((p) =>
              p.seriesName === focusMeso
                ? `<strong>${p.seriesName}: ${fmt1(p.value)}\u00A0°C</strong>`
                : `${p.seriesName}: ${fmt1(p.value)}\u00A0°C`,
            ),
          ].join("<br/>");
        },
      },
      grid: { left: 48, right: isMobile ? 20 : 228, top: 18, bottom: 32 },
      xAxis: { type: "category", data: dates.map(formatarDiaMesISO), boundaryGap: false },
      yAxis: {
        type: "value",
        scale: true,
        axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}\u00A0°C` },
      },
      series: mesos.map((m) => {
        const isFocus = m === focusMeso;
        return {
          name: m,
          type: "line",
          showSymbol: false,
          z: isFocus ? 10 : 2,
          lineStyle: { color: isFocus ? highlightColor : mutedColor, width: isFocus ? 3 : 1.4 },
          itemStyle: { color: isFocus ? highlightColor : mutedColor },
          endLabel: isFocus && !isMobile
            ? { show: true, formatter: m, color: highlightColor, fontWeight: 700, distance: 8 }
            : { show: false },
          data: dates.map((dt) => byMeso.get(m)?.get(dt) ?? null),
        };
      }),
    });

    attachChartA11y(
      "chart-tendencia",
      `Tendência diária de temperatura média por macrorregião com destaque para ${focusMeso}.`,
      ["Data", `${focusMeso} (°C)`],
      dates.map((dt) => [formatarDataISO(dt), fmt1(byMeso.get(focusMeso)?.get(dt) ?? null)]),
    );
    void lastIdx;
  };

  const renderDesvio = (rows: AnomaliaRow[]) => {
    if (rows.length === 0) {
      clearChart("chart-desvio");
      return;
    }
    const allDates = [...new Set(rows.map((r) => r.date))].sort();
    // No celular, mostra os últimos 10 dias para manter legibilidade sem ocultar o dado.
    const isMobile = window.innerWidth <= 720;
    const dates = isMobile && allDates.length > 10 ? allDates.slice(-10) : allDates;
    const sub = document.getElementById("temp-desvio-sub");
    if (sub !== null) {
      sub.textContent = isMobile && allDates.length > 10
        ? "Exibindo os últimos 10 dias fechados para leitura confortável na tela menor. Azul = abaixo; vermelho = acima."
        : "Diferença em °C da temperatura média diária frente à média dos 30 dias anteriores. Azul = abaixo; vermelho = acima.";
    }

    const mesos = [...new Set(rows.map((r) => r.mesoregion).filter((m): m is string => m !== null))].sort();
    const dateIdx = new Map(dates.map((d, i) => [d, i]));
    const mesoIdx = new Map(mesos.map((m, i) => [m, i]));

    const points: [number, number, number][] = [];
    let maxAbs = 2;
    for (const r of rows) {
      if (!r.mesoregion || r.anomaly === null) continue;
      const xi = dateIdx.get(r.date);
      const yi = mesoIdx.get(r.mesoregion);
      if (xi === undefined || yi === undefined) continue;
      points.push([xi, yi, r.anomaly]);
      maxAbs = Math.max(maxAbs, Math.abs(r.anomaly));
    }
    const bound = Math.ceil(maxAbs);

    setChartOption("chart-desvio", {
      tooltip: {
        position: "top",
        formatter: (p: { value: [number, number, number] }) =>
          `<strong>${mesos[p.value[1]] ?? ""}</strong><br/>${formatarDataISO(dates[p.value[0]])}: ${fmtSigned(p.value[2])} °C`,
      },
      grid: { left: 12, right: 20, top: 12, bottom: 56, containLabel: true },
      xAxis: { type: "category", data: dates.map(formatarDiaMesISO) },
      yAxis: { type: "category", data: mesos },
      visualMap: {
        min: -bound,
        max: bound,
        calculable: false,
        orient: "horizontal",
        left: "center",
        bottom: 0,
        text: [`+${bound}\u00A0°C`, `−${bound}\u00A0°C`],
        inRange: { color: [...DIVERGING_SCALE] },
        formatter: (v: number) => `${fmtSigned(v)}\u00A0°C`,
      },
      series: [{ type: "heatmap", data: points }],
    });

    attachChartA11y(
      "chart-desvio",
      "Desvio da temperatura média diária em relação à média móvel de 30 dias por macrorregião.",
      ["Macrorregião", "Último dia", "Desvio (°C)"],
      mesos.map((m) => {
        const lastDate = dates[dates.length - 1];
        const row = rows.find((r) => r.mesoregion === m && r.date === lastDate);
        return [m, formatarDataISO(lastDate), fmtSigned(row?.anomaly)];
      }),
    );
  };

  const renderAltitude = (rows: MapaRow[]) => {
    const valid = rows.filter((r) => r.altitude_m !== null && r.temp_avg !== null);
    if (valid.length === 0) {
      clearChart("chart-altitude");
      return;
    }
    const low = valid.filter((r) => (r.altitude_m ?? 0) < 300);
    const high = valid.filter((r) => (r.altitude_m ?? 0) >= 800);
    const avgOf = (arr: MapaRow[]) =>
      arr.length > 0 ? arr.reduce((s, r) => s + (r.temp_avg ?? 0), 0) / arr.length : null;
    const avgLow = avgOf(low);
    const avgHigh = avgOf(high);
    const leitura = document.getElementById("temp-altitude-leitura");
    if (leitura !== null && avgLow !== null && avgHigh !== null) {
      leitura.textContent =
        `Municípios abaixo de 300 m tiveram média de ${fmt1(avgLow)} °C, contra ${fmt1(avgHigh)} °C acima de 800 m ` +
        `(${fmt1(avgLow - avgHigh)} °C de diferença).`;
    }

    const isDark = document.documentElement.dataset.theme === "dark";
    const chart = setChartOption("chart-altitude", {
      tooltip: {
        formatter: (p: { data: { name: string; value: [number, number]; meso: string } }) =>
          `<strong>${p.data.name}</strong> (${p.data.meso})<br/>Altitude: ${fmtInt(p.data.value[0])} m<br/>Média: ${fmt1(p.data.value[1])} °C`,
      },
      grid: { left: 56, right: 24, top: 18, bottom: 44 },
      xAxis: {
        type: "value",
        name: "Altitude (m)",
        nameLocation: "middle",
        nameGap: 28,
        axisLabel: { formatter: (v: number) => fmtInt(v) },
      },
      yAxis: {
        type: "value",
        scale: true,
        name: "Temp. média (°C)",
        axisLabel: { formatter: (v: number) => fmt1(v).replace(",0", "") },
      },
      series: [
        {
          type: "scatter",
          symbolSize: 8,
          itemStyle: { color: isDark ? "#F0805F" : "#A8321C", opacity: 0.72 },
          data: valid.map((r) => ({
            name: r.city_name,
            meso: r.mesoregion ?? "SC",
            value: [r.altitude_m as number, r.temp_avg as number],
          })),
        },
      ],
    });
    if (chart !== null) {
      chart.off("click");
      chart.on("click", (p: { name?: string }) => {
        if (p.name) window.location.href = `/cidades/${slugifyCity(p.name)}`;
      });
    }
    attachChartA11y(
      "chart-altitude",
      "Dispersão entre altitude em metros e temperatura média em graus Celsius nos municípios.",
      ["Município", "Altitude (m)", "Temp. média (°C)"],
      [...valid]
        .sort((a, b) => (b.altitude_m ?? 0) - (a.altitude_m ?? 0))
        .slice(0, 15)
        .map((r) => [r.city_name, fmtInt(r.altitude_m), fmt1(r.temp_avg)]),
    );
  };

  const redrawMap = () => {
    void renderSCMap({
      chartId: "temp-mapa",
      legendId: "temp-mapa-legenda",
      unit: "°C",
      pieces: tempMapPieces(mapMetric),
      ariaLabel: "Mapa de temperatura dos municípios de Santa Catarina",
      data: lastMapaRows.map((r) => ({
        name: r.city_name,
        value: r[mapMetric],
        extra: r.mesoregion ?? undefined,
      })),
    });
  };

  const loadAll = async () => {
    const signal = reqCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    const mesoQS = meso !== "Todas" ? `&meso=${encodeURIComponent(meso)}` : "";

    try {
      const [metaRes, rankRes, tendRes, anomRes, mapaRes, extRes] = await Promise.all([
        fetch("/api/v1/ref/daily-meta", { signal }),
        fetch(`/api/v1/temperatura/rankings?days=${days}${mesoQS}`, { signal }),
        fetch(`/api/v1/temperatura/tendencia-mesorregiao?days=${days}`, { signal }),
        fetch(`/api/v1/temperatura/anomalia?days=${days}`, { signal }),
        fetch(`/api/v1/temperatura/mapa?days=${days}`, { signal }),
        fetch(`/api/v1/relatorio-extremos/dados?dias=30${mesoQS}`, { signal }),
      ]);
      if (!rankRes.ok || !mapaRes.ok) throw new Error("Falha ao consultar API");

      clearState(stateEl);
      if (metaRes.ok) {
        const meta = (await metaRes.json()) as { max_date: string | null };
        setPageMetaDate("temp-caption", meta.max_date);
      }

      if (extRes.ok) {
        const ext = (await extRes.json()) as { rows: ExtremoRow[] };
        const thermal = ext.rows.filter((r) =>
          r.indicador.includes("temperatura") || r.indicador.includes("amplitude"),
        );
        const container = document.getElementById("temp-recordes");
        if (container !== null) {
          renderMetricStrip(
            container,
            thermal.map((r) => ({
              label: r.indicador.replace(" (°C)", ""),
              value: `${fmt1(r.valor)} °C`,
              subtext: r.city_name ? `${r.city_name} · ${formatarDataISO(r.date)}` : "—",
            })),
          );
          // Transforma o nome da cidade no subtext em link para /cidades/{slug}
          thermal.forEach((r, idx) => {
            if (!r.city_name) return;
            const sub = container.querySelectorAll(".kpi-item__sub")[idx];
            if (sub) {
              sub.replaceChildren();
              const a = document.createElement("a");
              a.href = `/cidades/${slugifyCity(r.city_name)}`;
              a.textContent = r.city_name;
              sub.appendChild(a);
              sub.appendChild(document.createTextNode(` · ${formatarDataISO(r.date)}`));
            }
          });
        }
      }

      const ranks = (await rankRes.json()) as RankingsResponse;
      const isDark = document.documentElement.dataset.theme === "dark";
      renderRanking("chart-quentes", "msg-quentes-vazio", ranks.quentes, isDark ? "#F0805F" : "#A8321C", "Maiores máximas médias");
      renderRanking("chart-frios", "msg-frios-vazio", ranks.frios, isDark ? "#7DB8DE" : "#1B5F92", "Menores mínimas médias");

      if (tendRes.ok) {
        const tend = (await tendRes.json()) as { rows: TendenciaRow[] };
        renderTendencia(tend.rows, meso);
      }
      if (anomRes.ok) {
        const anom = (await anomRes.json()) as { rows: AnomaliaRow[] };
        renderDesvio(anom.rows);
      }
      const mapa = (await mapaRes.json()) as { rows: MapaRow[] };
      lastMapaRows = mapa.rows;
      redrawMap();
      renderAltitude(mapa.rows);
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os dados de temperatura.", () => void loadAll());
    }
  };

  // Popula select de macrorregiões
  void fetch("/api/v1/ref/mesorregioes")
    .then((r) => (r.ok ? r.json() : []))
    .then((mesos: string[]) => {
      if (mesoSelect === null) return;
      for (const m of mesos) {
        const opt = document.createElement("option");
        opt.value = m;
        opt.textContent = m;
        mesoSelect.appendChild(opt);
      }
      if ([...mesoSelect.options].some((o) => o.value === meso)) {
        mesoSelect.value = meso;
      }
    });

  mesoSelect?.addEventListener("change", () => {
    meso = mesoSelect.value;
    syncUrlParams({ days: String(days), meso: meso === "Todas" ? "" : meso }, "push");
    void loadAll();
  });

  const mapTabs = document.querySelectorAll<HTMLButtonElement>("#temp-map-tabs .tab-btn");
  for (const btn of mapTabs) {
    btn.addEventListener("click", () => {
      const m = btn.dataset.metric as TempMapMetric | undefined;
      if (!m) return;
      mapMetric = m;
      for (const b of mapTabs) b.setAttribute("aria-pressed", String(b === btn));
      redrawMap();
    });
  }

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [7, 30, 90].includes(d) ? d : 30;
    meso = params.get("meso") ?? "Todas";
    periodCtrl.setValue(days);
    if (mesoSelect !== null) mesoSelect.value = meso;
    void loadAll();
  });

  onThemeChange(() => {
    if (lastMapaRows.length > 0) redrawMap();
  });

  void loadAll();
}
