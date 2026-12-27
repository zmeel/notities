// Moves and zooms the map of a route. The server already drew the route in
// an SVG; this only changes which part shows, and which tiles are behind it.
// Every function stays under 20 lines, like the Go code.

const BASE_ZOOM = 16; // the drawing uses the pixels of this zoom level
const TILE = 256;
const MIN_ZOOM = 2;
const MAX_ZOOM = 19;
const FIT_ZOOM = 17;
const MARGIN = 28; // pixels around the route
const NAME_SIZE = 13;
const WHEEL_STEP = 60;
const KEEP_OLD_TILES = 1500; // milliseconds, until the new ones are there
const ARROWS = { ArrowLeft: [-80, 0], ArrowRight: [80, 0], ArrowUp: [0, -80], ArrowDown: [0, 80] };

for (const map of document.querySelectorAll("[data-route-map]")) setupRoute(map);

function setupRoute(map) {
  const svg = map.querySelector("svg");
  const pair = (name) => svg.dataset[name].split(" ").map(Number);
  const view = { map, svg, origin: pair("origin"), size: pair("size"), hasTiles: svg.dataset.tiles === "true",
    zoom: 0, center: [0, 0], fitted: true, pointers: new Map(), wheel: 0, touch: false, dialog: makeDialog() };
  map.classList.add("is-live");
  setupButtons(view);
  setupPointers(view);
  setupWheel(view);
  setupKeys(view);
  view.dialog.addEventListener("close", () => leaveFull(view));
  new ResizeObserver(() => (view.fitted ? fit(view) : draw(view))).observe(map);
}

function makeDialog() {
  const dialog = document.createElement("dialog");
  dialog.className = "route-dialog";
  dialog.setAttribute("aria-label", "Kaart");
  return dialog;
}

// unit is how much of the drawing fits in one pixel of the screen.
const unit = (view) => 2 ** (BASE_ZOOM - view.zoom);
const clamp = (low, value, high) => Math.min(high, Math.max(low, value));

// fit shows the whole route, at a zoom level that makes the tiles sharp.
function fit(view) {
  const { clientWidth: width, clientHeight: height } = view.map;
  if (!width || !height) return;
  const room = Math.min((width - 2 * MARGIN) / (view.size[0] || 1), (height - 2 * MARGIN) / (view.size[1] || 1));
  view.zoom = clamp(MIN_ZOOM, Math.floor(BASE_ZOOM + Math.log2(room)), FIT_ZOOM);
  view.center = [view.size[0] / 2, view.size[1] / 2];
  view.fitted = true;
  draw(view);
}

function draw(view) {
  const { clientWidth: width, clientHeight: height } = view.map;
  const scale = unit(view);
  // On whole pixels, so there are no seams between the tiles.
  const corner = (i, length) => Math.round((view.origin[i] + view.center[i]) / scale - length / 2) * scale - view.origin[i];
  const box = [corner(0, width), corner(1, height), width * scale, height * scale];
  view.svg.setAttribute("viewBox", box.join(" "));
  view.svg.querySelector(".route-places").setAttribute("font-size", NAME_SIZE * scale);
  if (view.hasTiles) drawTiles(view, box);
}

// drawTiles keeps the tiles that stay, and leaves the others behind them until
// the new ones are there.
function drawTiles(view, box) {
  const layer = view.svg.querySelector(".route-tiles");
  const wanted = tilesIn(view, box);
  for (const image of [...layer.children]) {
    if (image.toggleAttribute("data-old", !wanted.delete(image.getAttribute("href")))) layer.prepend(image);
  }
  for (const [href, [x, y, side]] of wanted) layer.append(tileImage({ href, x, y, width: side, height: side }));
  clearTimeout(view.cleaning);
  view.cleaning = setTimeout(() => {
    for (const image of layer.querySelectorAll("[data-old]")) image.remove();
  }, KEEP_OLD_TILES);
}

function tilesIn(view, [left, top, width, height]) {
  const zoom = clamp(MIN_ZOOM, Math.round(view.zoom), MAX_ZOOM);
  const side = TILE * 2 ** (BASE_ZOOM - zoom);
  const first = (at) => Math.max(0, Math.floor(at / side));
  const last = (at) => Math.min(2 ** zoom, Math.ceil(at / side));
  const [x0, y0] = view.origin;
  const tiles = new Map();
  for (let y = first(y0 + top); y < last(y0 + top + height); y++) {
    for (let x = first(x0 + left); x < last(x0 + left + width); x++) {
      tiles.set(`/tiles/${zoom}/${x}/${y}`, [x * side - x0, y * side - y0, side]);
    }
  }
  return tiles;
}

function tileImage(attributes) {
  const image = document.createElementNS("http://www.w3.org/2000/svg", "image");
  for (const [name, value] of Object.entries(attributes)) image.setAttribute(name, value);
  return image;
}

// zoomTo keeps the spot under a point of the screen where it is.
function zoomTo(view, zoom, [x, y] = [view.map.clientWidth / 2, view.map.clientHeight / 2]) {
  const before = unit(view);
  view.zoom = clamp(MIN_ZOOM, zoom, MAX_ZOOM);
  const change = before - unit(view);
  view.center[0] += (x - view.map.clientWidth / 2) * change;
  view.center[1] += (y - view.map.clientHeight / 2) * change;
  view.fitted = false;
  draw(view);
}

