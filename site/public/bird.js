// The novadesk flaps its wing, flicks its tail and bobs when the pointer comes
// over it, as the app's logo does (internal/gui/assets/app.css, .logo, with
// the same origins and keyframes). Each <img> of the penguin becomes the
// colour drawing inline, its two wings free to move; at rest it is drawn as
// fetched, so no cut shows. The nav's bird answers the whole brand link, the
// way the app's answers its corner. Without a pointer that hovers, or with
// reduced motion asked for, the images are left as they are.
(() => {
  if (window.novadeskBird) return;
  window.novadeskBird = true;
  if (!matchMedia("(hover: hover) and (pointer: fine)").matches || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const imgs = [...document.querySelectorAll('img[src$="/img/novadesk.svg"], img[src$="/img/novadesk-small.svg"]')];
  if (!imgs.length) return;

  const NS = "http://www.w3.org/2000/svg";
  const ease = "cubic-bezier(.3, 0, .3, 1)";
  const style = document.createElement("style");
  style.textContent = `
svg.mb { overflow: visible; }
.mb .tail { transform-box: view-box; transform-origin: 8.6px 19.25px; }
.mb .wing { transform-box: view-box; transform-origin: 35.4px 19.25px; }
.mb .mb-b { transform-box: view-box; transform-origin: 22px 41.3px; }
.mb.wag .tail { animation: mb-tail .9s ${ease}; }
.mb.wag .wing { animation: mb-wing .9s ${ease}; }
.mb.wag .mb-b { animation: mb-bob .9s ${ease}; }
@keyframes mb-wing { 0%, 100% { transform: none; } 12% { transform: rotate(-10deg); } 26% { transform: rotate(3deg); } 40% { transform: rotate(-8deg); } 56% { transform: rotate(2deg); } 72% { transform: rotate(-3deg); } }
@keyframes mb-tail { 0%, 100% { transform: none; } 18% { transform: rotate(16deg); } 36% { transform: rotate(-7deg); } 54% { transform: rotate(9deg); } 72% { transform: rotate(-3deg); } 86% { transform: rotate(2deg); } }
@keyframes mb-bob { 0%, 100% { transform: none; } 18% { transform: rotate(-4deg); } 40% { transform: rotate(2deg); } 62% { transform: rotate(-1deg); } }`;
  document.head.append(style);

  const strip = (node) => {
    node.removeAttribute?.("id");
    for (const el of node.querySelectorAll?.("[id]") || []) el.removeAttribute("id");
    return node;
  };
  const drawings = new Map(); // src → Promise<g#penguin> cloned per use
  const drawing = (src) => {
    if (!drawings.has(src)) {
      drawings.set(src, fetch(src).then((r) => (r.ok ? r.text() : Promise.reject())).then((text) => {
        const doc = new DOMParser().parseFromString(text, "image/svg+xml");
        const penguin = doc.querySelector("#penguin");
        if (!penguin) throw new Error("no penguin");
        return penguin;
      }));
    }
    return drawings.get(src);
  };

  for (const img of imgs) {
    drawing(img.getAttribute("src")).then((penguin) => {
      const svg = document.createElementNS(NS, "svg");
      svg.setAttribute("viewBox", "0 0 44 44");
      svg.setAttribute("aria-hidden", "true");
      svg.setAttribute("class", `${img.className} mb`.trim());
      for (const k of ["width", "height"]) if (img.hasAttribute(k)) svg.setAttribute(k, img.getAttribute(k));
      const bob = document.createElementNS(NS, "g");
      bob.setAttribute("class", "mb-b");
      for (const child of penguin.children) {
        if (child.id === "wings") {
          const tail = document.createElementNS(NS, "g");
          tail.setAttribute("class", "tail");
          const wl = child.querySelector("#wing-left");
          if (wl) tail.append(strip(wl.cloneNode(true)));
          const wing = document.createElementNS(NS, "g");
          wing.setAttribute("class", "wing");
          const wr = child.querySelector("#wing-right");
          if (wr) wing.append(strip(wr.cloneNode(true)));
          bob.append(tail, wing);
        } else {
          bob.append(strip(child.cloneNode(true)));
        }
      }
      svg.append(bob);
      img.replaceWith(svg);
      const wag = () => {
        if (svg.classList.contains("wag")) return;
        svg.classList.add("wag");
        svg.querySelector(".tail")?.addEventListener("animationend", () => svg.classList.remove("wag"), { once: true });
      };
      (svg.closest(".brand") || svg).addEventListener("mouseenter", wag);
    }, () => {}); // the picture stays an image
  }
})();
