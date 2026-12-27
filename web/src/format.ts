// Formatação centralizada pt-BR (spec 042): vírgula decimal e ponto de milhar.

const intFormatter = new Intl.NumberFormat("pt-BR", {
  maximumFractionDigits: 0,
});

function decimalFormatter(decimals: number): Intl.NumberFormat {
  return new Intl.NumberFormat("pt-BR", {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  });
}

const fmt1Cache = decimalFormatter(1);
const fmt2Cache = decimalFormatter(2);

function toTypographicMinus(s: string): string {
  return s.replace(/^-/, "−");
}

export function fmt1(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  return toTypographicMinus(fmt1Cache.format(value));
}

export function fmtN(value: number | null | undefined, decimals: number): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  if (decimals === 0) return toTypographicMinus(intFormatter.format(value));
  if (decimals === 1) return toTypographicMinus(fmt1Cache.format(value));
  if (decimals === 2) return toTypographicMinus(fmt2Cache.format(value));
  return toTypographicMinus(decimalFormatter(decimals).format(value));
}

export function fmtInt(value: number | null | undefined): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  return toTypographicMinus(intFormatter.format(Math.round(value)));
}

export function fmtSigned(value: number | null | undefined, decimals = 1): string {
  if (value === null || value === undefined || Number.isNaN(value)) return "—";
  const formatted = fmtN(Math.abs(value), decimals);
  if (value > 0) return `+${formatted}`;
  if (value < 0) return `−${formatted}`;
  return formatted;
}

export function fmtPctDelta(pct: number | null | undefined): string {
  if (pct === null || pct === undefined || Number.isNaN(pct)) return "—";
  const abs = fmtInt(Math.abs(pct));
  if (pct > 0) return `${abs}% mais`;
  if (pct < 0) return `${abs}% menos`;
  return "na média";
}

// "2026-07-22" -> "22/07/2026" sem passar por Date (evita deslocamento de fuso).
export function formatarDataISO(iso: string | null | undefined): string {
  if (iso === null || iso === undefined || iso === "") return "—";
  const [ano, mes, dia] = iso.split("-");
  if (ano === undefined || mes === undefined || dia === undefined) return iso;
  return `${dia}/${mes}/${ano}`;
}

// "2026-07-22" -> "22/07"
export function formatarDiaMesISO(iso: string | null | undefined): string {
  if (iso === null || iso === undefined || iso === "") return "—";
  const parts = iso.split("-");
  if (parts.length < 3) return iso;
  return `${parts[2]}/${parts[1]}`;
}

// "2026-07" -> "07/2026"
export function formatarMesISO(ym: string | null | undefined): string {
  if (ym === null || ym === undefined || ym === "") return "—";
  const [ano, mes] = ym.split("-");
  if (ano === undefined || mes === undefined) return ym;
  return `${mes}/${ano}`;
}

// "2026-12-20" e "2026-12-26" -> "20 a 26 de dezembro de 2026"
const MESES_PT = [
  "janeiro", "fevereiro", "março", "abril", "maio", "junho",
  "julho", "agosto", "setembro", "outubro", "novembro", "dezembro",
];

export function formatarPeriodoExtenso(inicio: string, fim: string): string {
  const [a1, m1, d1] = inicio.split("-").map((s) => Number.parseInt(s, 10));
  const [a2, m2, d2] = fim.split("-").map((s) => Number.parseInt(s, 10));
  if (!a1 || !m1 || !d1 || !a2 || !m2 || !d2) {
    return `${formatarDataISO(inicio)} a ${formatarDataISO(fim)}`;
  }
  const mes1 = MESES_PT[m1 - 1] ?? "";
  const mes2 = MESES_PT[m2 - 1] ?? "";
  if (a1 === a2 && m1 === m2) {
    return `${d1} a ${d2} de ${mes2} de ${a2}`;
  }
  if (a1 === a2) {
    return `${d1} de ${mes1} a ${d2} de ${mes2} de ${a2}`;
  }
  return `${d1} de ${mes1} de ${a1} a ${d2} de ${mes2} de ${a2}`;
}

// Gera slug URL-safe idêntico ao backend Go (api/internal/slug/slug.go).
export function slugifyCity(name: string): string {
  return name
    .trim()
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}
