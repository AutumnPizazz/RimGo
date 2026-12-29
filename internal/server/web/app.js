'use strict';
const TOKEN = window.RIMGO_TOKEN || '';
const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

const state = {
  page: 'mods',
  active: [],        // 当前草稿（启用顺序）
  savedActive: [],   // 上次保存/读取的顺序
  mods: [],
  missing: [],
  notes: [],
  diagnostics: [],
  state: null,
  filter: '',
  sourceFilter: 'ALL',
  dirty: false,
  pendingSort: null,
  profiles: [],
  backups: [],
  userRules: {},
  community: {},
};

function esc(s) {
  return String(s == null ? '' : s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
}

async function api(path, opts = {}) {
  const method = opts.method || 'GET';
  const headers = Object.assign({}, opts.headers || {});
  let body = opts.body;
  if (method !== 'GET') {
    headers['X-Token'] = TOKEN;
    if (body !== undefined && typeof body !== 'string') {
      headers['Content-Type'] = 'application/json';
      body = JSON.stringify(body);
    } else if (body === undefined) {
      body = '';
      headers['Content-Type'] = 'application/json';
    }
  }
  const resp = await fetch(path, { method, headers, body, credentials: 'same-origin' });
  const ct = resp.headers.get('content-type') || '';
  let data = null;
  if (ct.includes('application/json')) {
    data = await resp.json();
  } else {
    data = await resp.text();
  }
  if (!resp.ok) {
    const err = (data && typeof data === 'object') ? data : { code: 'http_' + resp.status, message: String(data || resp.statusText) };
    err.status = resp.status;
    throw err;
  }
  return data;
}

let toastTimer = null;
function toast(msg, kind = '') {
  const el = $('#toast');
  el.textContent = msg;
  el.className = 'toast' + (kind ? ' ' + kind : '');
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add('hidden'), 4500);
}

// confirmDialog 显示一个模态确认框，默认焦点在“取消”，按 Esc 也等同取消。
// 返回 Promise<boolean>。
function confirmDialog(message, opts = {}) {
  const confirmLabel = opts.confirmLabel || '继续';
  const cancelLabel = opts.cancelLabel || '取消';
  return new Promise(resolve => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `<div class="modal" role="dialog" aria-modal="true">
      <h3>${esc(opts.title || '请确认')}</h3>
      <div class="confirm-message">${esc(message).replace(/\n/g, '<br>')}</div>
      <div class="actions">
        <button id="confirmCancel">${esc(cancelLabel)}</button>
        ${opts.danger ? `<button id="confirmOk" class="danger">${esc(confirmLabel)}</button>` : `<button id="confirmOk" class="primary">${esc(confirmLabel)}</button>`}
      </div>
    </div>`;
    document.body.appendChild(backdrop);
    const okBtn = backdrop.querySelector('#confirmOk');
    const cancelBtn = backdrop.querySelector('#confirmCancel');
    const close = (value) => {
      document.removeEventListener('keydown', onKey);
      backdrop.remove();
      resolve(value);
    };
    const onKey = (ev) => {
      if (ev.key === 'Escape') { ev.preventDefault(); close(false); }
    };
    document.addEventListener('keydown', onKey);
    cancelBtn.onclick = () => close(false);
    okBtn.onclick = () => close(true);
    backdrop.onclick = (ev) => { if (ev.target === backdrop) close(false); };
    // 默认焦点放在取消上，避免误按回车直接写入。
    cancelBtn.focus();
  });
}

let modalSeq = 0;
async function confirmOrCancel(message, opts = {}) {
  const seq = ++modalSeq;
  const result = await confirmDialog(message, opts);
  return seq === modalSeq ? result : false;
}

function modId(m) { return (m.packageId || '').toLowerCase(); }
function normId(s) { return String(s || '').trim().toLowerCase().replace(/_steam$/, ''); }

function modByKey() {
  const map = {};
  for (const m of state.mods) {
    const k = modId(m);
    if (!k) continue;
    if (!map[k]) map[k] = m;
  }
  return map;
}

function activeEntry(id) {
  const n = normId(id);
  const map = modByKey();
  return map[n] || null;
}

function activeDisplayName(id) {
  const m = activeEntry(id);
  return m ? (m.name || id) : id;
}

function sourceLabel(m) {
  if (!m) return '';
  switch (m.source) {
    case 'LUDEON': return '本体';
    case 'LOCAL': return '本地';
    case 'STEAM_WORKSHOP': return '工坊';
  }
  return m.source || '';
}

function sourceClass(m) {
  if (!m) return '';
  return m.source === 'LUDEON' ? 'ludeon' : m.source === 'LOCAL' ? 'local' : 'steam';
}

async function refreshState() {
  const st = await api('/api/state');
  state.state = st;
  updateShell();
}

function updateShell() {
  $$('#nav button').forEach(btn => {
    const current = btn.dataset.page === state.page;
    btn.classList.toggle('active', current);
    if (current) btn.setAttribute('aria-current', 'page');
    else btn.removeAttribute('aria-current');
  });
  const status = $('#draftStatus');
  status.textContent = state.dirty ? '● 草稿未保存' : '与游戏配置同步';
  status.classList.toggle('is-dirty', state.dirty);
  const added = state.active.filter(id => !state.savedActive.includes(id)).length;
  const removed = state.savedActive.filter(id => !state.active.includes(id)).length;
  $('#draftSummary').textContent = state.dirty
    ? `新增 ${added} 项 · 停用 ${removed} 项 · 改动尚未写入游戏`
    : '启用与排序改动先存为草稿，保存时自动备份';
  const version = state.state && state.state.paths.gameVersion;
  $('#statusLine').textContent = version ? `RimWorld ${version} · 已发现 ${state.mods.length} 个模组` : '本地运行 · 离线可用';
}

async function loadAll() {
  await refreshState();
  const [modsResp, diagResp, profResp, backupResp, rulesResp, communityResp] = await Promise.all([
    api('/api/mods'),
    api('/api/diagnostics'),
    api('/api/profiles'),
    api('/api/backups'),
    api('/api/rules/user'),
    api('/api/community-rules'),
  ]);
  state.mods = modsResp.mods || [];
  state.missing = modsResp.missing || [];
  state.notes = modsResp.notes || [];
  state.diagnostics = diagResp.diagnostics || [];
  state.profiles = profResp.profiles || [];
  state.backups = backupResp.backups || [];
  state.userRules = (rulesResp.rules && toolsParseRules(rulesResp.rules)) || {};
  state.community = communityResp || {};
  if (!state.dirty) {
    state.savedActive = (state.state.activeMods || []).slice();
    state.active = state.savedActive.slice();
  }
  updateBadge();
  updateShell();
}

function toolsParseRules(raw) {
  if (raw && typeof raw === 'object') return raw;
  return {};
}

function updateBadge() {
  const errors = state.diagnostics.filter(d => d.severity === 'error').length;
  const warns = state.diagnostics.filter(d => d.severity === 'warning').length;
  const badge = $('#diagBadge');
  if (errors + warns > 0) {
    badge.textContent = String(errors + warns);
    badge.classList.remove('hidden');
    badge.style.background = errors > 0 ? 'var(--danger)' : 'var(--warning)';
  } else {
    badge.classList.add('hidden');
  }
}

function setDirty(v) {
  state.dirty = v && JSON.stringify(state.active) !== JSON.stringify(state.savedActive);
  updateShell();
  if (v) {
    refreshDiagnostics();
  } else {
    state.unsavedBanner = false;
  }
}

