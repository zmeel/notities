// Sends links to Notities. The popup leaves the sending to this script, so
// a link is also saved when the popup closes halfway.

import { loadSettings, sendLink } from "./notities.js";

const MENU_ITEM = "save-link";

browser.runtime.onInstalled.addListener(({ reason }) => {
  browser.menus.create({ id: MENU_ITEM, title: "Link bewaren in Notities", contexts: ["link"],
    targetUrlPatterns: ["http://*/*", "https://*/*"] });
  if (reason === "install") browser.runtime.openOptionsPage();
});

browser.menus.onClicked.addListener(async (info) => {
  if (info.menuItemId !== MENU_ITEM) return;
  const { address, token } = await loadSettings();
  if (!address || !token) return browser.runtime.openOptionsPage();
  const { ok, message } = await sendLink(info.linkUrl);
  await browser.notifications.create({ type: "basic", iconUrl: "icon.svg",
    title: ok ? "Notities" : "Niet bewaard in Notities", message });
});

browser.runtime.onMessage.addListener(({ url, comment }) => sendLink(url, comment));
