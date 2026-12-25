// The panel under the button in the toolbar: saves the page in this tab.

import { loadSettings, readTags } from "./notities.js";

const form = document.getElementById("link-form");
const comment = document.getElementById("comment");
const tagField = document.getElementById("tags");

async function start() {
  document.getElementById("open-settings").addEventListener("click", openSettings);
  const { address, token } = await loadSettings();
  if (!address || !token) return showMessage("Vul eerst je adres en token in bij Instellingen.");
  const [tab] = await browser.tabs.query({ active: true, currentWindow: true });
  if (!/^https?:/.test(tab?.url ?? "")) return showMessage("Deze pagina heeft geen webadres om te bewaren.");
  document.getElementById("page-title").textContent = tab.title;
  document.getElementById("page-address").textContent = tab.url;
  form.hidden = false;
  comment.focus();
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    save(tab.url);
  });
}

async function save(url) {
  const { tags, bad } = readTags(tagField.value);
  if (bad !== undefined) return showMessage(`“${bad}” kan geen tag zijn. Gebruik letters, cijfers, - en _.`, "error");
  const button = form.querySelector("button");
  button.disabled = true;
  showMessage("Bezig met bewaren…");
  const note = [comment.value.trim(), ...tags].filter(Boolean).join(" ");
  const { ok, known, message } = await browser.runtime.sendMessage({ url, comment: note });
  const ignored = known && note ? ". Je opmerking en tags zijn niet toegevoegd; dat kan in Notities zelf." : "";
  showMessage(message + ignored, ok ? "done" : "error");
  form.hidden = ok;
  button.disabled = false;
}

function showMessage(text, kind = "") {
  const message = document.getElementById("message");
  message.textContent = text;
  message.className = kind;
  message.hidden = false;
}

async function openSettings() {
  await browser.runtime.openOptionsPage();
  window.close();
}

start();
