// context_infra 伴生站交互。普通脚本，在 <head> 同步加载以避免主题闪烁；兼容 file://。

// 检索：全文子串扫描，不分词、不建倒排。不依赖页面，单元测试直接调用。
var ciSearch = (function () {
  'use strict';
  var HAN = /\p{Script=Han}/u, WORD = /[\p{L}\p{N}_]/u;

  // 忽略大小写但不改变长度，命中位置才能对应回原文：会变长的只有 İ；希腊词尾的 ς 与 σ 视为同一个字母
  function fold(s) { return s.replace(/İ/g, 'I').toLowerCase().replace(/ς/g, 'σ'); }

  // at 处是否为词的边界：前后两字不同属汉字或同属其他字母数字。版本号中间的点不算，v0.3 不是 v0.3.7 里的整词
  function kind(ch) { return !ch ? 0 : HAN.test(ch) ? 2 : WORD.test(ch) ? 1 : 0; }
  function edge(text, at) {
    var k = kind(Array.from(text.slice(at, at + 2))[0]);  // 取完整的字：𠮷 等汉字占两个码元
    return (!k || k !== kind(Array.from(text.slice(Math.max(0, at - 2), at)).pop())) && !/\d\.\d/.test(text.slice(at - 2, at + 1)) && !/\d\.\d/.test(text.slice(at - 1, at + 2));
  }
  // 首个整词命中的位置，没有整词时为首个命中；at 为 -1 表示没有
  function spot(text, word) {
    var first = text.indexOf(word);
    for (var at = first; at >= 0; at = text.indexOf(word, at + 1)) {
      if (edge(text, at) && edge(text, at + word.length)) return { at: at, whole: true };
    }
    return { at: first, whole: false };
  }

  // 一个词在某一段的档位：1 标题整词，2 标题包含，3 路径，4 正文整词，5 正文包含，0 没有。标题指文档标题与本段标题
  function rank(row, part, word) {
    var title = spot(row.title, word), head = spot(part.heading, word);
    if (title.whole || head.whole) return 1;
    if (title.at >= 0 || head.at >= 0) return 2;
    if (row.path.indexOf(word) >= 0) return 3;
    var body = spot(part.text, word);
    return body.at < 0 ? 0 : body.whole ? 4 : 5;
  }

  // 把 text 的 from 到 end 切成交替的普通段与命中段，重叠的命中并在一起。先在全文里定位，被片段截断的命中也标得出来
  function split(text, words, from, end) {
    var low = fold(text), on = [], out = [];
    end = Math.min(end, text.length);
    words.forEach(function (word) {
      for (var at = low.indexOf(word, Math.max(0, from - word.length + 1)); at >= 0 && at < end; at = low.indexOf(word, at + 1)) {
        for (var i = Math.max(at, from); i < Math.min(at + word.length, end); i++) on[i] = true;
      }
    });
    for (var i = from; i < end; i++) {
      if (i === from || on[i] !== on[i - 1]) out.push({ text: '', hit: on[i] === true });
      out[out.length - 1].text += text.charAt(i);
    }
    return out;
  }

  return {
    // 预先转好小写，避免每次按键重做
    load: function (index) {
      return index.map(function (doc) {
        return {
          doc: doc, title: fold(doc.title), path: fold(doc.path),
          parts: doc.parts.map(function (p) { return { heading: fold(p.heading || ''), text: fold(p.text || '') }; })
        };
      });
    },

    // 返回各词都有命中的文档，每篇只列最相符的一段；words 供高亮，为空说明没有可搜的内容；near 表示含近似结果
    find: function (rows, query) {
      var words = [], near = false, hits = [];
      var terms = fold(query).split(/\s+/).filter(function (w, i, all) { return WORD.test(w) && all.indexOf(w) === i; }).map(function (word) {
        function exact(row, part) { return rank(row, part, word); }
        var chars = Array.from(word), pairs = [];
        if (chars.length < 3 || !chars.every(function (c) { return HAN.test(c); }) ||
            rows.some(function (row) { return row.parts.some(function (part) { return exact(row, part); }); })) {
          words.push(word);
          return exact;
        }
        // 中文词一处也没有：改用相邻两字，在标题、路径或某一章节里单独凑够半数，就算正文包含
        near = true;
        chars.slice(1).forEach(function (c, i) {
          if (pairs.indexOf(chars[i] + c) < 0) pairs.push(chars[i] + c);
        });
        words = words.concat(pairs);
        return function (row, part) {
          return [row.title, row.path, part.heading + ' ' + part.text].some(function (text) {
            return pairs.filter(function (w) { return text.indexOf(w) >= 0; }).length * 2 >= pairs.length;
          }) ? 5 : 0;
        };
      });
      if (terms.length) rows.forEach(function (row, order) {
        var best, tiers = terms.map(function () { return 9; });
        row.parts.forEach(function (part, i) {
          var score = 0;
          terms.forEach(function (term, t) {
            var tier = term(row, part) || 9;
            tiers[t] = Math.min(tiers[t], tier);
            score += tier < 9 ? tier : 100;  // 命中的词越多越好，其次看档位
          });
          if (!best || score < best.score) best = { part: i, score: score };
        });
        var tier = Math.max.apply(null, tiers);  // 多个词时以最弱的一个为准
        if (tier < 9) hits.push({ doc: row.doc, part: row.doc.parts[best.part], tier: tier, order: order });
      });
      hits.sort(function (a, b) { return a.tier - b.tier || Boolean(a.doc.cold) - Boolean(b.doc.cold) || a.order - b.order; });
      return { hits: hits, words: words, near: near };
    },

    // 截取命中最集中的一段，切法同 split
    excerpt: function (text, words) {
      var low = fold(text), from = 0, most = 0, size = 120;
      words.forEach(function (word) {
        var at = spot(low, word).at;
        if (at < 0) return;
        var start = Math.max(0, at - Math.min(24, Math.max(0, size - word.length)));  // 词很长时少留前文，命中才放得下
        var near = low.slice(start, start + size);
        var n = 1 + words.filter(function (w) { return w !== word && near.indexOf(w) >= 0; }).length;
        if (n > most) { most = n; from = start; }
      });
      var end = from + size, half = /[\uDC00-\uDFFF]/;  // 不从 emoji 等双码元字符中间切开
      if (half.test(text.charAt(from))) from--;
      if (half.test(text.charAt(end))) end++;
      return [{ text: from ? '…' : '' }].concat(split(text, words, from, end), { text: end < text.length ? '…' : '' });
    },
    split: function (text, words) { return split(text, words, 0, text.length); }
  };
})();

