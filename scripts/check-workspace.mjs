// 由 TestBrowserWorkspace 启动，只读取或编辑隔离夹具的页面草稿。
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {mkdir, readFile} from 'node:fs/promises';
import {join} from 'node:path';

const fixture = JSON.parse(process.env.RIMGO_BROWSER_FIXTURE || 'null');
assert(fixture, '请通过 TestBrowserWorkspace 运行');
const {chromium} = createRequire(import.meta.url)(process.env.RIMGO_PLAYWRIGHT_MODULE || 'playwright');
const browser = await chromium.launch({headless: true, ...(process.env.RIMGO_BROWSER_EXECUTABLE ? {executablePath: process.env.RIMGO_BROWSER_EXECUTABLE} : {})});
try {
  const page = await browser.newPage({viewport: {width: 1366, height: 768}});
  page.setDefaultTimeout(10_000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/*', route => route.request().url().startsWith(fixture.url + '/') ? route.continue() : route.abort());
  const originalXML = await readFile(fixture.modsConfig, 'utf8');
  const navigate = pageName => page.locator(`#nav [data-page="${pageName}"]`).click();
  const noOverflow = async () => {
    const layout = await page.evaluate(() => ({
      document: [document.documentElement.scrollWidth, window.innerWidth],
      main: [document.querySelector('#main').scrollWidth, document.querySelector('#main').clientWidth],
      lists: [...document.querySelectorAll('.mod-list')].filter(el => el.getClientRects().length).map(el => [el.scrollWidth, el.clientWidth, el.clientHeight]),
    }));
    assert(layout.document[0] <= layout.document[1] + 1, JSON.stringify(layout));
    assert(layout.main[0] <= layout.main[1] + 1, JSON.stringify(layout));
    for (const [scroll, width, height] of layout.lists) { assert(scroll <= width + 1, JSON.stringify(layout)); assert(height > 80, JSON.stringify(layout)); }
  };
  const screenshot = async name => {
    if (!process.env.RIMGO_BROWSER_ARTIFACT_DIR) return;
    await mkdir(process.env.RIMGO_BROWSER_ARTIFACT_DIR, {recursive: true});
    await page.locator('#toast').evaluate(el => el.classList.add('hidden'));
    await page.screenshot({path: join(process.env.RIMGO_BROWSER_ARTIFACT_DIR, name + '.png')});
  };
  await page.goto(fixture.url);
  await page.locator('#confirmFirstRunBtn').click();
  await page.locator('#confirmFirstRunBtn').waitFor({state: 'detached'});
  await navigate('mods');
  assert.equal(await page.locator('#activeList .mod-row').count(), fixture.activeCount);
  assert(await page.locator('#libraryList .mod-row').count() >= 300);
  assert.equal(await page.locator('#activeList [data-id="ui.duplicate_steam"] .name').textContent(), 'Workshop Duplicate');
  assert.match(await page.locator('#activeList .mod-row[data-id="missing.example_steam"]').textContent(), /缺失/);
  await page.locator('#activeList [data-select="ui.duplicate_steam"]').click();
  assert.equal(await page.locator('#modDetail h2').textContent(), 'Workshop Duplicate');
  await page.locator('.copy-details > summary').click();
  assert.match(await page.locator('.copy-details').textContent(), /本地/);
  assert.match(await page.locator('.copy-details').textContent(), /工坊/);
  await page.locator('#activeList [data-select="ui.catalog.150"]').click();
  const scrollBefore = await page.locator('#activeList').evaluate(el => el.scrollTop);
  assert(scrollBefore > 0);
  await navigate('profiles');
  await navigate('mods');
  assert.equal(await page.locator('#activeList').evaluate(el => el.scrollTop), scrollBefore);
  assert.match(await page.locator('#modDetail h2').textContent(), /150 中文模组/);
  await page.evaluate(() => { window.__workspaceRow = document.querySelector('#activeList .mod-row[data-id="ui.catalog.150"]'); });
  await page.locator('#activeList [data-select="ui.catalog.150"]').focus();
  await page.keyboard.press('ArrowDown');
  assert.match(await page.locator('#modDetail h2').textContent(), /151 中文模组/);
  assert.equal(await page.evaluate(() => document.querySelector('#activeList .mod-row[data-id="ui.catalog.150"]') === window.__workspaceRow), true, '选择详情不应重建列表');
  assert.equal(await page.locator('#modDetail').evaluate(el => el.scrollTop), 0);
  await page.locator('#detailTab-overview').focus();
  await page.keyboard.press('ArrowRight');
  assert.equal(await page.locator('#detailTab-rules').getAttribute('aria-selected'), 'true');
  assert.equal(await page.evaluate(() => document.activeElement.id), 'detailTab-rules');
  await page.keyboard.press('Home');
  assert.equal(await page.locator('#detailTab-overview').getAttribute('aria-selected'), 'true');
  await page.locator('#librarySearch').fill('599 中文');
  await page.waitForFunction(() => document.querySelectorAll('#libraryList .mod-row').length === 1);
  assert.equal(await page.locator('#libraryList .mod-row').count(), 1);
  assert.equal(await page.evaluate(() => document.activeElement.id), 'librarySearch');
  assert.match(await page.locator('#modDetail h2').textContent(), /151 中文模组/);
  await page.locator('#clearLibraryBtn').click();
  await page.locator('#librarySearch').fill('Broken');
  await page.waitForFunction(() => document.querySelectorAll('#libraryList .mod-row').length === 1 && document.querySelectorAll('#libraryList [data-enable]:disabled').length === 1);
  assert.equal(await page.locator('#libraryList [data-enable]:disabled').count(), 1);
  await page.locator('#clearLibraryBtn').click();
  await page.locator('#listDivider').focus();
  await page.keyboard.press('ArrowRight');
  assert.equal(await page.locator('#listDivider').getAttribute('aria-valuenow'), '47');
  await page.keyboard.press('Home');
  assert.equal(await page.locator('#listDivider').getAttribute('aria-valuenow'), '30');
  await noOverflow();
  const divider = await page.locator('#listDivider').boundingBox();
  await page.mouse.move(divider.x + divider.width / 2, divider.y + divider.height / 2);
  await page.mouse.down();
  await page.mouse.move(divider.x + 120, divider.y + divider.height / 2, {steps: 5});
  await page.mouse.up();
  assert(Number(await page.locator('#listDivider').getAttribute('aria-valuenow')) > 30);
  const split = await page.locator('#listDivider').getAttribute('aria-valuenow');
  await page.locator('#densitySelect').selectOption('compact');
  assert((await page.locator('#activeList .mod-row').first().boundingBox()).height < 45);
  await navigate('profiles');
  await navigate('mods');
  assert.equal(await page.locator('#densitySelect').inputValue(), 'compact');
  assert.equal(await page.locator('#listDivider').getAttribute('aria-valuenow'), split);
  await page.locator('#densitySelect').selectOption('standard');
  for (const [width,height] of [[1366,768],[1920,1080],[900,700],[683,384],[375,740],[320,640]]) {
    await page.setViewportSize({width,height});
    await screenshot(`workspace-${width}`);
    await noOverflow();
    if (width <= 700) {
      assert.equal(await page.locator('.library-pane').isVisible(), false);
      await page.locator('#workspaceTab-active').focus();
      await page.keyboard.press('ArrowLeft');
      assert.equal(await page.locator('.library-pane').isVisible(), true);
      assert.equal(await page.evaluate(() => document.activeElement.id), 'workspaceTab-library');
      await page.locator('#libraryList .mod-select').first().click();
      assert.equal(await page.locator('#modDetail').isVisible(), true);
      await page.keyboard.press('Escape');
      assert.equal(await page.locator('#modDetail').isVisible(), false);
      await page.locator('[data-workspace-tab="active"]').click();
      await noOverflow();
    }
  }
  await page.setViewportSize({width: 1366,height: 768});
  await page.locator('#modsSearch').fill('missing.example');
  await page.waitForFunction(() => document.querySelector('#activeList .load-index')?.textContent === '005');
  assert.equal(await page.locator('#activeList .load-index').textContent(), '005');
  await page.locator('#activeList .mod-select').click();
  assert.match(await page.locator('#modDetail').textContent(), /会原样保留/);
  await page.locator('#clearActiveBtn').click();
  await page.locator('#activeList [data-select="ui.catalog.250"]').click();
  await page.locator('#libraryList').evaluate(el => { el.scrollTop = 1000; });
  const scrolls = await page.locator('.mod-list').evaluateAll(lists => lists.map(el => el.scrollTop));
  const failDiagnosis = route => route.request().method() === 'POST' ? route.abort() : route.continue();
  await page.route('**/api/diagnostics', failDiagnosis);
  await page.locator('#activeList [data-id="ui.catalog.250"] [data-action="disable"]').click();
  await page.waitForFunction(() => document.querySelector('#activeCount').textContent.includes('/ 304'));
  assert.match(await page.locator('#modDetail h2').textContent(), /250 中文模组/);
  assert.deepEqual(await page.locator('.mod-list').evaluateAll(lists => lists.map(el => el.scrollTop)), scrolls);
  await page.locator('#diagRetryBtn').waitFor();
  await page.evaluate(() => { window.__retryRow = document.querySelector('#activeList .mod-row[data-id="ui.catalog.150"]'); });
  await page.unroute('**/api/diagnostics', failDiagnosis);
  await page.locator('#diagRetryBtn').click();
  await page.locator('#diagRetryBtn').waitFor({state: 'detached'});
  assert.equal(await page.evaluate(() => document.querySelector('#activeList .mod-row[data-id="ui.catalog.150"]') === window.__retryRow), true, '诊断刷新不应重建列表行');
  // 各低频页面在窄窗也不横向溢出，路径输入不触发写文件。
  await page.setViewportSize({width: 375,height: 740});
  for (const pageName of ['diagnostics','profiles','backups','settings']) { await navigate(pageName); await noOverflow(); await screenshot(`page-${pageName}`); }
  await page.locator('#manualPaths > summary').click();
  await noOverflow();
  assert.equal(await readFile(fixture.modsConfig, 'utf8'), originalXML);
  const backups = await page.evaluate(async () => (await (await fetch('/api/backups')).json()).backups);
  assert.deepEqual(backups, []);
  assert.deepEqual(errors, []);
  console.log('通过：600 项模组夹具、305 项启用列表、长名称、缺失/重复副本、键盘选中、滚动保持、分栏指针/键盘、密度和六种窗口尺寸；所有操作均未写入游戏。');
} finally { await browser.close(); }
