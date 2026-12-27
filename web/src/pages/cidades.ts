// Páginas Municípios (/cidades) e Detalhe do Município (/cidades/{slug}) (spec 043).

import { attachChartA11y, setChartOption } from "../charts";
import { bindCityDatalistSearch } from "../components/city-search";
import { renderMetricStrip } from "../components/metric-comparison";
import { mountPeriodControl } from "../components/period-control";
import { renderSCMap, type MapPiece } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { renderTable } from "../components/table";
import { initTabs } from "../components/tabs";
import {
  fmt1,
  fmtInt,
  fmtSigned,
  formatarDataISO,
  formatarDiaMesISO,
  slugifyCity,
} from "../format";
import { HEAT_SCALE } from "../labels";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface CidadeMeta {
  city_name: string;
  mesoregion: string | null;
  altitude_m: number | null;
}
interface ClimaRow {
  date: string;
  temp_max_c: number | null;
  temp_min_c: number | null;
  temp_avg_c: number | null;
  precipitation_mm: number | null;
  wind_speed_max_kmh: number | null;
  uv_index_max: number | null;
}
interface ClimaResponse {
  resumo: {
    temp_max_mean: number | null;
    temp_min_mean: number | null;
    precip_total: number | null;
    dias_chuva: number;
    dias_total: number;
  } | null;
  rows: ClimaRow[];
}
interface CidadeAlertaRow {
  date: string;
  alert_type_pt: string;
  severity: string;
  severity_pt: string;
  temp_max: number | null;
  anomalia: number | null;
  precip: number | null;
  vento: number | null;
  uv_index_max: number | null;
}
interface HomeResumoLite {
  anos_comparados: number[];
  municipios: {
    nome: string;
    slug: string;
    macrorregiao: string;
    temp_max_media: number | null;
    temp_max_tipica: number | null;
    diferenca_temp_max: number | null;
    temp_max_ultimo_dia: number | null;
    precip_semana: number | null;
  }[];
}

const MAP_PIECES: MapPiece[] = [
  { lt: 20, label: "menos de 20", color: HEAT_SCALE[0] },
  { gte: 20, lt: 25, label: "20 a 25", color: HEAT_SCALE[1] },
  { gte: 25, lt: 30, label: "25 a 30", color: HEAT_SCALE[2] },
  { gte: 30, lt: 35, label: "30 a 35", color: HEAT_SCALE[3] },
  { gte: 35, label: "35 ou mais °C", color: HEAT_SCALE[4] },
];

function initIndex(): void {
  const input = document.getElementById("cidades-busca") as HTMLInputElement | null;
  const dl = document.getElementById("cidades-datalist") as HTMLDataListElement | null;
  const azList = document.getElementById("cidades-az-list");
  const countEl = document.getElementById("cidades-az-count");
  const stateEl = document.getElementById("cidades-state");

  const items = azList ? Array.from(azList.querySelectorAll<HTMLLIElement>("li")) : [];
  const cityNames = items.map((li) => li.textContent?.trim() ?? "").filter(Boolean);

  if (input !== null && dl !== null) {
    bindCityDatalistSearch({
      input,
      datalist: dl,
      cities: cityNames,
      onSelect: (_name, slug) => {
        window.location.href = `/cidades/${slug}`;
      },
    });
    input.addEventListener("input", () => {
      const q = slugifyCity(input.value);
      let visible = 0;
      for (const li of items) {
        const match = q === "" || slugifyCity(li.textContent ?? "").includes(q);
        li.hidden = !match;
        if (match) visible++;
      }
      if (countEl !== null) {
        countEl.textContent = `${fmtInt(visible)} de ${fmtInt(items.length)} municípios exibidos.`;
      }
    });
  }

  const loadMap = async () => {
    renderSkeleton(stateEl, 2, false);
    try {
      const res = await fetch("/api/v1/temperatura/mapa?days=7");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as { rows: { city_name: string; mesoregion: string | null; temp_max: number | null }[] };
      await renderSCMap({
        chartId: "cidades-mapa",
        legendId: "cidades-mapa-legenda",
        unit: "°C",
        pieces: MAP_PIECES,
        ariaLabel: "Mapa clicável dos 295 municípios de Santa Catarina",
        data: data.rows.map((r) => ({ name: r.city_name, value: r.temp_max, extra: r.mesoregion ?? undefined })),
      });
    } catch {
      renderErrorState(stateEl, "Não foi possível carregar o mapa de municípios.", () => void loadMap());
    }
  };

  void loadMap();
}

