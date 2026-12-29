'use strict';
// 工作台只修改草稿；保存、安全校验与副本选择仍由现有服务负责。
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

function renderModRow(id, idx, m, library = false) {
  const key = normId(id);
  const active = state.active.some(item => normId(item) === key);
  const selected = state.selected && (state.selected.path ? state.selected.path === (m && m.path) : state.selected.id === id);
  const diags = state.diagnostics.filter(d => (d.mods || []).some(item => normId(item) === key));
  const errors = diags.filter(d => d.severity === 'error').length;
  const warnings = diags.filter(d => d.severity === 'warning').length;
  const tags = [];
  if (!m) tags.push('<span class="tag err">缺失</span>');
  else {
    if (m.unparseable) tags.push('<span class="tag err">无法解析</span>');
    else if (m.hasSupportedVersions && !(m.supportedVersions || []).some(v => String(v).startsWith('1.7'))) tags.push('<span class="tag warn">版本不符</span>');
    else if (!m.hasSupportedVersions) tags.push('<span class="tag warn">版本未知</span>');
    if (m.disabled) tags.push('<span class="tag warn" title="About.xml.disabled；管理器不会改名">物理禁用</span>');
  }
  if (errors) tags.push(`<span class="tag err" title="${esc(diags.map(d => d.message).join('\n'))}">错误 ${errors}</span>`);
  else if (warnings) tags.push(`<span class="tag warn" title="${esc(diags.map(d => d.message).join('\n'))}">警告 ${warnings}</span>`);
  const name = m ? (m.name || m.packageId || '无法解析的模组') : id;
  return `<div class="row mod-row ${selected ? 'selected' : ''} ${state.locate && normId(state.locate.id) === key ? 'located' : ''}" role="listitem" data-index="${idx}" data-id="${esc(id)}" data-path="${esc(m && m.path || '')}">
    ${library ? '' : `<span class="grab" draggable="true" title="拖拽调整加载顺序">⠿</span><span class="load-index">${String(idx + 1).padStart(3, '0')}</span>`}
    <button class="mod-select grow" aria-pressed="${!!selected}" id="${library ? 'library' : 'active'}-select-${esc(encodeURIComponent(library ? m.path : id))}" data-select="${esc(id)}" title="${esc(name)}"><span class="name">${esc(name)}</span><span class="meta">${esc(m ? (m.author || m.packageId || m.path) : '未找到模组目录；ID 会原样保留')}</span></button>
    <div class="row-indicators">${m ? `<span class="source-label ${sourceClass(m)}">${esc(sourceLabel(m))}</span>` : ''}${tags.join('')}</div>
    ${library ? (active ? '<span class="tag">已启用</span>' : `<button class="small" data-enable="${esc(id)}" ${!id || m.unparseable ? 'disabled' : ''}>启用</button>`)
      : `<button class="small" data-action="disable" data-id="${esc(id)}">停用</button>`}
  </div>`;
}

