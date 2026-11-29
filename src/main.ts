// 馨Cast — frontend. Vanilla TS; Go does networking, login and storage.
import {
  PodcastService,
  events,
  type AccountState,
  type PodcastItem,
  type QueueState,
} from "./mygo";
import { currentWindow, isMyGo } from "mygo-runtime";

// ---------- tiny DOM helpers ----------

type Child = Node | string | null;

function h<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs: Record<string, string | boolean | ((e: Event) => void)> = {},
  ...children: Child[]
): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (typeof v === "function") el.addEventListener(k.startsWith("on") ? k.slice(2) : k, v as (e: Event) => void);
    else if (typeof v === "boolean") { if (v) el.setAttribute(k, ""); }
    else if (k === "class") el.className = v;
    else el.setAttribute(k, v);
  }
  for (const c of children) if (c != null) el.append(c);
  return el;
}

const $ = <T extends HTMLElement>(sel: string) => document.querySelector<T>(sel)!;

function svg(path: string, viewBox = "0 0 24 24"): SVGSVGElement {
  const ns = "http://www.w3.org/2000/svg";
  const el = document.createElementNS(ns, "svg");
  el.setAttribute("viewBox", viewBox);
  el.setAttribute("fill", "currentColor");
  const p = document.createElementNS(ns, "path");
  p.setAttribute("d", path);
  el.append(p);
  return el;
}

const ICON = {
  home: "M12 3.2 3 10.5V21h6v-6h6v6h6V10.5L12 3.2Z",
  winMin: "M5 11h14v2H5z",
  winMax: "M6 6h12v12H6V6zm2 2v8h8V8H8z",
  winClose: "M6.4 5 5 6.4l5.6 5.6L5 17.6 6.4 19l5.6-5.6 5.6 5.6 1.4-1.4-5.6-5.6L19 6.4 17.6 5 12 10.6 6.4 5Z",
  explore: "M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Zm3.6 5.4-2.1 5.1-5.1 2.1 2.1-5.1 5.1-2.1Z",
  chevRight: "M8.5 4.5 16 12l-7.5 7.5-1.4-1.4L13.2 12 7.1 5.9 8.5 4.5Z",
  chevLeft: "M15.5 4.5 8 12l7.5 7.5 1.4-1.4L10.8 12l6.1-6.1-1.4-1.4Z",
  library: "M4 4h2v16H4V4Zm4 0h2v16H8V4Zm4 0.6 7 15.4-1.8.9L10.2 5.5 12 4.6Z",
  search: "M10.5 3a7.5 7.5 0 1 0 4.55 13.46l4.24 4.24 1.42-1.42-4.24-4.24A7.5 7.5 0 0 0 10.5 3Zm0 2a5.5 5.5 0 1 1 0 11 5.5 5.5 0 0 1 0-11Z",
  play: "M8 5.2v13.6L19 12 8 5.2Z",
  pause: "M7 5h3.5v14H7V5Zm6.5 0H17v14h-3.5V5Z",
  prev: "M6 6h2.2v12H6V6Zm3.4 6 8.6 6V6l-8.6 6Z",
  next: "M15.8 6H18v12h-2.2V6ZM5.4 18l8.6-6-8.6-6v12Z",
  back15: "M12 5V2L7 6l5 4V7a5 5 0 1 1-5 5H5a7 7 0 1 0 7-7Z",
  fwd30: "M12 5V2l5 4-5 4V7a5 5 0 1 0 5 5h2a7 7 0 1 1-7-7Z",
  queue: "M4 6h16v2H4V6Zm0 5h16v2H4v-2Zm0 5h10v2H4v-2Zm14 0h2v4h-2v-4Z",
  chevDown: "M12 16.5 5.5 10l1.4-1.4L12 13.7l5.1-5.1L18.5 10 12 16.5Z",
  close: "M6.4 5 5 6.4l5.6 5.6L5 17.6 6.4 19l5.6-5.6 5.6 5.6 1.4-1.4-5.6-5.6L19 6.4 17.6 5 12 10.6 6.4 5Z",
  moon: "M12.3 3a9 9 0 1 0 8.7 11.3A7.2 7.2 0 0 1 12.3 3Z",
  sun: "M12 7a5 5 0 1 1 0 10 5 5 0 0 1 0-10Zm0-5h0v3h0V2Zm0 17h0v3h0v-3ZM2 12h3H2Zm17 0h3h-3ZM4.9 4.9 7 7 4.9 4.9ZM17 17l2.1 2.1L17 17ZM4.9 19.1 7 17l-2.1 2.1ZM17 7l2.1-2.1L17 7Z",
};

function fmtTime(sec: number): string {
  if (!isFinite(sec) || sec < 0) sec = 0;
  const s = Math.floor(sec % 60).toString().padStart(2, "0");
  const m = Math.floor((sec / 60) % 60).toString().padStart(2, "0");
  const hh = Math.floor(sec / 3600);
  return hh > 0 ? `${hh}:${m}:${s}` : `${m}:${s}`;
}

function debounce<T extends (...args: never[]) => void>(fn: T, ms: number): T {
  let t: number | undefined;
  return ((...args: never[]) => {
    if (t) clearTimeout(t);
    t = window.setTimeout(() => fn(...args), ms);
  }) as T;
}

function toast(msg: string): void {
  document.querySelectorAll(".toast").forEach((t) => t.remove());
  const el = h("div", { class: "toast" }, msg);
  document.body.append(el);
  requestAnimationFrame(() => el.classList.add("show"));
  window.setTimeout(() => {
    el.classList.remove("show");
    window.setTimeout(() => el.remove(), 300);
  }, 2600);
}

// glassSelect: a styled dropdown (native select popups cannot be themed).
function glassSelect(current: string, options: [string, string][], onPick: (v: string) => void, btnClass = "toggle", icon?: string): HTMLElement {
  const menu = h("div", { class: "soft-menu hidden" },
    ...options.map(([v, label]) => {
      const row = h("div", { class: `soft-opt${v === current ? " on" : ""}` }, label);
      row.addEventListener("click", (e) => {
        e.stopPropagation();
        menu.classList.add("hidden");
        onPick(v);
      });
      return row;
    }),
  );
  const btn = h("button", { class: btnClass }, icon ? svg(icon) : (options.find(([v]) => v === current)?.[1] ?? "选项"));
  btn.addEventListener("click", (e) => {
    e.stopPropagation();
    document.querySelectorAll(".soft-menu:not(.hidden)").forEach((m) => m.classList.add("hidden"));
    menu.classList.toggle("hidden");
  });
  return h("div", { class: "soft-select" }, btn, menu);
}