let diagSeq = 0;
async function refreshDiagnostics() {
  const seq = ++diagSeq;
  try {
    const resp = await api('/api/diagnostics', { method: 'POST', body: { activeMods: state.active } });
    if (seq !== diagSeq) return;
    state.diagnostics = resp.diagnostics || [];
    updateBadge();
    if (state.page === 'mods' || state.page === 'diagnostics') render();
  } catch (e) { /* 草稿诊断失败不打断交互 */ }
}

function normalizedRuleObj(raw) {
  const obj = Object.assign({}, raw || {});
  obj.loadAfter = Object.assign({}, obj.loadAfter || {});
  obj.loadBefore = Object.assign({}, obj.loadBefore || {});
  obj.incompatibleWith = Object.assign({}, obj.incompatibleWith || {});
  obj.loadTop = Object.assign({ value: false, comment: '' }, obj.loadTop || {});
  obj.loadBottom = Object.assign({ value: false, comment: '' }, obj.loadBottom || {});
  return obj;
}

function ruleIsEmpty(obj) {
  return !Object.keys(obj.loadAfter).length && !Object.keys(obj.loadBefore).length &&
    !Object.keys(obj.incompatibleWith).length && !obj.loadTop.value && !obj.loadBottom.value;
}

// ---------- 页面渲染 ----------

function render() {
  updateShell();
  const view = $('#view');
  const search = $('#modsSearch');
  const searchSelection = search && document.activeElement === search
    ? [search.selectionStart, search.selectionEnd] : null;
  switch (state.page) {
    case 'mods': view.innerHTML = renderModsPage(); bindModsPage(); break;
    case 'all': view.innerHTML = renderAllPage(); bindAllPage(); break;
    case 'diagnostics': view.innerHTML = renderDiagnosticsPage(); bindDiagnosticsPage(); break;
    case 'profiles': view.innerHTML = renderProfilesPage(); bindProfilesPage(); break;
    case 'backups': view.innerHTML = renderBackupsPage(); bindBackupsPage(); break;
    case 'settings': view.innerHTML = renderSettingsPage(); bindSettingsPage(); break;
  }
  if (searchSelection) {
    const nextSearch = $('#modsSearch');
    if (nextSearch) {
      nextSearch.focus({ preventScroll: true });
      nextSearch.setSelectionRange(...searchSelection);
    }
  }
}

function renderModsPage() {
  const dirtyBanner = state.dirty ? `<div class="unsaved">当前有未保存的启用列表改动。</div>` : '';
  const q = state.filter.trim().toLowerCase();
  const visible = state.active.map((id, idx) => ({ id, idx })).filter(({ id }) => {
    const m = activeEntry(id);
    if (state.sourceFilter !== 'ALL' && (!m || m.source !== state.sourceFilter)) return false;
    if (!q) return true;
    return (m && (m.name || '').toLowerCase().includes(q)) || id.toLowerCase().includes(q);
  });
  const rows = visible.map(({ id, idx }) => renderActiveRow(id, idx)).join('') || `<div class="muted">${state.active.length ? '没有匹配的模组。' : '启用列表为空。'}</div>`;
  return `
    <h1>模组工作台</h1>
    <div class="muted">按加载顺序排列，拖拽排序；改动先作为草稿，点“保存”才写入 ModsConfig.xml。</div>
    <div class="toolbar">
      <button id="applySortBtn">预览推荐顺序</button>
      <button id="revertBtn">撤销到上次保存</button>
      ${state.state && state.state.configMissing ? '<span class="tag warn">ModsConfig.xml 不存在</span>' : ''}
    </div>
    ${dirtyBanner}
    <div class="toolbar">
      <input type="search" id="modsSearch" placeholder="搜索名称或 packageId" value="${esc(state.filter)}">
      <select id="sourceFilter">
        <option value="ALL">全部来源</option>
        <option value="LUDEON" ${state.sourceFilter === 'LUDEON' ? 'selected' : ''}>本体</option>
        <option value="LOCAL" ${state.sourceFilter === 'LOCAL' ? 'selected' : ''}>本地</option>
        <option value="STEAM_WORKSHOP" ${state.sourceFilter === 'STEAM_WORKSHOP' ? 'selected' : ''}>工坊</option>
      </select>
      <span class="muted">共 ${state.active.length} 个启用</span>
      <button id="rescanModsBtn">重新扫描</button>
    </div>
    ${state.notes && state.notes.length ? `<details style="margin:8px 0"><summary>扫描提示（${state.notes.length}）</summary><div class="detail-body">${state.notes.map(n => `<div class="note">${esc(n)}</div>`).join('')}</div></details>` : ''}
    <div class="list" id="activeList">${rows}</div>
    <div id="modDetail" class="panel hidden" style="margin-top:12px"></div>
  `;
}

function renderActiveRow(id, idx) {
  const m = activeEntry(id);
  const key = normId(id);
  const diags = state.diagnostics.filter(d => (d.mods || []).some(x => normId(x) === key));
  const errCount = diags.filter(d => d.severity === 'error').length;
  const warnCount = diags.filter(d => d.severity === 'warning').length;
  const diagTips = diags.map(d => d.message + (d.detail ? '：' + d.detail : '')).join('\n');
  const name = m ? (m.name || m.packageId) : id;
  const meta = m ? `${esc(m.author || '未知作者')} · ${esc(m.packageId)} · 依赖 ${(m.dependencies || []).length}` : '未找到对应模组目录';
  const tags = [];
  if (m) {
    tags.push(`<span class="tag ${sourceClass(m)}">${esc(sourceLabel(m))}</span>`);
    if (m.hasSupportedVersions) {
      const supports17 = (m.supportedVersions || []).some(v => String(v).startsWith('1.7'));
      tags.push(supports17 ? '<span class="tag ok">支持 1.7</span>' : '<span class="tag err">不支持 1.7</span>');
    } else if (!m.unparseable) {
      tags.push('<span class="tag warn">版本未知</span>');
    }
    if (m.disabled) tags.push('<span class="tag warn">物理禁用</span>');
    if (m.legacyId) tags.push('<span class="tag">旧式 ID</span>');
    if (m.unparseable) tags.push('<span class="tag err">无法解析</span>');
  } else {
    tags.push('<span class="tag err">缺失</span>');
  }
  if (errCount) tags.push(`<span class="tag err" title="${esc(diagTips)}">错误 ${errCount}</span>`);
  if (warnCount) tags.push(`<span class="tag warn" title="${esc(diagTips)}">警告 ${warnCount}</span>`);
  return `
    <div class="row" draggable="true" data-index="${idx}" data-id="${esc(id)}">
      <span class="grab" title="拖拽排序">⋮⋮</span>
      <span class="muted" style="width:26px;text-align:right">${idx + 1}</span>
      <div class="grow">
        <div class="name">${esc(name)}</div>
        <div class="meta">${meta}</div>
      </div>
      <div>${tags.join(' ')}</div>
      <button class="small" data-action="up" data-id="${esc(id)}" title="上移">↑</button>
      <button class="small" data-action="down" data-id="${esc(id)}" title="下移">↓</button>
      <button class="small" data-action="detail" data-id="${esc(id)}">详情</button>
      <button class="small danger" data-action="disable" data-id="${esc(id)}">停用</button>
    </div>
  `;
}

