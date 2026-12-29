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
    .filter(m => state.libraryMode === 'all' || !active.has(normId(m.packageId)));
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
          <div class="pane-filter"><select id="librarySource" aria-label="模组库来源">${sourceOptions(state.librarySource)}</select><span class="note" id="libraryCount"></span><button id="clearLibraryBtn" class="small" aria-label="清除模组库筛选">清除<span class="wide-label">筛选</span></button></div>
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
    <div id="issuePanel">${renderIssuePanel()}</div>
    <div class="workspace-note note">拖拽手柄调整顺序；筛选后序号仍是真实加载位置。启用新模组默认追加末尾。${state.notes.length ? `<button id="scanNotesBtn" class="small">扫描提示（${state.notes.length}）</button>` : ''}</div>
  </div>`;
}

function renderModRow(id, idx, m, library = false, ctx) {
  ctx = ctx || buildListContext();
  const key = normId(id);
  const active = ctx.activeKeys.has(key);
  const selected = state.selected && (state.selected.path ? state.selected.path === (m && m.path) : state.selected.id === id);
  const tags = [];
  if (!m) tags.push('<span class="tag err">缺失</span>');
  else {
    if (m.unparseable) tags.push('<span class="tag err">无法解析</span>');
    else if (m.hasSupportedVersions && !(m.supportedVersions || []).some(v => String(v).startsWith('1.7'))) tags.push('<span class="tag warn">版本不符</span>');
    else if (!m.hasSupportedVersions) tags.push('<span class="tag warn">版本未知</span>');
    if (m.disabled) tags.push('<span class="tag warn" title="About.xml.disabled；管理器不会改名">物理禁用</span>');
  }
  const source = m ? `<span class="source-label ${sourceClass(m)}">${esc(sourceLabel(m))}</span>` : '';
  const name = m ? (m.name || m.packageId || '无法解析的模组') : id;
  return `<div class="row mod-row ${selected ? 'selected' : ''} ${state.locate && normId(state.locate.id) === key ? 'located' : ''}" role="listitem" data-index="${idx}" data-id="${esc(id)}" data-path="${esc(m && m.path || '')}">
    ${library ? '' : `<span class="grab" draggable="true" title="拖拽调整加载顺序">⠿</span><span class="load-index">${String(idx + 1).padStart(3, '0')}</span>`}
    <button class="mod-select grow" aria-pressed="${!!selected}" id="${library ? 'library' : 'active'}-select-${esc(encodeURIComponent(library ? m.path : id))}" data-select="${esc(id)}" title="${esc(name)}"><span class="name">${esc(name)}</span><span class="meta">${esc(m ? (m.author || m.packageId || m.path) : '未找到模组目录；ID 会原样保留')}</span></button>
    <div class="row-indicators">${source}${tags.join('')}<span class="diag-tags">${renderDiagTagsHtml(id, ctx)}</span></div>
    ${library ? (active ? '<span class="tag">已启用</span>' : `<button class="small" data-enable="${esc(id)}" ${!id || m.unparseable ? 'disabled' : ''}>启用</button>`)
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
  const visibleLibrary = library.filter(m => matchesMod(m, m.packageId, state.libraryFilter, state.librarySource));
  replaceListHTML(list, visibleLibrary.map(m => renderModRow(m.packageId, -1, m, true, ctx)).join('') || '<div class="empty-state">没有匹配的模组。<p class="note">可以清除筛选，或切换为“全部已安装”。</p></div>');
  $('#libraryCount').textContent = `${visibleLibrary.length} / ${library.length} 项`;
  $('#clearLibraryBtn').hidden = !state.libraryFilter && state.librarySource === 'ALL';
}

