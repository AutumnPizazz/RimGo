// 由 TestBrowserSmoke 启动，仅操作 Go 测试创建的隔离夹具。
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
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
  const clickAndWait = async (selector, urlPart, method = 'POST') => {
    await page.locator('#toast').evaluate(el => el.classList.add('hidden'));
    const response = page.waitForResponse(r => r.url().endsWith(urlPart) && r.request().method() === method);
    await page.locator(selector).click();
    assert.equal((await response).status(), 200);
    await page.waitForFunction(() => !document.querySelector('#toast').classList.contains('hidden'));
  };
  const config = async () => JSON.parse(await readFile(join(fixture.dataDir, 'config.json'), 'utf8'));
  const originalXML = await readFile(fixture.modsConfig, 'utf8');
  const activeIDs = () => page.locator('#activeList .row').evaluateAll(rows => rows.map(row => row.dataset.id));
  const fileActiveIDs = async () => {
    const xml = await readFile(fixture.modsConfig, 'utf8');
    return Array.from(xml.match(/<activeMods>([\s\S]*?)<\/activeMods>/)[1].matchAll(/<li>(.*?)<\/li>/g), match => match[1]);
  };
  const getJSON = async path => page.evaluate(async path => (await fetch(path)).json(), path);
  const assertUnwritten = async () => {
    assert.equal(await readFile(fixture.modsConfig, 'utf8'), originalXML);
    assert.deepEqual((await getJSON('/api/backups')).backups, []);
  };
  const waitForToast = async text => page.waitForFunction(text => document.querySelector('#toast').textContent.includes(text), text);
  const saveConfirmation = async (selector, reason, title) => {
    const pending = page.waitForResponse(r => r.url().endsWith('/api/save') && r.request().method() === 'POST');
    await page.locator(selector).click();
    const response = await pending;
    assert.equal(response.status(), 409);
    assert.equal((await response.json()).reason, reason);
    await page.locator('#confirmCancel').waitFor();
    assert.equal(await page.locator('.modal h3').textContent(), title);
    assert.equal(await page.evaluate(() => document.activeElement.id), 'confirmCancel');
  };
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
  console.log('通过：首次设置、工坊候选追加去重、多目录扫描、清空、重新探测及页面重载。');

  await navigate('mods');
  assert.equal(await page.locator('#nav [aria-current="page"]').getAttribute('data-page'), 'mods');
  assert.equal(await page.locator('#saveBtn').textContent(), '保存到游戏');
  const initialOrder = await activeIDs();
  // 两栏独立搜索；选中详情、启停和跨页返回不写入游戏。
  await page.locator('#librarySearch').fill('Catalog Author');
  assert.equal(await page.locator('#libraryList .row').count(), 1);
  await page.locator('#libraryList [data-select="ui.catalog"]').click();
  assert.equal(await page.locator('#modDetail h2').textContent(), 'Catalog Mod');
  await page.locator('[data-enable="ui.catalog"]').click();
  assert.deepEqual(await activeIDs(), [...initialOrder, 'ui.catalog']);
  await page.locator('#detailUpBtn').click();
  assert.equal((await activeIDs()).at(-2), 'ui.catalog');
  await page.locator('#detailDownBtn').click();
  assert.equal((await activeIDs()).at(-1), 'ui.catalog');
  await page.waitForTimeout(50);
  assert.equal(await page.locator('#modDetail h2').textContent(), 'Catalog Mod');
  await page.locator('[data-action="disable"][data-id="ui.catalog"]').click();
  assert.deepEqual(await activeIDs(), initialOrder);
  await page.locator('#librarySearch').fill('');
  await page.locator('#activeList [data-select="test.consumer"]').click();
  await page.locator('[data-detail-tab="rules"]').click();
  await page.locator('#ruleTarget').selectOption('test.dep');
  await clickAndWait('#addRuleBtn', '/api/rules/user', 'PUT');
  await page.locator('[data-del-rule="loadAfter:test.dep"]').waitFor();
  assert.equal(await page.locator('#modDetail [aria-selected="true"]').textContent(), '依赖与规则');
  await page.locator('[data-del-rule="loadAfter:test.dep"]').click();
  await page.locator('[data-del-rule="loadAfter:test.dep"]').waitFor({state: 'detached'});
  await navigate('profiles');
  await navigate('mods');
  assert.equal(await page.locator('#modDetail h2').textContent(), 'Consumer');
  await page.locator('#modsSearch').fill('Harmony');
  await page.locator('#issueErrors').click();
  await page.locator('#issueDrawer [data-jump="test.consumer"]').first().click();
  assert.match(await page.locator('#locateNotice').textContent(), /被筛选条件隐藏/);
  assert.deepEqual(await activeIDs(), ['brrainz.harmony']);
  await page.locator('#clearLocateBtn').click();
  assert.equal(await page.locator('#activeList .selected').getAttribute('data-id'), 'test.consumer');
  await page.locator('#problemFilter').selectOption('error');
  assert.deepEqual(await activeIDs(), ['test.consumer', 'test.dep']);
  await page.locator('#problemFilter').selectOption('ALL');
  await page.locator('#issueToggle').click();
  await page.locator('#dismissLocateBtn').click();
  console.log('通过：问题抽屉、错误筛选、隐藏目标提示及明确清除筛选后定位。');
  await assertUnwritten();
  if (process.env.RIMGO_BROWSER_ARTIFACT_DIR) {
    await mkdir(process.env.RIMGO_BROWSER_ARTIFACT_DIR, {recursive: true});
    await page.setViewportSize({width: 1366, height: 768});
    await page.locator('[data-detail-tab="overview"]').click();
    await page.screenshot({path: join(process.env.RIMGO_BROWSER_ARTIFACT_DIR, 'workspace.png')});
  }
  console.log('通过：双列表独立搜索、选中详情、追加启用与停用、规则编辑和跨页上下文保留。');
  await page.locator('#modsSearch').fill('test');
  assert.equal(await page.evaluate(() => document.activeElement.id), 'modsSearch', '输入过滤条件后应保留搜索框焦点');
  assert.deepEqual(await activeIDs(), ['test.consumer', 'test.dep']);
  await page.locator('#sourceFilter').selectOption('LOCAL');
  assert.deepEqual(await page.locator('#activeList .load-index').allTextContents(), ['004', '005']);
  await page.locator('[data-id="test.consumer"].row .grab').dragTo(page.locator('[data-id="test.dep"].row'));
  await page.waitForFunction(() => document.querySelector('#activeList .row').dataset.id === 'test.dep');
  assert.deepEqual(await activeIDs(), ['test.dep', 'test.consumer']);
  assert.match(await page.locator('#draftStatus').textContent(), /草稿未保存/);
  await navigate('profiles');
  assert.equal(await page.locator('#nav [aria-current="page"]').getAttribute('data-page'), 'profiles');
  assert.match(await page.locator('#draftStatus').textContent(), /草稿未保存/);
  await navigate('mods');
  await assertUnwritten();
  // 撤销也应恢复原列表对应的诊断，避免保留已排序草稿的诊断结果。
  await page.locator('#revertBtn').click();
  await page.waitForFunction(() => document.querySelector('#activeList .row').dataset.id === 'test.consumer');
  await page.waitForFunction(() => [...document.querySelectorAll('#activeList .tag.err')].some(el => el.textContent.includes('错误')));
  await page.locator('#modsSearch').fill('');
  await page.locator('#sourceFilter').selectOption('ALL');
  assert.deepEqual(await activeIDs(), initialOrder);
  assert.equal(await page.locator('#draftStatus').textContent(), '与游戏配置同步');
  await assertUnwritten();
  console.log('通过：搜索焦点、来源过滤、过滤后拖拽、撤销及诊断恢复，草稿不写文件。');

  await writeFile(fixture.processState, 'uncertain');
  await saveConfirmation('#saveBtn', 'process_uncertain', '无法确认游戏是否在运行');
  await page.keyboard.press('Escape');
  await page.locator('#confirmCancel').waitFor({ state: 'detached' });
  await assertUnwritten();
  await saveConfirmation('#saveBtn', 'process_uncertain', '无法确认游戏是否在运行');
  await saveConfirmation('#confirmOk', 'diagnostics_error', '存在诊断错误');
  await page.locator('#confirmCancel').click();
  await assertUnwritten();
  await writeFile(fixture.processState, 'running');
  await page.locator('#saveBtn').click();
  await waitForToast('RimWorld 正在运行');
  await assertUnwritten();
  await writeFile(fixture.processState, 'stopped');
  console.log('通过：逐项确认、默认取消焦点、Esc 取消、后续确认取消及游戏运行时拒绝写入。');

  await page.locator('#applySortBtn').click();
  await page.locator('#cancelSort').waitFor();
  assert.equal(await page.evaluate(() => document.activeElement.id), 'cancelSort');
  assert.match(await page.locator('#sortSummary').textContent(), /2 项位置变化/);
  assert.equal(await page.locator('#sortList .row:visible').count(), 2);
  await page.locator('#sortChangesOnly').uncheck();
  assert.equal(await page.locator('#sortList .row:visible').count(), 5);
  await page.keyboard.press('Escape');
  assert.deepEqual(await activeIDs(), initialOrder);
  await page.locator('#applySortBtn').click();
  await page.locator('#confirmSort').click();
  const sortedOrder = ['brrainz.harmony', 'ludeon.rimworld', 'ludeon.rimworld.royalty', 'test.dep', 'test.consumer'];
  await page.waitForFunction(ids => JSON.stringify([...document.querySelectorAll('#activeList .row')].map(row => row.dataset.id)) === JSON.stringify(ids), sortedOrder);
  await assertUnwritten();
  await clickAndWait('#saveBtn', '/api/save');
  await waitForToast('已保存 ModsConfig.xml');
  assert.deepEqual(await fileActiveIDs(), sortedOrder);
  const savedXML = await readFile(fixture.modsConfig, 'utf8');
  assert(savedXML.includes('<version>1.7.5000 rev1275</version>'));
  assert(savedXML.includes('<knownExpansions>'));
  const firstBackup = (await getJSON('/api/backups')).backups[0];
  assert.equal(firstBackup.reason, 'before-save');
  assert.equal(await readFile(join(fixture.dataDir, 'backups', firstBackup.name), 'utf8'), originalXML);
  console.log('通过：排序预览取消及应用、保存排序结果、版本与 DLC 保留、写入前原样备份。');

  await navigate('profiles');
  page.once('dialog', dialog => dialog.accept('浏览器验收方案'));
  await clickAndWait('#newProfileBtn', '/api/profiles');
  await waitForToast('方案已保存');
  const profile = (await getJSON('/api/profiles')).profiles[0];
  await navigate('mods');
  await page.locator('[data-action="disable"][data-id="test.dep"]').click();
  await navigate('profiles');
  await page.locator('[data-profile-apply]').click();
  await page.locator('#activeList').waitFor();
  assert.deepEqual(await activeIDs(), sortedOrder);
  assert.equal(await readFile(fixture.modsConfig, 'utf8'), savedXML);
  await page.locator('[data-action="disable"][data-id="test.dep"]').click();
  await saveConfirmation('#saveBtn', 'diagnostics_error', '存在诊断错误');
  await clickAndWait('#confirmOk', '/api/save');
  await waitForToast('已保存 ModsConfig.xml');
  assert(!(await fileActiveIDs()).includes('test.dep'));
  await navigate('profiles');
  await page.locator('[data-profile-write]').click();
  await page.locator('#confirmCancel').waitFor();
  assert.equal(await page.evaluate(() => document.activeElement.id), 'confirmCancel');
  await clickAndWait('#confirmOk', `/api/profiles/${profile.id}`);
  await waitForToast('已按方案写入 ModsConfig.xml');
  assert.deepEqual(await fileActiveIDs(), sortedOrder);
  assert.equal((await getJSON('/api/backups')).backups[0].reason, 'before-restore');
  assert.equal((await config()).lastProfile, profile.id);
  await navigate('backups');
  await page.locator(`[data-backup-restore="${firstBackup.name}"]`).click();
  await page.locator('#confirmCancel').waitFor();
  await clickAndWait('#confirmOk', `/api/backups/${firstBackup.name}/restore`);
  await waitForToast('已恢复备份');
  assert.equal(await readFile(fixture.modsConfig, 'utf8'), originalXML);
  assert.equal((await getJSON('/api/backups')).backups[0].reason, 'before-restore');
  console.log('通过：保存方案、载入草稿不写文件、诊断确认后保存、方案写入与 lastProfile、备份完整恢复。');

  // 对剩余阻塞原因逐个取消，确认不会新增备份或改写输入文件。
  await navigate('mods');
  const backupsBeforeCancel = (await getJSON('/api/backups')).backups.map(backup => backup.name);
  const heldCore = join(fixture.dataDir, 'held-core');
  await rename(fixture.coreDir, heldCore);
  await clickAndWait('#rescanModsBtn', '/api/scan');
  await saveConfirmation('#saveBtn', 'official_missing', '官方内容识别不全');
  await page.locator('.modal-backdrop').click({ position: { x: 5, y: 5 } });
  assert.equal(await readFile(fixture.modsConfig, 'utf8'), originalXML);
  await rename(heldCore, fixture.coreDir);
  await rename(fixture.modsConfig, fixture.modsConfig + '.held');
  await clickAndWait('#rescanModsBtn', '/api/scan');
  await saveConfirmation('#saveBtn', 'config_missing', 'ModsConfig.xml 不存在');
  await page.locator('#confirmCancel').click();
  await assert.rejects(readFile(fixture.modsConfig), { code: 'ENOENT' });
  await writeFile(fixture.modsConfig, '<ModsConfigData><broken>');
  await clickAndWait('#rescanModsBtn', '/api/scan');
  await saveConfirmation('#saveBtn', 'config_unparseable', 'ModsConfig.xml 无法解析');
  await page.locator('#confirmCancel').click();
  assert.equal(await readFile(fixture.modsConfig, 'utf8'), '<ModsConfigData><broken>');
  assert.deepEqual((await getJSON('/api/backups')).backups.map(backup => backup.name), backupsBeforeCancel);
  console.log('通过：官方内容缺失、配置缺失、配置无法解析的取消路径均不写文件、不新增备份。');
  assert.deepEqual(pageErrors, []);
} finally {
  await browser.close();
}
