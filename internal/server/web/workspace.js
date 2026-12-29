'use strict';
// 工作台只修改草稿；保存、安全校验与副本选择仍由现有服务负责。

const LIST_RENDER_DELAY = 80;
let libraryRenderTimer = 0;
let activeRenderTimer = 0;
const diagTagCache = new WeakMap();

function sourceOptions(value) {
  return [['ALL','全部来源'],['LUDEON','本体'],['LOCAL','本地'],['STEAM_WORKSHOP','工坊']]
    .map(([key,label]) => `<option value="${key}" ${value === key ? 'selected' : ''}>${label}</option>`).join('');
}

function matchesMod(m, id, query, source) {
  if (source !== 'ALL' && (!m || m.source !== source)) return false;
  const q = query.trim().toLowerCase();
  return !q || [m && m.name, m && m.author, id].some(value => String(value || '').toLowerCase().includes(q));
}

function libraryMods() {
  const active = new Map(state.active.map(id => [normId(id), id]));
  const seen = new Set();
  return state.mods.filter(m => {
    const key = normId(m.packageId);
    if (!key || m.unparseable) return true;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  }).map(m => m.unparseable ? m : activeEntry(active.get(normId(m.packageId)) || m.packageId) || m)
    .filter(m => state.libraryMode === 'all' || state.libraryPhysical === 'disabled' || !active.has(normId(m.packageId)));
}

function matchesLibraryPhysical(m) {
  if (state.libraryPhysical === 'disabled') return !!(m && m.disabled);
  if (state.libraryPhysical === 'normal') return !(m && m.disabled);
  return true;
}

function libraryModForSelectionRow(row) {
  const m = state.modIndex.get(row.dataset.path);
  if (m) return m;
  return activeEntry(row.dataset.id);
}

function isPhysicalToggleEligible(m) {
  return !!(m && m.path && m.aboutPath && (m.source === 'LOCAL' || m.source === 'STEAM_WORKSHOP' || m.source === 'LUDEON'));
}

function librarySelectionPhysicalInfo() {
  const rowsById = new Map($$('#libraryList .mod-row').map(row => [row.dataset.id, row]));
  const info = {rowsById, enableable: 0, disableTargets: [], enableTargets: [], activeCount: 0};
  for (const id of state.librarySelection) {
    const row = rowsById.get(id);
    if (!row) continue;
    const enableBtn = $('[data-enable]', row);
    if (enableBtn && !enableBtn.disabled) info.enableable++;
    const m = libraryModForSelectionRow(row);
    const target = {
      path: row.dataset.path || m.path,
      id: row.dataset.id,
      packageId: m.packageId || row.dataset.id,
      name: m.name || m.packageId || row.dataset.path,
      source: m.source,
    };
    if (!isPhysicalToggleEligible(m)) continue;
    if (m.disabled) {
      info.enableTargets.push(target);
    } else {
      info.disableTargets.push(target);
      if (state.active.some(activeId => normId(activeId) === normId(row.dataset.id))) info.activeCount++;
    }
  }
  return info;
}

// 一次遍历建立启用集合与诊断索引，避免每行重复扫描启用列表和诊断。
function buildListContext() {
  const activeKeys = new Set();
  for (const id of state.active) activeKeys.add(normId(id));
  const diagByMod = new Map();
  for (const d of state.diagnostics) {
    const seen = new Set();
    for (const mod of d.mods || []) {
      const key = normId(mod);
      if (!key || seen.has(key)) continue;
      seen.add(key);
      let entry = diagByMod.get(key);
      if (!entry) { entry = { errors: 0, warnings: 0, messages: [] }; diagByMod.set(key, entry); }
      if (d.severity === 'error') entry.errors++;
      else if (d.severity === 'warning') entry.warnings++;
      if (d.message) entry.messages.push(d.message);
    }
  }
  return { activeKeys, diagByMod };
}

function renderDiagTagsHtml(id, ctx) {
  const entry = ctx.diagByMod.get(normId(id));
  if (!entry) return '';
  const title = esc(entry.messages.join('\n'));
  if (entry.errors) return `<span class="tag err" title="${title}">错误 ${entry.errors}</span>`;
  if (entry.warnings) return `<span class="tag warn" title="${title}">警告 ${entry.warnings}</span>`;
  return '';
}