// close all open glass menus on outside click / Esc
document.addEventListener("click", () => {
  document.querySelectorAll(".soft-menu:not(.hidden)").forEach((m) => m.classList.add("hidden"));
});

// ---------- state ----------

let account: AccountState = { signedIn: false, storefront: "cn" };
type View = "home" | "discover" | "library" | "search" | "show" | "account";
let view: View = "home";
let showId = "";

type ThemePref = "auto" | "light" | "dark";
let themePref: ThemePref = "auto";
let playerMode: "cover" | "vinyl" = "cover";
const systemDark = window.matchMedia("(prefers-color-scheme: dark)");

function applyTheme(): void {
  const resolved = themePref === "auto" ? (systemDark.matches ? "dark" : "light") : themePref;
  document.documentElement.dataset.theme = resolved;
}

function setThemePref(p: ThemePref): void {
  themePref = p;
  applyTheme();
  void PodcastService.setTheme(p).catch(() => {});
  renderSidebar();
}

systemDark.addEventListener("change", () => {
  if (themePref === "auto") applyTheme();
});

const audio = new Audio();
audio.preload = "auto";

const player = {
  queue: [] as PodcastItem[],
  index: -1,
  rate: 1,
  scrubbing: false,
};

function current(): PodcastItem | null {
  return player.queue[player.index] ?? null;
}

// ---------- queue persistence & checkpoints ----------

const persistQueue = debounce(() => {
  const state: QueueState = {
    items: player.queue,
    index: Math.max(player.index, 0),
    position: Math.floor(audio.currentTime * 1000) || 0,
    rate: player.rate,
  };
  void PodcastService.saveQueue(state).catch(() => {});
}, 1500);

function checkpoint(completed = false): void {
  const item = current();
  if (!item || item.type !== "podcast-episodes") return;
  void PodcastService.checkpoint(item.id, Math.floor(audio.currentTime * 1000), completed).catch(() => {});
}

window.setInterval(() => {
  if (!audio.paused) checkpoint();
}, 15_000);

audio.addEventListener("pause", () => checkpoint());
audio.addEventListener("ended", () => {
  checkpoint(true);
  if (sleep.mode === "end") {
    sleep.mode = "off";
    renderMini();
    renderFull();
    toast("本集播放结束，已按睡眠定时停止");
    return;
  }
  playNext();
});

// ---------- playback ----------

async function playAt(index: number, autoplay = true): Promise<void> {
  if (index < 0 || index >= player.queue.length) return;
  player.index = index;
  const item = current();
  if (!item?.audio) {
    toast("该内容没有可播放的音频");
    return;
  }
  audio.src = item.audio;
  audio.playbackRate = player.rate;
  setGlow(item.artwork);
  updateMediaSession();
  updatePositionState();
  try {
    const posMs = await PodcastService.resume(item.id);
    if (posMs > 0) audio.currentTime = posMs / 1000;
  } catch { /* offline or anonymous */ }
  if (autoplay) {
    await audio.play().catch(() => toast("播放失败，请重试"));
  }
  persistQueue();
  renderMini();
  renderFull();
}

function playItems(items: PodcastItem[], startIndex: number): void {
  player.queue = items;
  void playAt(startIndex);
  openFull();
}

function toggle(): void {
  if (audio.paused) void audio.play().catch(() => {});
  else audio.pause();
}

function playNext(): void {
  if (player.index + 1 < player.queue.length) void playAt(player.index + 1);
}
function playPrev(): void {
  if (audio.currentTime > 3) audio.currentTime = 0;
  else if (player.index > 0) void playAt(player.index - 1);
}

audio.addEventListener("timeupdate", () => {
  if (player.scrubbing) return;
  const cur = audio.currentTime;
  const dur = audio.duration || (current()?.duration ?? 0) / 1000 || 0;
  const pct = dur ? (cur / dur) * 100 : 0;
  const fill = $("#mini-player .mini-progress .fill");
  if (fill) (fill as HTMLElement).style.width = `${pct}%`;
  const thumb = $("#mini-player .mini-progress .thumb");
  if (thumb) (thumb as HTMLElement).style.left = `${pct}%`;
  const range = $("#full-player .fp-seek input") as HTMLInputElement | null;
  if (range && document.activeElement !== range) {
    range.value = String(Math.floor(cur));
    range.style.background = `linear-gradient(to right, var(--accent) ${pct}%, rgba(255,255,255,0.22) ${pct}%)`;
  }
  const times = $("#full-player .fp-times");
  if (times) {
    (times.children[0] as HTMLElement).textContent = fmtTime(cur);
    (times.children[1] as HTMLElement).textContent = fmtTime(dur);
  }
  if (Math.floor(cur) % 5 === 0) updatePositionState();
});

audio.addEventListener("play", () => {
  renderMini();
  renderFull();
  updateMediaSession();
});
audio.addEventListener("pause", () => {
  renderMini();
  renderFull();
  updateMediaSession();
});
audio.addEventListener("seeked", syncNowPlayingState);
audio.addEventListener("ratechange", syncNowPlayingState);

// ---------- full player colors ----------

function setGlow(url: string): void {
  if (!url) return;
  document.getElementById("glow")?.style.setProperty("--glow-img", `url("${url}")`);
}

function roseSvg(): SVGSVGElement {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("viewBox", "0 0 120 120");
  // a single-stroke engraved rose motif (groove art on the record)
  s.innerHTML = `
    <g fill="none" stroke="rgba(232, 120, 152, 0.85)" stroke-width="3" stroke-linecap="round" stroke-linejoin="round">
      <path d="M60 84c-10-4-13-16-4-24 11-9 28-4 33 8 6 13-3 28-18 33-18 6-39-5-42-24-3-19 13-38 33-41 22-3 44 12 47 34"/>
      <path d="M50 42c-10 3-18 11-22 21"/>
      <path d="M78 86c5-7 7-16 5-25"/>
      <path d="M42 74c4 12 15 21 28 22"/>
      <path d="M84 52c6 5 10 12 11 20"/>
    </g>`;
  return s;
}

const PETAL_COLORS = ["#e2557d", "#c2406a", "#f0829f", "#a83257", "#ff9db4", "#d94b74"];

