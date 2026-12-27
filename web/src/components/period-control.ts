// Componente de controle de período (botões de 7, 30 e 90 dias ajustados aos limites do endpoint).

export interface PeriodControlOptions {
  options?: number[];
  initial: number;
  onChange: (days: number) => void;
}

export interface PeriodControlHandle {
  setValue: (days: number) => void;
  getValue: () => number;
}

export function mountPeriodControl(
  container: HTMLElement | null,
  opts: PeriodControlOptions,
): PeriodControlHandle {
  const values = opts.options ?? [7, 30, 90];
  let current = values.includes(opts.initial) ? opts.initial : (values[0] ?? 7);

  if (container === null) {
    return {
      setValue(d: number) { current = d; },
      getValue() { return current; },
    };
  }

  container.className = "period-group";
  container.setAttribute("role", "group");
  if (!container.hasAttribute("aria-label")) {
    container.setAttribute("aria-label", "Período em dias");
  }
  container.replaceChildren();

  const buttons = new Map<number, HTMLButtonElement>();
  const syncPressed = () => {
    for (const [val, btn] of buttons) {
      btn.setAttribute("aria-pressed", String(val === current));
    }
  };

  for (const days of values) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "period-btn";
    btn.textContent = `${days} dias`;
    btn.setAttribute("aria-pressed", String(days === current));
    btn.addEventListener("click", () => {
      if (current === days) return;
      current = days;
      syncPressed();
      opts.onChange(days);
    });
    buttons.set(days, btn);
    container.appendChild(btn);
  }

  return {
    setValue(days: number) {
      if (values.includes(days)) {
        current = days;
        syncPressed();
      }
    },
    getValue() {
      return current;
    },
  };
}
