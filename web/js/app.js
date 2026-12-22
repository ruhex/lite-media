import { api, setUnauthorizedHandler } from "./api.js?v=5";
import { applyI18n, getLang, loadLang, t } from "./i18n.js?v=5";
import { hydrateIcons, icon } from "./icons.js?v=5";
import { formatBytes, formatDuration, TheaterPlayer } from "./player.js?v=5";

const PAGE_SIZE = 80;

const state = {
  authRequired: true,
  folder: "",
  q: "",
  filter: "all",
  sort: "recent",
  flat: false,
  library: null,
  items: [],
  hasMore: false,
  loadingMore: false,
  continueItems: [],
  browseSeq: 0,
};

const els = {
  loginView: document.getElementById("login-view"),
  loginForm: document.getElementById("login-form"),
  loginUser: document.getElementById("login-user"),
  loginPass: document.getElementById("login-pass"),
  loginError: document.getElementById("login-error"),
  appView: document.getElementById("app-view"),
  brandHome: document.getElementById("brand-home"),
  searchInput: document.getElementById("search-input"),
  searchClear: document.getElementById("search-clear"),
  btnPairTv: document.getElementById("btn-pair-tv"),
  btnRescan: document.getElementById("btn-rescan"),
  btnLang: document.getElementById("btn-lang"),
  btnLogout: document.getElementById("btn-logout"),
  pairModal: document.getElementById("pair-modal"),
  pairClose: document.getElementById("pair-close"),
  pairForm: document.getElementById("pair-form"),
  pairCode: document.getElementById("pair-code"),
  pairError: document.getElementById("pair-error"),
  deleteModal: document.getElementById("delete-modal"),
  deleteClose: document.getElementById("delete-close"),
  deleteName: document.getElementById("delete-name"),
  deleteCancel: document.getElementById("delete-cancel"),
  deleteConfirm: document.getElementById("delete-confirm"),
  continueSection: document.getElementById("continue-section"),
  continueRail: document.getElementById("continue-rail"),
  breadcrumbs: document.getElementById("breadcrumbs"),
  filterPills: document.getElementById("filter-pills"),
  btnFlatToggle: document.getElementById("btn-flat-toggle"),
  flatLabel: document.getElementById("flat-label"),
  sortSelect: document.getElementById("sort-select"),
  foldersSection: document.getElementById("folders-section"),
  foldersCount: document.getElementById("folders-count"),
  foldersGrid: document.getElementById("folders-grid"),
  videosCount: document.getElementById("videos-count"),
  videosGrid: document.getElementById("videos-grid"),
  emptyState: document.getElementById("empty-state"),
  emptyText: document.getElementById("empty-text"),
  footerStats: document.getElementById("footer-stats"),
  toast: document.getElementById("toast"),
};

let toastTimer = null;
function showToast(msg) {
  els.toast.textContent = msg;
  els.toast.classList.remove("hidden");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => els.toast.classList.add("hidden"), 2600);
}

const player = new TheaterPlayer({
  onCloseItem: (id) => refreshSingleItemInPlace(id),
  onItemMutated: (id) => refreshSingleItemInPlace(id),
  onRequestDelete: (id, name) => openDeleteConfirm(id, name),
  onToast: showToast,
});

let pendingDeleteId = null;

function openDeleteConfirm(id, name) {
  pendingDeleteId = id;
  els.deleteName.textContent = name || id;
  els.deleteConfirm.disabled = false;
  els.deleteModal.classList.remove("hidden");
}

function closeDeleteConfirm() {
  pendingDeleteId = null;
  els.deleteModal.classList.add("hidden");
}