function petalSvg(size: number, color: string): SVGSVGElement {
  const s = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  s.setAttribute("width", String(size));
  s.setAttribute("height", String(size * 1.18));
  s.setAttribute("viewBox", "0 0 24 28");
  s.innerHTML = `<path d="M12 1c4.2 6.4 8.5 11 8.5 16.2A8.5 8.5 0 0 1 3.5 17.2C3.5 12 7.8 7.4 12 1Z" fill="${color}"/>`;
  return s;
}

function petalEls(n: number): HTMLElement[] {
  const out: HTMLElement[] = [];
  for (let i = 0; i < n; i++) {
    const l = 2 + ((i * 37) % 94);
    const size = 10 + ((i * 7) % 11);
    const fall = 11 + ((i * 5) % 11);
    const delay = (i * 3) % 17;
    const color = PETAL_COLORS[i % PETAL_COLORS.length] ?? "#e2557d";
    out.push(h("div", {
      class: "petal-fall",
      style: `left:${l}%; animation-duration:${fall}s; animation-delay:-${delay}s;`,
    },
      h("div", {
        class: "petal-sway",
        style: `animation-duration:${3.2 + (i % 5) * 0.5}s; animation-delay:-${delay * 0.7}s;`,
      }, petalSvg(size, color)),
    ));
  }
  return out;
}

function vinylView(item: PodcastItem): HTMLElement {
  return h("div", { class: "vinyl-wrap" },
    h("div", { class: "vinyl-disc" },
      h("div", { class: "vinyl-rose" }, roseSvg()),
      h("div", { class: "vinyl-label" }, h("img", { src: item.artwork, alt: "" })),
      h("div", { class: "vinyl-hole" }),
    ),
  );
}

function applyPlayerColors(item: PodcastItem): void {
  const fp = $("#full-player");
  const img = new Image();
  img.crossOrigin = "anonymous";
  img.onload = () => {
    try {
      const c = document.createElement("canvas");
      c.width = 8;
      c.height = 8;
      const ctx = c.getContext("2d")!;
      ctx.drawImage(img, 0, 0, 8, 8);
      const d = ctx.getImageData(0, 0, 8, 8).data;
      let r = 0, g = 0, b = 0;
      for (let i = 0; i < d.length; i += 4) { r += d[i] ?? 0; g += d[i + 1] ?? 0; b += d[i + 2] ?? 0; }
      const n = d.length / 4;
      r = Math.round((r / n) * 0.55); g = Math.round((g / n) * 0.55); b = Math.round((b / n) * 0.55);
      fp.style.setProperty("--fp-c1", `rgb(${r},${g},${b})`);
      fp.style.setProperty("--fp-c2", `rgb(${Math.round(r * 0.35)},${Math.round(g * 0.35)},${Math.round(b * 0.35)})`);
    } catch { /* tainted canvas: keep defaults */ }
  };
  img.src = item.artwork;
}

// ---------- views ----------

function card(item: PodcastItem, onClick: () => void): HTMLElement {
  return h("div", { class: "card", onclick: onClick },
    h("img", { class: "art", src: item.artwork, alt: item.title, loading: "lazy" }),
    h("div", { class: "title" }, item.title),
    item.author ? h("div", { class: "sub" }, item.author) : null,
  );
}

function episodeRow(item: PodcastItem, onPlay: () => void): HTMLElement {
  const row = h("div", { class: "ep", onclick: onPlay },
    h("img", { class: "art", src: item.artwork, alt: "", loading: "lazy" }),
    h("div", { class: "body" },
      item.duration ? h("div", { class: "date" }, `${fmtTime(item.duration / 1000)}`) : null,
      h("div", { class: "title" }, item.title),
      item.description ? h("div", { class: "desc" }, item.description) : null,
    ),
    h("button", { class: "play-btn", title: "播放" }, svg(ICON.play)),
  );
  row.addEventListener("click", onPlay);
  return row;
}

function sectionRow(title: string, items: PodcastItem[]): HTMLElement {
  const scroller = h("div", { class: "row-scroll" },
    ...items.map((it) => card(it, () => {
      if (it.type === "podcasts") { showId = it.id; navigate("show"); }
      else playItems([it, ...items.filter((x) => x.type === "podcast-episodes" && x.id !== it.id)], 0);
    })),
  );
  // hover arrows for mouse-only users (touchpad users can swipe)
  const prev = h("button", { class: "row-nav prev", title: "向左滚动" }, svg(ICON.chevLeft));
  const next = h("button", { class: "row-nav next", title: "向右滚动" }, svg(ICON.chevRight));
  const update = () => {
    const max = scroller.scrollWidth - scroller.clientWidth - 2;
    prev.classList.toggle("hide", scroller.scrollLeft <= 2);
    next.classList.toggle("hide", scroller.scrollLeft >= max);
  };
  prev.addEventListener("click", () => {
    scroller.scrollBy({ left: -scroller.clientWidth * 0.8, behavior: "smooth" });
  });
  next.addEventListener("click", () => {
    scroller.scrollBy({ left: scroller.clientWidth * 0.8, behavior: "smooth" });
  });
  scroller.addEventListener("scroll", () => requestAnimationFrame(update), { passive: true });
  window.setTimeout(update, 120);
  return h("div", { class: "section" },
    h("h2", {}, title),
    h("div", { class: "row-wrap" }, prev, scroller, next),
  );
}

async function renderHome(): Promise<void> {
  const c = $("#content");
  c.replaceChildren(h("div", { class: "loading" }, "正在加载…"));
  try {
    const res = await PodcastService.home(account.signedIn);
    console.log("home diag", JSON.stringify({
      sections: res.sections.length,
      items: res.sections.reduce((n, s) => n + s.items.length, 0),
      warnings: res.warnings,
      cookies: await PodcastService.cookieNames().catch(() => ["?"]),
    }));
    setGlow(res.sections[0]?.items[0]?.artwork ?? "");
    const children: HTMLElement[] = [
      h("div", { class: "page-head" },
        h("h1", {}, "主页"),
        h("div", { class: "sub" }, account.signedIn ? `已登录 · ${account.storefront.toUpperCase()}` : "浏览公开内容"),
      ),
    ];
    for (const s of res.sections) {
      if (s.items.length) children.push(sectionRow(s.title, s.items));
    }
    if (res.warnings.length) children.push(h("div", { class: "empty" }, `部分栏目加载失败：${res.warnings.join("、")}`));
    if (!res.sections.some((s) => s.items.length)) {
      const retry = h("button", { class: "btn primary" }, "重新加载");
      retry.addEventListener("click", () => void renderHome());
      children.push(h("div", { class: "empty" }, "内容加载为空，可能是网络问题"), retry);
    }
    c.replaceChildren(...children);
  } catch (e) {
    c.replaceChildren(h("div", { class: "empty" }, `加载失败：${e instanceof Error ? e.message : e}`));
  }
}

