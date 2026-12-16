// Small improvements on top of pages that already work without JavaScript.
// Every function stays under 20 lines, like the Go code.

const LIVE_SEARCH_DELAY = 150;
const MOVE_TARGET_KEY = "notities.moveTarget";
const MIN_TOC_HEADINGS = 2;

// "/" or Ctrl+K puts the cursor in the search field, unless you are typing.
function setupSearchShortcut() {
  document.addEventListener("keydown", (event) => {
    const typing = event.target.closest("input, textarea, select, [contenteditable]");
    const slash = event.key === "/" && !typing && !event.ctrlKey && !event.metaKey;
    const commandK = (event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k";
    const field = document.getElementById("search-input");
    if (!field || !(slash || commandK)) return;
    event.preventDefault();
    field.focus();
    field.select();
  });
}

// On a phone the sidebar slides in from the left.
function setupMenu() {
  const button = document.querySelector("[data-menu]");
  const scrim = document.querySelector("[data-scrim]");
  if (!button || !scrim) return;
  button.addEventListener("click", (event) => {
    event.preventDefault();
    setMenuOpen(button, scrim, true);
  });
  scrim.addEventListener("click", () => setMenuOpen(button, scrim, false));
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") setMenuOpen(button, scrim, false);
  });
}

function setMenuOpen(button, scrim, open) {
  document.querySelector(".shell").classList.toggle("menu-open", open);
  scrim.hidden = !open;
  button.setAttribute("aria-expanded", String(open));
  if (open) document.querySelector("#sidebar a")?.focus();
}

// Adds "select all" and a counter to every list of movable notes.
function setupMoveForms(root = document) {
  for (const form of root.querySelectorAll("[data-move-form]")) {
    const selectAll = form.querySelector("[data-select-all]");
    if (!selectAll) continue;
    selectAll.closest("label").hidden = false;
    const boxes = () => form.querySelectorAll('input[name="id"]');
    const update = () => updateSelectionCount(form, boxes());
    selectAll.addEventListener("change", () => {
      for (const box of boxes()) box.checked = selectAll.checked;
      update();
    });
    form.addEventListener("change", update);
    rememberMoveTarget(form);
  }
}

function updateSelectionCount(form, boxes) {
  const checked = [...boxes].filter((box) => box.checked).length;
  form.querySelector("[data-selected-count]").textContent = checked;
  form.querySelector("[data-select-all]").checked = checked > 0 && checked === boxes.length;
}

// Remembers the last chosen destination, because notes are often sorted in
// batches to the same topic.
function rememberMoveTarget(form) {
  const select = form.querySelector("[data-move-target]");
  if (!select) return;
  const saved = readStorage(MOVE_TARGET_KEY);
  if (saved && [...select.options].some((option) => option.value === saved)) {
    select.value = saved;
  }
  select.addEventListener("change", () => writeStorage(MOVE_TARGET_KEY, select.value));
}

function readStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStorage(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Storage can be unavailable (private mode); remembering is optional.
  }
}

// On the search page, results follow the search field while you type.
function setupLiveSearch() {
  const results = document.getElementById("search-results");
  const form = document.querySelector("[data-search-form]");
  if (!results || !form) return;
  const state = { timer: 0, request: null };
  form.addEventListener("input", () => {
    clearTimeout(state.timer);
    state.timer = setTimeout(() => refreshResults(form, results, state), LIVE_SEARCH_DELAY);
  });
}

// refreshResults fetches the result list. A newer search cancels an older
// one, so results never arrive out of order.
async function refreshResults(form, results, state) {
  state.request?.abort();
  state.request = new AbortController();
  const params = new URLSearchParams(new FormData(form));
  history.replaceState(null, "", "/search?" + params);
  params.set("partial", "1");
  try {
    const response = await fetch("/search?" + params, { signal: state.request.signal });
    if (!response.ok) return;
    results.innerHTML = await response.text();
    setupMoveForms(results);
  } catch (error) {
    if (error.name !== "AbortError") throw error;
  }
}

// Makes task checkboxes in a note clickable. The page shows them in the
// same order as the server counts them.
function setupTasks() {
  const note = document.querySelector("[data-task-url]");
  if (!note) return;
  const boxes = note.querySelectorAll('input[type="checkbox"]');
  boxes.forEach((box, index) => {
    box.disabled = false;
    box.addEventListener("change", () => saveTask(note.dataset.taskUrl, box, index));
  });
}

async function saveTask(url, box, index) {
  const body = new URLSearchParams({ index: String(index) });
  try {
    const response = await fetch(url, { method: "POST", body });
    if (!response.ok) throw new Error(await response.text());
  } catch (error) {
    box.checked = !box.checked;
    alert("Opslaan van het vinkje is niet gelukt. " + error.message);
  }
}

// Builds a table of contents for longer notes, next to the text.
function setupTableOfContents() {
  const toc = document.querySelector("[data-toc]");
  if (!toc) return;
  const headings = [...document.querySelectorAll(".markdown h1, .markdown h2, .markdown h3")];
  const main = headings.filter((heading) => heading.tagName !== "H3");
  if (main.length < MIN_TOC_HEADINGS) return;
  headings.forEach((heading, i) => { heading.id ||= "kop-" + (i + 1); });
  const title = document.createElement("b");
  title.textContent = "Inhoud";
  toc.append(title, tocList(headings));
  toc.hidden = false;
  toc.closest("[data-note-layout]").classList.add("has-toc");
  highlightVisibleHeading(toc, headings);
}

function tocList(headings) {
  const list = document.createElement("ol");
  for (const heading of headings) {
    const link = document.createElement("a");
    link.href = "#" + heading.id;
    link.textContent = heading.textContent;
    const item = document.createElement("li");
    if (heading.tagName === "H3") item.className = "toc-sub";
    item.append(link);
    list.append(item);
  }
  return list;
}

// Marks the heading you are reading in the table of contents.
function highlightVisibleHeading(toc, headings) {
  const links = [...toc.querySelectorAll("a")];
  const observer = new IntersectionObserver((entries) => {
    const visible = entries.find((entry) => entry.isIntersecting);
    if (!visible) return;
    for (const link of links) {
      const current = link.hash === "#" + visible.target.id;
      link.toggleAttribute("aria-current", current);
      if (current) link.setAttribute("aria-current", "true");
    }
  }, { rootMargin: "-80px 0px -65% 0px" });
  headings.forEach((heading) => observer.observe(heading));
}

// Text areas grow with their text, so the whole note stays visible.
function setupAutogrow() {
  for (const area of document.querySelectorAll("[data-autogrow]")) {
    const fit = () => {
      const scroll = window.scrollY;
      area.style.height = "auto";
      area.style.height = area.scrollHeight + 4 + "px";
      window.scrollTo(0, scroll);
    };
    area.addEventListener("input", fit);
    fit();
  }
}

// In the import preview, the "new topic" field only matters for "new".
function setupImportChoices() {
  for (const select of document.querySelectorAll("[data-import-choice]")) {
    const path = select.closest("tr").querySelector('input[name="path"]');
    const update = () => { path.readOnly = select.value !== "new"; };
    select.addEventListener("change", update);
    update();
  }
}

setupSearchShortcut();
setupMenu();
setupMoveForms();
setupLiveSearch();
setupTasks();
setupTableOfContents();
setupAutogrow();
setupImportChoices();
