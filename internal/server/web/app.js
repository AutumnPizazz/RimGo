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
  diagnosticsLoading: false,
  diagnosticsError: false,
  state: null,
  filter: '',
  sourceFilter: 'ALL',
  dirty: false,
  busy: false,
  busyLabel: '',
  preferredCopies: {},
  selected: null,
  detailTab: 'overview',
  detailOpen: false,
  libraryFilter: '',
  librarySource: 'ALL',
  libraryMode: 'inactive',
  libraryPhysical: 'ALL',
  librarySelection: [],
  activeSelection: [],
  selectionAnchor: null,
  workspaceTab: 'active',
  density: 'standard',
  listSplit: 45,
  modIndex: new Map(),
  activeProblem: 'ALL',
  issuesOpen: false,
  issueSeverity: 'all',
  locate: null,
  scroll: {},
  profiles: [],
  profileID: '',
  profileDetail: null,
  settingsTab: 'paths',
  pathDraft: null,
  pathManualDraft: null,
  pathFormDirty: false,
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
  let resp;
  try { resp = await fetch(path, { method, headers, body, credentials: 'same-origin' }); }
  catch { throw {code: 'connection_failed', message: '无法连接 RimGo 本地服务', detail: '请确认程序仍在运行，再重试当前操作。'}; }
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

function normId(s) { return String(s || '').trim().toLowerCase().replace(/_steam$/, ''); }

function activeEntry(id) {
  const key = normId(id);
  const paths = state.preferredCopies[key];
  const path = paths && paths[(/_steam$/i.test(String(id).trim()) ? 'steam' : 'bare')];
  return state.modIndex.get(path) || null;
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
  if (!$('#app')) return;
  $$('#nav button').forEach(btn => {
    const current = btn.dataset.page === state.page;
    btn.classList.toggle('active', current);
    if (current) btn.setAttribute('aria-current', 'page');
    else btn.removeAttribute('aria-current');
  });
  const status = $('#draftStatus');
  status.textContent = !state.state ? '正在读取配置' : state.dirty ? '● 草稿未保存'
    : state.state.configMissing ? '尚未创建游戏配置' : state.state.configError ? '游戏配置无法解析' : '与游戏配置同步';
  $('#saveBtn').disabled = state.busy || !state.state;
  $('#quitBtn').disabled = state.busy;
  $('#nav').inert = state.busy;
  $('.brand').inert = state.busy;
  $('#view').inert = state.busy;
  $('#view').setAttribute('aria-busy', String(state.busy));
  $('#operationStatus').textContent = state.busy ? state.busyLabel + '…' : '';
  $('#operationStatus').classList.toggle('hidden', !state.busy);
  status.classList.toggle('is-dirty', state.dirty);
  const saved = new Set(state.savedActive);
  const active = new Set(state.active);
  let added = 0;
  let removed = 0;
  for (const id of state.active) if (!saved.has(id)) added++;
  for (const id of state.savedActive) if (!active.has(id)) removed++;
  $('#draftSummary').textContent = state.dirty
    ? `新增 ${added} 项 · 停用 ${removed} 项 · 改动尚未写入游戏`
    : '启用与排序改动先存为草稿，保存时自动备份';
  const version = state.state && state.state.paths.gameVersion;
  $('#statusLine').textContent = version ? `RimWorld ${version} · 已发现 ${state.mods.length} 个模组` : '本地运行 · 离线可用';
}

async function loadAll() {
  ++diagSeq;
  await refreshState();
  const [modsResp, diagResp, profResp, backupResp, rulesResp, communityResp] = await Promise.all([
    api('/api/mods'),
    state.dirty ? api('/api/diagnostics', { method: 'POST', body: { activeMods: state.active } }) : api('/api/diagnostics'),
    api('/api/profiles'),
    api('/api/backups'),
    api('/api/rules/user'),
    api('/api/community-rules'),
  ]);
  state.mods = modsResp.mods || [];
  state.modIndex = new Map(state.mods.map(m => [m.path, m]));
  state.preferredCopies = modsResp.preferredCopies || {};
  state.missing = modsResp.missing || [];
  state.notes = modsResp.notes || [];
  state.diagnostics = diagResp.diagnostics || [];
  state.diagnosticsLoading = false;
  state.diagnosticsError = false;
  state.profiles = profResp.profiles || [];
  if (!state.profiles.some(p => p.id === state.profileID)) state.profileID = state.profiles[0] && state.profiles[0].id || '';
  state.profileDetail = state.profileID ? await api('/api/profiles/' + encodeURIComponent(state.profileID)) : null;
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
  }
}

