(function () {
  'use strict';

  // Mobile navigation: no storage, no cookies. State lives only in the DOM.
  var menuBtn = document.getElementById('menu-toggle');
  var navLinks = document.getElementById('nav-links');
  if (menuBtn && navLinks) {
    function setMenu(open) {
      navLinks.classList.toggle('open', open);
      menuBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
      menuBtn.textContent = open ? 'Close' : 'Menu';
    }
    menuBtn.addEventListener('click', function () {
      setMenu(!navLinks.classList.contains('open'));
    });
    navLinks.querySelectorAll('a').forEach(function (a) {
      a.addEventListener('click', function () { setMenu(false); });
    });
    document.addEventListener('keydown', function (e) {
      if (e.key === 'Escape') setMenu(false);
    });
  }

  // Install tabs.
  var tabs = Array.prototype.slice.call(document.querySelectorAll('.tab'));
  var panels = Array.prototype.slice.call(document.querySelectorAll('.tab-panel'));
  if (tabs.length && panels.length) {
    tabs.forEach(function (tab) {
      tab.addEventListener('click', function () {
        tabs.forEach(function (t) {
          var active = t === tab;
          t.classList.toggle('active', active);
          t.setAttribute('aria-selected', active ? 'true' : 'false');
        });
        panels.forEach(function (p) {
          p.classList.toggle('active', p.dataset.panel === tab.dataset.tab);
        });
      });
    });
  }

  // Site-wide dark/light theme, no cookies or local storage.
  // Light mode is carried between pages as ?theme=light on internal links.
  var demoImg = document.getElementById('demo-img');
  var heroShot = document.getElementById('hero-shot');
  var darkBtn = document.getElementById('btn-dark-demo');
  var lightBtn = document.getElementById('btn-light-demo');
  var siteToggle = document.getElementById('site-theme-toggle');
  var metaTheme = document.querySelector('meta[name="theme-color"]');
  var currentTheme = document.documentElement.dataset.theme === 'light' ? 'light' : 'dark';

  function syncInternalLinks(light) {
    Array.prototype.slice.call(document.querySelectorAll('a[href]')).forEach(function (a) {
      var raw = a.getAttribute('href');
      if (!raw || raw.charAt(0) === '#' || /^(mailto:|tel:|javascript:)/i.test(raw)) return;
      var u;
      try { u = new URL(raw, location.href); } catch (e) { return; }
      if (u.origin !== location.origin) return;
      if (!/\.html$/.test(u.pathname) && u.pathname.charAt(u.pathname.length - 1) !== '/') return;
      if (light) u.searchParams.set('theme', 'light'); else u.searchParams.delete('theme');
      a.setAttribute('href', u.pathname + (u.search ? u.search : '') + u.hash);
    });
  }

  function setTheme(theme, updateURL) {
    var light = theme === 'light';
    currentTheme = light ? 'light' : 'dark';
    document.documentElement.dataset.theme = currentTheme;
    if (metaTheme) metaTheme.setAttribute('content', light ? '#e8edf4' : '#080c10');
    if (demoImg) demoImg.src = light ? 'assets/demo-light.gif' : 'assets/demo.gif';
    if (heroShot) heroShot.classList.toggle('light', light);
    if (darkBtn) {
      darkBtn.classList.toggle('active', !light);
      darkBtn.setAttribute('aria-pressed', !light ? 'true' : 'false');
    }
    if (lightBtn) {
      lightBtn.classList.toggle('active', light);
      lightBtn.setAttribute('aria-pressed', light ? 'true' : 'false');
    }
    if (siteToggle) {
      siteToggle.textContent = light ? 'Dark' : 'Light';
      siteToggle.setAttribute('aria-label', light ? 'Switch to dark theme' : 'Switch to light theme');
    }
    syncInternalLinks(light);
    if (updateURL) {
      try {
        var url = new URL(location.href);
        if (light) url.searchParams.set('theme', 'light'); else url.searchParams.delete('theme');
        history.replaceState(null, '', url.pathname + url.search + url.hash);
      } catch (e) {}
    }
  }

  if (darkBtn) darkBtn.addEventListener('click', function () { setTheme('dark', true); });
  if (lightBtn) lightBtn.addEventListener('click', function () { setTheme('light', true); });
  if (siteToggle) siteToggle.addEventListener('click', function () {
    setTheme(currentTheme === 'light' ? 'dark' : 'light', true);
  });
  setTheme(new URLSearchParams(location.search).get('theme') === 'light' ? 'light' : 'dark', false);

  // Copy buttons.
  Array.prototype.slice.call(document.querySelectorAll('.copy')).forEach(function (btn) {
    btn.addEventListener('click', async function () {
      var el = document.getElementById(btn.dataset.copy);
      if (!el) return;
      var text = el.textContent;
      try {
        await navigator.clipboard.writeText(text);
      } catch (e) {
        var ta = document.createElement('textarea');
        ta.value = text;
        ta.setAttribute('readonly', '');
        ta.style.position = 'absolute';
        ta.style.left = '-9999px';
        document.body.appendChild(ta);
        ta.select();
        try { document.execCommand('copy'); } catch (e2) {}
        ta.remove();
      }
      var old = btn.textContent;
      btn.textContent = 'Copied';
      setTimeout(function () { btn.textContent = old; }, 1400);
    });
  });

  // Guides hub: simple in-page filter over the documentation cards.
  var docsSearch = document.getElementById('docs-search');
  if (docsSearch) {
    var docCards = Array.prototype.slice.call(document.querySelectorAll('[data-doc-card]'));
    var docsCount = document.getElementById('docs-count');
    var docsEmpty = document.getElementById('docs-empty');
    function filterDocs() {
      var q = docsSearch.value.trim().toLowerCase();
      var shown = 0;
      docCards.forEach(function (card) {
        var hay = (card.dataset.docCard + ' ' + card.textContent).toLowerCase();
        var match = !q || hay.indexOf(q) !== -1;
        card.style.display = match ? '' : 'none';
        if (match) shown++;
      });
      if (docsCount) docsCount.textContent = shown + ' of ' + docCards.length + ' guides';
      if (docsEmpty) docsEmpty.style.display = shown === 0 ? 'block' : 'none';
    }
    docsSearch.addEventListener('input', filterDocs);
    filterDocs();
  }
})();
