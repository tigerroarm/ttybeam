import { parseViewerSession, type ViewerSession } from "./protocol";

type PastedLink =
  | { ok: true; pathname: string; search: string; session: ViewerSession }
  | { ok: false; error: "invalid" | "different_viewer" };

// This is a local recovery action, never a redirect: the currently trusted
// viewer may accept a complete link from its own origin only.
export function parsePastedShareLink(value: string, viewerOrigin: string): PastedLink {
  let url: URL;
  try {
    url = new URL(value.trim());
  } catch {
    return { ok: false, error: "invalid" };
  }
  if (url.protocol !== "https:" && url.protocol !== "http:") return { ok: false, error: "invalid" };
  if (url.origin !== viewerOrigin) return { ok: false, error: "different_viewer" };
  if (url.username || url.password || !/^\/t(?:\/|$)/.test(url.pathname)) {
    return { ok: false, error: "invalid" };
  }
  const parsed = parseViewerSession(url.pathname, url.search, url.hash);
  if (!parsed.ok) return { ok: false, error: "invalid" };
  const retained = new URLSearchParams();
  const embed = url.searchParams.get("embed");
  const lang = url.searchParams.get("lang");
  if (embed === "wave") retained.set("embed", "wave");
  if (lang) retained.set("lang", lang);
  const search = retained.toString();
  // Keep Wave embed and language; drop arbitrary query parameters and the fragment.
  return { ok: true, pathname: "/t/" + parsed.session.roomId, search: search ? `?${search}` : "", session: parsed.session };
}
