const STORAGE_KEY = "litemedia_lang";
const dicts = {};
let currentLang = localStorage.getItem(STORAGE_KEY) || "ru";

export function getLang() {
  return currentLang;
}

export async function loadLang(lang) {
  const safe = lang === "en" ? "en" : "ru";
  if (!dicts[safe]) {
    const res = await fetch(`/locales/${safe}.json?v=5`, { cache: "no-store" });
    if (!res.ok) throw new Error(`Failed to load locale ${safe}`);
    dicts[safe] = await res.json();
  }
  currentLang = safe;
  localStorage.setItem(STORAGE_KEY, safe);
  document.documentElement.lang = safe;
  return safe;
}

export function t(key, vars = null) {
  const d = dicts[currentLang] || {};
  let s = d[key] ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) {
      s = s.replaceAll(`{${k}}`, String(v));
    }
  }
  return s;
}

export function applyI18n(root = document) {
  root.querySelectorAll("[data-i18n]").forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });
  root.querySelectorAll("[data-i18n-placeholder]").forEach((el) => {
    el.setAttribute("placeholder", t(el.dataset.i18nPlaceholder));
  });
  root.querySelectorAll("[data-i18n-title]").forEach((el) => {
    el.setAttribute("title", t(el.dataset.i18nTitle));
  });
}