function renderWorkspace() {
  return `<div class="workbench ${state.density === 'compact' ? 'density-compact' : ''}">
    <div class="workspace-heading">
      <div><span class="eyebrow">MOD WORKSPACE</span><h1>模组工作台</h1><p class="note">左侧挑选，右侧调整加载顺序。所有启停和排序操作先存为草稿。</p></div>
      <div class="actions-row">
        <label class="density-control" for="densitySelect">密度 <select id="densitySelect"><option value="standard" ${state.density === 'standard' ? 'selected' : ''}>标准</option><option value="compact" ${state.density === 'compact' ? 'selected' : ''}>紧凑</option></select></label>
        <button id="showDetailBtn" aria-expanded="${state.detailOpen}">${state.detailOpen ? '收起详情' : '显示详情'}</button>
        <button id="revertBtn">还原到上次保存</button>
        <button id="rescanModsBtn">重新扫描</button>
        <button id="applySortBtn">预览推荐顺序</button>
      </div>
    </div>
    ${state.state && state.state.configMissing ? '<div class="unsaved">ModsConfig.xml 不存在，保存前需要确认新建。</div>' : ''}
    ${renderLocateNotice()}
    <div class="workspace-mobile-tabs" role="tablist" aria-label="模组列表">
      <button id="workspaceTab-library" role="tab" data-workspace-tab="library" aria-selected="${state.workspaceTab === 'library'}">模组库</button>
      <button id="workspaceTab-active" role="tab" data-workspace-tab="active" aria-selected="${state.workspaceTab === 'active'}">启用顺序（${state.active.length}）</button>
    </div>
    <div class="workspace-columns ${state.detailOpen ? 'detail-open' : ''}" data-mobile-tab="${state.workspaceTab}" style="--library-size:${state.listSplit}fr;--active-size:${100 - state.listSplit}fr">
      <aside id="modDetail" class="detail-pane" aria-label="模组详情" data-scroll="detail">${renderDetailContent()}</aside>
      <section class="mod-pane library-pane" aria-labelledby="libraryTitle">
        <div class="pane-header"><div class="pane-title"><h2 id="libraryTitle">模组库</h2><select id="libraryMode" aria-label="模组库范围"><option value="inactive" ${state.libraryMode === 'inactive' ? 'selected' : ''}>未启用</option><option value="all" ${state.libraryMode === 'all' ? 'selected' : ''}>全部已安装</option></select></div>
          <input type="search" id="librarySearch" aria-label="搜索模组库" placeholder="名称、作者或 packageId" value="${esc(state.libraryFilter)}">
          <div class="pane-filter"><select id="librarySource" aria-label="模组库来源">${sourceOptions(state.librarySource)}</select><select id="libraryPhysical" aria-label="模组库物理状态" title="按物理禁用状态筛选">${[['ALL','全部状态'],['normal','正常'],['disabled','已物理禁用']].map(([key,label]) => `<option value="${key}" ${state.libraryPhysical === key ? 'selected' : ''}>${label}</option>`).join('')}</select><span class="note" id="libraryCount"></span><button id="clearLibraryBtn" class="small" aria-label="清除模组库筛选">清除<span class="wide-label">筛选</span></button></div>
        </div>
        <div class="mod-list" id="libraryList" role="list" aria-label="模组库列表" data-scroll="library"></div>
      </section>
      <div id="listDivider" class="list-divider" role="separator" aria-label="调整模组库与启用顺序宽度" aria-orientation="vertical" aria-valuemin="30" aria-valuemax="65" aria-valuenow="${state.listSplit}" tabindex="0"></div>
      <section class="mod-pane active-pane" aria-labelledby="activeTitle">
        <div class="pane-header"><div class="pane-title"><h2 id="activeTitle">启用顺序 <span class="tag">草稿</span></h2><span class="note">越靠上越早加载</span></div>
          <input type="search" id="modsSearch" aria-label="搜索启用列表" placeholder="名称、作者或 packageId" value="${esc(state.filter)}">
          <div class="pane-filter"><select id="sourceFilter" aria-label="启用列表来源">${sourceOptions(state.sourceFilter)}</select><select id="problemFilter" aria-label="启用列表问题筛选">${[['ALL','全部状态'],['error','有错误'],['warning','有警告'],['missing','缺失模组']].map(([key,label]) => `<option value="${key}" ${state.activeProblem === key ? 'selected' : ''}>${label}</option>`).join('')}</select><span class="note" id="activeCount"></span><button id="clearActiveBtn" class="small" aria-label="清除启用列表筛选">清除<span class="wide-label">筛选</span></button></div>
        </div>
        <div class="mod-list" id="activeList" role="list" aria-label="启用顺序列表" data-scroll="active"></div>
      </section>
    </div>
    <div id="selectionBar" class="selection-bar"${hasWorkspaceSelection() ? '' : ' hidden'}></div>
    <div id="issuePanel">${renderIssuePanel()}</div>
    <div class="workspace-note note">拖拽手柄调整顺序；筛选后序号仍是真实加载位置。启用新模组默认追加末尾。${state.notes.length ? `<button id="scanNotesBtn" class="small">扫描提示（${state.notes.length}）</button>` : ''}</div>
  </div>`;
}

function renderModRow(id, idx, m, library = false, ctx) {
  ctx = ctx || buildListContext();
  const key = normId(id);
  const active = ctx.activeKeys.has(key);
  const selection = library ? state.librarySelection : state.activeSelection;
  const pickIndex = selection.indexOf(id);
  const picked = pickIndex >= 0;
  const showOrder = picked && selection.length > 1;
  const orderText = showOrder ? String(pickIndex + 1) : '';
  const tags = [];
  if (!m) tags.push('<span class="tag err">缺失</span>');
  else {
    if (m.unparseable) tags.push('<span class="tag err">无法解析</span>');
    else if (m.hasSupportedVersions && !(m.supportedVersions || []).some(v => String(v).startsWith('1.7'))) tags.push('<span class="tag warn">版本不符</span>');
    else if (!m.hasSupportedVersions) tags.push('<span class="tag warn">版本未知</span>');
    if (m.disabled) tags.push('<span class="tag warn" title="About.xml 已改名为 About.xml.disabled；可在模组库“已物理禁用”筛选中解除">物理禁用</span>');
  }
  const source = m ? `<span class="source-label ${sourceClass(m)}">${esc(sourceLabel(m))}</span>` : '';
  const name = m ? (m.name || m.packageId || '无法解析的模组') : id;
  return `<div class="row mod-row ${picked ? 'selected' : ''} ${state.locate && normId(state.locate.id) === key ? 'located' : ''}" role="listitem" data-index="${idx}" data-id="${esc(id)}" data-path="${esc(m && m.path || '')}">
    ${library ? '' : `<span class="grab" draggable="true" title="拖拽调整加载顺序">⠿</span><span class="load-index">${String(idx + 1).padStart(3, '0')}</span>`}
    <span class="pick-order"${showOrder ? ` title="选择顺序 ${pickIndex + 1}"` : ' hidden'}>${esc(orderText)}</span>
    <button class="mod-select grow" aria-pressed="${picked}" id="${library ? 'library' : 'active'}-select-${esc(encodeURIComponent(library ? m.path : id))}" data-select="${esc(id)}" title="${esc(name)}"><span class="name">${esc(name)}</span><span class="meta">${esc(m ? (m.author || m.packageId || m.path) : '未找到模组目录；ID 会原样保留')}</span></button>
    <div class="row-indicators">${source}${tags.join('')}<span class="diag-tags">${renderDiagTagsHtml(id, ctx)}</span></div>
    ${library ? (active ? '<span class="tag">已启用</span>' : `<button class="small" data-enable="${esc(id)}" ${!id || m.unparseable || m.disabled ? 'disabled' : ''}${m.disabled ? ' title="请先解除物理禁用"' : ''}>启用</button>`)
      : `<button class="small" data-action="disable" data-id="${esc(id)}">停用</button>`}
  </div>`;
}

