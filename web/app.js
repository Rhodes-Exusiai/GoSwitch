(function () {
  'use strict';

  var el = function (id) { return document.getElementById(id); };

  var cache = null;        // 最近一次 state
  var busy = false;
  var toastTimer = null;
  var bubbleTimer = null;
  var bubbleOverride = '';

  // 壁纸实时预览状态（拖动期间完全本地渲染，不经过 Go，保证零延迟）
  var wpKey = '';          // 已渲染的壁纸标识（mode|path|image 长度）
  var isSliding = false;
  var sliderDirty = false;
  var saveTimer = null;
  var saveChain = Promise.resolve();
  var thumbMap = {};       // path -> dataURL
  var pickingWp = false;

  window.__goswitchEvent = onEvent;

  async function call(method, params) {
    if (!window.goswitchCall) {
      throw new Error('界面与后台尚未连通，请关闭后重新打开程序');
    }
    var raw = await window.goswitchCall(JSON.stringify({ method: method, params: params || {} }));
    var res = JSON.parse(raw);
    if (!res.ok) { throw new Error(res.error || '未知错误'); }
    return res.data;
  }

  function esc(s) {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  function toast(msg, kind) {
    var box = el('toast');
    box.textContent = msg;
    box.className = 'toast' + (kind ? ' ' + kind : '');
    box.title = msg;
    if (toastTimer) { clearTimeout(toastTimer); }
    toastTimer = setTimeout(function () { box.className = 'toast hidden'; }, 3600);
  }

  function hint(text) {
    var h = el('listHint');
    h.textContent = text || '';
    h.title = text || '';
  }

  function setBubble(text, stickyMs) {
    bubbleOverride = text || '';
    el('bubble').textContent = bubbleOverride || defaultBubble();
    if (bubbleTimer) { clearTimeout(bubbleTimer); }
    if (stickyMs) {
      bubbleTimer = setTimeout(function () {
        bubbleOverride = '';
        el('bubble').textContent = defaultBubble();
      }, stickyMs);
    }
  }

  function defaultBubble() {
    if (!cache) { return '正在读取版本…'; }
    var cur = (cache.items || []).filter(function (i) { return i.current; })[0];
    return cur ? ('正在使用 ' + cur.id) : '尚未选定 Go 版本';
  }

  // ---------- 壁纸渲染与滑块 ----------
  function setRangeFill(input) {
    input.style.setProperty('--p', input.value + '%');
  }

  function applyFx(fog, blur) {
    var wpLayer = el('wpLayer');
    var wpFog = el('wpFog');
    var radius = (Math.max(0, Math.min(100, blur)) / 100) * 28; // 0–28px，与参考实现一致
    wpLayer.style.filter = radius > 0.05 ? 'blur(' + radius.toFixed(1) + 'px)' : 'none';
    wpFog.style.backgroundColor = 'rgba(248, 250, 253, ' + (Math.max(0, Math.min(100, fog)) / 100).toFixed(3) + ')';
  }

  function syncSlidersUI(fog, blur) {
    var f = el('sliderFog');
    var b = el('sliderBlur');
    f.value = fog;
    b.value = blur;
    el('valFog').textContent = fog + '%';
    el('valBlur').textContent = blur + '%';
    setRangeFill(f);
    setRangeFill(b);
  }

  function applyWallpaper(wp, fromRefresh) {
    if (!wp) { return; }

    var layer = el('wpLayer');
    var fogLayer = el('wpFog');

    if (wp.mode === 'pure') {
      layer.style.backgroundImage = 'none';
      layer.style.filter = 'none';
      layer.style.display = 'none';
      fogLayer.style.display = 'none';
    } else {
      layer.style.display = '';
      fogLayer.style.display = '';
      if (wp.image) {
        layer.style.backgroundImage = 'url("' + wp.image + '")';
      }
    }

    var key = wp.mode + '|' + wp.path + '|' + (wp.image || '').length;
    if (key !== wpKey) {
      wpKey = key;
      renderWpList(wp);
      renderWpThumbs(wp);
    }

    // 正在拖动或还有待保存的滑块修改时，不被后台回读覆盖滑块位置
    if (!isSliding && !sliderDirty) {
      syncSlidersUI(wp.fog, wp.blur);
      applyFx(wp.fog, wp.blur);
    }

    el('wpName').textContent = wp.name || '—';
    el('wpName').title = wp.path || wp.name || '';
    el('wpModeTag').textContent = wp.mode === 'pure' ? '纯色' : (wp.mode === 'custom' ? '自选' : '预设');
    el('btnPureWp').classList.toggle('is-on', wp.mode === 'pure');
    el('btnPickWp').disabled = pickingWp;

    var prevDisabled = !wp.presets || !wp.presets.length;
    el('wpPrev').disabled = prevDisabled;
    el('wpNext').disabled = prevDisabled;

    if (wp.notice && fromRefresh) {
      hint(wp.notice);
    }
  }

  function renderWpList(wp) {
    if (wp.mode === 'preset' && wp.count > 0) {
      el('wpCounter').textContent = (wp.index + 1) + '/' + wp.count;
    } else {
      el('wpCounter').textContent = wp.mode === 'custom' ? '自选' : (wp.mode === 'pure' ? '纯色' : '0/0');
    }
  }

  function renderWpThumbs(wp) {
    var box = el('wpThumbs');
    while (box.firstChild) { box.removeChild(box.firstChild); }

    var presets = wp.presets || [];
    if (!presets.length) {
      var emptyTip = document.createElement('span');
      emptyTip.className = 'wp-thumbs-empty';
      emptyTip.textContent = '预设库暂无图片';
      box.appendChild(emptyTip);
      return;
    }

    var perView = Math.min(4, presets.length);
    var start = 0;
    if (wp.index >= 0) {
      start = Math.max(0, Math.min(wp.index - Math.floor(perView / 2), presets.length - perView));
    }

    for (var i = start; i < start + perView; i++) {
      (function (i, p) {
        var btn = document.createElement('button');
        btn.type = 'button';
        btn.className = 'wp-thumb' + ((i === wp.index && wp.mode !== 'pure') ? ' is-active' : '');
        btn.setAttribute('data-wpidx', String(i));
        btn.title = p.name;
        var thumb = p.thumb || thumbMap[p.path] || '';
        if (thumb) { btn.style.backgroundImage = 'url("' + thumb + '")'; }
        btn.addEventListener('click', function () { switchPresetTo(i); });
        box.appendChild(btn);
      })(i, presets[i]);
    }
  }

  // 防抖 + 串行保存，避免快速拖动时并发写配置互相覆盖
  function scheduleWpSave(immediate) {
    sliderDirty = true;
    if (saveTimer) { clearTimeout(saveTimer); }
    if (immediate) {
      flushWpSave();
      return;
    }
    saveTimer = setTimeout(function () { flushWpSave(); }, 320);
  }

  function flushWpSave() {
    if (saveTimer) { clearTimeout(saveTimer); saveTimer = null; }
    if (!sliderDirty) { return; }
    sliderDirty = false;
    var f = parseInt(el('sliderFog').value, 10) || 0;
    var b = parseInt(el('sliderBlur').value, 10) || 0;

    saveChain = saveChain.then(function () {
      return call('setWallpaper', { fog: f, blur: b });
    }).then(function (res) {
      if (cache && cache.wallpaper) {
        cache.wallpaper.fog = res.fog;
        cache.wallpaper.blur = res.blur;
      }
    }).catch(function (e) {
      toast('壁纸参数保存失败：' + e.message, 'error');
    });
  }

  async function switchPresetTo(idx) {
    if (!cache || !cache.wallpaper) { return; }
    var presets = cache.wallpaper.presets || [];
    if (!presets.length) { return; }
    idx = ((idx % presets.length) + presets.length) % presets.length;
    try {
      var res = await call('setWallpaper', { mode: 'preset', path: presets[idx].path });
      cache.wallpaper = res;
      applyWallpaper(res, false);
    } catch (e) {
      toast(e.message, 'error');
    }
  }

  function stepPreset(delta) {
    if (!cache || !cache.wallpaper) { return; }
    var wp = cache.wallpaper;
    var count = (wp.presets || []).length;
    if (!count) { return; }
    var base = wp.mode === 'preset' && wp.index >= 0 ? wp.index : (delta > 0 ? -1 : 0);
    switchPresetTo(base + delta);
  }

  async function setPureWallpaper() {
    if (!cache || !cache.wallpaper) { return; }
    try {
      var res = await call('setWallpaper', { mode: 'pure' });
      cache.wallpaper = res;
      applyWallpaper(res, false);
    } catch (e) {
      toast(e.message, 'error');
    }
  }

  async function pickWallpaper() {
    if (pickingWp) { return; }
    flushWpSave(); // 先把滑块改动存好，避免随后读配置时被旧值覆盖
    await saveChain;
    pickingWp = true;
    el('btnPickWp').disabled = true;
    try {
      var res = await call('pickWallpaper', {});
      if (res && !res.cancelled) {
        cache.wallpaper = res;
        applyWallpaper(res, false);
        toast('已应用自选壁纸：' + (res.name || ''));
      }
    } catch (e) {
      toast(e.message, 'error');
    } finally {
      pickingWp = false;
      if (cache && cache.wallpaper) { el('btnPickWp').disabled = false; }
    }
  }

  // ---------- 版本列表渲染 ----------
  function render() {
    if (!cache) { return; }

    el('rootLabel').textContent = cache.root;
    el('rootLabel').title = cache.root;
    var rootInput = el('rootInput');
    if (document.activeElement !== rootInput) {
      rootInput.value = cache.root;
    }

    var modeBadge = el('modeBadge');
    modeBadge.textContent = cache.modeLabel;
    modeBadge.className = 'badge' + (cache.mode === 'link' ? ' accent' : ' warn');
    modeBadge.title = cache.mode === 'link'
      ? '版本根目录可写，通过 current 联接切换'
      : '版本根目录只读，PATH 直接指向版本目录';

    var permBadge = el('permBadge');
    permBadge.textContent = cache.elevated ? '管理员权限' : '普通权限';
    permBadge.className = 'badge' + (cache.elevated ? ' accent' : '');

    var currentItem = (cache.items || []).filter(function (i) { return i.current; })[0];
    el('currentVersion').textContent = currentItem ? currentItem.id : '未设置';
    el('currentArch').textContent = currentItem ? currentItem.arch : '—';
    el('currentSource').textContent = currentItem ? (cache.currentSource || '已生效') : '尚未指向版本';
    el('btnOpenCurrent').disabled = !currentItem;

    // 顶部系统级残留提示条（独立区域，不挤压列表列头）
    var warnBar = el('warnBar');
    if (cache.warnings && cache.warnings.length) {
      var wtext = cache.warnings.join('；');
      el('warnText').textContent = wtext;
      warnBar.title = wtext;
      warnBar.classList.remove('hidden');
    } else {
      warnBar.classList.add('hidden');
    }

    var items = cache.items || [];
    el('countBadge').textContent = items.length;
    var list = el('list');

    if (!items.length) {
      list.innerHTML = '';
      list.classList.add('hidden');
      document.querySelector('.row-head').classList.add('hidden');
      var empty = el('emptyState');
      empty.classList.remove('hidden');
      empty.innerHTML = '<strong>没有发现任何 Go 版本</strong><span>' +
        esc(cache.rootError || '请确认版本根目录下存在形如 go1.27.4 的文件夹，且每个文件夹里都有 bin\\go.exe') + '</span>';
      el('btnApplyMachine').disabled = true;
      return;
    }

    list.classList.remove('hidden');
    document.querySelector('.row-head').classList.remove('hidden');
    el('emptyState').classList.add('hidden');

    list.innerHTML = items.map(function (it) {
      var rowClass = 'row' + (it.current ? ' is-current' : '') + (it.healthy ? '' : ' is-broken');
      var stateClass = it.current ? 'cur' : (it.healthy ? 'ok' : 'bad');
      var stateText = it.current ? '正在使用' : (it.healthy ? '可用' : (it.reason || it.state));

      var actions = '<button class="btn btn-ghost btn-open" data-act="open" data-id="' + esc(it.id) + '" type="button">打开</button>';
      if (it.current) {
        actions += '<button class="btn btn-current btn-act" type="button" disabled>✓ 当前版本</button>';
      } else if (!it.healthy) {
        actions += '<button class="btn btn-ghost btn-act" type="button" disabled title="' + esc(stateText) + '">不可用</button>';
      } else {
        actions += '<button class="btn btn-primary btn-act" data-act="switch" data-id="' + esc(it.id) + '" type="button"' +
          (busy ? ' disabled' : '') + '>切换版本</button>';
      }

      return '<div class="' + rowClass + '">' +
        '<div class="row-id"><span class="dot' + (it.healthy ? '' : ' broken') + '"></span><span class="row-id-text" title="' + esc(it.path) + '">' + esc(it.id) + '</span></div>' +
        '<div class="row-arch"><span class="arch-chip">' + esc(it.arch) + '</span></div>' +
        '<div class="row-state ' + stateClass + '"><span title="' + esc(stateText) + '">' + esc(stateText) + '</span></div>' +
        '<div class="row-actions">' + actions + '</div>' +
        '</div>';
    }).join('');

    el('btnApplyMachine').disabled = busy || !currentItem;

    if (!bubbleOverride) {
      el('bubble').textContent = defaultBubble();
    }
  }

  // ---------- 数据加载 ----------
  async function refresh() {
    try {
      var prevWp = cache && cache.wallpaper;
      var next = await call('state');
      // 后台刷新版本状态时，保留前端已知的缩略图缓存与滑块未保存状态
      if (next.wallpaper && prevWp) {
        (next.wallpaper.presets || []).forEach(function (p) {
          if (p.thumb) { thumbMap[p.path] = p.thumb; }
        });
      }
      cache = next;
      render();
      applyWallpaper(next.wallpaper, true);
      if (!busy) {
        if (next.warnings && next.warnings.length) {
          hint('系统级环境变量有残留，详见上方黄色提示条');
        } else if (!next.wallpaper.notice) {
          hint('');
        }
      }
    } catch (e) {
      cache = null;
      el('currentVersion').textContent = '读取失败';
      hint(e.message);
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

    if (evt.type === 'wpThumb' && evt.path && evt.thumb) {
      thumbMap[evt.path] = evt.thumb;
      if (cache && cache.wallpaper) {
        (cache.wallpaper.presets || []).forEach(function (p) {
          if (p.path === evt.path) { p.thumb = evt.thumb; }
        });
        // 只更新受影响的缩略图按钮，避免重绘整块导致其它已加载缩略图闪动
        var buttons = el('wpThumbs').querySelectorAll('.wp-thumb');
        for (var i = 0; i < buttons.length; i++) {
          var idx = parseInt(buttons[i].getAttribute('data-wpidx'), 10);
          var preset = (cache.wallpaper.presets || [])[idx];
          if (preset && preset.path === evt.path) {
            buttons[i].style.backgroundImage = 'url("' + evt.thumb + '")';
          }
        }
      }
      return;
    }

    if (evt.type === 'done') {
      busy = false;
      if (evt.ok) {
        toast(evt.message || '已完成');
        if (evt.task === 'switch' && evt.message) {
          var m = /已切换到\s+(\S+)/.exec(evt.message);
          setBubble(m ? ('已切换到 ' + m[1] + '！') : '版本切换完成！', 4500);
        }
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
    setBubble('正在切换到 ' + id + ' …');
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
      toast(r.message || '系统级已更新');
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
      toast('已保存版本根目录');
    } catch (e) {
      toast(e.message, 'error');
    } finally {
      busy = false;
      rootInputBlur();
      refresh();
    }
  }

  function rootInputBlur() {
    var input = el('rootInput');
    if (document.activeElement === input) { input.blur(); }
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

  // 壁纸控件
  el('wpPrev').addEventListener('click', function () { stepPreset(-1); });
  el('wpNext').addEventListener('click', function () { stepPreset(1); });
  el('btnPureWp').addEventListener('click', setPureWallpaper);
  el('btnPickWp').addEventListener('click', pickWallpaper);

  ['sliderFog', 'sliderBlur'].forEach(function (id) {
    var s = el(id);
    s.addEventListener('pointerdown', function () { isSliding = true; });
    s.addEventListener('input', function () {
      var f = parseInt(el('sliderFog').value, 10) || 0;
      var b = parseInt(el('sliderBlur').value, 10) || 0;
      el('valFog').textContent = f + '%';
      el('valBlur').textContent = b + '%';
      setRangeFill(el('sliderFog'));
      setRangeFill(el('sliderBlur'));
      applyFx(f, b);
      scheduleWpSave(false);
    });
    s.addEventListener('change', function () {
      isSliding = false;
      scheduleWpSave(true);
    });
  });
  document.addEventListener('pointerup', function () {
    if (isSliding) {
      isSliding = false;
      scheduleWpSave(true);
    }
  });

  document.addEventListener('keydown', function (e) {
    if (e.key === 'F5') { e.preventDefault(); refresh(); }
  });

  refresh();
})();
