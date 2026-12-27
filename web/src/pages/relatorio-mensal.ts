// Página Consolidado Mensal (specs 039, 040, 042, 043).

import { enhanceCitySelect } from "../citypicker";
import { setPageMetaDate } from "../components/page-header";
import { clearState, renderEmptyState, renderErrorState, renderSkeleton } from "../components/states";
import { downloadCSV, renderTable, type RowDef } from "../components/table";
import { fmt1, fmtInt, formatarDataISO, formatarMesISO, slugifyCity } from "../format";
import { createRequestController, isAbortError, readUrlParams, syncUrlParams } from "../url-state";

interface MesRow {
  year_month: string;
  city_name: string;
  temp_max_media: number | null;
  temp_min_media: number | null;
  amplitude_media: number | null;
  precip_acumulada: number | null;
  dias_chuva: number;
  vento_maximo: number | null;
  dias_com_dado: number;
  dias_no_periodo: number;
}

interface MensalAgg {
  city_name: string;
  temp_max_media: number | null;
  temp_min_media: number | null;
  amplitude_media: number | null;
  precip_acumulada: number | null;
  dias_chuva: number;
  vento_maximo: number | null;
}

interface MensalResponse {
  meses: MesRow[];
  subtotais: MensalAgg[];
  total_geral: MensalAgg | null;
  fim_efetivo?: string | null;
  periodo_limitado?: boolean;
}

const DEFAULT_CITIES = ["Florianópolis", "Joinville"];
const MES_RE = /^\d{4}-\d{2}$/;

function subtrairMeses(ym: string, n: number): string {
  const [ano, mes] = ym.split("-").map((s) => Number.parseInt(s, 10));
  if (ano === undefined || mes === undefined) return ym;
  const total = ano * 12 + (mes - 1) - n;
  const y = Math.floor(total / 12);
  const m = (total % 12) + 1;
  return `${String(y).padStart(4, "0")}-${String(m).padStart(2, "0")}`;
}

function celulasAgg(rotulo: string, a: MensalAgg): (string | null)[] {
  return [
    "",
    rotulo,
    fmt1(a.temp_max_media),
    fmt1(a.temp_min_media),
    fmt1(a.amplitude_media),
    fmt1(a.precip_acumulada),
    fmtInt(a.dias_chuva),
    fmt1(a.vento_maximo),
    "",
  ];
}

