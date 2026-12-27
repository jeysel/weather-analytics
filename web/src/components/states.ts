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
