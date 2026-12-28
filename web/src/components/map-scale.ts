// Cálculo puro das 5 classes equilibradas do mapa coroplético (spec 044).
// Módulo sem dependência de DOM/ECharts para permitir testes unitários diretos em Node.

export interface MapPiece {
  min?: number;
  max?: number;
  lt?: number;
  gt?: number;
  lte?: number;
  gte?: number;
  label: string;
  color: string;
}

function fmtCut(v: number, signed: boolean): string {
  const rounded = Math.abs(v - Math.round(v)) < 1e-6 ? Math.round(v) : Number(v.toFixed(1));
  const absTxt = String(Math.abs(rounded)).replace(".", ",");
  if (!signed) return rounded < 0 ? `−${absTxt}` : absTxt;
  if (rounded > 0) return `+${absTxt}`;
  if (rounded < 0) return `−${absTxt}`;
  return "0";
}

function roundCut(v: number, span: number): number {
  if (span <= 6) return Number((Math.round(v * 2) / 2).toFixed(1));
  if (span <= 25) return Math.round(v);
  if (span <= 80) return Math.round(v / 5) * 5;
  return Math.round(v / 10) * 10;
}

// Calcula 5 classes cobrindo [min, max] dos valores exibidos sem que nenhuma classe
// reúna mais de 40% dos municípios, salvo quando os valores são quase iguais (spec 044).
export function buildRoundedPieces(
  values: (number | null | undefined)[],
  colors: readonly string[],
  unit: string,
  opts: { signed?: boolean; floorZero?: boolean } = {},
): MapPiece[] {
  const valid = values
    .filter((v): v is number => typeof v === "number" && Number.isFinite(v))
    .sort((a, b) => a - b);

  const signed = opts.signed === true;
  if (valid.length === 0) {
    return [
      { lt: 1, label: "menos de 1", color: colors[0] ?? "#E3EEF3" },
      { gte: 1, lt: 2, label: "1 a 2", color: colors[1] ?? "#B4D2E2" },
      { gte: 2, lt: 3, label: "2 a 3", color: colors[2] ?? "#74A9C9" },
      { gte: 3, lt: 4, label: "3 a 4", color: colors[3] ?? "#33779F" },
      { gte: 4, label: `4 ou mais\u00A0${unit}`, color: colors[4] ?? "#10405F" },
    ];
  }

  const minV = valid[0]!;
  const maxV = valid[valid.length - 1]!;
  const span = maxV - minV;

  // Caso degenerado: valores praticamente iguais
  if (span < 0.2) {
    const c = roundCut(minV, 1);
    return [
      { lt: c - 2, label: `menos de ${fmtCut(c - 2, signed)}`, color: colors[0]! },
      { gte: c - 2, lt: c - 1, label: `${fmtCut(c - 2, signed)} a ${fmtCut(c - 1, signed)}`, color: colors[1]! },
      { gte: c - 1, lte: c + 1, label: `${fmtCut(c - 1, signed)} a ${fmtCut(c + 1, signed)}`, color: colors[2]! },
      { gt: c + 1, lte: c + 2, label: `${fmtCut(c + 1, signed)} a ${fmtCut(c + 2, signed)}`, color: colors[3]! },
      { gt: c + 2, label: `acima de ${fmtCut(c + 2, signed)}\u00A0${unit}`, color: colors[4]! },
    ];
  }

  // Quantis 20%, 40%, 60%, 80% garantem equilíbrio (<= 40% por faixa) cobrindo [min, max].
  const qAt = (p: number) => valid[Math.min(valid.length - 1, Math.floor(valid.length * p))]!;
  let cuts = [qAt(0.2), qAt(0.4), qAt(0.6), qAt(0.8)].map((v) => roundCut(v, span));

  const minDelta = span <= 6 ? 0.5 : 1;
  for (let i = 1; i < cuts.length; i++) {
    if (cuts[i]! <= cuts[i - 1]!) {
      cuts[i] = Number((cuts[i - 1]! + minDelta).toFixed(1));
    }
  }

  const maxBucketShare = (cs: number[]) => {
    const counts = [0, 0, 0, 0, 0];
    for (const v of valid) {
      if (v < cs[0]!) counts[0]!++;
      else if (v < cs[1]!) counts[1]!++;
      else if (v < cs[2]!) counts[2]!++;
      else if (v < cs[3]!) counts[3]!++;
      else counts[4]!++;
    }
    return Math.max(...counts) / valid.length;
  };

  if (maxBucketShare(cuts) > 0.40) {
    const rawCuts = [qAt(0.2), qAt(0.4), qAt(0.6), qAt(0.8)].map((v) => Number(v.toFixed(1)));
    for (let i = 1; i < rawCuts.length; i++) {
      if (rawCuts[i]! <= rawCuts[i - 1]!) {
        rawCuts[i] = Number((rawCuts[i - 1]! + 0.1).toFixed(1));
      }
    }
    if (maxBucketShare(rawCuts) < maxBucketShare(cuts)) {
      cuts = rawCuts;
    }
  }

  const [c1, c2, c3, c4] = cuts as [number, number, number, number];
  const f = (v: number) => fmtCut(v, signed);
  const loLbl = fmtCut(minV, signed);
  const hiLbl = fmtCut(maxV, signed);

  return [
    { lt: c1, label: `${loLbl} a ${f(c1)}`, color: colors[0]! },
    { gte: c1, lt: c2, label: `${f(c1)} a ${f(c2)}`, color: colors[1]! },
    { gte: c2, lt: c3, label: `${f(c2)} a ${f(c3)}`, color: colors[2]! },
    { gte: c3, lt: c4, label: `${f(c3)} a ${f(c4)}`, color: colors[3]! },
    { gte: c4, label: `${f(c4)} a ${hiLbl}\u00A0${unit}`, color: colors[4]! },
  ];
}