async function renderDiscover(): Promise<void> {
  const c = $("#content");
  c.replaceChildren(h("div", { class: "loading" }, "正在加载…"));
  try {
    const [shows, episodes] = await Promise.all([
      PodcastService.charts(false, 30),
      PodcastService.charts(true, 30),
    ]);
    setGlow(shows[0]?.artwork ?? "");
    c.replaceChildren(
      h("div", { class: "page-head" }, h("h1", {}, "新发现"), h("div", { class: "sub" }, "热门榜单")),
      h("div", { class: "section" },
        h("h2", {}, "热门节目"),
        h("div", { class: "grid" },
          ...shows.map((it) => card(it, () => { showId = it.id; navigate("show"); })),
        ),
      ),
      h("div", { class: "section" },
        h("h2", {}, "热门单集"),
        h("div", { class: "ep-list" }, ...episodes.map((it) => episodeRow(it, () => playItems([it], 0)))),
      ),
    );
  } catch (e) {
    c.replaceChildren(h("div", { class: "empty" }, `加载失败：${e instanceof Error ? e.message : e}`));
  }
}

async function renderLibrary(): Promise<void> {
  const c = $("#content");
  if (!account.signedIn) {
    c.replaceChildren(
      h("div", { class: "page-head" }, h("h1", {}, "资料库")),
      h("div", { class: "empty" }, "登录后同步你的关注、收藏和播放进度"),
      h("div", { style: "text-align:center" },
        h("button", { class: "btn primary", onclick: () => navigate("account") }, "登录 Apple 账户"),
      ),
    );
    return;
  }
  c.replaceChildren(h("div", { class: "loading" }, "正在加载…"));
  try {
    const shelves: [string, string][] = [
      ["继续播放", "continue-playing/podcast-episodes"],
      ["新单集", "library/new-episodes"],
      ["我的节目", "library/podcasts"],
      ["已保存单集", "library/podcast-episodes"],
    ];
    const results = await Promise.all(shelves.map(([, path]) => PodcastService.library(path).catch(() => [] as PodcastItem[])));
    const children: HTMLElement[] = [h("div", { class: "page-head" }, h("h1", {}, "资料库"))];
    shelves.forEach(([title], i) => {
      const items = results[i] ?? [];
      if (items.length) children.push(sectionRow(title, items));
    });
    if (children.length === 1) children.push(h("div", { class: "empty" }, "资料库还是空的"));
    c.replaceChildren(...children);
  } catch (e) {
    c.replaceChildren(h("div", { class: "empty" }, `加载失败：${e instanceof Error ? e.message : e}`));
  }
}

function renderSearch(): void {
  const c = $("#content");
  const input = h("input", {
    type: "text",
    placeholder: "搜索节目或单集…",
    autocomplete: "off",
    autofocus: true,
  }) as HTMLInputElement;
  const results = h("div", { class: "empty" }, "输入关键词开始搜索");

  const run = debounce(async () => {
    const term = input.value.trim();
    if (!term) return;
    results.className = "loading";
    results.textContent = "搜索中…";
    try {
      const items = await PodcastService.search(term);
      if (!items.length) {
        results.className = "empty";
        results.textContent = "没有结果";
        return;
      }
      results.className = "";
      results.replaceChildren(
        h("div", { class: "section" },
          h("h2", {}, "节目"),
          h("div", { class: "grid" },
            ...items.filter((i) => i.type === "podcasts").map((it) => card(it, () => { showId = it.id; navigate("show"); })),
          ),
        ),
        h("div", { class: "section" },
          h("h2", {}, "单集"),
          h("div", { class: "ep-list" },
            ...items.filter((i) => i.type === "podcast-episodes").map((it) => episodeRow(it, () => playItems([it], 0))),
          ),
        ),
      );
    } catch (e) {
      results.className = "empty";
      results.textContent = `搜索失败：${e instanceof Error ? e.message : e}`;
    }
  }, 350);
  input.addEventListener("input", () => void run());

  c.replaceChildren(
    h("div", { class: "page-head" }, h("h1", {}, "搜索")),
    h("div", { class: "search-bar" }, input),
    results,
  );
  input.focus();
}

async function renderShow(): Promise<void> {
  const c = $("#content");
  c.replaceChildren(h("div", { class: "loading" }, "正在加载…"));
  try {
    const res = await PodcastService.show(showId);
    const show = res.show;
    const eps = res.episodes;
    setGlow(show.artwork);
    const followBtn = h("button", { class: "btn primary" }, "关注");
    followBtn.addEventListener("click", async () => {
      if (!account.signedIn) {
        await doSignIn();
        if (!account.signedIn) return;
      }
      const following = followBtn.textContent === "关注";
      try {
        await PodcastService.follow(show, following);
        followBtn.textContent = following ? "已关注" : "关注";
        toast(following ? "已关注该节目" : "已取消关注");
      } catch (e) {
        toast(e instanceof Error ? e.message : "操作失败");
      }
    });
    c.replaceChildren(
      h("div", { class: "show-head" },
        h("img", { class: "art", src: show.artwork, alt: show.title }),
        h("div", { class: "info" },
          h("h1", {}, show.title),
          h("div", { class: "author" }, show.author),
          show.description ? h("div", { class: "desc" }, show.description) : null,
          h("div", { class: "show-actions" },
            h("button", {
              class: "btn primary",
              onclick: () => playItems(eps, 0),
            }, "播放最新"),
            followBtn,
          ),
        ),
      ),
      h("div", { class: "ep-list" },
        ...eps.map((it, i) => episodeRow(it, () => playItems(eps, i))),
      ),
    );
  } catch (e) {
    c.replaceChildren(h("div", { class: "empty" }, `加载失败：${e instanceof Error ? e.message : e}`));
  }
}

// ---------- sidebar / navigation ----------

