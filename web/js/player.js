import { api } from "./api.js?v=5";
import { icon } from "./icons.js?v=5";
import { t } from "./i18n.js?v=5";

let hlsScriptPromise = null;

function ensureHlsJs() {
  if (window.Hls) return Promise.resolve(window.Hls);
  if (!hlsScriptPromise) {
    hlsScriptPromise = new Promise((resolve) => {
      const s = document.createElement("script");
      s.src = "https://cdn.jsdelivr.net/npm/hls.js@1.5.18/dist/hls.min.js";
      s.async = true;
      s.onload = () => resolve(window.Hls || null);
      s.onerror = () => resolve(null);
      document.head.appendChild(s);
    });
  }
  return hlsScriptPromise;
}

export function formatDuration(sec) {
  if (!sec || !Number.isFinite(sec) || sec <= 0) return "";
  const total = Math.floor(sec);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}

export function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let val = bytes;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val >= 100 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
}

export class TheaterPlayer {
  constructor({ onCloseItem, onItemMutated, onRequestDelete, onToast }) {
    this.onCloseItem = onCloseItem;
    this.onItemMutated = onItemMutated;
    this.onRequestDelete = onRequestDelete;
    this.onToast = onToast;

    this.modal = document.getElementById("player-modal");
    this.stage = document.getElementById("pl-stage");
    this.video = document.getElementById("pl-video");
    this.titleEl = document.getElementById("pl-title");
    this.metaEl = document.getElementById("pl-meta");
    this.statusEl = document.getElementById("pl-status");
    this.subsEl = document.getElementById("pl-subs");

    this.scrubEl = document.getElementById("pl-scrub");
    this.scrubBufEl = document.getElementById("pl-scrub-buffered");
    this.scrubFillEl = document.getElementById("pl-scrub-fill");
    this.scrubThumbEl = document.getElementById("pl-scrub-thumb");
    this.tpWrapEl = document.getElementById("pl-tp-wrap");
    this.tpImgEl = document.getElementById("pl-tp-img");
    this.tpTimeEl = document.getElementById("pl-tp-time");

    this.playBtn = document.getElementById("pl-play");
    this.muteBtn = document.getElementById("pl-mute");
    this.timeEl = document.getElementById("pl-time");
    this.ccBtn = document.getElementById("pl-cc");
    this.favBtn = document.getElementById("pl-fav");
    this.watchedBtn = document.getElementById("pl-watched");
    this.modeBtn = document.getElementById("pl-mode");
    this.downloadEl = document.getElementById("pl-download");
    this.deleteBtn = document.getElementById("pl-delete");
    this.fsBtn = document.getElementById("pl-fs");
    this.closeBtn = document.getElementById("pl-close");
    this.prevBtn = document.getElementById("pl-prev");
    this.nextBtn = document.getElementById("pl-next");

    this.detail = null;
    this.mode = "direct";
    this.hlsInstance = null;
    this.didFallback = false;
    this.lastSavedAt = 0;
    this.pendingSeek = 0;
    this.sessionSeq = 0;

    // Trickplay & Subtitles state
    this.trickplay = null;
    this.subsEnabled = false;
    this.subsGenerating = false;
    this.subCues = [];
    this.subPollTimer = null;
    this.tpPollTimer = null;
    this.hideControlsTimer = null;
    this.isDraggingScrub = false;

    this.bindEvents();
  }

