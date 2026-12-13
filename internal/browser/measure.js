async (args) => {
  const { selectors, props, app } = JSON.parse(args);
  await document.fonts.ready;
  const frame = () => new Promise((resolve) => requestAnimationFrame(() => resolve()));
  const settling = () => document.getAnimations().filter((a) => a.playState === "running" && Number.isFinite(a.effect?.getComputedTiming().endTime));
  await frame();
  for (let pending = settling(); pending.length; pending = settling()) {
    await Promise.allSettled(pending.map((a) => a.finished));
    await frame();
  }
  const colourProps = new Set(["color", "background-color", "border-color"]);
  const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true });

  const fmt = (L, C, H, A) => {
    const h = ((H % 360) + 360) % 360;
    return `oklch(${L.toFixed(4)} ${C.toFixed(4)} ${h.toFixed(2)} / ${A.toFixed(3)})`;
  };
  const fromRGB = (r, g, b, a) => {
    const lin = (v) => { v /= 255; return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; };
    const [R, G, B] = [lin(r), lin(g), lin(b)];
    const l = Math.cbrt(0.4122214708 * R + 0.5363325363 * G + 0.0514459929 * B);
    const m = Math.cbrt(0.2119034982 * R + 0.6806995451 * G + 0.1073969566 * B);
    const s = Math.cbrt(0.0883024619 * R + 0.2817188376 * G + 0.6299787005 * B);
    const L = 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s;
    const A = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
    const Bb = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
    return fmt(L, Math.hypot(A, Bb), Math.atan2(Bb, A) * 180 / Math.PI, a);
  };
  const normColour = (v) => {
    let m = v.match(/^oklch\(\s*([\d.]+)(%?)\s+([\d.]+)\s+([\d.]+)(?:deg)?\s*(?:\/\s*([\d.]+)(%?))?\s*\)$/);
    if (m) {
      const alpha = m[5] === undefined ? 1 : m[6] ? m[5] / 100 : +m[5];
      return fmt(m[2] ? m[1] / 100 : +m[1], +m[3], +m[4], alpha);
    }
    m = v.match(/^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+)(%?))?\s*\)$/);
    if (m) {
      const alpha = m[4] === undefined ? 1 : m[5] ? m[4] / 100 : +m[4];
      return fromRGB(+m[1], +m[2], +m[3], alpha);
    }
    canvas.clearRect(0, 0, 1, 1);
    canvas.fillStyle = "#000";
    canvas.fillStyle = v;
    canvas.fillRect(0, 0, 1, 1);
    const d = canvas.getImageData(0, 0, 1, 1).data;
    return fromRGB(d[0], d[1], d[2], d[3] / 255);
  };

  const insideClosedDetails = (e) => {
    for (let d = e.parentElement?.closest("details:not([open])"); d; d = d.parentElement?.closest("details:not([open])")) {
      if (!d.querySelector(":scope > summary")?.contains(e)) return true;
    }
    return false;
  };
  const rendered = (e) => {
    const r = e.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && e.checkVisibility({ visibilityProperty: true }) &&
      !insideClosedDetails(e) && !clippedOut(r, e.parentElement);
  };
  const clips = (v) => v === "hidden" || v === "clip";
  const scrolls = (v) => v === "auto" || v === "scroll";
  const clippedOut = (rect, el) => {
    let { left, right, top, bottom } = rect;
    for (let a = el; a && a !== document.body; a = a.parentElement) {
      const cs = getComputedStyle(a);
      const b = a.getBoundingClientRect();
      if (scrolls(cs.overflowX)) ({ left, right } = b);
      if (scrolls(cs.overflowY)) ({ top, bottom } = b);
      if (clips(cs.overflowX) && (right <= b.left || left >= b.right)) return true;
      if (clips(cs.overflowY) && (bottom <= b.top || top >= b.bottom)) return true;
    }
    return false;
  };
  const seen = (node) => {
    const el = node.parentElement;
    if (!el || !node.data.trim() || !el.checkVisibility({ visibilityProperty: true })) return false;
    const range = document.createRange();
    range.selectNodeContents(node);
    return [...range.getClientRects()].some((r) => r.width > 0 && r.height > 0 && !clippedOut(r, el));
  };
  const visibleText = () => {
    const out = [];
    const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n; n = walker.nextNode()) if (seen(n)) out.push(n.data);
    return out.join(" ").replace(/\s+/g, " ").trim();
  };

  const matched = new Set();
  const nodes = {};
  const mappedAncestors = (e) => {
    const chain = [];
    for (let a = e.parentElement; a; a = a.parentElement) {
      const hit = Object.entries(selectors).find(([, sel]) => a.matches(sel));
      if (hit) chain.push({ name: hit[0], el: a });
    }
    return chain;
  };
  const measureEl = (el, name) => {
    const box = el.getBoundingClientRect();
    const cs = getComputedStyle(el);
    const out = {
      top: box.top + scrollY, left: box.left + scrollX, width: box.width, height: box.height,
    };
    const side = ["top", "right", "bottom", "left"].find((s) =>
      !["none", "hidden"].includes(cs.getPropertyValue(`border-${s}-style`)) && parseFloat(cs.getPropertyValue(`border-${s}-width`)) > 0);
    for (const p of props) {
      if (p in out) { out[p] = `${out[p]}px`; continue; }
      if (p === "border-color" || p === "border-width") {
        const v = side ? cs.getPropertyValue(`border-${side}-${p.slice(7)}`) : "";
        out[p] = p === "border-width" ? v || "0px" : v ? normColour(v) : "none";
        continue;
      }
      const v = cs.getPropertyValue(p);
      out[p] = colourProps.has(p) ? normColour(v) : v;
    }
    const chain = mappedAncestors(el);
    const anc = chain[0];
    const ab = anc?.el.getBoundingClientRect();
    const rel = anc ? { top: box.top - ab.top, left: box.left - ab.left } : null;
    return { found: true, tag: el.tagName.toLowerCase(), text: el.textContent.trim(), context: anc?.name ?? "", depth: chain.length, region: chain.at(-1)?.name ?? name, rel, props: out };
  };
  const instances = {};
  for (const [name, sel] of Object.entries(selectors)) {
    const all = [...document.querySelectorAll(sel)];
    all.forEach((e) => matched.add(e));
    instances[name] = all.filter(rendered).map((e) => measureEl(e, name));
    nodes[name] = instances[name][0] ?? { found: false, props: {} };
  }

  const unmapped = [];
  const add = (selector, e) => unmapped.push({ selector, text: e.textContent.trim() });
  if (app) {
    document.querySelectorAll("[data-component]").forEach((e) => {
      if (!matched.has(e) && rendered(e)) add(`[data-component="${e.getAttribute("data-component")}"]`, e);
    });
  } else {
    const ruled = new Set();
    const walk = (rules) => {
      for (const r of rules) {
        if (r.selectorText) for (const m of r.selectorText.matchAll(/\.(-?[_a-zA-Z][\w-]*)/g)) ruled.add(m[1]);
        if (r.cssRules) walk(r.cssRules);
      }
    };
    for (const sheet of document.styleSheets) {
      try { walk(sheet.cssRules); } catch (e) { if (e.name !== "SecurityError") throw e; }
    }
    document.querySelectorAll("[class]").forEach((e) => {
      if (matched.has(e) || !rendered(e)) return;
      e.classList.forEach((c) => { if (ruled.has(c)) add(`.${c}`, e); });
    });
  }
  return JSON.stringify({ nodes, instances, text: visibleText(), unmapped: unmapped.sort((a, b) => (a.selector + "\0" + a.text < b.selector + "\0" + b.text ? -1 : 1)) });
}
