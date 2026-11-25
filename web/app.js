(function () {
  'use strict';

  var el = function (id) { return document.getElementById(id); };

  var cache = null;      // 最近一次 state
  var busy = false;
  var toastTimer = null;

  // 事件回调必须在页面一加载就挂上，早于任何后台推送。
  window.__goswitchEvent = onEvent;

  // ---------- 与 Go 后端通信 ----------
  async function call(method, params) {
    if (!window.goswitchCall) {
      throw new Error('界面与后台尚未连通，请关闭后重新打开程序');
    }
    var raw = await window.goswitchCall(JSON.stringify({ method: method, params: params || {} }));
    var res = JSON.parse(raw);
    if (!res.ok) { throw new Error(res.error || '未知错误'); }
    return res.data;
  }

  // ---------- 小工具 ----------
  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  function toast(msg, kind) {
    var box = el('toast');
    box.textContent = msg;
    box.className = 'toast' + (kind ? ' ' + kind : '');
    if (toastTimer) { clearTimeout(toastTimer); }
    toastTimer = setTimeout(function () { box.className = 'toast hidden'; }, 4200);
  }

  function hint(text) { el('listHint').textContent = text || ''; }

  // ---------- 渲染 ----------
  function render() {
    if (!cache) { return; }

    el('rootLabel').textContent = cache.root;
    el('rootInput').value = cache.root;

    var modeBadge = el('modeBadge');
    modeBadge.textContent = cache.modeLabel;
    modeBadge.className = 'badge' + (cache.mode === 'link' ? ' accent' : ' warn');
    modeBadge.title = cache.mode === 'link'
      ? '版本根目录可写，通过 current 联接切换'
      : '版本根目录只读，PATH 直接指向版本目录';

    var permBadge = el('permBadge');
    permBadge.textContent = cache.elevated ? '管理员权限' : '普通权限';
    permBadge.className = 'badge' + (cache.elevated ? ' accent' : '');

    // 当前版本卡片
    var currentItem = (cache.items || []).filter(function (i) { return i.current; })[0];
    el('currentVersion').textContent = currentItem ? currentItem.id : '未设置';
    el('currentSource').textContent = currentItem ? (cache.currentSource || '已生效') : '尚未指向任何版本';
    el('currentGoVersion').textContent = currentItem ? currentItem.version : '';
    el('btnOpenCurrent').disabled = !currentItem;

    // 列表
    var list = el('list');
    var items = cache.items || [];

    if (!items.length) {
      list.innerHTML = '';
      list.classList.add('hidden');
      var empty = el('emptyState');
      empty.classList.remove('hidden');
      empty.innerHTML = '<strong>没有发现任何 Go 版本</strong><span>' +
        esc(cache.rootError || '请确认版本根目录下存在形如 go1.27.4 的文件夹，且每个文件夹里都有 bin\\go.exe') + '</span>';
      return;
    }

    list.classList.remove('hidden');
    el('emptyState').classList.add('hidden');

    list.innerHTML = items.map(function (it) {
      var rowClass = 'row' + (it.current ? ' is-current' : '') + (it.healthy ? '' : ' is-broken');

      var stateClass = 'row-state' + (it.healthy ? ' ok' : ' bad');
      var stateText = it.current ? '正在使用' : (it.healthy ? '可用' : it.reason);

      var actions = '<button class="btn ghost small" data-act="open" data-id="' + esc(it.id) + '">打开目录</button>';
      if (it.current) {
        actions += '<button class="btn ghost small" disabled>当前版本</button>';
      } else if (!it.healthy) {
        actions += '<button class="btn ghost small" disabled>不可用</button>';
      } else {
        actions += '<button class="btn primary small" data-act="switch" data-id="' + esc(it.id) + '"' +
          (busy ? ' disabled' : '') + '>切换到这个版本</button>';
      }

      return '<div class="' + rowClass + '">' +
        '<div class="row-id"><span class="dot' + (it.healthy ? '' : ' broken') + '"></span>' + esc(it.id) + '</div>' +
        '<div class="row-arch">' + esc(it.arch) + '</div>' +
        '<div class="' + stateClass + '">' + esc(stateText) + '</div>' +
        '<div class="row-actions">' + actions + '</div>' +
        '</div>';
    }).join('');

    el('btnApplyMachine').disabled = busy || !currentItem;
  }

  // ---------- 数据加载 ----------
  async function refresh() {
    try {
      cache = await call('state');
      render();
      if (cache.warnings && cache.warnings.length) {
        hint(cache.warnings[0]);
      } else if (!busy) {
        hint('');
      }
    } catch (e) {
      cache = null;
      el('currentVersion').textContent = '读取失败';
      el('listHint').textContent = e.message;
      toast(e.message, 'error');
    }
  }

  // ---------- 事件 ----------
  function onEvent(evt) {
    if (!evt || !evt.type) { return; }

    if (evt.type === 'step') {
      var step = evt.step || {};
      hint(step.title + '：' + step.detail);
      return;
    }

    if (evt.type === 'done') {
      busy = false;
      if (evt.ok) {
        toast(evt.message || '已完成', 'ok');
      } else {
        toast(evt.error || '操作失败', 'error');
      }
      refresh();
    }
  }

  // ---------- 操作 ----------
  async function doSwitch(id) {
    if (busy) { return; }
    busy = true;
    render();
    hint('正在切换到 ' + id + ' …');
    try {
      await call('switch', { id: id });
    } catch (e) {
      busy = false;
      render();
      toast(e.message, 'error');
    }
  }

  async function doOpen(id) {
    try {
      await call('openFolder', { id: id });
    } catch (e) {
      toast(e.message, 'error');
    }
  }

  async function doApplyMachine() {
    if (busy) { return; }
    busy = true;
    render();
    hint('正在请求管理员权限…');
    try {
      var r = await call('applyMachine', {});
      toast(r.message || '系统级已更新', 'ok');
    } catch (e) {
      toast(e.message, 'error');
    } finally {
      busy = false;
      refresh();
    }
  }

  async function doSaveRoot() {
    var v = el('rootInput').value.trim();
    if (!v) { toast('版本根目录不能为空', 'error'); return; }
    busy = true;
    hint('正在校验新目录…');
    try {
      await call('setRoot', { root: v });
      toast('已切换版本根目录');
    } catch (e) {
      toast(e.message, 'error');
    } finally {
      busy = false;
      refresh();
    }
  }

  // ---------- 绑定 ----------
  el('list').addEventListener('click', function (e) {
    var btn = e.target.closest('button[data-act]');
    if (!btn || btn.disabled) { return; }
    var id = btn.getAttribute('data-id');
    if (btn.getAttribute('data-act') === 'switch') { doSwitch(id); } else { doOpen(id); }
  });

  el('btnRefresh').addEventListener('click', function () { hint('正在扫描…'); refresh(); });

  el('btnOpenCurrent').addEventListener('click', function () {
    call('openCurrent').catch(function (e) { toast(e.message, 'error'); });
  });

  el('btnApplyMachine').addEventListener('click', doApplyMachine);
  el('btnSaveRoot').addEventListener('click', doSaveRoot);

  el('rootInput').addEventListener('keydown', function (e) {
    if (e.key === 'Enter') { doSaveRoot(); }
  });

  document.addEventListener('keydown', function (e) {
    if (e.key === 'F5') { e.preventDefault(); refresh(); }
  });

  // 首屏：先给出占位，再拉数据
  el('currentVersion').textContent = '读取中…';
  refresh();
})();