function bindModsPage() {
  $('#applySortBtn').onclick = async () => {
    try {
      const res = await api('/api/sort', { method: 'POST', body: { activeMods: state.active } });
      openSortPreview(res);
    } catch (e) { showError(e); }
  };
  $('#revertBtn').onclick = () => {
    state.active = state.savedActive.slice();
    setDirty(false);
    render();
    refreshDiagnostics();
  };
  const rescanBtn = $('#rescanModsBtn');
  if (rescanBtn) rescanBtn.onclick = async () => {
    try {
      await api('/api/scan', { method: 'POST', body: {} });
      await loadAll();
      render();
      toast('扫描完成', 'ok');
    } catch (e) { showError(e); }
  };
  $('#modsSearch').oninput = (e) => { state.filter = e.target.value; render(); };
  $('#sourceFilter').onchange = (e) => { state.sourceFilter = e.target.value; render(); };

  // 拖拽排序
  const list = $('#activeList');
  let dragIdx = null;
  list.addEventListener('dragstart', e => {
    const row = e.target.closest('.row');
    if (!row) return;
    dragIdx = Number(row.dataset.index);
    row.classList.add('dragging');
    e.dataTransfer.effectAllowed = 'move';
  });
  list.addEventListener('dragend', e => {
    const row = e.target.closest('.row');
    if (row) row.classList.remove('dragging');
    $$('.row', list).forEach(r => r.classList.remove('drag-over'));
  });
  list.addEventListener('dragover', e => {
    const row = e.target.closest('.row');
    if (!row) return;
    e.preventDefault();
    $$('.row', list).forEach(r => r.classList.remove('drag-over'));
    row.classList.add('drag-over');
  });
  list.addEventListener('drop', e => {
    const row = e.target.closest('.row');
    if (!row || dragIdx === null) return;
    e.preventDefault();
    const targetIdx = Number(row.dataset.index);
    if (targetIdx === dragIdx) return;
    const moved = state.active.splice(dragIdx, 1)[0];
    state.active.splice(targetIdx, 0, moved);
    setDirty(true);
    render();
  });

  $$('[data-action]', list).forEach(btn => {
    btn.onclick = (e) => {
      e.stopPropagation();
      const id = btn.dataset.id;
      const action = btn.dataset.action;
      if (action === 'disable') {
        state.active = state.active.filter(x => x !== id);
        setDirty(true);
        render();
      } else if (action === 'detail') {
        openDetail(id);
      } else if (action === 'up' || action === 'down') {
        const cur = state.active.indexOf(id);
        const next = action === 'up' ? cur - 1 : cur + 1;
        if (cur < 0 || next < 0 || next >= state.active.length) return;
        [state.active[cur], state.active[next]] = [state.active[next], state.active[cur]];
        setDirty(true);
        render();
      }
    };
  });
}

function filterMods(list) {
  const q = state.filter.trim().toLowerCase();
  return list.filter(m => {
    if (state.sourceFilter !== 'ALL' && m.source !== state.sourceFilter) return false;
    if (!q) return true;
    return (m.name || '').toLowerCase().includes(q) || (m.packageId || '').toLowerCase().includes(q) || (m.author || '').toLowerCase().includes(q);
  });
}

function renderAllPage() {
  const activeSet = new Set(state.active.map(normId));
  const list = filterMods(state.mods);
  const rows = list.map(m => {
    const isActive = activeSet.has(normId(m.packageId));
    const tags = [
      `<span class="tag ${sourceClass(m)}">${esc(sourceLabel(m))}</span>`,
    ];
    if (m.disabled) tags.push('<span class="tag warn">物理禁用</span>');
    if (m.hasSupportedVersions && !(m.supportedVersions || []).some(v => String(v).startsWith('1.7'))) tags.push('<span class="tag err">不支持 1.7</span>');
    else if (!m.hasSupportedVersions) tags.push('<span class="tag warn">版本未知</span>');
    if (m.unparseable) tags.push('<span class="tag err">无法解析</span>');
    return `
      <div class="row">
        <div class="grow">
          <div class="name">${esc(m.name || m.packageId || '(无法解析)')}</div>
          <div class="meta">${esc(m.packageId || '')} ${m.author ? '· ' + esc(m.author) : ''} · 依赖 ${ (m.dependencies || []).length }</div>
          <div class="meta">${esc(m.path || '')}</div>
        </div>
        <div>${tags.join(' ')}</div>
        ${isActive
          ? '<span class="tag ok">已启用</span>'
          : `<button class="small primary" data-enable="${esc(m.packageId)}">启用</button>`}
        <button class="small" data-detail="${esc(m.packageId)}">详情</button>
      </div>`;
  }).join('') || '<div class="muted">没有匹配的模组。</div>';
  return `
    <h1>全部模组</h1>
    <div class="muted">所有扫描到的模组，启用新模组默认追加到启用列表末尾。</div>
    <div class="toolbar">
      <input type="search" id="modsSearch" placeholder="搜索名称或 packageId" value="${esc(state.filter)}">
      <select id="sourceFilter">
        <option value="ALL">全部来源</option>
        <option value="LUDEON" ${state.sourceFilter === 'LUDEON' ? 'selected' : ''}>本体</option>
        <option value="LOCAL" ${state.sourceFilter === 'LOCAL' ? 'selected' : ''}>本地</option>
        <option value="STEAM_WORKSHOP" ${state.sourceFilter === 'STEAM_WORKSHOP' ? 'selected' : ''}>工坊</option>
      </select>
      <button id="rescanBtn">重新扫描</button>
    </div>
    <div class="list">${rows}</div>
    <div id="modDetail" class="panel hidden" style="margin-top:12px"></div>
  `;
}

function bindAllPage() {
  $('#modsSearch').oninput = (e) => { state.filter = e.target.value; render(); };
  $('#sourceFilter').onchange = (e) => { state.sourceFilter = e.target.value; render(); };
  $('#rescanBtn').onclick = async () => {
    try {
      await api('/api/profiles/dummy', { method: 'GET' }).catch(() => {});
      await api('/api/scan', { method: 'POST', body: {} });
      await loadAll();
      toast('扫描完成', 'ok');
      render();
    } catch (e) { showError(e); }
  };
  $$('[data-enable]').forEach(btn => {
    btn.onclick = () => {
      const id = btn.dataset.enable;
      if (!id) return;
      if (!state.active.some(x => normId(x) === normId(id))) {
        state.active.push(id);
        setDirty(true);
      }
      render();
    };
  });
  $$('[data-detail]').forEach(btn => {
    btn.onclick = () => openDetail(btn.dataset.detail);
  });
}

function diagBackground(d) {
  return d.severity === 'error' ? 'sev-error' : d.severity === 'warning' ? 'sev-warning' : 'sev-info';
}

function renderDiagnosticsPage() {
  const groups = { error: [], warning: [], info: [] };
  for (const d of state.diagnostics) (groups[d.severity] || groups.info).push(d);
  const sevLabel = { error: '错误', warning: '警告', info: '提示' };
  let html = `<h1>诊断</h1><div class="muted">按错误 → 警告 → 提示排序。点击条目可跳到对应模组。</div>`;
  for (const sev of ['error', 'warning', 'info']) {
    html += `<h2>${sevLabel[sev]}（${groups[sev].length}）</h2>`;
    if (groups[sev].length === 0) {
      html += '<div class="muted">无</div>';
      continue;
    }
    html += '<div class="list">' + groups[sev].map((d, i) => `
      <div class="card ${diagBackground(d)}" data-jump="${esc((d.mods || [])[0] || '')}">
        <div><strong>${esc(d.message)}</strong> <span class="tag">${esc(d.code)}</span></div>
        ${(d.mods || []).length ? `<div class="meta">模组：${esc(d.mods.join(', '))}</div>` : ''}
        ${d.detail ? `<div class="note">${esc(d.detail)}</div>` : ''}
        ${d.source ? `<div class="note">来源：${esc(d.source)}</div>` : ''}
        ${d.suggestion ? `<div class="form-row"><span class="note">建议：${esc(d.suggestion)}</span>${(d.suggestMods || []).length ? `<button class="small primary" data-quickfix="${esc(sev)}:${i}">${esc(d.suggestion)}</button>` : ''}</div>` : ''}
      </div>`).join('') + '</div>';
  }
  return html;
}

