'use strict';
let activeModal = null;

// 所有页面内模态共用焦点约束、背景 inert、Esc/背景取消和焦点恢复。
function mountModal(backdrop, onCancel, initialFocus) {
  if (activeModal) return null;
  const opener = document.activeElement;
  const openerID = opener && opener.id || state.busyFocusID;
  activeModal = backdrop;
  document.body.appendChild(backdrop);
  $('#app').inert = true;
  const focusable = () => $$('button, a[href], input, select, textarea, [tabindex="0"]', backdrop)
    .filter(el => !el.disabled && el.getClientRects().length);
  const onKey = event => {
    if (event.key === 'Escape') {
      event.preventDefault(); event.stopImmediatePropagation(); onCancel();
    } else if (event.key === 'Tab') {
      const items = focusable();
      const index = items.indexOf(document.activeElement);
      if (!items.length) { event.preventDefault(); return; }
      if (event.shiftKey && index <= 0) { event.preventDefault(); items.at(-1).focus(); }
      else if (!event.shiftKey && (index === items.length - 1 || index < 0)) { event.preventDefault(); items[0].focus(); }
    }
  };
  const onFocus = event => {
    if (!backdrop.contains(event.target)) (backdrop.querySelector(initialFocus) || focusable()[0]).focus();
  };
  document.addEventListener('keydown', onKey, true);
  document.addEventListener('focusin', onFocus);
  backdrop.onclick = event => { if (event.target === backdrop) onCancel(); };
  (backdrop.querySelector(initialFocus) || focusable()[0]).focus();
  return () => {
    document.removeEventListener('keydown', onKey, true);
    document.removeEventListener('focusin', onFocus);
    activeModal = null;
    backdrop.remove();
    $('#app').inert = false;
    const target = opener && opener.isConnected ? opener : openerID && document.getElementById(openerID);
    if (target && !target.disabled) target.focus({preventScroll: true});
  };
}

function confirmDialog(message, opts = {}) {
  if (activeModal) return Promise.resolve(false);
  return new Promise(resolve => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `<div class="modal" role="dialog" aria-modal="true" aria-labelledby="confirmTitle" aria-describedby="confirmMessage">
      <h3 id="confirmTitle">${esc(opts.title || '请确认')}</h3>
      <div id="confirmMessage" class="confirm-message">${esc(message).replace(/\n/g, '<br>')}</div>
      <div class="actions"><button id="confirmCancel">${esc(opts.cancelLabel || '取消')}</button><button id="confirmOk" class="${opts.danger ? 'danger' : 'primary'}">${esc(opts.confirmLabel || '继续')}</button></div>
    </div>`;
    let release;
    const close = result => { release(); resolve(result); };
    release = mountModal(backdrop, () => close(false), '#confirmCancel');
    $('#confirmCancel', backdrop).onclick = () => close(false);
    $('#confirmOk', backdrop).onclick = () => close(true);
  });
}

async function confirmOrCancel(message, opts = {}) { return confirmDialog(message, opts); }

function nameDialog(title, value) {
  if (activeModal) return Promise.resolve(null);
  return new Promise(resolve => {
    const backdrop = document.createElement('div');
    backdrop.className = 'modal-backdrop';
    backdrop.innerHTML = `<form class="modal" role="dialog" aria-modal="true" aria-labelledby="nameTitle">
      <h3 id="nameTitle">${esc(title)}</h3><label for="nameInput">方案名称</label><input id="nameInput" type="text" required value="${esc(value)}" autocomplete="off">
      <p id="nameError" class="field-error hidden" role="alert">请输入非空名称。</p>
      <div class="actions"><button type="button" id="nameCancel">取消</button><button type="submit" id="nameOk" class="primary">保存方案</button></div>
    </form>`;
    let release;
    const close = result => { release(); resolve(result); };
    release = mountModal(backdrop, () => close(null), '#nameInput');
    $('#nameInput', backdrop).select();
    $('#nameCancel', backdrop).onclick = () => close(null);
    $('form', backdrop).onsubmit = event => {
      event.preventDefault();
      const name = $('#nameInput', backdrop).value.trim();
      if (!name) { $('#nameError', backdrop).classList.remove('hidden'); return; }
      close(name);
    };
  });
}

async function withBusy(label, action) {
  if (state.busy || activeModal) return;
  const opener = document.activeElement;
  const openerID = opener && opener.id;
  state.busy = true;
  state.busyLabel = label;
  state.busyFocusID = openerID;
  updateShell();
  try { return await action(); }
  catch (e) { showError(e); }
  finally {
    state.busy = false;
    state.busyLabel = '';
    state.busyFocusID = '';
    updateShell();
    if (!activeModal) {
      const target = opener && opener.isConnected ? opener : openerID && document.getElementById(openerID);
      if (target && !target.disabled) target.focus({preventScroll: true});
    }
  }
}

// 页面重绘后只包装异步动作；搜索、选中和草稿诊断不锁定整个页面。
function guardAsyncActions(root) {
  $$('button, input, select', root).forEach(el => {
    for (const key of ['onclick', 'onchange']) {
      const action = el[key];
      if (action && action.constructor.name === 'AsyncFunction') {
        if (!el.id) {
          const entry = Object.entries(el.dataset)[0];
          if (entry) el.id = `action-${entry[0]}-${encodeURIComponent(entry[1])}`;
        }
        el[key] = event => withBusy(el.textContent.trim() || el.getAttribute('aria-label') || '正在处理', () => action.call(el, event));
      }
    }
  });
}

function bindTabKeys(root) {
  $$('[role=tablist]', root).forEach(list => {
    const tabs = $$('[role=tab]', list);
    tabs.forEach(tab => { tab.tabIndex = tab.getAttribute('aria-selected') === 'true' ? 0 : -1; });
    list.onkeydown = event => {
      const index = tabs.indexOf(event.target);
      if (index < 0) return;
      const positions = {ArrowLeft: (index + tabs.length - 1) % tabs.length, ArrowRight: (index + 1) % tabs.length, Home: 0, End: tabs.length - 1};
      if (!(event.key in positions)) return;
      event.preventDefault();
      const tab = tabs[positions[event.key]];
      tab.focus({preventScroll: true}); tab.click();
    };
  });
}

async function confirmDiscardDraft(message) {
  return !state.dirty || confirmOrCancel(message, {title: '替换未保存的草稿', confirmLabel: '替换草稿', danger: true});
}
