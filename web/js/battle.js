/* 王城之下 · 6v6 战报回放（前排三人、后排三人，按事件逐条播放） */
(function () {
  'use strict';
  const WC = window.WC, esc = WC.esc, fmt = WC.fmt;
  const ST = { stun: '眩晕', silence: '沉默', confuse: '混乱', taunt: '嘲讽', counter: '反击', burn: '灼烧', poison: '中毒', atk_up: '攻↑', atk_down: '攻↓', def_up: '防↑', def_down: '防↓' };
  const GOOD = { atk_up: 1, def_up: 1, taunt: 1, counter: 1 }, BAD = { stun: 1, silence: 1, confuse: 1, burn: 1, poison: 1, atk_down: 1, def_down: 1 };
  const DELAY = { start: 500, round: 600, turn: 140, attack: 240, skill: 460, dmg: 200, heal: 240, st: 140, shield: 220, rage: 140, skip: 380, resist: 240, die: 420, revive: 420, convert: 420, end: 0 };
  const SPEEDS = [1, 2, 4, 8];
  let R = null;
  const pct = (a, b) => (b > 0 ? Math.max(0, Math.min(100, (a / b) * 100)) : 0);
  const uname = (uid) => (R.units[uid] ? R.units[uid].u.name : '?');

  function card(u) {
    return `<div class="rp-card${u.militia ? ' militia' : ''}" id="u${u.uid}" title="${esc(u.skill || '')}"><div class="nm">${esc(u.name)}</div><div class="kd">${u.militia ? '城防兵' : esc(u.kind)}</div>` +
      `<div class="hpnum"><b id="h${u.uid}">${fmt(u.troops)}</b> / ${fmt(u.max)} <i id="v${u.uid}" style="color:#2f5d8a;font-style:normal;font-size:11px"></i></div>` +
      `<div class="rp-bar"><i id="b${u.uid}" style="width:${pct(u.troops, u.max)}%"></i></div><div class="rp-rage"><i id="g${u.uid}" style="width:${u.rage || 0}%"></i></div><div class="rp-st" id="s${u.uid}"></div></div>`;
  }
  function rows(side, r, label) {
    const us = R.rep.units.filter((u) => u.side === side && u.row === r).sort((a, b) => a.col - b.col);
    return `<div class="rp-rowwrap ${r ? 'back' : 'front'}"><div class="rp-rowlabel">${label}</div><div class="rp-row">${us.map(card).join('')}</div></div>`;
  }
  function sideHTML(side, cls, name, color, extra) {
    return `<div class="rp-side ${cls}"><div class="who"><i class="dot" style="background:${color}"></i><b>${esc(name)}</b><small>${extra}</small></div>${rows(side, 1, '后排')}${rows(side, 0, '前排')}</div>`;
  }
  function show(rep) {
    R = { rep, i: 0, units: {}, playing: true, speed: 1, timer: null, ended: false, round: 0 };
    for (const u of rep.units) R.units[u.uid] = { u, hp: u.troops, max: u.max, sh: 0, rage: u.rage || 0, alive: true, st: {} };
    // 服务端对 0 值字段做了省略处理，这里补齐默认值
    for (const ev of rep.events) { if (ev.uid == null) ev.uid = 0; if (ev.w == null) ev.w = 0; if (!ev.dst) ev.dst = []; }
    const el = document.getElementById('replay');
    el.innerHTML = `<div class="rp-wrap"><div class="rp-head"><div class="ttl"><div class="t1">${esc(rep.cityName)} · 攻守战</div>` +
      `<div class="t2">攻方 ${esc(rep.attName)}　守方 ${esc(rep.defName)}（城防 ${rep.defLv} 级）</div></div><span class="rp-round" id="rp-round">开战</span><button class="icon-btn" id="rp-x" aria-label="关闭">✕</button></div>` +
      `<div class="rp-field" id="rp-field">${sideHTML(0, 'att', rep.attName, rep.attColor || '#b5362a', '攻方 · 兵力 ' + fmt(rep.attTotal))}${sideHTML(1, 'def', rep.defName, rep.defColor || '#7a6a55', '守方 · 兵力 ' + fmt(rep.defTotal))}</div>` +
      '<div class="rp-log" id="rp-log"></div><div class="rp-ctrl"><button class="btn" id="rp-play">暂停</button><button class="btn" id="rp-speed">1×</button><button class="btn" id="rp-skip">跳过</button></div></div>';
    el.classList.remove('hidden');
    document.getElementById('rp-x').onclick = close;
    document.getElementById('rp-play').onclick = toggle;
    document.getElementById('rp-speed').onclick = () => {
      R.speed = SPEEDS[(SPEEDS.indexOf(R.speed) + 1) % SPEEDS.length];
      document.getElementById('rp-speed').textContent = R.speed + '×';
    };
    document.getElementById('rp-skip').onclick = skip;
    step();
  }
  function close() {
    if (R && R.timer) clearTimeout(R.timer);
    R = null;
    const el = document.getElementById('replay');
    el.classList.add('hidden'); el.innerHTML = '';
  }
  function toggle() {
    if (!R || R.ended) return;
    R.playing = !R.playing;
    document.getElementById('rp-play').textContent = R.playing ? '暂停' : '继续';
    if (R.playing) step(); else clearTimeout(R.timer);
  }
  function skip() {
    if (!R || R.ended) return;
    clearTimeout(R.timer);
    while (R.i < R.rep.events.length) apply(R.rep.events[R.i++], true);
    for (const uid in R.units) refresh(uid);
    finish();
  }
  function finish() {
    R.ended = true; R.playing = false;
    const b = document.getElementById('rp-play'); if (b) { b.textContent = '已结束'; b.disabled = true; }
    const rep = R.rep, win = rep.winner === 0;
    banner(win ? '攻方大胜' : '守方大胜', `${esc(rep.attName)} 损 ${fmt(rep.attLoss)}　${esc(rep.defName)} 损 ${fmt(rep.defLoss)}`, true);
    log(`<div class="s">—— ${win ? '攻方' : '守方'}获胜，共 ${rep.rounds} 回合 ——</div>`);
    document.querySelectorAll('#rp-field .act, #rp-field .tgt').forEach((e) => e.classList.remove('act', 'tgt'));
  }
  function banner(title, sub, keep) {
    const wrap = document.querySelector('#replay .rp-wrap'); if (!wrap) return;
    const old = wrap.querySelector('.rp-banner'); if (old) old.remove();
    const d = document.createElement('div'); d.className = 'rp-banner';
    d.innerHTML = `<b>${esc(title)}</b><span>${sub}</span>`;
    wrap.appendChild(d);
    if (!keep) setTimeout(() => d.remove(), Math.max(500, 900 / R.speed));
  }
  function log(html) {
    const box = document.getElementById('rp-log'); if (!box) return;
    box.insertAdjacentHTML('beforeend', html);
    box.scrollTop = box.scrollHeight;
  }
  function float(uid, text, cls) {
    const el = document.getElementById('u' + uid); if (!el) return;
    const f = document.createElement('div'); f.className = 'float ' + (cls || ''); f.textContent = text;
    el.appendChild(f); setTimeout(() => f.remove(), 950);
  }
  function mark(uid, cls, ms) {
    const el = document.getElementById('u' + uid); if (!el) return;
    el.classList.add(cls); setTimeout(() => el.classList.remove(cls), ms);
  }
  function refresh(uid) {
    const m = R.units[uid], el = document.getElementById('u' + uid); if (!el) return;
    document.getElementById('h' + uid).textContent = fmt(m.hp);
    document.getElementById('b' + uid).style.width = pct(m.hp, m.max) + '%';
    document.getElementById('g' + uid).style.width = Math.max(0, Math.min(100, m.rage)) + '%';
    document.getElementById('v' + uid).textContent = m.sh > 0 ? '盾' + fmt(m.sh) : '';
    document.getElementById('s' + uid).innerHTML = Object.keys(m.st).map((k) => `<span class="${GOOD[k] ? 'good' : BAD[k] ? 'bad' : ''}">${ST[k] || k}${m.st[k] > 0 ? m.st[k] : ''}</span>`).join('');
    el.classList.toggle('dead', !m.alive);
  }
  function actor(uid, targets) {
    document.querySelectorAll('#rp-field .act, #rp-field .tgt').forEach((e) => e.classList.remove('act', 'tgt'));
    if (uid != null) mark(uid, 'act', 900);
    (targets || []).forEach((t) => mark(t, 'tgt', 700));
  }

  // 应用事件到模型；quiet=true 时不产生动画（跳过）
  function apply(ev, quiet) {
    const A = R.units[ev.uid], D = ev.dst && ev.dst.length ? R.units[ev.dst[0]] : null;
    switch (ev.t) {
      case 'round': R.round = ev.r; document.getElementById('rp-round').textContent = '第 ' + ev.r + ' 回合'; log(`<div class="s">—— 第 ${ev.r} 回合 ——</div>`); break;
      case 'turn': if (!quiet) actor(ev.uid); break;
      case 'attack':
        if (!ev.k) A.rage = Math.min(100, A.rage + 34);
        if (!quiet) { actor(ev.uid, ev.dst); if (ev.k === 'counter') float(ev.uid, '反击', 'txt'); else if (ev.k === 'confuse') float(ev.uid, '混乱', 'dot'); }
        break;
      case 'skill': A.rage = 0; if (!quiet) { actor(ev.uid, ev.dst); banner(ev.name, esc(uname(ev.uid)) + ' 施展', false); } log(`<div class="s">【${esc(uname(ev.uid))}】施展「${esc(ev.name)}」</div>`); break;
      case 'dmg': {
        const parts = (ev.k || 'normal').split('|'), k = parts[0], crit = parts[1] === 'crit';
        D.hp = ev.hp; D.sh = ev.sh || 0;
        if (k !== 'dot' && ev.hp > 0) D.rage = Math.min(100, D.rage + 12);
        if (!quiet) { refresh(ev.dst[0]); mark(ev.dst[0], 'hit', 280); float(ev.dst[0], '-' + fmt(ev.n) + (crit ? ' 暴击' : ''), crit ? 'crit' : k === 'skill' ? 'skill' : k === 'dot' ? 'dot' : k === 'counter' ? 'txt' : ''); }
        if (k === 'dot') log(`<div class="d">${esc(uname(ev.dst[0]))} 持续伤害，损失 ${fmt(ev.n)} 兵</div>`);
        else log(`<div class="d">${esc(uname(ev.uid))} → ${esc(uname(ev.dst[0]))}，损失 ${fmt(ev.n)} 兵${crit ? '（暴击）' : ''}</div>`);
        break;
      }
      case 'heal': D.hp = ev.hp; if (!quiet) { refresh(ev.dst[0]); float(ev.dst[0], (ev.k === 'lifesteal' ? '吸血 +' : ev.k === 'medic' ? '自愈 +' : '+') + fmt(ev.n), 'heal'); } log(`<div class="h">${esc(uname(ev.dst[0]))} 补充 ${fmt(ev.n)} 兵</div>`); break;
      case 'st': if (ev.d === -1) delete A.st[ev.k]; else A.st[ev.k] = ev.d; if (!quiet) { refresh(ev.uid); float(ev.uid, (ev.d === -1 ? '解除' : '') + (ST[ev.k] || ev.k), GOOD[ev.k] ? 'heal' : 'txt'); } break;
      case 'shield': A.sh = ev.sh; if (!quiet) { refresh(ev.uid); float(ev.uid, '护盾 +' + fmt(ev.n), 'txt'); } break;
      case 'rage': A.rage = ev.n; if (!quiet) refresh(ev.uid); break;
      case 'skip': if (!quiet) { actor(ev.uid); float(ev.uid, '眩晕', 'dot'); } log(`<div>${esc(uname(ev.uid))} 眩晕，无法行动</div>`); break;
      case 'resist': if (!quiet) float(ev.uid, '抵抗', 'txt'); break;
      case 'die': A.alive = false; A.hp = 0; A.sh = 0; A.st = {}; if (!quiet) { refresh(ev.uid); float(ev.uid, '溃败', 'crit'); } log(`<div class="d">${esc(uname(ev.uid))} 溃败</div>`); break;
      case 'revive': D.alive = true; D.hp = ev.hp; if (!quiet) { refresh(ev.dst[0]); float(ev.dst[0], '复苏', 'heal'); } log(`<div class="h">${esc(uname(ev.dst[0]))} 复苏，重整 ${fmt(ev.hp)} 兵</div>`); break;
      case 'convert': if (!quiet) float(ev.dst[0], '溃散', 'crit'); log(`<div class="d">${esc(uname(ev.dst[0]))} 军心溃散</div>`); break;
      case 'end': break;
    }
  }
  function step() {
    if (!R || !R.playing) return;
    if (R.i >= R.rep.events.length) { finish(); return; }
    const ev = R.rep.events[R.i++];
    apply(ev, false);
    if (ev.t === 'end') { finish(); return; }
    R.timer = setTimeout(step, (DELAY[ev.t] || 200) / R.speed);
  }

  WC.Battle = {
    open: async (id) => {
      try { const j = await WC.api('/api/report?id=' + id); show(j.report); } catch (e) { WC.toast(e.message, true); }
    },
    close,
  };
})();
