/* Plateforme escape games : côté télé.
   Un jeu charge ce fichier quand son adresse contient ?salle=CODE (lancé depuis l'accueil).
   Il fournit au jeu :
   - la connexion à la salle et la liste des joueurs (Tele.joueurs, Tele.surJoueurs) ;
   - un curseur par téléphone sur la télé, piloté comme un pavé tactile (clic, glisser, défiler) ;
   - le clavier distant (les touches tapées sur un téléphone arrivent comme des touches du clavier) ;
   - la « vue » envoyée à chaque téléphone (Tele.vue) et la liste des boutons de l'écran (Tele.contexte) ;
   - le panneau pour rejoindre (QR code), le relais des messages et l'activation du son.
   Le jeu reçoit dans Tele.surMessage tout ce que ce fichier ne traite pas lui-même. */
(function () {
  'use strict';
  const salle = (new URLSearchParams(location.search).get('salle') || '').toUpperCase();
  if (!salle) return;
  // dossier du jeu, d'après l'adresse /jeux/<dossier>/… : permet de recréer la salle si le serveur a redémarré
  const dossier = decodeURIComponent((location.pathname.split('/')[2]) || '');

  const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
  let ws = null, joueurs = [], lien = '', titreJeu = '';
  const surMsg = [], surJ = [], surAct = [], panneaux = [];
  let vueFn = null;
  const dernieres = new Map();

  /* ---------- connexion ---------- */
  function connecter() {
    const proto = location.protocol === 'https:' ? 'wss' : 'ws';
    ws = new WebSocket(`${proto}://${location.host}/ws?salle=${encodeURIComponent(salle)}&role=tele&jeu=${encodeURIComponent(dossier)}`);
    ws.onmessage = e => {
      let m; try { m = JSON.parse(e.data) } catch (_) { return }
      if (m.t === 'joueurs') {
        const avant = new Set(joueurs.filter(j => j.enLigne).map(j => j.id));
        joueurs = m.liste || [];
        joueurs.forEach(j => { if (j.enLigne && !avant.has(j.id)) dernieres.delete(j.id) }); // renvoyer la vue
        majPanneaux(); majCurseurs(); surJ.forEach(f => f(joueurs));
      } else if (m.t === 'msg') {
        const j = joueurs.find(x => x.id === m.de); if (!j || !m.d) return;
        if (!interne(j, m.d)) surMsg.forEach(f => f(j, m.d));
      }
    };
    ws.onclose = () => { etat(false); setTimeout(connecter, 1500) };
    ws.onopen = () => { etat(true); dernieres.clear(); infoSalle() };
  }
  function brut(o) { if (ws && ws.readyState === 1) ws.send(JSON.stringify(o)) }
  function envoyer(id, d) { brut({ t: 'envoi', a: id, d }) }

  function infoSalle() {
    fetch('/api/salles/' + salle).then(r => r.ok ? r.json() : Promise.reject()).then(s => {
      lien = s.lien; titreJeu = s.titre; majPanneaux();
    }).catch(() => { if (!lien) majPanneaux(true) });
  }

  /* ---------- styles des éléments ajoutés par la plateforme ---------- */
  const css = document.createElement('style');
  css.textContent = `
  .tele-curseur{position:fixed;left:0;top:0;z-index:2147483646;pointer-events:none;transition:opacity .4s;will-change:transform}
  .tele-curseur svg{display:block;filter:drop-shadow(0 1px 2px #000)}
  .tele-curseur span{position:absolute;left:26px;top:22px;white-space:nowrap;font:600 14px/1.2 system-ui,sans-serif;color:#000;padding:2px 6px;border-radius:4px}
  .tele-curseur.dort{opacity:.25}
  .tele-curseur.appui svg{transform:scale(.85)}
  .tele-panneau{display:grid;grid-template-columns:auto minmax(0,1fr);gap:var(--space-md,16px);align-items:center;margin-block:var(--space-sm,12px)}
  .tele-panneau img{width:150px;height:150px;image-rendering:pixelated;background:#fff;padding:6px;border-radius:4px}
  .tele-panneau p{margin:0 0 6px}
  .tele-panneau .lien{font-size:1.15em;font-weight:700;overflow-wrap:anywhere}
  .tele-panneau ul{list-style:none;margin:8px 0 0;padding:0;display:flex;flex-wrap:wrap;gap:6px 14px}
  .tele-panneau li{display:flex;align-items:center;gap:6px}
  .tele-panneau li i{width:12px;height:12px;border-radius:2px;display:inline-block}
  .tele-panneau li.hors{opacity:.45}
  .tele-panneau .vide{opacity:.7}
  .tele-badge{position:fixed;left:12px;bottom:12px;z-index:2147483000;display:flex;gap:10px;align-items:center;background:rgba(0,0,0,.82);color:#fff;border:1px solid rgba(255,255,255,.25);border-radius:6px;padding:6px 10px 6px 6px;font:13px/1.3 system-ui,sans-serif;cursor:pointer}
  .tele-badge img{width:64px;height:64px;background:#fff;border-radius:3px;image-rendering:pixelated}
  .tele-badge.petit img{display:none}
  .tele-badge b{font-size:15px;letter-spacing:.04em}
  .tele-badge .pts{display:flex;gap:4px;margin-top:4px}
  .tele-badge .pts i{width:10px;height:10px;border-radius:2px}
  .tele-badge:focus-visible,.tele-son:focus-visible{outline:2px solid #fff;outline-offset:2px}
  .tele-son{position:fixed;left:50%;top:10px;translate:-50% 0;z-index:2147483001;background:#ffd43b;color:#000;border:0;border-radius:6px;padding:8px 14px;font:600 14px system-ui,sans-serif;cursor:pointer}
  .tele-coupe{position:fixed;right:12px;bottom:12px;z-index:2147483001;background:#c92a2a;color:#fff;padding:6px 10px;border-radius:6px;font:13px system-ui,sans-serif}
  @media (prefers-reduced-motion: reduce){.tele-curseur{transition:none}}`;
  document.head.append(css);

  function etat(ok) {
    let el = document.querySelector('.tele-coupe');
    if (ok) { if (el) el.remove(); return }
    if (!el) { el = document.createElement('div'); el.className = 'tele-coupe'; el.setAttribute('role', 'status'); document.body.append(el) }
    el.textContent = 'Serveur injoignable, reconnexion…';
  }

  /* ---------- panneau « rejoindre » et badge ---------- */
  const qr = () => '/api/qr?d=' + encodeURIComponent(lien);
  function panneau(el, o = {}) { panneaux.push({ el, o }); majPanneaux() }
  function majPanneaux(erreur) {
    for (const { el, o } of panneaux) {
      if (erreur) { el.innerHTML = `<p>Salle ${esc(salle)} introuvable. Relancez la partie depuis l’accueil de la plateforme.</p>`; continue }
      const l = joueurs.map((j, i) => `<li class="${j.enLigne ? '' : 'hors'}"><i style="background:${esc(j.couleur)}"></i>${esc(j.nom)}${o.role ? ` <small>(${esc(o.role(j, i))})</small>` : ''}</li>`).join('');
      el.innerHTML = `<div class="tele-panneau">${lien ? `<img src="${qr()}" alt="QR code pour rejoindre la partie">` : '<span></span>'}
        <div><p>Chaque joueur scanne le QR code avec son téléphone, ou ouvre&nbsp;:</p><p class="lien">${esc(lien || '…')}</p>
        <p>Code de la salle : <b>${esc(salle)}</b></p>${l ? `<ul>${l}</ul>` : '<p class="vide">Aucun joueur pour l’instant.</p>'}</div></div>`;
    }
    badge();
  }
  let badgeEl = null;
  function badge() {
    if (!document.body) return;
    if (!badgeEl) {
      badgeEl = document.createElement('div'); badgeEl.className = 'tele-badge petit'; badgeEl.tabIndex = 0; badgeEl.setAttribute('role', 'button');
      badgeEl.setAttribute('aria-label', 'Afficher ou masquer le QR code pour rejoindre');
      const bascule = () => badgeEl.classList.toggle('petit');
      badgeEl.addEventListener('click', bascule);
      badgeEl.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); bascule() } });
      document.body.append(badgeEl);
    }
    const n = joueurs.filter(j => j.enLigne).length;
    badgeEl.innerHTML = `${lien ? `<img src="${qr()}" alt="">` : ''}<div><b>${esc(salle)}</b><br>${n} joueur${n > 1 ? 's' : ''} connecté${n > 1 ? 's' : ''}<div class="pts">${joueurs.map(j => `<i style="background:${esc(j.couleur)};opacity:${j.enLigne ? 1 : .3}"></i>`).join('')}</div></div>`;
    // le badge se cache quand un panneau « rejoindre » est visible à l'écran
    badgeEl.hidden = panneaux.some(p => p.el.offsetParent !== null);
  }
  setInterval(badge, 1000);

  /* ---------- activation du son (le navigateur exige un vrai clic sur la télé) ---------- */
  function surActivation(f) { surAct.push(f); if (actif) f() }
  let actif = !!(navigator.userActivation && navigator.userActivation.hasBeenActive), sonBtn = null;
  function activer(e) {
    if (e && !e.isTrusted) return;
    if (actif) return; actif = true; if (sonBtn) sonBtn.remove(); surAct.forEach(f => { try { f() } catch (_) { } });
  }
  addEventListener('pointerdown', activer, true); addEventListener('keydown', activer, true);
  function boutonSon() {
    if (actif || sonBtn) return;
    sonBtn = document.createElement('button'); sonBtn.className = 'tele-son'; sonBtn.type = 'button';
    sonBtn.textContent = 'Cliquez ici une fois sur la télé pour activer le son';
    document.body.append(sonBtn);
  }

  /* ---------- curseurs (un par téléphone) ---------- */
  const curs = new Map();
  const FAUX = 100; // les identifiants de pointeur à partir de 100 sont ceux des téléphones
  const captures = new Map();
  const P = Element.prototype, sC = P.setPointerCapture, rC = P.releasePointerCapture, hC = P.hasPointerCapture;
  P.setPointerCapture = function (id) { if (id >= FAUX) { captures.set(id, this); return } return sC.call(this, id) };
  P.releasePointerCapture = function (id) { if (id >= FAUX) { if (captures.get(id) === this) captures.delete(id); return } return rC.call(this, id) };
  P.hasPointerCapture = function (id) { if (id >= FAUX) return captures.get(id) === this; return hC.call(this, id) };

  function curseur(j) {
    let c = curs.get(j.id);
    if (!c) {
      const el = document.createElement('div'); el.className = 'tele-curseur dort';
      document.body.append(el);
      c = { el, x: innerWidth / 2 + curs.size * 30, y: innerHeight / 2, bas: false, cap: null, dist: 0, pid: FAUX + curs.size, t: 0 };
      curs.set(j.id, c); placer(c);
    }
    c.el.innerHTML = `<svg viewBox="0 0 24 24" width="34" height="34" aria-hidden="true"><path d="M3 2l17 9-7 2-3 7z" fill="${esc(j.couleur)}" stroke="#000" stroke-width="1.5" stroke-linejoin="round"/></svg><span style="background:${esc(j.couleur)}">${esc(j.nom)}</span>`;
    return c;
  }
  function majCurseurs() { for (const j of joueurs) { const c = curs.get(j.id); if (c) { curseur(j); c.el.hidden = !j.enLigne } } }
  function placer(c) { c.el.style.transform = `translate(${c.x - 4}px,${c.y - 3}px)` }
  function reveil(c) { c.t = Date.now(); c.el.classList.remove('dort') }
  setInterval(() => { const n = Date.now(); for (const c of curs.values()) if (n - c.t > 8000 && !c.bas) c.el.classList.add('dort') }, 1000);
  const sous = c => document.elementFromPoint(c.x, c.y) || document.body;
  function pev(type, cible, c, o) {
    cible.dispatchEvent(new PointerEvent(type, Object.assign({
      bubbles: true, cancelable: true, composed: true, view: window, clientX: c.x, clientY: c.y, screenX: c.x, screenY: c.y,
      pointerId: c.pid, pointerType: 'mouse', isPrimary: true, button: -1, buttons: c.bas ? 1 : 0, width: 1, height: 1
    }, o)));
  }
  function bouger(c, dx, dy) {
    c.x = Math.max(0, Math.min(innerWidth - 2, c.x + dx)); c.y = Math.max(0, Math.min(innerHeight - 2, c.y + dy)); placer(c);
    if (c.bas) { c.dist += Math.hypot(dx, dy); pev('pointermove', captures.get(c.pid) || (c.cap && c.cap.isConnected ? c.cap : sous(c)), c, {}) }
    else pev('pointermove', sous(c), c, {});
  }
  function appuyer(c) {
    if (c.bas) return; c.bas = true; c.dist = 0; c.cap = sous(c); c.el.classList.add('appui');
    pev('pointerdown', c.cap, c, { button: 0, buttons: 1 });
  }
  function relacher(c) {
    if (!c.bas) return; const cible = captures.get(c.pid) || (c.cap && c.cap.isConnected ? c.cap : sous(c));
    c.bas = false; c.el.classList.remove('appui'); captures.delete(c.pid);
    pev('pointerup', cible, c, { button: 0, buttons: 0 });
    if (c.dist < 10) sous(c).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window, clientX: c.x, clientY: c.y, button: 0 }));
    c.cap = null;
  }
  function defiler(c, dy) {
    let el = sous(c);
    while (el && el !== document.body) {
      const st = getComputedStyle(el);
      if (/(auto|scroll)/.test(st.overflowY) && el.scrollHeight > el.clientHeight + 2) { el.scrollBy({ top: dy }); return }
      el = el.parentElement;
    }
    scrollBy({ top: dy });
  }
  function touche(key) {
    const cible = document.activeElement && document.activeElement !== document.body ? document.activeElement : document;
    const o = { key, bubbles: true, cancelable: true };
    cible.dispatchEvent(new KeyboardEvent('keydown', o)); cible.dispatchEvent(new KeyboardEvent('keyup', o));
  }

  /* messages traités par la plateforme ; renvoie false pour laisser le jeu les traiter */
  function interne(j, d) {
    switch (d.a) {
      case 'pv': { const c = curseur(j); reveil(c); const k = 1.6 + Math.min(2.2, Math.hypot(d.dx, d.dy) / 14); bouger(c, d.dx * k, d.dy * k); return true }
      case 'pbas': { const c = curseur(j); reveil(c); appuyer(c); return true }
      case 'phaut': { const c = curseur(j); reveil(c); relacher(c); return true }
      case 'ptap': { const c = curseur(j); reveil(c); appuyer(c); relacher(c); return true }
      case 'pdef': { const c = curseur(j); reveil(c); defiler(c, d.dy * 2); return true }
      case 'touche': if (typeof d.k === 'string' && d.k.length < 20) touche(d.k); return true;
      case 'clic': cliquer(d.k); return true;
      case 'vue?': dernieres.delete(j.id); return true;
    }
    return false;
  }

  /* ---------- miroir des boutons de l'écran ---------- */
  let reg = new Map(), regSuivant = new Map();
  const net = s => String(s || '').replace(/\s+/g, ' ').trim();
  /* groupes : [[titre, éléments ou sélecteur], …] ; etiquette(el) peut renommer un élément */
  function contexte(o) {
    const vus = new Map(), groupes = [];
    for (const [titre, src] of o.groupes || []) {
      const els = typeof src === 'string' ? [...document.querySelectorAll(src)] : [...(src || [])];
      const boutons = [];
      for (const el of els) {
        if (!el || !el.isConnected || (o.ignorer && el.matches(o.ignorer))) continue;
        if (el.closest('[hidden], .hidden')) continue;
        let l = o.etiquette && o.etiquette(el);
        if (!l) {
          if (el.matches('input[type=radio], input[type=checkbox]')) l = el.closest('label') ? el.closest('label').textContent : el.value;
          else l = el.getAttribute('aria-label') || el.textContent;
        }
        l = net(l).slice(0, 140); if (!l) continue;
        let k = [el.tagName, el.name || '', el.type === 'radio' ? el.value : '', JSON.stringify({ ...el.dataset }), l].join('|');
        const n = (vus.get(k) || 0) + 1; vus.set(k, n); if (n > 1) k += '#' + n;
        regSuivant.set(k, el);
        // p : l'action principale de l'écran (le jeu la marque déjà comme bouton plein : solid, primary…)
        const p = el.matches('.solid, .primary, .btn--primary, .btn-primary, .principal') || undefined;
        boutons.push({ k, l, on: !!(el.checked || el.classList.contains('on') || el.getAttribute('aria-pressed') === 'true'), off: !!el.disabled, p });
      }
      if (boutons.length) groupes.push({ l: titre, boutons });
    }
    return { titre: net(o.titre), lignes: (o.lignes || []).map(net).filter(Boolean), groupes };
  }
  function cliquer(k) {
    let el = reg.get(k) || regSuivant.get(k);
    if (!el || !el.isConnected) { tick(); el = reg.get(k) }
    if (!el || !el.isConnected || el.disabled) return;
    if (el.focus) try { el.focus({ preventScroll: true }) } catch (_) { }
    if (typeof el.click === 'function') el.click();
    else el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window }));
  }

  /* ---------- envoi des vues ---------- */
  function vue(f) { vueFn = f }
  function tick() {
    if (!vueFn) return;
    regSuivant = new Map();
    joueurs.forEach((j, i) => {
      if (!j.enLigne) return;
      let v; try { v = vueFn(j, i) } catch (e) { console.error('Vue du téléphone', e); return }
      const s = JSON.stringify(v);
      if (dernieres.get(j.id) !== s) { dernieres.set(j.id, s); envoyer(j.id, { t: 'vue', v }) }
    });
    reg = regSuivant;
  }
  setInterval(tick, 180);

  function relayer(el, f) {
    let avant = '';
    new MutationObserver(() => { const t = f(el); if (t && t !== avant) { avant = t; envoyer('*', { t: 'toast', texte: t }) } if (!t) avant = '' })
      .observe(el, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['class'] });
  }

  window.Tele = {
    salle, envoyer, vue, contexte, cliquer, panneau, surActivation, relayer,
    joueurs: () => joueurs.slice(),
    surJoueurs: f => surJ.push(f),
    surMessage: f => surMsg.push(f),
    get titre() { return titreJeu }
  };
  const go = () => { connecter(); badge(); boutonSon() };
  if (document.body) go(); else document.addEventListener('DOMContentLoaded', go);
})();
