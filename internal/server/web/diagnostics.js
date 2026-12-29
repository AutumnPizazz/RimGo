'use strict';
function diagBackground(d) {
  return d.severity === 'error' ? 'sev-error' : d.severity === 'warning' ? 'sev-warning' : 'sev-info';
}

function diagnosticCounts() {
  const counts = {error: 0, warning: 0, info: 0};
  for (const d of state.diagnostics) counts[d.severity in counts ? d.severity : 'info']++;
  return counts;
}

function matchesProblem(id, ctx) {
  if (state.activeProblem === 'ALL') return true;
  if (state.activeProblem === 'missing') return !activeEntry(id);
  const key = normId(id);
  if (ctx) {
    const entry = ctx.diagByMod.get(key);
    if (!entry) return false;
    if (state.activeProblem === 'error') return entry.errors > 0;
    if (state.activeProblem === 'warning') return entry.warnings > 0;
  }
  return state.diagnostics.some(d => d.severity === state.activeProblem && (d.mods || []).some(item => normId(item) === key));
}

function renderDiagnosticCards(items) {
  const positions = new Map();
  for (let i = 0; i < state.diagnostics.length; i++) positions.set(state.diagnostics[i], i);
  return items.map(d => {
    const id = (d.mods || [])[0] || '';
    const index = positions.has(d) ? positions.get(d) : -1;
    return `<article class="card diagnostic-card ${diagBackground(d)}">
      <div class="diagnostic-heading"><strong>${esc(d.message)}</strong>${id ? `<button class="small" data-jump="${esc(id)}">定位模组</button>` : ''}</div>
      <div class="diagnostic-mods">${(d.mods || []).map(mod => `<button class="link-button" data-jump="${esc(mod)}">${esc(activeDisplayName(mod))}</button>`).join('<span class="muted"> · </span>')}</div>
      ${d.suggestion ? `<p class="note">建议：${esc(d.suggestion)}</p>` : ''}
      ${(d.suggestMods || []).some(id => { const entry = activeEntry(id); return !(entry && entry.disabled); }) ? `<button class="small" data-quickfix="${index}">${esc(d.suggestion || '启用缺失依赖')}</button>` : ''}
      <details class="technical-detail"><summary>技术详情</summary><code>${esc(d.code)}</code>${d.detail ? `<p class="note">${esc(d.detail)}</p>` : ''}${d.source ? `<p class="note">来源：${esc(d.source)}</p>` : ''}<p class="note">${esc((d.mods || []).join(', '))}</p></details>
    </article>`;
  }).join('') || '<div class="empty-state">没有此类问题。<p class="note">诊断基于当前草稿；没有发现问题不代表所有模组组合都经过游戏验证。</p></div>';
}

function renderIssuePanel() {
  const counts = diagnosticCounts();
  const items = state.diagnostics.filter(d => state.issueSeverity === 'all' || d.severity === state.issueSeverity);
  const cards = state.issuesOpen ? renderDiagnosticCards(items) : '';
  return `<div class="issue-bar">
    <button id="issueToggle" class="small" aria-expanded="${state.issuesOpen}" aria-controls="issueDrawer">${state.issuesOpen ? '收起问题' : '查看问题'}</button>
    <button id="issueErrors" class="small issue-error">错误 ${counts.error}</button>
    <button id="issueWarnings" class="small issue-warning">警告 ${counts.warning}</button>
    <button id="issueInfo" class="small">提示 ${counts.info}</button>
    <span class="note grow">${state.diagnosticsLoading ? '正在更新草稿诊断…' : '诊断基于当前启用草稿'}</span><button id="fullDiagnosticsBtn" class="small">完整诊断</button>
  </div>
  ${renderDiagnosticsWarning()}
  <section id="issueDrawer" class="issue-drawer" aria-label="当前草稿问题" ${state.issuesOpen ? '' : 'hidden'}>
    <div class="issue-filters"><label for="issueSeverity">显示级别</label><select id="issueSeverity">${[['all','全部'],['error','错误'],['warning','警告'],['info','提示']].map(([value,label]) => `<option value="${value}" ${state.issueSeverity === value ? 'selected' : ''}>${label}</option>`).join('')}</select></div>
    <div class="list">${cards}</div>
  </section>`;
}

function updateIssuePanel() {
  const panel = $('#issuePanel');
  if (!panel) return;
  const scroll = $('#issueDrawer') && $('#issueDrawer').scrollTop;
  const focusID = document.activeElement && document.activeElement.id;
  panel.innerHTML = renderIssuePanel();
  bindIssuePanel();
  $('#issueDrawer').scrollTop = scroll || 0;
  const next = focusID && document.getElementById(focusID);
  if (next) next.focus({preventScroll: true});
}

