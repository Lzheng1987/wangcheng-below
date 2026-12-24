/* 王城之下 · 核心：状态、接口、房间大厅、顶栏与面板框架 */
(function () {
  'use strict';
  const WC = (window.WC = {});
  const S = (WC.S = {
    token: localStorage.getItem('wc_token') || '',
    name: localStorage.getItem('wc_name') || '',
    map: null, chars: [], charById: {}, cityById: {}, cityState: {},
    state: null, clockOff: 0, es: null,
    tab: 'city', panelOpen: false, sig: '', sigTab: '',
    selCity: 0, marchGid: 0, entered: false, finishKey: '', notified: 0,
  });
  const $ = (s, r) => (r || document).querySelector(s);
  const $$ = (s, r) => Array.from((r || document).querySelectorAll(s));
  const ESC = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
  WC.$ = $; WC.$$ = $$;
  WC.esc = (s) => String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ESC[c]);
  WC.fmt = (n) => Math.floor(n || 0).toLocaleString('en-US');
  WC.rarity = (r) => ['', '凡品', '良将', '名将'][r] || '';
  WC.tierName = (t) => ['', '县城', '郡城', '州城'][t] || '';
  WC.now = () => Date.now() + S.clockOff;
  WC.toast = (msg, err) => {
    const d = document.createElement('div');
    d.className = 'toast' + (err ? ' err' : '');
    d.textContent = msg;
    $('#toast').appendChild(d);
    setTimeout(() => d.remove(), 2600);
  };

  /* —— 接口 —— */
  async function api(path, body) {
    const opt = { method: body !== undefined ? 'POST' : 'GET', headers: {} };
    if (S.token) opt.headers['X-Token'] = S.token;
    if (body !== undefined) {
      opt.headers['Content-Type'] = 'application/json';
      opt.body = JSON.stringify(body);
    }
    let r;
    try { r = await fetch(path, opt); } catch (e) { throw new Error('网络连接失败'); }
    const j = await r.json().catch(() => ({ ok: false, error: '服务器响应异常' }));
    if (r.status === 401) { leaveRoom(); throw new Error(j.error || '登录已失效'); }
    if (!r.ok || j.ok === false) throw new Error(j.error || '操作失败');
    return j;
  }
  WC.api = api;
  // 执行一个改变状态的操作；成功返回 true
  WC.act = async (path, body) => {
    try {
      const j = await api(path, body || {});
      if (j.state) WC.setState(j.state);
      if (j.msg) WC.toast(j.msg);
      return true;
    } catch (e) {
      WC.toast(e.message, true);
      return false;
    }
  };

  /* —— 会话 —— */
  function saveSession(token, name) {
    S.token = token;
    localStorage.setItem('wc_token', token);
    if (name) { S.name = name; localStorage.setItem('wc_name', name); }
  }
  function closeSSE() { if (S.es) { S.es.close(); S.es = null; } }
  function leaveRoom() {
    closeSSE();
    S.token = ''; S.state = null; S.entered = false; S.finishKey = '';
    localStorage.removeItem('wc_token');
    WC.closeModal();
    showLobby();
    refreshRooms();
  }
  WC.leaveRoom = leaveRoom;
  function startSSE() {
    closeSSE();
    if (!S.token) return;
    const es = new EventSource('/api/events?token=' + encodeURIComponent(S.token));
    es.onmessage = (e) => { try { WC.setState(JSON.parse(e.data)); } catch (_) {} };
    S.es = es;
  }

  /* —— 状态 —— */
  WC.setState = (st) => {
    S.state = st;
    st.reports = st.reports || [];
    st.marches = st.marches || [];
    if (st.me) st.me.groups = st.me.groups || [];
    S.clockOff = st.now - Date.now();
    S.cityState = {};
    for (const c of st.cities) S.cityState[c.id] = c;
    const status = st.room.status;
    if (status === 'waiting') { showLobby(); renderLobby(); WC.closeModal(); return; }
    // 首次进入或从等待/重开状态回到对局时都要恢复游戏界面
    if (!S.entered || $('#game').classList.contains('hidden')) enterGame();
    renderTop();
    renderPanel();
    if (WC.Map) WC.Map.dirty = true;
    notifyReports();
    if (status === 'finished') {
      const key = st.room.code + ':' + st.room.winner;
      if (S.finishKey !== key) { S.finishKey = key; showFinish(); }
    }
  };
  WC.player = (pid) => (S.state ? S.state.room.players.find((p) => p.id === pid) : null);
  WC.myCityIds = () => (S.state ? S.state.cities.filter((c) => c.owner === S.state.me.id).map((c) => c.id) : []);

  function notifyReports() {
    const st = S.state, reps = st.reports || [];
    if (!reps.length) return;
    const top = reps[0];
    if (top.id <= S.notified) return;
    S.notified = top.id;
    if (top.attPid === st.me.id || top.defPid === st.me.id) {
      const mine = top.attPid === st.me.id;
      const foe = mine ? top.defName : top.attName;
      WC.toast((mine ? '我军出征 ' : '敌军来袭 ') + top.cityName + '，与 ' + foe + ' 交战');
    }
  }

  /* —— 界面切换 —— */
  function showLobby() { $('#game').classList.add('hidden'); $('#lobby').classList.remove('hidden'); }
  function showGame() { $('#lobby').classList.add('hidden'); $('#game').classList.remove('hidden'); }
  function enterGame() {
    S.entered = true;
    showGame();
    if (!S.es) startSSE();
    const st = S.state;
    if (st.me.groups.length && !S.selCity) S.selCity = st.me.groups[0].city;
    if (!S.selCity) { const ids = WC.myCityIds(); S.selCity = ids.length ? ids[0] : 1; }
    S.tab = 'city';
    if (window.matchMedia('(min-width:900px)').matches) S.panelOpen = true;
    $('#panel').classList.toggle('open', S.panelOpen);
    renderTabs();
    WC.Map.init($('#map'));
    WC.Map.focusCity(S.selCity, true);
  }

  /* —— 顶栏 —— */
  function renderTop() {
    const me = S.state.me;
    $('#me-name').textContent = me.name;
    $('#me-dot').style.background = me.color;
    $('#room-code').textContent = '房 ' + S.state.room.code;
    $('#r-silver').textContent = WC.fmt(me.silver);
    $('#r-grain').textContent = WC.fmt(me.grain);
    $('#r-pop').innerHTML = WC.fmt(me.pop) + '<span class="cap"> / ' + WC.fmt(me.popCap) + '</span>';
    $('#r-silver-rate').textContent = '+' + me.rates.silver + '/秒';
    $('#r-grain-rate').textContent = '+' + me.rates.grain + '/秒';
    $('#r-pop-rate').textContent = '+' + me.rates.pop + '/秒';
  }

  /* —— 标签与面板 —— */
  const TABS = [['city', '城', '城池'], ['recruit', '募', '招募'], ['army', '军', '军团'], ['report', '报', '战报'], ['faction', '势', '势力']];
  function renderTabs() {
    const st = S.state;
    let badge = 0;
    if (st && st.reports) badge = st.reports.filter((r) => r.id > S.notified).length;
    $('#tabbar').innerHTML = TABS.map((t) =>
      `<button class="tab-btn${S.tab === t[0] ? ' on' : ''}" data-tab="${t[0]}"><span class="ico">${t[1]}</span><span>${t[2]}</span>` +
      (t[0] === 'report' && badge ? `<i class="badge">${badge}</i>` : '') + '</button>'
    ).join('');
  }
  WC.renderTabs = renderTabs;
  WC.openPanel = (tab) => {
    if (tab) S.tab = tab;
    S.panelOpen = true;
    $('#panel').classList.add('open');
    renderTabs();
    renderPanel(true);
  };
  WC.closePanel = () => { S.panelOpen = false; $('#panel').classList.remove('open'); };
  function renderPanel(force) {
    const p = WC.Panels && WC.Panels[S.tab];
    if (!p || !S.state) return;
    const sig = p.sig ? p.sig() : '';
    const same = S.sigTab === S.tab;
    if (!force && same && sig === S.sig) { if (p.patch) p.patch(); return; }
    S.sig = sig; S.sigTab = S.tab;
    const body = $('#panel-body'), sc = body.scrollTop;
    $('#panel-title').textContent = p.title;
    body.innerHTML = p.render();
    if (same) body.scrollTop = sc;
    if (p.patch) p.patch();
  }
  WC.renderPanel = renderPanel;
  WC.selectCity = (id, open) => {
    S.selCity = id;
    S.marchGid = 0;
    if (WC.Map) WC.Map.dirty = true;
    if (open !== false) WC.openPanel('city');
    else renderPanel(true);
  };

  /* —— 弹窗 —— */
  WC.modal = (title, body, foot) => {
    $('#modal').innerHTML =
      `<div class="modal-box"><div class="modal-head"><span>${WC.esc(title)}</span><button class="icon-btn" data-close aria-label="关闭">✕</button></div>` +
      `<div class="modal-body">${body}</div>` + (foot ? `<div class="modal-foot">${foot}</div>` : '') + '</div>';
    $('#modal').classList.remove('hidden');
  };
  WC.closeModal = () => { $('#modal').classList.add('hidden'); $('#modal').innerHTML = ''; };

  /* —— 大厅 —— */
  function getName() {
    const el = $('#in-name'), v = el.value.trim();
    if (!v) { WC.toast('请先输入名号', true); el.focus(); return ''; }
    S.name = v; localStorage.setItem('wc_name', v);
    return v;
  }
  async function join(code) {
    const name = getName(); if (!name) return;
    try {
      const j = await api('/api/room/join', { code, name });
      saveSession(j.token, name);
      await enterRoom();
    } catch (e) { WC.toast(e.message, true); }
  }
  async function enterRoom() {
    try {
      const j = await api('/api/state');
      WC.setState(j.state);
      startSSE();
    } catch (e) { WC.toast(e.message, true); }
  }
  async function refreshRooms() {
    try {
      const j = await api('/api/rooms');
      const box = $('#room-list');
      box.innerHTML = j.rooms.length
        ? j.rooms.map((r) => `<div class="room-item"><b>${WC.esc(r.code)}</b><span class="grow">${WC.esc(r.host)}</span><span class="tag">${r.count}/4</span><button class="btn sm" data-code="${WC.esc(r.code)}">加入</button></div>`).join('')
        : '<div class="empty">暂无房间，可创建一个</div>';
    } catch (e) { $('#room-list').innerHTML = '<div class="empty">无法连接服务器</div>'; }
  }
  function renderLobby() {
    const st = S.state, me = st.me;
    $('#lobby-form').classList.add('hidden');
    $('#waiting').classList.remove('hidden');
    $('#wait-code').textContent = st.room.code;
    $('#wait-players').innerHTML = st.room.players.map((p) =>
      `<div class="wait-p"><i class="dot" style="background:${p.color}"></i><span class="grow">${WC.esc(p.name)}</span>` +
      (p.id === st.room.hostId ? '<span class="tag r3">房主</span>' : '') + (p.online ? '<span class="tag">在线</span>' : '<span class="tag">离线</span>') + '</div>'
    ).join('');
    const host = me.id === st.room.hostId;
    $('#btn-start').classList.toggle('hidden', !host);
    $('#wait-hint').textContent = host ? (st.room.players.length < 4 ? '你是房主，可随时开局；其他玩家输入房间码即可加入。' : '四人已齐，请开局。') : '等待房主开局…';
  }
  function bindLobby() {
    $('#in-name').value = S.name;
    $('#btn-create').onclick = async () => {
      const name = getName(); if (!name) return;
      try {
        const j = await api('/api/room/create', { name });
        saveSession(j.token, name);
        await enterRoom();
      } catch (e) { WC.toast(e.message, true); }
    };
    $('#btn-join').onclick = () => { const c = $('#in-code').value.trim().toUpperCase(); if (c.length !== 4) { WC.toast('请输入 4 位房间码', true); return; } join(c); };
    $('#in-code').addEventListener('keydown', (e) => { if (e.key === 'Enter') $('#btn-join').click(); });
    $('#btn-refresh').onclick = refreshRooms;
    $('#btn-start').onclick = () => WC.act('/api/room/start');
    $('#btn-leave').onclick = leaveRoom;
    $('#room-list').onclick = (e) => { const b = e.target.closest('[data-code]'); if (b) join(b.dataset.code); };
  }

  function showFinish() {
    const st = S.state, w = WC.player(st.room.winner);
    const host = st.me.id === st.room.hostId;
    WC.modal('天下一统', `<div style="text-align:center;padding:10px 0"><div style="font-size:34px;letter-spacing:6px;color:var(--red2)">${WC.esc(w ? w.name : '群雄')} 胜</div><p class="hint">${w && w.id === st.me.id ? '你已占尽天下城池！' : '胜败乃兵家常事，可重整旗鼓再战。'}</p></div>`,
      (host ? '<button class="btn primary" id="m-restart">再战一局</button>' : '') + '<button class="btn ghost" data-close>观战</button>');
    const b = $('#m-restart');
    if (b) b.onclick = async () => { if (await WC.act('/api/room/restart')) WC.closeModal(); };
  }
  WC.showFinish = showFinish;

  function showMenu() {
    const st = S.state, me = st.me, host = me.id === st.room.hostId;
    const body =
      `<div class="info-line">房间码 <b>${WC.esc(st.room.code)}</b>　名号 <b>${WC.esc(me.name)}</b></div>` +
      `<div class="sec"><div class="sec-title">天下形势</div>` +
      st.room.players.map((p) => `<div class="info-line"><i class="dot" style="background:${p.color}"></i> <b>${WC.esc(p.name)}</b>　城池 ${p.cities}　胜 ${p.wins}　负 ${p.losses}${p.alive ? '' : '　<span class="lose">已出局</span>'}</div>`).join('') +
      `<div class="info-line">天下共 ${st.room.total} 城，已占 ${WC.myCityIds().length} 城。</div></div>` +
      `<div class="sec"><div class="sec-title">规则要略</div><div class="info-line">城池每秒产出银两、粮草、人口；升级银两坊、农田、民居可提高产出，升级城防可提高守军战力。招募人物后编入六人军团，募兵补满兵力（每兵消耗 1 人口、1 银两、1 粮草）。军团需满 6 人且人人有兵，方可出征有栈道相连的城池。守方城防每级伤害 +5%、承伤 -3%。</div></div>`;
    const foot = (st.room.status === 'finished' && host ? '<button class="btn primary" id="m-restart">再战一局</button>' : '') +
      '<button class="btn" id="m-refresh">刷新</button><button class="btn ghost" id="m-leave">退出房间</button>';
    WC.modal('菜单', body, foot);
    const r = $('#m-restart');
    if (r) r.onclick = async () => { if (await WC.act('/api/room/restart')) WC.closeModal(); };
    $('#m-refresh').onclick = async () => { try { const j = await api('/api/state'); WC.setState(j.state); WC.closeModal(); } catch (e) { WC.toast(e.message, true); } };
    $('#m-leave').onclick = leaveRoom;
  }

  function bindGame() {
    $('#tabbar').addEventListener('click', (e) => {
      const b = e.target.closest('[data-tab]'); if (!b) return;
      if (S.tab === b.dataset.tab && S.panelOpen && !window.matchMedia('(min-width:900px)').matches) { WC.closePanel(); return; }
      if (b.dataset.tab === 'report') { S.notified = S.state.reports.length ? S.state.reports[0].id : 0; }
      WC.openPanel(b.dataset.tab);
    });
    $('#panel-close').onclick = WC.closePanel;
    $('#btn-menu').onclick = showMenu;
    $('#btn-home').onclick = () => { const ids = WC.myCityIds(); if (ids.length) { WC.Map.focusCity(S.selCity && ids.includes(S.selCity) ? S.selCity : ids[0]); } };
    $('#btn-zoomin').onclick = () => WC.Map.zoomBy(1.3);
    $('#btn-zoomout').onclick = () => WC.Map.zoomBy(1 / 1.3);
    $('#modal').addEventListener('click', (e) => { if (e.target.id === 'modal' || e.target.closest('[data-close]')) WC.closeModal(); });
    document.addEventListener('visibilitychange', () => { if (!document.hidden && S.token && S.entered) api('/api/state').then((j) => WC.setState(j.state)).catch(() => {}); });
    // 兜底轮询：推送中断时也能更新
    setInterval(() => { if (S.token && (!S.es || S.es.readyState !== 1)) api('/api/state').then((j) => WC.setState(j.state)).catch(() => {}); }, 8000);
    window.addEventListener('resize', () => { if (WC.Map && S.entered) WC.Map.resize(); });
  }

  async function loadStatic() {
    const [m, c] = await Promise.all([api('/api/map'), api('/api/characters')]);
    S.map = m;
    S.chars = c.characters;
    for (const ch of S.chars) S.charById[ch.id] = ch;
    for (const ct of m.cities) S.cityById[ct.id] = ct;
  }

  async function boot() {
    bindLobby(); bindGame();
    try { await loadStatic(); } catch (e) { WC.toast('加载地图与人物失败：' + e.message, true); }
    if (S.token) { try { const j = await api('/api/state'); WC.setState(j.state); startSSE(); } catch (e) { if (S.token) { S.token = ''; localStorage.removeItem('wc_token'); } } }
    if (!S.entered) { showLobby(); refreshRooms(); }
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', boot); else boot();
})();
