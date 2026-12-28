/* CBOC Vita Installer page. Plain ES2017 so it runs in older Safari and Edge. */
(function () {
  'use strict';
  if (!window.fetch || !window.EventSource || !window.Promise) {
    document.body.innerHTML = '<main><h1>Please use a newer browser</h1><p class="muted">Copy this address into Chrome, Firefox, Edge or Safari:</p><p><b>' +
      location.href.replace(/[<>&"]/g, '') + '</b></p></main>';
    return;
  }
  var base = location.pathname.replace(/[^/]*$/, '');
  var S = null;
  var $ = function (id) { return document.getElementById(id); };

  function api(name, body) {
    return fetch(base + 'api/' + name, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'cboc' },
      body: JSON.stringify(body || {})
    }).then(function (r) {
      return r.json().catch(function () { return {}; });
    }).then(function (j) {
      if (j && j.error) showNotice(j.error, true);
      return j;
    }).catch(function () { showNotice('The installer stopped. Open it again to continue.', true); });
  }

  var localNotice = null;
  var updating = false;
  function showNotice(text, bad) { localNotice = { text: text, bad: bad }; render(); }

  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }
  function size(n) {
    if (!n || n < 0) return '0 MB';
    if (n >= 1073741824) return (n / 1073741824).toFixed(n >= 10737418240 ? 0 : 1) + ' GB';
    if (n >= 1048576) return Math.round(n / 1048576) + ' MB';
    return Math.max(1, Math.round(n / 1024)) + ' KB';
  }
  function dur(s) {
    if (s == null || s < 0) return '';
    s = Math.round(s);
    if (s < 60) return s + ' s';
    if (s < 3600) return Math.floor(s / 60) + ' min ' + (s % 60 ? (s % 60) + ' s' : '');
    return Math.floor(s / 3600) + ' h ' + Math.round((s % 3600) / 60) + ' min';
  }

  // ---- live state ----
  function connect() {
    var es = new EventSource(base + 'api/events');
    es.onmessage = function (e) {
      var before = S && S.version;
      S = JSON.parse(e.data);
      if (before && S.version !== before) { updating = false; localNotice = { text: 'Updated to version ' + S.version + '.', bad: false }; }
      render();
    };
    es.onerror = function () {
      es.close();
      setTimeout(connect, 1500);
    };
  }

  // ---- rendering ----
  function connection() {
    var pill = $('conn'), text = $('connText');
    pill.className = 'pill';
    if (S.vita) {
      pill.className = 'pill on';
      text.textContent = 'Vita on Wi-Fi · ' + S.vita.host + (S.vita.companion ? ' · Companion' : '');
    } else if (S.drive) {
      pill.className = 'pill on';
      var d = (S.drives || []).filter(function (x) { return x.path === S.drive; })[0];
      text.textContent = 'Vita drive · ' + (d ? d.name : S.drive) + (d && d.free > 0 ? ' · ' + size(d.free) + ' free' : '');
    } else {
      pill.className = 'pill search';
      text.textContent = S.scanned ? 'No Vita found · How to connect' : 'Looking for your Vita…';
    }
    var list = '';
    (S.vitas || []).forEach(function (v) {
      var sel = S.vita && S.vita.host === v.host;
      list += '<button class="choice' + (sel ? ' sel' : '') + '" data-host="' + esc(v.host) + '"><i class="dot"></i><span>Vita at ' + esc(v.host) +
        '</span><em>' + (v.companion ? 'Installs and launches automatically' : 'VitaShell FTP') + '</em></button>';
    });
    (S.drives || []).forEach(function (d) {
      var sel = S.drive === d.path;
      list += '<button class="choice' + (sel ? ' sel' : '') + '" data-drive="' + esc(d.path) + '"><i class="dot"></i><span>' + esc(d.name) +
        '</span><em>Vita memory card' + (d.free > 0 ? ' · ' + size(d.free) + ' free' : '') + '</em></button>';
    });
    if (!list) list = '<p class="muted">' + (S.scanning ? 'Searching your network…' : 'No Vita found yet. Follow one of the steps below; it is found automatically.') + '</p>';
    $('connList').innerHTML = list;
    $('versionText').textContent = 'Version ' + S.version;
    $('artAuto').checked = !!S.artAuto;
    $('artRefresh').disabled = !S.vita;
  }

  function banners() {
    var u = $('update');
    var up = S.update;
    if (up) {
      u.hidden = false;
      u.className = 'banner good';
      var v = 'Version ' + esc(up.version);
      if (updating) {
        u.innerHTML = '<span>Updating to ' + v + '… this page reconnects by itself.</span>';
      } else if (up.ready) {
        u.innerHTML = '<span>' + v + ' is ready. It also installs itself the next time you open the installer.</span>' +
          '<button class="btn small primary" data-selfupdate>Update now</button>';
      } else if (up.downloading) {
        u.innerHTML = '<span>Getting ' + v + ' of the installer…' + (up.percent ? ' ' + up.percent + '%' : '') + '</span>';
      } else {
        u.innerHTML = '<span>' + v + ' of the installer is available' + (up.manual ? ' (' + esc(up.manual) + ')' : '') + '.</span>' +
          '<button class="btn small" data-open="' + esc(up.url) + '">Download</button>';
      }
    } else u.hidden = true;
    var n = $('notice');
    var note = localNotice || (S.notice ? { text: S.notice, bad: S.noticeBad } : null);
    if (note) {
      n.hidden = false;
      n.className = 'banner' + (note.bad ? ' bad' : '');
      n.innerHTML = '<span>' + esc(note.text) + '</span><button class="x" data-dismiss aria-label="Dismiss">×</button>';
    } else n.hidden = true;
  }

  function catalog() {
    var have = {}, lib = {};
    (S.items || []).forEach(function (it) { have[it.name] = true; });
    var connected = !!(S.vita || S.drive);
    var games = connected ? (S.library || []) : [];
    games.forEach(function (g) { if (g.repo) lib[g.repo] = g; });
    var h = '';
    (S.catalog || []).forEach(function (c) {
      if (have[c.name]) return;
      var g = lib[c.repo];
      var badge = g ? (g.update ? '<span class="badge upd">Update</span>' : '<span class="badge ok">On your Vita</span>') : '';
      var label = g ? (g.update ? 'Update' : 'Reinstall') : 'Get';
      h += '<div class="tile"><div class="t"><div>' + esc(c.name) + badge + '</div><span>' + esc(c.about) + '</span>' +
        (g && g.update ? '<span>New version ' + esc(g.latest) + ' (you have ' + esc(g.release || 'an older one') + ')</span>' :
          c.needs && !g ? '<span>Needs: ' + esc(c.needs) + '</span>' : '') +
        '</div><button class="btn small' + (g && !g.update ? '' : ' primary') + '" data-get="' + esc(c.repo) + '">' + label + '</button></div>';
    });
    var inCat = {};
    (S.catalog || []).forEach(function (c) { inCat[c.repo] = true; });
    var mine = '';
    games.forEach(function (g) {
      if (g.repo && inCat[g.repo]) return;
      if (have[g.name]) return;
      mine += '<div class="tile"><div class="t"><div>' + esc(g.name) + (g.update ? '<span class="badge upd">Update</span>' : '') + '</div><span>' +
        esc(g.titleId) + (g.release ? ' · ' + esc(g.release) : '') + (g.update ? ' · new: ' + esc(g.latest) : '') + '</span></div>' +
        (g.update ? '<button class="btn small primary" data-get="' + esc(g.repo) + '">Update</button>' : '') + '</div>';
    });
    var recent = (S.recent || []).map(function (g) {
      return '<div class="tile"><div class="t"><div>' + esc(g.name) + '</div><span>' + esc(g.repo) + '</span></div>' +
        '<button class="btn small" data-get="' + esc(g.repo) + '">Get</button>' +
        '<button class="x" data-forget="' + esc(g.repo) + '" title="Remove from recent projects" aria-label="Forget ' + esc(g.repo) + '">×</button></div>';
    }).join('');
    $('recent').hidden = !recent;
    var sections = (h ? '<h2>CBOC releases</h2>' + h : '') + (mine ? '<h2>Also on your Vita</h2>' + mine : '');
    if (sections !== lastCatalog) { lastCatalog = sections; $('catalog').innerHTML = sections; }
    if (recent !== lastRecent) { lastRecent = recent; $('recent').innerHTML = '<h2>Recent GitHub projects</h2>' + recent; }
  }
  var lastCatalog, lastRecent;

  var artNames = { icon: 'bubble icon', background: 'background', logo: 'logo' };
  var typeHelp = {
    'wii-disc': 'ISO, RVZ, WBFS or a folder extracted with Dolphin',
    'gc-disc': 'ISO, RVZ or a folder extracted with Dolphin',
    'psp-iso': 'An .iso file of your UMD',
    'shader-compiler': 'Needed once per Vita. Choose libshacccg.suprx, or a ZIP or folder that has it',
    'built-app': 'Skips the build',
    'files': 'Choose a file or a folder of them'
  };

  function itemBytes(it) {
    var n = ((it.app && it.app.size) || 0) + (it.bundledBytes || 0);
    if (it.gameData) n += it.gameData.bytes;
    (it.inputs || []).forEach(function (x) { if (x.state === 'ok') n += x.bytes || 0; });
    return n;
  }

  function itemCard(it) {
    var app = it.app || {};
    var cls = 'card' + (it.status === 'done' ? ' done' : '') + (it.status === 'failed' ? ' failed' : '');
    var badge = it.status === 'done' && it.result && it.result.installed ? '<span class="badge ok">Installed</span>' :
      it.same ? '<span class="badge ok">Already installed</span>' :
      it.installed ? '<span class="badge upd">Update</span>' : (S.vita ? '<span class="badge new">New</span>' : '');
    var meta = [esc(it.titleId)];
    if (it.tag) meta.push(esc(it.tag));
    else if (it.version) meta.push('v' + esc(it.version));
    if (it.installed && !it.same && it.onVita && it.onVita !== it.tag && it.status !== 'done') meta.push('replaces ' + esc(it.onVita));
    if (it.repo) meta.push(projectLink(it.repo, it.repo));
    meta.push(size(itemBytes(it)));
    var iconSrc = it.art && it.art.custom && it.art.slots && it.art.slots.icon ? 'api/artpreview?slot=icon&v=' + it.art.seq + '&id=' : 'api/icon?id=';
    var icon = app.titleId ? '<img class="icon" src="' + base + iconSrc + esc(it.id) + '" alt="">' : '<div class="icon ph">VPK</div>';
    var busy = it.status === 'working' || it.status === 'queued';
    var h = '<article class="' + cls + '" data-item="' + esc(it.id) + '"><div class="card-head">' + icon +
      '<div class="card-title"><h2>' + esc(it.name) + badge + '</h2><div class="meta">' + meta.join(' · ') + '</div></div>' +
      (busy ? '' : '<button class="x" data-remove="' + esc(it.id) + '" aria-label="Remove ' + esc(it.name) + '">×</button>') + '</div>';
    var ownApp = (it.inputs || []).some(function (x) { return x.type === 'built-app' && x.state === 'ok'; });
    if (it.buildBlock && it.status !== 'done') {
      h += '<div class="note bad">' + esc(it.buildBlock) + '</div>';
    } else if (it.build && it.status !== 'done' && !ownApp) {
      var mins = it.build.minutes;
      h += '<div class="note">Built on your computer from your own disc' +
        (mins > 0 ? ' \u2014 about ' + mins + ' minute' + (mins === 1 ? '' : 's') + ' the first time' : '') + '.</div>';
    }
    var inputs = it.inputs || [];
    if (inputs.length) {
      h += '<div class="needs">';
      inputs.forEach(function (n) {
        if (n.type === 'consent' && ownApp) return; // nothing is built, so nothing to allow
        var isShader = n.type === 'shader-compiler';
        var sh = S.shader || {};
        var shaderOpen = isShader && n.state !== 'ok' && n.state !== 'skip';
        var state = n.state === 'skip' || n.state === 'ok' ? 'ok' : n.state === 'error' ? 'error' : '';
        var mark = state === 'ok' ? '✓' : state === 'error' ? '!' : '';
        var sub = n.message || (n.path ? n.path.split(/[\\/]/).pop() : (n.help || typeHelp[n.type] || (n.optional ? 'Optional' : '')));
        if (shaderOpen && !n.path && !n.message) {
          sub = sh.message || ((sh.known && !sh.present ? "Your Vita doesn't have it yet. " : '') + (n.help || typeHelp[n.type]));
        }
        if (n.optional && !n.path && n.state !== 'skip' && !isShader) sub = 'Optional · ' + sub;
        if (n.prepare && n.prepare.length && n.state === 'ok') sub += ' It will be converted for the Vita on this computer first.';
        var folderOk = n.type === 'wii-disc' || n.type === 'gc-disc' || n.type === 'party-disc' || n.type === 'nhl-game' || n.type === 'folder' || n.type === 'files' || n.type === 'file' || isShader;
        h += '<div class="need ' + state + '" data-drop-item="' + esc(it.id) + '" data-drop-input="' + esc(n.id) + '"><div class="st">' + mark + '</div>' +
          '<div class="nt"><div>' + esc(n.label) + '</div><span title="' + esc(n.path || '') + '">' + esc(sub) + '</span></div>';
        if (n.type === 'consent') {
          if (!busy && n.state !== 'ok') h += '<button class="btn small primary" data-allow-item="' + esc(it.id) + '" data-allow-input="' + esc(n.id) + '">Allow</button>';
        } else if (!busy && !(isShader && n.state === 'skip')) {
          if (shaderOpen && !n.path && (S.vita || S.drive)) {
            if (sh.helper && sh.known) h += '<button class="btn small primary" data-shadercheck>Check again</button>';
            else if (!sh.helper) h += '<button class="btn small primary" data-shaderprep>Prepare your Vita</button>';
          }
          if (n.type !== 'folder') h += '<button class="btn small" data-pick-item="' + esc(it.id) + '" data-pick-input="' + esc(n.id) + '" data-kind="file">' + (n.state === 'skip' ? 'Replace' : n.path ? 'Change' : 'Choose') + '</button>';
          if (folderOk) h += '<button class="btn small ghost" data-pick-item="' + esc(it.id) + '" data-pick-input="' + esc(n.id) + '" data-kind="folder">Folder</button>';
        }
        h += '</div>';
      });
      h += '</div>';
    }
    if (it.manualData && it.status !== 'done') {
      var data = it.gameData;
      var summary = data ? data.folder + ' → ' + data.destination + ' · ' + data.files + (data.files === 1 ? ' file' : ' files') + ' · ' + size(data.bytes) : 'Optional · For ports with a separate data folder';
      h += '<div class="need' + (data ? ' ok' : '') + '" data-drop-item="' + esc(it.id) + '" data-drop-input="manual-data">' +
        '<div class="st">' + (data ? '✓' : '') + '</div><div class="nt"><div>Game data</div><span>' + esc(summary) + '</span></div>' +
        (busy ? '' : '<button class="btn small" data-folder="' + esc(it.id) + '">' + (data ? 'Edit folder' : 'Add folder') + '</button>') + '</div>';
    }
    if (it.preserveBundled && it.bundledBytes) h += '<p class="note">Bundled data · ' + size(it.bundledBytes) + ' · Existing files will be kept</p>';
    if (app.titleId && it.art && it.art.preview) {
      var a = it.art, v = '&v=' + a.seq;
      var from = {};
      Object.keys(a.slots || {}).forEach(function (k) { from[String(a.slots[k]).split(',')[0]] = true; });
      var desc = a.custom ? 'Your artwork (' + ['icon', 'background', 'logo'].filter(function (k) { return a.slots && a.slots[k]; }).map(function (k) { return artNames[k]; }).join(', ') +
        ') from ' + Object.keys(from).join(' and ') + '. Kept for future updates.' : "The game's own bubble and LiveArea pictures";
      h += '<div class="need art-row' + (a.custom ? ' ok' : '') + '"><div class="thumbs"><img src="' + base + 'api/artpreview?id=' + esc(it.id) + '&slot=icon' + v + '" alt="">' +
        '<img class="bgthumb" src="' + base + 'api/artpreview?id=' + esc(it.id) + '&slot=background' + v + '" alt=""></div>' +
        '<div class="nt"><div>Artwork</div><span>' + esc(desc) + '</span></div>' +
        (busy ? '' : '<button class="btn small ghost" data-art="' + esc(it.id) + '">Change</button>') + '</div>';
    }
    if (it.held) h += '<div class="note bad">' + esc(it.held) + '</div>';
    if (it.notes && it.status !== 'done') h += '<div class="note">' + esc(it.notes) + '</div>';
    if (it.status === 'failed' && it.error) h += '<div class="note bad">' + esc(it.error) + '</div>';
    if (it.status === 'done' && it.result) {
      var r = it.result;
      var line = r.installed ? 'Installed on your Vita' : 'Copied to your Vita';
      var stats = r.bytes > 0 ? size(r.bytes) + ' in ' + dur(r.seconds) : 'Nothing new to send';
      if (r.skipped) stats += ' · ' + r.skipped + ' file' + (r.skipped === 1 ? '' : 's') + ' already there';
      h += '<div class="note good result"><div><b>' + line + '.</b> <span class="muted">' + stats + '</span>';
      if (r.steps && r.steps.length) {
        h += '<ol>' + r.steps.map(function (s) { return '<li>' + esc(s) + '</li>'; }).join('') + '</ol>';
      }
      h += '</div>';
      if (r.canLaunch && S.vita && S.vita.companion) h += '<button class="btn go small" data-launch="' + esc(it.id) + '">' + (it.launched ? 'Launch again' : 'Play on Vita') + '</button>';
      h += '</div>';
    }
    return h + '</article>';
  }

  function dock() {
    var items = S.items || [];
    var d = $('dock');
    if (!items.length) { d.hidden = true; return; }
    d.hidden = false;
    var ready = items.filter(function (i) { return i.status === 'ready' || i.status === 'failed'; });
    var needs = items.filter(function (i) { return i.status === 'needs'; });
    var connected = !!(S.vita || S.drive);
    var btn = $('installBtn');
    var text = '';
    if (!connected) text = S.scanning ? 'Looking for your Vita…' : 'Connect your Vita to install.';
    else if (!ready.length && needs.length) text = 'Add the missing file' + (needs.length > 1 ? 's' : '') + ' above.';
    else if (!ready.length) text = items.every(function (i) { return i.status === 'done'; }) ? 'All done. Drop another game to keep going.' : '';
    else {
      var total = 0;
      ready.forEach(function (i) { total += itemBytes(i); });
      text = ready.length + ' ready · ' + size(total) + (needs.length ? ' · ' + needs.length + ' waiting for files' : '');
      if (S.vita && total > 700 * 1048576) text += ' · Tip: USB mode is several times faster for big games';
    }
    $('dockText').textContent = text;
    btn.disabled = !connected || !ready.length || !!S.job;
    btn.textContent = ready.length > 1 ? 'Install ' + ready.length + ' games' :
      (ready.length && ready[0].same ? 'Reinstall' : ready.length && ready[0].installed ? 'Update' : 'Install');
  }

  function job() {
    var j = S.job, sheet = $('job');
    if (!j) { sheet.hidden = true; return; }
    sheet.hidden = false;
    var p = j.progress || {};
    var it = (S.items || []).filter(function (i) { return i.id === j.itemId; })[0];
    $('jobTitle').textContent = j.name || 'Preparing';
    $('jobStep').textContent = j.count > 1 ? 'Game ' + (j.index + 1) + ' of ' + j.count :
      it && it.build && p.phase === 'prepare' ? 'Building on this computer' : (it && it.installed ? 'Updating' : 'Installing');
    var icon = $('jobIcon');
    var src = it && it.app && it.app.titleId ? base + 'api/icon?id=' + it.id : '';
    if (icon.getAttribute('data-src') !== src) {
      icon.setAttribute('data-src', src);
      icon.src = src || 'logo.png';
    }
    var pct = p.total > 0 ? Math.min(100, Math.floor(p.done * 100 / p.total)) : -1;
    var meter = $('jobBar').parentNode;
    if (pct < 0 || p.phase === 'install' || p.phase === 'check') {
      meter.className = 'meter indet';
      $('jobPct').textContent = p.phase === 'install' ? '' : '';
    } else {
      meter.className = 'meter';
      $('jobBar').style.width = pct + '%';
      $('jobPct').textContent = pct + '%';
    }
    $('jobPhase').textContent = p.text || '';
    $('jobSpeed').textContent = p.speed > 0 && !p.unit ? size(p.speed) + '/s' : '';
    $('jobEta').textContent = p.eta > 0 ? dur(p.eta) + ' left' : '';
    var f = '';
    if (p.phase === 'send') f = p.files + ' of ' + p.filesTotal + ' files · ' + size(p.done) + ' of ' + size(p.total) + (p.current ? ' · ' + p.current : '');
    else if (p.unit && p.total > 0) f = p.done + ' of ' + p.total + (p.unit === 'count' ? '' : ' ' + p.unit);
    else if (p.done > 0) f = size(p.done) + (p.total > 0 ? ' of ' + size(p.total) : '');
    $('jobFile').textContent = f;
  }

  function task() {
    var t = S.task;
    if (!t && clientTask) { taskEl.hidden = false; taskEl.innerHTML = '<span>' + esc(clientTask) + '</span>'; return; }
    if (!t) { taskEl.hidden = true; return; }
    taskEl.hidden = false;
    var pct = t.total > 0 ? Math.floor(t.done * 100 / t.total) : -1;
    taskEl.innerHTML = '<span>' + esc(t.text) + (pct >= 0 ? ' · ' + pct + '%' : '…') + '</span>';
  }
  var taskEl = document.createElement('div');
  taskEl.className = 'banner';
  taskEl.hidden = true;

  var lastItems = '';
  // Apps without a usable icon get a placeholder tile.
  document.addEventListener('error', function (e) {
    var t = e.target;
    if (t && t.tagName === 'IMG' && t.closest && t.closest('.thumbs')) { t.hidden = true; return; }
    if (t && t.id === 'jobIcon') { if (t.src.indexOf('logo.png') < 0) t.src = 'logo.png'; return; }
    if (t && t.tagName === 'IMG' && t.className === 'icon') {
      var ph = document.createElement('div');
      ph.className = 'icon ph';
      ph.textContent = 'VPK';
      t.parentNode.replaceChild(ph, t);
    }
  }, true);

  function render() {
    if (!S) return;
    connection();
    banners();
    catalog();
    task();
    var items = S.items || [];
    $('add').className = 'drop' + (items.length ? ' compact' : '');
    $('dropTitle').textContent = items.length ? 'Add more' : 'Add a Vita game or app';
    $('url').placeholder = items.length ? 'GitHub or file link' : 'GitHub link, owner/repo or direct download';
    if (!items.length) browseOpen = false;
    $('library').hidden = !!items.length && !browseOpen;
    $('browse').hidden = !items.length;
    $('browse').setAttribute('aria-expanded', String(!$('library').hidden));
    $('browse').textContent = browseOpen ? 'Hide games' : 'Browse games';
    var key = JSON.stringify([items, !!S.vita, S.vita && S.vita.companion, !!S.drive, S.library, S.shader]);
    if (key !== lastItems) { lastItems = key; $('items').innerHTML = items.map(itemCard).join(''); }
    dock();
    job();
    renderArtPreview();
    document.title = S.job && S.job.progress && S.job.progress.total > 0 && S.job.progress.phase === 'send'
      ? Math.floor(S.job.progress.done * 100 / S.job.progress.total) + '% · CBOC Vita Installer' : 'CBOC Vita Installer';
  }


  // ---- artwork picker ----
  var art = { item: null, slot: 'icon', source: 'file', query: '', system: '', libretro: null, vita: null, games: null, game: null, images: null, busy: '', error: '' };
  var systems = ['Sony - PlayStation Vita', 'Sony - PlayStation Portable', 'Nintendo - Wii', 'Nintendo - GameCube', 'Sony - PlayStation 2',
    'Sony - PlayStation', 'Microsoft - Xbox 360', 'Nintendo - Nintendo DS', 'Nintendo - Nintendo 64', 'Nintendo - Game Boy Advance',
    'Nintendo - Super Nintendo Entertainment System', 'Sega - Dreamcast'];
  function artItem() { return (S && S.items || []).filter(function (i) { return i.id === art.item; })[0]; }
  function openArt(id) {
    var it = (S.items || []).filter(function (i) { return i.id === id; })[0];
    if (!it) return;
    if (art.item !== id) {
      art = { item: id, slot: 'icon', source: 'file', query: it.name, system: '', libretro: null, vita: null, games: null, game: null, images: null, busy: '', error: '' };
    }
    $('artSheet').hidden = false;
    renderArtBody();
    renderArtPreview();
  }
  var lastArtSeq = -1;
  function renderArtPreview() {
    var it = artItem();
    if ($('artSheet').hidden || !it || !it.art) return;
    $('artTitle').textContent = 'Artwork · ' + it.name;
    if (it.art.seq !== lastArtSeq) {
      lastArtSeq = it.art.seq;
      var q = base + 'api/artpreview?id=' + encodeURIComponent(it.id) + '&v=' + it.art.seq + '&slot=';
      $('artBubble').src = q + 'icon';
      $('artBg').src = q + 'background';
      $('artGate').src = q + 'startup';
    }
    var from = it.art.slots && it.art.slots[art.slot];
    $('artCurrent').innerHTML = 'Now: ' + (from ? esc(from) + ' <button class="btn small ghost" data-artclear>Remove</button>' :
      (art.slot === 'logo' ? 'none (the start image uses the game\'s own picture)' : 'the game\'s own picture'));
    Array.prototype.forEach.call(document.querySelectorAll('#artSlots .tab'), function (b) { b.classList.toggle('sel', b.dataset.slot === art.slot); });
    Array.prototype.forEach.call(document.querySelectorAll('#artSources .tab'), function (b) { b.classList.toggle('sel', b.dataset.source === art.source); });
  }
  function grid(cands) {
    var list = (cands || []).filter(function (c) { return c.slot === art.slot; });
    if (!list.length) {
      return '<p class="muted">' + (art.slot === 'logo' ? 'No logos here. Try SteamGridDB, or use your own picture.' : 'Nothing for this slot here. Try another tab or source.') + '</p>';
    }
    var cls = art.slot === 'background' ? ' wide' : art.slot === 'logo' ? ' logos wide' : '';
    return '<div class="art-grid' + cls + '">' + list.map(function (c) {
      var label = c.source === 'steamgriddb' ? 'SteamGridDB' + (c.credit ? ' · ' + c.credit : '') : c.source === 'vita' ? c.title : 'libretro · ' + c.kind;
      var from = c.source === 'steamgriddb' ? 'SteamGridDB' : c.source === 'vita' ? 'Your Vita' : 'libretro-thumbnails';
      return '<button type="button" data-artpick-url="' + esc(c.url) + '" data-artpick-label="' + esc(from + ', ' + c.title) + '" title="' + esc(c.title) + '">' +
        '<img loading="lazy" src="' + base + 'api/artthumb?u=' + encodeURIComponent(c.thumb) + '" alt=""><span>' + esc(label) + '</span></button>';
    }).join('') + '</div>';
  }
  function renderArtBody() {
    var b = $('artBody'), h = '';
    var status = art.busy ? '<p class="muted">' + esc(art.busy) + '</p>' : art.error ? '<p class="note bad">' + esc(art.error) + '</p>' : '';
    if (art.source === 'file') {
      h = '<div class="drop-art" id="artDrop"><p>Drop a picture here (PNG or JPEG), or</p><button class="btn" type="button" data-artfile>Choose picture</button>' +
        '<p class="muted small">It is cropped to fit: the bubble is round, the background is wide.</p></div>' + status;
    } else if (art.source === 'libretro') {
      h = '<form class="url" data-artform="libretro"><select id="artSystem" aria-label="System"><option value="">Best guess</option>' +
        systems.map(function (x) { return '<option' + (x === art.system ? ' selected' : '') + ' value="' + esc(x) + '">' + esc(x.replace(/^[^-]+ - /, '')) + '</option>'; }).join('') +
        '</select><input id="artQuery" value="' + esc(art.query) + '" aria-label="Game name"><button class="btn" type="submit">Search</button></form>' + status +
        (art.libretro ? grid(art.libretro) : (art.busy ? '' : '<p class="muted small">Box art, title screens and screenshots from the libretro-thumbnails project. No account needed.</p>'));
    } else if (art.source === 'vita') {
      h = '<p class="muted small">Screenshots you took in this game (PS + Start), and pictures the game made of itself, copied from your Vita over Wi-Fi. <button class="linkish" type="button" data-artvita>Look again</button></p>' + status +
        (art.vita ? grid(art.vita) : '');
    } else {
      if (!S.steamGrid) {
        h = '<p>SteamGridDB has icons, wide backgrounds and logos for most games. It needs your own free API key:</p>' +
          '<ol class="small"><li>Sign in at <button class="linkish" type="button" data-openx="https://www.steamgriddb.com/profile/preferences/api">steamgriddb.com</button> (with Steam).</li>' +
          '<li>Go to <b>Preferences › API</b> and copy your key.</li></ol>' +
          '<form class="url" data-artkey><input id="artKey" type="password" placeholder="Paste your API key" aria-label="SteamGridDB API key" autocomplete="off"><button class="btn primary" type="submit">Save key</button></form>' +
          '<p class="muted small">The key stays on this computer.</p>' + status;
      } else {
        h = '<form class="url" data-artform="steamgriddb"><input id="artQuery" value="' + esc(art.query) + '" aria-label="Game name"><button class="btn" type="submit">Search</button></form>';
        if (art.games) {
          h += '<div class="games">' + art.games.slice(0, 12).map(function (g) {
            return '<button type="button" class="tab' + (art.game && art.game.id === g.id ? ' sel' : '') + '" data-sgdbgame="' + g.id + '" data-sgdbname="' + esc(g.name) + '">' + esc(g.name) + (g.year ? ' (' + g.year + ')' : '') + '</button>';
          }).join('') + '</div>';
        }
        h += status + (art.images ? grid(art.images) : '') +
          '<p class="muted small">Pictures by the SteamGridDB community. <button class="linkish" type="button" data-artkeyclear>Change API key</button></p>';
      }
    }
    b.innerHTML = h;
  }
  function artSearch(source, query, system) {
    art.busy = 'Searching…'; art.error = '';
    if (source === 'libretro') art.libretro = null;
    if (source === 'vita') { art.vita = null; art.busy = 'Looking on your Vita…'; }
    if (source === 'steamgriddb') { art.games = null; art.game = null; art.images = null; }
    if (source === 'steamgriddb-game') art.images = null;
    renderArtBody();
    return fetch(base + 'api/artsearch', { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'cboc' },
      body: JSON.stringify({ item: art.item, kind: source, query: query, system: system || '' }) })
      .then(function (r) { return r.json(); })
      .then(function (j) {
        art.busy = '';
        if (j.error) { art.error = j.error; }
        else if (source === 'libretro') art.libretro = j.candidates || [];
        else if (source === 'vita') art.vita = j.candidates || [];
        else if (source === 'steamgriddb') {
          art.games = j.games || [];
          if (art.games.length) { art.game = art.games[0]; return artSearch('steamgriddb-game', String(art.games[0].id), art.games[0].name); }
        } else art.images = j.candidates || [];
        renderArtBody();
      }).catch(function () { art.busy = ''; art.error = 'The search did not work. Check your internet connection.'; renderArtBody(); });
  }
  function artSet(body) {
    art.error = '';
    return api('artset', body).then(function (j) { if (j && j.error) { art.error = j.error; renderArtBody(); } });
  }
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (f.dataset && f.dataset.artform) {
      e.preventDefault();
      art.query = $('artQuery').value.trim();
      if (f.dataset.artform === 'libretro') { art.system = $('artSystem').value; artSearch('libretro', art.query, art.system); }
      else artSearch('steamgriddb', art.query);
    } else if (f.dataset && f.dataset.artkey !== undefined) {
      e.preventDefault();
      var k = $('artKey').value.trim();
      if (!k) return;
      art.busy = 'Checking the key…'; art.error = ''; renderArtBody();
      api('artkey', { key: k }).then(function (j) {
        art.busy = '';
        if (j && j.error) { art.error = j.error; renderArtBody(); return; }
        S.steamGrid = true; renderArtBody(); artSearch('steamgriddb', art.query);
      });
    }
  });

  // ---- actions ----
  var browseOpen = false, pending = null, dataItem = null;
  function projectLink(repo, text) {
    if (!/^[\w.-]+\/[\w.-]+$/.test(repo)) return esc(text);
    return '<a class="linkish" href="https://github.com/' + esc(repo) + '" target="_blank" rel="noopener noreferrer">' + esc(text) + '</a>';
  }
  $('browse').onclick = function () { browseOpen = !browseOpen; render(); if (browseOpen) $('library').scrollIntoView({block: 'nearest'}); };

  function getProject(url) {
    localNotice = null;
    $('urlSubmit').disabled = true;
    api('url', { url: url }).then(function (j) {
      $('urlSubmit').disabled = false;
      if (!j || !j.ok) return;
      if (!j.choices) { if ($('url').value.trim() === url) $('url').value = ''; browseOpen = false; render(); return; }
      pending = j;
      pending.source = url;
      $('packageRepo').innerHTML = projectLink(j.repo, j.repo) + ' · ' + esc(j.tag);
      $('packageError').textContent = '';
      $('packages').innerHTML = j.choices.map(function (file, i) {
        var kind = /\.vpk$/i.test(file.name) ? 'Vita app' : /^(gamefiles|data|assets|files)[-_.]/i.test(file.name) ? 'Extra files' : 'ZIP archive';
        if (kind === 'Extra files' && j.choices.some(function (f) { return /\.vpk$/i.test(f.name); }) &&
            file.browser_download_url.indexOf('https://github.com/' + j.repo + '/releases/download/') === 0) {
          return '<a class="btn asset" href="' + esc(file.browser_download_url) + '" target="_blank" rel="noopener noreferrer"><b>' + esc(file.name) + '</b><span class="muted small">Download extra files</span></a>';
        }
        return '<button type="button" class="btn asset" data-package="' + i + '"><b>' + esc(file.name) + '</b><span class="muted small">' + kind + (file.size ? ' · ' + size(file.size) : '') + '</span></button>';
      }).join('');
      $('packageSheet').hidden = false;
      $('packages').firstElementChild.focus();
    });
  }
  function selectPackage(i) {
    var job = pending;
    if (!job || !job.choices[i] || job.busy) return;
    job.busy = true;
    $('packageError').textContent = '';
    $('packages').hidden = true;
    $('packageTitle').textContent = 'Downloading…';
    api('selectrelease', { url:job.repo, label:job.tag, input:job.choices[i].name }).then(function (j) {
      job.busy = false;
      $('packages').hidden = false;
      $('packageTitle').textContent = 'Choose a download';
      if (job !== pending) return;
      if (!j || !j.ok) { $('packageError').textContent = (j && j.error) || 'Download failed'; return; }
      if ($('url').value.trim() === job.source) $('url').value = '';
      localNotice = null; browseOpen = false; closeSheets(); render();
    });
  }
  function editData(id) {
    dataItem = (S.items || []).filter(function (it) { return it.id === id; })[0];
    if (!dataItem) return;
    var d = dataItem.gameData;
    $('dataTitle').textContent = d ? 'Edit game data' : 'Add game data';
    $('dataGame').textContent = dataItem.name + (d ? ' · ' + d.folder : '');
    $('destination').value = d && d.destination !== 'ux0:data/' + d.folder ? d.destination.slice('ux0:data/'.length) : '';
    $('dataSubmit').textContent = d ? 'Save' : 'Choose folder';
    $('dataPick').hidden = $('detach').hidden = !d;
    $('dataError').textContent = '';
    $('dataSheet').hidden = false;
    $('destination').focus();
  }
  function dataAction(action) {
    var current = dataItem;
    if (!current) return;
    $('dataError').textContent = '';
    api(action,{ kind:'folder', item:current.id, input:'manual-data', label:$('destination').value.trim() }).then(function (j) {
      if (current !== dataItem || (j && j.cancelled)) return;
      if (!j || !j.ok) { $('dataError').textContent = (j && j.error) || 'Folder not added.'; return; }
      localNotice = null; closeSheets(); render();
    });
  }
  $('dataForm').onsubmit = function (e) { e.preventDefault(); dataAction(dataItem && dataItem.gameData ? 'datapath' : 'pick'); };
  $('dataPick').onclick = function () { dataAction('pick'); };
  $('detach').onclick = function () { dataAction('cleardata'); };
  document.addEventListener('click', function (e) {
    var t = e.target.closest ? e.target.closest('button') : null;
    if (!t) return;
    var d = t.dataset;
    if (d.forget) { api('forgetrepo', { url: d.forget }); return; }
    if (d.package !== undefined) { selectPackage(+d.package); return; }
    if (d.folder) { editData(d.folder); return; }
    if (d.art) { openArt(d.art); return; }
    if (d.slot) { art.slot = d.slot; renderArtBody(); renderArtPreview(); return; }
    if (d.source) {
      art.source = d.source; art.error = ''; renderArtBody(); renderArtPreview();
      if (d.source === 'libretro' && !art.libretro) artSearch('libretro', art.query, art.system);
      if (d.source === 'vita' && !art.vita) artSearch('vita', '');
      if (d.source === 'steamgriddb' && S.steamGrid && !art.games) artSearch('steamgriddb', art.query);
      return;
    }
    if (d.artvita !== undefined) { artSearch('vita', ''); return; }
    if (d.artpickUrl) { artSet({ item: art.item, input: art.slot, url: d.artpickUrl, label: d.artpickLabel }); return; }
    if (d.artfile !== undefined) { api('pick', { item: art.item, input: 'art:' + art.slot, kind: 'file' }); return; }
    if (d.artclear !== undefined) { artSet({ item: art.item, input: art.slot }); return; }
    if (d.sgdbgame) { art.game = { id: +d.sgdbgame, name: d.sgdbname }; artSearch('steamgriddb-game', d.sgdbgame, d.sgdbname); return; }
    if (d.artkeyclear !== undefined) { api('artkey', { key: '' }).then(function () { S.steamGrid = false; art.games = art.images = null; renderArtBody(); }); return; }
    if (d.openx) { api('open', { url: d.openx }); return; }
    if (d.remove) api('remove', { item: d.remove });
    else if (d.pickItem) api('pick', { item: d.pickItem, input: d.pickInput, kind: d.kind });
    else if (d.launch) api('launch', { item: d.launch });
    else if (d.shaderprep !== undefined) api('shaderprep');
    else if (d.shadercheck !== undefined) api('shadercheck');
    else if (d.allowItem) api('input', { item: d.allowItem, input: d.allowInput, path: 'yes' });
    else if (d.get) { getProject('https://github.com/' + d.get); }
    else if (d.open) api('open', { url: d.open });
    else if (d.selfupdate !== undefined) {
      updating = true; render();
      api('selfupdate').then(function (j) { if (!j || !j.ok) { updating = false; render(); } });
    }
    else if (d.dismiss !== undefined) { localNotice = null; api('dismiss'); render(); }
    else if (d.host) { api('connect', { host: d.host }); }
    else if (d.drive) { api('connect', { drive: d.drive }); }
    else if (d.close !== undefined) closeSheets();
  });
  $('pickFile').onclick = function () { api('pick', { kind: 'file' }); };
  $('pickFolder').onclick = function () { api('pick', { kind: 'folder' }); };
  $('pickDrive').onclick = function () { api('pick', { kind: 'drive' }).then(closeSheets); };
  $('artAuto').onchange = function () { api('artauto', { path: this.checked ? 'on' : 'off' }); };
  $('artRefresh').onclick = function () {
    var b = this; b.disabled = true;
    api('artrefresh').then(function () { b.disabled = !S.vita; closeSheets(); });
  };
  $('installBtn').onclick = function () { localNotice = null; api('install'); };
  $('stopBtn').onclick = function () { api('cancel'); };
  $('quitBtn').onclick = function () {
    api('quit').then(function () { document.body.innerHTML = '<main><h1>Closed</h1><p class="muted">You can close this tab.</p></main>'; });
  };
  $('conn').onclick = function () { $('connSheet').hidden = false; api('scan'); };
  $('urlForm').onsubmit = function (e) {
    e.preventDefault();
    var v = $('url').value.trim();
    if (v) getProject(v);
  };
  $('hostForm').onsubmit = function (e) {
    e.preventDefault();
    var v = $('host').value.trim();
    if (v) api('connect', { host: v }).then(function (j) { if (j && j.ok) closeSheets(); });
  };
  function closeSheets() {
    $('connSheet').hidden = $('artSheet').hidden = $('packageSheet').hidden = $('dataSheet').hidden = true;
    pending = dataItem = null;
  }
  ['packageSheet','dataSheet'].forEach(function (id) { $(id).onclick = function (e) { if (e.target === $(id)) closeSheets(); }; });
  $('connSheet').addEventListener('click', function (e) { if (e.target === $('connSheet')) closeSheets(); });
  $('artSheet').addEventListener('click', function (e) { if (e.target === $('artSheet')) closeSheets(); });
  $('artReset').onclick = function () { artSet({ item: art.item, input: 'all' }); };
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') closeSheets(); });

  // ---- drag and drop ----
  var overlay = $('overlay'), depth = 0;
  function hasFiles(e) {
    var t = e.dataTransfer && e.dataTransfer.types;
    return t && Array.prototype.indexOf.call(t, 'Files') >= 0;
  }
  document.addEventListener('dragenter', function (e) { if (!hasFiles(e)) return; e.preventDefault(); depth++; overlay.hidden = false; });
  document.addEventListener('dragleave', function () { depth = Math.max(0, depth - 1); if (!depth) overlay.hidden = true; });
  document.addEventListener('dragover', function (e) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    var row = e.target.closest ? e.target.closest('[data-drop-item]') : null;
    Array.prototype.forEach.call(document.querySelectorAll('.need.dragover'), function (n) { if (n !== row) n.classList.remove('dragover'); });
    if (row) row.classList.add('dragover');
    overlay.firstChild.textContent = !$('artSheet').hidden ? 'Drop to use as the ' + artNames[art.slot] : row ? 'Drop to use for this game' : 'Drop to add';
  });
  document.addEventListener('drop', function (e) {
    if (!hasFiles(e)) return;
    e.preventDefault();
    depth = 0;
    overlay.hidden = true;
    var row = e.target.closest ? e.target.closest('[data-drop-item]') : null;
    if (!$('artSheet').hidden) row = { dataset: { dropItem: art.item, dropInput: 'art:' + art.slot } }; // a picture for the artwork
    if (!$('dataSheet').hidden && dataItem) row = { dataset: {dropItem:dataItem.id, dropInput:'manual-data', destination:$('destination').value.trim()} };
    else if (row && row.dataset.dropInput === 'manual-data') {
      var item = S.items.filter(function (it) { return it.id === row.dataset.dropItem; })[0];
      var old = item && item.gameData;
      if (old && old.destination !== 'ux0:data/' + old.folder) row = {dataset:{dropItem:item.id,dropInput:'manual-data',destination:old.destination.slice('ux0:data/'.length)}};
    }
    Array.prototype.forEach.call(document.querySelectorAll('.need.dragover'), function (n) { n.classList.remove('dragover'); });
    var dt = e.dataTransfer, list = [];
    for (var i = 0; i < dt.files.length; i++) {
      var entry = dt.items && dt.items[i] && dt.items[i].webkitGetAsEntry ? dt.items[i].webkitGetAsEntry() : null;
      list.push({ file: dt.files[i], entry: entry });
    }
    list.reduce(function (p, x) {
      return p.then(function () {
        if (row && row.dataset.dropInput === 'manual-data' && (!x.entry || !x.entry.isDirectory || list.length !== 1)) {
          if (!$('dataSheet').hidden) $('dataError').textContent = 'Drop one extracted folder here.';
          else showNotice('Drop one extracted folder on the Game data row.', true);
          return;
        }
        return x.entry && x.entry.isDirectory ? uploadFolder(x.entry, row) : upload(x.file, row);
      });
    }, Promise.resolve()).then(function () { clientTask = null; render(); });
  });

  // Finish reading the directory before starting a drop. A skipped entry
  // would leave an incomplete folder that could still look valid.
  var clientTask = null;
  function walk(entry, out) {
    if (entry.isFile) {
      if (/^(\.DS_Store|\._.*)$/.test(entry.name)) return Promise.resolve();
      return new Promise(function (ok, fail) {
        entry.file(function (f) { out.push({ file: f, path: entry.fullPath.replace(/^\//, '') }); ok(); }, fail);
      });
    }
    var reader = entry.createReader();
    return new Promise(function (ok, fail) {
      var all = [];
      (function more() {
        reader.readEntries(function (batch) {
          if (!batch.length) {
            all.reduce(function (p, c) { return p.then(function () { return walk(c, out); }); }, Promise.resolve()).then(ok, fail);
            return;
          }
          all = all.concat(Array.prototype.slice.call(batch));
          more();
        }, fail);
      })();
    });
  }
  function uploadFolder(entry, row) {
    var files = [];
    clientTask = 'Reading ' + entry.name + '…';
    render();
    return Promise.resolve().then(function () { return walk(entry, files); }).then(function () {
      var data = new FormData();
      files.forEach(function (x) {
        data.append('meta', JSON.stringify({ path: x.path, size: x.file.size, modified: x.file.lastModified || 0 }));
        data.append('file', x.file);
      });
      var q = 'folder=' + encodeURIComponent(entry.name) + '&count=' + files.length;
      if (row) q += '&item=' + encodeURIComponent(row.dataset.dropItem) + '&input=' + encodeURIComponent(row.dataset.dropInput);
      if (row && row.dataset.destination) q += '&destination=' + encodeURIComponent(row.dataset.destination);
      return new Promise(function (ok, fail) {
        var xhr = new XMLHttpRequest();
        xhr.open('POST', base + 'api/upload?' + q);
        xhr.setRequestHeader('X-Requested-With', 'cboc');
        xhr.responseType = 'json';
        xhr.upload.onprogress = function (e) {
          if (!e.lengthComputable || !e.total) return;
          clientTask = 'Reading ' + entry.name + ' · ' + Math.floor(e.loaded * 100 / e.total) + '%';
          task();
        };
        xhr.onload = function () { ok(xhr.response); };
        xhr.onerror = xhr.onabort = fail;
        xhr.send(data);
      });
    }).then(function (j) {
      clientTask = null;
      if (j && j.error) { showNotice(j.error, true); if (!$('dataSheet').hidden) $('dataError').textContent = j.error; }
      else if (j && j.ok) { if (row && row.dataset.dropInput === 'manual-data') closeSheets(); localNotice = null; render(); }
      else showNotice('Could not read the folder ' + entry.name + '.', true);
    }).catch(function () { clientTask = null; showNotice('Could not read the folder ' + entry.name + '.', true); });
  }
  function upload(f, row) {
    var q = 'name=' + encodeURIComponent(f.name) + '&modified=' + (f.lastModified || '');
    if (row) q += '&item=' + encodeURIComponent(row.dataset.dropItem) + '&input=' + encodeURIComponent(row.dataset.dropInput);
    return fetch(base + 'api/upload?' + q, { method: 'POST', headers: { 'X-Requested-With': 'cboc' }, body: f })
      .then(function (r) { return r.json(); })
      .then(function (j) { if (j && j.error) showNotice(j.error, true); else localNotice = null; render(); })
      .catch(function () { showNotice('Could not read ' + f.name + '.', true); });
  }

  $('notice').parentNode.insertBefore(taskEl, $('notice').nextSibling);
  if (!Element.prototype.closest) {
    Element.prototype.closest = function (s) {
      var el = this;
      while (el && el.nodeType === 1) { if (el.matches ? el.matches(s) : el.msMatchesSelector(s)) return el; el = el.parentElement; }
      return null;
    };
  }
  connect();
})();