function applyRovingTabindex(list) {
  const rows = $$('.mod-row', list);
  let chosen = null;
  let first = null;
  for (const row of rows) {
    const btn = $('.mod-select', row);
    if (!btn) continue;
    btn.tabIndex = -1;
    if (!first) first = btn;
    if (!chosen && btn.getAttribute('aria-pressed') === 'true') chosen = btn;
  }
  const stop = chosen || first;
  if (stop) stop.tabIndex = 0;
}

function replaceListHTML(list, html) {
  if (!list) return;
  const scroll = list.scrollTop;
  const focused = document.activeElement;
  const focusID = focused && list.contains(focused) && focused.id;
  list.innerHTML = html;
  list.scrollTop = scroll;
  applyRovingTabindex(list);
  const next = focusID && document.getElementById(focusID);
  if (next && next !== document.activeElement) next.focus({preventScroll: true});
}

function renderLibraryList(ctx) {
  const list = $('#libraryList');
  if (!list) return;
  ctx = ctx || buildListContext();
  const library = libraryMods();
  const visibleLibrary = library.filter(m => matchesMod(m, m.packageId, state.libraryFilter, state.librarySource) && matchesLibraryPhysical(m));
  pruneSelectionForList('library', visibleLibrary.map(m => m.packageId));
  replaceListHTML(list, visibleLibrary.map(m => renderModRow(m.packageId, -1, m, true, ctx)).join('') || '<div class="empty-state">没有匹配的模组。<p class="note">可以清除筛选，或切换为“全部已安装”。</p></div>');
  $('#libraryCount').textContent = `${visibleLibrary.length} / ${library.length} 项`;
  $('#clearLibraryBtn').hidden = !state.libraryFilter && state.librarySource === 'ALL' && state.libraryPhysical === 'ALL';
  updateSelectionBar();
}

function renderActiveList(ctx) {
  const list = $('#activeList');
  if (!list) return;
  ctx = ctx || buildListContext();
  const visibleActive = state.active.map((id, idx) => ({id, idx, mod: activeEntry(id)}))
    .filter(({id, mod}) => matchesMod(mod, id, state.filter, state.sourceFilter) && matchesProblem(id, ctx));
  pruneSelectionForList('active', visibleActive.map(({id}) => id));
  replaceListHTML(list, visibleActive.map(({id, idx, mod}) => renderModRow(id, idx, mod, false, ctx)).join('') || `<div class="empty-state">${state.active.length ? '没有匹配的启用模组。' : '启用列表为空。'}<p class="note">从模组库挑选模组，加入当前草稿。</p></div>`);
  $('#activeCount').textContent = `${visibleActive.length} / ${state.active.length} 项`;
  $('#clearActiveBtn').hidden = !state.filter && state.sourceFilter === 'ALL' && state.activeProblem === 'ALL';
  updateSelectionBar();
}

function renderWorkspaceLists() {
  const ctx = buildListContext();
  renderLibraryList(ctx);
  renderActiveList(ctx);
}

// 诊断变化后只刷新受影响行的标记，避免重建整个列表。
function syncListDiagTags(list, ctx) {
  if (!list) return;
  for (const row of $$('.mod-row', list)) {
    const box = $('.diag-tags', row);
    if (!box) continue;
    const html = renderDiagTagsHtml(row.dataset.id, ctx);
    const prev = diagTagCache.get(box);
    if (prev === undefined ? box.innerHTML !== html : prev !== html) box.innerHTML = html;
    diagTagCache.set(box, html);
  }
}

function refreshWorkspaceAfterDiagnostics() {
  if (state.page !== 'mods') return;
  const ctx = buildListContext();
  if (state.activeProblem !== 'ALL' && state.activeProblem !== 'missing') renderActiveList(ctx);
  else syncListDiagTags($('#activeList'), ctx);
  syncListDiagTags($('#libraryList'), ctx);
  if (state.selected && state.detailTab === 'issues') refreshDetailPane();
}

function cancelLibraryRender() {
  clearTimeout(libraryRenderTimer);
  libraryRenderTimer = 0;
}

function cancelActiveRender() {
  clearTimeout(activeRenderTimer);
  activeRenderTimer = 0;
}

function cancelScheduledListRenders() {
  cancelLibraryRender();
  cancelActiveRender();
}

function scheduleLibraryRender() {
  clearTimeout(libraryRenderTimer);
  libraryRenderTimer = setTimeout(() => {
    libraryRenderTimer = 0;
    if (state.page === 'mods') renderLibraryList();
  }, LIST_RENDER_DELAY);
}

function scheduleActiveRender() {
  clearTimeout(activeRenderTimer);
  activeRenderTimer = setTimeout(() => {
    activeRenderTimer = 0;
    if (state.page === 'mods') renderActiveList();
  }, LIST_RENDER_DELAY);
}

