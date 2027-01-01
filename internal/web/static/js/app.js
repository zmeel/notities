// Small improvements on top of pages that already work without JavaScript.
// Every function stays under 20 lines, like the Go code.

const LIVE_SEARCH_DELAY = 150;
const MOVE_TARGET_KEY = "notities.moveTarget";
const MIN_TOC_HEADINGS = 2;
const PREVIEW_DELAY = 3000; // milliseconds; the editor form normally gives its own
const DRAFT_PREFIX = "notities.draft.";
const FLASH_SECONDS = 4;
const TITLE_HINT_LENGTH = 80;
const FAB_SCROLL_STEP = 8; // pixels of scrolling before the + button reacts
const COPIED_SECONDS = 2;
const PHOTO_FOLDER_KEY = "notities.photoFolder";
const PHOTO_TOP = "/photos/";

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
    // Only the text field needs "input": on a checkbox it comes before
    // "change", and would undo "select all" before it could act.
    form.querySelector('[name="new_topic"]')?.addEventListener("input", update);
    rememberMoveTarget(form);
    update();
  }
}

// updateSelectionCount also switches the buttons on only when there is
// something to move and a place to move it to, so a mistake costs nothing.
// A form without a destination, such as the archive, only needs a selection.
function updateSelectionCount(form, boxes) {
  const checked = [...boxes].filter((box) => box.checked).length;
  form.querySelector("[data-selected-count]").textContent = checked;
  form.querySelector("[data-select-all]").checked = checked > 0 && checked === boxes.length;
  const target = form.querySelector("[data-move-target]");
  const newTopic = form.querySelector('[name="new_topic"]')?.value.trim() ?? "";
  const noDestination = target !== null && target.value === "" && newTopic === "";
  for (const button of form.querySelectorAll("[data-move-submit]")) {
    button.disabled = checked === 0 || noDestination;
  }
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

// setupFlash adds a close button to messages and lets plain success
// messages fade after a few seconds. Errors and undo offers stay.
function setupFlash() {
  for (const message of document.querySelectorAll("[data-flash]")) {
    const close = message.querySelector("[data-flash-close]");
    close.hidden = false;
    close.addEventListener("click", () => message.remove());
    const lasting = message.classList.contains("is-error") || message.querySelector("form");
    if (!lasting) setTimeout(() => message.classList.add("is-leaving"), FLASH_SECONDS * 1000);
    message.addEventListener("transitionend", (event) => {
      if (event.target === message && message.classList.contains("is-leaving")) message.remove();
    });
  }
}

function readStorage(key) {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function removeStorage(key) {
  try {
    localStorage.removeItem(key);
  } catch {
    // Nothing to remove when storage is unavailable.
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

// On other pages a short list of results opens under the search field
// while you type. Arrow keys choose, Enter opens, Escape closes.
function setupQuickSearch() {
  const form = document.querySelector("[data-search-form]");
  const panel = document.querySelector("[data-quick-results]");
  if (!form || !panel || document.getElementById("search-results")) return;
  const input = form.querySelector('input[type="search"]');
  const state = { timer: 0, request: null };
  input.addEventListener("input", () => {
    clearTimeout(state.timer);
    state.timer = setTimeout(() => refreshQuickResults(input, panel, state), LIVE_SEARCH_DELAY);
  });
  input.addEventListener("keydown", (event) => chooseQuickResult(event, input, panel));
  input.addEventListener("focus", () => showQuickPanel(input, panel, panel.childElementCount > 0));
  document.addEventListener("click", (event) => {
    if (!form.contains(event.target)) showQuickPanel(input, panel, false);
  });
}

async function refreshQuickResults(input, panel, state) {
  state.request?.abort();
  const query = input.value.trim();
  if (!query) return showQuickPanel(input, panel, false);
  state.request = new AbortController();
  const params = new URLSearchParams({ q: query, quick: "1" });
  try {
    const response = await fetch("/search?" + params, { signal: state.request.signal });
    if (!response.ok) return;
    panel.innerHTML = await response.text();
    input.removeAttribute("aria-activedescendant");
    showQuickPanel(input, panel, true);
  } catch (error) {
    if (error.name !== "AbortError") throw error;
  }
}

function showQuickPanel(input, panel, open) {
  panel.hidden = !open;
  input.setAttribute("aria-expanded", String(open));
  if (!open) input.removeAttribute("aria-activedescendant");
}

// chooseQuickResult moves the highlight with the arrow keys and opens the
// highlighted result with Enter. Without a highlight, Enter searches.
function chooseQuickResult(event, input, panel) {
  if (event.key === "Escape") return showQuickPanel(input, panel, false);
  const items = [...panel.querySelectorAll(".quick-item")];
  const current = items.findIndex((item) => item.classList.contains("is-active"));
  if (event.key === "Enter" && current >= 0 && !panel.hidden) {
    event.preventDefault();
    location.href = items[current].href;
    return;
  }
  const step = { ArrowDown: 1, ArrowUp: -1 }[event.key];
  if (!step || panel.hidden || items.length === 0) return;
  event.preventDefault();
  const next = (current + step + items.length + (current < 0 && step < 0 ? 1 : 0)) % items.length;
  highlightQuickItem(input, items, next);
}

// highlightQuickItem marks one result, also for screen readers: the focus
// stays in the search field, which names the marked result.
function highlightQuickItem(input, items, next) {
  items.forEach((item, i) => {
    item.id ||= "quick-item-" + i;
    item.classList.toggle("is-active", i === next);
    item.setAttribute("aria-selected", String(i === next));
  });
  input.setAttribute("aria-activedescendant", items[next].id);
}

// Makes task checkboxes clickable. In a note the page shows them in the
// same order as the server counts them; in task lists each box carries its
// number in data-task-index. The same task can be on a page twice, such as
// under today and in a list; ticking one ticks the other.
function setupTasks() {
  const tasks = [];
  for (const container of document.querySelectorAll("[data-task-url]")) {
    const boxes = container.querySelectorAll('input[type="checkbox"]');
    boxes.forEach((box, position) => {
      const index = box.dataset.taskIndex ?? position;
      box.disabled = false;
      const task = { url: container.dataset.taskUrl, index: String(index), box };
      tasks.push(task);
      box.addEventListener("change", () => saveTask(task, tasks));
    });
  }
}

async function saveTask({ url, index, box }, tasks) {
  const same = tasks.filter((task) => task.url === url && task.index === index);
  const show = (checked) => same.forEach((task) => { task.box.checked = checked; });
  show(box.checked);
  const body = new URLSearchParams({ index });
  try {
    const response = await fetch(url, { method: "POST", body });
    if (!response.ok) throw new Error(await response.text());
  } catch (error) {
    show(!box.checked);
    alert("Opslaan van het vinkje is niet gelukt. " + error.message);
  }
}

// A choice under "Weergave" shows at once. Saving waits for the choice
// before it, so the last one always wins.
function setupNoteLook() {
  const form = document.querySelector("[data-note-look]");
  if (!form) return;
  let saving = Promise.resolve();
  form.addEventListener("change", () => { saving = saving.then(() => saveNoteLook(form)); });
}

async function saveNoteLook(form) {
  const body = new URLSearchParams(new FormData(form));
  body.set("live", "1");
  const response = await fetch(form.action, { method: "POST", body }).catch(() => null);
  const saved = response?.ok && !response.redirected; // a redirect leads to the login page
  form.querySelector("[data-look-problem]").textContent =
    saved ? "" : "Niet bewaard. Controleer de verbinding en kies opnieuw.";
  if (saved) showNoteLook(await response.text(), Number(body.get("columns")));
}

// showNoteLook replaces the look classes on <html>, such as "size-normal" by
// "size-large", and leaves other classes alone.
function showNoteLook(classes, columns) {
  const root = document.documentElement.classList;
  for (const name of classes.split(" ")) {
    const kind = name.slice(0, name.indexOf("-") + 1);
    root.remove(...[...root].filter((other) => other.startsWith(kind)));
    root.add(name);
  }
  const text = document.querySelector("[data-task-url]").classList;
  text.remove("columns-2", "columns-3");
  if (columns > 1) text.add("columns-" + columns);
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

// setupTitleHint shows the title the note will get from its first line
// while the title field is empty, so an empty field never looks like a
// lost title.
function setupTitleHint() {
  const title = document.querySelector("[data-title-hint]");
  const editor = document.querySelector("[data-note-editor] textarea");
  if (!title || !editor) return;
  editor.addEventListener("input", () => {
    const first = editor.value.split("\n").map((line) => line.replace(/^#+\s*/, "").trim()).find(Boolean);
    title.placeholder = first ? first.slice(0, TITLE_HINT_LENGTH) : title.dataset.titleHint;
  });
}

// setupFilePickers shows the chosen file names next to the button that
// replaces the browser's own file field. On a note, choosing uploads at once.
function setupFilePickers() {
  for (const input of document.querySelectorAll(".file-input")) {
    const names = input.parentElement.querySelector("[data-file-names]");
    const empty = names?.textContent;
    input.addEventListener("change", () => {
      const chosen = [...input.files].map((file) => file.name).join(", ");
      if (names) names.textContent = chosen || empty;
      const form = input.form;
      if (chosen && form?.hasAttribute("data-auto-submit")) form.requestSubmit();
    });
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
  input.dispatchEvent(new Event("change", { bubbles: true }));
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

// setupAutoPreview shows the formatted note when you stop typing for a
// moment, and goes back to the Markdown as soon as you type again. The text
// field keeps the focus all the time, so on a phone the keyboard stays open
// and the next key goes straight into the text.
function setupAutoPreview() {
  const form = document.querySelector("[data-note-editor]");
  const preview = document.querySelector("[data-editor-preview]");
  if (!form || !preview) return;
  const delay = Number(form.dataset.previewDelay ?? PREVIEW_DELAY); // 0: only with the button
  const editor = form.querySelector("textarea");
  const state = { timer: 0, request: 0, scrollY: 0, imageURLs: [] };
  const back = () => hidePreview(editor, preview, state);
  editor.addEventListener("keydown", back);
  editor.addEventListener("input", () => {
    back();
    clearTimeout(state.timer);
    if (delay > 0) state.timer = setTimeout(() => showPreview(form, preview, state), delay);
  });
  setupPreviewButton(form, preview, state, back);
  // preventDefault keeps the focus in the text field.
  preview.addEventListener("mousedown", (event) => { event.preventDefault(); back(); editor.focus(); });
  preview.addEventListener("click", (event) => event.preventDefault());
}

// setupPreviewButton shows the formatted note on request, and goes back to
// the text with a second press.
function setupPreviewButton(form, preview, state, back) {
  const button = form.querySelector("[data-preview-toggle]");
  if (!button) return;
  button.hidden = false;
  button.addEventListener("click", () => (preview.hidden ? showPreview(form, preview, state, true) : back()));
}

// showPreview replaces the text with the formatted note. The automatic
// preview only comes while you are writing; the button always works.
async function showPreview(form, preview, state, asked = false) {
  const editor = form.querySelector("textarea");
  if ((!asked && document.activeElement !== editor) || editor.value.trim() === "") return;
  const request = state.request;
  const html = await fetchPreview(form, editor);
  if (html === null || request !== state.request) return; // typed again meanwhile
  preview.querySelector("[data-preview-content]").innerHTML = html;
  showPendingImages(preview, form, state);
  const suggestions = form.querySelector("[data-link-suggestions]");
  if (suggestions) suggestions.hidden = true;
  state.scrollY = window.scrollY;
  const ratio = editor.value ? editor.selectionStart / editor.value.length : 0;
  const before = pointAt(editor, ratio);
  editor.classList.add("is-previewing");
  preview.hidden = false;
  markPreviewButton(form, true);
  window.scrollBy(0, pointAt(preview, ratio) - before);
  preview.scrollTop = ratio * preview.scrollHeight - preview.clientHeight / 2; // next to another note
}

// pointAt is the place on screen that lies ratio of the way down el; it
// keeps the part you were writing in view when the preview appears.
function pointAt(el, ratio) {
  const rect = el.getBoundingClientRect();
  return rect.top + ratio * rect.height;
}

async function fetchPreview(form, editor) {
  const body = new URLSearchParams({
    title: form.querySelector('[name="title"]').value,
    content: editor.value,
    topic: form.querySelector('[name="topic"]').value,
  });
  try {
    const response = await fetch("/notes/preview", { method: "POST", body });
    return response.ok ? await response.text() : null;
  } catch {
    return null;
  }
}

// showPendingImages shows pasted pictures that are not uploaded yet.
function showPendingImages(preview, form, state) {
  const input = form.querySelector("[data-file-input]");
  for (const img of preview.querySelectorAll('img[src^="bijlage:"]')) {
    const name = decodeURIComponent(img.getAttribute("src").slice("bijlage:".length));
    const file = input && [...input.files].find((f) => f.name === name);
    if (!file) continue;
    const url = URL.createObjectURL(file);
    state.imageURLs.push(url);
    img.src = url;
  }
}

// markPreviewButton names what the button does next: show the preview, or
// go back to the text.
function markPreviewButton(form, previewing) {
  const button = form.querySelector("[data-preview-toggle]");
  if (!button) return;
  button.textContent = previewing ? "Bewerken" : "Voorbeeld";
  button.classList.toggle("is-on", previewing);
}

function hidePreview(editor, preview, state) {
  state.request++; // a preview still on its way is no longer wanted
  if (preview.hidden) return;
  preview.hidden = true;
  editor.classList.remove("is-previewing");
  markPreviewButton(editor.form, false);
  window.scrollTo(0, state.scrollY);
  state.imageURLs.forEach((url) => URL.revokeObjectURL(url));
  state.imageURLs = [];
}

// setupUnsavedWarning asks before leaving the editor with changes that are
// not saved, and saves with Ctrl+S or Cmd+S.
function setupUnsavedWarning() {
  const form = document.querySelector("[data-note-editor]");
  if (!form) return;
  const saved = editorSnapshot(form);
  const state = { leaving: false };
  form.addEventListener("submit", () => { state.leaving = true; });
  form.querySelector("[data-cancel-edit]")?.addEventListener("click", () => { state.leaving = true; });
  window.addEventListener("beforeunload", (event) => {
    if (state.leaving || editorSnapshot(form) === saved) return;
    event.preventDefault();
    event.returnValue = "";
  });
  document.addEventListener("keydown", (event) => {
    if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== "s") return;
    event.preventDefault();
    form.requestSubmit();
  });
}

// editorSnapshot is everything the form would send, to notice changes.
function editorSnapshot(form) {
  return [...new FormData(form)].map(([name, value]) =>
    name + "=" + (typeof value === "string" ? value : value.name)).join("&");
}

// setupDrafts keeps the text of the editor in this browser while you type,
// so it survives a closed tab or a crashed phone browser. Phones ignore the
// warning before leaving a page, so this is what protects text there.
function setupDrafts() {
  const form = document.querySelector("[data-note-editor]");
  if (!form) return;
  const key = DRAFT_PREFIX + form.getAttribute("action");
  const fields = { title: form.querySelector('[name="title"]'), content: form.querySelector("textarea") };
  const base = fields.content.value; // the text as saved on the server
  restoreDraft(form, key, fields, base);
  form.addEventListener("input", () => writeStorage(key, JSON.stringify(
    { base, title: fields.title.value, content: fields.content.value })));
  form.addEventListener("submit", () => removeStorage(key));
  form.querySelector("[data-cancel-edit]")?.addEventListener("click", () => removeStorage(key));
}

// restoreDraft puts back unsaved text, but only when the saved note has not
// changed since: otherwise the draft would undo a newer version.
function restoreDraft(form, key, fields, base) {
  const draft = parseDraft(readStorage(key));
  if (!draft || draft.base !== base) return removeStorage(key);
  if (draft.content === base && draft.title === fields.title.value) return;
  const original = { title: fields.title.value, content: base };
  setEditorText(fields, draft);
  const notice = form.querySelector("[data-draft-notice]");
  if (!notice) return;
  notice.hidden = false;
  notice.querySelector("button").addEventListener("click", () => {
    setEditorText(fields, original);
    removeStorage(key);
    notice.hidden = true;
  });
}

function parseDraft(text) {
  try {
    return text ? JSON.parse(text) : null;
  } catch {
    return null;
  }
}

function setEditorText(fields, text) {
  fields.title.value = text.title ?? "";
  fields.content.value = text.content ?? "";
  fields.content.dispatchEvent(new Event("input", { bubbles: true }));
}

// setupEditorBar keeps the save bar of the editor just above the keyboard
// on a phone. The bar sits at the bottom of the screen, but phone browsers
// put the keyboard over it; visualViewport says how much is covered.
function setupEditorBar() {
  const bar = document.querySelector("[data-editor-actions]");
  const viewport = window.visualViewport;
  if (!bar || !viewport) return;
  const place = () => {
    const covered = window.innerHeight - viewport.height - viewport.offsetTop;
    bar.style.setProperty("--keyboard-offset", Math.max(0, covered) + "px");
  };
  viewport.addEventListener("resize", place);
  viewport.addEventListener("scroll", place);
  place();
}

// setupTopicToggle shows or hides the smaller topics on the home page of a
// phone, where the full list would push everything else down.
function setupTopicToggle() {
  for (const button of document.querySelectorAll("[data-topic-toggle]")) {
    const list = button.previousElementSibling;
    button.hidden = false;
    button.addEventListener("click", () => {
      const open = list.classList.toggle("is-open");
      button.textContent = open ? button.dataset.less : button.dataset.more;
    });
  }
}

// setupConfirmations asks before forms with data-confirm are sent.
// setupFabScroll moves the new-note button away while you scroll down, so it
// does not cover what you read, and brings it back when you scroll up.
function setupFabScroll() {
  const fab = document.querySelector(".fab");
  if (!fab) return;
  let last = window.scrollY;
  window.addEventListener("scroll", () => {
    const y = window.scrollY;
    if (Math.abs(y - last) < FAB_SCROLL_STEP) return;
    fab.classList.toggle("is-tucked", y > last && y > FAB_SCROLL_STEP * 10);
    last = y;
  }, { passive: true });
}

// setupMenuDismiss closes small menus (a details element) with a click
// elsewhere or with Escape, as menus usually do.
function setupMenuDismiss() {
  const menus = [...document.querySelectorAll("details[data-menu-dismiss]")];
  if (menus.length === 0) return;
  const close = (keep) => menus.forEach((menu) => { if (menu !== keep) menu.open = false; });
  document.addEventListener("click", (event) => close(menus.find((menu) => menu.contains(event.target))));
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") close(null);
  });
}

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

// setupPhotoPicker opens Synology Photos in a dialog in the editor. A click
// on a folder opens it in the dialog; a click on a photo chooses it. Without
// JavaScript the button opens the folders in a new tab.
function setupPhotoPicker() {
  const button = document.querySelector("[data-photo-picker]");
  const dialog = document.querySelector("[data-photo-dialog]");
  const editor = document.querySelector("[data-note-editor] textarea");
  if (!button || !dialog || !editor || !dialog.showModal) return;
  const body = dialog.querySelector("[data-photo-body]");
  button.addEventListener("click", (event) => {
    event.preventDefault();
    dialog.showModal();
    if (!body.hasChildNodes()) loadPhotoFolder(body, readStorage(PHOTO_FOLDER_KEY) || PHOTO_TOP);
  });
  dialog.querySelector("[data-photo-close]").addEventListener("click", () => dialog.close());
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
  body.addEventListener("click", (event) => openPhotoLink(event, body));
  body.addEventListener("submit", (event) => filterPhotos(event, body));
  setupPhotoChoice(dialog, body, editor);
}

// setupPhotoChoice keeps the photos that were clicked, also when another
// folder or period opens, and puts them in the text together. They are on
// lines right below each other, so the note shows them side by side.
function setupPhotoChoice(dialog, body, editor) {
  const chosen = new Set(); // the line in the text of each photo, in order
  const show = () => showPhotoChoice(dialog, chosen);
  const clear = () => { chosen.clear(); show(); };
  body.addEventListener("photoload", show);
  body.addEventListener("click", (event) => { if (togglePhoto(event, chosen)) show(); });
  body.addEventListener("keydown", (event) => {
    if (event.key === " " && togglePhoto(event, chosen)) show();
  });
  dialog.querySelector("[data-photo-clear]").addEventListener("click", clear);
  dialog.querySelector("[data-photo-add]").addEventListener("click", () => {
    dialog.close();
    insertAtCursor(editor, [...chosen].join("\n"));
    clear();
  });
}

// togglePhoto chooses the photo of an event or takes it back, and tells
// whether there was one.
function togglePhoto(event, chosen) {
  const line = event.target.closest("a")?.dataset.photoInsert;
  if (!line) return false;
  event.preventDefault();
  if (!chosen.delete(line)) chosen.add(line);
  return true;
}

// showPhotoChoice numbers the chosen photos in the order they will have in
// the text, and says below how many there are.
function showPhotoChoice(dialog, chosen) {
  const order = [...chosen];
  for (const tile of dialog.querySelectorAll("[data-photo-insert]")) {
    const place = order.indexOf(tile.dataset.photoInsert) + 1;
    tile.setAttribute("role", "button"); // here it is no link: it chooses
    tile.setAttribute("aria-pressed", String(place > 0));
    tile.toggleAttribute("data-photo-place", place > 0);
    if (place) tile.dataset.photoPlace = place;
  }
  const count = order.length;
  dialog.querySelector("[data-photo-count]").textContent =
    count === 0 ? "Klik op de foto's die je wilt toevoegen." : count === 1 ? "1 foto gekozen" : `${count} foto's gekozen`;
  dialog.querySelector("[data-photo-clear]").hidden = count === 0;
  dialog.querySelector("[data-photo-add]").disabled = count === 0;
}

// filterPhotos shows the photos of the chosen period in the dialog.
function filterPhotos(event, body) {
  event.preventDefault();
  const period = new URLSearchParams(new FormData(event.target));
  loadPhotoFolder(body, `${event.target.getAttribute("action")}?${period}`);
}

// openPhotoLink opens a folder or period in the dialog.
function openPhotoLink(event, body) {
  const link = event.target.closest("a[data-photo-nav]");
  if (!link) return;
  event.preventDefault();
  loadPhotoFolder(body, link.getAttribute("href"), link.hasAttribute("data-photo-more"));
}

// setupImageZoom opens an image in a note large in a new tab, because the
// note shows it smaller. Images that are a link themselves keep their link.
function setupImageZoom() {
  for (const img of document.querySelectorAll(".markdown img:not(a img)")) {
    img.dataset.zoom = "";
  }
  document.addEventListener("click", (event) => {
    const img = event.target.closest?.(".markdown img[data-zoom]");
    if (img) window.open(img.currentSrc || img.src, "_blank", "noopener");
  });
}

// setupCopyButtons puts a button on every code block that copies it. The
// block scrolls sideways, so the button hangs in a box around it.
function setupCopyButtons() {
  const template = document.getElementById("copy-button");
  if (!template) return;
  for (const block of document.querySelectorAll(".markdown:not(.note-preview, [data-preview-content]) pre")) {
    const box = document.createElement("div");
    box.className = "code-block";
    block.replaceWith(box);
    box.append(block, template.content.cloneNode(true));
    box.querySelector("button").addEventListener("click", () => copyBlock(box, block));
  }
}

// copyBlock leaves out the last line break: with it, a terminal would run
// a pasted command at once.
async function copyBlock(box, block) {
  const copied = await copyText(block, block.textContent.replace(/\n$/, ""));
  const status = box.querySelector("[role=status]");
  status.textContent = copied ? "Gekopieerd" : "Kopiëren lukt niet. De code is geselecteerd.";
  box.classList.toggle("is-copied", copied);
  clearTimeout(box.copyTimer);
  box.copyTimer = setTimeout(() => {
    box.classList.remove("is-copied");
    status.textContent = "";
  }, COPIED_SECONDS * 1000);
}

// copyText falls back to the old way, which also works without HTTPS. If
// that fails too, the code is at least selected.
async function copyText(block, text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    window.getSelection().selectAllChildren(block);
    return document.execCommand("copy");
  }
}

// setupLinkForm shows that a link is being saved: Notities reads its page
// first, which can take some seconds.
function setupLinkForm() {
  const form = document.querySelector("[data-link-form]");
  if (!form) return;
  const button = form.querySelector("button");
  const show = (busy) => {
    button.disabled = busy;
    button.textContent = busy ? "Bezig met bewaren…" : "Bewaren";
  };
  form.addEventListener("submit", () => show(true));
  window.addEventListener("pageshow", () => show(false)); // also after "back"
}

// loadPhotoFolder shows a folder in the dialog and remembers it for the
// next time. A folder that is gone falls back to the top of the library.
async function loadPhotoFolder(body, url, keepScroll = false) {
  body.setAttribute("aria-busy", "true");
  const response = await fetch(url + (url.includes("?") ? "&" : "?") + "picker=1").catch(() => null);
  body.removeAttribute("aria-busy");
  if (!response?.ok) {
    if (url !== PHOTO_TOP && response) return loadPhotoFolder(body, PHOTO_TOP);
    body.textContent = "De foto's konden niet worden geladen. Probeer het opnieuw.";
    return;
  }
  body.innerHTML = await response.text();
  body.dispatchEvent(new Event("photoload"));
  if (!keepScroll) body.scrollTop = 0;
  writeStorage(PHOTO_FOLDER_KEY, url.split("?")[0]);
}

// A link to a day can point into a folded list, which then has to open first.
function setupOpenOnHash() {
  const open = () => {
    const target = location.hash ? document.getElementById(decodeURIComponent(location.hash.slice(1))) : null;
    const details = target?.closest("[data-open-on-hash]");
    if (!details || details.open) return;
    details.open = true;
    target.scrollIntoView();
  };
  open();
  window.addEventListener("hashchange", open);
}

// setupEventForm moves the end of an appointment along when its start
// changes, so it keeps taking as long as it did.
function setupEventForm() {
  const form = document.querySelector("[data-event-form]");
  if (!form) return;
  const field = (name) => form.elements[name];
  // Read as UTC: this only counts on the clock, whatever the time zone.
  const read = (part) => Date.parse(`${field(part + "-day").value}T${field(part + "-time").value || "00:00"}Z`);
  let start = read("start");
  form.addEventListener("change", (event) => {
    if (!event.target.name.startsWith("start-")) return;
    const moved = read("start") - start;
    const end = read("end") + moved;
    if (Number.isNaN(end)) return;
    start += moved;
    [field("end-day").value, field("end-time").value] = new Date(end).toISOString().slice(0, 16).split("T");
  });
}

setupSearchShortcut();
setupOpenOnHash();
setupEventForm();
setupMenu();
setupFlash();
setupMoveForms();
setupLiveSearch();
setupQuickSearch();
setupTasks();
setupNoteLook();
setupTableOfContents();
setupAutogrow();
setupLinkSuggestions();
setupImportChoices();
setupFileDrop();
setupFilePickers();
setupTitleHint();
setupAutoPreview();
setupConfirmations();
setupUnsavedWarning();
setupDrafts();
setupEditorBar();
setupTopicToggle();
setupFabScroll();
setupMenuDismiss();
setupPhotoPicker();
setupImageZoom();
setupCopyButtons();
setupLinkForm();
registerServiceWorker();