function renderSidebar(): void {
  const nav: [View, string, string][] = [
    ["home", "主页", ICON.home],
    ["discover", "新发现", ICON.explore],
    ["library", "资料库", ICON.library],
    ["search", "搜索", ICON.search],
  ];
  const sb = $("#sidebar");
  sb.replaceChildren(
    h("div", { class: "brand" },
      h("div", { class: "logo" }, "🎧"),
      "馨Cast",
    ),
    h("div", { class: "nav-list" },
      h("div", { class: "nav-ind" }),
      ...nav.map(([v, label, icon]) => {
        const item = h("div", { class: `nav-item${view === v ? " active" : ""}` },
          svg(icon),
          label,
        );
        item.addEventListener("click", () => navigate(v));
        return item;
      }),
    ),
    h("div", { class: "spacer" }),
    h("div", { class: "account-box" },
      h("div", { class: "name" }, account.signedIn ? "Apple 账户" : "未登录"),
      h("button", {
        class: account.signedIn ? "secondary" : "",
        onclick: () => navigate("account"),
      }, account.signedIn ? "账户设置" : "登录"),
    ),
    (() => {
      const segBtn = (label: string, v: ThemePref) => {
        const b = h("button", { class: `seg-btn${themePref === v ? " active" : ""}` }, label);
        b.addEventListener("click", () => setThemePref(v));
        return b;
      };
      return h("div", { class: "theme-row" },
        h("div", { class: "theme-label" }, "外观"),
        h("div", { class: "seg" }, segBtn("自动", "auto"), segBtn("浅色", "light"), segBtn("深色", "dark")),
      );
    })(),
  );
  syncNavIndicator();
}

async function renderAccount(): Promise<void> {
  const c = $("#content");
  const icon = h("div", { class: "acct-icon" }, "🎙️");
  if (account.signedIn) {
    c.replaceChildren(
      h("div", { class: "acct-card" },
        icon,
        h("h1", {}, "已连接 Apple 播客"),
        h("div", { class: "acct-sub" }, `账户地区：${account.storefront.toUpperCase()}`),
        h("div", { class: "acct-note" }, "关注、收藏和播放进度将与你的 Apple 账户同步。"),
        h("div", { class: "acct-actions" },
          h("button", { class: "btn primary", onclick: () => void doSignIn() }, "管理 Apple 账户"),
          h("button", {
            class: "btn ghost",
            onclick: async () => {
              account = await PodcastService.signOut();
              renderSidebar();
              void renderAccount();
              toast("已退出登录");
            },
          }, "退出登录"),
          h("button", { class: "btn ghost", onclick: () => navigate("home") }, "返回收听"),
        ),
      ),
    );
    return;
  }
  c.replaceChildren(
    h("div", { class: "acct-card" },
      icon,
      h("h1", {}, "连接你的播客资料库"),
      h("div", { class: "acct-sub" }, "登录后继续收听，查看关注的节目和已保存单集。"),
      h("div", { class: "acct-note" }, "接下来将在 Apple 官方页面完成登录。"),
      h("div", { class: "acct-actions" },
        h("button", { class: "btn primary", onclick: () => void doSignIn() }, "继续登录"),
        h("button", { class: "btn ghost", onclick: () => navigate("home") }, "暂不登录"),
      ),
    ),
  );
}

let signInPending = false;
async function doSignIn(): Promise<void> {
  if (signInPending) {
    toast("登录窗口已打开，请在窗口中完成登录");
    return;
  }
  signInPending = true;
  toast("即将打开 Apple 官方登录页面…");
  try {
    account = await PodcastService.signIn();
  } catch {
    account = await PodcastService.account();
  } finally {
    signInPending = false;
  }
  renderSidebar();
  if (account.signedIn) {
    toast("登录成功，已同步你的资料库");
    if (view === "account") void renderAccount();
    else if (view === "library") void renderLibrary();
    else if (view === "home") void renderHome();
  } else if (view === "account") {
    void renderAccount();
  }
}

function navigate(v: View): void {
  view = v;
  renderSidebar();
  switch (v) {
    case "home": void renderHome(); break;
    case "discover": void renderDiscover(); break;
    case "library": void renderLibrary(); break;
    case "search": renderSearch(); break;
    case "show": void renderShow(); break;
    case "account": void renderAccount(); break;
  }
}

// ---------- system media (SMTC via the Media Session API) ----------

// On macOS WKWebView has no Media Session integration, so playback is
// mirrored to Go (mygo.NowPlaying) and the media keys come back through
// the "media" event. On Windows the Go side is a no-op and the Media
// Session handlers below keep driving SMTC unchanged.

function syncNowPlaying(): void {
  const item = current();
  if (!item) {
    void PodcastService.nowPlayingClear().catch(() => {});
    return;
  }
  void PodcastService
    .nowPlayingTrack(item.title, item.author, item.artwork, (item.duration ?? 0) / 1000)
    .catch(() => {});
}

function syncNowPlayingState(): void {
  const state = audio.ended ? "stopped" : audio.paused ? "paused" : "playing";
  void PodcastService.nowPlayingState(state, audio.currentTime, audio.playbackRate).catch(() => {});
}

function updateMediaSession(): void {
  const item = current();
  syncNowPlaying();
  syncNowPlayingState();
  if (!item || typeof MediaMetadata === "undefined") return;
  navigator.mediaSession.metadata = new MediaMetadata({
    title: item.title,
    artist: item.author,
    artwork: [{ src: item.artwork, sizes: "512x512", type: "image/jpeg" }],
  });
  navigator.mediaSession.playbackState = audio.paused ? "paused" : "playing";
}

function updatePositionState(): void {
  try {
    const dur = audio.duration || (current()?.duration ?? 0) / 1000;
    if (dur > 0 && isFinite(dur)) {
      navigator.mediaSession.setPositionState({
        duration: dur,
        playbackRate: audio.playbackRate,
        position: Math.min(audio.currentTime, dur),
      });
    }
  } catch { /* position state is best-effort */ }
  syncNowPlayingState();
}

function setupMediaSession(): void {
  if (!("mediaSession" in navigator)) return;
  const ms = navigator.mediaSession;
  const set = (a: MediaSessionAction, fn: MediaSessionActionHandler | null) => {
    try { ms.setActionHandler(a, fn); } catch { /* action unsupported */ }
  };
  set("play", () => { void audio.play(); });
  set("pause", () => audio.pause());
  set("previoustrack", playPrev);
  set("nexttrack", playNext);
  set("seekbackward", () => { audio.currentTime = Math.max(0, audio.currentTime - 15); });
  set("seekforward", () => { audio.currentTime += 30; });
  set("seekto", (d) => { if (d.seekTime != null) audio.currentTime = d.seekTime; });
}