  bindEvents() {
    this.downloadEl.innerHTML = icon("download");
    this.deleteBtn.innerHTML = icon("trash");
    this.closeBtn.innerHTML = icon("x");
    this.prevBtn.innerHTML = icon("skipPrev");
    this.nextBtn.innerHTML = icon("skipNext");
    this.ccBtn.innerHTML = icon("cc");
    this.fsBtn.innerHTML = icon("fullscreen");
    this.updatePlayIcon();
    this.updateMuteIcon();

    this.closeBtn.addEventListener("click", () => this.close());
    this.modal.addEventListener("click", (e) => {
      if (e.target === this.modal) this.close();
    });

    this.video.addEventListener("click", () => {
      this.togglePlayPause();
      this.pokeControls();
    });
    this.video.addEventListener("dblclick", () => this.toggleFullscreen());

    this.playBtn.addEventListener("click", () => this.togglePlayPause());
    this.muteBtn.addEventListener("click", () => {
      this.video.muted = !this.video.muted;
      this.updateMuteIcon();
    });
    this.ccBtn.addEventListener("click", () => this.toggleSubtitles());
    this.favBtn.addEventListener("click", () => this.toggleFavorite());
    this.watchedBtn.addEventListener("click", () => this.toggleWatched());
    this.deleteBtn.addEventListener("click", () => {
      if (!this.detail?.item) return;
      this.video.pause();
      this.onRequestDelete?.(this.detail.item.id, this.detail.item.name);
    });
    this.fsBtn.addEventListener("click", () => this.toggleFullscreen());
    this.modeBtn.addEventListener("click", () => this.cycleMode());

    this.prevBtn.addEventListener("click", () => {
      if (this.detail?.prev_id) this.open(this.detail.prev_id);
    });
    this.nextBtn.addEventListener("click", () => {
      if (this.detail?.next_id) this.open(this.detail.next_id);
    });

    // Interactive YouTube scrub bar with live Trickplay hover & pointer drag
    const ratioFromEvent = (e) => {
      const rect = this.scrubEl.getBoundingClientRect();
      if (!rect.width) return 0;
      return Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
    };

    const showHoverPreview = (ratio) => {
      const dur = this.effectiveDuration();
      if (dur <= 0) return;
      const hoverSec = ratio * dur;
      this.tpTimeEl.textContent = formatDuration(hoverSec) || "0:00";

      const rect = this.scrubEl.getBoundingClientRect();
      const halfW = this.trickplay?.ready ? 84 : 34;
      const px = Math.max(halfW, Math.min(rect.width - halfW, ratio * rect.width));
      this.tpWrapEl.style.left = `${px}px`;

      if (this.trickplay?.ready && this.trickplay.count > 0 && this.trickplay.interval_sec > 0) {
        const idx = Math.max(0, Math.min(this.trickplay.count - 1, Math.floor(hoverSec / this.trickplay.interval_sec)));
        const col = idx % this.trickplay.columns;
        const row = Math.floor(idx / this.trickplay.columns);
        this.tpImgEl.classList.remove("no-sprite");
        this.tpImgEl.style.backgroundImage = `url("${this.trickplay.sprite_url}")`;
        this.tpImgEl.style.backgroundPosition = `-${col * this.trickplay.tile_width}px -${row * this.trickplay.tile_height}px`;
      } else {
        this.tpImgEl.classList.add("no-sprite");
      }
      this.tpWrapEl.classList.remove("hidden");
    };

    this.scrubEl.addEventListener("pointermove", (e) => {
      this.pokeControls();
      const r = ratioFromEvent(e);
      showHoverPreview(r);
      if (this.isDraggingScrub) {
        this.renderScrubRatio(r);
      }
    });
    this.scrubEl.addEventListener("pointerleave", () => {
      if (!this.isDraggingScrub) this.tpWrapEl.classList.add("hidden");
    });
    this.scrubEl.addEventListener("pointerdown", (e) => {
      e.preventDefault();
      this.isDraggingScrub = true;
      this.scrubEl.classList.add("dragging");
      this.scrubEl.setPointerCapture?.(e.pointerId);
      const r = ratioFromEvent(e);
      showHoverPreview(r);
      this.renderScrubRatio(r);
    });
    const endScrub = (commitEvent) => {
      if (!this.isDraggingScrub) return;
      this.isDraggingScrub = false;
      this.scrubEl.classList.remove("dragging");
      this.tpWrapEl.classList.add("hidden");
      if (commitEvent) {
        const dur = this.effectiveDuration();
        if (dur > 0) {
          this.video.currentTime = ratioFromEvent(commitEvent) * dur;
          this.updateTimeUI();
        }
      }
    };
    this.scrubEl.addEventListener("pointerup", (e) => endScrub(e));
    this.scrubEl.addEventListener("pointercancel", () => endScrub(null));

    this.stage.addEventListener("mousemove", () => this.pokeControls());
    document.addEventListener("fullscreenchange", () => {
      const isFs = document.fullscreenElement === this.stage;
      this.fsBtn.innerHTML = icon(isFs ? "exitFullscreen" : "fullscreen");
    });

    this.video.addEventListener("timeupdate", () => {
      this.updateTimeUI();
      this.renderActiveSubtitle();
      const now = Date.now();
      if (now - this.lastSavedAt >= 5000) {
        this.persistProgress(false);
      }
    });
    this.video.addEventListener("progress", () => this.updateBufferedUI());
    this.video.addEventListener("play", () => {
      this.updatePlayIcon();
      this.pokeControls();
    });
    this.video.addEventListener("pause", () => {
      this.updatePlayIcon();
      this.persistProgress(true);
      this.stage.classList.remove("controls-hidden");
    });
    this.video.addEventListener("ended", () => {
      this.updatePlayIcon();
      this.persistProgress(true, true);
      this.stage.classList.remove("controls-hidden");
    });
    this.video.addEventListener("playing", () => this.setStatus(""));
    this.video.addEventListener("loadedmetadata", () => {
      this.updateTimeUI();
      if (this.detail) this.startTrickplayFetch(this.detail.item.id, this.sessionSeq);
    });
    this.video.addEventListener("seeked", () => {
      this.renderActiveSubtitle();
      if (this.subsEnabled && this.detail) {
        this.startOrPrioritizeSubtitles(this.detail.item.id, this.video.currentTime || 0, this.sessionSeq);
      }
    });
    this.video.addEventListener("error", () => this.handleVideoError());

    document.addEventListener("keydown", (e) => this.handleKeydown(e));
    window.addEventListener("pagehide", () => {
      if (this.isOpen()) this.persistProgress(true);
    });
  }