function bindDiagnosticsPage() {
  $$('[data-jump]').forEach(el => {
    el.onclick = (e) => {
      if (e.target.closest('[data-quickfix]')) return;
      const id = el.dataset.jump;
      state.page = 'mods';
      state.filter = '';
      render();
      if (id) openDetail(id);
    };
  });
  $$('[data-quickfix]').forEach(btn => {
    btn.onclick = async (e) => {
      e.stopPropagation();
      const [sev, idxStr] = btn.dataset.quickfix.split(':');
      const groups = { error: [], warning: [], info: [] };
      for (const d of state.diagnostics) (groups[d.severity] || groups.info).push(d);
      const d = groups[sev][Number(idxStr)];
      if (!d || !(d.suggestMods || []).length) return;
      const mods = d.suggestMods.filter(id => !state.active.some(x => normId(x) === normId(id)));
      if (!mods.length) return;
      const okQuick = await confirmOrCancel('将以下模组加入启用草稿：\n' + mods.join('\n'), { title: '启用缺失依赖', confirmLabel: '加入草稿' });
      if (!okQuick) return;
      for (const id of mods) state.active.push(id);
      setDirty(true);
      state.page = 'mods';
      render();
      toast('已加入启用草稿，尚未保存', 'ok');
    };
  });
}

function renderProfilesPage() {
  const rows = state.profiles.map(p => `
    <div class="row">
      <div class="grow">
        <div class="name">${esc(p.name)}</div>
        <div class="meta">${p.count} 个模组 · 更新于 ${esc(new Date(p.updatedAt).toLocaleString())}</div>
      </div>
      <button class="small primary" data-profile-write="${esc(p.id)}">写入游戏</button>
      <button class="small" data-profile-apply="${esc(p.id)}">载入草稿</button>
      <button class="small" data-profile-dup="${esc(p.id)}">复制</button>
      <button class="small" data-profile-rename="${esc(p.id)}">重命名</button>
      <a class="small" href="/api/profiles/${esc(p.id)}/export" download><button class="small">导出</button></a>
      <button class="small danger" data-profile-del="${esc(p.id)}">删除</button>
    </div>`).join('') || '<div class="muted">还没有保存的配置方案。</div>';
  return `
    <h1>方案</h1>
    <div class="muted">保存、切换、复制和对比多套启用列表。方案不等于游戏当前生效的 ModsConfig.xml。</div>
    ${state.state && !state.state.firstRunDone ? '<div class="unsaved">首次启动的路径设置尚未确认，确认前不能保存方案。</div>' : ''}
    <div class="toolbar">
      <button id="newProfileBtn" class="primary">保存当前列表为方案</button>
      <label class="tag" style="cursor:pointer">导入方案<input type="file" id="importFile" accept=".json,.xml,.rml,.rws" class="hidden"></label>
      <span class="note">导入支持 RimSort JSON 与 ModsConfig / .rml / .rws XML 列表</span>
    </div>
    <div class="toolbar">
      <select id="cmpA"><option value="">方案 A</option>${state.profiles.map(p => `<option value="${esc(p.id)}">${esc(p.name)}</option>`).join('')}</select>
      <select id="cmpB"><option value="">方案 B</option>${state.profiles.map(p => `<option value="${esc(p.id)}">${esc(p.name)}</option>`).join('')}</select>
      <button id="cmpBtn">对比</button>
    </div>
    <div id="cmpResult"></div>
    <div class="list">${rows}</div>
  `;
}

function bindProfilesPage() {
  $('#newProfileBtn').onclick = async () => {
    const name = prompt('方案名称：', '方案 ' + new Date().toLocaleDateString());
    if (!name) return;
    try {
      await api('/api/profiles', { method: 'POST', body: { name, activeMods: state.active } });
      await loadAll();
      render();
      toast('方案已保存', 'ok');
    } catch (e) { showError(e); }
  };
  $('#importFile').onchange = async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    const content = await file.text();
    try {
      const resp = await api('/api/profiles/import', { method: 'POST', body: { filename: file.name, content, save: true, name: file.name.replace(/\.[^.]+$/, '') } });
      await loadAll();
      render();
      toast(`已导入：${resp.result.activeMods.length} 个模组（${resp.result.format}）`, 'ok');
    } catch (err) { showError(err); }
  };
  // 直接把方案写入 ModsConfig.xml，走安全写入流程（备份原因为 before-restore）。
  $$('[data-profile-write]').forEach(btn => {
    btn.onclick = async () => {
      const id = btn.dataset.profileWrite;
      const p = state.profiles.find(x => x.id === id);
      const name = p ? p.name : id;
      const ok = await confirmOrCancel('把方案“' + name + '”直接写入 ModsConfig.xml？\n当前配置会先自动备份（before-restore），未保存的草稿会被丢弃。', { title: '写入游戏', confirmLabel: '写入', danger: true });
      if (!ok) return;
      const confirmState = { action: 'write' };
      for (let attempt = 0; attempt < 6; attempt++) {
        try {
          const resp = await api('/api/profiles/' + encodeURIComponent(id), { method: 'POST', body: confirmState });
          setDirty(false);
          await loadAll();
          state.savedActive = (state.state.activeMods || resp.activeMods || []).slice();
          state.active = state.savedActive.slice();
          state.page = 'mods';
          render();
          toast('已按方案写入 ModsConfig.xml' + (resp.backup ? '，备份：' + resp.backup.name : ''), 'ok');
          return;
        } catch (e) {
          const nextState = await handleSaveError(e, true);
          if (!nextState) return;
          Object.assign(confirmState, nextState);
        }
      }
    };
  });
  $$('[data-profile-apply]').forEach(btn => {
    btn.onclick = () => {
      const id = btn.dataset.profileApply;
      const p = state.profiles.find(x => x.id === id);
      if (!p) return;
      state.active = (p._full && p._full.activeMods) ? p._full.activeMods.slice() : state.active;
      // 从后端读取完整方案
      api('/api/profiles/' + id).then(full => {
        state.active = (full.activeMods || []).slice();
        setDirty(true);
        state.page = 'mods';
        render();
        toast('已载入方案到草稿，点“保存”写入 ModsConfig.xml', 'ok');
      }).catch(showError);
    };
  });
  $$('[data-profile-dup]').forEach(btn => {
    btn.onclick = async () => {
      try {
        await api('/api/profiles/' + btn.dataset.profileDup, { method: 'POST', body: { action: 'duplicate' } });
        await loadAll(); render(); toast('已复制方案', 'ok');
      } catch (e) { showError(e); }
    };
  });
  $$('[data-profile-rename]').forEach(btn => {
    btn.onclick = async () => {
      const id = btn.dataset.profileRename;
      const p = state.profiles.find(x => x.id === id);
      const name = prompt('新名称：', p ? p.name : '');
      if (!name) return;
      try {
        await api('/api/profiles/' + id, { method: 'PUT', body: { name } });
        await loadAll(); render();
      } catch (e) { showError(e); }
    };
  });
  const cmpBtn = $('#cmpBtn');
  if (cmpBtn) cmpBtn.onclick = async () => {
    const a = $('#cmpA').value, b = $('#cmpB').value;
    const box = $('#cmpResult');
    if (!a || !b) { box.innerHTML = '<div class="unsaved">请选择两个方案。</div>'; return; }
    try {
      const res = await api(`/api/profiles/compare?a=${encodeURIComponent(a)}&b=${encodeURIComponent(b)}`);
      const names = {};
      const renderItems = (items, cls, idxKey) => items.map(it => `<div class="${cls}">${esc(activeDisplayName(it.packageId))} <span class="note">${esc(it.packageId)}</span>${it[idxKey] >= 0 ? ` <span class="note">（A 第 ${it.aIndex + 1} / B 第 ${it.bIndex + 1} 位）</span>` : ''}</div>`).join('');
      box.innerHTML = `<div class="panel">
        <div><strong>${esc(res.a.name)}</strong>（${res.a.count}） vs <strong>${esc(res.b.name)}</strong>（${res.b.count}）${res.identical ? ' — 完全相同' : ''}</div>
        ${res.onlyInA.length ? '<h3>只在 A 中</h3>' + renderItems(res.onlyInA, 'diff-del', 'aIndex') : ''}
        ${res.onlyInB.length ? '<h3>只在 B 中</h3>' + renderItems(res.onlyInB, 'diff-add', 'bIndex') : ''}
        ${res.reordered.length ? '<h3>相对顺序变化</h3>' + renderItems(res.reordered, '', 'bIndex') : ''}
      </div>`;
    } catch (e) { showError(e); box.innerHTML = '<div class="unsaved">对比失败</div>'; }
  };
  $$('[data-profile-del]').forEach(btn => {
    btn.onclick = async () => {
      const okDel = await confirmOrCancel('删除这个方案？删除后无法恢复。', { title: '删除方案', confirmLabel: '删除', danger: true });
      if (!okDel) return;
      try {
        await api('/api/profiles/' + btn.dataset.profileDel, { method: 'DELETE' });
        await loadAll(); render();
      } catch (e) { showError(e); }
    };
  });
}

