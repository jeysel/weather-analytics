// Componentes de estado: vazio, erro com "Tentar de novo" e esqueleto de carregamento (spec 042).

export function renderEmptyState(container: HTMLElement | null, message: string): void {
  if (container === null) return;
  container.hidden = false;
  container.replaceChildren();
  const box = document.createElement("div");
  box.className = "notice";
  box.setAttribute("role", "status");
  box.textContent = message;
  container.appendChild(box);
}

export function renderErrorState(
  container: HTMLElement | null,
  message: string,
  onRetry?: () => void,
): void {
  if (container === null) return;
  container.hidden = false;
  container.replaceChildren();

  const box = document.createElement("div");
  box.className = "notice notice--error";
  box.setAttribute("role", "alert");

  const span = document.createElement("span");
  span.textContent = message;
  box.appendChild(span);

  if (onRetry !== undefined) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "btn";
    btn.textContent = "Tentar de novo";
    btn.addEventListener("click", onRetry);
    box.appendChild(btn);
  }
  container.appendChild(box);
}

export function renderSkeleton(container: HTMLElement | null, lines = 3, tall = false): void {
  if (container === null) return;
  container.hidden = false;
  container.replaceChildren();
  const wrap = document.createElement("div");
  wrap.setAttribute("aria-busy", "true");
  wrap.setAttribute("aria-label", "Carregando dados");
  if (tall) {
    const block = document.createElement("div");
    block.className = "skeleton skeleton--tall";
    wrap.appendChild(block);
  } else {
    for (let i = 0; i < lines; i++) {
      const line = document.createElement("div");
      line.className = "skeleton";
      line.style.width = i === lines - 1 ? "65%" : "100%";
      wrap.appendChild(line);
    }
  }
  container.appendChild(wrap);
}

export function clearState(container: HTMLElement | null): void {
  if (container === null) return;
  container.hidden = true;
  container.replaceChildren();
}

export interface LoadingFeedback {
  setBusy: (busy: boolean) => void;
}

// Sinaliza recarga de filtros sem salto de layout: mantém aria-busy imediato e,
// após delayMs (padrão 150 ms), esmaece apenas a área de resultados e exibe
// "Atualizando dados" em role="status" (spec 051).
export function createLoadingFeedback(
  mainEl: HTMLElement | null,
  delayMs = 150,
): LoadingFeedback {
  let timer: ReturnType<typeof setTimeout> | null = null;
  let statusEl: HTMLDivElement | null = null;
  let hasCompletedOnce = false;

  const ensureStatus = (): HTMLDivElement | null => {
    if (mainEl === null) return null;
    if (statusEl === null) {
      statusEl = document.createElement("div");
      statusEl.className = "reload-status";
      statusEl.setAttribute("role", "status");
      statusEl.setAttribute("aria-live", "polite");
      statusEl.hidden = true;
      mainEl.appendChild(statusEl);
    }
    return statusEl;
  };

  return {
    setBusy(busy: boolean) {
      if (mainEl === null) return;
      if (busy) {
        mainEl.setAttribute("aria-busy", "true");
        if (!hasCompletedOnce || mainEl.classList.contains("is-reloading") || timer !== null) {
          return;
        }
        timer = setTimeout(() => {
          timer = null;
          mainEl.classList.add("is-reloading");
          const el = ensureStatus();
          if (el !== null) {
            el.textContent = "Atualizando dados";
            el.hidden = false;
          }
        }, delayMs);
      } else {
        hasCompletedOnce = true;
        if (timer !== null) {
          clearTimeout(timer);
          timer = null;
        }
        mainEl.removeAttribute("aria-busy");
        mainEl.classList.remove("is-reloading");
        if (statusEl !== null) {
          statusEl.textContent = "";
          statusEl.hidden = true;
        }
      }
    },
  };
}
