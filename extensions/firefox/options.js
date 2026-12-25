// The settings: where Notities is and the token to save links with.

import { checkSettings, hostPermission, loadSettings } from "./notities.js";

const form = document.getElementById("settings-form");
const address = document.getElementById("address");
const token = document.getElementById("token");

async function start() {
  const saved = await loadSettings();
  address.value = saved.address;
  token.value = saved.token;
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  const settings = { address: readAddress(address.value), token: token.value.trim() };
  if (!settings.address) return showMessage("Vul een adres in dat met https:// begint.", "error");
  // Firefox only lets a click ask for access, so this comes before any other wait.
  const allowed = await browser.permissions.request(hostPermission(settings.address));
  if (!allowed) return showMessage("Zonder deze toestemming kan de extensie niets naar Notities sturen.", "error");
  await browser.storage.local.set(settings);
  address.value = settings.address;
  showMessage("Bezig met testen…");
  const { ok, message } = await checkSettings(settings);
  showMessage(message, ok ? "done" : "error");
});

// readAddress keeps the start of an address, "https://notities.example.nl",
// or returns "" when it is not a safe web address.
function readAddress(text) {
  const typed = text.trim();
  try {
    const url = new URL(typed.includes("://") ? typed : "https://" + typed);
    return url.protocol === "https:" ? url.origin : "";
  } catch {
    return "";
  }
}

function showMessage(text, kind = "") {
  const message = document.getElementById("message");
  message.textContent = text;
  message.className = kind;
  message.hidden = false;
}

start();