  isOpen() {
    return !this.modal.classList.contains("hidden");
  }

  effectiveDuration() {
    if (Number.isFinite(this.video.duration) && this.video.duration > 0) return this.video.duration;
    return this.detail?.item?.meta?.duration_sec || 0;
  }

  pokeControls() {
    this.stage.classList.remove("controls-hidden");
    clearTimeout(this.hideControlsTimer);
    if (!this.video.paused && !this.isDraggingScrub) {
      this.hideControlsTimer = setTimeout(() => {
        if (!this.video.paused && !this.isDraggingScrub) {
          this.stage.classList.add("controls-hidden");
          this.tpWrapEl.classList.add("hidden");
        }
      }, 3000);
    }
  }

  async open(id) {
    this.sessionSeq++;
    const seq = this.sessionSeq;
    this.stopAuxPollers();
    this.destroyStream();
    this.didFallback = false;
    this.trickplay = null;
    this.subCues = [];
    this.subsGenerating = false;
    this.isDraggingScrub = false;
    this.scrubEl.classList.remove("dragging");
    this.renderScrubRatio(0);
    this.scrubBufEl.style.width = "0%";
    this.timeEl.textContent = "0:00 / 0:00";
    this.tpWrapEl.classList.add("hidden");
    this.updatePlayIcon();
    this.renderActiveSubtitle();

    this.modal.classList.remove("hidden");
    document.body.style.overflow = "hidden";
    this.pokeControls();

    try {
      const detail = await api.mediaDetail(id);
      if (seq !== this.sessionSeq) return;
      this.detail = detail;
      this.renderHeader();

      const item = detail.item;
      const resumeAt = !item.watched && item.position_sec > 5 ? item.position_sec : 0;
      const initialMode = detail.playback.recommended_mode || "direct";
      await this.startPlayback(initialMode, resumeAt);
      this.startTrickplayFetch(item.id, seq);
      if (this.subsEnabled) {
        this.startOrPrioritizeSubtitles(item.id, resumeAt, seq);
      }
    } catch (err) {
      this.setStatus(err.message || "Error");
    }
  }

  close() {
    if (!this.isOpen()) return;
    const closedId = this.detail?.item?.id || null;
    this.sessionSeq++;
    this.stopAuxPollers();
    this.persistProgress(true);
    if (document.fullscreenElement === this.stage) {
      document.exitFullscreen().catch(() => {});
    }
    this.destroyStream();
    this.modal.classList.add("hidden");
    document.body.style.overflow = "";
    this.detail = null;
    if (this.onCloseItem && closedId) this.onCloseItem(closedId);
  }

  closeAfterDelete(id) {
    if (!this.isOpen() || this.detail?.item?.id !== id) return;
    this.sessionSeq++;
    this.stopAuxPollers();
    if (document.fullscreenElement === this.stage) {
      document.exitFullscreen().catch(() => {});
    }
    this.destroyStream();
    this.modal.classList.add("hidden");
    document.body.style.overflow = "";
    this.detail = null;
  }