// 启停改变启用集合，两个列表的行操作都会变化；排序只影响启用列表。
function applyActiveDraftChange() {
  setDirty(true);
  renderWorkspaceLists();
  if (state.selected) refreshDetailPane();
}

function applyActiveOrderChange() {
  setDirty(true);
  renderActiveList();
  if (state.selected) refreshDetailPane();
}

function selectionKeyForList(listName) {
  return listName === 'library' ? 'librarySelection' : 'activeSelection';
}

function rowListName(row) {
  return row.closest('#libraryList') ? 'library' : 'active';
}

function hasWorkspaceSelection() {
  return state.librarySelection.length > 0 || state.activeSelection.length > 0;
}

function currentSelectionTarget() {
  if (state.librarySelection.length) return {list: 'library', ids: state.librarySelection};
  if (state.activeSelection.length) return {list: 'active', ids: state.activeSelection};
  return null;
}

function pruneSelectionForList(listName, visibleIds) {
  const key = selectionKeyForList(listName);
  const current = state[key];
  if (!current.length) return;
  const visible = new Set(visibleIds);
  const next = current.filter(id => visible.has(id));
  if (next.length !== current.length) state[key] = next;
  if (state.selectionAnchor && state.selectionAnchor.list === listName && !visible.has(state.selectionAnchor.id)) {
    state.selectionAnchor = null;
  }
}

function clearListSelectionState(listName) {
  const key = selectionKeyForList(listName);
  const hadSelection = state[key].length > 0;
  if (hadSelection) state[key] = [];
  if (state.selectionAnchor && state.selectionAnchor.list === listName) state.selectionAnchor = null;
  return hadSelection;
}

function clearSelectionState() {
  state.librarySelection = [];
  state.activeSelection = [];
  state.selectionAnchor = null;
}

function syncListSelectionUI(list, listName) {
  if (!list) return;
  const selection = state[selectionKeyForList(listName)];
  const orderMap = new Map();
  selection.forEach((id, index) => { if (!orderMap.has(id)) orderMap.set(id, index + 1); });
  const showOrder = selection.length > 1;
  for (const row of $$('.mod-row', list)) {
    const id = row.dataset.id;
    const order = orderMap.get(id) || 0;
    const picked = order > 0;
    row.classList.toggle('selected', picked);
    const btn = $('.mod-select', row);
    if (btn) btn.setAttribute('aria-pressed', String(picked));
    const badge = $('.pick-order', row);
    if (badge) {
      const show = showOrder && picked;
      if (badge.hidden !== !show) badge.hidden = !show;
      const text = show ? String(order) : '';
      if (badge.textContent !== text) badge.textContent = text;
      const title = show ? `选择顺序 ${order}` : '';
      if (title) { if (badge.title !== title) badge.title = title; }
      else if (badge.hasAttribute('title')) badge.removeAttribute('title');
    }
  }
  applyRovingTabindex(list);
}

function refreshSelectionUI() {
  if (state.page !== 'mods') return;
  syncListSelectionUI($('#libraryList'), 'library');
  syncListSelectionUI($('#activeList'), 'active');
  updateSelectionBar();
}

function renderSelectionBar(target) {
  if (!target) return '';
  const ids = target.ids;
  if (target.list === 'library') {
    const info = librarySelectionPhysicalInfo();
    const actionable = info.enableable;
    const skipped = ids.length - actionable;
    const disableCount = info.disableTargets.length;
    const enableCount = info.enableTargets.length;
    const disableTitle = '重命名 About.xml 为 About.xml.disabled；不删除文件' + (info.activeCount ? `；含 ${info.activeCount} 个启用草稿中的模组，确认后会从草稿移除` : '');
    return `<span class="selection-summary"><strong>模组库已选 ${ids.length} 项</strong>${skipped ? `<span class="note">${skipped} 项已启用或不可启用，将跳过</span>` : ''}</span>
      <span class="note selection-hint">Ctrl/Cmd 加选 · Shift 连选 · Ctrl/Cmd+A 全选</span>
      <div class="selection-actions">
        <button class="small primary" data-bulk="enable" ${actionable ? '' : 'disabled'} title="按选择序号追加到启用列表末尾，不做智能插入">启用所选（${actionable}）</button>
        ${disableCount ? `<button class="small danger" data-bulk="physical-disable" title="${esc(disableTitle)}">物理禁用（${disableCount}）</button>` : ''}
        ${enableCount ? `<button class="small" data-bulk="physical-enable" title="将 About.xml.disabled 重命名回 About.xml；不会自动加入启用列表">解除物理禁用（${enableCount}）</button>` : ''}
        <button class="small" data-bulk="clear">取消选择</button>
      </div>`;
  }
  return `<span class="selection-summary"><strong>启用顺序已选 ${ids.length} 项</strong><span class="note">移动按选择序号</span></span>
    <span class="note selection-hint">Ctrl/Cmd 加选 · Shift 连选 · Ctrl/Cmd+A 全选</span>
    <div class="selection-actions">
      <button class="small" data-bulk="up">上移</button>
      <button class="small" data-bulk="down">下移</button>
      <button class="small" data-bulk="top">置顶</button>
      <button class="small" data-bulk="bottom">置底</button>
      <button class="small danger" data-bulk="disable">停用所选（${ids.length}）</button>
      <button class="small" data-bulk="clear">取消选择</button>
    </div>`;
}

function updateSelectionBar() {
  const bar = $('#selectionBar');
  if (!bar) return;
  const target = currentSelectionTarget();
  bar.hidden = !target;
  bar.innerHTML = renderSelectionBar(target);
}