export function initRelatorioMensal(): void {
  const select = document.getElementById("filtro-cidades") as HTMLSelectElement | null;
  const inicioInput = document.getElementById("filtro-inicio") as HTMLInputElement | null;
  const fimInput = document.getElementById("filtro-fim") as HTMLInputElement | null;
  const tabela = document.getElementById("tabela-mensal") as HTMLTableElement | null;
  const stateEl = document.getElementById("mensal-state");
  const avisoEl = document.getElementById("mensal-aviso");
  const cobAvisoEl = document.getElementById("mensal-cobertura-aviso");
  const captionEl = document.getElementById("mensal-caption");
  const acoesEl = document.getElementById("mensal-acoes");
  const csvBtn = document.getElementById("btn-exportar-csv") as HTMLButtonElement | null;
  const shareBtn = document.getElementById("btn-compartilhar") as HTMLAnchorElement | null;

  if (!select || !inicioInput || !fimInput || !tabela || !stateEl) return;

  const ctrl = createRequestController();
  let cidadesValidas = new Set<string>();
  let minMes = "";
  let maxMes = "";
  let lastDados: MensalResponse | null = null;
  let picker: ReturnType<typeof enhanceCitySelect> | null = null;

  function pickDefaults(allCities: string[]): string[] {
    const found = DEFAULT_CITIES.filter((c) => cidadesValidas.has(c));
    if (found.length > 0) return found;
    return allCities.slice(0, 2);
  }

  function applyUrlToInputs(allCities: string[]): void {
    const qs = readUrlParams();
    const rawCities = qs.get("cidades");
    const parsedCities = rawCities
      ? rawCities.split(",").filter((c) => cidadesValidas.has(c))
      : [];
    const cities = parsedCities.length > 0 ? parsedCities : pickDefaults(allCities);

    const defFim = maxMes;
    const menos5 = maxMes !== "" ? subtrairMeses(maxMes, 5) : "";
    const defInicio = menos5 !== "" && minMes !== "" && menos5 < minMes ? minMes : menos5;

    const uInicio = qs.get("inicio");
    const uFim = qs.get("fim");

    inicioInput!.value = uInicio && MES_RE.test(uInicio) ? uInicio : defInicio;
    fimInput!.value = uFim && MES_RE.test(uFim) ? uFim : defFim;
    picker?.setValue(cities, true);
  }

  function buildCsvRows(dados: MensalResponse): (string | number | null)[][] {
    const subMap = new Map(dados.subtotais.map((s) => [s.city_name, s]));
    const byCity = new Map<string, MesRow[]>();
    for (const m of dados.meses) {
      const list = byCity.get(m.city_name) ?? [];
      list.push(m);
      byCity.set(m.city_name, list);
    }
    const out: (string | number | null)[][] = [];
    for (const [city, meses] of byCity) {
      for (const m of meses) {
        const semDado = m.dias_com_dado <= 0;
        out.push([
          formatarMesISO(m.year_month),
          city,
          semDado ? null : m.temp_max_media,
          semDado ? null : m.temp_min_media,
          semDado ? null : m.amplitude_media,
          semDado ? null : m.precip_acumulada,
          semDado ? null : m.dias_chuva,
          semDado ? null : m.vento_maximo,
          `${m.dias_com_dado} de ${m.dias_no_periodo} dias`,
        ]);
      }
      const sub = subMap.get(city);
      if (sub) {
        out.push([
          "",
          `Subtotal — ${city}`,
          sub.temp_max_media,
          sub.temp_min_media,
          sub.amplitude_media,
          sub.precip_acumulada,
          sub.dias_chuva,
          sub.vento_maximo,
          "",
        ]);
      }
    }
    if (dados.total_geral) {
      out.push([
        "",
        "Total Geral",
        dados.total_geral.temp_max_media,
        dados.total_geral.temp_min_media,
        dados.total_geral.amplitude_media,
        dados.total_geral.precip_acumulada,
        dados.total_geral.dias_chuva,
        dados.total_geral.vento_maximo,
        "",
      ]);
    }
    return out;
  }

  function renderDados(dados: MensalResponse, cidades: string[], inicio: string, fim: string): void {
    lastDados = dados;

    if (avisoEl) {
      if (dados.periodo_limitado && dados.fim_efetivo) {
        avisoEl.hidden = false;
        avisoEl.textContent =
          `Período limitado ao dia fechado: dados contabilizados até ${formatarDataISO(dados.fim_efetivo)}.`;
      } else {
        avisoEl.hidden = true;
        avisoEl.textContent = "";
      }
    }

    const parciais = dados.meses.filter(
      (m) => m.dias_no_periodo > 0 && m.dias_com_dado < m.dias_no_periodo,
    );
    if (cobAvisoEl) {
      if (parciais.length > 0) {
        cobAvisoEl.hidden = false;
        cobAvisoEl.textContent = parciais.length === 1
          ? "1 mês possui cobertura parcial no período; verifique a coluna Cobertura antes de comparar acumulados."
          : `${parciais.length} meses possuem cobertura parcial no período; verifique a coluna Cobertura antes de comparar acumulados.`;
      } else {
        cobAvisoEl.hidden = true;
        cobAvisoEl.textContent = "";
      }
    }

    if (captionEl) {
      captionEl.hidden = false;
      captionEl.textContent =
        `Municípios: ${cidades.join(", ")} · Meses: ${formatarMesISO(inicio)} a ${formatarMesISO(fim)}`;
    }

    const subMap = new Map(dados.subtotais.map((s) => [s.city_name, s]));
    const byCity = new Map<string, MesRow[]>();
    for (const m of dados.meses) {
      const list = byCity.get(m.city_name) ?? [];
      list.push(m);
      byCity.set(m.city_name, list);
    }

    const rows: RowDef[] = [];
    for (const [city, meses] of byCity) {
      for (const m of meses) {
        const semDado = m.dias_com_dado <= 0;
        const parcial = m.dias_no_periodo > 0 && m.dias_com_dado < m.dias_no_periodo;
        const coberturaTxt = `${fmtInt(m.dias_com_dado)} de ${fmtInt(m.dias_no_periodo)} dias`;
        rows.push({
          cells: [
            formatarMesISO(m.year_month),
            { text: city, href: `/cidades/${slugifyCity(city)}` },
            semDado ? "Sem dado" : fmt1(m.temp_max_media),
            semDado ? "Sem dado" : fmt1(m.temp_min_media),
            semDado ? "Sem dado" : fmt1(m.amplitude_media),
            semDado || m.precip_acumulada === null ? "Sem dado" : fmt1(m.precip_acumulada),
            semDado ? "—" : fmtInt(m.dias_chuva),
            semDado ? "Sem dado" : fmt1(m.vento_maximo),
            parcial
              ? { text: coberturaTxt, className: "coverage-warn" }
              : coberturaTxt,
          ],
        });
      }
      const sub = subMap.get(city);
      if (sub) {
        rows.push({ cells: celulasAgg(`Subtotal — ${city}`, sub), variant: "subtotal" });
      }
    }

    if (dados.total_geral) {
      rows.push({ cells: celulasAgg("Total Geral", dados.total_geral), variant: "total" });
    }

    clearState(stateEl!);
    const ok = renderTable(tabela!, rows, {
      onEmpty: () => {
        renderEmptyState(stateEl!, "Sem dados para o período e os municípios selecionados.");
      },
    });

    if (acoesEl) acoesEl.hidden = !ok;
    if (ok && shareBtn) {
      const qs = new URLSearchParams({ cidades: cidades.join(","), inicio, fim });
      const shareUrl = `${window.location.origin}/relatorio-mensal?${qs.toString()}`;
      const msg =
        `Consolidado mensal — ${cidades.join(", ")} ` +
        `(${formatarMesISO(inicio)} a ${formatarMesISO(fim)}): ${shareUrl}`;
      shareBtn.href = `https://wa.me/?text=${encodeURIComponent(msg)}`;
    }
  }

  async function atualizar(pushHistory: boolean): Promise<void> {
    const cidades = [...select!.selectedOptions].map((o) => o.value);
    const inicio = inicioInput!.value;
    const fim = fimInput!.value;

    syncUrlParams(
      {
        cidades: cidades.length > 0 ? cidades.join(",") : null,
        inicio: inicio || null,
        fim: fim || null,
      },
      pushHistory ? "push" : "replace",
    );

    if (acoesEl) acoesEl.hidden = true;
    if (avisoEl) avisoEl.hidden = true;
    if (cobAvisoEl) cobAvisoEl.hidden = true;
    tabela!.hidden = true;

    if (cidades.length === 0) {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "Selecione ao menos um município para gerar o relatório.");
      return;
    }
    if (inicio === "" || fim === "") {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "Informe o mês inicial e o mês final.");
      return;
    }
    if (inicio > fim) {
      if (captionEl) captionEl.hidden = true;
      renderEmptyState(stateEl!, "O mês inicial precisa ser anterior ou igual ao mês final.");
      return;
    }

    renderSkeleton(stateEl!, 6);
    const signal = ctrl.nextSignal();
    const params = new URLSearchParams({ inicio, fim });
    for (const c of cidades) params.append("cidades", c);

    try {
      const resp = await fetch(`/api/v1/relatorio-mensal/dados?${params.toString()}`, { signal });
      if (!resp.ok) {
        renderErrorState(stateEl!, `Não foi possível carregar o consolidado mensal (HTTP ${resp.status}).`, () => {
          void atualizar(false);
        });
        return;
      }
      const dados = (await resp.json()) as MensalResponse;
      renderDados(dados, cidades, inicio, fim);
    } catch (err) {
      if (isAbortError(err)) return;
      renderErrorState(stateEl!, "Falha de rede ao consultar o consolidado mensal.", () => {
        void atualizar(false);
      });
    }
  }

  if (csvBtn) {
    csvBtn.addEventListener("click", () => {
      if (!lastDados) return;
      downloadCSV(
        [
          "Mês",
          "Município",
          "Máxima média (°C)",
          "Mínima média (°C)",
          "Amplitude média (°C)",
          "Chuva acumulada (mm)",
          "Dias de chuva",
          "Vento máx. (km/h)",
          "Cobertura",
        ],
        buildCsvRows(lastDados),
        "weather-analytics-consolidado-mensal.csv",
      );
    });
  }

  void (async () => {
    renderSkeleton(stateEl, 5);
    try {
      const [cidadesResp, metaResp] = await Promise.all([
        fetch("/api/v1/ref/cidades"),
        fetch("/api/v1/ref/daily-meta"),
      ]);
      const allCities = cidadesResp.ok ? ((await cidadesResp.json()) as string[]) : [];
      cidadesValidas = new Set(allCities);
      for (const c of allCities) {
        const opt = document.createElement("option");
        opt.value = c;
        opt.textContent = c;
        select.appendChild(opt);
      }
      picker = enhanceCitySelect(select);

      if (metaResp.ok) {
        const meta = (await metaResp.json()) as { min_date: string | null; max_date: string | null };
        setPageMetaDate("rel-mensal-meta", meta.max_date);
        if (meta.min_date && meta.max_date) {
          minMes = meta.min_date.slice(0, 7);
          maxMes = meta.max_date.slice(0, 7);
          inicioInput.min = minMes;
          fimInput.min = minMes;
        }
      }

      applyUrlToInputs(allCities);
      select.addEventListener("change", () => void atualizar(true));
      inicioInput.addEventListener("change", () => void atualizar(true));
      fimInput.addEventListener("change", () => void atualizar(true));
      window.addEventListener("popstate", () => {
        applyUrlToInputs(allCities);
        void atualizar(false);
      });

      void atualizar(false);
    } catch {
      renderErrorState(stateEl, "Não foi possível inicializar os filtros do relatório.", () => {
        window.location.reload();
      });
    }
  })();
}
