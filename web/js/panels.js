/* 王城之下 · 面板：城池 / 招募 / 军团 / 战报 / 势力 */
(function () {
  'use strict';
  const WC = window.WC, S = WC.S, $ = WC.$, esc = WC.esc, fmt = WC.fmt;
  const UP_BASE = { silver: 300, grain: 300, pop: 250, def: 400 };
  const upCost = (kind, lv, tier) => Math.round((UP_BASE[kind] * tier * Math.pow(lv, 1.6)) / 10) * 10;
  const militia = (dl, tier) => (200 + 80 * dl) * tier;
  const dot = (pid) => { const p = WC.player(pid); return `<i class="dot" style="background:${p ? p.color : '#9a8f7a'}"></i>`; };
  const ownerText = (pid) => (pid ? (WC.player(pid) ? esc(WC.player(pid).name) : '未知') : '无主');
  const lvbar = (v) => Array.from({ length: 10 }, (_, i) => `<i class="${i < v ? 'on' : ''}"></i>`).join('');
  const hms = (t) => { const d = new Date(t * 1000), p = (n) => String(n).padStart(2, '0'); return p(d.getHours()) + ':' + p(d.getMinutes()) + ':' + p(d.getSeconds()); };

  /* ———— 城池 ———— */
  function lvCard(name, v, kind, val, mine, tier) {
    return `<div class="lv"><div class="nm"><b>${name}</b><span>${v} 级</span></div><div class="lvbar">${lvbar(v)}</div><div class="val">${val}</div>` +
      (mine ? (v >= 10 ? '<button class="btn sm" disabled>已满级</button>' : `<button class="btn sm" data-up="${kind}">升级 · 银 ${fmt(upCost(kind, v, tier))}</button>`) : '') + '</div>';
  }
  const city = {
    sig: () => { const id = S.selCity, cd = S.cityState[id], me = S.state.me; return JSON.stringify([id, cd, me.id, me.groups.map((g) => [g.id, g.name, g.marching, g.city]), S.state.room.status]); },
    render() {
      const me = S.state.me, id = S.selCity, cs = S.cityById[id], cd = S.cityState[id];
      if (!cs || !cd) return '<div class="empty">点击地图上的城池查看详情</div>';
      $('#panel-title').textContent = cs.name;
      const mine = cd.owner === me.id;
      const g = mine ? me.groups.find((x) => x.id === cd.garrison) : null;
      let h = `<div class="city-head"><div class="big">${esc(cs.name)}</div><div class="grow"><div class="sub"><span class="tag">${cs.region}</span><span class="tag">${WC.tierName(cs.tier)}</span>${dot(cd.owner)}<span>${ownerText(cd.owner)}</span></div></div></div>`;
      h += '<div class="info-line">守备：';
      if (g) h += `<b>${esc(g.name)}</b> 驻守，兵力 <b>${fmt(cd.troops)}</b>（每人另加城防兵 ${fmt(80 * cd.dl * cs.tier)}）`;
      else if (cd.owner && !mine) h += `敌军驻守，兵力约 <b>${fmt(cd.troops)}</b>`;
      else h += `城防兵 6 队，共 <b>${fmt(cd.troops || 6 * militia(cd.dl, cs.tier))}</b>`;
      h += '</div>';
      if (cd.bonus.some((x) => x)) h += `<div class="info-line">驻守加成：银两 +${cd.bonus[0]}%　粮草 +${cd.bonus[1]}%　人口 +${cd.bonus[2]}%</div>`;
      h += `<div class="sec"><div class="sec-title">城池建设${mine ? '' : '<span class="side">（仅城主可升级）</span>'}</div><div class="lv-grid">`;
      h += lvCard('银两坊', cd.sl, 'silver', `每秒 +${cd.silver}`, mine, cs.tier);
      h += lvCard('农田', cd.gl, 'grain', `每秒 +${cd.grain}`, mine, cs.tier);
      h += lvCard('民居', cd.pl, 'pop', `每秒 +${cd.pop}　上限 ${fmt(cd.cap)}`, mine, cs.tier);
      h += lvCard('城防', cd.dl, 'def', `伤害 +${5 * cd.dl}%　承伤 -${Math.round((1 - Math.max(0.6, 1 - 0.03 * cd.dl)) * 100)}%`, mine, cs.tier);
      h += '</div></div>';
      if (mine) h += '<div class="sec"><div class="actions"><button class="btn primary" data-act="march">出征</button><button class="btn" data-act="garrison">调遣驻军</button></div></div>';
      h += '<div class="sec"><div class="sec-title">栈道相连</div><div class="neighbors">' +
        cs.neighbors.map((n) => { const nd = S.cityState[n], cls = nd.owner === me.id ? 'mine' : nd.owner ? 'enemy' : ''; return `<span class="nb ${cls}" data-city="${n}">${dot(nd.owner)}${esc(S.cityById[n].name)}</span>`; }).join('') +
        '</div></div>';
      return h;
    },
  };

  /* ———— 招募 ———— */
  const RF = { faction: '全部', kind: '全部', q: '', sort: 'id' };
  const FACTIONS = ['全部'].concat(Array.from(new Set(S.chars.map((c) => c.faction))));
  function gridHTML() {
    const me = S.state.me, q = RF.q.trim();
    let list = S.chars.filter((c) => (RF.faction === '全部' || c.faction === RF.faction) && (RF.kind === '全部' || c.kind === RF.kind) && (!q || c.name.includes(q) || (c.courtesy || '').includes(q) || (c.title || '').includes(q)));
    const key = { id: (c) => c.id, cost: (c) => c.cost, tong: (c) => c.tong, zhi: (c) => c.zhi, wu: (c) => c.wu }[RF.sort] || ((c) => c.id);
    list = list.slice().sort((a, b) => (key(b) - key(a)) || (a.id - b.id));
    if (!list.length) return '<div class="empty">没有符合条件的人物</div>';
    return list.map((c) => {
      const own = me.chars[c.id];
      return `<div class="char-card r${c.rarity}${own ? ' owned' : ''}" data-char="${c.id}"><div class="avatar">${esc(c.name)}</div>` +
        `<div class="meta"><span class="tag ${c.kind === '武将' ? 'g' : 's'}">${c.kind}</span><span>${c.faction}</span></div>` +
        `<div class="cost">${own ? '已招募' : '银 ' + fmt(c.cost)}</div></div>`;
    }).join('');
  }
  const recruit = {
    sig: () => JSON.stringify([RF, Object.keys(S.state.me.chars).sort((a, b) => a - b).join(',')]),
    render() {
      $('#panel-title').textContent = '招募';
      const chips = (arr, cur, attr) => arr.map((v) => `<span class="chip${v === cur ? ' on' : ''}" ${attr}="${v}">${v}</span>`).join('');
      return '<div class="filter-bar"><div class="chips">' + chips(FACTIONS, RF.faction, 'data-fac') + '</div>' +
        '<div class="chips">' + chips(['全部', '武将', '谋士'], RF.kind, 'data-kind') + '</div>' +
        '<div class="row2"><input id="rf-q" placeholder="搜索姓名、字、称号" value="' + esc(RF.q) + '" autocomplete="off">' +
        '<select id="rf-sort"><option value="id">默认</option><option value="cost">身价</option><option value="tong">统率</option><option value="zhi">智力</option><option value="wu">武力</option></select></div></div>' +
        '<div class="sec-title">天下人物<span class="side">共 ' + S.chars.length + ' 位，点击查看并招募</span></div><div id="rf-grid" class="char-grid">' + gridHTML() + '</div>';
    },
    patch() {
      const me = S.state.me, box = document.getElementById('rf-grid');
      if (!box) return;
      box.querySelectorAll('.char-card').forEach((el) => {
        const c = S.charById[+el.dataset.char];
        el.classList.toggle('poor', !me.chars[c.id] && me.silver < c.cost);
      });
    },
  };
  function refreshGrid() { const box = document.getElementById('rf-grid'); if (box) { box.innerHTML = gridHTML(); recruit.patch(); } }

  function charDetail(cid, ctx) {
    const c = S.charById[cid]; if (!c) return;
    const me = S.state.me, own = me.chars[cid];
    const g = own && own.g ? me.groups.find((x) => x.id === own.g) : null;
    const body = `<div class="detail-top"><div class="avatar">${esc(c.name)}</div><div class="d1">` +
      `<div><span class="tag r${c.rarity}">${WC.rarity(c.rarity)}</span> <span class="tag ${c.kind === '武将' ? 'g' : 's'}">${c.kind}</span> <span class="tag">${c.faction}</span></div>` +
      `<div>字 <b>${esc(c.courtesy || '—')}</b>${c.title ? '　' + esc(c.title) : ''}</div>` +
      `<div>身价 <b style="color:var(--gold2)">银两 ${fmt(c.cost)}</b></div>` +
      (own ? `<div>兵力 <b>${fmt(own.t)}</b> / ${fmt(c.hp)}　${g ? '编于 ' + esc(g.name) : '待命'}</div>` : '') + '</div></div>' +
      `<div class="attr"><div><b>${c.wu}</b>武力</div><div><b>${c.zhi}</b>智力</div><div><b>${c.tong}</b>统率</div><div><b>${fmt(c.hp)}</b>带兵</div>` +
      `<div><b>${c.atk}</b>攻击</div><div><b>${c.def}</b>防御</div><div><b>${c.spd}</b>速度</div><div><b>${fmt(c.cost)}</b>身价</div></div>` +
      `<div class="skill-box"><b>主动 · ${esc(c.skillName)}</b><br>${esc(c.skillDesc)}</div>` +
      `<div class="skill-box"><b>被动 · ${esc(c.passiveName)}</b><br>${esc(c.passiveDesc)}</div>`;
    let foot = '';
    if (!own) foot = `<button class="btn primary" id="m-recruit">招募 · 银两 ${fmt(c.cost)}</button>`;
    else {
      if (g && !g.marching) foot += `<button class="btn" id="m-swap">更换</button>`;
      foot += `<button class="btn" id="m-fill"${g && g.marching ? ' disabled' : ''}>募满兵力</button>`;
    }
    WC.modal(c.name, body, foot + '<button class="btn ghost" data-close>关闭</button>');
    const r = document.getElementById('m-recruit');
    if (r) r.onclick = async () => { if (await WC.act('/api/recruit', { charId: cid })) WC.closeModal(); };
    const f = document.getElementById('m-fill');
    if (f) f.onclick = async () => { if (await WC.act('/api/troops', { gid: g ? g.id : 0, cid })) WC.closeModal(); };
    const sw = document.getElementById('m-swap');
    if (sw) sw.onclick = () => picker(ctx.gid, ctx.slot);
  }

  function picker(gid, slot) {
    const me = S.state.me, g = me.groups.find((x) => x.id === gid);
    if (!g) return;
    const list = S.chars.filter((c) => {
      const o = me.chars[c.id]; if (!o) return false;
      if (o.g === gid && o.s === slot) return false;
      if (o.g) { const og = me.groups.find((x) => x.id === o.g); if (og && og.marching) return false; }
      return true;
    }).sort((a, b) => ((me.chars[a.id].g ? 1 : 0) - (me.chars[b.id].g ? 1 : 0)) || (a.id - b.id));
    const body = list.length ? '<div class="pick-list">' + list.map((c) => {
      const o = me.chars[c.id], og = o.g ? me.groups.find((x) => x.id === o.g) : null;
      return `<div class="pick"><span class="nm">${esc(c.name)}</span><span class="grow">${c.kind} · ${c.faction} · 兵力 ${fmt(o.t)}/${fmt(c.hp)}<br>${og ? '现属 ' + esc(og.name) : '待命'}</span><button class="btn sm primary" data-pick="${c.id}">选入</button></div>`;
    }).join('') + '</div>' : '<div class="empty">没有可调配的人物，请先前往招募</div>';
    WC.modal(`选将 · ${g.name} ${slot < 3 ? '前排' : '后排'}${slot % 3 + 1}`, body, '<button class="btn ghost" data-close>取消</button>');
    document.querySelectorAll('#modal [data-pick]').forEach((b) => {
      b.onclick = async () => { if (await WC.act('/api/group/slot', { gid, slot, cid: +b.dataset.pick })) WC.closeModal(); };
    });
  }

  /* ———— 军团 ———— */
  function groupHTML(g) {
    const me = S.state.me, cs = S.cityById[g.city];
    const state = g.marching ? `<span class="tag r3">出征 → ${esc((S.cityById[g.marchTo] || {}).name || '')}</span>` : g.ready ? '<span class="tag">可出征</span>' : g.slots.includes(0) ? '<span class="tag">缺员</span>' : '<span class="tag">缺兵</span>';
    let h = `<div class="group"><div class="group-head"><b>${esc(g.name)}</b>${cs ? `<span class="tag">驻 ${esc(cs.name)}</span>` : '<span class="tag">未驻守</span>'}${state}<span class="grow"></span><span class="st">兵力 ${fmt(g.total)}</span></div><div class="formation">`;
    for (let i = 0; i < 6; i++) {
      const cid = g.slots[i], rt = `<span class="rt">${i < 3 ? '前排' : '后排'}</span>`;
      if (!cid) { h += `<div class="slot empty" data-slot="${g.id}:${i}">${rt}<span class="nm">＋ 选将</span></div>`; continue; }
      const c = S.charById[cid], t = g.troops[i];
      h += `<div class="slot filled" data-slot="${g.id}:${i}">${rt}<span class="km">${c.kind}</span><button class="rm" data-rm="${g.id}:${i}" aria-label="移出">✕</button>` +
        `<span class="nm">${esc(c.name)}</span><span class="tr"><b>${fmt(t)}</b> / ${fmt(c.hp)}</span><div class="mini-bar"><i style="width:${Math.min(100, (t / c.hp) * 100)}%"></i></div></div>`;
    }
    h += '</div><div class="group-actions">';
    if (g.marching) h += '<span class="muted" style="font-size:13px">大军行进中…</span>';
    else h += `<button class="btn sm" data-act="troops" data-gid="${g.id}">募兵</button><button class="btn sm" data-act="move" data-gid="${g.id}">调遣</button><button class="btn sm primary" data-act="march" data-gid="${g.id}">出征</button>`;
    return h + '</div></div>';
  }
  const army = {
    sig: () => JSON.stringify([S.state.me.groups, S.state.me.chars, WC.myCityIds(), S.state.room.status]),
    render() {
      $('#panel-title').textContent = '军团';
      const me = S.state.me;
      let h = `<div class="sec"><div class="sec-title">我的军团<span class="side">${me.groups.length} / 6</span></div>`;
      if (me.groups.length < 6) h += '<button class="btn sm block" data-act="newgroup">＋ 新建军团</button>';
      h += '</div>';
      if (!me.groups.length) return h + '<div class="empty">尚无军团</div>';
      return h + me.groups.map(groupHTML).join('');
    },
  };
  function moveModal(gid) {
    const me = S.state.me, g = me.groups.find((x) => x.id === gid);
    const ids = WC.myCityIds();
    if (!ids.length) { WC.toast('你还没有城池', true); return; }
    const body = '<div class="info-line">将 <b>' + esc(g.name) + '</b> 调往：</div><div class="pick-list">' + ids.map((id) => {
      const cs = S.cityById[id], cd = S.cityState[id];
      return `<div class="pick"><span class="nm">${esc(cs.name)}</span><span class="grow">城防 ${cd.dl} 级${cd.garrison && cd.garrison !== gid ? ' · 已有军团驻守（将与之互换）' : ''}</span>` +
        (id === g.city ? '<span class="tag">当前</span>' : `<button class="btn sm primary" data-move="${id}">驻守</button>`) + '</div>';
    }).join('') + '</div>';
    WC.modal('调遣', body, '<button class="btn ghost" data-close>取消</button>');
    document.querySelectorAll('#modal [data-move]').forEach((b) => {
      b.onclick = async () => { if (await WC.act('/api/garrison', { gid, cityId: +b.dataset.move })) WC.closeModal(); };
    });
  }
  function marchModal(gid) {
    const me = S.state.me;
    const ok = me.groups.filter((g) => !g.marching && g.city && S.cityState[g.city] && S.cityState[g.city].owner === me.id);
    if (!ok.length) { WC.toast('没有可出征的军团：需驻守在自己的城池且不在行军中', true); return; }
    let sel = ok.find((g) => g.id === gid) || ok.find((g) => g.ready) || ok[0];
    const draw = () => {
      const from = S.cityById[sel.city];
      const tg = from.neighbors.filter((n) => S.cityState[n].owner !== me.id);
      let body = '<div class="info-line">选择军团</div><div class="chips">' + ok.map((g) => `<span class="chip${g.id === sel.id ? ' on' : ''}" data-mg="${g.id}">${esc(g.name)}${g.ready ? '' : '（未就绪）'}</span>`).join('') + '</div>';
      body += `<div class="info-line">自 <b>${esc(from.name)}</b> 出发，兵力 <b>${fmt(sel.total)}</b>，可攻打的相邻城池：</div>`;
      if (!sel.ready) body += '<div class="info-line lose">该军团需满 6 人且人人有兵才能出征。</div>';
      body += tg.length ? '<div class="pick-list">' + tg.map((n) => {
        const cs = S.cityById[n], cd = S.cityState[n];
        return `<div class="pick"><span class="nm">${esc(cs.name)}</span><span class="grow">${dot(cd.owner)} ${ownerText(cd.owner)} · ${WC.tierName(cs.tier)}<br>城防 ${cd.dl} 级 · 守军约 ${fmt(cd.troops)}</span><button class="btn sm primary" data-march="${n}"${sel.ready ? '' : ' disabled'}>攻</button></div>`;
      }).join('') + '</div>' : '<div class="empty">相邻城池都已是你的领地</div>';
      WC.modal('出征', body, '<button class="btn ghost" data-close>取消</button>');
      document.querySelectorAll('#modal [data-mg]').forEach((b) => { b.onclick = () => { sel = ok.find((g) => g.id === +b.dataset.mg); draw(); }; });
      document.querySelectorAll('#modal [data-march]').forEach((b) => {
        b.onclick = async () => { if (await WC.act('/api/march', { gid: sel.id, cityId: +b.dataset.march })) WC.closeModal(); };
      });
    };
    draw();
  }
  function onAct(name, gid) {
    const id = gid ? +gid : 0;
    if (name === 'march') marchModal(id);
    else if (name === 'move' || name === 'garrison') moveModal(id || (S.state.me.groups.find((g) => !g.marching) || {}).id);
    else if (name === 'troops') WC.act('/api/troops', { gid: id, cid: 0 });
    else if (name === 'newgroup') WC.act('/api/group/create');
  }

  /* ———— 战报 ———— */
  const report = {
    sig: () => S.state.reports.map((r) => r.id).join(','),
    render() {
      $('#panel-title').textContent = '战报';
      const me = S.state.me, rs = S.state.reports;
      if (!rs.length) return '<div class="empty">尚无战报</div>';
      return rs.map((r) => {
        const atk = r.attPid === me.id, def = r.defPid === me.id, mineWin = (atk && r.winner === 0) || (def && r.winner === 1);
        return `<div class="item" data-rep="${r.id}"><div class="grow"><div class="t1">${dot(r.attPid)}${esc(r.attName)} <span class="muted">攻</span> ${dot(r.defPid)}${esc(r.defName)}　<span class="muted">于</span> ${esc(r.cityName)}</div>` +
          `<div class="t2">${hms(r.time)} · ${r.rounds} 回合 · 攻损 ${fmt(r.attLoss)} · 守损 ${fmt(r.defLoss)}</div></div>` +
          `<div class="side"><span class="tag${r.winner === 0 ? ' r3' : ''}">${r.winner === 0 ? '攻方胜' : '守方胜'}</span>${atk || def ? `<div class="${mineWin ? 'win' : 'lose'}">${mineWin ? '胜' : '败'}</div>` : ''}</div></div>`;
      }).join('');
    },
  };

  /* ———— 势力 ———— */
  const faction = {
    sig: () => JSON.stringify([S.state.room.players, S.state.room.status, WC.myCityIds().length, S.state.me.rates]),
    render() {
      $('#panel-title').textContent = '势力';
      const st = S.state, me = st.me, total = st.room.total, mine = WC.myCityIds().length;
      let h = `<div class="sec"><div class="sec-title">我的势力</div><div class="info-line">名号 <b>${esc(me.name)}</b>　城池 <b>${mine}</b> / ${total}</div>` +
        `<div class="mini-bar" style="height:8px"><i style="width:${(mine / total) * 100}%;background:${me.color}"></i></div>` +
        `<div class="info-line">每秒产出：银两 <b>${me.rates.silver}</b>　粮草 <b>${me.rates.grain}</b>　人口 <b>${me.rates.pop}</b></div>` +
        `<div class="info-line">人口 <b>${fmt(me.pop)}</b> / 上限 <b>${fmt(me.popCap)}</b></div></div>`;
      h += '<div class="sec"><div class="sec-title">天下群雄</div>' + st.room.players.map((p) =>
        `<div class="item" style="cursor:default"><i class="dot" style="background:${p.color}"></i><div class="grow"><div class="t1">${esc(p.name)}${p.id === me.id ? ' <span class="tag">我</span>' : ''}${p.id === st.room.hostId ? ' <span class="tag">房主</span>' : ''}${p.alive ? '' : ' <span class="tag">出局</span>'}</div>` +
        `<div class="t2">城池 ${p.cities}　胜 ${p.wins}　负 ${p.losses}</div></div><div class="side">${p.online ? '<span class="win">在线</span>' : '<span class="muted">离线</span>'}</div></div>`).join('') + '</div>';
      h += '<div class="sec"><div class="sec-title">规则要略</div><div class="info-line">占尽天下城池者胜。城池每秒产出银两、粮草、人口；升级银两坊、农田、民居提高产出，升级城防提高守军战力。人物带兵上限即血量，募兵每兵消耗 1 人口、1 银两、1 粮草。军团满 6 人且人人有兵，方可出征有栈道相连的城池；守方城防每级伤害 +5%、承伤 -3%。</div></div>';
      return h;
    },
  };

  WC.Panels = { city, recruit, army, report, faction };

  const body = document.getElementById('panel-body');
  body.addEventListener('click', (e) => {
    const t = e.target;
    let el;
    if ((el = t.closest('[data-up]'))) return void WC.act('/api/upgrade', { cityId: S.selCity, kind: el.dataset.up });
    if ((el = t.closest('[data-city]'))) return void WC.selectCity(+el.dataset.city);
    if ((el = t.closest('[data-rm]'))) { const [gid, slot] = el.dataset.rm.split(':').map(Number); return void WC.act('/api/group/slot', { gid, slot, cid: 0 }); }
    if ((el = t.closest('[data-act]'))) return void onAct(el.dataset.act, el.dataset.gid);
    if ((el = t.closest('[data-slot]'))) {
      const [gid, slot] = el.dataset.slot.split(':').map(Number), g = S.state.me.groups.find((x) => x.id === gid);
      if (!g) return;
      if (g.marching) return void WC.toast('军团正在出征中', true);
      if (g.slots[slot]) charDetail(g.slots[slot], { gid, slot }); else picker(gid, slot);
      return;
    }
    if ((el = t.closest('[data-char]'))) return void charDetail(+el.dataset.char);
    if ((el = t.closest('[data-rep]'))) return void WC.Battle.open(+el.dataset.rep);
    if ((el = t.closest('[data-fac]'))) { RF.faction = el.dataset.fac; S.sig = ''; return void WC.renderPanel(true); }
    if ((el = t.closest('[data-kind]'))) { RF.kind = el.dataset.kind; S.sig = ''; return void WC.renderPanel(true); }
  });
  body.addEventListener('input', (e) => { if (e.target.id === 'rf-q') { RF.q = e.target.value; refreshGrid(); } });
  body.addEventListener('change', (e) => {
    if (e.target.id !== 'rf-sort') return;
    RF.sort = e.target.value; S.sig = ''; WC.renderPanel(true);
    const sel = document.getElementById('rf-sort'); if (sel) sel.value = RF.sort;
  });
})();
