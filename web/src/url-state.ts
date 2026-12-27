// Sincronização de filtros na URL (com suporte ao botão Voltar) e cancelamento de requisições (spec 042).

export function buildSearchString(params: Record<string, string | null | undefined>): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== null && v !== undefined && v !== "") {
      qs.set(k, v);
    }
  }
  const str = qs.toString();
  return str === "" ? "" : `?${str}`;
}

export function readUrlParams(search: string = window.location.search): URLSearchParams {
  return new URLSearchParams(search);
}

export function syncUrlParams(
  params: Record<string, string | null | undefined>,
  mode: "push" | "replace" = "push",
): void {
  const nextSearch = buildSearchString(params);
  const nextUrl = `${window.location.pathname}${nextSearch}`;
  if (`${window.location.pathname}${window.location.search}` === nextUrl) return;
  if (mode === "push") {
    window.history.pushState(null, "", nextUrl);
  } else {
    window.history.replaceState(null, "", nextUrl);
  }
}

export function onUrlPop(handler: (params: URLSearchParams) => void): () => void {
  const listener = () => handler(readUrlParams());
  window.addEventListener("popstate", listener);
  return () => window.removeEventListener("popstate", listener);
}

export interface RequestController {
  nextSignal: () => AbortSignal;
  abort: () => void;
}

export function createRequestController(): RequestController {
  let current: AbortController | null = null;
  return {
    nextSignal() {
      current?.abort();
      current = new AbortController();
      return current.signal;
    },
    abort() {
      current?.abort();
      current = null;
    },
  };
}

export function isAbortError(err: unknown): boolean {
  return err instanceof DOMException && err.name === "AbortError";
}
