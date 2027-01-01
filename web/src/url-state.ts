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

export interface RequestToken {
  signal: AbortSignal;
  isCurrent: () => boolean;
  finish: () => void;
}

export interface RequestController {
  nextSignal: () => AbortSignal;
  begin: (onBusy?: (busy: boolean) => void) => RequestToken;
  abort: () => void;
}

export function createRequestController(): RequestController {
  let current: AbortController | null = null;
  let seq = 0;

  const begin = (onBusy?: (busy: boolean) => void): RequestToken => {
    current?.abort();
    const mySeq = ++seq;
    const ctrl = new AbortController();
    current = ctrl;
    onBusy?.(true);
    return {
      signal: ctrl.signal,
      isCurrent: () => mySeq === seq,
      finish: () => {
        if (mySeq === seq) {
          onBusy?.(false);
        }
      },
    };
  };

  return {
    nextSignal() {
      return begin().signal;
    },
    begin,
    abort() {
      seq++;
      current?.abort();
      current = null;
    },
  };
}

export function isAbortError(err: unknown): boolean {
  return err instanceof DOMException && err.name === "AbortError";
}
