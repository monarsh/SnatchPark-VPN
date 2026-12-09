// LuCI test: node test/openwrt/luci.mjs http://ROUTER [screenshot-dir]
// Signs in as root (no password in the test image), opens the SnatchPark
// status and settings pages and fails on script errors.
import { createRequire } from "module";

const { chromium } = createRequire(import.meta.url)("playwright");

const base = process.argv[2] || "http://172.30.0.2";
const shots = process.argv[3];
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
const errors = [];
page.on("pageerror", (e) => errors.push(page.url() + ": " + e.message));

const shot = async (name) => { if (shots) await page.screenshot({ path: `${shots}/${name}.png`, fullPage: true }); };
const step = async (name, fn) => { await fn(); console.log("ok:", name); };

try {
  await step("LuCI login", async () => {
    await page.goto(base + "/cgi-bin/luci/", { waitUntil: "domcontentloaded" });
    await page.fill('input[name="luci_username"]', "root");
    await page.fill('input[name="luci_password"]', "");
    await page.press('input[name="luci_password"]', "Enter");
    // The URL stays /cgi-bin/luci/ after login; the menu shows "Log out".
    await page.getByRole("link", { name: "Log out" }).waitFor({ timeout: 20000 });
  });
  // The stock overview page after login can log errors in Docker; count
  // only the errors of the SnatchPark pages.
  errors.length = 0;
  await step("status page", async () => {
    await page.goto(base + "/cgi-bin/luci/admin/vpn/snatchpark/status");
    await page.getByRole("heading", { name: "SnatchPark VPN" }).waitFor({ timeout: 20000 });
    await page.getByRole("heading", { name: "This router", exact: true }).waitFor({ timeout: 20000 });
    await page.getByRole("cell", { name: "hostpeer" }).waitFor({ timeout: 20000 });
    await shot("luci-status");
  });
  await step("settings page", async () => {
    await page.goto(base + "/cgi-bin/luci/admin/vpn/snatchpark/settings");
    await page.getByRole("heading", { name: "SnatchPark VPN settings" }).waitFor({ timeout: 20000 });
    await page.getByText("UDP port", { exact: true }).first().waitFor({ timeout: 20000 });
    await shot("luci-settings");
  });
  if (errors.length) throw new Error("page errors: " + errors.join(" | "));
  console.log("LuCI test passed");
} catch (e) {
  await shot("luci-failure").catch(() => {});
  console.error("LuCI test failed:", e.message);
  process.exitCode = 1;
} finally {
  await browser.close();
}