// Classes de contagens inteiras (ex.: dias sem chuva): cada classe vai do menor ao maior
// valor presente nela, então os rótulos não se sobrepõem ("0", "1", "2", "3 a 7") e
// nenhuma classe fica vazia. Com poucos valores distintos, há menos de 5 classes.
export function buildIntegerPieces(
  values: (number | null | undefined)[],
  colors: readonly string[],
  unit: { one: string; many: string },
): MapPiece[] {
  const counts = new Map<number, number>();
  for (const v of values) {
    if (typeof v !== "number" || !Number.isFinite(v)) continue;
    counts.set(Math.round(v), (counts.get(Math.round(v)) ?? 0) + 1);
  }
  const distinct = [...counts.keys()].sort((a, b) => a - b);
  if (distinct.length === 0) return [{ gte: 0, label: "sem dado", color: colors[0]! }];

  // Divide os valores distintos em grupos contíguos o mais equilibrados possível
  // (menor soma dos quadrados do número de municípios por classe).
  const k = Math.min(colors.length, distinct.length);
  const n = distinct.length;
  const acc = [0];
  for (const v of distinct) acc.push(acc[acc.length - 1]! + counts.get(v)!);
  const best = Array.from({ length: k + 1 }, () => new Array<number>(n + 1).fill(Infinity));
  const from = Array.from({ length: k + 1 }, () => new Array<number>(n + 1).fill(0));
  best[0]![0] = 0;
  for (let g = 1; g <= k; g++) {
    for (let end = g; end <= n; end++) {
      for (let start = g - 1; start < end; start++) {
        const cost = best[g - 1]![start]! + (acc[end]! - acc[start]!) ** 2;
        if (cost < best[g]![end]!) {
          best[g]![end] = cost;
          from[g]![end] = start;
        }
      }
    }
  }
  const groups: [number, number][] = [];
  for (let g = k, end = n; g > 0; g--) {
    const start = from[g]![end]!;
    groups.unshift([distinct[start]!, distinct[end - 1]!]);
    end = start;
  }

  return groups.map(([lo, hi], i) => {
    const range = lo === hi ? String(lo) : `${lo} a ${hi}`;
    const suffix = i === k - 1 ? `\u00A0${hi === 1 ? unit.one : unit.many}` : "";
    // Espalha as cores pela escala inteira quando há menos classes que cores.
    const colorIdx = k === 1 ? 0 : Math.round((i * (colors.length - 1)) / (k - 1));
    return { gte: lo, lte: hi, label: range + suffix, color: colors[colorIdx]! };
  });
}
