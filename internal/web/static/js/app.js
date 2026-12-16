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

// Makes task checkboxes clickable. In a note the page shows them in the
// same order as the server counts them; in task lists each box carries its
// number in data-task-index.
function setupTasks() {
  for (const container of document.querySelectorAll("[data-task-url]")) {
    const boxes = container.querySelectorAll('input[type="checkbox"]');
    boxes.forEach((box, position) => {
      const index = box.dataset.taskIndex ?? position;
      box.disabled = false;
      box.addEventListener("change", () => saveTask(container.dataset.taskUrl, box, index));
    });
  }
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

// Suggests note titles while you type a [[wiki link]] in the editor.
function setupLinkSuggestions() {
  const editor = document.querySelector("[data-link-editor]");
  const box = document.querySelector("[data-link-suggestions]");
  if (!editor || !box) return;
  let timer = 0;
  const check = () => {
    clearTimeout(timer);
    timer = setTimeout(() => suggestLinks(editor, box), LIVE_SEARCH_DELAY);
  };
  editor.addEventListener("input", check);
  editor.addEventListener("click", check);
  box.addEventListener("mousedown", (event) => event.preventDefault());
  box.addEventListener("click", (event) => {
    const button = event.target.closest("button[data-title]");
    if (button) insertLink(editor, box, button.dataset.title);
  });
}

const OPEN_LINK = /\[\[([^\]\n|]*)$/;

// openLinkText returns what was typed after an unfinished "[[", if any.
function openLinkText(editor) {
  return editor.value.slice(0, editor.selectionStart).match(OPEN_LINK)?.[1];
}

async function suggestLinks(editor, box) {
  const text = openLinkText(editor);
  if (text === undefined) {
    box.hidden = true;
    return;
  }
  const response = await fetch("/notes/titles?q=" + encodeURIComponent(text));
  showSuggestions(box, response.ok ? await response.json() : []);
}

function showSuggestions(box, titles) {
  const label = document.createElement("span");
  label.textContent = "Link naar";
  const buttons = titles.map((title) => {
    const button = document.createElement("button");
    button.type = "button";
    button.dataset.title = title;
    button.textContent = title;
    return button;
  });
  box.replaceChildren(label, ...buttons);
  box.hidden = titles.length === 0;
}

// insertLink completes the link at the cursor with the chosen title.
function insertLink(editor, box, title) {
  const cursor = editor.selectionStart;
  const before = editor.value.slice(0, cursor).replace(OPEN_LINK, () => "[[" + title + "]]");
  const after = editor.value.slice(cursor).replace(/^\]\]/, "");
  editor.value = before + after;
  editor.setSelectionRange(before.length, before.length);
  box.hidden = true;
  editor.focus();
  editor.dispatchEvent(new Event("input"));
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

// setupFileDrop lets you paste or drop files into the note text. They go
// into the file field and are uploaded when the note is saved; until then
// a "bijlage:" placeholder marks where the link will be.
function setupFileDrop() {
  const editor = document.querySelector("[data-note-editor] textarea");
  const input = document.querySelector("[data-file-input]");
  if (!editor || !input || typeof DataTransfer === "undefined") return;
  editor.addEventListener("paste", (event) => {
    if (event.clipboardData.files.length === 0) return;
    event.preventDefault();
    addFiles(editor, input, event.clipboardData.files);
  });
  editor.addEventListener("dragover", (event) => {
    event.preventDefault();
    editor.classList.add("is-dropping");
  });
  editor.addEventListener("dragleave", () => editor.classList.remove("is-dropping"));
  editor.addEventListener("drop", (event) => {
    event.preventDefault();
    editor.classList.remove("is-dropping");
    addFiles(editor, input, event.dataTransfer.files);
  });
}

function addFiles(editor, input, files) {
  const transfer = new DataTransfer();
  const names = new Set();
  for (const file of input.files) {
    transfer.items.add(file);
    names.add(file.name);
  }
  const links = [];
  for (const file of files) {
    const named = withUniqueName(file, names);
    transfer.items.add(named);
    links.push(placeholderLink(named));
  }
  input.files = transfer.files;
  insertAtCursor(editor, links.join("\n"));
}

// withUniqueName renames pasted screenshots, which are all "image.png",
// and files whose name is already taken.
function withUniqueName(file, names) {
  let name = file.name;
  if (name === "image.png" || !name) {
    name = "geplakt-" + new Date().toISOString().slice(0, 19).replace(/[-:T]/g, "") + ".png";
  }
  const dot = name.lastIndexOf(".");
  const [base, extension] = dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, ""];
  for (let n = 2; names.has(name); n++) name = `${base} (${n})${extension}`;
  names.add(name);
  return name === file.name ? file : new File([file], name, { type: file.type });
}

function placeholderLink(file) {
  const target = encodeURIComponent(file.name).replace(/[()]/g, (c) => "%" + c.charCodeAt(0).toString(16));
  const text = file.name.replace(/([[\]\\])/g, "\\$1");
  const image = file.type.startsWith("image/") ? "!" : "";
  return `${image}[${text}](bijlage:${target})`;
}

// insertAtCursor puts the links in a paragraph of their own, so an image
// never becomes part of a list item above it.
function insertAtCursor(editor, text) {
  const { selectionStart: start, selectionEnd: end, value } = editor;
  const textBefore = value.slice(0, start);
  const before = textBefore.trim() === "" || textBefore.endsWith("\n\n") ? "" : textBefore.endsWith("\n") ? "\n" : "\n\n";
  editor.setRangeText(before + text + "\n", start, end, "end");
  editor.dispatchEvent(new Event("input"));
  editor.focus();
}

// setupConfirmations asks before forms with data-confirm are sent.
function setupConfirmations() {
  document.addEventListener("submit", (event) => {
    const message = event.target.dataset && event.target.dataset.confirm;
    if (message && !window.confirm(message)) event.preventDefault();
  });
}

// registerServiceWorker makes the app installable and shows an offline page
// instead of a browser error when the server cannot be reached.
function registerServiceWorker() {
  if (!("serviceWorker" in navigator)) return;
  navigator.serviceWorker.register("/sw.js").catch(() => {});
}

setupSearchShortcut();
setupMenu();
setupMoveForms();
setupLiveSearch();
setupTasks();
setupTableOfContents();
setupAutogrow();
setupLinkSuggestions();
setupImportChoices();
setupFileDrop();
setupConfirmations();
registerServiceWorker();