async function confirmDeleteMedia() {
  const id = pendingDeleteId;
  if (!id) return;
  els.deleteConfirm.disabled = true;
  try {
    const res = await api.deleteMedia(id);
    closeDeleteConfirm();
    player.closeAfterDelete(id);

    // Remove card immediately from both main grid and Continue Watching without resetting scroll
    state.items = state.items.filter((it) => it.id !== id);
    state.continueItems = state.continueItems.filter((it) => it.id !== id);
    els.videosGrid.querySelector(`.media-card[data-id="${CSS.escape(id)}"]`)?.remove();
    renderContinueWatching();

    if (state.library) {
      if (state.library.total_items > 0) state.library.total_items--;
      if (state.library.total_videos > 0) state.library.total_videos--;
      els.videosCount.textContent = state.library.total_items > 0 ? t("meta.videosCount", { n: state.library.total_items }) : "";
      els.footerStats.textContent = t("meta.footerTotal", { count: state.library.total_videos || 0, size: formatBytes(state.library.total_size || 0) });
    }
    const isEmpty = state.items.length === 0 && (state.library?.folders?.length || 0) === 0;
    els.emptyState.classList.toggle("hidden", !isEmpty);

    if (res?.torrent_action === "deleted_torrent") showToast(t("delete.doneTorrent"));
    else if (res?.torrent_action === "paused_torrent") showToast(t("delete.donePaused"));
    else showToast(t("delete.doneFile"));
  } catch (err) {
    showToast(err.message || "Delete failed");
  } finally {
    els.deleteConfirm.disabled = false;
  }
}

function showLogin() {
  els.appView.classList.add("hidden");
  els.loginView.classList.remove("hidden");
  els.loginPass.value = "";
  setTimeout(() => els.loginPass.focus(), 50);
}

function showApp() {
  els.loginView.classList.add("hidden");
  els.appView.classList.remove("hidden");
  els.btnLogout.classList.toggle("hidden", !state.authRequired);
}

function resolutionLabel(h) {
  if (h >= 2100) return "4K";
  if (h >= 1400) return "1440p";
  if (h >= 1000) return "1080p";
  if (h >= 700) return "720p";
  if (h >= 460) return "480p";
  return "";
}