function renderBackupsPage() {
  const rows = state.backups.map(b => `
    <div class="row">
      <div class="grow">
        <div class="name">${esc(b.name)}</div>
        <div class="meta">${esc(b.reason)} · ${esc(new Date(b.time).toLocaleString())} · ${b.size} 字节</div>
      </div>
      <button class="small primary" data-backup-restore="${esc(b.name)}">恢复</button>
      <button class="small danger" data-backup-del="${esc(b.name)}">删除</button>
    </div>`).join('') || '<div class="muted">还没有备份。</div>';
  return `
    <h1>备份</h1>
    <div class="muted">每次写入 ModsConfig.xml 前会自动保存原样副本，保留最近 ${state.state ? state.state.backupsToKeep : 30} 份。</div>
    <div class="toolbar"><button id="refreshBackups">刷新</button></div>
    <div class="list">${rows}</div>
  `;
}

function bindBackupsPage() {
  $('#refreshBackups').onclick = async () => { await loadAll(); render(); };
  $$('[data-backup-restore]').forEach(btn => {
    btn.onclick = async () => {
      const name = btn.dataset.backupRestore;
      const ok = await confirmOrCancel('恢复备份 ' + name + '？\n整个 ModsConfig.xml 会被替换为备份内容，当前文件会先自动备份。', { title: '恢复备份', confirmLabel: '恢复', danger: true });
      if (!ok) return;
      const confirmState = {};
      for (let attempt = 0; attempt < 4; attempt++) {
        try {
          await api('/api/backups/' + encodeURIComponent(name) + '/restore', { method: 'POST', body: confirmState });
          setDirty(false);
          await loadAll(); render();
          toast('已恢复备份', 'ok');
          return;
        } catch (e) {
          const next = await handleSaveError(e, true);
          if (next) { Object.assign(confirmState, next); continue; }
          return;
        }
      }
    };
  });
  $$('[data-backup-del]').forEach(btn => {
    btn.onclick = async () => {
      const okDel = await confirmOrCancel('删除备份 ' + btn.dataset.backupDel + '？删除后无法恢复。', { title: '删除备份', confirmLabel: '删除', danger: true });
      if (!okDel) return;
      try {
        await api('/api/backups/' + encodeURIComponent(btn.dataset.backupDel), { method: 'DELETE' });
        await loadAll(); render();
      } catch (e) { showError(e); }
    };
  });
}

function renderSettingsPage() {
  const st = state.state;
  const p = st.paths || {};
  const src = p.sources || {};
  const manual = p.manual || {};
  const probe = st.probe || {};
  const candidatesFor = (list, inputId, append = false) => {
    if (!list || !list.length) return '';
    return `<div class="note">候选：${list.map(c =>
      `<a href="#" data-fill="${esc(inputId)}" data-val="${esc(c.path)}"${append ? ' data-append="true"' : ''}>${esc(c.path)}</a> <span class="note">（${esc(c.detail)}）</span>`
    ).join('；')}</div>`;
  };
  const fld = (key, label, candidates) => `
    <div class="label">${label}</div>
    <div>
      <input type="text" id="path_${key}" value="${esc(p[key] || '')}">
      <div class="note">来源：${esc(src[key] || '未探测')}${manual[key] ? '（手动填写，优先于探测）' : ''}</div>
      ${candidatesFor(candidates, 'path_' + key)}
    </div>`;
  const c = state.community || {};
  const priority = (st.ruleSourcePriority || ['user','native','community']).join(' > ');
  const firstRun = !st.firstRunDone;
  return `
    <h1>设置</h1>
    ${firstRun ? `<div class="unsaved">首次启动：请确认自动探测到的路径设置。确认前不能保存配置方案。</div>` : ''}
    <h2>路径</h2>
    <div class="panel">
      <div class="kv">
        ${fld('gameDir', '游戏目录', probe.gameDirs)}
        ${fld('localModsDir', '本地模组目录', probe.localModDirs)}
        ${fld('userDataDir', '用户数据目录', probe.userDataDirs)}
        <label class="label" for="path_workshopDirs">工坊目录</label>
        <div>
          <textarea id="path_workshopDirs" rows="3" placeholder="每行一个工坊目录">${esc((p.workshopDirs || []).join('\n'))}</textarea>
          <div class="note">来源：${esc(src.workshopDirs || '未探测')}${manual.workshopDirs ? '（手动填写，优先于探测）' : ''}</div>
          <div class="note">每行一个目录；清空后保存可停止扫描工坊目录。点击候选可追加，手动设置在重新探测后仍保留。</div>
          ${candidatesFor(probe.workshopDirs, 'path_workshopDirs', true)}
        </div>
        <div class="label">应用数据目录</div>
        <div><span class="note">${esc(st.dataDir || '')}</span></div>
      </div>
      <div class="toolbar">
        ${firstRun ? '<button id="confirmFirstRunBtn" class="primary">确认路径设置并完成首次设置</button>' : ''}
        <button id="savePathsBtn" class="primary">保存路径</button>
        <button id="reprobeBtn">重新探测</button>
      </div>
      <div class="note">游戏版本：${esc(p.gameVersion || '未知')}；探测失败或路径不对时可手动填写。探测依据显示在每个路径下方。</div>
      ${state.state && state.state.notes && state.state.notes.length ? `<details style="margin-top:8px"><summary>探测提示（${state.state.notes.length}）</summary><div class="detail-body">${state.state.notes.map(n => `<div class="note">${esc(n)}</div>`).join('')}</div></details>` : ''}
    </div>
    <h2>社区规则</h2>
    <div class="panel">
      <div class="form-row">
        <label><input type="checkbox" id="communityEnabled" ${c.enabled ? 'checked' : ''}> 启用社区规则（软约束）</label>
      </div>
      <div class="note">
        缓存：${c.cached ? `已缓存 ${c.count || 0} 条，下载时间 ${esc(new Date(c.downloadedAt).toLocaleString())}` : '尚未下载'}
        · 规则来源优先级：${esc(priority)}
      </div>
      <div class="toolbar"><button id="updateCommunityBtn">手动更新社区规则</button></div>
    </div>
    <h2>规则来源优先级</h2>
    <div class="panel">
      <div class="note">同一对模组的同一类关系由多个来源定义时，强制规则覆盖非强制规则；同为强制或同为非强制时按来源优先级取高者。</div>
      <div class="form-row">
        <label>优先级（高 → 低）</label>
        <select id="prioritySelect">
          <option value="user,native,community" ${priority === 'user > native > community' ? 'selected' : ''}>用户 > 原生 > 社区（默认）</option>
          <option value="native,user,community" ${priority === 'native > user > community' ? 'selected' : ''}>原生 > 用户 > 社区</option>
          <option value="user,community,native" ${priority === 'user > community > native' ? 'selected' : ''}>用户 > 社区 > 原生</option>
          <option value="community,user,native" ${priority === 'community > user > native' ? 'selected' : ''}>社区 > 用户 > 原生</option>
        </select>
      </div>
      <div class="note">提示：优先级影响破环时放弃哪条边，以及同强度规则的覆盖关系。</div>
    </div>
    <h2>界面</h2>
    <div class="panel">
      <div class="form-row">
        <label>语言</label>
        <select id="languageSelect">
          <option value="zh-CN" ${st.language === 'zh-CN' ? 'selected' : ''}>简体中文</option>
        </select>
      </div>
      <div class="note">界面文案先提供简体中文，后续再补英文。</div>
    </div>
  `;
}

