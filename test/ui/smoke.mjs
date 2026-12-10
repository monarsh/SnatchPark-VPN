// Web UI smoke test: node test/ui/smoke.mjs http://127.0.0.1:8080 [screenshot-dir]
// Signs in as admin/admin, sets a new password, adds a site, a subnet, a group
// and a rule, then checks that an operator cannot open the Users page.
import { createRequire } from "module";

// require() also finds a global install through NODE_PATH.
const { chromium } = createRequire(import.meta.url)("playwright");

const base = process.argv[2] || "http://127.0.0.1:8080";
const shots = process.argv[3];
const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1400, height: 900 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
// A 401 from "who am I?" while signed out is normal.
page.on("console", (m) => { if (m.type() === "error" && !m.text().includes("status of 401")) errors.push(m.text()); });

const step = async (name, fn) => { await fn(); console.log("ok:", name); };
const shot = async (name) => { if (shots) await page.screenshot({ path: `${shots}/${name}.png`, fullPage: true }); };

await step("login page", async () => {
  await page.goto(base + "/");
  await page.fill("#lg-user", "admin");
  await page.fill("#lg-pass", "admin");
  await page.click("#lg-go");
});
await step("forced password change", async () => {
  await page.waitForSelector("#pw-forced");
  await page.fill("#pw-current", "admin");
  await page.fill("#pw-new", "ui-admin-pass");
  await page.fill("#pw-repeat", "ui-admin-pass");
  await page.click("#pw-save");
  await page.waitForSelector("text=VPN network overview");
  await shot("dashboard");
});
await step("add site System A", async () => {
  await page.goto(base + "/#/sites");
  await page.click("#site-add");
  await page.fill("#s-name", "System A");
  await page.click("#s-save");
  await page.waitForSelector("h2:has-text('System A')");
});
await step("add subnet 10.0.0.0/8", async () => {
  await page.click("[data-add-subnet]");
  await page.fill("#n-real", "10.0.0.0/8");
  await page.click("#n-save");
  await page.waitForSelector("td:has-text('10.0.0.0/8')");
  await shot("sites");
});
await step("add group and rule", async () => {
  await page.goto(base + "/#/groups");
  await page.click("#grp-add");
  await page.fill("#g-name", "admins");
  await page.click("#g-save");
  await page.waitForSelector("td:has-text('admins')");
  await page.goto(base + "/#/rules");
  await page.click("#rule-add");
  await page.check("#r-src input[value^='group:']");
  await page.check("#r-dst input[value^='site:']");
  await page.click("#r-save");
  await page.waitForSelector("#rule-body tr td:has-text('#1')");
  await shot("rules");
});
await step("auth key", async () => {
  await page.goto(base + "/#/authkeys");
  await page.click("#key-add");
  await page.click("#k-save");
  await page.waitForSelector(".key-box");
  const key = await page.textContent(".key-box");
  if (!key.startsWith("spk_")) throw new Error("bad key " + key);
  await shot("authkey");
});
await step("copy buttons work without the Clipboard API (plain HTTP)", async () => {
  // On http://SERVER:8080 the browser has no navigator.clipboard.
  await page.evaluate(() => Object.defineProperty(navigator, "clipboard", { value: undefined, configurable: true }));
  const paste = async () => {
    await page.evaluate(() => {
      document.getElementById("paste-check")?.remove();
      const ta = document.createElement("textarea");
      ta.id = "paste-check";
      document.getElementById("modal").appendChild(ta);
    });
    await page.focus("#paste-check");
    await page.keyboard.press("Control+V");
    return page.inputValue("#paste-check");
  };
  const key = (await page.textContent(".key-box")).trim();
  await page.click("#k-copy");
  if ((await paste()) !== key) throw new Error("Copy key did not copy the key");
  await page.click("#k-copy-cmd");
  const cmd = await paste();
  if (!cmd.startsWith("sudo spvpn login --server ") || !cmd.includes(key)) throw new Error("Copy commands copied: " + cmd);
});
await step("rule form offers tags of auth keys and takes typed tags", async () => {
  await page.click("#modal [data-close]"); // "Done" of the key dialog
  await page.goto(base + "/#/authkeys");
  await page.click("#key-add");
  await page.fill("#k-tags", "keytag");
  await page.click("#k-save");
  await page.waitForSelector(".key-box");
  await page.click("#modal [data-close]");
  await page.goto(base + "/#/rules");
  await page.click("#rule-add");
  await page.waitForSelector("#r-src input[value='tag:keytag']");
  await page.check("#r-src input[value='tag:keytag']");
  await page.fill("#r-dst-tags", "typedtag");
  await page.click("#r-save");
  await page.waitForSelector("#rule-body td:has-text('tag: typedtag')");
  await page.waitForSelector("#rule-body td:has-text('tag: keytag')");
});
await step("users page: change password button and roles", async () => {
  await page.goto(base + "/#/users");
  await page.waitForSelector("#usr-roles");
  await page.getByRole("button", { name: "Change password", exact: true }).first().waitFor();
  const roles = await page.textContent("#usr-roles");
  for (const t of ["admin", "operator", "Can change", "Can only view", "No access"]) {
    if (!roles.includes(t)) throw new Error("roles card lacks " + t);
  }
  await shot("users");
});
await step("operator cannot open Users", async () => {
  await page.goto(base + "/#/users");
  await page.click("#usr-add");
  await page.fill("#u-user", "op1");
  await page.fill("#u-pass", "operator-pass");
  await page.selectOption("#u-role", "operator");
  await page.click("#u-save");
  await page.waitForSelector("td:has-text('op1')");
  await page.click("#btn-logout");
  await page.fill("#lg-user", "op1");
  await page.fill("#lg-pass", "operator-pass");
  await page.click("#lg-go");
  await page.waitForSelector("text=VPN network overview");
  if (await page.isVisible("#nav-users")) throw new Error("operator sees Users link");
  await page.goto(base + "/#/users");
  await page.waitForSelector("text=VPN network overview");
});
await browser.close();
if (errors.length) {
  console.error("browser errors:\n" + errors.join("\n"));
  process.exit(1);
}
console.log("UI smoke test passed");
