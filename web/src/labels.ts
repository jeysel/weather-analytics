// Rótulos e escalas compartilhados do frontend (specs 014, 040, 042).
// Paridade exata chave -> valor com api/internal/labels/labels.go (testado em labels_test.go).

export const ALERT_TYPE_PT: Record<string, string> = {
  cold_anomaly: "Anomalia de Frio",
  precip_anomaly: "Anomalia de Precipitação",
  heat_anomaly: "Anomalia de Calor",
  heavy_rain: "Chuva Forte",
  extreme_heat: "Calor extremo",
  frost: "Geada",
  high_winds: "Vento forte",
  extreme_uv: "UV extremo",
};

export const SEVERITY_PT: Record<string, string> = {
  critical: "Crítica",
  high: "Alta",
  medium: "Média",
  low: "Baixa",
};

export const CLASS_LABELS_PT: Record<string, string> = {
  dry: "Seco",
  light: "Leve",
  moderate: "Moderado",
  heavy: "Forte",
  extreme: "Extremo",
};

export const CLASS_LIMITS_PT: Record<string, string> = {
  dry: "0 mm",
  light: "> 0 a < 5 mm",
  moderate: "5 a < 20 mm",
  heavy: "20 a < 50 mm",
  extreme: "≥ 50 mm",
};

export const EXTREME_ALERT_TYPES = new Set([
  "extreme_heat",
  "frost",
  "heavy_rain",
  "high_winds",
  "extreme_uv",
]);

export const ANOMALY_ALERT_TYPES = new Set([
  "heat_anomaly",
  "cold_anomaly",
  "precip_anomaly",
]);

export const HEAT_SCALE = ["#F8E3BF", "#F2BC7C", "#E38645", "#C04E24", "#74190F"] as const;
export const RAIN_SCALE = ["#E3EEF3", "#B4D2E2", "#74A9C9", "#33779F", "#10405F"] as const;
export const DIVERGING_SCALE = ["#10405F", "#74A9C9", "#E8EFED", "#E38645", "#74190F"] as const;

export const CLASS_COLORS: Record<string, string> = {
  dry: "#CBD6D3",
  light: "#B4D2E2",
  moderate: "#74A9C9",
  heavy: "#33779F",
  extreme: "#10405F",
};

export function sevColor(severity: string, dark = false): string {
  if (dark) {
    switch (severity) {
      case "critical": return "#FF9C85";
      case "high": return "#F0805F";
      case "medium": return "#D9B44A";
      default: return "#A9BAB6";
    }
  }
  switch (severity) {
    case "critical": return "#74190F";
    case "high": return "#A8321C";
    case "medium": return "#8A5A00";
    default: return "#4A5B57";
  }
}