  stopAuxPollers() {
    clearTimeout(this.tpPollTimer);
    clearTimeout(this.subPollTimer);
    clearTimeout(this.hideControlsTimer);
    this.tpPollTimer = null;
    this.subPollTimer = null;
  }

  renderHeader() {
    if (!this.detail) return;
    const { item, resolution, prev_id, next_id, playback } = this.detail;
    this.titleEl.textContent = item.name;

    const parts = [];
    if (resolution) parts.push(resolution);
    if (item.meta?.video_codec) parts.push(item.meta.video_codec.toUpperCase());
    if (item.meta?.audio_codec) parts.push(item.meta.audio_codec.toUpperCase());
    parts.push(formatBytes(item.size));
    this.metaEl.textContent = parts.join(" · ");

    this.favBtn.innerHTML = icon(item.favorite ? "starFilled" : "star");
    this.favBtn.classList.toggle("is-fav", !!item.favorite);
    this.watchedBtn.innerHTML = icon("check");
    this.watchedBtn.classList.toggle("is-watched", !!item.watched);
    this.ccBtn.classList.toggle("is-cc", this.subsEnabled);

    this.downloadEl.href = playback.direct_url;
    this.prevBtn.classList.toggle("hidden", !prev_id);
    this.nextBtn.classList.toggle("hidden", !next_id);
  }

  updateModeButton() {
    const labels = { direct: "Direct", remux: "Remux", hls: "HLS" };
    this.modeBtn.textContent = labels[this.mode] || "Direct";
  }

  updatePlayIcon() {
    this.playBtn.innerHTML = icon(this.video.paused ? "play" : "pause");
  }

  updateMuteIcon() {
    this.muteBtn.innerHTML = icon(this.video.muted || this.video.volume === 0 ? "volumeMute" : "volume");
  }

  renderScrubRatio(ratio) {
    const pct = `${(Math.max(0, Math.min(1, ratio)) * 100).toFixed(2)}%`;
    this.scrubFillEl.style.width = pct;
    this.scrubThumbEl.style.left = pct;
  }

  updateTimeUI() {
    const cur = this.video.currentTime || 0;
    const dur = this.effectiveDuration();
    this.timeEl.textContent = `${formatDuration(cur) || "0:00"} / ${formatDuration(dur) || "0:00"}`;
    if (!this.isDraggingScrub && dur > 0) {
      this.renderScrubRatio(cur / dur);
    }
  }

  updateBufferedUI() {
    const dur = this.effectiveDuration();
    if (dur <= 0 || !this.video.buffered.length) return;
    const end = this.video.buffered.end(this.video.buffered.length - 1);
    this.scrubBufEl.style.width = `${Math.min(100, (end / dur) * 100).toFixed(1)}%`;
  }

  setStatus(text) {
    if (!text) {
      this.statusEl.classList.add("hidden");
      this.statusEl.textContent = "";
    } else {
      this.statusEl.textContent = text;
      this.statusEl.classList.remove("hidden");
    }
  }

  destroyStream() {
    if (this.hlsInstance) {
      this.hlsInstance.destroy();
      this.hlsInstance = null;
    }
    this.video.pause();
    this.video.removeAttribute("src");
    this.video.load();
  }

  togglePlayPause() {
    if (this.video.paused) this.video.play().catch(() => {});
    else this.video.pause();
  }

  toggleFullscreen() {
    if (document.fullscreenElement === this.stage) {
      document.exitFullscreen().catch(() => {});
    } else {
      this.stage.requestFullscreen?.().catch(() => {
        this.video.webkitEnterFullscreen?.();
      });
    }
  }

  cycleMode() {
    if (!this.detail) return;
    const order = ["direct", "remux", "hls"];
    const next = order[(order.indexOf(this.mode) + 1) % order.length];
    this.startPlayback(next, this.video.currentTime || 0);
  }