function bindIssuePanel() {
  bindDiagnosticsRetry($('#issuePanel'));
  $('#issueToggle').onclick = () => { state.issuesOpen = !state.issuesOpen; updateIssuePanel(); };
  for (const [id, severity] of [['issueErrors','error'],['issueWarnings','warning'],['issueInfo','info']]) {
    document.getElementById(id).onclick = () => { state.issuesOpen = true; state.issueSeverity = severity; updateIssuePanel(); };
  }
  $('#issueSeverity').onchange = e => { state.issueSeverity = e.target.value; updateIssuePanel(); };
  $('#fullDiagnosticsBtn').onclick = () => { state.page = 'diagnostics'; render(); };
  bindDiagnosticActions($('#issuePanel'));
  guardAsyncActions($('#issuePanel'));
}

function renderDiagnosticsPage() {
  const counts = diagnosticCounts();
  let html = '<div class="page-heading"><span class="eyebrow">DIAGNOSTICS</span><h1>诊断</h1><p class="muted">先处理错误，再确认警告。定位模组不会静默清除你的筛选条件。</p></div>';
  html += renderDiagnosticsWarning();
  for (const [severity,label] of [['error','错误'],['warning','警告'],['info','提示']]) {
    html += `<h2>${label} <span class="tag">${counts[severity]}</span></h2><div class="list">${renderDiagnosticCards(state.diagnostics.filter(d => d.severity === severity))}</div>`;
  }
  return html;
}

function bindDiagnosticsPage() { bindDiagnosticActions($('#view')); bindDiagnosticsRetry($('#view')); }

function renderDiagnosticsWarning() {
  return state.diagnosticsError ? '<div class="unsaved" role="status">草稿诊断更新失败，当前显示上次结果。<button id="diagRetryBtn" class="small">重试诊断</button></div>' : '';
}

function bindDiagnosticsRetry(root) {
  const retry = $('#diagRetryBtn', root);
  if (retry) retry.onclick = refreshDiagnostics;
}

function bindDiagnosticActions(root) {
  $$('[data-jump]', root).forEach(btn => { btn.onclick = () => locateMod(btn.dataset.jump); });
  $$('[data-quickfix]', root).forEach(btn => { btn.onclick = async () => {
    const d = state.diagnostics[Number(btn.dataset.quickfix)];
    if (!d) return;
    const mods = (d.suggestMods || []).filter(id => {
      if (state.active.some(item => normId(item) === normId(id))) return false;
      const entry = activeEntry(id);
      return !(entry && entry.disabled);
    });
    if (!mods.length) return;
    if (!await confirmOrCancel('将以下模组加入启用草稿：\n' + mods.map(activeDisplayName).join('\n'), {title: '启用缺失依赖', confirmLabel: '加入草稿'})) return;
    state.active.push(...mods);
    setDirty(true);
    state.page = 'mods';
    render();
    toast('已加入启用草稿，尚未保存', 'ok');
  }; });
}

function locateMod(id, clearFilters = false) {
  const raw = state.active.find(item => normId(item) === normId(id));
  const mod = activeEntry(raw || id);
  if (clearFilters) {
    if (raw) { state.filter = ''; state.sourceFilter = 'ALL'; state.activeProblem = 'ALL'; }
    else { state.libraryFilter = ''; state.librarySource = 'ALL'; }
  }
  const hidden = raw
    ? !matchesMod(mod, raw, state.filter, state.sourceFilter) || !matchesProblem(raw)
    : !!mod && !matchesMod(mod, id, state.libraryFilter, state.librarySource);
  state.locate = {id: raw || id, hidden, absent: !raw && !mod};
  state.workspaceTab = raw ? 'active' : 'library';
  if (raw) {
    state.activeSelection = [raw];
    state.librarySelection = [];
    state.selectionAnchor = {list: 'active', id: raw};
  } else if (mod) {
    state.librarySelection = [mod.packageId];
    state.activeSelection = [];
    state.selectionAnchor = {list: 'library', id: mod.packageId};
  } else {
    state.librarySelection = [];
    state.activeSelection = [];
    state.selectionAnchor = null;
  }
  state.selected = {id: raw || id, path: ''};
  state.resetDetailScroll = true;
  state.detailOpen = true;
  state.detailTab = 'issues';
  state.page = 'mods';
  render();
  const row = $$(raw ? '#activeList .mod-row' : '#libraryList .mod-row').find(item => normId(item.dataset.id) === normId(id));
  if (row) {
    row.scrollIntoView({block: 'nearest'});
    $('.mod-select', row).focus({preventScroll: true});
  }
}

function renderLocateNotice() {
  if (!state.locate) return '';
  const {id, hidden, absent} = state.locate;
  return `<div id="locateNotice" class="locate-notice" role="status"><span>${esc(activeDisplayName(id))}：${absent ? '当前草稿和已安装列表中均无此模组，请查看详情。' : hidden ? '目标被筛选条件隐藏。' : '已定位并选中，可在详情中查看问题。'}</span>${hidden ? '<button id="clearLocateBtn" class="small">清除相关筛选并定位</button>' : ''}<button id="dismissLocateBtn" class="small">关闭提示</button></div>`;
}
