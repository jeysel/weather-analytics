// Páginas Municípios (/cidades) e Detalhe do Município (/cidades/{slug}, 4 abas — spec 044).

import { attachChartA11y, setChartOption } from "../charts";
import { bindCityDatalistSearch } from "../components/city-search";
import { renderMetricStrip, type MetricComparisonItem } from "../components/metric-comparison";
import { mountPeriodControl } from "../components/period-control";
import { buildRoundedPieces, renderSCMap } from "../components/sc-map";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { initTabs } from "../components/tabs";
import {
  fmt1,
  fmtInt,
  fmtPctDelta,
  fmtSigned,
  formatarDataISO,
  formatarDiaMesISO,
  formatarMesISO,
  slugifyCity,
} from "../format";
import { EXTREME_ALERT_TYPES, HEAT_SCALE } from "../labels";
import { createRequestController, isAbortError, onUrlPop, readUrlParams, syncUrlParams } from "../url-state";

interface CidadeMeta {
  city_name: string;
  mesoregion: string | null;
  altitude_m: number | null;
}

interface HomeResumoLite {
  anos_comparados: number[];
  municipios: {
    nome: string;
    temp_max_media: number | null;
    temp_max_tipica: number | null;
    diferenca_temp_max: number | null;
    temp_max_ultimo_dia: number | null;
    precip_semana: number | null;
    precip_semana_tipica?: number | null;
    temp_max_abs?: number | null;
    temp_max_abs_data?: string | null;
    temp_min_abs?: number | null;
    temp_min_abs_data?: string | null;
  }[];
}

interface CidadeMesResumo {
  year_month: string;
  dias_com_dado: number;
  dias_no_periodo: number;
  completo: boolean;
  temp_max_media: number | null;
  temp_min_media: number | null;
  precip_acumulada: number | null;
  precip_tipico: number | null;
  dias_chuva: number;
  temp_max_abs: number | null;
  temp_max_abs_data: string | null;
  temp_min_abs: number | null;
  temp_min_abs_data: string | null;
  precip_max_dia: number | null;
  precip_max_dia_data: string | null;
}

interface CidadeResumoAPI {
  city_name: string;
  data_fechada: string | null;
  mes_ate_agora: {
    inicio: string;
    fim: string;
    year_month: string;
    mes_completo: boolean;
    dias_com_dado: number;
    dias_no_periodo: number;
    completo: boolean;
    anos_comparados: number[];
    temp_max_media: number | null;
    temp_max_tipico: number | null;
    temp_max_diferenca: number | null;
    precip_acumulada: number | null;
    precip_tipico: number | null;
    precip_diferenca_pct: number | null;
  } | null;
  dias_sem_chuva: {
    dias: number;
    minimo: boolean;
    ultima_chuva_data: string | null;
    ultima_chuva_mm: number | null;
  };
  meses: CidadeMesResumo[];
}

interface JanelaExtremo {
  data_inicial: string | null;
  dias_com_dado: number;
  dias_no_periodo: number;
  cobertura_pct: number;
  temp_max: number | null;
  temp_max_data: string | null;
  temp_min: number | null;
  temp_min_data: string | null;
  precip_max_dia: number | null;
  precip_max_dia_data: string | null;
}

interface CidadeRecordesAPI {
  data_inicial: string | null;
  ultimos_30_dias: JanelaExtremo | null;
  ultimos_12_meses: JanelaExtremo | null;
  todo_historico: JanelaExtremo | null;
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

interface AlertaRow {
  date: string;
  alert_type: string;
  alert_type_pt: string;
  severity: string;
  severity_pt: string;
  temp_max: number | null;
  precip: number | null;
  vento: number | null;
  uv_index_max: number | null;
}

interface HorarioRow {
  observed_at: string;
  temperature_c: number | null;
  precipitation_mm: number | null;
  wind_speed_kmh: number | null;
}

function fmtExtremoCell(val: number | null, date: string | null, unit: string, isRain = false): string {
  if (val === null) return "—";
  if (isRain && val === 0) return "sem chuva no período";
  const d = date ? ` (${formatarDataISO(date)})` : "";
  return `${fmt1(val)}\u00A0${unit}${d}`;
}

function fmtHoraLocal(iso: string): string {
  const [datePart, timePart] = iso.split("T");
  if (!datePart || !timePart) return iso;
  return `${formatarDiaMesISO(datePart)} ${timePart.slice(0, 5)}`;
}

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