function moveBy(view, x, y) {
  view.center[0] = clamp(-view.origin[0], view.center[0] + x * unit(view), TILE * 2 ** BASE_ZOOM - view.origin[0]);
  view.center[1] = clamp(-view.origin[1], view.center[1] + y * unit(view), TILE * 2 ** BASE_ZOOM - view.origin[1]);
  view.fitted = false;
  draw(view);
}

function setupButtons(view) {
  const buttons = view.map.querySelector(".route-buttons");
  const actions = {
    in: () => zoomTo(view, Math.round(view.zoom) + 1),
    out: () => zoomTo(view, Math.round(view.zoom) - 1),
    full: () => (view.dialog.open ? view.dialog.close() : enterFull(view)),
  };
  buttons.hidden = false;
  buttons.addEventListener("click", (event) => {
    const button = event.target.closest("[data-route]");
    if (button) actions[button.dataset.route]();
  });
}

// The full screen is a dialog: a phone cannot make a part of a page fill
// the screen in another way, and Escape works by itself.
function enterFull(view) {
  view.place = document.createComment("map");
  view.map.replaceWith(view.place);
  view.dialog.append(view.map);
  document.body.append(view.dialog);
  view.dialog.showModal();
  nameFullButton(view, "Sluiten");
  fit(view);
}

function leaveFull(view) {
  view.place.replaceWith(view.map);
  view.dialog.remove();
  view.pointers.clear();
  nameFullButton(view, "Schermvullend");
  fit(view);
}

function nameFullButton(view, name) {
  const button = view.map.querySelector('[data-route="full"]');
  button.title = name;
  button.setAttribute("aria-label", name);
  button.focus({ preventScroll: true });
}

// In the page one finger scrolls the page, and a tap fills the screen with
// the map; there one finger moves the map. Two fingers always zoom.
function setupPointers(view) {
  const { svg, pointers } = view;
  svg.addEventListener("pointerdown", (event) => {
    if (event.button !== 0) return;
    view.touch = event.pointerType !== "mouse";
    pointers.set(event.pointerId, spotOf(view, event));
    if (!view.touch || view.dialog.open) svg.setPointerCapture(event.pointerId);
  });
  svg.addEventListener("pointermove", (event) => movePointer(view, event));
  for (const name of ["pointerup", "pointercancel"]) {
    svg.addEventListener(name, (event) => releasePointer(view, event));
  }
  svg.addEventListener("click", () => {
    if (view.touch && !view.dialog.open) enterFull(view);
  });
  svg.addEventListener("dblclick", (event) => zoomTo(view, Math.round(view.zoom) + 1, spotOf(view, event)));
}

function spotOf(view, event) {
  const frame = view.map.getBoundingClientRect();
  return [event.clientX - frame.left - view.map.clientLeft, event.clientY - frame.top - view.map.clientTop];
}

// grip is the middle of the fingers, and how far they are apart.
function grip(pointers) {
  const [a, b = a] = [...pointers.values()];
  return { x: (a[0] + b[0]) / 2, y: (a[1] + b[1]) / 2, apart: Math.hypot(a[0] - b[0], a[1] - b[1]) };
}

function movePointer(view, event) {
  const { pointers } = view;
  if (!pointers.has(event.pointerId)) return;
  const before = grip(pointers);
  pointers.set(event.pointerId, spotOf(view, event));
  if (view.touch && pointers.size === 1 && !view.dialog.open) return;
  const after = grip(pointers);
  if (before.x !== after.x || before.y !== after.y) moveBy(view, before.x - after.x, before.y - after.y);
  if (before.apart && after.apart) {
    zoomTo(view, view.zoom + Math.log2(after.apart / before.apart), [after.x, after.y]);
  }
}

// After two fingers the map goes to a whole zoom level: only then the tiles
// are sharp.
function releasePointer(view, event) {
  const last = view.pointers.size ? grip(view.pointers) : null;
  if (!view.pointers.delete(event.pointerId) || view.pointers.size) return;
  if (!Number.isInteger(view.zoom)) zoomTo(view, Math.round(view.zoom), [last.x, last.y]);
}

// In the page the wheel scrolls; with Ctrl, or on the full screen, it zooms.
function setupWheel(view) {
  view.svg.addEventListener("wheel", (event) => {
    if (!event.ctrlKey && !view.dialog.open) return;
    event.preventDefault();
    view.wheel += event.deltaY * (event.deltaMode ? 20 : 1) * (event.ctrlKey ? 4 : 1);
    if (Math.abs(view.wheel) < WHEEL_STEP) return;
    zoomTo(view, Math.round(view.zoom) - Math.sign(view.wheel), spotOf(view, event));
    view.wheel = 0;
  }, { passive: false });
}

function setupKeys(view) {
  view.map.addEventListener("keydown", (event) => {
    const step = ARROWS[event.key];
    if (!step) return;
    event.preventDefault();
    moveBy(view, ...step);
  });
}
