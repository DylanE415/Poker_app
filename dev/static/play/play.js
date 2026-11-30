document.addEventListener('DOMContentLoaded', () => {
  const $ = (id) => document.getElementById(id);

  const statusEl = $('status'), serverMsgEl = $('serverMsg');
  const stackInp = $('stack'), rosterEl = $('roster'), buyinRange = $('buyinRange');
  const tablesBtn = $('tablesBtn'), tableNameEl = $('tableName'), tableList = $('tableList');
  const presetA = $('presetA'), presetB = $('presetB');
  const showdownList = $('showdownList'), winLayer = $('winLayer');
  const joinBtn = $('joinBtn'), leaveBtn = $('leaveBtn'), sitInBtn = $('sitInBtn'), sitOutBtn = $('sitOutBtn');
  const ledgerBtn = $('ledgerBtn'), logoutBtn = $('logoutBtn');
  const foldBtn = $('foldBtn'), checkBtn = $('checkBtn'), callBtn = $('callBtn'), raiseBtn = $('raiseBtn'), clearBtn = $('clearBtn');
  const raiseControls = $('raiseControls'), raiseSlider = $('raiseSlider'), raiseAmt = $('raiseAmt');
  const raiseUp = $('raiseUp'), raiseDown = $('raiseDown'), raiseAmtLabel = $('raiseAmtLabel'), raiseVerb = $('raiseVerb');
  const callAmtEl = $('callAmt'), queuedLabel = $('queuedLabel'), queuedValue = $('queuedValue');
  const emoteBtn = $('emoteBtn'), emoteMenu = $('emoteMenu'), emoteCooldownEl = $('emoteCooldown');
  const timebankEl = $('timebank'), timebankLabel = $('timebankLabel'), timebankValue = $('timebankValue'), timebankFill = $('timebankFill');
  const showHandBtn = $('showHandBtn'), hideHandBtn = $('hideHandBtn');
  const tableEl = $('table'), potBox = $('potBox'), potEl = $('pot'), boardEl = $('board');
  const seatsLayer = $('seatsLayer'), betsLayer = $('betsLayer');
  const showdownBanner = $('showdownBanner'), actionMsgEl = $('actionMsg');

  const EMOTES = [
    { type: 'angle', label: 'Angle' },
    { type: 'sick',  label: 'So Sick' },
    { type: 'itsPoker', label: "It's Poker Phil" },
  ];

  let currentQueued = '';
  let lastHandCurrentBet = 0;
  let lastPot = 0;
  let lastCallAmt = 0;
  let lastHeroWas67 = false;
  let lastBoardLen = 0;
  let prevActionMessage = '';
  let myTurn = false;
  let useMultiples = true; // whether the middle raise buttons are 2x/3x or pot sizes
  let winKey = '';

  // the chosen table comes from the address (#table-1), so a refresh stays on it
  let tables = [];
  let currentTableId = '';
  const currentTable = () => tables.find(t => String(t.id) === currentTableId);

  // the raise amount the player picked, kept until the street or hand changes
  let raiseChosen = false;
  let lastRaiseHandKey = '';
  let currentRaiseMin = 0;
  let currentRaiseMax = 0;

  // ===== messages =====
  let toastTimer = null;
  function showMsg(text, type = '') {
    clearTimeout(toastTimer);
    serverMsgEl.textContent = text;
    serverMsgEl.className = 'toast' + (type ? ' ' + type : '') + (text ? ' show' : '');
    if (text) toastTimer = setTimeout(() => { serverMsgEl.className = 'toast'; }, type === 'err' ? 5000 : 2500);
  }
  function setStatus(text, type = '') {
    statusEl.textContent = text;
    statusEl.className = 'status' + (type ? ' ' + type : '');
  }
  // which controls are on screen: lobby, away, waiting or playing
  function setMode(mode) { document.body.dataset.mode = mode; }

  // ===== sounds =====
  const chipSound = $('chipSound'), checkSound = $('checkSound'), audio67 = $('audio67'), dealSound = $('dealSound');

  let audioUnlocked = false;
  function unlockAudioOnce() {
    if (audioUnlocked) return;
    audioUnlocked = true;
    [chipSound, checkSound, audio67, dealSound].forEach(sound => {
      try {
        sound.muted = true; // browsers need a first play from a tap; nobody should hear it
        const p = sound.play();
        if (p?.then) p.then(() => {
          if (!sound.muted) return; // a real sound has started in the meantime, leave it playing
          sound.pause();
          sound.currentTime = 0;
          sound.muted = false;
        }).catch(() => { sound.muted = false; });
      } catch { sound.muted = false; }
    });
  }
  // touchend rather than touchstart: phones don't count the start of a touch as a tap
  ['click', 'touchend', 'keydown'].forEach(ev => document.addEventListener(ev, unlockAudioOnce, { once: true, passive: true }));
  function safePlay(sound) { try { sound.muted = false; sound.currentTime = 0; sound.play().catch(() => {}); } catch {} }
  function playEmoteAudio(path) {
    if (!path) return;
    try { new Audio(path).play().catch(() => {}); } catch {}
  }

  // ===== server calls =====
  function doFetch(url, opts) { return fetch(url, Object.assign({ credentials: 'include' }, opts || {})); }
  function post(url, body) {
    return doFetch(url, body === undefined
      ? { method: 'POST' }
      : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
  }
  const q = encodeURIComponent;
  const api = {
    tables: () => doFetch('/tables'),
    join: (room, stack) => post(`/join?room=${q(room)}`, { stack: Number(stack) || 0 }),
    leave: (room) => post(`/leave?room=${q(room)}`),
    state: (room) => doFetch(`/state?room=${q(room)}`),
    players: (room) => doFetch(`/players?room=${q(room)}`),
    action: (room, action, amount = 0) => post(`/action?room=${q(room)}`, { action, amount: Number(amount) || 0 }),
    emote: (room, emoteType) => post(`/emote?room=${q(room)}`, { emoteType }),
    sit: (room, sitIn) => post(`/sitInOrOut?room=${q(room)}&sitIn=${sitIn}`),
    showHand: (room, show) => post(`/showHand?room=${q(room)}&showHand=${!!show}`),
  };

  // sends a request from a button, handles errors, and refreshes the table
  async function request(what, send, onOk) {
    try {
      const res = await send();
      if (res.status === 401) { location.href = '/login'; return; }
      if (!res.ok) { showMsg(`${what} failed: ${(await res.text()).trim() || res.status}`, 'err'); return; }
      onOk?.(res);
      pollState.soon();
    } catch (e) { showMsg(`${what} error: ${e?.message || e}`, 'err'); }
  }

  function pulse(el) { if (!el) return; el.classList.remove('pulse'); void el.offsetWidth; el.classList.add('pulse'); }

  function setQueuedDisplay(text) {
    currentQueued = text || '';
    queuedValue.textContent = currentQueued;
    queuedLabel.classList.toggle('show', !!currentQueued);
  }

  // ===== table buttons =====
  logoutBtn.addEventListener('click', () => { location.href = '/login'; });
  ledgerBtn.addEventListener('click', () => { location.href = '/ledger'; });
  tablesBtn.addEventListener('click', () => { location.hash = ''; });

  joinBtn.addEventListener('click', () => {
    pulse(joinBtn);
    request('Join', () => api.join(currentTableId, stackInp.value), () => {
      showMsg('Joined the table. Press "Sit in" to play.', 'ok');
      setQueuedDisplay('');
    });
  });
  leaveBtn.addEventListener('click', () => {
    pulse(leaveBtn);
    request('Leave', () => api.leave(currentTableId), (res) => {
      setQueuedDisplay('');
      showMsg(res.status === 202 ? 'You will leave when this hand finishes' : 'You left the table', 'ok');
    });
  });
  sitInBtn.addEventListener('click', () => {
    pulse(sitInBtn);
    request('Sit in', () => api.sit(currentTableId, true), () => showMsg('Sat in', 'ok'));
  });
  sitOutBtn.addEventListener('click', () => {
    pulse(sitOutBtn);
    request('Sit out', () => api.sit(currentTableId, false), () => { setQueuedDisplay(''); showMsg('Sat out', 'ok'); });
  });
  showHandBtn.addEventListener('click', () => {
    showHandBtn.disabled = true;
    request('Show hand', () => api.showHand(currentTableId, true), () => showMsg('You are now showing your hand', 'ok'));
  });
  hideHandBtn.addEventListener('click', () => {
    hideHandBtn.disabled = true;
    request('Hide hand', () => api.showHand(currentTableId, false), () => showMsg('Your hand is hidden', 'ok'));
  });

  // ===== emotes =====
  function openEmoteMenu() {
    if (emoteBtn.disabled) return;
    emoteMenu.classList.add('open');
    emoteBtn.setAttribute('aria-expanded', 'true');
  }
  function closeEmoteMenu() {
    emoteMenu.classList.remove('open');
    emoteBtn.setAttribute('aria-expanded', 'false');
  }
  EMOTES.forEach(e => {
    const btn = el('button', 'emote-item', e.label);
    btn.type = 'button';
    btn.setAttribute('role', 'menuitem');
    btn.addEventListener('click', (ev) => {
      ev.stopPropagation();
      closeEmoteMenu();
      request('Emote', () => api.emote(currentTableId, e.type), () => showMsg('Emote sent!', 'ok'));
    });
    emoteMenu.appendChild(btn);
  });
  emoteBtn.addEventListener('click', (e) => {
    e.stopPropagation();
    if (emoteMenu.classList.contains('open')) closeEmoteMenu();
    else openEmoteMenu();
  });
  document.addEventListener('click', (e) => {
    if (!emoteMenu.contains(e.target) && e.target !== emoteBtn) closeEmoteMenu();
  });

  function updateEmoteCooldownUI(hero, serverNowMs) {
    const left = Math.max(0, (Number(hero?.nextEmoteAt) || 0) - serverNowMs) / 1000;
    emoteBtn.disabled = left > 0;
    emoteCooldownEl.textContent = left > 0 ? `${Math.ceil(left)}s` : '';
    if (left > 0) closeEmoteMenu();
  }

  // ===== betting =====
  async function doAction(act, amt = 0, raiseTo = null) {
    const buttons = { check: checkBtn, call: callBtn, raise: raiseBtn, fold: foldBtn, clear: clearBtn };
    // an action on your turn happens straight away, so there's nothing queued to show
    const onMyTurn = myTurn;
    const queue = (text) => setQueuedDisplay(onMyTurn ? '' : text);
    pulse(buttons[act]);
    await request('Action', () => api.action(currentTableId, act, amt), () => {
      if (act === 'raise') { queue(`Raise to ${raiseTo.toFixed(2)}`); safePlay(chipSound); }
      else if (act === 'call') { queue('Call'); safePlay(chipSound); }
      else if (act === 'check') { queue('Check'); safePlay(checkSound); }
      else if (act === 'fold') { queue('Fold'); }
      else if (act === 'clear') { setQueuedDisplay(''); showMsg('Cleared action', 'ok'); }
    });
  }
  checkBtn.addEventListener('click', () => doAction('check'));
  callBtn.addEventListener('click', () => doAction('call', Number(callAmtEl.dataset.val) || 0));
  foldBtn.addEventListener('click', () => doAction('fold'));
  clearBtn.addEventListener('click', () => doAction('clear'));
  raiseBtn.addEventListener('click', () => {
    const raiseTo = Number(raiseAmt.value) || 0;
    // the server wants the amount on top of a call
    doAction('raise', Math.max(0, raiseTo - lastHandCurrentBet), raiseTo);
  });

  // the slider is curved so small bets are easier to pick
  function sliderToAmount(sliderVal) {
    const t = Math.min(1, Math.max(0, sliderVal / 100));
    return currentRaiseMin + (currentRaiseMax - currentRaiseMin) * t * t;
  }
  function amountToSlider(amount) {
    if (currentRaiseMax <= currentRaiseMin) return 0;
    const norm = (amount - currentRaiseMin) / (currentRaiseMax - currentRaiseMin);
    return Math.sqrt(Math.min(1, Math.max(0, norm))) * 100;
  }

  function clampRaise(v) { return Math.max(currentRaiseMin, Math.min(currentRaiseMax, v)); }
  function labelRaise(amount) {
    const allIn = currentRaiseMax > 0 && amount >= currentRaiseMax - 1e-9;
    raiseVerb.textContent = allIn ? 'All in' : lastHandCurrentBet > 0 ? 'Raise to' : 'Bet';
    raiseAmtLabel.textContent = amount.toFixed(2);
  }
  // update the box, button label and slider together
  function setRaise(amount) {
    raiseAmt.value = amount.toFixed(2);
    raiseSlider.value = amountToSlider(amount);
    labelRaise(amount);
  }
  function chooseRaise(amount) { raiseChosen = true; setRaise(clampRaise(amount)); }
  // while typing, update the label and slider but leave the text alone
  function previewRaise() {
    const amount = clampRaise(Number(raiseAmt.value) || 0);
    raiseSlider.value = amountToSlider(amount);
    labelRaise(amount);
  }
  // when typing is finished, apply the limits and tidy the text
  function commitRaise() {
    // nothing picked (empty box, or a new street started while it had focus): use the minimum
    if (raiseAmt.value === '' || !raiseChosen) { raiseChosen = false; setRaise(currentRaiseMin); }
    else chooseRaise(Number(raiseAmt.value));
  }

  raiseSlider.addEventListener('input', () => chooseRaise(sliderToAmount(Number(raiseSlider.value) || 0)));
  raiseAmt.addEventListener('input', () => { raiseChosen = raiseAmt.value !== ''; previewRaise(); });
  raiseAmt.addEventListener('change', commitRaise);
  raiseAmt.addEventListener('blur', commitRaise);
  raiseAmt.addEventListener('focus', () => raiseAmt.select()); // typing replaces the old amount
  raiseAmt.addEventListener('keydown', (e) => { if (e.key === 'Enter') raiseAmt.blur(); });

  const step = () => currentTable()?.smallBlind || 0.25;
  const currentRaise = () => Number(raiseAmt.value) || currentRaiseMin;
  raiseUp.addEventListener('click', () => chooseRaise(currentRaise() + step()));
  raiseDown.addEventListener('click', () => chooseRaise(currentRaise() - step()));

  // before the flop, or when facing a bet or raise, the middle buttons are multiples of that bet
  // (the big blind if nobody has raised preflop). Otherwise they are pot sizes.
  function presetAmount(preset) {
    if (preset === 'min') return currentRaiseMin;
    if (preset === 'max') return currentRaiseMax;
    if (useMultiples) return (preset === 'a' ? 2 : 3) * Math.max(lastHandCurrentBet, currentTable()?.bigBlind || 0.5);
    const fraction = preset === 'a' ? 0.5 : 1;
    return lastHandCurrentBet + fraction * (lastPot + lastCallAmt);
  }
  document.querySelectorAll('[data-preset]').forEach(btn => btn.addEventListener('click', () => {
    chooseRaise(Math.round(presetAmount(btn.dataset.preset) * 100) / 100);
  }));

  // ===== countdown (base time, then time bank) =====
  const BASE_MS = 30000, BANK_MS = 60000; // match timeLimitPerAction and the time bank in the server
  let rafId = 0;

  function stopCountdown() { if (rafId) cancelAnimationFrame(rafId); rafId = 0; }

  function fmtSeconds(ms) {
    const s = ms / 1000;
    return (s >= 10 ? s.toFixed(0) : s.toFixed(1)) + 's';
  }
  function setBar(fill, msLeft, fullMs) {
    fill.style.width = Math.min(100, Math.max(0, msLeft / fullMs * 100)) + '%';
  }

  // your time bank meter in the bottom bar
  function setBankMeter(msLeft, inUse) {
    timebankLabel.textContent = inUse ? 'Using time bank' : 'Time bank';
    timebankValue.textContent = fmtSeconds(msLeft);
    setBar(timebankFill, msLeft, BANK_MS);
    timebankEl.classList.toggle('in-use', inUse);
  }

  // the bar under the player whose turn it is
  function setTurnTimer(timer, msLeft, banking) {
    const s = msLeft / 1000;
    const level = banking ? 'timer-bank' : s <= 5 ? 'timer-bad' : s <= 10 ? 'timer-warn' : 'timer-ok';
    timer.className = 'turn-timer ' + level;
    setBar(timer.querySelector('.meter-fill'), msLeft, banking ? BANK_MS : BASE_MS);
    timer.querySelector('.turn-text').textContent = (banking ? 'Bank ' : '') + fmtSeconds(msLeft);
  }

  function startCountdown(deadlineMs, serverNowMs, timebankMs, isMine) {
    stopCountdown();
    const skew = serverNowMs - Date.now();
    const tick = () => {
      const timer = document.querySelector('.seat.acting .turn-timer');
      if (!timer) { rafId = 0; return; }
      const now = Date.now() + skew;
      const banking = now > deadlineMs && timebankMs > 0;
      const bankLeft = Math.max(0, timebankMs - Math.max(0, now - deadlineMs));
      setTurnTimer(timer, banking ? bankLeft : Math.max(0, deadlineMs - now), banking);
      if (isMine) setBankMeter(bankLeft, banking);
      rafId = requestAnimationFrame(tick);
    };
    tick();
  }

  // ===== drawing =====
  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function fmtMoney(v) { const n = Number(v); return Number.isFinite(n) ? n.toFixed(2) : ''; }

  // your card images: a face from card_svgs, or the card back when there is no card
  const SUIT_FILES = { S: 'SPADE', H: 'HEART', D: 'DIAMOND', C: 'CLUB' };
  const RANK_FILES = { 1: '1-ACE', 11: '11-JACK', 12: '12-QUEEN', 13: '13-KING', 14: '1-ACE' };
  const RANK_NAMES = { 1: 'A', 11: 'J', 12: 'Q', 13: 'K', 14: 'A' };
  function makeCard(card) {
    const suit = String(card?.suit || '').toUpperCase();
    const n = Number(card?.rank);
    const known = !!SUIT_FILES[suit] && n >= 1 && n <= 14;
    const img = el('img', known ? 'pcard' : 'pcard back');
    img.src = known
      ? `/static/card_svgs/${SUIT_FILES[suit]}-${RANK_FILES[n] || n}.svg`
      : '/static/card_svgs/card_back.png';
    img.alt = known ? `${RANK_NAMES[n] || n} of ${SUIT_FILES[suit].toLowerCase()}s` : 'face down card';
    img.draggable = false;
    return img;
  }

  function makeSeat(player, cards) {
    const seat = el('div', 'seat');
    const cardRow = el('div', 'seat-cards');
    cards.forEach(c => cardRow.appendChild(makeCard(c)));

    const plate = el('div', 'plate');
    plate.appendChild(el('div', 'name', player.name || 'player'));
    plate.appendChild(el('div', 'chips', fmtMoney(player.stack)));

    seat.appendChild(cardRow);
    seat.appendChild(plate);
    return seat;
  }

  // seats go around an oval sized to the table; angle 90° is the bottom (your seat)
  function seatAngles(count) {
    return Array.from({ length: count }, (_, i) => Math.PI / 2 + i * 2 * Math.PI / count);
  }
  function ovalPoint(angle, scale = 1) {
    const w = tableEl.clientWidth, h = tableEl.clientHeight;
    const style = getComputedStyle(document.documentElement);
    const seatW = parseFloat(style.getPropertyValue('--seat-w')) || 128;
    const heroW = parseFloat(style.getPropertyValue('--hero-w')) || 70;
    const rx = Math.max(0, w / 2 - seatW / 2 - 2);
    const ry = Math.max(0, h / 2 - (heroW * 1.4 + 56) / 2); // half the height of your seat
    return { x: w / 2 + rx * scale * Math.cos(angle), y: h / 2 + ry * scale * Math.sin(angle) };
  }
  function placeAt(node, point) {
    node.style.left = point.x + 'px';
    node.style.top = point.y + 'px';
  }
  function placeOnOval(node, angle, scale = 1) { placeAt(node, ovalPoint(angle, scale)); }

  // slides each winner's chips from the middle of the table to in front of them.
  // The table redraws every second, so these are only created once per result.
  function showWinnings(winners, angleByName, key) {
    const isNew = key !== winKey;
    if (isNew) {
      winKey = key;
      winLayer.replaceChildren();
    }
    winners.forEach((winner, i) => {
      if (!angleByName.has(winner.name)) return;
      const target = ovalPoint(angleByName.get(winner.name), 0.56);
      let chip = winLayer.children[i];
      if (!chip) {
        chip = el('div', 'win-chip');
        const img = el('img');
        img.src = '/static/chips/chips.png';
        img.alt = '';
        chip.appendChild(img);
        chip.appendChild(el('span', '', '+' + fmtMoney(winner.amount)));
        placeAt(chip, { x: tableEl.clientWidth / 2, y: tableEl.clientHeight * 0.4 });
        winLayer.appendChild(chip);
        setTimeout(() => placeAt(chip, target), 60);
      } else if (!isNew) {
        placeAt(chip, target);
      }
    });
  }
  function clearWinnings() {
    winKey = '';
    winLayer.replaceChildren();
  }

  // everyone's hand at showdown, listed under the board
  function drawShowdownList(hands, winnerNames) {
    showdownList.replaceChildren();
    hands.forEach(entry => {
      const cards = entry.Hand || [];
      if (!cards.length) return;
      const row = el('div', 'showdown-entry' + (winnerNames.has(entry.PlayerName) ? ' won' : ''));
      row.appendChild(el('div', 'showdown-name', entry.PlayerName));
      const cardRow = el('div', 'showdown-cards');
      cards.forEach(c => cardRow.appendChild(makeCard(c)));
      row.appendChild(cardRow);
      showdownList.appendChild(row);
    });
    const any = showdownList.children.length > 0;
    showdownList.style.display = any ? 'flex' : 'none';
    showdownList.classList.toggle('crowded', showdownList.children.length > 4);
    tableEl.classList.toggle('showing-down', any);
  }

  function drawBoard(board, handRunning) {
    boardEl.replaceChildren(...board.map(makeCard));
    if (handRunning) {
      for (let i = board.length; i < 5; i++) boardEl.appendChild(el('div', 'card-slot'));
    }
  }

  function clearTable() {
    stopCountdown();
    potEl.textContent = '0.00';
    potBox.classList.add('empty');
    boardEl.replaceChildren();
    seatsLayer.replaceChildren();
    betsLayer.replaceChildren();
    showdownBanner.style.display = 'none';
    actionMsgEl.style.display = 'none';
    drawShowdownList([], new Set());
    timebankEl.hidden = true;
    clearWinnings();
    myTurn = false;
    lastHeroWas67 = false;
    lastBoardLen = 0;
    raiseChosen = false;
    prevActionMessage = '';
  }

  // who is at the table, shown before you join
  function renderRoster(players) {
    const names = players.map(p => p.name + (p.sittingOut ? ' (sitting out)' : ''));
    rosterEl.textContent = `At this table (${names.length}/9): ${names.join(', ') || 'nobody yet'}`;
  }

  async function loadTables() {
    const res = await api.tables();
    if (res.status === 401) { location.href = '/login'; return false; }
    if (!res.ok) { setStatus('error', 'err'); return false; }
    tables = (await res.json()).tables || [];
    return true;
  }

  let pickerDrawn = '';
  function renderPicker() {
    // only redraw when something changed, so a tap isn't lost to a refresh
    const key = JSON.stringify(tables);
    if (key === pickerDrawn) return;
    pickerDrawn = key;
    tableList.replaceChildren(...tables.map(t => {
      const row = el('button', 'table-row');
      row.type = 'button';
      const info = el('div', 'table-info');
      info.appendChild(el('div', 'table-title', t.name));
      info.appendChild(el('div', 'table-meta', `Blinds ${fmtMoney(t.smallBlind)} / ${fmtMoney(t.bigBlind)} · Buy-in ${t.minBuyIn}–${t.maxBuyIn}`));
      info.appendChild(el('div', 'table-who', t.players.length ? t.players.join(', ') : 'No one here yet'));
      if (t.seated) info.appendChild(el('div', 'table-seated', "You're seated here"));
      const count = el('div', 'table-count');
      count.appendChild(el('strong', '', `${t.players.length}/${t.maxPlayers}`));
      count.appendChild(el('span', '', t.players.length === 1 ? 'player' : 'players'));
      row.appendChild(info);
      row.appendChild(count);
      row.addEventListener('click', () => { location.hash = `table-${t.id}`; });
      return row;
    }));
  }

  // the buy-in box and title follow the chosen table
  function applyTable() {
    const t = currentTable();
    if (!t) return;
    tableNameEl.textContent = t.name;
    buyinRange.textContent = `${t.minBuyIn}–${t.maxBuyIn}`;
    stackInp.min = t.minBuyIn;
    stackInp.max = t.maxBuyIn;
    stackInp.value = Math.min(t.maxBuyIn, Math.max(t.minBuyIn, 40));
    raiseAmt.step = t.smallBlind;
  }

  function openFromAddress() {
    const match = /^#table-(\d+)$/.exec(location.hash);
    currentTableId = match ? match[1] : '';
    clearTable();
    setQueuedDisplay('');
    showMsg('');
    lastRaiseHandKey = '';
    pickerDrawn = '';
    rosterEl.textContent = '';
    tableNameEl.textContent = 'Poker';
    setMode(currentTableId ? 'lobby' : 'picker');
    applyTable();
  }
  window.addEventListener('hashchange', () => { openFromAddress(); pollState.now(); });

  // the table as seen before joining: names and stacks only, no cards
  async function showLobby(room, isStale) {
    const res = await api.players(room);
    if (res.status === 401) { location.href = '/login'; return; }
    if (!res.ok) { setStatus('error', 'err'); return; }
    const data = await res.json();
    if (isStale()) return;
    const players = Array.isArray(data.players) ? data.players : [];

    clearTable();
    setQueuedDisplay('');
    setMode('lobby');
    renderRoster(players);
    const angles = seatAngles(players.length);
    players.forEach((p, i) => {
      const seat = makeSeat(p, []);
      if (p.sittingOut) {
        seat.classList.add('sittingout');
        seat.appendChild(el('div', 'seat-note', 'sitting out'));
      }
      placeOnOval(seat, angles[i]);
      seatsLayer.appendChild(seat);
    });
    setStatus('watching');
  }

  const lastEmoteKeyByName = new Map();

  function addEmote(seat, p, serverNowMs) {
    const text = String(p.emoteText || '').trim();
    const ends = Number(p.emoteEndsUnixMs) || 0;
    if (!text || serverNowMs > ends) return;
    const key = `${ends}|${text}`;
    if (lastEmoteKeyByName.get(p.name) !== key) {
      lastEmoteKeyByName.set(p.name, key);
      playEmoteAudio(p.emoteAudio);
    }
    seat.appendChild(el('div', 'emote-bubble', text));
  }

  function renderState(st) {
    const hand = st.hand || {};
    const players = Array.isArray(st.players) ? st.players : [];
    const serverNowMs = Number(hand.serverCurrentTimeUnixMs) || Date.now();
    const street = String(hand.street || '').toLowerCase();
    const handRunning = street !== '';
    const actorName = handRunning ? String(hand.actionPlayerName || '') : '';
    const sdMsg = String(hand.showDownMessage || '').trim();
    const sdHands = Array.isArray(hand.showDownHands) ? hand.showDownHands : [];
    const isShowdown = street === 'showdown' && (sdMsg !== '' || sdHands.length > 0);
    const winners = isShowdown && Array.isArray(hand.winners) ? hand.winners : [];
    const winnerNames = new Set(winners.map(w => w.name));

    // you sit at the bottom; everyone else follows in turn order
    const heroIdx = Math.max(0, players.findIndex(p => p.id === st.heroID));
    const ordered = [...players.slice(heroIdx), ...players.slice(0, heroIdx)];
    const hero = ordered[0] || null;
    const angles = seatAngles(ordered.length);

    renderRoster(players);

    // pot and board
    lastPot = Number(hand.pot) || 0;
    potEl.textContent = fmtMoney(lastPot);
    // once there's a winner the pot has moved over to them
    potBox.classList.toggle('empty', !handRunning || lastPot <= 0 || winners.length > 0);
    const board = Array.isArray(hand.board) ? hand.board : [];
    drawBoard(board, handRunning);
    for (let i = lastBoardLen; i < board.length; i++) setTimeout(() => safePlay(dealSound), (i - lastBoardLen) * 120);
    lastBoardLen = board.length;

    // seats and bets
    seatsLayer.replaceChildren();
    betsLayer.replaceChildren();
    const angleByName = new Map(ordered.map((p, i) => [p.name, angles[i]]));
    ordered.forEach((p, i) => {
      const isHero = i === 0;
      const own = Array.isArray(p.hand) ? p.hand : [];
      let cards = [];
      if (isHero || p.showingHand) cards = own;           // face up
      if (!cards.length && p.inHand) cards = [null, null];    // face down, only while holding cards

      const seat = makeSeat(p, cards);
      const acting = !!actorName && p.name === actorName && !isShowdown;
      const folded = handRunning && p.folded && !p.inHand;
      if (isHero) seat.classList.add('hero');
      if (acting) seat.classList.add('acting');
      if (folded) seat.classList.add('folded');
      if (p.sittingOut) seat.classList.add('sittingout');
      if (winnerNames.has(p.name)) seat.classList.add('winner');

      const badges = el('div', 'badges');
      if (handRunning && p.name === hand.dealerName) badges.appendChild(el('span', 'badge dealer', 'D'));
      if (handRunning && p.name === hand.smallBlindName) badges.appendChild(el('span', 'badge', 'SB'));
      if (handRunning && p.name === hand.bigBlindName) badges.appendChild(el('span', 'badge', 'BB'));
      seat.querySelector('.plate').appendChild(badges);

      if (acting) {
        const timer = el('div', 'turn-timer timer-ok');
        const track = el('div', 'meter');
        track.appendChild(el('div', 'meter-fill'));
        timer.appendChild(track);
        timer.appendChild(el('div', 'turn-text'));
        seat.appendChild(timer);
      } else if (p.sittingOut) {
        seat.appendChild(el('div', 'seat-note', 'sitting out'));
      } else if (folded) {
        seat.appendChild(el('div', 'seat-note', 'folded'));
      }

      addEmote(seat, p, serverNowMs);
      placeOnOval(seat, angles[i]);
      seatsLayer.appendChild(seat);

      const bet = Number(p.currentBet) || 0;
      if (handRunning && !isShowdown && bet > 0) {
        const chip = el('div', 'bet');
        const img = el('img');
        img.src = '/static/chips/chips.png';
        img.alt = 'bet';
        chip.appendChild(img);
        chip.appendChild(el('span', '', fmtMoney(bet)));
        placeOnOval(chip, angles[i], i === 0 ? 0.54 : 0.6);
        betsLayer.appendChild(chip);
      }
    });

    drawShowdownList(isShowdown ? sdHands : [], winnerNames);
    if (winners.length) showWinnings(winners, angleByName, JSON.stringify([winners, board]));
    else clearWinnings();

    // 6-7 sound
    const myCards = Array.isArray(hero?.hand) ? hero.hand : [];
    const is67 = myCards.length === 2 && myCards.map(c => Number(c.rank)).sort().join() === '6,7';
    if (is67 && !lastHeroWas67) safePlay(audio67);
    lastHeroWas67 = is67;

    // messages and sounds
    const actionMsg = handRunning ? String(hand.currentActionMessage || '').trim() : '';
    showdownBanner.style.display = isShowdown && sdMsg ? 'block' : 'none';
    showdownBanner.textContent = sdMsg;
    actionMsgEl.style.display = actionMsg && !isShowdown ? 'block' : 'none';
    actionMsgEl.textContent = actionMsg;
    if (actionMsg && actionMsg !== prevActionMessage) {
      if (/\bchecked\b/i.test(actionMsg)) safePlay(checkSound);
      else if (/\b(called|raised)\b/i.test(actionMsg)) {
        safePlay(chipSound);
        // the server drops queued calls and raises when someone raises
        if (currentQueued && currentQueued !== 'Fold') setQueuedDisplay('');
      }
    }
    // a queued action is used up once your turn comes or the table says you acted
    myTurn = !!hero && actorName === hero.name && !!hero.inHand;
    if (myTurn || (hero && actionMsg !== prevActionMessage && actionMsg.startsWith(hero.name + ' '))) setQueuedDisplay('');
    prevActionMessage = actionMsg;

    const bankMs = Number(hero?.timeBankUnixMs) || 0;
    timebankEl.hidden = !handRunning || !hero?.inHand;
    setBankMeter(bankMs, false);

    const deadlineMs = Number(hand.actionDeadlineUnixMs) || 0;
    const actor = players.find(p => p.name === actorName);
    if (actor && deadlineMs > 0) startCountdown(deadlineMs, serverNowMs, Number(actor.timeBankUnixMs) || 0, actor.id === hero?.id);
    else stopCountdown();

    // betting controls
    const avail = new Set(hand.avaliableActions || []);
    const myBet = Number(hero?.currentBet) || 0;
    const myStack = Number(hero?.stack) || 0;
    const tableBet = Number(hand.currentBet) || 0;
    lastHandCurrentBet = tableBet;
    lastCallAmt = Math.min(myStack, Math.max(0, tableBet - myBet));
    callAmtEl.textContent = fmtMoney(lastCallAmt);
    callAmtEl.dataset.val = String(lastCallAmt);

    const smallestRaise = step();
    let minAdd = Number(hand.raiseAmount) || 0;
    if (minAdd <= 0) minAdd = tableBet <= myBet ? smallestRaise : Math.max(smallestRaise, tableBet - myBet);
    useMultiples = street === 'pre-flop' || tableBet - myBet > 0.001;
    presetA.textContent = useMultiples ? '2x' : '½ Pot';
    presetB.textContent = useMultiples ? '3x' : 'Pot';
    const maxRaiseTo = Math.round((myBet + myStack) * 100) / 100;
    currentRaiseMin = Math.max(0, Math.round((tableBet + minAdd) * 100) / 100);
    currentRaiseMax = Math.max(currentRaiseMin, maxRaiseTo);

    // a new street or hand starts over at the minimum raise
    const handKey = `${street}|${hand.smallBlindName || ''}`;
    if (handKey !== lastRaiseHandKey) {
      raiseChosen = false;
      setQueuedDisplay(''); // the server clears queued actions between streets
    }
    lastRaiseHandKey = handKey;

    if (document.activeElement === raiseAmt) {
      // never rewrite the box while the player is typing in it
      previewRaise();
    } else {
      const picked = Number(raiseAmt.value || NaN);
      const stillLegal = picked >= currentRaiseMin - 1e-9 && picked <= currentRaiseMax + 1e-9;
      // if the picked amount is no longer legal, go back to the minimum, never to all-in
      if (!raiseChosen || !stillLegal) {
        raiseChosen = false;
        setRaise(currentRaiseMin);
      } else {
        setRaise(picked); // the slider range may have moved
      }
    }

    // show either Check or Call, whichever applies
    const canCheck = avail.has('check');
    checkBtn.hidden = !canCheck;
    callBtn.hidden = canCheck;
    checkBtn.disabled = !canCheck;
    callBtn.disabled = !avail.has('call') || lastCallAmt <= 0.0001;
    foldBtn.disabled = canCheck || !avail.has('fold');
    raiseBtn.disabled = !avail.has('raise');
    raiseControls.classList.toggle('off', !avail.has('raise'));

    // hero extras
    const showing = !!hero?.showingHand;
    showHandBtn.disabled = !handRunning || showing;
    hideHandBtn.disabled = !handRunning || !showing;
    updateEmoteCooldownUI(hero, serverNowMs);

    if (hero?.sittingOut) setMode('away');
    else if (hero?.inHand && !isShowdown && myStack > 0) setMode('playing');
    else setMode('waiting');
  }

  // ===== refresh every second =====
  const pollState = (() => {
    let timer = null;
    let latest = 0; // only the newest refresh schedules the next one

    async function tick() {
      const mine = ++latest;
      const isStale = () => mine !== latest;
      const room = currentTableId;
      try {
        if (!room) {
          const ok = await loadTables();
          if (isStale()) return;
          if (ok) { renderPicker(); setStatus('live', 'ok'); }
          return;
        }
        if (!currentTable()) {
          const ok = await loadTables();
          if (isStale() || !ok) return;
          if (!currentTable()) { location.hash = ''; return; } // no such table
          applyTable();
        }
        const res = await api.state(room);
        if (res.status === 401) { location.href = '/login'; return; }
        if (res.ok) {
          const st = await res.json();
          if (isStale()) return;
          renderState(st);
          setStatus('live', 'ok');
        } else {
          const text = (await res.text()).toLowerCase();
          if (isStale()) return;
          if (res.status === 400 && text.includes('player not in room')) await showLobby(room, isStale);
          else setStatus('error', 'err');
        }
      } catch (e) {
        console.error(e);
        setStatus('offline', 'err');
      } finally {
        if (!isStale()) schedule(currentTableId ? 1000 : 2000);
      }
    }
    function schedule(ms) {
      clearTimeout(timer);
      timer = document.hidden ? null : setTimeout(tick, ms);
    }
    return {
      now: () => schedule(0),
      soon: () => schedule(300),
    };
  })();

  document.addEventListener('visibilitychange', () => { if (!document.hidden) pollState.now(); });
  // reposition the seats straight away when the table changes size (rotation, window resize)
  new ResizeObserver(() => pollState.now()).observe(tableEl);
  openFromAddress();
  pollState.now();
});