  const mainEl = document.getElementById("cidades-main");
  const loadMap = async () => {
    mainEl?.setAttribute("aria-busy", "true");
    try {
      const res = await fetch("/api/v1/temperatura/mapa?days=7");
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as { rows: { city_name: string; mesoregion: string | null; temp_max: number | null }[] };
      if (data.rows.length === 0) {
        renderEmptyState(stateEl, "Ainda não há dados fechados disponíveis para exibir o mapa.");
        return;
      }
      void renderSCMap({
        chartId: "cidades-mapa",
        legendId: "cidades-mapa-legenda",
        unit: "°C",
        pieces: buildRoundedPieces(data.rows.map((r) => r.temp_max), HEAT_SCALE, "°C"),
        ariaLabel: "Mapa clicável dos 295 municípios de Santa Catarina",
        data: data.rows.map((r) => ({
          name: r.city_name,
          value: r.temp_max,
          extra: r.mesoregion ?? undefined,
        })),
        onSelectCity: (_name, slug) => {
          window.location.href = `/cidades/${slug}`;
        },
      });
    } catch {
      renderErrorState(stateEl, "Não foi possível carregar o mapa interativo.", () => void loadMap());
    } finally {
      mainEl?.removeAttribute("aria-busy");
    }
  };

  void loadMap();
}