function bindSettingsPage() {
  $$('[data-fill]').forEach(a => {
    a.onclick = (e) => {
      e.preventDefault();
      const input = document.getElementById(a.dataset.fill);
      if (input) {
        input.value = a.dataset.append
          ? Array.from(new Set([...input.value.split(/\r?\n/).map(p => p.trim()).filter(Boolean), a.dataset.val])).join('\n')
          : a.dataset.val;
        input.focus();
      }
    };
  });
  const pathSettings = () => {
    const req = {
      paths: {
        gameDir: $('#path_gameDir').value.trim(),
        localModsDir: $('#path_localModsDir').value.trim(),
        userDataDir: $('#path_userDataDir').value.trim(),
      },
    };
    const workshopDirs = Array.from(new Set($('#path_workshopDirs').value.split(/\r?\n/).map(p => p.trim()).filter(Boolean)));
    // 未改动探测结果时保留自动探测模式。
    if (JSON.stringify(workshopDirs) !== JSON.stringify(state.state.paths.workshopDirs || [])) req.workshopDirs = workshopDirs;
    return req;
  };
  const confirmBtn = $('#confirmFirstRunBtn');
  if (confirmBtn) confirmBtn.onclick = async () => {
    try {
      await api('/api/config/update', { method: 'POST', body: Object.assign(pathSettings(), { firstRunDone: true }) });
      await loadAll(); render(); toast('首次设置已完成', 'ok');
    } catch (e) { showError(e); }
  };
  const prioritySelect = $('#prioritySelect');
  if (prioritySelect) prioritySelect.onchange = async (e) => {
    try {
      await api('/api/config/update', { method: 'POST', body: { ruleSourcePriority: e.target.value.split(',') } });
      await loadAll(); toast('规则来源优先级已更新', 'ok');
    } catch (err) { showError(err); }
  };
  $('#savePathsBtn').onclick = async () => {
    try {
      await api('/api/config/update', { method: 'POST', body: pathSettings() });
      await loadAll(); render(); toast('路径已保存并重新扫描', 'ok');
    } catch (e) { showError(e); }
  };
  $('#reprobeBtn').onclick = async () => {
    try {
      await api('/api/probe/refresh', { method: 'POST', body: {} });
      await loadAll(); render(); toast('已重新探测', 'ok');
    } catch (e) { showError(e); }
  };
  $('#communityEnabled').onchange = async (e) => {
    try {
      await api('/api/community-rules', { method: 'PUT', body: { enabled: e.target.checked } });
      await loadAll(); render();
    } catch (err) { showError(err); }
  };
  $('#updateCommunityBtn').onclick = async () => {
    try {
      const r = await api('/api/community-rules/update', { method: 'POST', body: {} });
      await loadAll(); render(); toast(`社区规则已更新：${r.count} 条`, 'ok');
    } catch (e) { showError(e); }
  };
  $('#languageSelect').onchange = async (e) => {
    try {
      await api('/api/config/update', { method: 'POST', body: { language: e.target.value } });
      await loadAll();
    } catch (err) { showError(err); }
  };
}

// ---------- 详情面板 ----------