  async startPlayback(mode, seekSec = 0) {
    if (!this.detail) return;
    this.destroyStream();
    this.mode = mode;
    this.pendingSeek = seekSec > 1 ? seekSec : 0;
    this.updateModeButton();

    const pb = this.detail.playback;
    const applySeekAndPlay = () => {
      if (this.pendingSeek > 0 && Number.isFinite(this.video.duration)) {
        const clamped = Math.min(this.pendingSeek, Math.max(0, this.video.duration - 2));
        this.video.currentTime = clamped;
        this.pendingSeek = 0;
      }
      this.video.play().catch(() => {});
    };

    if (mode === "direct") {
      this.setStatus("");
      this.video.src = pb.direct_url;
      this.video.addEventListener("loadedmetadata", applySeekAndPlay, { once: true });
      this.video.load();
      return;
    }

    const hlsUrl = mode === "remux" ? pb.remux_url : pb.hls_url;
    this.setStatus(t("player.loadingHLS", { mode: mode.toUpperCase() }));

    if (this.video.canPlayType("application/vnd.apple.mpegurl")) {
      this.video.src = hlsUrl;
      this.video.addEventListener("loadedmetadata", applySeekAndPlay, { once: true });
      this.video.load();
      return;
    }

    const Hls = await ensureHlsJs();
    if (Hls && Hls.isSupported()) {
      const hls = new Hls({
        enableWorker: true,
        lowLatencyMode: false,
        xhrSetup: (xhr) => {
          xhr.withCredentials = true;
        },
      });
      this.hlsInstance = hls;
      hls.loadSource(hlsUrl);
      hls.attachMedia(this.video);
      hls.on(Hls.Events.MANIFEST_PARSED, () => {
        this.setStatus("");
        applySeekAndPlay();
      });
      hls.on(Hls.Events.ERROR, (_, data) => {
        if (data?.fatal) {
          this.setStatus(t("player.error", { mode: mode.toUpperCase() }));
        }
      });
      return;
    }

    this.setStatus(t("player.hlsUnsupported"));
  }

  startTrickplayFetch(id, seq, attempt = 0) {
    clearTimeout(this.tpPollTimer);
    if (seq !== this.sessionSeq || this.trickplay?.ready) return;
    const dur = this.effectiveDuration();
    if (dur < 10) return;

    api.trickplayInfo(id, dur).then((info) => {
      if (seq !== this.sessionSeq) return;
      if (info?.ready && info.sprite_url) {
        this.trickplay = info;
        return;
      }
      if (info?.generating && attempt < 15) {
        this.tpPollTimer = setTimeout(() => this.startTrickplayFetch(id, seq, attempt + 1), 2500);
      }
    }).catch(() => {});
  }

  toggleSubtitles() {
    this.subsEnabled = !this.subsEnabled;
    this.ccBtn.classList.toggle("is-cc", this.subsEnabled);
    clearTimeout(this.subPollTimer);
    if (!this.subsEnabled) {
      this.subsGenerating = false;
      this.renderActiveSubtitle();
      return;
    }
    if (this.detail) {
      this.startOrPrioritizeSubtitles(this.detail.item.id, this.video.currentTime || 0, this.sessionSeq);
    }
  }

  async startOrPrioritizeSubtitles(id, fromSec, seq) {
    clearTimeout(this.subPollTimer);
    if (seq !== this.sessionSeq || !this.subsEnabled) return;
    this.subsGenerating = true;
    this.renderActiveSubtitle();

    try {
      const res = await api.startSubtitlesRU(id, fromSec, this.effectiveDuration());
      if (seq !== this.sessionSeq || !this.subsEnabled) return;
      this.subCues = res?.cues || [];
      this.subsGenerating = !!res?.generating;
      if (res?.error) this.onToast?.(res.error);
      this.renderActiveSubtitle();
    } catch {
      this.subsGenerating = false;
      this.renderActiveSubtitle();
      return;
    }

    const schedulePoll = () => {
      if (seq !== this.sessionSeq || !this.subsEnabled) return;
      this.subPollTimer = setTimeout(async () => {
        if (seq !== this.sessionSeq || !this.subsEnabled) return;
        try {
          const polled = await api.pollSubtitlesRU(id, this.video.currentTime || 0);
          if (seq !== this.sessionSeq || !this.subsEnabled) return;
          this.subCues = polled?.cues || [];
          this.subsGenerating = !!polled?.generating;
          this.renderActiveSubtitle();
        } catch {}
        schedulePoll();
      }, 3000);
    };
    schedulePoll();
  }