function escapeHTML(str) {
  return String(str).replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function renderMediaCard(item, showResume = false) {
  const dur = item.meta?.duration_sec || 0;
  const res = resolutionLabel(item.meta?.height || 0);
  const pct = dur > 0 && item.position_sec > 0 ? Math.min(100, (item.position_sec / dur) * 100) : 0;
  const subParts = [];
  if (showResume && item.position_sec > 5) {
    subParts.push(`<span>${escapeHTML(t("meta.resumeAt", { time: formatDuration(item.position_sec) }))}</span>`);
  }
  if (res) subParts.push(`<span>${res}</span>`);
  if (item.folder && (state.flat || state.q || state.filter !== "all" || showResume)) {
    subParts.push(`<span>${escapeHTML(item.folder)}</span>`);
  }
  subParts.push(`<span>${escapeHTML(formatBytes(item.size))}</span>`);

  const statusIcons = [];
  if (item.favorite) statusIcons.push(`<span class="badge-star">★</span>`);
  if (item.watched) statusIcons.push(`<span class="badge-check">✓</span>`);

  return `
    <article class="media-card" data-id="${escapeHTML(item.id)}">
      <button type="button" class="card-poster-btn" data-action="play" data-id="${escapeHTML(item.id)}">
        <img src="/api/v1/thumb/${encodeURIComponent(item.id)}" alt="" loading="lazy" decoding="async" onerror="this.style.opacity='0'">
        ${statusIcons.length ? `<span class="badge-tr">${statusIcons.join("")}</span>` : ""}
        ${dur > 0 ? `<span class="badge-br">${escapeHTML(formatDuration(dur))}</span>` : ""}
        ${pct > 1 && !item.watched ? `<div class="card-progress-track"><div class="card-progress-fill" style="width:${pct.toFixed(1)}%"></div></div>` : ""}
      </button>
      <div class="card-body">
        <div class="card-meta-col">
          <h3 class="card-title" data-action="play" data-id="${escapeHTML(item.id)}" title="${escapeHTML(item.name)}">${escapeHTML(item.name)}</h3>
          <div class="card-sub">${subParts.join('<span class="card-sub-dot">·</span>')}</div>
        </div>
        <div class="card-actions">
          <button type="button" class="card-del-btn" data-action="delete" data-id="${escapeHTML(item.id)}" data-name="${escapeHTML(item.name)}" title="${escapeHTML(t("player.delete"))}">
            ${icon("trash")}
          </button>
          <button type="button" class="card-fav-btn ${item.favorite ? "is-fav" : ""}" data-action="fav" data-id="${escapeHTML(item.id)}" data-fav="${item.favorite ? "1" : "0"}" title="${escapeHTML(t("player.favorite"))}">
            ${icon(item.favorite ? "starFilled" : "star")}
          </button>
        </div>
      </div>
    </article>
  `;
}

function renderContinueWatching() {
  const show = state.continueItems.length > 0 && !state.folder && !state.q && state.filter === "all";
  els.continueSection.classList.toggle("hidden", !show);
  if (!show) return;
  els.continueRail.innerHTML = state.continueItems.map((it) => renderMediaCard(it, true)).join("");
}

function renderBreadcrumbs() {
  const segs = state.folder ? state.folder.split("/") : [];
  const parts = [
    `<button type="button" class="crumb-btn ${segs.length === 0 ? "current" : ""}" data-folder="">${escapeHTML(t("nav.home"))}</button>`,
  ];
  let acc = "";
  segs.forEach((seg, idx) => {
    acc = acc ? `${acc}/${seg}` : seg;
    const isLast = idx === segs.length - 1;
    parts.push(`<span class="crumb-sep">/</span>`);
    parts.push(`<button type="button" class="crumb-btn ${isLast ? "current" : ""}" data-folder="${escapeHTML(acc)}">${escapeHTML(seg)}</button>`);
  });
  els.breadcrumbs.innerHTML = parts.join("");
}

function renderLibrary() {
  const lib = state.library;
  if (!lib) return;

  renderBreadcrumbs();
  renderContinueWatching();

  const folders = lib.folders || [];
  const items = state.items;
  const totalItems = lib.total_items ?? items.length;

  els.foldersSection.classList.toggle("hidden", folders.length === 0);
  if (folders.length > 0) {
    els.foldersCount.textContent = t("meta.foldersCount", { n: folders.length });
    els.foldersGrid.innerHTML = folders.map((f) => `
      <button type="button" class="folder-card" data-folder="${escapeHTML(f.path)}">
        <div class="folder-thumb">
          ${f.cover_id ? `<img src="/api/v1/thumb/${encodeURIComponent(f.cover_id)}" alt="" loading="lazy" decoding="async" onerror="this.remove()">` : ""}
          <span class="folder-ico">${icon("folder")}</span>
        </div>
        <div class="folder-info">
          <div class="folder-name" title="${escapeHTML(f.name)}">${escapeHTML(f.name)}</div>
          <div class="folder-sub">${escapeHTML(t("meta.videosCount", { n: f.video_count }))} · ${escapeHTML(formatBytes(f.total_size))}</div>
        </div>
      </button>
    `).join("");
  }

  els.videosCount.textContent = totalItems > 0 ? t("meta.videosCount", { n: totalItems }) : "";
  els.videosGrid.innerHTML = items.map((it) => renderMediaCard(it, false)).join("");

  const isEmpty = items.length === 0 && folders.length === 0;
  els.emptyState.classList.toggle("hidden", !isEmpty);
  if (isEmpty) {
    if (state.q) els.emptyText.textContent = t("empty.search");
    else if (state.filter === "favorites") els.emptyText.textContent = t("empty.favorites");
    else if (state.filter === "unwatched") els.emptyText.textContent = t("empty.unwatched");
    else els.emptyText.textContent = t("empty.library");
  }

  els.btnRescan.classList.toggle("spinning", !!lib.scanning);
  const totalText = t("meta.footerTotal", { count: lib.total_videos || 0, size: formatBytes(lib.total_size || 0) });
  els.footerStats.textContent = lib.scanning ? `${totalText} · ${t("meta.scanning")}` : totalText;

  els.btnFlatToggle.classList.toggle("active", state.flat);
  els.flatLabel.textContent = t(state.flat ? "filter.flatMode" : "filter.foldersMode");
}

// Updates a single card + Continue Watching without wiping loaded pages or jumping scroll!
async function refreshSingleItemInPlace(id) {
  try {
    const [detail, cont] = await Promise.all([
      api.mediaDetail(id).catch(() => null),
      api.continueWatching(20).catch(() => null),
    ]);
    if (detail?.item) {
      const updated = detail.item;
      const shouldDrop =
        (state.filter === "favorites" && !updated.favorite) ||
        (state.filter === "unwatched" && updated.watched);
      const card = els.videosGrid.querySelector(`.media-card[data-id="${CSS.escape(id)}"]`);
      if (shouldDrop) {
        state.items = state.items.filter((it) => it.id !== id);
        card?.remove();
        const isEmpty = state.items.length === 0 && (state.library?.folders?.length || 0) === 0;
        els.emptyState.classList.toggle("hidden", !isEmpty);
      } else {
        state.items = state.items.map((it) => (it.id === id ? updated : it));
        if (card) {
          card.outerHTML = renderMediaCard(updated, false);
        }
      }
    }
    if (cont?.items) {
      state.continueItems = cont.items;
      renderContinueWatching();
    }
  } catch {}
}

async function refreshAll() {
  const seq = ++state.browseSeq;
  state.loadingMore = false;
  try {
    const [lib, cont] = await Promise.all([
      api.browse({
        folder: state.folder,
        q: state.q,
        filter: state.filter,
        sort: state.sort,
        flat: state.flat,
        offset: 0,
        limit: PAGE_SIZE,
      }),
      api.continueWatching(20),
    ]);
    if (seq !== state.browseSeq) return;
    state.library = lib;
    state.items = lib.items || [];
    state.hasMore = !!lib.has_more;
    state.continueItems = cont?.items || [];
    renderLibrary();
  } catch (err) {
    if (err.status !== 401) showToast(err.message);
  }
}

async function loadMore() {
  if (!state.hasMore || state.loadingMore) return;
  const seq = state.browseSeq;
  state.loadingMore = true;
  try {
    const res = await api.browse({
      folder: state.folder,
      q: state.q,
      filter: state.filter,
      sort: state.sort,
      flat: state.flat,
      offset: state.items.length,
      limit: PAGE_SIZE,
    });
    if (seq !== state.browseSeq) return;
    const seen = new Set(state.items.map((it) => it.id));
    const uniqueNext = (res.items || []).filter((it) => !seen.has(it.id));
    state.items = state.items.concat(uniqueNext);
    state.hasMore = !!res.has_more && (res.items || []).length > 0;
    if (uniqueNext.length > 0) {
      els.videosGrid.insertAdjacentHTML("beforeend", uniqueNext.map((it) => renderMediaCard(it, false)).join(""));
    }
  } catch {} finally {
    state.loadingMore = false;
  }
}

function bindEvents() {
  els.loginForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    els.loginError.classList.add("hidden");
    try {
      await api.login(els.loginUser.value, els.loginPass.value);
      showApp();
      await refreshAll();
    } catch (err) {
      if (err.status === 429 && err.data?.retry_after_sec) {
        els.loginError.textContent = t("auth.rateLimited", { sec: err.data.retry_after_sec });
      } else {
        els.loginError.textContent = t("auth.invalid");
      }
      els.loginError.classList.remove("hidden");
    }
  });

  els.brandHome.addEventListener("click", () => {
    state.folder = "";
    state.q = "";
    state.filter = "all";
    els.searchInput.value = "";
    els.searchClear.classList.add("hidden");
    els.filterPills.querySelectorAll(".pill").forEach((p) => p.classList.toggle("active", p.dataset.filter === "all"));
    refreshAll();
  });

  let searchTimer = null;
  els.searchInput.addEventListener("input", () => {
    const v = els.searchInput.value.trim();
    els.searchClear.classList.toggle("hidden", !v);
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => {
      state.q = v;
      refreshAll();
    }, 180);
  });

  els.searchClear.addEventListener("click", () => {
    els.searchInput.value = "";
    els.searchClear.classList.add("hidden");
    state.q = "";
    refreshAll();
    els.searchInput.focus();
  });

  els.filterPills.addEventListener("click", (e) => {
    const pill = e.target.closest("[data-filter]");
    if (!pill) return;
    state.filter = pill.dataset.filter;
    els.filterPills.querySelectorAll(".pill").forEach((p) => p.classList.toggle("active", p === pill));
    refreshAll();
  });

  els.btnFlatToggle.addEventListener("click", () => {
    state.flat = !state.flat;
    refreshAll();
  });

  els.sortSelect.addEventListener("change", () => {
    state.sort = els.sortSelect.value;
    refreshAll();
  });

  const closePair = () => els.pairModal.classList.add("hidden");
  els.btnPairTv.addEventListener("click", () => {
    els.pairError.classList.add("hidden");
    els.pairCode.value = "";
    els.pairModal.classList.remove("hidden");
    setTimeout(() => els.pairCode.focus(), 40);
  });
  els.pairClose.addEventListener("click", closePair);
  els.pairModal.addEventListener("click", (e) => {
    if (e.target === els.pairModal) closePair();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      if (!els.deleteModal.classList.contains("hidden")) {
        closeDeleteConfirm();
      } else if (!els.pairModal.classList.contains("hidden")) {
        closePair();
      }
    }
  });
  els.deleteClose.addEventListener("click", closeDeleteConfirm);
  els.deleteCancel.addEventListener("click", closeDeleteConfirm);
  els.deleteConfirm.addEventListener("click", confirmDeleteMedia);
  els.deleteModal.addEventListener("click", (e) => {
    if (e.target === els.deleteModal) closeDeleteConfirm();
  });

  els.pairForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    els.pairError.classList.add("hidden");
    try {
      const res = await api.approvePair(els.pairCode.value);
      closePair();
      showToast(t("pair.success", { device: res.device_name || "TV" }));
    } catch {
      els.pairError.textContent = t("pair.invalid");
      els.pairError.classList.remove("hidden");
    }
  });

  els.btnRescan.addEventListener("click", async () => {
    try {
      await api.rescan();
      showToast(t("nav.rescanStarted"));
      setTimeout(() => refreshAll(), 900);
    } catch (err) {
      showToast(err.message);
    }
  });

  els.btnLang.addEventListener("click", async () => {
    const next = getLang() === "ru" ? "en" : "ru";
    await loadLang(next);
    els.btnLang.textContent = next.toUpperCase();
    applyI18n();
    renderLibrary();
  });

  els.btnLogout.addEventListener("click", async () => {
    try { await api.logout(); } catch {}
    showLogin();
  });

  document.addEventListener("click", async (e) => {
    const folderEl = e.target.closest("[data-folder]");
    if (folderEl) {
      state.folder = folderEl.dataset.folder;
      refreshAll();
      window.scrollTo({ top: 0, behavior: "smooth" });
      return;
    }

    const delEl = e.target.closest('[data-action="delete"]');
    if (delEl) {
      e.stopPropagation();
      openDeleteConfirm(delEl.dataset.id, delEl.dataset.name);
      return;
    }

    const favEl = e.target.closest('[data-action="fav"]');
    if (favEl) {
      e.stopPropagation();
      const id = favEl.dataset.id;
      const next = favEl.dataset.fav !== "1";
      try {
        await api.setFavorite(id, next);
        await refreshSingleItemInPlace(id);
      } catch (err) {
        showToast(err.message);
      }
      return;
    }

    const playEl = e.target.closest('[data-action="play"]');
    if (playEl) {
      player.open(playEl.dataset.id);
    }
  });

  const sentinel = document.createElement("div");
  sentinel.style.height = "1px";
  els.videosGrid.after(sentinel);
  const io = new IntersectionObserver((entries) => {
    if (entries.some((e) => e.isIntersecting)) loadMore();
  }, { rootMargin: "600px" });
  io.observe(sentinel);
}

async function init() {
  hydrateIcons();
  const lang = await loadLang(getLang());
  els.btnLang.textContent = lang.toUpperCase();
  applyI18n();
  bindEvents();

  setUnauthorizedHandler(() => {
    player.close();
    showLogin();
  });

  try {
    const me = await api.me();
    state.authRequired = me.auth_required !== false;
    if (me.authenticated) {
      showApp();
      await refreshAll();
    } else {
      showLogin();
    }
  } catch {
    showLogin();
  }
}

init();