let diagSeq = 0;
async function refreshDiagnostics() {
  const seq = ++diagSeq;
  state.diagnosticsLoading = true;
  state.diagnosticsError = false;
  if (state.page === 'mods') updateIssuePanel();
  try {
    const resp = await api('/api/diagnostics', { method: 'POST', body: { activeMods: state.active } });
    if (seq !== diagSeq) return;
    state.diagnostics = resp.diagnostics || [];
    state.diagnosticsLoading = false;
    updateBadge();
    if (state.page === 'mods') {
      updateIssuePanel();
      refreshWorkspaceAfterDiagnostics();
    } else if (state.page === 'diagnostics') render();
  } catch {
    if (seq !== diagSeq) return;
    state.diagnosticsLoading = false;
    state.diagnosticsError = true;
    if (state.page === 'mods') updateIssuePanel();
    else if (state.page === 'diagnostics') render();
  }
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

// ---------- 页面渲染 ----------

function render() {
  cancelScheduledListRenders();
  updateShell();
  const view = $('#view');
  const focused = document.activeElement;
  const focusID = focused && focused.id;
  const selection = focused && focused.matches('input[type=search], input[type=text], textarea')
    ? [focused.selectionStart, focused.selectionEnd] : null;
  $$('[data-scroll]', view).forEach(el => { state.scroll[el.dataset.scroll] = el.scrollTop; });
  if (state.resetDetailScroll) { state.scroll.detail = 0; state.resetDetailScroll = false; }
  const mainScroll = $('#main').scrollTop;
  $('#main').classList.toggle('workspace-page', state.page === 'mods');
  switch (state.page) {
    case 'mods': view.innerHTML = renderWorkspace(); bindWorkspace(); break;
    case 'diagnostics': view.innerHTML = renderDiagnosticsPage(); bindDiagnosticsPage(); break;
    case 'profiles': view.innerHTML = renderProfilesPage(); bindProfilesPage(); break;
    case 'backups': view.innerHTML = renderBackupsPage(); bindBackupsPage(); break;
    case 'settings': view.innerHTML = renderSettingsPage(); bindSettingsPage(); break;
  }
  $$('[data-scroll]', view).forEach(el => { el.scrollTop = state.scroll[el.dataset.scroll] || 0; });
  $('#main').scrollTop = mainScroll;
  guardAsyncActions(view);
  bindTabKeys(view);
  const next = focusID && document.getElementById(focusID);
  if (next) {
    next.focus({ preventScroll: true });
    if (selection) next.setSelectionRange(...selection);
  }
}

function renderProfilesPage() {
  const p = state.profiles.find(item => item.id === state.profileID);
  const detail = state.profileDetail;
  const rows = state.profiles.map(item => `<button class="profile-choice ${item.id === state.profileID ? 'selected' : ''}" data-profile-select="${esc(item.id)}" aria-pressed="${item.id === state.profileID}"><span class="name">${esc(item.name)}</span><span class="meta">${item.count} 个模组 · ${esc(new Date(item.updatedAt).toLocaleString())}</span></button>`).join('');
  return `
    <div class="page-heading"><span class="eyebrow">PROFILES</span><h1>配置方案</h1><p class="muted">保存模组组合的快照。载入草稿不会写入游戏，修改草稿也不会自动更新方案。</p></div>
    ${state.state && !state.state.firstRunDone ? '<div class="unsaved">请先完成路径确认，再保存配置方案。</div>' : ''}
    <div class="toolbar"><button id="newProfileBtn">保存当前草稿为方案</button><button id="importProfileBtn">导入方案</button><input type="file" id="importFile" accept=".json,.xml,.rml,.rws" hidden><span class="note">支持 RimSort JSON、ModsConfig / .rml / .rws XML</span></div>
    ${p ? `<div class="profiles-layout"><section class="panel profile-list" aria-label="已保存方案">${rows}</section>
    <section class="panel profile-detail" aria-label="选中方案详情"><span class="eyebrow">已保存快照</span><h2>${esc(p.name)}</h2><p class="muted">${p.count} 个模组 · 更新于 ${esc(new Date(p.updatedAt).toLocaleString())}</p>
      ${state.state.lastProfile === p.id ? '<p class="note">这是最近一次直接写入游戏的方案；之后的草稿或保存可能已经不同。</p>' : ''}
      <div class="actions-row"><button class="primary" data-profile-apply="${esc(p.id)}">载入草稿</button><button data-profile-dup="${esc(p.id)}">复制</button><button data-profile-rename="${esc(p.id)}">重命名</button><a class="button-link" href="/api/profiles/${esc(p.id)}/export" download>导出</a></div>
      <h3>快照内容</h3><ol class="profile-mods">${((detail && detail.activeMods) || []).map(id => `<li><span>${esc(activeDisplayName(id))}</span><span class="note">${esc(id)}</span></li>`).join('') || '<li class="note">空启用列表</li>'}</ol>
      <details class="advanced-actions"><summary>直接写入与管理</summary><p class="note">直接写入会覆盖游戏配置与当前草稿，写入前会备份并逐项检查风险。删除方案不会停用游戏中的模组。</p><div class="actions-row"><button data-profile-write="${esc(p.id)}">直接写入游戏</button><button class="danger" data-profile-del="${esc(p.id)}">删除方案</button></div></details>
    </section></div>` : '<div class="panel empty-state"><h2>还没有配置方案</h2><p>保存当前草稿，或导入已有列表。方案只记录启用顺序，不包含模组文件。</p></div>'}
    ${state.profiles.length >= 2 ? `<section class="panel profile-compare"><h2>对比两个方案</h2><div class="toolbar"><label for="cmpA">方案 A</label><select id="cmpA"><option value="">请选择</option>${state.profiles.map(item => `<option value="${esc(item.id)}">${esc(item.name)}</option>`).join('')}</select><label for="cmpB">方案 B</label><select id="cmpB"><option value="">请选择</option>${state.profiles.map(item => `<option value="${esc(item.id)}">${esc(item.name)}</option>`).join('')}</select><button id="cmpBtn">对比</button></div><div id="cmpResult"></div></section>` : ''}
  `;
}

function bindProfilesPage() {
  $('#importProfileBtn').onclick = () => $('#importFile').click();
  $$('[data-profile-select]').forEach(btn => { btn.onclick = async () => {
    const detail = await api('/api/profiles/' + encodeURIComponent(btn.dataset.profileSelect));
    state.profileID = btn.dataset.profileSelect;
    state.profileDetail = detail;
    render();
  }; });
  $('#newProfileBtn').onclick = async () => {
    const name = await nameDialog('保存当前草稿为方案', '方案 ' + new Date().toLocaleDateString());
    if (!name) return;
    try {
      const created = await api('/api/profiles', { method: 'POST', body: { name, activeMods: state.active } });
      state.profileID = created.id;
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
      if (resp.profile) state.profileID = resp.profile.id;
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
    btn.onclick = async () => {
      const id = btn.dataset.profileApply;
      if (!await confirmDiscardDraft('载入方案会替换当前未保存的草稿，游戏配置不会改变。继续吗？')) return;
      const full = await api('/api/profiles/' + encodeURIComponent(id));
      state.active = (full.activeMods || []).slice();
      setDirty(true);
      state.page = 'mods';
      render();
      toast('已载入方案到草稿，点“保存到游戏”写入 ModsConfig.xml', 'ok');
    };
  });
  $$('[data-profile-dup]').forEach(btn => {
    btn.onclick = async () => {
      try {
        const created = await api('/api/profiles/' + btn.dataset.profileDup, { method: 'POST', body: { action: 'duplicate' } });
        state.profileID = created.id;
        await loadAll(); render(); toast('已复制方案', 'ok');
      } catch (e) { showError(e); }
    };
  });
  $$('[data-profile-rename]').forEach(btn => {
    btn.onclick = async () => {
      const id = btn.dataset.profileRename;
      const p = state.profiles.find(x => x.id === id);
      const name = await nameDialog('重命名方案', p ? p.name : '');
      if (!name) return;
      try {
        await api('/api/profiles/' + id, { method: 'PUT', body: { name } });
        await loadAll(); render(); toast('方案已重命名', 'ok');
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
      const renderItems = (items, cls) => items.map(it => `<div class="${cls}">${esc(activeDisplayName(it.packageId))} <span class="note">${esc(it.packageId)}</span>${it.aIndex >= 0 && it.bIndex >= 0 ? ` <span class="note">（A 第 ${it.aIndex + 1} / B 第 ${it.bIndex + 1} 位）</span>` : ''}</div>`).join('');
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
        await loadAll(); render(); toast('方案已删除', 'ok');
      } catch (e) { showError(e); }
    };
  });
}

function backupReason(reason) {
  return ({'before-save': '保存到游戏前的备份', 'before-restore': '方案写入或恢复前的备份'})[reason] || '配置备份';
}

function renderBackupsPage() {
  const rows = state.backups.map(b => `
    <div class="row">
      <div class="grow">
        <div class="name">${esc(backupReason(b.reason))}</div>
        <div class="meta">${esc(new Date(b.time).toLocaleString())} · ${b.size < 1024 ? b.size + ' 字节' : (b.size / 1024).toFixed(1) + ' KB'}</div><div class="note backup-filename">${esc(b.name)}</div>
      </div>
      <button class="small" data-backup-restore="${esc(b.name)}">恢复</button>
      <button class="small danger" data-backup-del="${esc(b.name)}">删除</button>
    </div>`).join('') || '<div class="panel empty-state"><h2>还没有备份</h2><p>首次覆盖已有游戏配置前会自动创建备份，无需手动操作。</p></div>';
  return `
    <div class="page-heading"><span class="eyebrow">BACKUPS</span><h1>配置备份</h1><p class="muted">每次写入前自动保存 ModsConfig.xml 原样副本，保留最近 ${state.state ? state.state.backupsToKeep : 30} 份。备份不包含模组文件和模组设置。</p></div>
    <div class="toolbar"><button id="refreshBackups">刷新</button></div>
    <div class="list">${rows}</div>
  `;
}

function bindBackupsPage() {
  $('#refreshBackups').onclick = async () => { await loadAll(); render(); toast('备份列表已刷新', 'ok'); };
  $$('[data-backup-restore]').forEach(btn => {
    btn.onclick = async () => {
      const name = btn.dataset.backupRestore;
      const ok = await confirmOrCancel('恢复备份 ' + name + '？\n整个 ModsConfig.xml 会被替换为备份内容，当前文件会先自动备份，未保存的草稿会被丢弃。', { title: '恢复备份', confirmLabel: '恢复', danger: true });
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

function detectedPathValues() {
  const chosen = (state.state && state.state.probe && state.state.probe.chosen) || {};
  return {
    gameDir: chosen.gameDir || '',
    localModsDir: chosen.localModsDir || '',
    userDataDir: chosen.userDataDir || '',
    workshopDirs: Array.isArray(chosen.workshopDirs) ? chosen.workshopDirs : [],
  };
}

function currentManualFlags() {
  return Object.assign({}, (state.state && state.state.paths && state.state.paths.manual) || {}, state.pathManualDraft || {});
}

function renderSettingsPage() {
  const st = state.state;
  const p = Object.assign({}, st.paths || {}, state.pathDraft || {});
  const src = p.sources || {};
  const manual = currentManualFlags();
  const probe = st.probe || {};
  const detected = detectedPathValues();
  const candidatesFor = (list, inputId, append, currentValues) => {
    if (!list || !list.length) return '';
    const used = new Set((Array.isArray(currentValues) ? currentValues : [currentValues]).map(v => String(v || '').trim()).filter(Boolean));
    const anyVisible = list.some(c => !used.has(String(c.path || '').trim()));
    const items = list.map(c => {
      const hidden = used.has(String(c.path || '').trim());
      return `<a href="#" class="candidate-chip" data-fill="${esc(inputId)}" data-val="${esc(c.path)}"${append ? ' data-append="true"' : ''}${hidden ? ' hidden' : ''}><span class="candidate-path">${esc(c.path)}</span>${c.detail ? `<span class="candidate-detail">${esc(c.detail)}</span>` : ''}</a>`;
    }).join('');
    return `<div class="path-candidates" aria-label="探测候选"${anyVisible ? '' : ' hidden'}>${items}</div>`;
  };
  const hasDetected = key => key === 'workshopDirs' ? detected.workshopDirs.length > 0 : !!detected[key];
  const rowState = key => {
    if (manual[key]) return {label: '手动设置', cls: ''};
    if (key === 'workshopDirs') {
      const paths = (p.workshopDirs || []).filter(Boolean);
      return paths.length ? {label: '自动探测', cls: ''} : {label: '未配置', cls: 'warn'};
    }
    return st.paths[key] ? {label: '自动探测', cls: ''} : {label: '未找到', cls: 'warn'};
  };
  const metaRow = (key, sourceDetail) => {
    const isManual = !!manual[key];
    const hasAuto = hasDetected(key);
    const rs = rowState(key);
    const detail = sourceDetail || (isManual ? '手动填写' : '未探测');
    return `<div class="path-meta-row">
      <span class="tag ${rs.cls}" data-path-state>${rs.label}</span>
      <span class="path-source note" data-path-source>来源：${esc(detail)}${isManual ? '（手动填写，优先于探测）' : ''}</span>
      <button type="button" class="small path-revert" data-reset-path="${key}" ${isManual ? '' : 'hidden'} ${hasAuto ? '' : 'disabled'} title="${hasAuto ? '恢复为自动探测到的路径' : '当前没有可回退的自动探测路径'}">回退自动探测</button>
    </div>`;
  };
  const fld = (key, label, candidates) => `
    <div class="path-field" data-path-row="${key}">
      <label class="label path-label" for="path_${key}">${label}</label>
      <div class="path-control">
        <input type="text" id="path_${key}" spellcheck="false" autocomplete="off" value="${esc(p[key] || '')}">
        ${metaRow(key, src[key])}
        ${candidatesFor(candidates, 'path_' + key, false, p[key] || '')}
      </div>
    </div>`;
  const c = state.community || {};
  const priority = (st.ruleSourcePriority || ['user','native','community']).join(' > ');
  const firstRun = !st.firstRunDone;
  return `
    <div class="settings-shell">
    <div class="page-heading"><span class="eyebrow">${firstRun ? 'WELCOME TO RIMGO' : 'SETTINGS'}</span><h1>${firstRun ? '确认游戏路径' : '设置'}</h1><p class="muted">${firstRun ? '已自动寻找游戏和模组目录。确认后开始管理，不会在此步骤写入游戏配置。' : '路径以自动探测为主，只有结果不正确时才需要手动修正。'}</p></div>
    <div id="pathDraftNotice" class="unsaved ${state.pathFormDirty ? '' : 'hidden'}">路径输入尚未保存，切换页面会保留输入；刷新或关闭页面前请保存。保存到游戏不会保存路径。</div>
    ${!firstRun ? `<div class="settings-tabs" role="tablist" aria-label="设置分类">${[['paths','游戏与路径'],['rules','排序与规则'],['appearance','界面']].map(([key,label]) => `<button id="settingsTab-${key}" role="tab" data-settings-tab="${key}" aria-selected="${state.settingsTab === key}">${label}</button>`).join('')}</div>` : ''}
    <section ${!firstRun && state.settingsTab !== 'paths' ? 'hidden' : ''}>
    <div class="panel path-panel">
      <div class="panel-heading">
        <div>
          <h2>路径设置</h2>
          <p class="note">路径以自动探测为准，手动修改只覆盖对应项；这里不会改写 ModsConfig.xml。</p>
        </div>
        <div class="path-actions">
          ${firstRun ? '<button id="confirmFirstRunBtn" class="primary">确认路径设置并完成首次设置</button>' : ''}
          ${!firstRun ? '<button id="savePathsBtn" class="primary">保存路径</button>' : ''}
          <button id="reprobeBtn">重新探测</button>
        </div>
      </div>
      <div class="path-fields">
        ${fld('gameDir', '游戏目录', probe.gameDirs)}
        ${fld('localModsDir', '本地模组目录', probe.localModDirs)}
        ${fld('userDataDir', '用户数据目录', probe.userDataDirs)}
        <div class="path-field" data-path-row="workshopDirs">
          <label class="label path-label" for="path_workshopDirs">工坊目录</label>
          <div class="path-control">
            <textarea id="path_workshopDirs" rows="1" spellcheck="false" placeholder="每行一个工坊目录">${esc((p.workshopDirs || []).join('\n'))}</textarea>
            ${metaRow('workshopDirs', src.workshopDirs)}
            <div class="note">每行一个目录；清空后保存可停止扫描工坊目录。点击候选可追加。</div>
            ${candidatesFor(probe.workshopDirs, 'path_workshopDirs', true, p.workshopDirs || [])}
          </div>
        </div>
      </div>
      <div class="path-meta note">
        <span>游戏版本：${esc(p.gameVersion || '未知')}</span>
        <span>应用数据目录：<code class="path-text">${esc(st.dataDir || '')}</code></span>
      </div>
      ${state.state && state.state.notes && state.state.notes.length ? `<details class="probe-notes"><summary>探测提示（${state.state.notes.length}）</summary><div class="detail-body">${state.state.notes.map(n => `<div class="note">${esc(n)}</div>`).join('')}</div></details>` : ''}
    </div>
    </section>
    <section ${firstRun || state.settingsTab !== 'rules' ? 'hidden' : ''}>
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
    </section>
    <section ${firstRun || state.settingsTab !== 'appearance' ? 'hidden' : ''}>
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
    </section>
    </div>
  `;
}

function bindSettingsPage() {
  const syncCandidates = () => {
    $$('.candidate-chip').forEach(chip => {
      const input = document.getElementById(chip.dataset.fill);
      if (!input) return;
      const val = String(chip.dataset.val || '').trim();
      let used;
      if (chip.dataset.append) {
        used = input.value.split(/\r?\n/).map(item => item.trim()).filter(Boolean).includes(val);
      } else {
        used = input.value.trim() === val;
      }
      chip.hidden = used;
    });
    $$('.path-candidates').forEach(box => {
      box.hidden = !box.querySelector('.candidate-chip:not([hidden])');
    });
  };
  const autosizeWorkshop = () => {
    const el = $('#path_workshopDirs');
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = Math.min(Math.max(el.scrollHeight, 38), 160) + 'px';
  };
  const readPathDraft = () => ({
    gameDir: $('#path_gameDir').value,
    localModsDir: $('#path_localModsDir').value,
    userDataDir: $('#path_userDataDir').value,
    workshopDirs: $('#path_workshopDirs').value.split(/\r?\n/),
  });
  const syncPathRows = () => {
    const flags = currentManualFlags();
    const detected = detectedPathValues();
    const sources = (state.state && state.state.paths && state.state.paths.sources) || {};
    for (const key of ['gameDir', 'localModsDir', 'userDataDir', 'workshopDirs']) {
      const row = document.querySelector(`[data-path-row="${key}"]`);
      if (!row) continue;
      const input = row.querySelector('input, textarea');
      const isManual = !!flags[key];
      const autoAvailable = key === 'workshopDirs' ? detected.workshopDirs.length > 0 : !!detected[key];
      let label = '自动探测';
      let tagClass = '';
      if (isManual) {
        label = '手动设置';
      } else if (key === 'workshopDirs') {
        const hasValue = input && input.value.split(/\r?\n/).some(line => line.trim());
        if (!hasValue) { label = '未配置'; tagClass = 'warn'; }
      } else if (!input || !input.value.trim()) {
        label = '未找到';
        tagClass = 'warn';
      }
      const tag = row.querySelector('[data-path-state]');
      if (tag) {
        if (tag.textContent !== label) tag.textContent = label;
        tag.className = `tag${tagClass ? ' ' + tagClass : ''}`;
      }
      const source = row.querySelector('[data-path-source]');
      if (source) {
        const detail = sources[key] || (isManual ? '手动填写' : '未探测');
        const text = `来源：${detail}${isManual ? '（手动填写，优先于探测）' : ''}`;
        if (source.textContent !== text) source.textContent = text;
      }
      const btn = row.querySelector('[data-reset-path]');
      if (btn) {
        btn.hidden = !isManual;
        btn.disabled = !autoAvailable;
        btn.title = autoAvailable ? '恢复为自动探测到的路径' : '当前没有可回退的自动探测路径';
      }
    }
  };
  const syncPathState = () => {
    syncCandidates();
    autosizeWorkshop();
    syncPathRows();
  };
  const capturePaths = key => {
    state.pathDraft = readPathDraft();
    if (key) {
      const flags = currentManualFlags();
      flags[key] = true;
      state.pathManualDraft = flags;
    }
    state.pathFormDirty = true;
    $('#pathDraftNotice').classList.remove('hidden');
    syncPathState();
  };
  $$('[data-settings-tab]').forEach(btn => { btn.onclick = () => {
    state.settingsTab = btn.dataset.settingsTab;
    render();
  }; });
  const fieldIds = {gameDir: 'path_gameDir', localModsDir: 'path_localModsDir', userDataDir: 'path_userDataDir', workshopDirs: 'path_workshopDirs'};
  for (const [key, id] of Object.entries(fieldIds)) {
    const input = document.getElementById(id);
    if (input) input.oninput = () => capturePaths(key);
  }
  $$('[data-fill]').forEach(a => {
    a.onclick = (e) => {
      e.preventDefault();
      const input = document.getElementById(a.dataset.fill);
      if (input) {
        const key = a.dataset.fill === 'path_workshopDirs' ? 'workshopDirs' : a.dataset.fill.replace(/^path_/, '');
        input.value = a.dataset.append
          ? Array.from(new Set([...input.value.split(/\r?\n/).map(p => p.trim()).filter(Boolean), a.dataset.val])).join('\n')
          : a.dataset.val;
        capturePaths(key);
        input.focus();
      }
    };
  });
  $$('[data-reset-path]').forEach(btn => {
    btn.onclick = () => {
      const key = btn.dataset.resetPath;
      const detected = detectedPathValues();
      if (key === 'workshopDirs') {
        if (!detected.workshopDirs.length) return;
        $('#path_workshopDirs').value = detected.workshopDirs.join('\n');
      } else {
        if (!detected[key]) return;
        const input = document.getElementById(`path_${key}`);
        if (!input) return;
        input.value = detected[key];
      }
      const flags = currentManualFlags();
      flags[key] = false;
      state.pathManualDraft = flags;
      state.pathDraft = readPathDraft();
      state.pathFormDirty = true;
      $('#pathDraftNotice').classList.remove('hidden');
      syncPathState();
      const input = key === 'workshopDirs' ? $('#path_workshopDirs') : document.getElementById(`path_${key}`);
      if (input) input.focus();
    };
  });
  syncPathState();
  const pathSettings = () => {
    const flags = currentManualFlags();
    return {
      paths: {
        gameDir: $('#path_gameDir').value.trim(),
        localModsDir: $('#path_localModsDir').value.trim(),
        userDataDir: $('#path_userDataDir').value.trim(),
      },
      workshopDirs: Array.from(new Set($('#path_workshopDirs').value.split(/\r?\n/).map(p => p.trim()).filter(Boolean))),
      manual: {
        gameDir: !!flags.gameDir,
        localModsDir: !!flags.localModsDir,
        userDataDir: !!flags.userDataDir,
        workshopDirs: !!flags.workshopDirs,
      },
    };
  };
  const confirmBtn = $('#confirmFirstRunBtn');
  if (confirmBtn) confirmBtn.onclick = async () => {
    try {
      await api('/api/config/update', { method: 'POST', body: Object.assign(pathSettings(), { firstRunDone: true }) });
      state.pathFormDirty = false;
      state.pathDraft = null;
      state.pathManualDraft = null;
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
  const savePaths = $('#savePathsBtn');
  if (savePaths) savePaths.onclick = async () => {
    if (!await confirmDiscardDraft('保存路径会重新读取目标游戏配置，当前未保存的启用草稿会被替换。继续吗？')) return;
    try {
      await api('/api/config/update', { method: 'POST', body: pathSettings() });
      setDirty(false);
      state.pathFormDirty = false;
      state.pathDraft = null;
      state.pathManualDraft = null;
      await loadAll(); render(); toast('路径已保存并重新扫描', 'ok');
    } catch (e) { showError(e); }
  };
  $('#reprobeBtn').onclick = async () => {
    if (state.pathFormDirty && !await confirmOrCancel('重新探测会替换尚未保存的路径输入，继续吗？', {title: '路径尚未保存', confirmLabel: '重新探测'})) return;
    if (!await confirmDiscardDraft('重新探测可能切换自动选择的游戏路径，当前未保存的草稿会被替换。继续吗？')) return;
    try {
      await api('/api/probe/refresh', { method: 'POST', body: {} });
      setDirty(false);
      state.pathDraft = null; state.pathManualDraft = null; state.pathFormDirty = false;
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

function openDetail(id, path = '') {
  if (!state.selected || state.selected.id !== id || state.selected.path !== path) state.resetDetailScroll = true;
  state.selected = { id, path };
  setDetailOpen(true);
  refreshDetailPane();
}

// 只重绘详情面板，保留焦点与滚动；选择器与列表由调用方同步状态。
function refreshDetailPane() {
  const panel = $('#modDetail');
  if (!panel || !state.selected) return;
  const focused = document.activeElement;
  const focusID = focused && panel.contains(focused) && focused.id;
  const savedScroll = panel.scrollTop;
  if (state.resetDetailScroll) {
    state.scroll.detail = 0;
    state.resetDetailScroll = false;
  } else if (panel.getClientRects().length) {
    state.scroll.detail = savedScroll;
  }
  panel.innerHTML = renderDetailContent();
  bindDetail();
  guardAsyncActions(panel);
  bindTabKeys(panel);
  panel.scrollTop = state.scroll.detail || 0;
  const next = focusID && document.getElementById(focusID);
  if (next && next !== document.activeElement) next.focus({preventScroll: true});
}

function renderDetailContent() {
  const selected = state.selected;
  if (!selected) return '<div class="empty-state"><span class="eyebrow">模组详情</span><h2>选择一个模组</h2><p>查看描述、依赖、规则与相关问题。</p></div>';
  const { id, path } = selected;
  const n = normId(id);
  const m = path ? state.mods.find(item => item.path === path) : activeEntry(id);
  const rules = state.userRules[n] || {};
  const loadAfter = Object.keys(rules.loadAfter || {});
  const loadBefore = Object.keys(rules.loadBefore || {});
  const allIds = state.active.map(normId).filter(x => x !== n);
  const optionList = allIds.map(x => `<option value="${esc(x)}">${esc(activeDisplayName(x))}</option>`).join('');
  const deps = m ? (m.dependencies || []).map(d => {
    const alts = (d.alternativePackageIds || d.alternativeIDs || d.alternativeIds || []).join(' / ');
    return `<div>${esc(d.packageId || d.PackageID || '')}${alts ? '（替代：' + esc(alts) + '）' : ''}</div>`;
  }).join('') || '<span class="muted">无</span>' : '';
  const violations = state.diagnostics.filter(d => (d.mods || []).some(x => normId(x) === n));
  const activeIndex = state.active.findIndex(item => normId(item) === n);
  return `
    <div class="detail-heading"><div><span class="eyebrow">模组详情</span><h2>${esc(m ? (m.name || m.packageId) : id)}</h2></div><button class="small" id="closeDetail">收起</button></div>
    ${activeIndex >= 0 ? `<div class="actions-row detail-actions"><button id="detailUpBtn" class="small" ${activeIndex === 0 ? 'disabled' : ''}>上移</button><button id="detailDownBtn" class="small" ${activeIndex === state.active.length - 1 ? 'disabled' : ''}>下移</button><span class="note">第 ${activeIndex + 1} 位</span></div>` : ''}
    <div class="detail-tabs" role="tablist" aria-label="详情分类">
      ${[['overview','概览'],['rules','依赖与规则'],['issues','相关问题']].map(([key,label]) => `<button id="detailTab-${key}" role="tab" aria-controls="detailPanel-${key}" aria-selected="${state.detailTab === key}" data-detail-tab="${key}">${label}</button>`).join('')}
    </div>
    <section id="detailPanel-overview" role="tabpanel" aria-labelledby="detailTab-overview" ${state.detailTab !== 'overview' ? 'hidden' : ''}>
    ${m && m.previewPath ? `<div style="margin:8px 0"><img class="preview-thumb" alt="缩略图" src="/api/preview?packageId=${encodeURIComponent(id)}" onerror="this.closest('div').style.display='none'"></div>` : ''}
    ${m ? `
      <div class="detail-body">
        <div><span class="label">packageId：</span>${esc(m.packageId)} <button class="small" data-copy="${esc(m.packageId)}">复制</button> ${m.legacyId ? '<span class="tag">旧式 ID</span>' : ''} ${m.disabled ? '<span class="tag warn">物理禁用</span>' : ''}</div>
        <div><span class="label">作者：</span>${esc(m.author || '')}</div>
        <div><span class="label">来源：</span>${esc(sourceLabel(m))} · ${esc(m.path || '')} <button class="small" data-copy="${esc(m.path || '')}">复制路径</button></div>
        <div><span class="label">支持版本：</span>${m.hasSupportedVersions ? esc((m.supportedVersions || []).join(', ') || '无') : '未声明'}</div>
        <div><span class="label">1.7 内容：</span>${m.hasLoadFolders ? (m.has17Content ? 'LoadFolders.xml 含 1.7 条目' : 'LoadFolders.xml 不含 1.7 条目') : '无 LoadFolders.xml（视为通用）'}</div>
        <div><span class="label">依赖：</span>${deps}</div>
        <div><span class="label">顺序规则：</span>后置 ${esc((m.loadAfter || []).join(', ') || '无')}；前置 ${esc((m.loadBefore || []).join(', ') || '无')}；强制后置 ${esc((m.forceLoadAfter || []).join(', ') || '无')}；强制前置 ${esc((m.forceLoadBefore || []).join(', ') || '无')}</div>
        <div><span class="label">不兼容：</span>${esc((m.incompatibleWith || []).join(', ') || '无')}</div>
        ${m.unparseable ? `<div><span class="tag err">无法解析</span> ${esc(m.unparseableCause || '')}</div>` : ''}
        <div><span class="label">描述：</span><pre>${esc((m.description || '').slice(0, 1500))}</pre></div>
      </div>
    ` : `<div class="muted">启用列表里的这个 ID 找不到对应模组目录，会原样保留。</div>`}
    ${m && state.mods.filter(item => normId(item.packageId) === n).length > 1 ? `<details class="copy-details"><summary>存在多个副本</summary><p class="note">下列信息只供查看，加载副本按既定来源优先级解析。</p>${state.mods.filter(item => normId(item.packageId) === n).map(item => `<p class="note">${item.path === m.path ? '当前解析 · ' : ''}${esc(sourceLabel(item))} · ${item.unparseable ? '无法解析 · ' : ''}${esc(item.path)}</p>`).join('')}</details>` : ''}
    </section>
    <section id="detailPanel-rules" role="tabpanel" aria-labelledby="detailTab-rules" ${state.detailTab !== 'rules' ? 'hidden' : ''}>
    <h3>依赖</h3>${deps || '<span class="muted">无</span>'}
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
    <p class="note">规则修改立即保存到 RimGo；启用列表仍需“保存到游戏”。</p>
    </section>
    <section id="detailPanel-issues" role="tabpanel" aria-labelledby="detailTab-issues" ${state.detailTab !== 'issues' ? 'hidden' : ''}>
    <h3>相关诊断</h3>
    <div class="list">${renderDiagnosticCards(violations)}</div>
    </section>
  `;
}

function bindDetail() {
  if (!state.selected) return;
  const { id } = state.selected;
  const n = normId(id);
  const panel = $('#modDetail');
  bindDiagnosticActions(panel);
  for (const [selector, offset] of [['#detailUpBtn', -1], ['#detailDownBtn', 1]]) {
    const btn = $(selector, panel);
    if (btn) btn.onclick = () => {
      const index = state.active.findIndex(item => normId(item) === n);
      const next = index + offset;
      if (index < 0 || next < 0 || next >= state.active.length) return;
      [state.active[index], state.active[next]] = [state.active[next], state.active[index]];
      applyActiveOrderChange();
    };
  }
  $('#closeDetail').onclick = () => { setDetailOpen(false); $('#showDetailBtn').focus(); };
  $$('[data-detail-tab]', panel).forEach(btn => { btn.onclick = () => { state.detailTab = btn.dataset.detailTab; refreshDetailPane(); }; });
  $$('[data-copy]', panel).forEach(btn => { btn.onclick = async () => {
    try { await navigator.clipboard.writeText(btn.dataset.copy); toast('已复制', 'ok'); }
    catch { showError({ message: '无法复制，请手动选择文本复制' }); }
  }; });
  const saveUserRule = async (obj) => {
    try {
      await api('/api/rules/user', { method: 'PUT', body: { modId: n, fragment: obj } });
      const resp = await api('/api/rules/user');
      state.userRules = resp.rules || {};
      await loadAll();
      await refreshDiagnostics();
      render();
      toast('用户规则已保存', 'ok');
    } catch (e) { showError(e); }
  };
  const currentObj = () => normalizedRuleObj(state.userRules[n]);
  $('#addRuleBtn').onclick = async () => {
    const type = $('#ruleType').value;
    const target = $('#ruleTarget').value;
    if (!target) return;
    const obj = currentObj();
    obj[type][target] = { comment: '' };
    await saveUserRule(obj);
  };
  $('#topRuleBtn').onclick = async () => { const obj = currentObj(); obj.loadTop = { value: true, comment: '' }; obj.loadBottom = { value: false, comment: '' }; await saveUserRule(obj); };
  $('#bottomRuleBtn').onclick = async () => { const obj = currentObj(); obj.loadBottom = { value: true, comment: '' }; obj.loadTop = { value: false, comment: '' }; await saveUserRule(obj); };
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
        await loadAll();
        await refreshDiagnostics();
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
      render();
    } catch (e) { showError(e); }
  };
}

// ---------- 排序预览与保存 ----------

function openSortPreview(res) {
  if (activeModal) return;
  const names = res.names || {};
  const before = res.before || [];
  const after = res.after || [];
  const beforeIndex = new Map(before.map((id, index) => [normId(id), index]));
  let movedCount = 0;
  const rows = after.map((id, index) => {
    const old = beforeIndex.get(normId(id));
    const moved = old !== index;
    if (moved) movedCount++;
    return `<div class="row sort-row" data-changed="${moved}">
      <span class="sort-position">${old === undefined ? '新增' : old + 1} <span aria-hidden="true">→</span> ${index + 1}</span>
      <div class="grow"><strong>${esc(names[id] || activeDisplayName(id))}</strong><div class="note">${esc(id)}</div></div>
      <span class="tag ${moved ? 'ok' : ''}">${moved ? '位置变化' : '未变化'}</span>
    </div>`;
  }).join('');
  const cycles = (res.cycles || []).map(c => `<div class="card sev-error"><strong>约束冲突</strong><p class="note">${esc((c.path || []).join(' → '))}</p><p class="note">被放弃的规则：${esc(c.chosen.from)} → ${esc(c.chosen.to)}（${esc(c.chosen.source)}:${esc(c.chosen.kind)}）</p></div>`).join('');
  const modal = document.createElement('div');
  modal.className = 'modal-backdrop';
  modal.innerHTML = `<div class="modal sort-modal" role="dialog" aria-modal="true" aria-labelledby="sortTitle">
    <div><span class="eyebrow">SORT PREVIEW</span><h3 id="sortTitle">推荐顺序预览</h3><p class="muted" id="sortSummary">共 ${after.length} 项 · ${movedCount} 项位置变化 · ${(res.cycles || []).length} 处约束冲突</p><p class="note">仅替换当前草稿，不会立即写入游戏，也不会修复缺失文件。</p></div>
    <label class="form-row"><input type="checkbox" id="sortChangesOnly" ${movedCount ? 'checked' : ''}> 只看位置变化</label>
    <div class="sort-content">${cycles}<div class="sort-table-heading"><span>旧位置 → 新位置</span><span>模组</span></div><div class="list" id="sortList">${rows}</div><div id="sortEmpty" class="empty-state hidden">没有位置变化。</div></div>
    <div class="actions"><button id="cancelSort">取消</button><button id="confirmSort" class="primary">应用到草稿</button></div>
  </div>`;
  let release;
  const closeSort = () => release();
  release = mountModal(modal, closeSort, '#cancelSort');
  const filter = () => {
    const onlyChanges = $('#sortChangesOnly', modal).checked;
    $$('#sortList .row', modal).forEach(row => { row.hidden = onlyChanges && row.dataset.changed === 'false'; });
    $('#sortEmpty', modal).classList.toggle('hidden', !onlyChanges || movedCount > 0);
  };
  $('#sortChangesOnly', modal).onchange = filter;
  filter();
  $('#cancelSort', modal).onclick = closeSort;
  $('#confirmSort', modal).onclick = () => {
    state.active = after.slice();
    setDirty(true);
    closeSort();
    state.page = 'mods';
    render();
    toast('已替换草稿，尚未写入 ModsConfig.xml', 'ok');
  };
}

async function saveActive() {
  // confirmState 累积用户已经确认过的项目；后端每次只返回当前阻塞的原因。
  const confirmState = {};
  const activeMods = state.active.slice();
  for (let attempt = 0; attempt < 6; attempt++) {
    try {
      const resp = await api('/api/save', { method: 'POST', body: Object.assign({ activeMods }, confirmState) });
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
  const message = e && (e.message || e.code) || String(e);
  $('#errorTitle').textContent = message;
  $('#errorDetail').textContent = e && e.detail || '';
  $('#errorPanel').classList.remove('hidden');
  toast(message, 'error');
}

// ---------- 启动 ----------

async function init() {
  $('#saveBtn').onclick = saveActive;
  $('#dismissErrorBtn').onclick = () => $('#errorPanel').classList.add('hidden');
  window.addEventListener('beforeunload', event => {
    if (state.dirty || state.pathFormDirty || state.busy) { event.preventDefault(); event.returnValue = ''; }
  });
  document.addEventListener('keydown', event => {
    if (!$('#app')) return;
    if (event.key === 'Escape' && !activeModal && !state.busy && state.page === 'mods') {
      if (state.detailOpen && window.matchMedia('(max-width: 1200px)').matches) {
        setDetailOpen(false);
        $('#showDetailBtn').focus();
      }
      const target = event.target;
      const inField = target && target.closest && target.closest('input, textarea, select, [contenteditable="true"]');
      if (!inField) clearWorkspaceSelection();
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a' && state.page === 'mods' && !activeModal && !state.busy) {
      const target = event.target;
      const inField = target && target.closest && target.closest('input, textarea, select, [contenteditable="true"]');
      if (!inField) {
        event.preventDefault();
        selectAllContextList(target);
      }
    }
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
      event.preventDefault();
      if (!activeModal && !state.busy && state.state) withBusy('保存到游戏', saveActive);
    }
  });
  $('.brand').onclick = (event) => { event.preventDefault(); state.page = 'mods'; render(); };
  document.querySelectorAll('#nav button').forEach(btn => {
    btn.onclick = () => {
      state.page = btn.dataset.page;
      render();
    };
  });
  $('#quitBtn').onclick = async () => {
    const okQuit = await confirmOrCancel('退出 RimGo？正在运行的服务会停止，未保存的草稿和路径输入会丢失。', { title: '退出程序', confirmLabel: '退出', danger: true });
    if (!okQuit) return;
    await api('/api/quit', { method: 'POST', body: {} });
    state.dirty = false;
    state.pathFormDirty = false;
    document.body.innerHTML = '<div style="padding:40px;text-align:center">RimGo 已退出，可以关闭此页面。</div>';
  };
  guardAsyncActions($('#app'));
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