function openDetail(id) {
  const n = normId(id);
  const m = modByKey()[n];
  const panel = $('#modDetail');
  if (!panel) return;
  const rules = state.userRules[n] || {};
  const loadAfter = Object.keys(rules.loadAfter || {});
  const loadBefore = Object.keys(rules.loadBefore || {});
  const active = state.active.some(x => normId(x) === n);
  const allIds = state.active.map(normId).filter(x => x !== n);
  const optionList = allIds.map(x => `<option value="${esc(x)}">${esc(activeDisplayName(x))}</option>`).join('');
  const deps = m ? (m.dependencies || []).map(d => {
    const alts = (d.alternativePackageIds || d.alternativeIDs || d.alternativeIds || []).join(' / ');
    return `<div>${esc(d.packageId || d.PackageID || '')}${alts ? '（替代：' + esc(alts) + '）' : ''}</div>`;
  }).join('') || '<span class="muted">无</span>' : '';
  const violations = state.diagnostics.filter(d => (d.mods || []).some(x => normId(x) === n));
  panel.innerHTML = `
    <div style="display:flex;justify-content:space-between;align-items:center">
      <h3>${esc(m ? (m.name || m.packageId) : id)}</h3>
      <button class="small" id="closeDetail">关闭</button>
    </div>
    ${m && m.previewPath ? `<div style="margin:8px 0"><img class="preview-thumb" alt="缩略图" src="/api/preview?packageId=${encodeURIComponent(m.packageId)}" onerror="this.closest('div').style.display='none'"></div>` : ''}
    ${m ? `
      <div class="detail-body">
        <div><span class="label">packageId：</span>${esc(m.packageId)} ${m.legacyId ? '<span class="tag">旧式 ID</span>' : ''} ${m.disabled ? '<span class="tag warn">物理禁用</span>' : ''}</div>
        <div><span class="label">作者：</span>${esc(m.author || '')}</div>
        <div><span class="label">来源：</span>${esc(sourceLabel(m))} · ${esc(m.path || '')}</div>
        <div><span class="label">支持版本：</span>${m.hasSupportedVersions ? esc((m.supportedVersions || []).join(', ') || '无') : '未声明'}</div>
        <div><span class="label">1.7 内容：</span>${m.hasLoadFolders ? (m.has17Content ? 'LoadFolders.xml 含 1.7 条目' : 'LoadFolders.xml 不含 1.7 条目') : '无 LoadFolders.xml（视为通用）'}</div>
        <div><span class="label">依赖：</span>${deps}</div>
        <div><span class="label">顺序规则：</span>后置 ${esc((m.loadAfter || []).join(', ') || '无')}；前置 ${esc((m.loadBefore || []).join(', ') || '无')}；强制后置 ${esc((m.forceLoadAfter || []).join(', ') || '无')}；强制前置 ${esc((m.forceLoadBefore || []).join(', ') || '无')}</div>
        <div><span class="label">不兼容：</span>${esc((m.incompatibleWith || []).join(', ') || '无')}</div>
        ${m.unparseable ? `<div><span class="tag err">无法解析</span> ${esc(m.unparseableCause || '')}</div>` : ''}
        <div><span class="label">描述：</span><pre>${esc((m.description || '').slice(0, 1500))}</pre></div>
      </div>
    ` : `<div class="muted">启用列表里的这个 ID 找不到对应模组目录，会原样保留。</div>`}
    <h3>生效规则与来源</h3>
    ${m && m.rules && (m.rules.order || []).length ? (m.rules.order || []).map(r => `<div class="note">
      ${esc(r.from)} 必须在 ${esc(r.to)} 之前 <span class="tag">${esc(r.source)}:${esc(r.kind)}</span>${r.force ? ' <span class="tag err">强制</span>' : ''}
      ${r.comment ? '（' + esc(r.comment) + '）' : ''}
      ${(r.shadowed || []).length ? '<div class="note">被覆盖来源：' + esc(r.shadowed.map(x => `${x.source}:${x.kind}${x.force ? '(强制)' : ''}`).join(', ')) + '</div>' : ''}
    </div>`).join('') : '<div class="muted">没有涉及该模组的顺序规则。</div>'}
    ${m && m.rules && m.rules.top ? `<div class="note">置顶路由：${esc(m.rules.topRule ? m.rules.topRule.source : '')}${m.rules.topRule && m.rules.topRule.comment ? '（' + esc(m.rules.topRule.comment) + '）' : ''}</div>` : ''}
    ${m && m.rules && m.rules.bottom ? `<div class="note">置底路由：${esc(m.rules.bottomRule ? m.rules.bottomRule.source : '')}${m.rules.bottomRule && m.rules.bottomRule.comment ? '（' + esc(m.rules.bottomRule.comment) + '）' : ''}</div>` : ''}
    ${m && m.communityRuleExists ? `<div class="form-row"><button id="toggleCommunityModBtn">${m.communityDisabled ? '启用该模组的社区规则' : '禁用该模组的社区规则'}</button></div>` : ''}
    <h3>用户规则</h3>
    <div class="note">当前规则：后置 ${esc(loadAfter.join(', ') || '无')}；前置 ${esc(loadBefore.join(', ') || '无')}；${rules.loadTop && rules.loadTop.value ? '置顶；' : ''}${rules.loadBottom && rules.loadBottom.value ? '置底；' : ''}</div>
    <div class="list" style="margin:6px 0">
      ${loadAfter.map(t => `<div class="row" style="padding:4px 8px"><div class="grow">必须在 ${esc(activeDisplayName(t))} 之后 <span class="note">${esc(t)}</span></div><button class="small danger" data-del-rule="loadAfter:${esc(t)}">删除</button></div>`).join('')}
      ${loadBefore.map(t => `<div class="row" style="padding:4px 8px"><div class="grow">必须在 ${esc(activeDisplayName(t))} 之前 <span class="note">${esc(t)}</span></div><button class="small danger" data-del-rule="loadBefore:${esc(t)}">删除</button></div>`).join('')}
      ${rules.loadTop && rules.loadTop.value ? `<div class="row" style="padding:4px 8px"><div class="grow">置顶</div><button class="small danger" data-del-rule="loadTop:">删除</button></div>` : ''}
      ${rules.loadBottom && rules.loadBottom.value ? `<div class="row" style="padding:4px 8px"><div class="grow">置底</div><button class="small danger" data-del-rule="loadBottom:">删除</button></div>` : ''}
    </div>
    <div class="form-row">
      <select id="ruleType">
        <option value="loadAfter">必须在某模组之后</option>
        <option value="loadBefore">必须在某模组之前</option>
      </select>
      <select id="ruleTarget">${optionList}</select>
      <button id="addRuleBtn">添加规则</button>
      <button id="topRuleBtn">置顶</button>
      <button id="bottomRuleBtn">置底</button>
    </div>
    <h3>相关诊断</h3>
    ${violations.length ? violations.map(d => `<div class="card ${diagBackground(d)}" style="margin-bottom:6px">${esc(d.message)} ${d.detail ? '<div class="note">' + esc(d.detail) + '</div>' : ''}</div>`).join('') : '<div class="muted">无</div>'}
  `;
  panel.classList.remove('hidden');
  $('#closeDetail').onclick = () => panel.classList.add('hidden');
  const saveUserRule = async (obj) => {
    try {
      await api('/api/rules/user', { method: 'PUT', body: { modId: n, fragment: obj } });
      const resp = await api('/api/rules/user');
      state.userRules = resp.rules || {};
      await refreshDiagnostics();
      openDetail(id);
      render();
      toast('用户规则已保存', 'ok');
    } catch (e) { showError(e); }
  };
  const currentObj = () => normalizedRuleObj(state.userRules[n]);
  $('#addRuleBtn').onclick = () => {
    const type = $('#ruleType').value;
    const target = $('#ruleTarget').value;
    if (!target) return;
    const obj = currentObj();
    obj[type][target] = { comment: '' };
    saveUserRule(obj);
  };
  $('#topRuleBtn').onclick = () => { const obj = currentObj(); obj.loadTop = { value: true, comment: '' }; obj.loadBottom = { value: false, comment: '' }; saveUserRule(obj); };
  $('#bottomRuleBtn').onclick = () => { const obj = currentObj(); obj.loadBottom = { value: true, comment: '' }; obj.loadTop = { value: false, comment: '' }; saveUserRule(obj); };
  $$('[data-del-rule]', panel).forEach(btn => {
    btn.onclick = async () => {
      const [type, target] = btn.dataset.delRule.split(':');
      try {
        let body;
        if (type === 'loadTop' || type === 'loadBottom') {
          body = { modId: n, clearPosition: type };
        } else {
          body = { modId: n, removeRule: { field: type, target } };
        }
        await api('/api/rules/user', { method: 'PUT', body });
        const resp = await api('/api/rules/user');
        state.userRules = resp.rules || {};
        await refreshDiagnostics();
        openDetail(id);
        render();
      } catch (e) { showError(e); }
    };
  });
  const toggleCommunity = $('#toggleCommunityModBtn');
  if (toggleCommunity) toggleCommunity.onclick = async () => {
    try {
      const cur = (state.state.communityRules && state.state.communityRules.disabledMods) ? state.state.communityRules.disabledMods.slice() : [];
      const idx = cur.indexOf(n);
      if (idx >= 0) cur.splice(idx, 1); else cur.push(n);
      await api('/api/community-rules', { method: 'PUT', body: { disabledMods: cur } });
      await loadAll();
      openDetail(id);
      render();
    } catch (e) { showError(e); }
  };
}

// ---------- 排序预览与保存 ----------