// ---------- sleep timer ----------

const sleep = { mode: "off" as "off" | "end" | "min", timer: 0 };

function setSleepTimer(mode: "off" | "end" | "min", minutes?: number): void {
  if (sleep.timer) clearTimeout(sleep.timer);
  sleep.timer = 0;
  if (mode === "off") {
    sleep.mode = "off";
    toast("睡眠定时已关闭");
    return;
  }
  if (mode === "end") {
    sleep.mode = "end";
    toast("将在本集播完后停止");
    return;
  }
  sleep.mode = "min";
  sleep.timer = window.setTimeout(() => {
    audio.pause();
    sleep.mode = "off";
    toast("睡眠定时结束，已暂停播放");
  }, (minutes ?? 30) * 60_000);
  toast(`睡眠定时：${minutes} 分钟后停止`);
}

// ---------- scroll dynamics for the pill ----------

const mainEl = $("#main");
let lastScrollTop = 0;
let scrollIdle: number | undefined;

// ---------- Castflow-style motion ----------
// Values chase targets through critically damped springs (Castflow
// MotionTokens: spring(dampingRatio 1, stiffness 340) for the dock morph,
// 420 for the tab selection) — no overshoot, always settling.

function makeSpring(stiffness: number, onMove: (v: number) => void) {
  let value = 0;
  let vel = 0;
  let target = 0;
  let raf = 0;
  let last = 0;
  const tick = (now: number) => {
    const dt = Math.min(32, Math.max(8, now - last)) / 1000;
    last = now;
    const c = 2 * Math.sqrt(stiffness); // dampingRatio = 1 (critically damped)
    vel += (stiffness * (target - value) - c * vel) * dt;
    value += vel * dt;
    if (Math.abs(target - value) < 0.05 && Math.abs(vel) < 0.05) {
      value = target;
      vel = 0;
      raf = 0;
    } else {
      raf = requestAnimationFrame(tick);
    }
    onMove(value);
  };
  return {
    to(t: number): void {
      target = t;
      if (!raf) {
        last = performance.now();
        raf = requestAnimationFrame(tick);
      }
    },
    jump(v: number): void {
      value = target = v;
      vel = 0;
      onMove(value);
    },
    // paint re-emits the current value without moving (after a re-render).
    paint(): void {
      onMove(value);
    },
  };
}

// The pill's scroll dynamics: sink out of the way when scrolling down,
// come home in step when scrolling up — but never lift above its resting
// spot; moving past home read as detached from the content. Springs home
// when the scroll stops. The entrance rises in from below the same way.
const PILL_TUCK = 52; // px the pill may sink
let pillTarget = 0;

function applyPill(px: number): void {
  const bar = $("#mini-player");
  bar.style.setProperty("--pill-shift", `${px}px`);
  bar.style.setProperty("--pill-scale", String(1 - px * 0.00115));
  bar.style.setProperty("--pill-fade", String(Math.max(0.8, 1 - Math.max(0, px) * 0.0038)));
}
const pillSpring = makeSpring(340, applyPill);

// The sidebar's selection indicator slides between nav items.
const navSpring = makeSpring(420, (v) => {
  const ind = $("#sidebar .nav-ind");
  if (ind) ind.style.transform = `translateY(${v}px)`;
});

function syncNavIndicator(): void {
  const active = $("#sidebar .nav-item.active");
  const ind = $("#sidebar .nav-ind");
  if (!active || !ind) return;
  navSpring.paint(); // the rebuilt indicator resumes where the spring is
  navSpring.to(active.offsetTop);
}

mainEl.addEventListener("scroll", () => {
  const bar = $("#mini-player");
  if (!bar.classList.contains("visible")) return;
  const st = mainEl.scrollTop;
  const d = st - lastScrollTop;
  lastScrollTop = st;
  pillTarget = Math.max(0, Math.min(PILL_TUCK, pillTarget + d * 0.7));
  pillSpring.to(pillTarget);
  bar.classList.add("scrolling");
  if (scrollIdle) clearTimeout(scrollIdle);
  scrollIdle = window.setTimeout(() => {
    bar.classList.remove("scrolling");
    pillTarget = 0;
    pillSpring.to(0); // the spring settles the pill home
  }, 240);
});

// ---------- mini player ----------

const SPEEDS = [1, 1.25, 1.5, 2, 3, 0.75, 0.5];

function cycleSpeed(): void {
  const i = SPEEDS.indexOf(player.rate);
  player.rate = SPEEDS[(i + 1) % SPEEDS.length] ?? 1;
  audio.playbackRate = player.rate;
  persistQueue();
  renderMini();
}