function clearWorkspaceSelection() {
  if (!hasWorkspaceSelection()) return false;
  clearSelectionState();
  refreshSelectionUI();
  return true;
}

function selectRowDetail(row) {
  const listName = rowListName(row);
  openDetail(row.dataset.id, listName === 'library' ? row.dataset.path : '');
}

function selectSingleRow(row) {
  const listName = rowListName(row);
  const id = row.dataset.id;
  if (listName === 'library') {
    state.librarySelection = [id];
    state.activeSelection = [];
  } else {
    state.activeSelection = [id];
    state.librarySelection = [];
  }
  state.selectionAnchor = {list: listName, id};
  refreshSelectionUI();
  selectRowDetail(row);
}

function toggleRowSelection(row) {
  const listName = rowListName(row);
  const id = row.dataset.id;
  const key = selectionKeyForList(listName);
  const selected = state[key].slice();
  const index = selected.indexOf(id);
  if (index >= 0) selected.splice(index, 1);
  else selected.push(id);
  state[key] = selected;
  if (listName === 'library') state.activeSelection = [];
  else state.librarySelection = [];
  state.selectionAnchor = selected.length ? {list: listName, id} : null;
  refreshSelectionUI();
  selectRowDetail(row);
}

function selectRangeRow(row, keepExisting = false) {
  const listName = rowListName(row);
  const list = listName === 'library' ? $('#libraryList') : $('#activeList');
  const ids = $$('.mod-row', list).map(item => item.dataset.id);
  const id = row.dataset.id;
  const anchor = state.selectionAnchor;
  if (!anchor || anchor.list !== listName || !ids.includes(anchor.id)) {
    selectSingleRow(row);
    return;
  }
  const start = ids.indexOf(anchor.id);
  const end = ids.indexOf(id);
  if (start < 0 || end < 0) {
    selectSingleRow(row);
    return;
  }
  const range = ids.slice(Math.min(start, end), Math.max(start, end) + 1);
  const key = selectionKeyForList(listName);
  let selected;
  if (keepExisting) {
    selected = state[key].slice();
    const seen = new Set(selected);
    for (const rangeId of range) {
      if (!seen.has(rangeId)) { seen.add(rangeId); selected.push(rangeId); }
    }
  } else {
    selected = range;
  }
  state[key] = selected;
  if (listName === 'library') state.activeSelection = [];
  else state.librarySelection = [];
  refreshSelectionUI();
  selectRowDetail(row);
}

function selectAllVisible(listName) {
  const list = listName === 'library' ? $('#libraryList') : $('#activeList');
  if (!list) return;
  const ids = $$('.mod-row', list).map(row => row.dataset.id);
  if (!ids.length) return;
  const key = selectionKeyForList(listName);
  state[key] = ids;
  if (listName === 'library') state.activeSelection = [];
  else state.librarySelection = [];
  if (!state.selectionAnchor || state.selectionAnchor.list !== listName || !ids.includes(state.selectionAnchor.id)) {
    state.selectionAnchor = {list: listName, id: ids[0]};
  }
  refreshSelectionUI();
}

// 列表按钮未被聚焦时（例如点击了行背景），按最近选择上下文执行全选。
function selectAllContextList(target) {
  let listName = '';
  if (target && target.closest) {
    const row = target.closest('.mod-row');
    if (row) listName = rowListName(row);
    else {
      const list = target.closest('#libraryList, #activeList');
      if (list) listName = list.id === 'libraryList' ? 'library' : 'active';
    }
  }
  if (!listName) {
    const active = document.activeElement;
    const list = active && active.closest && active.closest('#libraryList, #activeList');
    if (list) listName = list.id === 'libraryList' ? 'library' : 'active';
  }
  if (!listName) {
    const targetSelection = currentSelectionTarget();
    if (targetSelection) listName = targetSelection.list;
    else listName = state.workspaceTab === 'library' ? 'library' : 'active';
  }
  selectAllVisible(listName);
}

function bulkEnableLibrary() {
  const ids = state.librarySelection.slice();
  if (!ids.length) return;
  const rowsById = new Map($$('#libraryList .mod-row').map(row => [row.dataset.id, row]));
  const actionable = [];
  for (const id of ids) {
    const row = rowsById.get(id);
    const btn = row && $('[data-enable]', row);
    if (btn && !btn.disabled) actionable.push(id);
  }
  const activeKeys = new Set(state.active.map(normId));
  const toAdd = [];
  for (const id of actionable) {
    const key = normId(id);
    if (!key || activeKeys.has(key)) continue;
    activeKeys.add(key);
    toAdd.push(id);
  }
  if (!toAdd.length) return;
  state.active.push(...toAdd);
  const skipped = ids.length - toAdd.length;
  clearSelectionState();
  setDirty(true);
  renderWorkspaceLists();
  if (state.selected) refreshDetailPane();
  toast(`已启用 ${toAdd.length} 项到草稿` + (skipped ? `，跳过 ${skipped} 项` : ''), 'ok');
}

function physicalTargetLabel(path, targets) {
  const target = targets.find(item => item.path === path);
  return target ? (target.name || target.packageId || path) : path;
}