function openSortPreview(res) {
  const names = res.names || {};
  const nameOf = id => names[id] || activeDisplayName(id) || id;
  const before = res.before || [];
  const after = res.after || [];
  const beforeNorm = before.map(normId);
  const rows = after.map((id, i) => {
    const oldIdx = beforeNorm.indexOf(normId(id));
    const moved = oldIdx !== i;
    return `<div class="row" style="padding:4px 8px">
      <span class="muted" style="width:26px;text-align:right">${i + 1}</span>
      <div class="grow"><span class="${moved ? 'diff-add' : ''}">${esc(nameOf(id))}</span> <span class="note">${esc(id)}</span></div>
      ${moved ? `<span class="note">原第 ${oldIdx + 1} 位</span>` : ''}
    </div>`;
  }).join('');
  const cycleHtml = (res.cycles || []).map(c => `<div class="card sev-error" style="margin-bottom:6px">环：${esc((c.path || []).join(' → '))}<div class="note">被放弃：${esc(c.chosen.from)} → ${esc(c.chosen.to)}（${esc(c.chosen.source)}:${esc(c.chosen.kind)}）</div></div>`).join('');
  const modal = document.createElement('div');
  modal.className = 'modal-backdrop';
  modal.innerHTML = `<div class="modal">
    <h3>推荐顺序预览</h3>
    <div class="note">排序前 ${before.length} 个，排序后 ${after.length} 个。${res.changed ? '顺序有变化。' : '顺序没有变化。'}</div>
    ${cycleHtml ? '<h3>约束冲突</h3>' + cycleHtml : ''}
    <div class="list" style="margin-top:10px;max-height:50vh;overflow:auto">${rows}</div>
    <div class="actions">
      <button id="cancelSort">取消</button>
      <button id="confirmSort" class="primary">替换当前草稿</button>
    </div>
  </div>`;
  document.body.appendChild(modal);
  const closeSort = () => {
    document.removeEventListener('keydown', onSortKey);
    modal.remove();
  };
  const onSortKey = (ev) => { if (ev.key === 'Escape') { ev.preventDefault(); closeSort(); } };
  document.addEventListener('keydown', onSortKey);
  $('#cancelSort', modal).onclick = closeSort;
  modal.onclick = (ev) => { if (ev.target === modal) closeSort(); };
  $('#confirmSort', modal).onclick = () => {
    state.active = after.slice();
    setDirty(true);
    closeSort();
    state.page = 'mods';
    render();
    toast('已替换草稿，尚未写入 ModsConfig.xml', 'ok');
  };
  $('#cancelSort', modal).focus();
}

async function saveActive() {
  // confirmState 累积用户已经确认过的项目；后端每次只返回当前阻塞的原因。
  const confirmState = {};
  for (let attempt = 0; attempt < 6; attempt++) {
    try {
      const resp = await api('/api/save', { method: 'POST', body: Object.assign({ activeMods: state.active }, confirmState) });
      setDirty(false);
      await loadAll();
      state.savedActive = (state.state.activeMods || resp.activeMods || state.active).slice();
      state.active = state.savedActive.slice();
      render();
      toast('已保存 ModsConfig.xml' + (resp.backup ? '，备份：' + resp.backup.name : ''), 'ok');
      return;
    } catch (e) {
      const outcome = await handleSaveError(e, true);
      if (outcome === 'done') continue;
      if (outcome && typeof outcome === 'object') {
        Object.assign(confirmState, outcome);
        continue;
      }
      return;
    }
  }
  showError({ message: '保存需要多步确认，已中止' });
}

// handleSaveError 处理保存/恢复失败。isSave 为 true 时返回要补充到下一次请求的确认字段；
// 否则按普通错误提示（用于恢复备份等只有进程不确定需要确认的路径）。
async function handleSaveError(e, isSave) {
  if (!e || e.code !== 'need_confirm') {
    showError(e);
    return null;
  }
  const reason = e.reason || '';
  let title = '需要确认';
  let message = e.detail || e.message || '';
  if (e.officialCheck && e.officialCheck.detail && message.indexOf(e.officialCheck.detail) < 0) {
    message += '\n' + e.officialCheck.detail;
  }
  let confirmLabel = '仍然保存';
  let next = {};
  if (reason === 'config_missing' || (e.officialCheck && e.officialCheck.configMissing)) {
    title = 'ModsConfig.xml 不存在';
    message = '当前的游戏数据目录里没有 ModsConfig.xml。\n确认后会新建一份：version 取游戏版本，knownExpansions 取探测到的官方 DLC，activeMods 取当前列表。\n\n确认新建吗？';
    confirmLabel = '新建并保存';
    next = { confirmOfficial: true };
  } else if (reason === 'config_unparseable') {
    title = 'ModsConfig.xml 无法解析';
    message = '现有 ModsConfig.xml 无法解析，无法保留其中的 version、knownExpansions 等节点。\n确认后会新建一份配置。\n\n' + (e.detail || '');
    confirmLabel = '仍然保存';
    next = { confirmOfficial: true };
  } else if (reason === 'official_missing') {
    title = '官方内容识别不全';
    message = '保存前校验发现配置的游戏 Data/ 下官方内容识别不全。\n当前列表里已启用的官方模块不会被自动补回，本地或工坊里的同 packageId 模组也不能替代官方内容。\n\n' + (e.officialCheck && e.officialCheck.detail ? e.officialCheck.detail : (e.detail || ''));
    confirmLabel = '仍然保存';
    next = { confirmOfficial: true };
  } else if (reason === 'diagnostics_error') {
    title = '存在诊断错误';
    const list = (e.diagnostics || []).map(d => '· ' + d.message).join('\n');
    message = '当前启用列表存在 ' + ((e.diagnostics || []).length) + ' 个错误，写入后游戏可能报错或坏档：\n' + list + '\n\n仍然保存吗？';
    confirmLabel = '仍然保存';
    next = { confirmDiagnosticsError: true };
  } else if (reason === 'process_uncertain') {
    title = '无法确认游戏是否在运行';
    message = '检测游戏进程失败，无法确认 RimWorld 是否正在运行。\n游戏退出时会用内存里的列表覆盖 ModsConfig.xml。\n\n' + (e.detail || '') + '\n\n仍然保存吗？';
    confirmLabel = '仍然保存';
    next = { confirmProcessUncertain: true };
  } else {
    title = '需要确认';
    message += '\n\n仍然保存吗？';
    next = { confirmOfficial: true, confirmProcessUncertain: true };
  }
  const ok = await confirmOrCancel(message, { title, confirmLabel, danger: true });
  if (!ok) return null;
  return next;
}

function showError(e) {
  console.error(e);
  const msg = e && (e.message || e.code) ? (e.message || e.code) + (e.detail ? '：' + e.detail : '') : String(e);
  toast(msg, 'error');
}

// ---------- 启动 ----------

async function init() {
  $('#saveBtn').onclick = saveActive;
  $('.brand').onclick = (event) => { event.preventDefault(); state.page = 'mods'; render(); };
  document.querySelectorAll('#nav button').forEach(btn => {
    btn.onclick = () => {
      state.page = btn.dataset.page;
      render();
    };
  });
  $('#quitBtn').onclick = async () => {
    const okQuit = await confirmOrCancel('退出 RimGo？正在运行的服务会停止，未保存的草稿会丢失。', { title: '退出程序', confirmLabel: '退出', danger: true });
    if (!okQuit) return;
    try { await api('/api/quit', { method: 'POST', body: {} }); } catch (e) {}
    document.body.innerHTML = '<div style="padding:40px;text-align:center">RimGo 已退出，可以关闭此页面。</div>';
  };
  try {
    await loadAll();
    if (state.state && !state.state.firstRunDone) {
      state.page = 'settings';
    }
    render();
  } catch (e) {
    showError(e);
    $('#view').innerHTML = '<div class="panel">加载失败：' + esc(e.message || String(e)) + '</div>';
  }
}

init();