(function () {
  'use strict';
  var root = document.documentElement;
  var up = document.currentScript.getAttribute('src').replace('_ci/app.js', '');  // 从本页回到站点根

  // 索引脚本排在本脚本之后，加载成败都要知道。这两个事件不冒泡，在捕获阶段听；要赶在页面解析到它之前开始
  var indexDone = false, onIndex = function () {};
  ['load', 'error'].forEach(function (type) {
    document.addEventListener(type, function (e) {
      if (!/_ci\/search-index\.js$/.test(e.target.src)) return;
      indexDone = true;
      onIndex();
    }, true);
  });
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

    // 抽屉与搜索浮层：打开后焦点移入，其余区域不可操作；关闭后焦点回到原处，原处没有焦点时回到触发按钮
    var back;
    function drawer(name) {
      var closing = body.dataset.open;
      if (!closing) back = document.activeElement;
      if (name) body.dataset.open = name; else delete body.dataset.open;
      $$('[data-drawer]').forEach(function (b) { b.setAttribute('aria-expanded', String(b.dataset.drawer === name)); });
      $$('.skip, .topbar, .page, .side, .toc').forEach(function (el) { el.inert = Boolean(name) && !el.classList.contains(name); });
      if (name === 'search') { field.focus(); field.select(); search(); }
      else if (name) ($('.' + name + ' [aria-current]') || $('.' + name + ' a')).focus();
      else if (closing) (back && back !== body && back.isConnected ? back : $('[data-drawer="' + closing + '"]')).focus();
    }
    document.addEventListener('keydown', function (e) {
      if (e.isComposing || e.keyCode === 229) return;  // 输入法正在选字
      var typing = e.target.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName);  // 别处正在输入时不抢按键
      var command = e.metaKey || e.ctrlKey;
      if (e.key === 'Escape') return drawer();
      if (command && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k' && (!typing || e.target === field) || e.key === '/' && !command && !e.altKey && !typing) drawer('search');
      else if (e.target !== field) return;
      else if (e.key === 'ArrowDown') {
        if (picked === list.children.length - 1) extend();
        pick(picked + 1);
      }
      else if (e.key === 'ArrowUp') pick(picked - 1);
      else if (e.key === 'Enter' && list.children[picked]) list.children[picked].click();
      else return;
      e.preventDefault();
    });

    // 搜索浮层。文字一律写成文本节点，不解析为 HTML
    var field = $('.search input'), list = $('.search-hits'), note = $('.search-note'), more = $('[data-action="more"]');
    var rows, found = { hits: [] }, picked = 0, waiting = false;
    function put(parent, name, pieces) {
      var el = parent.appendChild(document.createElement('span'));
      el.className = name;
      pieces.forEach(function (s) {
        (s.hit ? el.appendChild(document.createElement('mark')) : el).appendChild(document.createTextNode(s.text));
      });
      return el;
    }
    function pick(i) {
      var all = $$('.hit', list);
      picked = all.length ? (i + all.length) % all.length : 0;
      all.forEach(function (el, n) { el.setAttribute('aria-selected', String(n === picked)); });
      field.setAttribute('aria-expanded', String(all.length > 0));
      if (!all.length) return field.removeAttribute('aria-activedescendant');
      field.setAttribute('aria-activedescendant', all[picked].id);
      all[picked].scrollIntoView({ block: 'nearest' });
    }
    function search() {
      rows = rows || window.ciIndex && ciSearch.load(window.ciIndex);
      waiting = !rows && !indexDone;
      found = rows ? ciSearch.find(rows, field.value) : { hits: [] };
      var total = found.hits.length;
      note.textContent = waiting ? '搜索数据加载中…' :
        !rows ? '搜索数据未能加载，请刷新页面重试' :
        !found.words.length ? '输入关键词，多个词用空格隔开' :
        !total ? '没有找到相关文档，换个词试试' :
        found.near ? '没有完全匹配，找到 ' + total + ' 篇相近的' : '找到 ' + total + ' 篇';
      list.textContent = '';
      extend();
      pick(0);
    }
    onIndex = function () { if (waiting) search(); };  // 只接续“加载中”，不动已经列出的结果
    // 接着列出下一批结果
    function extend() {
      var from = list.children.length;
      function mark(text) { return ciSearch.split(text, found.words); }
      found.hits.slice(from, from + 50).forEach(function (hit, i) {
        var a = list.appendChild(document.createElement('a')), doc = hit.doc, part = hit.part;
        a.className = 'hit';
        a.id = 'ci:hit-' + (from + i);
        a.tabIndex = -1;  // 用上下键选择，Tab 不必逐条经过
        a.setAttribute('role', 'option');
        a.href = up + doc.page + (part.anchor ? '#' + encodeURIComponent(part.anchor) : '');
        put(a, 'hit-title', mark(doc.title));
        if (part.heading) put(a, 'hit-part', mark(part.heading));
        if (part.text) put(a, 'hit-text', ciSearch.excerpt(part.text, found.words));
        var foot = put(a, 'hit-foot', []);
        if (doc.cold) put(foot, 'pill', [{ text: '归档' }]).dataset.tone = 'over';
        if (!doc.cold || doc.tab !== '归档') put(foot, 'hit-tab', [{ text: doc.tab }]);
        put(foot, 'hit-path', mark(doc.path));
      });
      var rest = found.hits.length - list.children.length;
      more.hidden = !rest;
      more.textContent = '显示更多（还有 ' + rest + ' 篇）';
    }
    ['input', 'compositionend'].forEach(function (type) {
      field.addEventListener(type, function (e) { if (!e.isComposing) search(); });
    });
    list.addEventListener('mousemove', function (e) {
      var i = $$('.hit', list).indexOf(e.target.closest('.hit'));
      if (i >= 0 && i !== picked) pick(i);
    });

    var raw = $('.raw'), prose = $('.prose');
    var actions = {
      close: function () { drawer(); },
      more: function () {
        var next = list.children.length;
        extend();
        field.focus();
        pick(next);
      },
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
      var el = e.target.closest('[data-action], [data-copy], [data-drawer], .scrim, .toc a, .hit');
      if (!el || el.matches('.hit') && (e.metaKey || e.ctrlKey || e.shiftKey)) return;  // 在新标签打开结果时浮层留着
      if (el.dataset.action) actions[el.dataset.action](el);
      else if (el.dataset.copy) copy(el.dataset.copy, '已复制路径：' + el.dataset.copy);
      else if (!body.dataset.open) drawer(el.dataset.drawer);
      else {
        var here = el.hash && el.pathname === location.pathname;
        if (here && body.dataset.view === 'raw') actions.view($('[data-action="view"][value="read"]'));  // 原文视图里没有标题可跳
        drawer();
        var head = here && headOf(el);  // 跳到本页标题：焦点跟过去，键盘可以接着往下走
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
      if (typeof place.query === 'string' && body.dataset.open !== 'search') {  // 刷新前正在搜索
        field.value = place.query;
        drawer('search');
        field.setSelectionRange(place.query.length, place.query.length);
      }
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
          store('sessionStorage', 'ci-place', JSON.stringify(place || { path: location.pathname, view: body.dataset.view, top: scrollY, query: body.dataset.open === 'search' ? field.value : null }));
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