  renderActiveSubtitle() {
    if (!this.subsEnabled) {
      this.subsEl.classList.add("hidden");
      this.subsEl.textContent = "";
      return;
    }
    const pos = this.video.currentTime || 0;
    let text = "";
    for (const c of this.subCues) {
      if (pos >= c.start && pos <= c.end + 0.15) {
        text = c.text;
        break;
      }
      if (c.start > pos) break;
    }
    if (text) {
      this.subsEl.textContent = text;
      this.subsEl.classList.remove("hidden", "is-loading");
    } else if (this.subsGenerating && this.subCues.length === 0) {
      this.subsEl.textContent = t("player.subsGenerating");
      this.subsEl.classList.remove("hidden");
      this.subsEl.classList.add("is-loading");
    } else {
      this.subsEl.classList.add("hidden");
      this.subsEl.textContent = "";
    }
  }

  handleVideoError() {
    if (!this.detail || !this.isOpen()) return;
    if (this.mode === "direct" && !this.didFallback) {
      this.didFallback = true;
      const fallback = this.detail.playback.recommended_mode === "remux" ? "remux" : "hls";
      this.setStatus(t("player.fallbackHLS", { mode: fallback.toUpperCase() }));
      this.startPlayback(fallback, this.pendingSeek || this.video.currentTime || 0);
      return;
    }
    this.setStatus(t("player.error", { mode: this.mode.toUpperCase() }));
  }

  persistProgress(force, ended = false) {
    if (!this.detail) return;
    const dur = this.effectiveDuration();
    const pos = ended && dur > 0 ? dur : (this.video.currentTime || 0);
    if (!force && pos < 3) return;
    if (pos <= 0 && !ended) return;

    this.lastSavedAt = Date.now();
    api.saveProgress(this.detail.item.id, pos, dur).then((prog) => {
      if (this.detail && prog) {
        this.detail.item.position_sec = prog.position_sec;
        this.detail.item.watched = prog.watched;
        this.watchedBtn.classList.toggle("is-watched", !!prog.watched);
      }
    }).catch(() => {});
  }

  async toggleFavorite() {
    if (!this.detail) return;
    const next = !this.detail.item.favorite;
    try {
      const prog = await api.setFavorite(this.detail.item.id, next);
      this.detail.item.favorite = prog.favorite;
      this.renderHeader();
      if (this.onItemMutated) this.onItemMutated(this.detail.item.id);
    } catch {}
  }

  async toggleWatched() {
    if (!this.detail) return;
    const next = !this.detail.item.watched;
    try {
      const prog = await api.setWatched(this.detail.item.id, next);
      this.detail.item.watched = prog.watched;
      this.detail.item.position_sec = prog.position_sec;
      this.renderHeader();
      this.onToast?.(t(next ? "player.markedWatched" : "player.markedUnwatched"));
      if (this.onItemMutated) this.onItemMutated(this.detail.item.id);
    } catch {}
  }

  handleKeydown(e) {
    if (!this.isOpen()) return;
    if (!document.getElementById("delete-modal")?.classList.contains("hidden")) return;
    if (e.target && ["INPUT", "TEXTAREA", "SELECT"].includes(e.target.tagName)) return;

    switch (e.key) {
      case "Escape":
        e.preventDefault();
        this.close();
        break;
      case " ":
      case "k":
      case "K":
        e.preventDefault();
        this.togglePlayPause();
        this.pokeControls();
        break;
      case "ArrowRight":
      case "l":
      case "L":
        e.preventDefault();
        this.video.currentTime = Math.min(this.effectiveDuration() || Infinity, (this.video.currentTime || 0) + 10);
        this.updateTimeUI();
        this.pokeControls();
        break;
      case "ArrowLeft":
      case "j":
      case "J":
        e.preventDefault();
        this.video.currentTime = Math.max(0, (this.video.currentTime || 0) - 10);
        this.updateTimeUI();
        this.pokeControls();
        break;
      case "m":
      case "M":
        e.preventDefault();
        this.video.muted = !this.video.muted;
        this.updateMuteIcon();
        this.pokeControls();
        break;
      case "c":
      case "C":
        e.preventDefault();
        this.toggleSubtitles();
        this.pokeControls();
        break;
      case "f":
      case "F":
        e.preventDefault();
        this.toggleFullscreen();
        break;
    }
  }
}
