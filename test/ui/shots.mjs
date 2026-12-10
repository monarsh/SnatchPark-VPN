// Screenshots of every web UI page for docs/manual.md.
//   node test/ui/shots.mjs URL USER PASSWORD OUT_DIR
// Run it against a server with data (test/e2e/run.sh does this when
// SPVPN_SHOTS=DIR is set). It adds one auth key; it changes nothing else.
import { createRequire } from "module";

const { chromium } = createRequire(import.meta.url)("playwright");
const [base, user, pass, out] = process.argv.slice(2);
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 860 } });
const shot = async (name, full = true) => {
  await page.waitForTimeout(400);
  await page.screenshot({ path: `${out}/${name}.png`, fullPage: full });
  console.log("shot:", name);
};
const open = async (hash, wait) => {
  await page.goto(`${base}/#/${hash}`);
  if (wait) await page.waitForSelector(wait);
};
const closeModal = async () => {
  await page.keyboard.press("Escape");
  await page.locator("[data-close]").first().click({ timeout: 1000 }).catch(() => {});
};

await page.goto(base + "/");
await page.waitForSelector("#lg-user");
await shot("web-login", false);
await page.fill("#lg-user", user);
await page.fill("#lg-pass", pass);
await page.click("#lg-go");
await page.waitForSelector("text=VPN network overview");
await page.waitForTimeout(1500);
await shot("web-dashboard");

await open("peers", "#peer-body tr");
await shot("web-peers");
await page.locator("[data-edit]").first().click();
await page.waitForSelector("#p-name");
await shot("web-peer-edit", false);
await closeModal();

await open("groups", "#grp-add");
await shot("web-groups");
await page.click("#grp-add");
await page.waitForSelector("#g-name");
await shot("web-group-add", false);
await closeModal();

await open("rules", "#rule-add");
await page.waitForTimeout(800);
await shot("web-rules");
await page.click("#rule-add");
await page.waitForSelector("#r-proto");
await shot("web-rule-add", false);
await closeModal();

await open("sites", "#site-add");
await shot("web-sites");
const find = page.getByRole("button", { name: "Find address" }).first();
if (await find.count()) {
  await find.click();
  await page.fill("#r-ip", "10.1.1.1");
  await page.keyboard.press("Enter");
  await page.waitForTimeout(800);
  await shot("web-find-address", false);
  await closeModal();
}

await open("authkeys", "#key-add");
await page.click("#key-add");
await page.waitForSelector("#k-desc");
await page.fill("#k-desc", "office PCs");
await page.fill("#k-tags", "office");
await shot("web-authkey-add", false);
await page.click("#k-save");
await page.waitForSelector(".key-box");
await shot("web-authkey-created", false);
await closeModal();
await open("authkeys", "#key-body tr");
await shot("web-authkeys");

await open("users", "#usr-roles");
await shot("web-users");
await open("setting", "text=STUN server and TURN relay");
await shot("web-settings");
await open("audit", "text=Audit Log");
await shot("web-audit", false);
await open("password", "#pw-form");
await shot("web-password", false);
await browser.close();
