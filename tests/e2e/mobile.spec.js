import { expect, test } from "@playwright/test";

const savedRoute = {
  from: "5",
  to: "7",
  fromName: "Bogor",
  toName: "Juanda",
};

test("custom time, update status, and mobile layout stay precise", async ({
  page,
}) => {
  await page.goto("/search?from=5&to=7&time=07%3A30");

  await expect(page.locator("#search-time")).toHaveValue("07:30");
  await expect(page.locator('[data-time-mode="custom"]')).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(page.locator(".schedule-status summary")).toContainText(
    "Data diperbarui",
  );
  await expect(page.locator(".next-train-card .departure-time")).toHaveText(
    "07:32",
  );
  await expect(page.getByText("Jadwal mulai 07:30 WIB")).toBeVisible();
  await expect(page.locator(".next-train-card [data-countdown]")).toHaveCount(0);
  await expect(page.locator(".next-train-card")).toHaveAttribute(
    "href",
    "/train/1?from=5&to=7&time=07%3A30",
  );

  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - window.innerWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);
});

test("current-time search labels the countdown as scheduled", async ({ page }) => {
  await page.goto("/search?from=5&to=7");
  const card = page.locator(".next-train-card");
  await expect(card.getByText("Jadwal berangkat dalam")).toBeVisible();
  await expect(card.locator("[data-countdown]")).toBeVisible();
});

test("empty search opens the custom departure time editor", async ({ page }) => {
  await page.goto("/search?from=7&to=5");
  await expect(page.getByText("Tidak ada jadwal untuk rute dan waktu ini")).toBeVisible();
  await expect(page.locator("#search-time")).toBeHidden();

  await page.getByRole("link", { name: "Ubah waktu" }).click();
  await expect(page.locator("#search-time")).toBeFocused();
  await expect(page.locator("#search-time")).toBeEnabled();
});

test("transit shortcut jumps past the direct departures", async ({ page }) => {
  await page.goto("/search?from=9&to=7&time=07%3A30");
  await expect(page.locator(".next-train-card")).toBeVisible();

  await page.getByRole("link", { name: "Lihat opsi transit" }).click();
  await expect(page).toHaveURL(/#transfer-options$/);
  await expect(page.getByRole("heading", { name: "Opsi transit" })).toBeInViewport();
});

test("saved route shows its next schedule and can be removed", async ({
  page,
}) => {
  await page.goto("/search?from=5&to=7&time=07%3A30");
  await page.locator(".save-route").click();
  await expect(page.locator(".save-route")).toHaveText("★ Tersimpan");

  await page.goto("/saved");
  const card = page.locator(".saved-route-card");
  await expect(card).toContainText("Bogor → Juanda");
  await expect(card.locator(".saved-departure")).toHaveText(/^\d{2}:\d{2}$/);
  await expect(card).toContainText(/KRL BGR-/);

  await page.reload();
  await expect(page.locator(".saved-route-card")).toContainText(
    "Bogor → Juanda",
  );
  await page.locator("[data-remove-saved]").click();
  await expect(page.locator("#saved-routes")).toContainText(
    "Belum ada rute tersimpan",
  );
});

test("saved routes provide a retry state when the schedule request fails", async ({
  page,
}) => {
  await page.addInitScript((route) => {
    localStorage.setItem("railnow.savedRoutes", JSON.stringify([route]));
  }, savedRoute);
  await page.route("**/api/saved-routes/schedules", (route) => route.abort());
  await page.goto("/saved");

  await expect(page.locator("#saved-routes")).toContainText(
    "Jadwal tersimpan belum dapat dimuat",
  );
  await expect(page.getByRole("button", { name: "Coba lagi" })).toBeVisible();
});

test("invalid custom time returns a clear client error", async ({ request }) => {
  const response = await request.get("/search?from=5&to=7&time=25%3A90");
  expect(response.status()).toBe(400);
  expect(await response.text()).toContain("HH:MM");
});

test("search response and page render stay within the mobile budget", async ({
  page,
  request,
}) => {
  const endpointStart = Date.now();
  const response = await request.get("/search?from=5&to=7");
  const endpointMs = Date.now() - endpointStart;
  expect(response.ok()).toBeTruthy();
  expect(endpointMs).toBeLessThan(3000);

  const renderStart = Date.now();
  await page.goto("/search?from=5&to=7");
  const renderMs = Date.now() - renderStart;
  expect(renderMs).toBeLessThan(3000);
  console.log(`search endpoint ${endpointMs}ms, page render ${renderMs}ms`);
});

test("dark status text keeps readable contrast and pages do not overflow", async ({
  page,
}) => {
  await page.addInitScript(() => {
    localStorage.setItem("jadwalkrl.theme", "dark");
  });
  for (const path of ["/", "/search?from=5&to=7", "/saved"]) {
    await page.goto(path);
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    );
    expect(overflow).toBeLessThanOrEqual(1);
  }

  await page.goto("/");
  const contrast = await page.locator(".schedule-status summary > span").first().evaluate((node) => {
    const parse = (value) => value.match(/\d+(?:\.\d+)?/g).map(Number);
    const rgb = parse(getComputedStyle(node).color);
    const bg = parse(getComputedStyle(node.closest("details")).backgroundColor);
    const luminance = (values) => {
      const channels = values.map((channel) => channel / 255).map((channel) =>
        channel <= 0.03928 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
      );
      return channels[0] * 0.2126 + channels[1] * 0.7152 + channels[2] * 0.0722;
    };
    const light = Math.max(luminance(rgb), luminance(bg));
    const dark = Math.min(luminance(rgb), luminance(bg));
    return (light + 0.05) / (dark + 0.05);
  });
  expect(contrast).toBeGreaterThan(3);
});
