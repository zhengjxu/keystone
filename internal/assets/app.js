// context_infra 伴生站交互。普通脚本，在 <head> 同步加载以避免主题闪烁；兼容 file://。
(function () {
  'use strict';
  var root = document.documentElement;
  // 读写浏览器存储；存储被禁用时不报错，相应功能只在本页生效
  function store(area, key, value) {
    try {
      if (value === undefined) return window[area].getItem(key);
      window[area].setItem(key, value);
    } catch (e) { return null; }
  }
  root.dataset.theme = store('localStorage', 'ci-theme') || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');

  document.addEventListener('DOMContentLoaded', function () {
    var $ = function (s, el) { return (el || document).querySelector(s); };
    var $$ = function (s, el) { return Array.prototype.slice.call((el || document).querySelectorAll(s)); };
    var body = document.body;

    // 提示
    var toast = $('.toast'), timer;
    function say(text) {
      toast.textContent = text;
      clearTimeout(timer);
      timer = setTimeout(function () { toast.textContent = ''; }, 2000);
    }

    // 复制：Clipboard API 不存在、被拒绝或直接抛错时，回退到 execCommand
    function legacyCopy(text) {
      var t = document.createElement('textarea');
      t.value = text;
      t.style.cssText = 'position:fixed;opacity:0';
      body.appendChild(t);
      try {
        t.select();
        return document.execCommand('copy');
      } catch (e) {
        return false;
      } finally {
        t.remove();
      }
    }
    function copy(text, done) {
      function finish(ok) { say(ok ? done : '复制失败，请手动选中复制'); }
      function fallback() { finish(legacyCopy(text)); }
      try {
        navigator.clipboard.writeText(text).then(function () { finish(true); }, fallback);
      } catch (e) { fallback(); }
    }

    // 主题
    var themeBtn = $('[data-action="theme"]');
    function labelTheme() {
      themeBtn.title = root.dataset.theme === 'dark' ? '切换亮色' : '切换暗色';
      themeBtn.setAttribute('aria-label', themeBtn.title);
    }
    labelTheme();

    // 抽屉：打开后焦点移入，其余区域不可操作；关闭后焦点回到触发按钮
    function drawer(name) {
      var closing = body.dataset.open;
      if (name) body.dataset.open = name; else delete body.dataset.open;
      $$('[data-drawer]').forEach(function (b) { b.setAttribute('aria-expanded', String(b.dataset.drawer === name)); });
      $$('.skip, .topbar, .page, .side, .toc').forEach(function (el) { el.inert = Boolean(name) && !el.classList.contains(name); });
      if (name) ($('.' + name + ' [aria-current]') || $('.' + name + ' a')).focus();
      else if (closing) $('[data-drawer="' + closing + '"]').focus();
    }
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') drawer(); });

    var raw = $('.raw'), prose = $('.prose');
    var actions = {
      theme: function () {
        root.dataset.theme = root.dataset.theme === 'dark' ? 'light' : 'dark';
        store('localStorage', 'ci-theme', root.dataset.theme);
        labelTheme();
        renderCharts();
      },
      view: function (btn) {
        body.dataset.view = btn.value;
        raw.hidden = btn.value !== 'raw';
        prose.hidden = !raw.hidden;
        $$('[data-action="view"]').forEach(function (b) { b.setAttribute('aria-pressed', String(b === btn)); });
        drawer();
        relayout();
      },
      'copy-raw': function () { copy(raw.textContent, '已复制 Markdown 原文'); },
      'copy-code': function (btn) { copy($('code', btn.closest('.code')).textContent, '已复制代码'); },
      'diagram-src': function (btn) {
        var src = chartOf(btn).src;
        src.hidden = !src.hidden;
        $('span', btn).textContent = src.hidden ? '查看源码' : '收起源码';
      },
      'diagram-size': function (btn) {
        var c = chartOf(btn);
        c.choice = c.fig.dataset.size === 'natural' ? 'fit' : 'natural';
        sizeChart(c);
      }
    };
    document.addEventListener('click', function (e) {
      var el = e.target.closest('[data-action], [data-copy], [data-drawer], .scrim, .toc a');
      if (!el) return;
      if (el.dataset.action) actions[el.dataset.action](el);
      else if (el.dataset.copy) copy(el.dataset.copy, '已复制路径：' + el.dataset.copy);
      else if (!body.dataset.open) drawer(el.dataset.drawer);
      else {
        drawer();
        var head = el.hash && headOf(el);  // 从抽屉大纲跳转：焦点跟到标题，键盘可以接着往下走
        if (!head) return;
        head.tabIndex = -1;
        head.focus({ preventScroll: true });
      }
    });

    // 大纲跟随；原文视图里标题不可见，不跟
    function headOf(link) {
      try { return document.getElementById(decodeURIComponent(link.hash.slice(1))); } catch (e) { return null; }  // 编码残缺
    }
    var heads = $$('.toc a').map(function (a) { return { link: a, el: headOf(a) }; }).filter(function (h) { return h.el; });
    function follow() {
      if (!heads.length || body.dataset.view === 'raw') return;
      var at = 0, top = parseFloat(getComputedStyle(root).scrollPaddingTop) + 8;  // 与锚点停靠位置一致，窄屏顶栏更高
      heads.forEach(function (h, i) { if (h.el.getBoundingClientRect().top <= top) at = i; });
      if (scrollY > 0 && innerHeight + scrollY >= root.scrollHeight - 2) at = heads.length - 1;
      heads.forEach(function (h, i) {
        if (i !== at) return h.link.removeAttribute('aria-current');
        if (h.link.hasAttribute('aria-current')) return;
        h.link.setAttribute('aria-current', 'true');
        h.link.scrollIntoView({ block: 'nearest' });
      });
    }

    // 图表：逐张渲染，互不影响；每次都从源码重画，失败则显示原因与源码
    var charts = $$('figure.diagram').map(function (fig) {
      var size = $('[data-action="diagram-size"]', fig);
      size.disabled = true;  // 画好之后才能切换
      return { fig: fig, view: $('.diagram-view', fig), src: $('.diagram-src', fig), error: $('.diagram-error', fig), size: size };
    });
    function chartOf(btn) { return charts.filter(function (c) { return c.fig.contains(btn); })[0]; }
    // 缩到不足原始大小的 70% 时字太小，默认改为原始大小横滚；用户切换过则沿用其选择
    function sizeChart(c) {
      if (!c.svg) return;  // 还没画好
      var box = getComputedStyle(c.view), room = c.view.clientWidth - parseFloat(box.paddingLeft) - parseFloat(box.paddingRight);
      var known = Number.isFinite(c.width) && c.width > 0;  // 取不到固有宽度时只能适应宽度，手动选择留到下次有效时再用
      var natural = known && (c.choice ? c.choice === 'natural' : room / c.width < 0.7);
      c.size.disabled = !known;
      c.fig.dataset.size = natural ? 'natural' : 'fit';
      c.svg.style.width = natural ? c.width + 'px' : '';
      $('span', c.size).textContent = natural ? '适应宽度' : '原始大小';
    }
    function failChart(c, title, detail) {
      c.error.textContent = title;
      if (detail) c.error.appendChild(document.createElement('code')).textContent = detail;
      c.error.hidden = false;
      c.fig.dataset.failed = '';  // 样式据此隐藏图区与按钮、展开源码
    }
    var seq = 0;    // 渲染会先删掉同 id 的元素；标题锚点一律小写，图表 id 用大写开头以免误删
    var round = 0;  // 切主题会开始新一轮，旧一轮晚到的结果作废
    function renderCharts() {
      var mine = ++round;
      if (!charts.length) return Promise.resolve();
      var css = getComputedStyle(root), v = function (n) { return css.getPropertyValue(n).trim(); };
      try {
        if (typeof mermaid.render !== 'function') throw new TypeError('mermaid.render');
        mermaid.initialize({
          startOnLoad: false, securityLevel: 'strict', suppressErrorRendering: true, theme: 'base', fontFamily: v('--font'),
          flowchart: { wrappingWidth: 160, nodeSpacing: 36, rankSpacing: 40 },
          themeVariables: {
            darkMode: root.dataset.theme === 'dark', background: v('--card'), fontSize: '14px',
            primaryColor: v('--accent-soft'), primaryTextColor: v('--ink'), primaryBorderColor: v('--accent-line'),
            lineColor: v('--ink-3'), textColor: v('--ink'), clusterBkg: v('--tint'), clusterBorder: v('--line-2'),
            edgeLabelBackground: v('--card')
          },
          themeCSS: '.node rect { rx: 8px; ry: 8px; } .cluster rect { rx: 12px; ry: 12px; }'
        });
      } catch (e) {
        charts.forEach(function (c) { failChart(c, '图表组件未加载，以下为源码'); });
        return Promise.resolve();
      }
      function draw(c) {
        if (mine !== round) return;
        return new Promise(function (next) {
          var timer = setTimeout(function () {  // 先轮到下一张；晚到的结果仍会显示
            if (mine === round) failChart(c, '图表渲染超时，以下为源码');
            next();
          }, 5000);
          Promise.resolve().then(function () {
            return mermaid.render('Diagram-' + (++seq), c.src.textContent);
          }).then(function (r) {
            if (mine !== round) return;
            c.view.innerHTML = r.svg;
            c.svg = $('svg', c.view);
            var box = c.svg.viewBox.baseVal;
            c.width = box ? box.width : 0;
            c.error.hidden = true;
            delete c.fig.dataset.failed;
            sizeChart(c);
          }).catch(function (err) {
            if (mine === round) failChart(c, '图表语法有误，以下为源码', String(err && err.message || err).split('\nExpecting')[0]);
          }).then(function () { clearTimeout(timer); next(); });
        });
      }
      return charts.reduce(function (before, c) { return before.then(function () { return draw(c); }); }, Promise.resolve()).then(follow);
    }

    // 布局变化后重新计算；滚动与缩放时合并到下一帧
    function perFrame(run) {
      var queued = false;
      return function () {
        if (!queued) requestAnimationFrame(function () { queued = false; run(); });
        queued = true;
      };
    }
    function relayout() {
      var opener = $('[data-drawer="' + body.dataset.open + '"]');
      if (opener && !opener.offsetWidth) drawer();  // 窗口拉宽后不再需要抽屉
      charts.forEach(sizeChart);
      follow();
      var tab = $('.tab[aria-current]');
      if (tab) tab.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
    addEventListener('scroll', perFrame(follow), { passive: true });
    addEventListener('resize', perFrame(relayout));
    relayout();

    // 热更新：仅预览页（data-dev）启用。服务端把版本写在 <html data-version>，与推送的版本不同就刷新
    var place = null;  // 刷新前的阅读方式与滚动位置，恢复完或读者自己操作后作废
    function takePlace() {
      var saved = store('sessionStorage', 'ci-place');
      store('sessionStorage', 'ci-place', '');  // 只用一次
      try {
        saved = JSON.parse(saved);
        return saved.path === location.pathname && Number.isFinite(saved.top) ? saved : null;
      } catch (e) { return null; }  // 没有记录，或内容损坏
    }
    function restore() {
      if (!place) return;
      if (place.view === 'raw') {
        var btn = $('[data-action="view"][value="raw"]');
        if (!btn) return;  // 这一页改版后没有原文了，从头阅读
        actions.view(btn);
      }
      scrollTo(0, place.top);
    }
    function live() {
      var notice = $('.notice'), source;
      function connect() {
        if (source) source.close();
        if (document.hidden) return;  // 浏览器对同一地址最多开 6 条连接，后台标签页不占用，切回时再核对版本
        try { source = new EventSource('/_ci/events'); } catch (e) { return say('自动刷新不可用，请手动刷新页面'); }
        source.onmessage = function (e) {
          var now = JSON.parse(e.data);
          $('code', notice).textContent = now.error;
          notice.hidden = !now.error;
          if (now.version === root.dataset.version) return;
          source.close();
          document.removeEventListener('visibilitychange', connect);  // 每页只刷新一次
          store('sessionStorage', 'ci-place', JSON.stringify(place || { path: location.pathname, view: body.dataset.view, top: scrollY }));
          location.reload();
        };
      }
      document.addEventListener('visibilitychange', connect);
      connect();
    }
    if ('dev' in root.dataset) {
      place = takePlace();
      ['wheel', 'touchstart', 'pointerdown', 'keydown'].forEach(function (type) {
        addEventListener(type, function () { place = null; }, { passive: true });
      });
      live();
      restore();
    }
    // 图表会撑开页面，首轮画完（最多等 3 秒）再校正一次位置
    Promise.race([renderCharts(), new Promise(function (r) { setTimeout(r, 3000); })]).then(function () { restore(); place = null; });
  });
})();