async function bulkSetPhysicalDisabled(disabled) {
  const info = librarySelectionPhysicalInfo();
  const targets = disabled ? info.disableTargets.slice() : info.enableTargets.slice();
  if (!targets.length) return;
  const verb = disabled ? '物理禁用' : '解除物理禁用';
  const shown = targets.slice(0, 5).map(t => t.name || t.packageId || t.path);
  const names = shown.join('、') + (targets.length > shown.length ? ` 等 ${targets.length} 个` : '');
  const workshop = targets.filter(t => t.source === 'STEAM_WORKSHOP').length;
  const official = targets.filter(t => t.source === 'LUDEON').length;
  const activeCount = disabled ? info.activeCount : 0;
  const lines = [];
  if (disabled) {
    lines.push(`将物理禁用以下 ${targets.length} 个模组：`, names, '');
    lines.push('会把各自的 About/About.xml 重命名为 About.xml.disabled，游戏将不再识别这些模组；不会删除模组文件。');
  } else {
    lines.push(`将解除以下 ${targets.length} 个模组的物理禁用：`, names, '');
    lines.push('会把各自的 About/About.xml.disabled 重命名回 About.xml；不会自动加入启用列表。');
  }
  if (official) {
    lines.push('', disabled
      ? `其中 ${official} 个是官方模块，物理禁用后游戏将不再识别它们，可随时在本页解除。`
      : `其中 ${official} 个是官方模块，将恢复官方 About.xml。`);
  }
  if (workshop) lines.push('', `其中 ${workshop} 个来自工坊，Steam 更新或文件校验时可能被还原。`);
  if (activeCount) lines.push('', `其中 ${activeCount} 个当前在启用草稿中，确认后会同时从草稿移除（不会立即写入 ModsConfig.xml）。`);
  const ok = await confirmOrCancel(lines.join('\n'), {
    title: disabled ? '物理禁用模组' : '解除物理禁用',
    confirmLabel: disabled ? '物理禁用' : '解除禁用',
    danger: disabled,
  });
  if (!ok) return;
  await withBusy(disabled ? '正在物理禁用模组' : '正在解除物理禁用', async () => {
    let confirmedProc = false;
    for (let attempt = 0; attempt < 2; attempt++) {
      let resp;
      try {
        resp = await api('/api/mods/physical', {
          method: 'POST',
          body: {disabled, paths: targets.map(t => t.path), confirmProcessUncertain: confirmedProc},
        });
      } catch (e) {
        if (e && e.code === 'need_confirm' && e.reason === 'process_uncertain' && !confirmedProc) {
          const go = await confirmOrCancel('无法确认 RimWorld 是否正在运行。\n修改模组 About 文件可能在游戏启动或退出时产生不一致。\n\n' + (e.detail || '') + '\n\n继续吗？', {
            title: '无法确认游戏是否在运行',
            confirmLabel: disabled ? '仍然物理禁用' : '仍然解除',
            danger: true,
          });
          if (!go) return;
          confirmedProc = true;
          continue;
        }
        showError(e);
        return;
      }
      const results = (resp && resp.results) || [];
      const okResults = results.filter(item => item.ok);
      const failed = results.filter(item => !item.ok);
      if (!okResults.length) {
        showError({
          message: `${verb}失败`,
          detail: failed.map(item => `${physicalTargetLabel(item.path, targets)}（${item.path}）：${item.error || '操作失败'}`).join('\n'),
        });
        return;
      }
      let draftRemoved = 0;
      if (disabled) {
        const keys = new Set();
        for (const item of okResults) {
          const key = normId(item.packageId);
          if (key) keys.add(key);
          const target = targets.find(t => t.path === item.path);
          if (target) {
            const targetKey = normId(target.packageId || target.id);
            if (targetKey) keys.add(targetKey);
          }
        }
        const before = state.active.length;
        state.active = state.active.filter(id => !keys.has(normId(id)));
        draftRemoved = before - state.active.length;
        if (draftRemoved) setDirty(true);
      }
      clearSelectionState();
      await loadAll();
      render();
      let text = disabled ? `已物理禁用 ${okResults.length} 项` : `已解除物理禁用 ${okResults.length} 项`;
      if (draftRemoved) text += `，并从草稿移除 ${draftRemoved} 项`;
      toast(text, 'ok');
      if (failed.length) {
        showError({
          message: `${verb}完成：成功 ${okResults.length} 项，失败 ${failed.length} 项`,
          detail: failed.map(item => `${physicalTargetLabel(item.path, targets)}（${item.path}）：${item.error || '操作失败'}`).join('\n'),
        });
      }
      return;
    }
  });
}

function bulkDisableActive() {
  const ids = state.activeSelection.slice();
  if (!ids.length) return;
  const removeSet = new Set(ids);
  const before = state.active.length;
  state.active = state.active.filter(id => !removeSet.has(id));
  const removed = before - state.active.length;
  if (!removed) return;
  clearSelectionState();
  setDirty(true);
  renderWorkspaceLists();
  if (state.selected) refreshDetailPane();
  toast(`已停用 ${removed} 项（仅修改草稿）`, 'ok');
}

function bulkMoveActive(position) {
  const selection = state.activeSelection.slice();
  if (!selection.length) return;
  const selectedSet = new Set(selection);
  let next;
  if (position === 'top' || position === 'bottom') {
    const block = selection.filter(id => state.active.includes(id));
    if (!block.length) return;
    const remaining = state.active.filter(id => !selectedSet.has(id));
    next = position === 'top' ? [...block, ...remaining] : [...remaining, ...block];
  } else {
    next = state.active.slice();
    const n = next.length;
    if (position === 'up') {
      for (let i = 1; i < n; i++) {
        if (selectedSet.has(next[i]) && !selectedSet.has(next[i - 1])) {
          [next[i - 1], next[i]] = [next[i], next[i - 1]];
        }
      }
    } else if (position === 'down') {
      for (let i = n - 2; i >= 0; i--) {
        if (selectedSet.has(next[i]) && !selectedSet.has(next[i + 1])) {
          [next[i], next[i + 1]] = [next[i + 1], next[i]];
        }
      }
    } else {
      return;
    }
  }
  if (next.length !== state.active.length || next.every((id, index) => id === state.active[index])) return;
  state.active = next;
  setDirty(true);
  renderActiveList();
  if (state.selected) refreshDetailPane();
  updateSelectionBar();
}

