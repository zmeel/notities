// Small improvements on top of pages that already work without JavaScript.
// Every function stays under 20 lines, like the Go code.

const LIVE_SEARCH_DELAY = 150;
const MOVE_TARGET_KEY = "notities.moveTarget";

// "/" puts the cursor in the search field, unless you are already typing.
function setupSearchShortcut() {
  document.addEventListener("keydown", (event) => {
    const typing = event.target.closest("input, textarea, select, [contenteditable]");
    if (event.key !== "/" || typing || event.ctrlKey || event.metaKey) return;
    const field = document.querySelector("#live-search, #search-input");
    if (!field) return;
    event.preventDefault();
    field.focus();
    field.select();
  });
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

// Shows search results while typing on the search page.
function setupLiveSearch() {
  const form = document.querySelector("[data-live-search]");
  if (!form) return;
  let timer;
  form.addEventListener("input", () => {
    clearTimeout(timer);
    timer = setTimeout(() => refreshResults(form), LIVE_SEARCH_DELAY);
  });
}

async function refreshResults(form) {
  const params = new URLSearchParams(new FormData(form));
  history.replaceState(null, "", "/search?" + params);
  params.set("partial", "1");
  const response = await fetch("/search?" + params, { headers: { Accept: "text/html" } });
  if (!response.ok) return;
  const results = document.getElementById("search-results");
  results.innerHTML = await response.text();
  setupMoveForms(results);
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
setupMoveForms();
setupLiveSearch();
setupTasks();
setupImportChoices();