function initDetail(cityName: string): void {
  const enc = encodeURIComponent(cityName);
  const lCmp = document.getElementById("link-cidade-comparar") as HTMLAnchorElement | null;
  if (lCmp) lCmp.href = `/comparativo?a=${enc}`;

  const initP = readUrlParams();
  let activeTab = ["resumo", "mes", "dia", "hora"].includes(initP.get("aba") ?? "")
    ? (initP.get("aba") as string)
    : "resumo";
  let diaDays = [30, 90, 180, 365].includes(Number(initP.get("days"))) ? Number(initP.get("days")) : 30;
  let horaDays = [3, 7].includes(Number(initP.get("days"))) ? Number(initP.get("days")) : 3;

  let resumoLoaded = false;
  let diaLoaded = false;
  let horaLoaded = false;
  let lastMeses: CidadeMesResumo[] = [];
  let lastDias: ClimaRow[] = [];

  const diaCtrl = createRequestController();
  const horaCtrl = createRequestController();

  const syncURL = (mode: "push" | "replace" = "push") => {
    syncUrlParams(
      {
        aba: activeTab === "resumo" ? null : activeTab,
        days: activeTab === "dia" ? String(diaDays) : activeTab === "hora" ? String(horaDays) : null,
      },
      mode,
    );
  };

  const renderMesesTab = (meses: CidadeMesResumo[]) => {
    lastMeses = meses;
    const isDark = document.documentElement.dataset.theme === "dark";
    const labels = meses.map((m) => formatarMesISO(m.year_month));
    const barColor = isDark ? "#7DB8DE" : "#1B5F92";
    const incompleteColor = isDark ? "#2C403B" : "#CBD6D3";
    const typicalColor = isDark ? "#8FA39E" : "#5F736E";

    setChartOption("chart-cidade-mes", {
      tooltip: {
        trigger: "axis",
        formatter: (params: { dataIndex: number }[]) => {
          const m = meses[params[0]?.dataIndex ?? -1];
          if (!m) return "";
          const cov = `${fmtInt(m.dias_com_dado)} de ${fmtInt(m.dias_no_periodo)} dias`;
          const tip = m.completo && m.precip_tipico !== null
            ? `<br/>Típico: ${fmt1(m.precip_tipico)}\u00A0mm`
            : m.completo
              ? "<br/>Sem histórico para comparar"
              : "<br/>Mês incompleto (sem comparação com típico)";
          return `<strong>${formatarMesISO(m.year_month)}</strong><br/>Chuva: ${fmt1(m.precip_acumulada)}\u00A0mm${tip}<br/>Cobertura: ${cov}`;
        },
      },
      grid: { left: 48, right: 20, top: 18, bottom: 36 },
      xAxis: { type: "category", data: labels },
      yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmtInt(v)}\u00A0mm` } },
      series: [
        {
          name: "Chuva acumulada",
          type: "bar",
          data: meses.map((m) => ({
            value: m.dias_com_dado > 0 ? m.precip_acumulada : null,
            itemStyle: {
              color: m.completo ? barColor : incompleteColor,
              borderColor: m.completo ? barColor : typicalColor,
              borderWidth: m.completo ? 0 : 1,
              borderType: m.completo ? "solid" : "dashed",
            },
          })),
        },
        {
          name: "Típico",
          type: "line",
          symbol: "circle",
          symbolSize: 6,
          lineStyle: { color: typicalColor, width: 2, type: "dashed" },
          itemStyle: { color: typicalColor },
          data: meses.map((m) => (m.completo ? m.precip_tipico : null)),
        },
      ],
    });

    const legEl = document.getElementById("cidade-mes-legenda");
    if (legEl) {
      legEl.innerHTML =
        `<span class="legend-item"><span class="legend-swatch" style="background: var(--series-b)" aria-hidden="true"></span>Chuva acumulada (≥ 90% dos dias)</span>` +
        `<span class="legend-item"><span class="legend-swatch" style="background: var(--band); border: 1px dashed var(--typical)" aria-hidden="true"></span>Mês incompleto (&lt; 90% dos dias)</span>` +
        `<span class="legend-item"><span class="legend-line--dashed" aria-hidden="true"></span>Típico dos anos anteriores</span>`;
    }

    attachChartA11y(
      "chart-cidade-mes",
      `Chuva mensal dos últimos 12 meses em ${cityName}.`,
      ["Mês", "Chuva (mm)", "Típico (mm)", "Cobertura"],
      meses.map((m) => [
        formatarMesISO(m.year_month),
        m.dias_com_dado > 0 ? fmt1(m.precip_acumulada) : "Sem dado",
        m.completo && m.precip_tipico !== null ? fmt1(m.precip_tipico) : "—",
        `${m.dias_com_dado}/${m.dias_no_periodo}`,
      ]),
    );

    const tbl = document.getElementById("tabela-cidade-meses") as HTMLTableElement | null;
    const csvBtn = document.getElementById("cidade-mes-csv") as HTMLButtonElement | null;
    if (tbl) {
      const rows: RowDef[] = [...meses].reverse().map((m) => {
        const semDado = m.dias_com_dado <= 0;
        const covShort = `${fmtInt(m.dias_com_dado)} de ${fmtInt(m.dias_no_periodo)} dias`;
        const chuvaTipSub = m.completo
          ? (m.precip_tipico !== null ? `Típico: ${fmt1(m.precip_tipico)}\u00A0mm` : "Sem histórico")
          : "Sem comparação";
        return {
          cells: [
            formatarMesISO(m.year_month),
            semDado ? "Sem dado" : `${fmt1(m.temp_max_media)} / ${fmt1(m.temp_min_media)}`,
            semDado || m.temp_max_abs === null
              ? "—"
              : {
                  text: `${fmt1(m.temp_max_abs)}\u00A0°C`,
                  subtext: m.temp_max_abs_data ? formatarDiaMesISO(m.temp_max_abs_data) : undefined,
                },
            semDado || m.temp_min_abs === null
              ? "—"
              : {
                  text: `${fmt1(m.temp_min_abs)}\u00A0°C`,
                  subtext: m.temp_min_abs_data ? formatarDiaMesISO(m.temp_min_abs_data) : undefined,
                },
            semDado
              ? "Sem dado"
              : {
                  text: `${fmt1(m.precip_acumulada)}\u00A0mm`,
                  subtext: chuvaTipSub,
                },
            semDado || m.precip_max_dia === null
              ? "—"
              : m.precip_max_dia === 0
                ? "Sem chuva"
                : {
                    text: `${fmt1(m.precip_max_dia)}\u00A0mm`,
                    subtext: m.precip_max_dia_data ? formatarDiaMesISO(m.precip_max_dia_data) : undefined,
                  },
            m.completo
              ? {
                  text: `${fmtInt(m.dias_chuva)}\u00A0dias de chuva`,
                  subtext: covShort,
                }
              : {
                  text: covShort,
                  subtext: `Incompleto · ${fmtInt(m.dias_chuva)}\u00A0dias de chuva`,
                  className: "coverage-warn",
                },
          ],
        };
      });
      const ok = renderTable(tbl, rows);
      if (csvBtn) csvBtn.hidden = !ok;
    }
  };

  const detailMainEl = document.getElementById("cidade-detalhe-main");
  const loadResumoAndMeses = async () => {
    const stateEl = document.getElementById("cidade-resumo-state");
    detailMainEl?.setAttribute("aria-busy", "true");
    try {
      const [listaRes, homeRes, resumoRes, recRes, alertasRes] = await Promise.all([
        fetch("/api/v1/cidades/lista").catch(() => null),
        fetch("/api/v1/home/resumo").catch(() => null),
        fetch(`/api/v1/cidades/resumo?city=${enc}`).catch(() => null),
        fetch(`/api/v1/extremos/recordes?city=${enc}`).catch(() => null),
        fetch(`/api/v1/cidades/alertas?city=${enc}&days=30`).catch(() => null),
      ]);
      clearState(stateEl);

      // Cabeçalho (macrorregião, altitude, dia fechado)
      const metaParts: string[] = [];
      if (listaRes && listaRes.ok) {
        const raw = (await listaRes.json()) as CidadeMeta[] | { rows?: CidadeMeta[] };
        const list = Array.isArray(raw) ? raw : (raw.rows ?? []);
        const info = list.find((c) => c.city_name === cityName);
        if (info) {
          if (info.mesoregion) metaParts.push(info.mesoregion);
          if (info.altitude_m !== null) metaParts.push(`Altitude: ${fmtInt(info.altitude_m)}\u00A0m`);
        }
      }

      // Semana atual comparada ao típico
      const semanaHost = document.getElementById("cidade-semana-kpis");
      if (homeRes && homeRes.ok) {
        const home = (await homeRes.json()) as HomeResumoLite;
        const m = home.municipios.find((x) => x.nome === cityName);
        const anosTxt = home.anos_comparados.length >= 3
          ? `${home.anos_comparados[0]} a ${home.anos_comparados[home.anos_comparados.length - 1]}`
          : "";
        if (m) {
          const precipTip = m.precip_semana_tipica ?? null;
          const precipPct = precipTip !== null && precipTip > 0 && m.precip_semana !== null
            ? ((m.precip_semana - precipTip) / precipTip) * 100
            : null;
          renderMetricStrip(semanaHost, [
            {
              label: "Média das máximas da semana",
              value: `${fmt1(m.temp_max_media)}\u00A0°C`,
              delta: m.diferenca_temp_max !== null ? `${fmtSigned(m.diferenca_temp_max)}\u00A0°C` : undefined,
              deltaTone: (m.diferenca_temp_max ?? 0) > 0 ? "hot" : (m.diferenca_temp_max ?? 0) < 0 ? "cold" : "neutral",
              subtext: m.temp_max_tipica !== null && anosTxt
                ? `Típico: ${fmt1(m.temp_max_tipica)}\u00A0°C (${anosTxt})`
                : "Sem histórico para comparar",
            },
            {
              label: "Maior temperatura da semana",
              value: `${fmt1(m.temp_max_abs ?? m.temp_max_ultimo_dia)}\u00A0°C`,
              subtext: m.temp_max_abs_data ? `Em ${formatarDataISO(m.temp_max_abs_data)}` : undefined,
            },
            {
              label: "Menor temperatura da semana",
              value: `${fmt1(m.temp_min_abs ?? null)}\u00A0°C`,
              subtext: m.temp_min_abs_data ? `Em ${formatarDataISO(m.temp_min_abs_data)}` : undefined,
            },
            {
              label: "Chuva acumulada na semana",
              value: `${fmt1(m.precip_semana)}\u00A0mm`,
              delta: precipPct !== null ? fmtPctDelta(precipPct) : undefined,
              deltaTone: "rain",
              subtext: precipTip !== null && anosTxt
                ? `Típico: ${fmt1(precipTip)}\u00A0mm (${anosTxt})`
                : "Sem histórico para comparar",
            },
          ]);
        } else {
          renderEmptyState(semanaHost, "Sem dados fechados na última semana para este município.");
        }
      } else {
        renderErrorState(semanaHost, "Não foi possível carregar o resumo da semana.", () => void loadResumoAndMeses());
      }

      // Extremos (30d, 12m e histórico completo)
      if (recRes && recRes.ok) {
        const rec = (await recRes.json()) as CidadeRecordesAPI;
        const colHist = document.getElementById("cidade-extremos-col-hist");
        if (colHist && rec.data_inicial) {
          colHist.textContent = `Desde ${formatarDataISO(rec.data_inicial)}`;
        }
        const subEl = document.getElementById("cidade-extremos-sub");
        if (subEl && rec.todo_historico && rec.data_inicial) {
          subEl.textContent =
            `Extremos estimados em dias fechados. Série disponível desde ${formatarDataISO(rec.data_inicial)} (${fmt1(rec.todo_historico.cobertura_pct)}% de cobertura).`;
        }
        const extTbl = document.getElementById("tabela-cidade-extremos") as HTMLTableElement | null;
        if (extTbl) {
          const j30 = rec.ultimos_30_dias;
          const j12 = rec.ultimos_12_meses;
          const jAll = rec.todo_historico;
          renderTable(extTbl, [
            {
              cells: [
                "Maior temperatura",
                fmtExtremoCell(j30?.temp_max ?? null, j30?.temp_max_data ?? null, "°C"),
                fmtExtremoCell(j12?.temp_max ?? null, j12?.temp_max_data ?? null, "°C"),
                fmtExtremoCell(jAll?.temp_max ?? null, jAll?.temp_max_data ?? null, "°C"),
              ],
            },
            {
              cells: [
                "Menor temperatura",
                fmtExtremoCell(j30?.temp_min ?? null, j30?.temp_min_data ?? null, "°C"),
                fmtExtremoCell(j12?.temp_min ?? null, j12?.temp_min_data ?? null, "°C"),
                fmtExtremoCell(jAll?.temp_min ?? null, jAll?.temp_min_data ?? null, "°C"),
              ],
            },
            {
              cells: [
                "Maior chuva em um dia",
                fmtExtremoCell(j30?.precip_max_dia ?? null, j30?.precip_max_dia_data ?? null, "mm", true),
                fmtExtremoCell(j12?.precip_max_dia ?? null, j12?.precip_max_dia_data ?? null, "mm", true),
                fmtExtremoCell(jAll?.precip_max_dia ?? null, jAll?.precip_max_dia_data ?? null, "mm", true),
              ],
            },
          ]);
        }
      }

      // Resumo mensal + O mês até agora + Dias sem chuva
      if (resumoRes && resumoRes.ok) {
        const resumo = (await resumoRes.json()) as CidadeResumoAPI;
        if (resumo.data_fechada) metaParts.push(`Dados fechados até ${formatarDataISO(resumo.data_fechada)}`);

        const mesKpiHost = document.getElementById("cidade-mes-seca-kpis");
        const mesSub = document.getElementById("cidade-mes-sub");
        const m = resumo.mes_ate_agora;
        const seca = resumo.dias_sem_chuva;
        const kpis: MetricComparisonItem[] = [];

        if (m) {
          if (mesSub) {
            mesSub.textContent = m.mes_completo
              ? `Mês completo: ${formatarDataISO(m.inicio)} a ${formatarDataISO(m.fim)} (${m.dias_com_dado} de ${m.dias_no_periodo} dias).`
              : `De ${formatarDataISO(m.inicio)} a ${formatarDataISO(m.fim)} (${m.dias_com_dado} de ${m.dias_no_periodo} dias).`;
          }
          const anosTxt = m.anos_comparados.length >= 3
            ? `${m.anos_comparados[0]} a ${m.anos_comparados[m.anos_comparados.length - 1]}`
            : "";
          kpis.push(
            {
              label: "Média das máximas no mês",
              value: `${fmt1(m.temp_max_media)}\u00A0°C`,
              delta: m.completo && m.temp_max_diferenca !== null ? `${fmtSigned(m.temp_max_diferenca)}\u00A0°C` : undefined,
              deltaTone: (m.temp_max_diferenca ?? 0) > 0 ? "hot" : (m.temp_max_diferenca ?? 0) < 0 ? "cold" : "neutral",
              subtext: !m.completo
                ? "Mês com dados incompletos (sem comparação)"
                : m.temp_max_tipico !== null && anosTxt
                  ? `Típico: ${fmt1(m.temp_max_tipico)}\u00A0°C (${anosTxt})`
                  : "Sem histórico para comparar",
            },
            {
              label: "Chuva acumulada no mês",
              value: `${fmt1(m.precip_acumulada)}\u00A0mm`,
              delta: m.completo && m.precip_diferenca_pct !== null ? fmtPctDelta(m.precip_diferenca_pct) : undefined,
              deltaTone: "rain",
              subtext: !m.completo
                ? "Mês com dados incompletos (sem comparação)"
                : m.precip_tipico !== null && anosTxt
                  ? `Típico: ${fmt1(m.precip_tipico)}\u00A0mm (${anosTxt})`
                  : "Sem histórico para comparar",
            },
          );
        }

        kpis.push({
          label: "Dias sem chuva (< 1 mm)",
          value: seca.minimo
            ? `ao menos ${fmtInt(seca.dias)}\u00A0dias`
            : seca.dias === 1
              ? "1\u00A0dia"
              : `${fmtInt(seca.dias)}\u00A0dias`,
          subtext: seca.minimo
            ? "Lacuna na série interrompeu a contagem"
            : seca.ultima_chuva_data
              ? `Última chuva: ${formatarDataISO(seca.ultima_chuva_data)} (${fmt1(seca.ultima_chuva_mm)}\u00A0mm)`
              : "Sem chuva ≥ 1 mm na série disponível",
        });

        renderMetricStrip(mesKpiHost, kpis);
        renderMesesTab(resumo.meses);
      } else {
        const mesKpiHost = document.getElementById("cidade-mes-seca-kpis");
        renderErrorState(mesKpiHost, "Não foi possível carregar o resumo mensal.", () => void loadResumoAndMeses());
      }

      const metaLine = document.getElementById("cidade-meta-linha");
      if (metaLine) {
        metaLine.textContent = metaParts.length > 0 ? metaParts.join(" · ") : "Município de Santa Catarina";
      }

      // Alertas extremos (30d)
      const alertasTbl = document.getElementById("tabela-cidade-alertas") as HTMLTableElement | null;
      const alertasVazio = document.getElementById("cidade-alertas-vazio");
      if (alertasRes && alertasRes.ok && alertasTbl) {
        const aData = (await alertasRes.json()) as { rows: AlertaRow[] };
        const extremos = aData.rows.filter((r) => EXTREME_ALERT_TYPES.has(r.alert_type));
        const ok = renderTable(
          alertasTbl,
          extremos.map((r) => ({
            cells: [
              formatarDataISO(r.date),
              r.alert_type_pt,
              { text: r.severity_pt, className: `sev-tag sev-tag--${r.severity}` },
              fmt1(r.temp_max),
              fmt1(r.precip),
              fmt1(r.vento),
              r.uv_index_max !== null ? fmtInt(r.uv_index_max) : "—",
            ],
          })),
          {
            onEmpty: () => renderEmptyState(alertasVazio, "Nenhum evento extremo nos últimos 30 dias."),
          },
        );
        if (ok) clearState(alertasVazio);
      }
      resumoLoaded = true;
    } finally {
      detailMainEl?.removeAttribute("aria-busy");
    }
  };

  const loadDiaTab = async () => {
    const stateEl = document.getElementById("cidade-dia-state");
    const signal = diaCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    try {
      const res = await fetch(`/api/v1/cidades/clima?city=${enc}&days=${diaDays}`, { signal });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const clima = (await res.json()) as { rows: ClimaRow[] };
      lastDias = clima.rows;
      if (clima.rows.length === 0) {
        renderEmptyState(stateEl, "Sem registros diários fechados para este município no período.");
        return;
      }

      const isDark = document.documentElement.dataset.theme === "dark";
      const datas = clima.rows.map((r) => formatarDiaMesISO(r.date));

      setChartOption("chart-cidade-dia-temp", {
        tooltip: {
          trigger: "axis",
          formatter: (params: { dataIndex: number }[]) => {
            const r = clima.rows[params[0]?.dataIndex ?? -1];
            if (!r) return "";
            return `<strong>${formatarDataISO(r.date)}</strong><br/>Máxima: ${fmt1(r.temp_max_c)}\u00A0°C<br/>Mínima: ${fmt1(r.temp_min_c)}\u00A0°C`;
          },
        },
        legend: { top: 0, data: ["Máxima", "Mínima"] },
        grid: { left: 48, right: 20, top: 34, bottom: 32 },
        xAxis: { type: "category", data: datas, boundaryGap: false },
        yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}\u00A0°C` } },
        series: [
          {
            name: "Base",
            type: "line",
            stack: "temp-band",
            symbol: "none",
            lineStyle: { opacity: 0 },
            areaStyle: { opacity: 0 },
            tooltip: { show: false },
            data: clima.rows.map((r) => r.temp_min_c),
          },
          {
            name: "Faixa",
            type: "line",
            stack: "temp-band",
            symbol: "none",
            lineStyle: { opacity: 0 },
            areaStyle: { color: isDark ? "#2C403B" : "#CBD6D3", opacity: 0.7 },
            tooltip: { show: false },
            data: clima.rows.map((r) =>
              r.temp_max_c !== null && r.temp_min_c !== null ? Number((r.temp_max_c - r.temp_min_c).toFixed(1)) : null,
            ),
          },
          { name: "Máxima", type: "line", showSymbol: false, lineStyle: { color: isDark ? "#F0805F" : "#A8321C", width: 2.5 }, itemStyle: { color: isDark ? "#F0805F" : "#A8321C" }, data: clima.rows.map((r) => r.temp_max_c) },
          { name: "Mínima", type: "line", showSymbol: false, lineStyle: { color: isDark ? "#7DB8DE" : "#1B5F92", width: 2.5 }, itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: clima.rows.map((r) => r.temp_min_c) },
        ],
      });
      attachChartA11y(
        "chart-cidade-dia-temp",
        `Faixa diária de temperatura em ${cityName}.`,
        ["Data", "Máxima (°C)", "Mínima (°C)"],
        clima.rows.map((r) => [formatarDataISO(r.date), fmt1(r.temp_max_c), fmt1(r.temp_min_c)]),
      );

      setChartOption("chart-cidade-dia-chuva", {
        tooltip: {
          trigger: "axis",
          formatter: (params: { dataIndex: number }[]) => {
            const r = clima.rows[params[0]?.dataIndex ?? -1];
            return r ? `<strong>${formatarDataISO(r.date)}</strong><br/>Chuva: ${fmt1(r.precipitation_mm)}\u00A0mm` : "";
          },
        },
        grid: { left: 48, right: 20, top: 18, bottom: 32 },
        xAxis: { type: "category", data: datas },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmtInt(v)}\u00A0mm` } },
        series: [{ name: "Chuva", type: "bar", itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: clima.rows.map((r) => r.precipitation_mm) }],
      });
      attachChartA11y(
        "chart-cidade-dia-chuva",
        `Chuva diária em ${cityName}.`,
        ["Data", "Chuva (mm)"],
        clima.rows.map((r) => [formatarDataISO(r.date), fmt1(r.precipitation_mm)]),
      );

      const tbl = document.getElementById("tabela-cidade-dias") as HTMLTableElement | null;
      const csvBtn = document.getElementById("cidade-dia-csv") as HTMLButtonElement | null;
      if (tbl) {
        const ok = renderTable(
          tbl,
          [...clima.rows].reverse().map((r) => ({
            cells: [
              formatarDataISO(r.date),
              fmt1(r.temp_max_c),
              fmt1(r.temp_min_c),
              fmt1(r.precipitation_mm),
              fmt1(r.wind_speed_max_kmh),
              r.uv_index_max !== null ? fmt1(r.uv_index_max) : "—",
            ],
          })),
        );
        if (csvBtn) csvBtn.hidden = !ok;
      }
      diaLoaded = true;
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar a série diária.", () => void loadDiaTab());
    }
  };

  const loadHoraTab = async () => {
    const stateEl = document.getElementById("cidade-hora-state");
    const signal = horaCtrl.nextSignal();
    renderSkeleton(stateEl, 2, false);
    try {
      const res = await fetch(`/api/v1/horario/serie?city=${enc}&days=${horaDays}`, { signal });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      clearState(stateEl);
      const data = (await res.json()) as { rows: HorarioRow[] };
      if (data.rows.length === 0) {
        renderEmptyState(stateEl, "Sem registros horários fechados para este município no período.");
        return;
      }

      // Extremos horários com hora local
      let maxT: HorarioRow | null = null;
      let minT: HorarioRow | null = null;
      let maxP: HorarioRow | null = null;
      for (const r of data.rows) {
        if (r.temperature_c !== null && (maxT === null || r.temperature_c >= (maxT.temperature_c ?? -999))) maxT = r;
        if (r.temperature_c !== null && (minT === null || r.temperature_c <= (minT.temperature_c ?? 999))) minT = r;
        if (r.precipitation_mm !== null && (maxP === null || r.precipitation_mm >= (maxP.precipitation_mm ?? -1))) maxP = r;
      }
      renderMetricStrip(document.getElementById("cidade-hora-extremos"), [
        {
          label: "Maior temperatura horária",
          value: maxT ? `${fmt1(maxT.temperature_c)}\u00A0°C` : "—",
          subtext: maxT ? `${fmtHoraLocal(maxT.observed_at)} (hora local)` : undefined,
        },
        {
          label: "Menor temperatura horária",
          value: minT ? `${fmt1(minT.temperature_c)}\u00A0°C` : "—",
          subtext: minT ? `${fmtHoraLocal(minT.observed_at)} (hora local)` : undefined,
        },
        {
          label: "Maior chuva em uma hora",
          value: maxP && (maxP.precipitation_mm ?? 0) > 0 ? `${fmt1(maxP.precipitation_mm)}\u00A0mm` : "sem chuva no período",
          subtext: maxP && (maxP.precipitation_mm ?? 0) > 0 ? `${fmtHoraLocal(maxP.observed_at)} (hora local)` : undefined,
        },
      ]);

      const isDark = document.documentElement.dataset.theme === "dark";
      const labels = data.rows.map((r) => fmtHoraLocal(r.observed_at));

      setChartOption("chart-cidade-hora-temp", {
        tooltip: { trigger: "axis" },
        grid: { left: 48, right: 20, top: 18, bottom: 32 },
        xAxis: { type: "category", data: labels, boundaryGap: false },
        yAxis: { type: "value", scale: true, axisLabel: { formatter: (v: number) => `${fmt1(v).replace(",0", "")}\u00A0°C` } },
        series: [{ name: "Temperatura (°C)", type: "line", showSymbol: false, lineStyle: { color: isDark ? "#F0805F" : "#A8321C", width: 2.4 }, itemStyle: { color: isDark ? "#F0805F" : "#A8321C" }, data: data.rows.map((r) => r.temperature_c) }],
      });
      attachChartA11y(
        "chart-cidade-hora-temp",
        `Temperatura horária em ${cityName} (hora local).`,
        ["Data e hora local", "Temperatura (°C)"],
        data.rows.slice(-48).map((r) => [fmtHoraLocal(r.observed_at), fmt1(r.temperature_c)]),
      );

      setChartOption("chart-cidade-hora-chuva", {
        tooltip: { trigger: "axis" },
        grid: { left: 48, right: 20, top: 18, bottom: 32 },
        xAxis: { type: "category", data: labels },
        yAxis: { type: "value", min: 0, axisLabel: { formatter: (v: number) => `${fmt1(v)}\u00A0mm` } },
        series: [{ name: "Chuva (mm)", type: "bar", itemStyle: { color: isDark ? "#7DB8DE" : "#1B5F92" }, data: data.rows.map((r) => r.precipitation_mm) }],
      });
      attachChartA11y(
        "chart-cidade-hora-chuva",
        `Chuva horária em ${cityName} (hora local).`,
        ["Data e hora local", "Chuva (mm)"],
        data.rows.slice(-48).map((r) => [fmtHoraLocal(r.observed_at), fmt1(r.precipitation_mm)]),
      );
      horaLoaded = true;
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl, "Não foi possível carregar os dados horários.", () => void loadHoraTab());
    }
  };

  const tabs = initTabs(document, (name) => {
    activeTab = name;
    syncURL();
    window.dispatchEvent(new Event("resize"));
    if (name === "dia" && !diaLoaded) void loadDiaTab();
    if (name === "hora" && !horaLoaded) void loadHoraTab();
    if ((name === "resumo" || name === "mes") && !resumoLoaded) void loadResumoAndMeses();
  });

  const diaPeriodCtrl = mountPeriodControl(document.getElementById("cidade-dia-periodo"), {
    options: [30, 90, 180, 365],
    initial: diaDays,
    onChange: (d) => {
      diaDays = d;
      syncURL();
      void loadDiaTab();
    },
  });

  const horaPeriodCtrl = mountPeriodControl(document.getElementById("cidade-hora-periodo"), {
    options: [3, 7],
    initial: horaDays,
    onChange: (d) => {
      horaDays = d;
      syncURL();
      void loadHoraTab();
    },
  });

  document.getElementById("cidade-mes-csv")?.addEventListener("click", () => {
    downloadCSV(
      ["Mês", "Média das máximas (°C)", "Média das mínimas (°C)", "Maior temp. (°C)", "Data maior temp.", "Menor temp. (°C)", "Data menor temp.", "Chuva total (mm)", "Típico (mm)", "Maior chuva em um dia (mm)", "Data maior chuva", "Dias de chuva", "Dias com dado", "Dias no período"],
      lastMeses.map((m) => [
        formatarMesISO(m.year_month),
        m.temp_max_media,
        m.temp_min_media,
        m.temp_max_abs,
        m.temp_max_abs_data ? formatarDataISO(m.temp_max_abs_data) : "",
        m.temp_min_abs,
        m.temp_min_abs_data ? formatarDataISO(m.temp_min_abs_data) : "",
        m.precip_acumulada,
        m.completo ? m.precip_tipico : null,
        m.precip_max_dia,
        m.precip_max_dia_data ? formatarDataISO(m.precip_max_dia_data) : "",
        m.dias_chuva,
        m.dias_com_dado,
        m.dias_no_periodo,
      ]),
      `weather-analytics-${slugifyCity(cityName)}-mensal.csv`,
    );
  });

  document.getElementById("cidade-dia-csv")?.addEventListener("click", () => {
    downloadCSV(
      ["Data", "Máxima (°C)", "Mínima (°C)", "Chuva (mm)", "Vento máx. (km/h)", "UV máx."],
      lastDias.map((r) => [
        formatarDataISO(r.date),
        r.temp_max_c,
        r.temp_min_c,
        r.precipitation_mm,
        r.wind_speed_max_kmh,
        r.uv_index_max,
      ]),
      `weather-analytics-${slugifyCity(cityName)}-${diaDays}d.csv`,
    );
  });

  onUrlPop((params) => {
    const aba = params.get("aba") || "resumo";
    activeTab = ["resumo", "mes", "dia", "hora"].includes(aba) ? aba : "resumo";
    tabs.select(activeTab, false);
    const d = Number(params.get("days"));
    if (activeTab === "dia" && [30, 90, 180, 365].includes(d)) {
      diaDays = d;
      diaPeriodCtrl.setValue(diaDays);
      void loadDiaTab();
    } else if (activeTab === "hora" && [3, 7].includes(d)) {
      horaDays = d;
      horaPeriodCtrl.setValue(horaDays);
      void loadHoraTab();
    }
  });

  tabs.select(activeTab, false);
  void loadResumoAndMeses();
  if (activeTab === "dia") void loadDiaTab();
  if (activeTab === "hora") void loadHoraTab();
}

export function initCidades(): void {
  const cityName = document.body.dataset.cityName;
  if (cityName && cityName.trim() !== "") {
    initDetail(cityName.trim());
  } else {
    initIndex();
  }
}
