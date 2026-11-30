  // 🔧 Absolute path so it works when the page is served at /ledger
  const LEDGER_URL = '/static/ledger.json';

  function dollars(v) {
    const n = Number(v);
    if (!Number.isFinite(n)) return '—';
    const sign = n >= 0 ? '+' : '';
    return sign + n.toFixed(2);
  }

  async function render() {
    const rowsEl = document.getElementById('rows');
    const totalEl = document.getElementById('totalCell');
    const updEl = document.getElementById('updated');
    const errEl = document.getElementById('err');

    rowsEl.innerHTML = '<tr><td colspan="2" class="muted">Loading…</td></tr>';
    errEl.style.display = 'none'; errEl.textContent = '';

    try {
      const res = await fetch(LEDGER_URL + '?v=' + Date.now(), { credentials: 'include' });
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();

      // Expecting: { "ledger": [ { id, name, net_profit }, ... ] }
      const items = Array.isArray(data?.ledger) ? data.ledger.slice() : [];
      items.sort((a,b) => (Number(b.net_profit)||0) - (Number(a.net_profit)||0));

      let total = 0;
      rowsEl.innerHTML = '';
      for (const it of items) {
        const name = String(it.name || it.id || 'player');
        const net = Number(it.net_profit) || 0;
        total += net;

        const tr = document.createElement('tr');
        const tdName = document.createElement('td'); tdName.textContent = name;
        const tdNet  = document.createElement('td'); tdNet.className = 'right ' + (net >= 0 ? 'pos' : 'neg'); tdNet.textContent = dollars(net);
        tr.appendChild(tdName); tr.appendChild(tdNet);
        rowsEl.appendChild(tr);
      }

      totalEl.textContent = dollars(total);
      totalEl.className = 'tot right ' + (total >= 0 ? 'pos' : 'neg');
      updEl.textContent = 'updated ' + new Date().toLocaleString();
    } catch (e) {
      rowsEl.innerHTML = '<tr><td colspan="2" class="muted">No data</td></tr>';
      totalEl.textContent = '—'; totalEl.className = 'tot right';
      updEl.textContent = 'error';
      errEl.textContent = 'Failed to load ledger.json: ' + e.message;
      errEl.style.display = 'block';
    }
  }
document.getElementById('backBtn').addEventListener('click', () => {
  window.location.href = '/play';
});
  document.getElementById('refreshBtn').addEventListener('click', render);
  render();