function setDetailOpen(open) {
  state.detailOpen = open;
  const columns = $('.workspace-columns');
  if (columns) columns.classList.toggle('detail-open', open);
  const btn = $('#showDetailBtn');
  if (btn) {
    btn.textContent = open ? '收起详情' : '显示详情';
    btn.setAttribute('aria-expanded', String(open));
  }
}

function bindWorkspace() {
  renderWorkspaceLists();
  bindDetail();
  bindIssuePanel();
  bindWorkspaceLayout();
  const selectionBar = $('#selectionBar');
  if (selectionBar) selectionBar.onclick = event => {
    const btn = event.target.closest('[data-bulk]');
    if (!btn || btn.disabled) return;
    switch (btn.dataset.bulk) {
      case 'enable': bulkEnableLibrary(); break;
      case 'physical-disable': bulkSetPhysicalDisabled(true); break;
      case 'physical-enable': bulkSetPhysicalDisabled(false); break;
      case 'disable': bulkDisableActive(); break;
      case 'up': case 'down': case 'top': case 'bottom': bulkMoveActive(btn.dataset.bulk); break;
      case 'clear': clearWorkspaceSelection(); break;
    }
  };
  if ($('#clearLocateBtn')) $('#clearLocateBtn').onclick = () => locateMod(state.locate.id, true);
  if ($('#dismissLocateBtn')) $('#dismissLocateBtn').onclick = () => { state.locate = null; render(); };
  $('#showDetailBtn').onclick = () => setDetailOpen(!state.detailOpen);
  $('#applySortBtn').onclick = async () => {
    try { openSortPreview(await api('/api/sort', {method: 'POST', body: {activeMods: state.active}})); }
    catch (e) { showError(e); }
  };
  $('#revertBtn').onclick = async () => { if (!await confirmDiscardDraft('还原到上次保存会丢弃当前未保存的启用和排序改动。继续吗？')) return; state.active = state.savedActive.slice(); setDirty(false); render(); refreshDiagnostics(); };
  $('#rescanModsBtn').onclick = async () => {
    try { await api('/api/scan', {method: 'POST', body: {}}); await loadAll(); render(); toast('扫描完成', 'ok'); }
    catch (e) { showError(e); }
  };
  $('#librarySearch').oninput = e => {
    state.libraryFilter = e.target.value;
    if (clearListSelectionState('library')) refreshSelectionUI();
    scheduleLibraryRender();
  };
  $('#librarySource').onchange = e => {
    state.librarySource = e.target.value;
    clearListSelectionState('library');
    cancelLibraryRender();
    renderLibraryList();
  };
  $('#libraryMode').onchange = e => {
    state.libraryMode = e.target.value;
    clearListSelectionState('library');
    cancelLibraryRender();
    renderLibraryList();
  };
  $('#libraryPhysical').onchange = e => {
    state.libraryPhysical = e.target.value;
    clearListSelectionState('library');
    cancelLibraryRender();
    renderLibraryList();
  };
  $('#problemFilter').onchange = e => {
    state.activeProblem = e.target.value;
    clearListSelectionState('active');
    cancelActiveRender();
    renderActiveList();
  };
  $('#modsSearch').oninput = e => {
    state.filter = e.target.value;
    if (clearListSelectionState('active')) refreshSelectionUI();
    scheduleActiveRender();
  };
  $('#sourceFilter').onchange = e => {
    state.sourceFilter = e.target.value;
    clearListSelectionState('active');
    cancelActiveRender();
    renderActiveList();
  };
  $('#clearLibraryBtn').onclick = () => {
    state.libraryFilter = '';
    state.librarySource = 'ALL';
    state.libraryPhysical = 'ALL';
    clearListSelectionState('library');
    cancelLibraryRender();
    const input = $('#librarySearch');
    const source = $('#librarySource');
    const physical = $('#libraryPhysical');
    if (input) input.value = '';
    if (source) source.value = 'ALL';
    if (physical) physical.value = 'ALL';
    renderLibraryList();
    if (input) input.focus();
  };
  $('#clearActiveBtn').onclick = () => {
    state.filter = '';
    state.sourceFilter = 'ALL';
    state.activeProblem = 'ALL';
    clearListSelectionState('active');
    cancelActiveRender();
    const input = $('#modsSearch');
    const source = $('#sourceFilter');
    const problem = $('#problemFilter');
    if (input) input.value = '';
    if (source) source.value = 'ALL';
    if (problem) problem.value = 'ALL';
    renderActiveList();
    if (input) input.focus();
  };
  $$('[data-workspace-tab]').forEach(btn => { btn.onclick = () => { state.workspaceTab = btn.dataset.workspaceTab; state.detailOpen = false; render(); }; });
  const notesBtn = $('#scanNotesBtn');
  if (notesBtn) notesBtn.onclick = () => confirmDialog(state.notes.join('\n'), {title: '扫描提示', confirmLabel: '知道了'});
  for (const list of [$('#libraryList'), $('#activeList')]) {
    list.onkeydown = event => {
      if (!event.target.matches('.mod-select')) return;
      if (event.key === ' ' || event.key === 'Spacebar') {
        event.preventDefault();
        const row = event.target.closest('.mod-row');
        if (row) toggleRowSelection(row);
        return;
      }
      const items = $$('.mod-select', list);
      const index = items.indexOf(event.target);
      const positions = {ArrowUp: index - 1, ArrowDown: index + 1, Home: 0, End: items.length - 1};
      if (!(event.key in positions)) return;
      event.preventDefault();
      const next = items[Math.max(0, Math.min(items.length - 1, positions[event.key]))];
      if (!next) return;
      next.focus({preventScroll: true});
      const row = next.closest('.mod-row');
      if (!row) return;
      if (event.shiftKey) selectRangeRow(row, false);
      else selectSingleRow(row);
      const selected = document.getElementById(next.id);
      if (selected) selected.scrollIntoView({block: 'nearest'});
    };
    list.onclick = event => {
      const row = event.target.closest('.mod-row');
      if (!row) return;
      const enable = event.target.closest('[data-enable]');
      const disable = event.target.closest('[data-action="disable"]');
      if (enable) {
        if (!state.active.some(id => normId(id) === normId(enable.dataset.enable))) state.active.push(enable.dataset.enable);
        applyActiveDraftChange();
      } else if (disable) {
        state.active = state.active.filter(id => id !== disable.dataset.id);
        applyActiveDraftChange();
      } else if (event.shiftKey) {
        selectRangeRow(row, event.ctrlKey || event.metaKey);
      } else if (event.ctrlKey || event.metaKey) {
        toggleRowSelection(row);
      } else {
        selectSingleRow(row);
      }
    };
  }
  const list = $('#activeList');
  let dragIds = null;
  let dragRows = [];
  let dragOverRow = null;
  const clearDragMarkers = () => {
    for (const row of dragRows) row.classList.remove('dragging');
    dragRows = [];
    if (dragOverRow) { dragOverRow.classList.remove('drag-over'); dragOverRow = null; }
  };
  list.ondragstart = event => {
    if (!event.target.closest('.grab')) { event.preventDefault(); return; }
    const row = event.target.closest('.mod-row');
    if (!row) return;
    clearDragMarkers();
    const id = row.dataset.id;
    const selection = state.activeSelection;
    if (selection.includes(id) && selection.length > 1) {
      const existing = new Set(state.active);
      dragIds = selection.filter(selectedId => existing.has(selectedId));
      const wanted = new Set(dragIds);
      dragRows = $$('.mod-row', list).filter(item => wanted.has(item.dataset.id));
      if (!dragIds.length) { dragIds = [id]; dragRows = [row]; }
    } else {
      dragIds = [id];
      dragRows = [row];
    }
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', dragIds.join('\n'));
    for (const item of dragRows) item.classList.add('dragging');
  };
  list.ondragover = event => {
    if (!dragIds) return;
    const row = event.target.closest('.mod-row');
    if (!row) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (row === dragOverRow) return;
    if (dragOverRow) dragOverRow.classList.remove('drag-over');
    dragOverRow = row;
    dragOverRow.classList.add('drag-over');
  };
  list.ondragend = () => { dragIds = null; clearDragMarkers(); };
  list.ondrop = event => {
    const row = event.target.closest('.mod-row');
    if (!row || !dragIds) return;
    event.preventDefault();
    const movingIds = dragIds.slice();
    const targetIndex = Number(row.dataset.index);
    const targetId = row.dataset.id;
    dragIds = null;
    clearDragMarkers();
    if (movingIds.includes(targetId)) return;
    const movingSet = new Set(movingIds);
    const movingIndices = [];
    for (let i = 0; i < state.active.length; i++) {
      if (movingSet.has(state.active[i])) movingIndices.push(i);
    }
    if (!movingIndices.length) return;
    const indexSet = new Set(movingIndices);
    const remaining = state.active.filter((id, index) => !indexSet.has(index));
    const beforeCount = movingIndices.filter(index => index < targetIndex).length;
    const targetNewIndex = targetIndex - beforeCount;
    const movingDown = Math.min(...movingIndices) < targetIndex;
    const insertion = movingDown ? targetNewIndex + 1 : targetNewIndex;
    const block = movingIds.filter(id => state.active.includes(id));
    remaining.splice(Math.max(0, Math.min(remaining.length, insertion)), 0, ...block);
    const changed = remaining.length !== state.active.length || remaining.some((id, index) => id !== state.active[index]);
    if (changed) {
      state.active = remaining;
      applyActiveOrderChange();
    }
  };
}