function renderMini(): void {
  const bar = $("#mini-player");
  const item = current();
  if (!item) {
    bar.classList.remove("visible");
    return;
  }
  const wasHidden = !bar.classList.contains("visible");
  bar.classList.add("visible");
  if (wasHidden) {
    // Castflow-style entrance: the pill rises in from below on the spring.
    pillTarget = 0;
    pillSpring.jump(18);
    pillSpring.to(0);
  }
  const art = h("img", { class: "art", src: item.artwork, alt: "" });
  art.addEventListener("click", openFull);
  const body = h("div", { class: "body" },
    h("div", { class: "title" }, item.title),
    h("div", { class: "sub" }, item.author),
  );
  body.addEventListener("click", openFull);
  const speedBtn = h("button", { class: "pill-speed", title: "播放速度" }, `${player.rate}x`);
  speedBtn.addEventListener("click", cycleSpeed);
  const backBtn = h("button", { class: "pbtn", title: "后退 15 秒" }, svg(ICON.back15));
  backBtn.addEventListener("click", () => { audio.currentTime = Math.max(0, audio.currentTime - 15); });
  const playBtn = h("button", { class: "pbtn primary" }, svg(audio.paused ? ICON.play : ICON.pause));
  playBtn.addEventListener("click", toggle);
  const fwdBtn = h("button", { class: "pbtn", title: "前进 30 秒" }, svg(ICON.fwd30));
  fwdBtn.addEventListener("click", () => { audio.currentTime = audio.currentTime + 30; });
  const nextBtn = h("button", { class: "pbtn" }, svg(ICON.next));
  nextBtn.addEventListener("click", playNext);
  const queueBtn = h("button", { class: "pbtn", title: "播放队列" }, svg(ICON.queue));
  queueBtn.addEventListener("click", () => {
    openFull();
    setQueueOpen(true);
  });

  // interactive mini progress: hover reveals a thumb, click/drag seeks
  const track = h("div", { class: "mini-progress" },
    h("div", { class: "fill" }),
    h("div", { class: "thumb" }),
  );
  const fillEl = track.querySelector(".fill") as HTMLElement;
  const thumbEl = track.querySelector(".thumb") as HTMLElement;
  {
    const dur = audio.duration || item.duration / 1000 || 0;
    const pct = dur ? (audio.currentTime / dur) * 100 : 0;
    fillEl.style.width = `${pct}%`;
    thumbEl.style.left = `${pct}%`;
  }
  let dragging = false;
  const seekFromX = (clientX: number) => {
    const dur = audio.duration || item.duration / 1000 || 0;
    if (!dur) return;
    const rect = track.getBoundingClientRect();
    const pct = Math.max(0, Math.min(1, (clientX - rect.left) / rect.width));
    fillEl.style.width = `${pct * 100}%`;
    thumbEl.style.left = `${pct * 100}%`;
    audio.currentTime = pct * dur;
  };
  track.addEventListener("pointerdown", (e) => {
    e.stopPropagation();
    dragging = true;
    track.classList.add("dragging");
    track.setPointerCapture(e.pointerId);
    player.scrubbing = true;
    seekFromX(e.clientX);
  });
  track.addEventListener("pointermove", (e) => {
    if (dragging) seekFromX(e.clientX);
  });
  const endDrag = () => {
    if (!dragging) return;
    dragging = false;
    track.classList.remove("dragging");
    player.scrubbing = false;
    checkpoint();
  };
  track.addEventListener("pointerup", endDrag);
  track.addEventListener("pointercancel", endDrag);

  bar.replaceChildren(
    h("div", { class: "pill-left" }, speedBtn, backBtn, playBtn, fwdBtn),
    art,
    body,
    h("div", { class: "pill-right" }, nextBtn, queueBtn),
    track,
  );
}

// ---------- full player ----------

let queueOpenState = false;
let petalCount = 5;
const petalsEl = h("div", { class: "petals hidden" });
document.body.append(petalsEl);
function rebuildPetals(): void {
  petalsEl.replaceChildren(...petalEls(petalCount));
}
rebuildPetals();
function setQueueOpen(open: boolean): void {
  queueOpenState = open;
  $("#full-player .queue-panel")?.classList.toggle("hidden", !open);
  $("#full-player .queue-scrim")?.classList.toggle("show", open);
  if (open) renderQueuePanel();
}

function openFull(): void {
  if (!current()) return;
  $("#full-player").classList.remove("hidden");
  renderFull();
}

function closeFull(): void {
  setQueueOpen(false);
  $("#full-player").classList.add("hidden");
  petalsEl.classList.add("hidden");
}

function renderFull(): void {
  const fp = $("#full-player");
  const item = current();
  if (!item) return;
  if (!fp.classList.contains("hidden")) applyPlayerColors(item);
  fp.classList.toggle("playing", !audio.paused);

  const durSec = (audio.duration || item.duration / 1000 || 0);

  const cover = h("img", { class: "cover", src: item.artwork, alt: item.title });
  const coverArea = playerMode === "vinyl"
    ? vinylView(item)
    : h("div", { class: "cover-wrap" }, cover);

  const titleEl = h("div", { class: "fp-title" }, h("span", {}, item.title));
  // marquee only when the title overflows
  requestAnimationFrame(() => {
    if (titleEl.scrollWidth > titleEl.clientWidth) titleEl.classList.add("marquee");
  });

  const seek = h("input", {
    type: "range",
    min: "0",
    max: String(Math.floor(durSec) || 1),
    step: "1",
    value: String(Math.floor(audio.currentTime)),
  }) as HTMLInputElement;
  {
    const pct = durSec ? (audio.currentTime / durSec) * 100 : 0;
    seek.style.background = `linear-gradient(to right, var(--accent) ${pct}%, rgba(255,255,255,0.22) ${pct}%)`;
  }
  seek.addEventListener("input", () => {
    player.scrubbing = true;
    const pct = durSec ? (Number(seek.value) / durSec) * 100 : 0;
    seek.style.background = `linear-gradient(to right, var(--accent) ${pct}%, rgba(255,255,255,0.22) ${pct}%)`;
    (fp.querySelector(".fp-times")!.children[0] as HTMLElement).textContent = fmtTime(Number(seek.value));
  });
  seek.addEventListener("change", () => {
    audio.currentTime = Number(seek.value);
    player.scrubbing = false;
    checkpoint();
  });

  const backBtn = h("button", { class: "pbtn", title: "后退 15 秒" }, svg(ICON.back15));
  backBtn.addEventListener("click", () => { audio.currentTime = Math.max(0, audio.currentTime - 15); });
  const fwdBtn = h("button", { class: "pbtn", title: "前进 30 秒" }, svg(ICON.fwd30));
  fwdBtn.addEventListener("click", () => { audio.currentTime = audio.currentTime + 30; });
  const prevBtn = h("button", { class: "pbtn" }, svg(ICON.prev));
  prevBtn.addEventListener("click", playPrev);
  const nextBtn = h("button", { class: "pbtn" }, svg(ICON.next));
  nextBtn.addEventListener("click", playNext);
  const playBtn = h("button", { class: "pbtn primary" }, svg(audio.paused ? ICON.play : ICON.pause));
  playBtn.addEventListener("click", toggle);

  const speed = glassSelect(
    String(player.rate),
    [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.5, 3].map((r): [string, string] => [String(r), `${r}x`]),
    (v) => {
      player.rate = Number(v);
      audio.playbackRate = player.rate;
      persistQueue();
      renderMini();
      renderFull();
    },
    "dock-btn",
  );

  const modeBtn = h("button", { class: "fp-mode-btn", title: "切换播放器界面（唱片/封面）" }, playerMode === "vinyl" ? "🖼" : "📀");
  modeBtn.addEventListener("click", () => {
    playerMode = playerMode === "vinyl" ? "cover" : "vinyl";
    void PodcastService.setPlayerMode(playerMode).catch(() => {});
    renderFull();
  });

  const petalSlider = h("input", {
    type: "range", min: "0", max: "24", step: "1",
    value: String(petalCount), class: "petal-slider", title: "花瓣数量",
  }) as HTMLInputElement;
  petalSlider.addEventListener("input", () => {
    petalCount = Number(petalSlider.value);
    rebuildPetals();
  });
  petalSlider.addEventListener("change", () => {
    void PodcastService.setPetals(petalCount).catch(() => {});
  });
  const petalCtl = playerMode === "vinyl" ? petalSlider : null;

  const queueBtn = h("button", { class: "dock-btn", title: "播放队列" }, svg(ICON.queue));
  queueBtn.addEventListener("click", () => {
    setQueueOpen($("#full-player .queue-panel")?.classList.contains("hidden") ?? true);
  });

  const sleepSel = glassSelect(
    "off",
    [["off", "睡眠定时"], ["end", "本集结束"], ["15", "15 分钟"], ["30", "30 分钟"], ["60", "60 分钟"], ["90", "90 分钟"]],
    (v) => {
      if (v === "end") setSleepTimer("end");
      else if (v === "off") setSleepTimer("off");
      else setSleepTimer("min", Number(v));
      renderFull();
    },
    "dock-btn",
    ICON.moon,
  );
  if (sleep.mode !== "off") sleepSel.querySelector(".dock-btn")?.classList.add("on");

  const extrasDock = h("div", { class: "extras-dock" },
    speed,
    h("div", { class: "dock-div" }),
    sleepSel,
    h("div", { class: "dock-div" }),
    queueBtn,
  );

  const closeBtn = h("button", { class: "pbtn" }, svg(ICON.chevDown));
  closeBtn.addEventListener("click", closeFull);

  fp.replaceChildren(
    h("div", { class: "fp-close" }, closeBtn),
    h("div", { class: "fp-corner" }, modeBtn, petalCtl),
    coverArea,
    h("div", { class: "fp-meta" },
      titleEl,
      h("div", { class: "fp-author" }, item.author),
    ),
    h("div", { class: "fp-seek" },
      seek,
      h("div", { class: "fp-times" },
        h("span", {}, fmtTime(audio.currentTime)),
        h("span", {}, fmtTime(durSec)),
      ),
    ),
    h("div", { class: "fp-controls" }, prevBtn, backBtn, playBtn, fwdBtn, nextBtn),
    h("div", { class: "fp-extras" }, extrasDock),
    h("div", { class: "queue-scrim" }),
    h("div", { class: "queue-panel hidden" }),
  );
  if (queueOpenState) setQueueOpen(true);
  petalsEl.classList.toggle("hidden", playerMode !== "vinyl");
}

