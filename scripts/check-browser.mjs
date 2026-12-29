// 由 TestBrowserSmoke 启动，仅操作 Go 测试创建的隔离夹具。
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';

const fixture = JSON.parse(process.env.RIMGO_BROWSER_FIXTURE || 'null');
assert(fixture, '请通过 RIMGO_BROWSER_TEST=1 go test ./internal/server -run TestBrowserSmoke 运行');
const { chromium } = createRequire(import.meta.url)(process.env.RIMGO_PLAYWRIGHT_MODULE || 'playwright');
const browser = await chromium.launch({
  headless: true,
  ...(process.env.RIMGO_BROWSER_EXECUTABLE ? { executablePath: process.env.RIMGO_BROWSER_EXECUTABLE } : {}),
});

try {
  const page = await browser.newPage();
  page.setDefaultTimeout(10_000);
  const pageErrors = [];
  page.on('pageerror', error => pageErrors.push(error.message));
  // 验收期间禁止页面访问本地服务以外的网络。
  await page.route('**/*', route => route.request().url().startsWith(fixture.url + '/') ? route.continue() : route.abort());
  const navigate = async name => {
    await page.locator(`#nav [data-page="${name}"]`).click();
  };
  const clickAndWait = async (selector, urlPart) => {
    await page.locator('#toast').evaluate(el => el.classList.add('hidden'));
    const response = page.waitForResponse(r => r.url().endsWith(urlPart) && r.request().method() === 'POST');
    await page.locator(selector).click();
    assert.equal((await response).status(), 200);
    await page.waitForFunction(() => !document.querySelector('#toast').classList.contains('hidden'));
  };
  const config = async () => JSON.parse(await readFile(join(fixture.dataDir, 'config.json'), 'utf8'));
  const scannedWorkshopIds = async () => page.evaluate(async () => {
    const response = await fetch('/api/mods');
    return (await response.json()).mods.filter(m => m.source === 'STEAM_WORKSHOP').map(m => m.packageId).sort();
  });

  await page.goto(fixture.url);
  await page.locator('#confirmFirstRunBtn').waitFor();
  assert.equal(await page.locator('#path_workshopDirs').inputValue(), fixture.workshopDir);
  await clickAndWait('#confirmFirstRunBtn', '/api/config/update');
  await page.locator('#confirmFirstRunBtn').waitFor({ state: 'detached' });
  assert.equal((await config()).firstRunDone, true);
  assert.notEqual((await config()).manualPaths?.workshopDirs, true);

  // 单个候选也可追加，重复点击不产生重复项。
  await page.locator('#path_workshopDirs').fill(` ${fixture.customWorkshop} \n\n`);
  const candidate = page.locator('[data-fill="path_workshopDirs"]').first();
  await candidate.click();
  await candidate.click();
  assert.equal(await page.locator('#path_workshopDirs').inputValue(), `${fixture.customWorkshop}\n${fixture.workshopDir}`);
  await clickAndWait('#savePathsBtn', '/api/config/update');
  await page.waitForFunction(() => document.querySelector('#toast').textContent === '路径已保存并重新扫描');
  assert.deepEqual((await config()).workshopDirs, [fixture.customWorkshop, fixture.workshopDir]);
  assert.deepEqual(await scannedWorkshopIds(), ['custom.workshop', 'ws.mod']);
  await clickAndWait('#reprobeBtn', '/api/probe/refresh');
  await page.waitForFunction(() => document.querySelector('#toast').textContent === '已重新探测');
  assert.deepEqual(await scannedWorkshopIds(), ['custom.workshop', 'ws.mod']);

  await page.locator('#path_workshopDirs').fill('');
  await clickAndWait('#savePathsBtn', '/api/config/update');
  await page.waitForFunction(() => document.querySelector('#toast').textContent === '路径已保存并重新扫描');
  assert.equal((await config()).manualPaths.workshopDirs, true);
  assert.deepEqual(await scannedWorkshopIds(), []);
  await clickAndWait('#reprobeBtn', '/api/probe/refresh');
  await page.waitForFunction(() => document.querySelector('#toast').textContent === '已重新探测');
  assert.deepEqual(await scannedWorkshopIds(), []);
  await page.reload();
  await page.locator('#activeList').waitFor();
  await navigate('settings');
  assert.equal(await page.locator('#path_workshopDirs').inputValue(), '');
  assert.deepEqual(pageErrors, []);
  console.log('通过：首次设置、工坊候选追加去重、多目录扫描、清空、重新探测及页面重载。');
} finally {
  await browser.close();
}