function bindWorkspaceLayout() {
  const columns = $('.workspace-columns');
  const divider = $('#listDivider');
  const update = value => {
    state.listSplit = Math.max(30, Math.min(65, Math.round(value)));
    columns.style.setProperty('--library-size', `${state.listSplit}fr`);
    columns.style.setProperty('--active-size', `${100 - state.listSplit}fr`);
    divider.setAttribute('aria-valuenow', state.listSplit);
  };
  let resizing = false;
  divider.onpointerdown = event => {
    if (event.button !== 0) return;
    resizing = true;
    event.preventDefault();
    divider.setPointerCapture(event.pointerId);
    divider.classList.add('resizing');
  };
  divider.onpointermove = event => {
    if (!resizing) return;
    const left = $('.library-pane').getBoundingClientRect().left;
    const right = $('.active-pane').getBoundingClientRect().right;
    update((event.clientX - left) / (right - left) * 100);
  };
  divider.onpointerup = divider.onpointercancel = divider.onlostpointercapture = () => {
    resizing = false;
    divider.classList.remove('resizing');
  };
  divider.onkeydown = event => {
    const values = {ArrowLeft: state.listSplit - 2, ArrowRight: state.listSplit + 2, Home: 30, End: 65};
    if (!(event.key in values)) return;
    event.preventDefault(); update(values[event.key]);
  };
  $('#densitySelect').onchange = event => {
    state.density = event.target.value;
    $('.workbench').classList.toggle('density-compact', state.density === 'compact');
  };
}