function initDetail(cityName: string): void {
  const stateEl = document.getElementById("cidade-state");
  const reqCtrl = createRequestController();
  const enc = encodeURIComponent(cityName);

  // Links preenchidos para Comparar, Horário e Relatório
  const lCmp = document.getElementById("link-cidade-comparar") as HTMLAnchorElement | null;
  if (lCmp) lCmp.href = `/comparativo?a=${enc}`;
  const lHor = document.getElementById("link-cidade-horario") as HTMLAnchorElement | null;
  if (lHor) lHor.href = `/horario?city=${enc}`;
  const lRel = document.getElementById("link-cidade-relatorio") as HTMLAnchorElement | null;
  if (lRel) lRel.href = `/relatorio-cidade?cidades=${enc}`;

  const initialParams = readUrlParams();
  let days = [30, 90, 180, 365].includes(Number(initialParams.get("days"))) ? Number(initialParams.get("days")) : 90;

  initTabs(document, () => {
    window.dispatchEvent(new Event("resize"));
  });

  const periodCtrl = mountPeriodControl(document.getElementById("cidade-periodo"), {
    options: [30, 90, 180, 365],
    initial: days,
    onChange: (d) => {
      days = d;
      syncUrlParams({ days: String(days) }, "push");
      void loadSeries();
    },
  });

  const loadHeaderAndWeek = async () => {
    const metaLine = document.getElementById("cidade-meta-linha");
    const kpiHost = document.getElementById("cidade-semana-kpis");
    const parts: string[] = [];

    const [listaRes, homeRes, metaRes] = await Promise.all([
      fetch("/api/v1/cidades/lista").catch(() => null),
      fetch("/api/v1/home/resumo").catch(() => null),
      fetch("/api/v1/ref/daily-meta").catch(() => null),
    ]);

    if (listaRes && listaRes.ok) {
      try {
        const raw = (await listaRes.json()) as CidadeMeta[] | { rows?: CidadeMeta[] };
        const list = Array.isArray(raw) ? raw : (raw.rows ?? []);
        const info = list.find((c) => c.city_name === cityName);
        if (info) {
          if (info.mesoregion) parts.push(info.mesoregion);
          if (info.altitude_m !== null) parts.push(`Altitude: ${fmtInt(info.altitude_m)}\u00A0m`);
        }
      } catch {
        // segue sem metadados adicionais
      }
    }
    if (metaRes && metaRes.ok) {
      try {
        const dm = (await metaRes.json()) as { max_date: string | null };
        if (dm.max_date) parts.push(`Dados fechados até ${formatarDataISO(dm.max_date)}`);
      } catch {
        // ignora erro de parse
      }
    }
    if (metaLine && parts.length > 0) metaLine.textContent = parts.join(" · ");

    if (!homeRes || !homeRes.ok) {
      renderErrorState(kpiHost, "Não foi possível carregar o resumo semanal deste município.", () => {
        void loadHeaderAndWeek();
      });
      return;
    }

    try {
      const home = (await homeRes.json()) as HomeResumoLite;
      const m = home.municipios.find((x) => x.nome === cityName);
      const anosTxt = home.anos_comparados.length >= 3
        ? `${home.anos_comparados[0]} a ${home.anos_comparados[home.anos_comparados.length - 1]}`
        : "";
      if (!m) {
        renderEmptyState(kpiHost, "Sem dados fechados na última semana para este município.");
        return;
      }
      renderMetricStrip(kpiHost, [
        {
          label: "Máxima média da semana",
          value: `${fmt1(m.temp_max_media)}\u00A0°C`,
          delta: m.diferenca_temp_max !== null ? `${fmtSigned(m.diferenca_temp_max)}\u00A0°C` : undefined,
          deltaTone: (m.diferenca_temp_max ?? 0) > 0 ? "hot" : (m.diferenca_temp_max ?? 0) < 0 ? "cold" : "neutral",
          subtext: m.temp_max_tipica !== null && anosTxt
            ? `Típico: ${fmt1(m.temp_max_tipica)}\u00A0°C (${anosTxt})`
            : "Sem histórico suficiente para comparação",
        },
        {
          label: "Máxima no último dia fechado",
          value: `${fmt1(m.temp_max_ultimo_dia)}\u00A0°C`,
        },
        {
          label: "Chuva acumulada na semana",
          value: `${fmt1(m.precip_semana)}\u00A0mm`,
        },
      ]);
    } catch {
      renderErrorState(kpiHost, "Não foi possível ler o resumo semanal deste município.", () => {
        void loadHeaderAndWeek();
      });
    }
  };

  const loadSeries = async () => {
    const signal = reqCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    try {
      const [climaRes, alertasRes] = await Promise.all([
        fetch(`/api/v1/cidades/clima?city=${enc}&days=${days}`, { signal }),
        fetch(`/api/v1/cidades/alertas?city=${enc}&days=${days}`, { signal }),
      ]);
      if (!climaRes.ok) throw new Error(`HTTP ${climaRes.status}`);
      clearState(stateEl);

      const clima = (await climaRes.json()) as ClimaResponse;
      const rows = clima.rows;
      if (rows.length === 0) {
        renderEmptyState(stateEl, "Sem registros diários fechados para este município no período.");
        return;
      }

      const isDark = document.documentElement.dataset.theme === "dark";
      const datas = rows.map((r) => formatarDiaMesISO(r.date));

      // Temperatura
      setChartOption("chart-cidade-temp", {
        tooltip: {
          trigger: "axis",
          formatter: (params: { dataIndex: number }[]) => {
            const r = rows[params[0]?.dataIndex ?? -1];
            if (!r) return "";
            return `<strong>${formatarDataISO(r.date)}</strong><br/>Máxima: ${fmt1(r.temp_max_c)} °C<br/>Média: ${fmt1(r.temp_avg_c)} °C<br/>Mínima: ${fmt1(r.temp_min_c)} °C`;
          },
        },
        legend: { top: 0 },
        grid: { left: 48, right: 20, top: 34, bottom: 32 },
        xAxis: { type: "category", data: datas, boundaryGap: false },
        yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}°` } },
        series: [
          { name: "Máxima", type: "line", showSymbol: false, itemStyle: { color: isDark ? "#F0805F" : "#A8321C" }, data: rows.map((r) => r.temp_max_c) },
          { name: "Média", type: "line", showSymbol: false, itemStyle: { color: isDark ? "#D9B44A" : "#7A5C00" }, data: rows.map((r) => r.temp_avg_c) },
          { name: "Mínima", type: "line", showSymbol: false, itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: rows.map((r) => r.temp_min_c) },
        ],
      });
      attachChartA11y(
        "chart-cidade-temp",
        `Série diária de temperatura em ${cityName} nos últimos ${days} dias.`,
        ["Data", "Máxima (°C)", "Média (°C)", "Mínima (°C)"],
        rows.slice(-15).map((r) => [formatarDataISO(r.date), fmt1(r.temp_max_c), fmt1(r.temp_avg_c), fmt1(r.temp_min_c)]),
      );

      // Chuva
      const chuvaSub = document.getElementById("cidade-chuva-resumo");
      if (chuvaSub && clima.resumo) {
        chuvaSub.textContent = `Total de ${fmt1(clima.resumo.precip_total)} mm em ${fmtInt(clima.resumo.dias_chuva)} dias com chuva (≥ 1,0 mm) de ${fmtInt(clima.resumo.dias_total)} dias.`;
      }
      setChartOption("chart-cidade-chuva", {
        tooltip: {
          trigger: "axis",
          formatter: (params: { dataIndex: number }[]) => {
            const r = rows[params[0]?.dataIndex ?? -1];
            return r ? `<strong>${formatarDataISO(r.date)}</strong><br/>Chuva: ${fmt1(r.precipitation_mm)} mm` : "";
          },
        },
        grid: { left: 48, right: 20, top: 18, bottom: 32 },
        xAxis: { type: "category", data: datas },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")} mm` } },
        series: [{ type: "bar", itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: rows.map((r) => r.precipitation_mm) }],
      });
      attachChartA11y(
        "chart-cidade-chuva",
        `Precipitação diária em ${cityName}.`,
        ["Data", "Chuva (mm)"],
        rows.slice(-15).map((r) => [formatarDataISO(r.date), fmt1(r.precipitation_mm)]),
      );

      // Vento e UV
      setChartOption("chart-cidade-vento", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${formatarDataISO(r.date)}</strong><br/>Vento máx: ${fmt1(r.wind_speed_max_kmh)} km/h` : "";
          },
        },
        grid: { left: 48, right: 16, top: 16, bottom: 28 },
        xAxis: { type: "category", data: datas },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => fmtInt(v) } },
        series: [{ type: "line", showSymbol: false, itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: rows.map((r) => r.wind_speed_max_kmh) }],
      });
      setChartOption("chart-cidade-uv", {
        tooltip: {
          trigger: "axis",
          formatter: (p: { dataIndex: number }[]) => {
            const r = rows[p[0]?.dataIndex ?? -1];
            return r ? `<strong>${formatarDataISO(r.date)}</strong><br/>UV máx: ${fmt1(r.uv_index_max)}` : "";
          },
        },
        grid: { left: 40, right: 16, top: 16, bottom: 28 },
        xAxis: { type: "category", data: datas },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => fmtInt(v) } },
        series: [{ type: "bar", itemStyle: { color: isDark ? "#D9B44A" : "#7A5C00" }, data: rows.map((r) => r.uv_index_max) }],
      });

      // Alertas
      if (alertasRes.ok) {
        const aData = (await alertasRes.json()) as { rows: CidadeAlertaRow[] };
        const tableEl = document.getElementById("tabela-cidade-alertas") as HTMLTableElement | null;
        const emptyEl = document.getElementById("cidade-alertas-vazio");
        if (tableEl) {
          const ok = renderTable(
            tableEl,
            aData.rows.map((r) => ({
              cells: [
                formatarDataISO(r.date),
                r.alert_type_pt,
                { text: r.severity_pt, className: `sev-tag sev-tag--${r.severity}` },
                fmt1(r.temp_max),
                fmtSigned(r.anomalia),
                fmt1(r.precip),
                fmt1(r.vento),
                r.uv_index_max !== null ? fmtInt(r.uv_index_max) : "—",
              ],
            })),
            { onEmpty: () => renderEmptyState(emptyEl, "Nenhum alerta registrado neste período.") },
          );
          if (ok) clearState(emptyEl);
        }
      }
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os dados do município.", () => void loadSeries());
    }
  };

  onUrlPop((params) => {
    const d = Number(params.get("days"));
    days = [30, 90, 180, 365].includes(d) ? d : 90;
    periodCtrl.setValue(days);
    void loadSeries();
  });

  void loadHeaderAndWeek();
  void loadSeries();
}

export function initCidades(): void {
  const cityName = document.body.dataset.cityName;
  if (cityName && cityName !== "") {
    initDetail(cityName);
  } else {
    initIndex();
  }
}