function renderQueuePanel(): void {
  const panel = $("#full-player .queue-panel");
  if (!panel) return;
  const close = h("button", { class: "queue-close", title: "关闭队列" }, svg(ICON.close));
  close.addEventListener("click", () => setQueueOpen(false));
  panel.replaceChildren(
    h("div", { class: "queue-head" },
      h("h3", {}, "播放队列"),
      h("span", { class: "queue-count" }, `${player.queue.length} 集`),
      close,
    ),
    ...player.queue.map((it, i) => {
      const row = h("div", { class: `queue-item${i === player.index ? " current" : ""}` },
        h("img", { class: "art", src: it.artwork, alt: "" }),
        h("div", { style: "min-width:0; flex:1" },
          h("div", { class: "t" }, it.title),
          h("div", { class: "s" }, it.author),
        ),
        i === player.index
          ? h("div", { class: "eq" }, h("span"), h("span"), h("span"))
          : null,
      );
      row.addEventListener("click", () => void playAt(i));
      return row;
    }),
  );
}

// ---------- global keys ----------

document.addEventListener("keydown", (e) => {
  const tag = (e.target as HTMLElement).tagName;
  if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return;
  if (e.code === "Space") {
    e.preventDefault();
    toggle();
  } else if (e.code === "ArrowRight" && e.shiftKey) {
    audio.currentTime += 30;
  } else if (e.code === "ArrowLeft" && e.shiftKey) {
    audio.currentTime = Math.max(0, audio.currentTime - 15);
  } else if (e.code === "Escape") {
    if (!$("#full-player .queue-panel")?.classList.contains("hidden")) setQueueOpen(false);
    else closeFull();
  }
});

window.addEventListener("beforeunload", () => {
  checkpoint();
  persistQueue();
});

// ---------- boot ----------

function renderTitlebar(): void {
  const bar = $("#titlebar");
  const btn = (icon: string, cls: string, title: string, fn: () => void) => {
    const b = h("button", { class: `win-btn ${cls}`, title }, svg(icon));
    b.addEventListener("click", fn);
    return b;
  };
  const noop = () => {};
  bar.replaceChildren(
    btn(ICON.winMin, "min", "最小化", isMyGo() ? () => currentWindow.minimize() : noop),
    btn(ICON.winMax, "max", "最大化", isMyGo() ? () => currentWindow.toggleMaximize() : noop),
    btn(ICON.winClose, "close", "关闭", isMyGo() ? () => currentWindow.close() : noop),
  );
}

(async () => {
  renderTitlebar();
  setupMediaSession();
  events.tray.on((cmd) => {
    if (cmd === "toggle") toggle();
  });
  events.media.on((cmd) => {
    if (cmd === "play") void audio.play().catch(() => {});
    else if (cmd === "pause") audio.pause();
    else if (cmd === "next") playNext();
    else if (cmd === "previous") playPrev();
    else if (cmd.startsWith("seek:")) {
      const t = Number(cmd.slice(5));
      if (Number.isFinite(t)) audio.currentTime = t;
    }
  });
  const savedMode = await PodcastService.playerMode().catch(() => "cover");
  if (savedMode === "vinyl") playerMode = "vinyl";
  const savedPetals = await PodcastService.petals().catch(() => 5);
  if (Number.isFinite(savedPetals)) {
    petalCount = Math.max(0, Math.min(24, savedPetals));
    rebuildPetals();
  }
  const saved = await PodcastService.theme().catch(() => "auto");
  themePref = saved === "light" || saved === "dark" ? saved : "auto";
  applyTheme();
  renderSidebar();

  try {
    account = await PodcastService.account();
    renderSidebar();
  } catch { /* keep anonymous */ }

  navigate("home");

  // restore the saved queue without autoplay
  try {
    const q = await PodcastService.loadQueue();
    if (q.items.length) {
      player.queue = q.items;
      player.rate = q.rate || 1;
      if (q.index >= 0 && q.index < q.items.length) {
        await playAt(q.index, false);
        if (q.position > 0) audio.currentTime = q.position / 1000;
        renderMini();
      }
    }
  } catch { /* fresh start */ }
})();