function renderActiveList(ctx) {
  const list = $('#activeList');
  if (!list) return;
  ctx = ctx || buildListContext();
  const visibleActive = state.active.map((id, idx) => ({id, idx, mod: activeEntry(id)}))
    .filter(({id, mod}) => matchesMod(mod, id, state.filter, state.sourceFilter) && matchesProblem(id, ctx));
  replaceListHTML(list, visibleActive.map(({id, idx, mod}) => renderModRow(id, idx, mod, false, ctx)).join('') || `<div class="empty-state">${state.active.length ? '没有匹配的启用模组。' : '启用列表为空。'}<p class="note">从模组库挑选模组，加入当前草稿。</p></div>`);
  $('#activeCount').textContent = `${visibleActive.length} / ${state.active.length} 项`;
  $('#clearActiveBtn').hidden = !state.filter && state.sourceFilter === 'ALL' && state.activeProblem === 'ALL';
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

function syncSelectedRows() {
  for (const list of [$('#libraryList'), $('#activeList')]) {
    if (!list) continue;
    for (const row of $$('.mod-row', list)) {
      const selected = state.selected && (state.selected.path ? state.selected.path === row.dataset.path : state.selected.id === row.dataset.id);
      row.classList.toggle('selected', !!selected);
      const btn = $('.mod-select', row);
      if (btn) btn.setAttribute('aria-pressed', String(!!selected));
    }
    applyRovingTabindex(list);
  }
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

function selectWorkspaceRow(row) {
  const id = row.dataset.id;
  openDetail(id, row.closest('#libraryList') ? row.dataset.path : '');
}

function bindWorkspace() {
  renderWorkspaceLists();
  bindDetail();
  bindIssuePanel();
  bindWorkspaceLayout();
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
  $('#librarySearch').oninput = e => { state.libraryFilter = e.target.value; scheduleLibraryRender(); };
  $('#librarySource').onchange = e => { state.librarySource = e.target.value; cancelLibraryRender(); renderLibraryList(); };
  $('#libraryMode').onchange = e => { state.libraryMode = e.target.value; cancelLibraryRender(); renderLibraryList(); };
  $('#problemFilter').onchange = e => { state.activeProblem = e.target.value; cancelActiveRender(); renderActiveList(); };
  $('#modsSearch').oninput = e => { state.filter = e.target.value; scheduleActiveRender(); };
  $('#sourceFilter').onchange = e => { state.sourceFilter = e.target.value; cancelActiveRender(); renderActiveList(); };
  $('#clearLibraryBtn').onclick = () => {
    state.libraryFilter = '';
    state.librarySource = 'ALL';
    cancelLibraryRender();
    const input = $('#librarySearch');
    const source = $('#librarySource');
    if (input) input.value = '';
    if (source) source.value = 'ALL';
    renderLibraryList();
    if (input) input.focus();
  };
  $('#clearActiveBtn').onclick = () => {
    state.filter = '';
    state.sourceFilter = 'ALL';
    state.activeProblem = 'ALL';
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
      const items = $$('.mod-select', list);
      const index = items.indexOf(event.target);
      const positions = {ArrowUp: index - 1, ArrowDown: index + 1, Home: 0, End: items.length - 1};
      if (!(event.key in positions)) return;
      event.preventDefault();
      const next = items[Math.max(0, Math.min(items.length - 1, positions[event.key]))];
      if (!next) return;
      next.focus({preventScroll: true});
      selectWorkspaceRow(next.closest('.mod-row'));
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
      } else selectWorkspaceRow(row);
    };
  }
  const list = $('#activeList');
  let dragIdx = null;
  let dragRow = null;
  let dragOverRow = null;
  const clearDragMarkers = () => {
    if (dragRow) { dragRow.classList.remove('dragging'); dragRow = null; }
    if (dragOverRow) { dragOverRow.classList.remove('drag-over'); dragOverRow = null; }
  };
  list.ondragstart = event => {
    if (!event.target.closest('.grab')) { event.preventDefault(); return; }
    const row = event.target.closest('.mod-row');
    if (!row) return;
    clearDragMarkers();
    dragIdx = Number(row.dataset.index);
    dragRow = row;
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', row.dataset.id);
    row.classList.add('dragging');
  };
  list.ondragover = event => {
    if (dragIdx === null) return;
    const row = event.target.closest('.mod-row');
    if (!row) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = 'move';
    if (row === dragOverRow) return;
    if (dragOverRow) dragOverRow.classList.remove('drag-over');
    dragOverRow = row;
    dragOverRow.classList.add('drag-over');
  };
  list.ondragend = () => { dragIdx = null; clearDragMarkers(); };
  list.ondrop = event => {
    const row = event.target.closest('.mod-row');
    if (!row || dragIdx === null) return;
    event.preventDefault();
    const idx = Number(row.dataset.index);
    const from = dragIdx;
    dragIdx = null;
    clearDragMarkers();
    if (idx !== from) {
      const [moved] = state.active.splice(from, 1);
      state.active.splice(idx, 0, moved);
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
