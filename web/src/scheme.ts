/**
 * The color scheme: the system's, or light or dark whatever the system says. Kept in this
 * browser, and set on the page by a script in its head before it is drawn; this is the same, for
 * a choice made while it is open.
 */

export type Scheme = "system" | "light" | "dark";

const key = "scheme";

/** What the browser's address bar is drawn in, as the page's background in each scheme. */
const bars = { light: "#ffffff", dark: "#202226" };

export function readScheme(): Scheme {
  try {
    const s = localStorage.getItem(key);
    return s === "light" || s === "dark" ? s : "system";
  } catch {
    return "system";
  }
}

export function setScheme(scheme: Scheme) {
  try {
    if (scheme === "system") localStorage.removeItem(key);
    else localStorage.setItem(key, scheme);
  } catch {
    // Storage refused, as in a private window: the choice holds until the page is left.
  }
  const root = document.documentElement;
  if (scheme === "system") delete root.dataset.scheme;
  else root.dataset.scheme = scheme;
  // Each theme-color is for one system scheme; one chosen colors the bar whatever the system's.
  for (const meta of document.querySelectorAll<HTMLMetaElement>(
    'meta[name="theme-color"]',
  )) {
    const own = meta.media.includes("dark") ? bars.dark : bars.light;
    meta.content = scheme === "system" ? own : bars[scheme];
  }
}