function renderWorkspaceLists() {
  const library = libraryMods();
  const visibleLibrary = library.filter(m => matchesMod(m, m.packageId, state.libraryFilter, state.librarySource));
  const visibleActive = state.active.map((id, idx) => ({id, idx, mod: activeEntry(id)}))
    .filter(({id, mod}) => matchesMod(mod, id, state.filter, state.sourceFilter) && matchesProblem(id));
  const lib = $('#libraryList'), active = $('#activeList');
  if (!lib || !active) return;
  const scroll = [lib.scrollTop, active.scrollTop];
  const focusID = document.activeElement && document.activeElement.id;
  lib.innerHTML = visibleLibrary.map(m => renderModRow(m.packageId, -1, m, true)).join('') || '<div class="empty-state">没有匹配的模组。<p class="note">可以清除筛选，或切换为“全部已安装”。</p></div>';
  active.innerHTML = visibleActive.map(({id, idx, mod}) => renderModRow(id, idx, mod)).join('') || `<div class="empty-state">${state.active.length ? '没有匹配的启用模组。' : '启用列表为空。'}<p class="note">从模组库挑选模组，加入当前草稿。</p></div>`;
  $('#libraryCount').textContent = `${visibleLibrary.length} / ${library.length} 项`;
  $('#activeCount').textContent = `${visibleActive.length} / ${state.active.length} 项`;
  $('#clearLibraryBtn').hidden = !state.libraryFilter && state.librarySource === 'ALL';
  $('#clearActiveBtn').hidden = !state.filter && state.sourceFilter === 'ALL' && state.activeProblem === 'ALL';
  for (const list of [lib, active]) {
    const buttons = $$('.mod-select', list);
    const current = buttons.find(button => button.getAttribute('aria-pressed') === 'true') || buttons[0];
    buttons.forEach(button => { button.tabIndex = button === current ? 0 : -1; });
  }
  lib.scrollTop = scroll[0]; active.scrollTop = scroll[1];
  const next = focusID && document.getElementById(focusID);
  if (next && document.activeElement !== next) next.focus({preventScroll: true});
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
  $('#showDetailBtn').onclick = () => { state.detailOpen = !state.detailOpen; render(); };
  $('#applySortBtn').onclick = async () => {
    try { openSortPreview(await api('/api/sort', {method: 'POST', body: {activeMods: state.active}})); }
    catch (e) { showError(e); }
  };
  $('#revertBtn').onclick = async () => { if (!await confirmDiscardDraft('还原到上次保存会丢弃当前未保存的启用和排序改动。继续吗？')) return; state.active = state.savedActive.slice(); setDirty(false); render(); refreshDiagnostics(); };
  $('#rescanModsBtn').onclick = async () => {
    try { await api('/api/scan', {method: 'POST', body: {}}); await loadAll(); render(); toast('扫描完成', 'ok'); }
    catch (e) { showError(e); }
  };
  $('#librarySearch').oninput = e => { state.libraryFilter = e.target.value; renderWorkspaceLists(); };
  $('#librarySource').onchange = e => { state.librarySource = e.target.value; renderWorkspaceLists(); };
  $('#libraryMode').onchange = e => { state.libraryMode = e.target.value; renderWorkspaceLists(); };
  $('#problemFilter').onchange = e => { state.activeProblem = e.target.value; renderWorkspaceLists(); };
  $('#modsSearch').oninput = e => { state.filter = e.target.value; renderWorkspaceLists(); };
  $('#sourceFilter').onchange = e => { state.sourceFilter = e.target.value; renderWorkspaceLists(); };
  $('#clearLibraryBtn').onclick = () => { state.libraryFilter = ''; state.librarySource = 'ALL'; render(); $('#librarySearch').focus(); };
  $('#clearActiveBtn').onclick = () => { state.filter = ''; state.sourceFilter = 'ALL'; state.activeProblem = 'ALL'; render(); $('#modsSearch').focus(); };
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
        setDirty(true); render();
      } else if (disable) {
        state.active = state.active.filter(id => id !== disable.dataset.id);
        setDirty(true); render();
      } else selectWorkspaceRow(row);
    };
  }
  const list = $('#activeList');
  let dragIdx = null;
  list.ondragstart = event => {
    if (!event.target.closest('.grab')) { event.preventDefault(); return; }
    const row = event.target.closest('.mod-row');
    dragIdx = Number(row.dataset.index);
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', row.dataset.id);
    row.classList.add('dragging');
  };
  list.ondragover = event => {
    const row = event.target.closest('.mod-row');
    if (!row || dragIdx === null) return;
    event.preventDefault();
    $$('.drag-over', list).forEach(item => item.classList.remove('drag-over'));
    row.classList.add('drag-over');
  };
  list.ondragend = () => { dragIdx = null; $$('.dragging, .drag-over', list).forEach(row => row.classList.remove('dragging', 'drag-over')); };
  list.ondrop = event => {
    const row = event.target.closest('.mod-row');
    if (!row || dragIdx === null) return;
    event.preventDefault();
    const idx = Number(row.dataset.index);
    if (idx !== dragIdx) {
      const [moved] = state.active.splice(dragIdx, 1);
      state.active.splice(idx, 0, moved);
      setDirty(true); render();
    }
    dragIdx = null;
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
