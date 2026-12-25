// Talks to Notities. The address and the token stay in this browser.

const TIMEOUT = 25000; // milliseconds; Notities itself reads the page for at most 10 seconds
const TAG = /^[\p{L}\p{N}_][\p{L}\p{N}_/-]*$/u; // the same rule as in Notities

export async function loadSettings() {
  const { address = "", token = "" } = await browser.storage.local.get(["address", "token"]);
  return { address, token };
}

// hostPermission is the pattern Firefox uses for access to one site. It has
// no room for a port.
export function hostPermission(address) {
  return { origins: ["https://" + new URL(address).hostname + "/*"] };
}

// sendLink saves a link and returns { ok, known, message }. known means that
// Notities already had it, and left it as it was.
export async function sendLink(url, comment = "") {
  const settings = await loadSettings();
  if (!settings.address || !settings.token) return failed("Vul eerst je adres en token in bij de instellingen.");
  const { status, message } = await post(settings, { url, comment });
  return { ok: status === 200 || status === 201, known: status === 200, message };
}

// checkSettings sends an empty link: with a good token Notities answers that
// the address is missing, and saves nothing.
export async function checkSettings(settings) {
  const { status, message } = await post(settings, {});
  return status === 400 ? { ok: true, message: "Verbonden met Notities." } : failed(message);
}

function failed(message) {
  return { ok: false, known: false, message };
}

async function post({ address, token }, link) {
  if (!(await browser.permissions.contains(hostPermission(address)))) {
    return { status: 0, message: "Firefox mag nog niet bij " + address + ". Bewaar de instellingen opnieuw." };
  }
  try {
    const response = await fetch(address + "/api/links", {
      method: "POST",
      headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
      body: JSON.stringify(link),
      credentials: "omit",
      redirect: "manual",
      signal: AbortSignal.timeout(TIMEOUT),
    });
    return { status: response.status, message: await readMessage(response) };
  } catch {
    return { status: 0, message: "Notities is niet bereikbaar. Controleer het adres en je verbinding." };
  }
}

// readMessage gives the message of Notities itself. Any other answer comes
// from something in front of it, such as the login page of Cloudflare Access.
async function readMessage(response) {
  if (response.status === 401) return "Notities herkent het token niet. Controleer de instellingen.";
  const answer = await response.json().catch(() => null);
  if (answer?.message) return answer.message;
  return "Dit antwoord komt niet van Notities. Staat er een inlogpagina voor, maak dan een uitzondering voor /api/links.";
}

// readTags turns "lekker, #snel" into ["#lekker", "#snel"]. bad is the first
// word that cannot be a tag.
export function readTags(text) {
  const words = text.split(/[\s,]+/).filter(Boolean).map((word) => word.replace(/^#/, ""));
  const bad = words.find((word) => !TAG.test(word));
  return { tags: words.map((word) => "#" + word), bad };
}
