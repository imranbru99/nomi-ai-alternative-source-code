(() => {
  const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)];
  $$('[data-toggle]').forEach(b => b.onclick = () => document.getElementById(b.dataset.toggle).classList.toggle('open'));
  $$('[data-submit]').forEach(s => s.onchange = () => s.form.submit());
  $$('[data-print]').forEach(b => b.onclick = () => print());
  document.addEventListener('submit', e => { const b = e.submitter; if (b && b.dataset.confirm && !confirm(b.dataset.confirm)) e.preventDefault(); });
  const links = $$('aside nav a').filter(a => location.pathname === a.pathname || (!['/app', '/admin'].includes(a.pathname) && location.pathname.startsWith(a.pathname + '/')));
  if (links.length) links.at(-1).classList.add('on');
  if (document.body.classList.contains('app')) {
    const es = new EventSource('/app/live'); window.live = es;
    addEventListener('pagehide', () => es.close()); addEventListener('pageshow', e => { if (e.persisted) location.reload(); });
    es.addEventListener('notification', e => {
      const d = JSON.parse(e.data), u = $('#unread'); u.hidden = false; u.textContent = +(u.textContent || 0) + 1;
      const t = document.createElement('a'); t.className = 'toast'; t.textContent = d.title; t.href = d.href || '/app/notifications'; document.body.append(t); setTimeout(() => t.remove(), 6000);
    });
  }
})();
(() => {
  const $ = (s, r = document) => r.querySelector(s), live = $('#live'), form = $('#compose');
  if (form) {
    form.text.addEventListener('keydown', e => { if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) { e.preventDefault(); form.requestSubmit(); } });
    let sent = false;
    form.addEventListener('submit', e => { if (sent) e.preventDefault(); sent = true; setTimeout(() => { sent = false; }, 4000); });
    if (location.hash === '#end') { form.text.focus({ preventScroll: true }); }
  }
  if (live) {
    // take in what others write without touching a part that somebody is using
    let busy = false, more = false;
    const pull = async () => {
      if (busy) { more = true; return; } busy = true;
      try {
        const r = await fetch(location.pathname + location.search); if (!r.ok || r.redirected) return;
        const d = new DOMParser().parseFromString(await r.text(), 'text/html'), low = innerHeight + scrollY > document.body.scrollHeight - 200;
        for (const id of ['talk', 'turn']) { const a = $('#' + id), b = $('#' + id, d); if (a && b && a.innerHTML !== b.innerHTML && !a.contains(document.activeElement) && !$('details[open]', a)) a.replaceChildren(...b.childNodes); }
        if (low) scrollTo(0, document.body.scrollHeight);
      } finally { busy = false; if (more) { more = false; pull(); } }
    };
    if (window.live) window.live.addEventListener('room', e => { const n = JSON.parse(e.data).id; if (!n || n === +live.dataset.room) pull(); });
    setInterval(() => { if ($('.busy form[action$="/stop"]')) pull(); }, 5000);
  }
  if ($('#busy')) setTimeout(() => location.reload(), 3000);
})();
