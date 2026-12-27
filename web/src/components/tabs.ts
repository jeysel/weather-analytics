// Componente de abas acessíveis com navegação por teclado (setas esquerda/direita).

export interface TabsHandle {
  select: (name: string, notify?: boolean) => void;
  current: () => string;
}

export function initTabs(
  root: ParentNode = document,
  onShow?: (name: string) => void,
): TabsHandle {
  const buttons = Array.from(root.querySelectorAll<HTMLButtonElement>(".tab-btn[data-tab]"));
  const names = buttons.map((b) => b.dataset.tab).filter((n): n is string => n !== undefined);
  let active = buttons.find((b) => b.getAttribute("aria-selected") === "true")?.dataset.tab ?? names[0] ?? "";

  const select = (target: string, notify = true) => {
    if (!names.includes(target)) return;
    active = target;
    for (const btn of buttons) {
      const isSelected = btn.dataset.tab === target;
      btn.setAttribute("aria-selected", String(isSelected));
      btn.tabIndex = isSelected ? 0 : -1;
    }
    for (const name of names) {
      const panel = document.getElementById(`tab-${name}`);
      if (panel !== null) panel.hidden = name !== target;
    }
    if (notify && onShow !== undefined) onShow(target);
  };

  buttons.forEach((btn, idx) => {
    btn.addEventListener("click", () => {
      if (btn.dataset.tab !== undefined) select(btn.dataset.tab, true);
    });
    btn.addEventListener("keydown", (ev) => {
      if (ev.key === "ArrowRight" || ev.key === "ArrowLeft") {
        ev.preventDefault();
        const nextIdx = ev.key === "ArrowRight"
          ? (idx + 1) % buttons.length
          : (idx - 1 + buttons.length) % buttons.length;
        const nextBtn = buttons[nextIdx];
        if (nextBtn?.dataset.tab !== undefined) {
          select(nextBtn.dataset.tab, true);
          nextBtn.focus();
        }
      }
    });
  });

  if (active !== "") select(active, false);

  return {
    select,
    current: () => active,
  };
}
