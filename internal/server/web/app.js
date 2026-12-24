(function () {
  'use strict';

  const ICONS = ['pin', 'circle', 'square', 'diamond', 'triangle', 'star', 'flag', 'home', 'cross'];
  const PALETTE = ['#3388ff', '#e74c3c', '#2ecc71', '#f1c40f', '#9b59b6', '#e67e22', '#1abc9c', '#e91e8a', '#7f8c8d', '#000000'];
  const DEFAULT_STYLE = { icon: 'pin', color: '#3388ff', scale: 1, labelVisible: false };

  const TILE_PRESETS = {
    osm: {
      label: 'OpenStreetMap (online)',
      url: 'https://tile.openstreetmap.org/{z}/{x}/{y}.png',
      attribution: '&copy; <a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a> contributors',
      maxZoom: 19,
    },
    mapmygo: {
      label: 'MapMyGo local server (localhost:3857)',
      url: 'http://127.0.0.1:3857/tiles/{z}/{x}/{y}.png',
      attribution: '&copy; OpenStreetMap contributors (MapMyGo local tiles)',
      maxZoom: 19,
    },
    carto: {
      label: 'Carto Dark (online)',
      url: 'https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png',
      attribution: '&copy; OpenStreetMap contributors &copy; CARTO',
      maxZoom: 20,
    },
  };

  const state = {
    doc: { name: 'Untitled', features: [] },
    source: '',
    selectedId: null,
    addMode: false,
    filter: '',
    tile: loadTileConfig(),
    picked: loadPicked(),
    popupId: null,
  };

  let map;
  let tileLayer;
  const markers = new Map();
  const markerGroup = L.layerGroup();
  let saveTimer = null;

  // ---------- helpers ----------
  function el(id) { return document.getElementById(id); }

  function uid() {
    return 'f' + Date.now().toString(36) + Math.random().toString(36).slice(2, 7);
  }

  function normalizeStyle(st) {
    st = st || {};
    return {
      icon: ICONS.includes(st.icon) ? st.icon : DEFAULT_STYLE.icon,
      color: /^#[0-9a-fA-F]{6}$/.test(st.color || '') ? st.color : DEFAULT_STYLE.color,
      scale: Math.min(4, Math.max(0.2, Number(st.scale) || 1)),
      labelVisible: !!st.labelVisible,
    };
  }

  function iconSVG(icon, color, scale) {
    const stroke = '#1f2630';
    const sw = '1.6';
    const shapes = {
      pin: `<path d="M16 2C10.5 2 6 6.5 6 12c0 7.2 10 18 10 18s10-10.8 10-18c0-5.5-4.5-10-10-10z" fill="${color}" stroke="${stroke}" stroke-width="${sw}"/><circle cx="16" cy="12" r="4" fill="#fff" fill-opacity="0.9"/>`,
      circle: `<circle cx="16" cy="16" r="11" fill="${color}" stroke="${stroke}" stroke-width="${sw}"/><circle cx="16" cy="16" r="4" fill="#fff" fill-opacity="0.9"/>`,
      square: `<rect x="5" y="5" width="22" height="22" rx="4" fill="${color}" stroke="${stroke}" stroke-width="${sw}"/><circle cx="16" cy="16" r="4" fill="#fff" fill-opacity="0.9"/>`,
      diamond: `<path d="M16 3L29 16L16 29L3 16Z" fill="${color}" stroke="${stroke}" stroke-width="${sw}"/><circle cx="16" cy="16" r="3.6" fill="#fff" fill-opacity="0.9"/>`,
      triangle: `<path d="M16 4L29 27H3Z" fill="${color}" stroke="${stroke}" stroke-width="${sw}"/><circle cx="16" cy="19" r="3.2" fill="#fff" fill-opacity="0.9"/>`,
      star: `<path d="M16 3l3.9 8 8.8 1.3-6.4 6.2 1.5 8.7L16 23.2 8.2 27.2l1.5-8.7L3.3 12.3 12.1 11z" fill="${color}" stroke="${stroke}" stroke-width="${sw}" stroke-linejoin="round"/>`,
      flag: `<path d="M9 3v26" stroke="${stroke}" stroke-width="2.4" stroke-linecap="round"/><path d="M10 4h17l-4 5 4 5H10z" fill="${color}" stroke="${stroke}" stroke-width="${sw}" stroke-linejoin="round"/>`,
      home: `<path d="M16 4L3 15h3v13h20V15h3z" fill="${color}" stroke="${stroke}" stroke-width="${sw}" stroke-linejoin="round"/><rect x="13" y="19" width="6" height="9" rx="1" fill="#fff" fill-opacity="0.9"/>`,
      cross: `<path d="M13 3h6v10h10v6H19v10h-6V19H3v-6h10z" fill="${color}" stroke="${stroke}" stroke-width="${sw}" stroke-linejoin="round"/>`,
    };
    const body = shapes[icon] || shapes.pin;
    const w = (32 * scale).toFixed(1);
    const h = (32 * scale).toFixed(1);
    return `<svg xmlns="http://www.w3.org/2000/svg" width="${w}" height="${h}" viewBox="0 0 32 32" style="overflow:visible;display:block">${body}</svg>`;
  }

  function makeIcon(feature, selected, picked) {
    const st = normalizeStyle(feature.style);
    const svg = iconSVG(st.icon, st.color, st.scale);
    const size = Math.max(16, Math.round(32 * st.scale));
    const isPin = st.icon === 'pin';
    const anchor = isPin ? [size / 2, Math.round(30 * st.scale)] : [size / 2, size / 2];
    const tooltipY = isPin ? -Math.round(14 * st.scale) : -Math.round(16 * st.scale);
    const badge = picked ? '<span class="kml-picked-dot"></span>' : '';
    return L.divIcon({
      className: 'kml-div-icon',
      html: `<div style="position:relative;width:${size}px;height:${size}px;filter:drop-shadow(0 2px 3px rgba(0,0,0,0.45)) ${selected ? 'brightness(1.15) drop-shadow(0 0 4px #fff)' : ''}">${svg}${badge}</div>`,
      iconSize: [size, size],
      iconAnchor: anchor,
      tooltipAnchor: [0, tooltipY],
    });
  }

  function status(msg, isError) {
    const s = el('mapStatus');
    s.textContent = msg;
    s.style.color = isError ? '#ff9d9d' : '';
    if (isError) console.error(msg);
  }

  async function api(path, opts) {
    const res = await fetch(path, opts);
    if (!res.ok) {
      let msg = res.statusText;
      try {
        const j = await res.json();
        if (j.error) msg = j.error;
      } catch (_) {}
      throw new Error(msg);
    }
    return res;
  }

  function scheduleAutosave() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      fetch('/api/document', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(state.doc),
      }).catch((e) => status('Autosave failed: ' + e.message, true));
    }, 400);
  }

  function currentDocBody() {
    return JSON.stringify({ document: state.doc, path: state.source || undefined });
  }

  // ---------- map ----------
  function loadTileConfig() {
    try {
      const raw = localStorage.getItem('kmlviewer.tile');
      if (raw) {
        const c = JSON.parse(raw);
        if (c && c.url) return c;
      }
    } catch (_) {}
    return { ...TILE_PRESETS.osm, preset: 'osm' };
  }

  const PICKED_KEY = 'kmlviewer.picked';

  function loadPicked() {
    try {
      const raw = localStorage.getItem(PICKED_KEY);
      if (raw) {
        const p = JSON.parse(raw);
        if (p && Array.isArray(p.features)) {
          return {
            name: typeof p.name === 'string' ? p.name : '',
            features: p.features
              .filter((f) => Number.isFinite(Number(f.lat)) && Number.isFinite(Number(f.lon)))
              .map((f) => ({
                id: f.id || uid(),
                sourceKey: typeof f.sourceKey === 'string' ? f.sourceKey : '',
                name: f.name || '',
                description: f.description || '',
                lat: Number(f.lat),
                lon: Number(f.lon),
                style: normalizeStyle(f.style),
                extended: f.extended || {},
              })),
          };
        }
      }
    } catch (_) {}
    return { name: '', features: [] };
  }

  function persistPicked() {
    try { localStorage.setItem(PICKED_KEY, JSON.stringify(state.picked)); } catch (_) {}
  }

  function applyTileConfig() {
    localStorage.setItem('kmlviewer.tile', JSON.stringify(state.tile));
    if (tileLayer) map.removeLayer(tileLayer);
    tileLayer = L.tileLayer(state.tile.url, {
      attribution: state.tile.attribution || '',
      maxZoom: Number(state.tile.maxZoom) || 19,
      crossOrigin: true,
    }).addTo(map);
    tileLayer.on('tileerror', () => {
      status('Tile load error — check map server settings', true);
    });
    status('Basemap: ' + (state.tile.preset || 'custom') + ' (' + state.tile.url + ')');
  }

  function initMap() {
    map = L.map('map', {
      center: [39.5, -98.35],
      zoom: 4,
      worldCopyJump: true,
      zoomControl: true,
    });
    markerGroup.addTo(map);
    applyTileConfig();

    map.on('click', (e) => {
      if (!state.addMode) return;
      const f = {
        id: uid(),
        name: 'New Point ' + (state.doc.features.length + 1),
        description: '',
        lat: +e.latlng.lat.toFixed(6),
        lon: +e.latlng.lng.toFixed(6),
        style: {
          icon: el('newIcon').value,
          color: el('newColor').value,
          scale: 1,
          labelVisible: false,
        },
        extended: {},
      };
      state.doc.features.push(f);
      setAddMode(false);
      selectFeature(f.id);
      renderAll();
      scheduleAutosave();
      status('Added point at ' + f.lat.toFixed(5) + ', ' + f.lon.toFixed(5));
    });
  }

  function fitAll() {
    if (state.doc.features.length === 0) {
      status('No points to fit');
      return;
    }
    const bounds = L.latLngBounds(state.doc.features.map((f) => [f.lat, f.lon]));
    if (bounds.isValid()) {
      map.fitBounds(bounds, { padding: [50, 50], maxZoom: 16 });
    }
  }

  // ---------- picked points ----------
  function sourceKey(f) {
    return (state.source || state.doc.name || 'document') + '::' + f.id;
  }

  function isPicked(f) {
    if (!f) return false;
    const key = sourceKey(f);
    return state.picked.features.some((p) => p.sourceKey === key);
  }

  function nextPickId() {
    let i = state.picked.features.length + 1;
    while (state.picked.features.some((p) => p.id === 'p' + i)) i++;
    return 'p' + i;
  }

  function defaultPickedName() {
    const base = state.doc.name && state.doc.name !== 'Untitled' ? state.doc.name : 'KML';
    return base + ' - Points of Interest';
  }

  function cloneForPicked(f) {
    return {
      id: nextPickId(),
      sourceKey: sourceKey(f),
      name: f.name || '',
      description: f.description || '',
      lat: f.lat,
      lon: f.lon,
      style: normalizeStyle(f.style),
      extended: Object.assign({}, f.extended || {}),
    };
  }

  function ensurePickedName() {
    if (!state.picked.name.trim()) state.picked.name = defaultPickedName();
  }

  function pickFeature(f) {
    if (!f || isPicked(f)) return;
    ensurePickedName();
    state.picked.features.push(cloneForPicked(f));
    persistPicked();
    renderAll();
    status('Picked ' + (f.name || 'point') + ' (' + state.picked.features.length + ' in subset)');
  }

  function pickFiltered() {
    const needle = state.filter.trim().toLowerCase();
    const items = state.doc.features.filter((f) => (!needle || matches(f, needle)) && !isPicked(f));
    if (items.length === 0) {
      status('No new points match the current filter', true);
      return;
    }
    ensurePickedName();
    for (const f of items) state.picked.features.push(cloneForPicked(f));
    persistPicked();
    renderAll();
    status('Picked ' + items.length + ' point(s) (' + state.picked.features.length + ' total)');
  }

  function removePicked(id) {
    state.picked.features = state.picked.features.filter((p) => p.id !== id);
    persistPicked();
    renderAll();
    status('Removed point from Picked Points');
  }

  function clearPicked() {
    if (state.picked.features.length && !confirm('Clear all ' + state.picked.features.length + ' picked point(s)?')) return;
    state.picked.features = [];
    persistPicked();
    renderAll();
    status('Cleared Picked Points');
  }

  function pickedDocument() {
    return {
      name: state.picked.name.trim() || defaultPickedName(),
      features: state.picked.features.map((p) => ({
        id: p.id,
        name: p.name,
        description: p.description,
        lat: p.lat,
        lon: p.lon,
        style: normalizeStyle(p.style),
        extended: p.extended || {},
      })),
    };
  }

  // ---------- render ----------
  function getSelected() {
    return state.doc.features.find((f) => f.id === state.selectedId) || null;
  }

  // Strip any HTML markup from KML descriptions while keeping readable text.
  function descriptionText(raw) {
    if (!raw) return '';
    try {
      const parsed = new DOMParser().parseFromString('<div>' + raw + '</div>', 'text/html');
      parsed.querySelectorAll('script,style,iframe,object,embed').forEach((n) => n.remove());
      return (parsed.body.textContent || '').replace(/[ \t]+/g, ' ').replace(/\n{3,}/g, '\n\n').trim();
    } catch (_) {
      return raw;
    }
  }

  function popupHTML(f) {
    const name = escapeHTML((f.name || '').trim() || '(unnamed)');
    const desc = escapeHTML(descriptionText(f.description));
    const body = desc
      ? `<div class="point-popup-desc">${desc}</div>`
      : `<div class="point-popup-empty">No description</div>`;
    return `<div class="point-popup"><div class="point-popup-name">${name}</div>${body}</div>`;
  }

  function syncSelectionMarkers(prevId, newId) {
    if (prevId && prevId !== newId) {
      const pm = markers.get(prevId);
      const pf = state.doc.features.find((f) => f.id === prevId);
      if (pm && pf) {
        pm.setIcon(makeIcon(pf, false, isPicked(pf)));
        pm.setZIndexOffset(0);
      }
    }
    if (newId) {
      const nm = markers.get(newId);
      const nf = state.doc.features.find((f) => f.id === newId);
      if (nm && nf) {
        nm.setIcon(makeIcon(nf, true, isPicked(nf)));
        nm.setZIndexOffset(1000);
      }
    }
  }

  function renderMarkers() {
    const openPopupId = state.popupId;
    markerGroup.clearLayers();
    markers.clear();
    const needle = state.filter.trim().toLowerCase();
    for (const f of state.doc.features) {
      const selected = f.id === state.selectedId;
      const m = L.marker([f.lat, f.lon], {
        icon: makeIcon(f, selected, isPicked(f)),
        draggable: true,
        riseOnHover: true,
        zIndexOffset: selected ? 1000 : 0,
      });
      m.bindPopup(popupHTML(f), { maxWidth: 300, minWidth: 160, autoPanPadding: [30, 30] });
      m.on('click', () => selectFeature(f.id, false, true));
      m.on('popupopen', () => {
        state.popupId = f.id;
        const tip = m.getTooltip();
        if (tip && tip.options.permanent) m.closeTooltip();
      });
      m.on('popupclose', () => {
        if (state.popupId === f.id) state.popupId = null;
        const stTip = normalizeStyle(f.style);
        if (stTip.labelVisible && f.name && (!needle || matches(f, needle)) && m.getTooltip()) {
          m.openTooltip();
        }
      });
      m.on('dragend', (ev) => {
        const ll = ev.target.getLatLng();
        f.lat = +ll.lat.toFixed(8);
        f.lon = +ll.lng.toFixed(8);
        renderList();
        if (selected) {
          el('fLat').value = f.lat;
          el('fLon').value = f.lon;
        }
        scheduleAutosave();
        status('Moved ' + (f.name || 'point') + ' to ' + f.lat.toFixed(5) + ', ' + f.lon.toFixed(5));
      });
      const st = normalizeStyle(f.style);
      if (st.labelVisible && f.name && (!needle || matches(f, needle))) {
        m.bindTooltip(f.name, {
          permanent: true,
          direction: 'top',
          className: 'point-label',
          offset: [0, -2],
        });
      }
      m.addTo(markerGroup);
      markers.set(f.id, m);
    }
    if (openPopupId && markers.has(openPopupId)) {
      markers.get(openPopupId).openPopup();
    }
  }

  function matches(f, needle) {
    return (f.name || '').toLowerCase().includes(needle) ||
      (f.description || '').toLowerCase().includes(needle);
  }

  function renderList() {
    const list = el('pointList');
    list.innerHTML = '';
    const needle = state.filter.trim().toLowerCase();
    const items = state.doc.features.filter((f) => !needle || matches(f, needle));
    el('pointCount').textContent = state.doc.features.length + (needle ? ' (' + items.length + ')' : '');

    if (items.length === 0) {
      const empty = document.createElement('div');
      empty.className = 'empty-state';
      empty.style.padding = '14px 12px';
      empty.textContent = state.doc.features.length === 0
        ? 'No points yet. Use "+ Add point" and click on the map to place one, or open a KML file.'
        : 'No points match your filter.';
      list.appendChild(empty);
      return;
    }

    for (const f of items) {
      const item = document.createElement('div');
      item.className = 'point-item' + (f.id === state.selectedId ? ' selected' : '');
      const st = normalizeStyle(f.style);

      const swatch = document.createElement('span');
      swatch.className = 'point-swatch';
      swatch.style.background = st.color;

      const body = document.createElement('div');
      body.className = 'point-item-body';
      const name = document.createElement('div');
      name.className = 'point-item-name';
      name.textContent = f.name || '(unnamed)';
      const coord = document.createElement('div');
      coord.className = 'point-item-coord';
      coord.textContent = f.lat.toFixed(5) + ', ' + f.lon.toFixed(5);
      body.appendChild(name);
      body.appendChild(coord);

      const ic = document.createElement('span');
      ic.className = 'point-item-icon';
      ic.textContent = st.icon;

      const picked = isPicked(f);
      const pickBtn = document.createElement('button');
      pickBtn.className = 'btn btn-small point-pick' + (picked ? ' picked' : '');
      pickBtn.textContent = picked ? '✓' : '+';
      pickBtn.title = picked ? 'Already in Picked Points' : 'Add to Picked Points';
      pickBtn.disabled = picked;
      pickBtn.addEventListener('click', (e) => {
        e.stopPropagation();
        pickFeature(f);
      });

      item.appendChild(swatch);
      item.appendChild(body);
      item.appendChild(ic);
      item.appendChild(pickBtn);
      item.addEventListener('click', () => selectFeature(f.id, true));
      list.appendChild(item);
    }
  }

  function renderDetails() {
    const f = getSelected();
    const form = el('detailsForm');
    const empty = el('noSelection');
    el('btnDelete').disabled = !f;
    const picked = isPicked(f);
    el('btnPick').disabled = !f || picked;
    el('btnPick').textContent = picked ? '✓ Picked' : '+ Pick';
    if (!f) {
      form.style.display = 'none';
      empty.style.display = '';
      return;
    }
    const st = normalizeStyle(f.style);
    empty.style.display = 'none';
    form.style.display = 'flex';
    el('fName').value = f.name || '';
    el('fDescription').value = f.description || '';
    el('fLat').value = f.lat;
    el('fLon').value = f.lon;
    el('fIcon').value = st.icon;
    el('fColor').value = st.color;
    el('fColorText').value = st.color;
    el('fScale').value = st.scale;
    el('fLabelVisible').checked = st.labelVisible;
  }

  function renderChrome() {
    el('docName').textContent = state.doc.name || 'Untitled';
    el('sourceName').textContent = state.source ? '— ' + state.source : '— unsaved';
    el('btnSave').disabled = !state.source;
  }

  function renderPicked() {
    const list = el('pickedList');
    const count = state.picked.features.length;
    el('pickedCount').textContent = String(count);
    el('btnClearPicked').disabled = count === 0;
    el('btnSavePickedAs').disabled = count === 0;
    el('btnExportPicked').disabled = count === 0;
    if (document.activeElement !== el('pickedName')) {
      el('pickedName').value = state.picked.name || '';
    }

    list.innerHTML = '';
    if (count === 0) {
      const empty = document.createElement('div');
      empty.className = 'empty-state';
      empty.style.padding = '14px 12px';
      empty.textContent = 'Use the + button next to a point or "+ Pick" in Selected Point to collect a separate KML of points of interest.';
      list.appendChild(empty);
      return;
    }

    for (const p of state.picked.features) {
      const st = normalizeStyle(p.style);
      const item = document.createElement('div');
      item.className = 'picked-item';

      const swatch = document.createElement('span');
      swatch.className = 'point-swatch';
      swatch.style.background = st.color;

      const body = document.createElement('div');
      body.className = 'point-item-body';
      const name = document.createElement('div');
      name.className = 'point-item-name';
      name.textContent = p.name || '(unnamed)';
      const coord = document.createElement('div');
      coord.className = 'point-item-coord';
      coord.textContent = p.lat.toFixed(5) + ', ' + p.lon.toFixed(5);
      body.appendChild(name);
      body.appendChild(coord);

      const remove = document.createElement('button');
      remove.className = 'btn btn-small point-remove';
      remove.textContent = '×';
      remove.title = 'Remove from Picked Points';
      remove.addEventListener('click', (e) => {
        e.stopPropagation();
        removePicked(p.id);
      });

      item.appendChild(swatch);
      item.appendChild(body);
      item.appendChild(remove);
      item.addEventListener('click', () => {
        const src = state.doc.features.find((f) => sourceKey(f) === p.sourceKey);
        if (src) selectFeature(src.id, true);
        else {
          map.panTo([p.lat, p.lon], { animate: true });
          status('Picked point ' + (p.name || '') + ' (' + p.lat.toFixed(5) + ', ' + p.lon.toFixed(5) + ')');
        }
      });
      list.appendChild(item);
    }
  }

  function renderAll() {
    renderChrome();
    renderMarkers();
    renderList();
    renderDetails();
    renderPicked();
  }

  function selectFeature(id, pan, keepMarkers) {
    const prevId = state.selectedId;
    state.selectedId = id;
    if (keepMarkers) syncSelectionMarkers(prevId, id);
    else renderMarkers();
    renderList();
    renderDetails();
    renderPicked();
    const f = getSelected();
    if (f) {
      if (pan) map.panTo([f.lat, f.lon], { animate: true });
      const m = markers.get(f.id);
      if (m && !m.isPopupOpen()) m.openPopup();
    }
  }

  function setAddMode(on) {
    state.addMode = on;
    el('btnAddMode').classList.toggle('active', on);
    el('btnAddMode').textContent = on ? 'Click map to place...' : '+ Add point';
    map.getContainer().style.cursor = on ? 'crosshair' : '';
    status(on ? 'Add mode: click anywhere on the map to place a new point (Esc to cancel)' : 'Add mode off');
  }

  // ---------- form editing ----------
  function updateSelected(patch) {
    const f = getSelected();
    if (!f) return;
    Object.assign(f, patch);
    if (patch.style) f.style = normalizeStyle(patch.style);
    scheduleAutosave();
  }

  function currentStyleFromForm() {
    return normalizeStyle({
      icon: el('fIcon').value,
      color: el('fColorText').value,
      scale: el('fScale').value,
      labelVisible: el('fLabelVisible').checked,
    });
  }

  function wireForm() {
    el('fName').addEventListener('input', (e) => {
      updateSelected({ name: e.target.value });
      renderList();
      renderMarkers();
    });
    el('fDescription').addEventListener('input', (e) => {
      updateSelected({ description: e.target.value });
      renderMarkers(); // tooltip unaffected but cheap
    });
    el('fLat').addEventListener('change', (e) => {
      const v = parseFloat(e.target.value);
      if (!Number.isFinite(v) || v < -90 || v > 90) { status('Latitude must be between -90 and 90', true); renderDetails(); return; }
      updateSelected({ lat: v });
      renderMarkers();
      renderList();
      map.panTo([v, getSelected().lon]);
    });
    el('fLon').addEventListener('change', (e) => {
      const v = parseFloat(e.target.value);
      if (!Number.isFinite(v) || v < -180 || v > 180) { status('Longitude must be between -180 and 180', true); renderDetails(); return; }
      updateSelected({ lon: v });
      renderMarkers();
      renderList();
      map.panTo([getSelected().lat, v]);
    });
    for (const id of ['fIcon', 'fColor', 'fColorText', 'fScale', 'fLabelVisible']) {
      el(id).addEventListener('change', () => {
        const st = currentStyleFromForm();
        el('fColor').value = st.color;
        el('fColorText').value = st.color;
        updateSelected({ style: st });
        renderMarkers();
        renderList();
      });
    }
    el('fColor').addEventListener('input', () => {
      el('fColorText').value = el('fColor').value;
    });
    el('fColorText').addEventListener('change', () => {
      if (!/^#[0-9a-fA-F]{6}$/.test(el('fColorText').value.trim())) {
        status('Color must be #rrggbb (e.g. #3388ff)', true);
        renderDetails();
        return;
      }
    });
  }

  // ---------- document actions ----------
  function loadDocument(doc, source) {
    state.doc = {
      name: doc.name || 'Untitled',
      features: (doc.features || []).map((f) => ({
        id: f.id || uid(),
        name: f.name || '',
        description: f.description || '',
        lat: Number(f.lat),
        lon: Number(f.lon),
        style: normalizeStyle(f.style),
        extended: f.extended || {},
      })).filter((f) => Number.isFinite(f.lat) && Number.isFinite(f.lon)),
    };
    state.source = source || '';
    state.selectedId = null;
    setAddMode(false);
    renderAll();
    if (state.doc.features.length > 0) fitAll();
    fetch('/api/document', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(state.doc) }).catch(() => {});
    status('Loaded ' + state.doc.features.length + ' point(s)');
  }

  async function doLoadPath(path) {
    try {
      const res = await api('/api/load-path', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path }),
      });
      const j = await res.json();
      loadDocument(j.document, j.source);
      closeModal();
    } catch (e) {
      status('Load failed: ' + e.message, true);
      throw e;
    }
  }

  async function doSave(path) {
    try {
      const res = await api('/api/save', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path, document: state.doc }),
      });
      const j = await res.json();
      state.source = j.path;
      renderChrome();
      status('Saved to ' + j.path);
      closeModal();
    } catch (e) {
      status('Save failed: ' + e.message, true);
      throw e;
    }
  }

  async function downloadDocument(doc) {
    const res = await fetch('/api/export', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ document: doc }),
    });
    if (!res.ok) throw new Error(res.statusText);
    const blob = await res.blob();
    const disp = res.headers.get('Content-Disposition') || '';
    const match = /filename="([^"]+)"/.exec(disp);
    const filename = match ? match[1] : (doc.name || 'export') + '.kml';
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    status('Exported ' + filename);
  }

  async function doExport() {
    try { await downloadDocument(state.doc); }
    catch (e) { status('Export failed: ' + e.message, true); }
  }

  async function doExportPicked() {
    try { await downloadDocument(pickedDocument()); }
    catch (e) { status('Picked export failed: ' + e.message, true); }
  }

  async function doSavePickedAs(path) {
    try {
      const res = await api('/api/export-to-path', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path, document: pickedDocument() }),
      });
      const j = await res.json();
      status('Saved picked points to ' + j.path);
      closeModal();
    } catch (e) {
      status('Save failed: ' + e.message, true);
      throw e;
    }
  }

  // ---------- native save dialog ----------
  function defaultFileName(name) {
    const base = (name || 'export').trim().replace(/[\\/]+$/, '').split(/[\\/]/).pop() || 'export';
    return /\.kml$/i.test(base) ? base : base + '.kml';
  }

  // Returns a chosen path, null when the user cancelled, or undefined when the
  // native dialog is unavailable (caller falls back to the typed-path modal).
  async function chooseSavePath(defaultName) {
    try {
      const res = await api('/api/choose-save-path', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ defaultName: defaultName || 'export.kml' }),
      });
      const j = await res.json();
      if (j.cancelled) return null;
      if (!j.available || !j.path) return undefined;
      return j.path;
    } catch (e) {
      status('Save dialog failed: ' + e.message, true);
      return undefined;
    }
  }

  async function saveAsMain() {
    const path = await chooseSavePath(defaultFileName(state.source || state.doc.name || 'export'));
    if (path === null) { status('Save cancelled'); return; }
    if (path === undefined) return showPathModal('save');
    try { await doSave(path); } catch (e) {}
  }

  async function saveAsPicked() {
    const name = defaultFileName(state.picked.name.trim() || defaultPickedName());
    const path = await chooseSavePath(name);
    if (path === null) { status('Save cancelled'); return; }
    if (path === undefined) {
      return showPathModal('save', {
        title: 'Save Picked Points as KML',
        label: 'Full path to write the picked-points KML file',
        value: name,
        button: 'Save picked KML',
        onConfirm: doSavePickedAs,
      });
    }
    try { await doSavePickedAs(path); } catch (e) {}
  }

  // ---------- modals ----------
  let modalCleanup = null;

  function openModal(title, bodyHTML, footerHTML) {
    el('modalTitle').textContent = title;
    el('modalBody').innerHTML = bodyHTML;
    el('modalFooter').innerHTML = footerHTML || '<button class="btn" data-close>Close</button>';
    el('modalOverlay').style.display = 'flex';
    el('modalOverlay').querySelectorAll('[data-close]').forEach((b) => b.addEventListener('click', closeModal));
    if (modalCleanup) modalCleanup();
  }

  function closeModal() {
    el('modalOverlay').style.display = 'none';
    if (modalCleanup) { modalCleanup(); modalCleanup = null; }
  }

  function showPathModal(kind, options) {
    const isLoad = kind === 'load';
    const opts = options || {};
    const title = opts.title || (isLoad ? 'Open KML by path' : 'Save KML as...');
    const label = opts.label || (isLoad ? 'Full path to a .kml file on this computer' : 'Full path to write the .kml file');
    const value = opts.value !== undefined ? opts.value
      : (isLoad ? '' : (state.source || (state.doc.name || 'export') + '.kml'));
    const button = opts.button || (isLoad ? 'Open' : 'Save');
    openModal(
      title,
      `<div class="modal-section">
        <label>${escapeHTML(label)}</label>
        <input type="text" class="input" id="modalPath" value="${escapeHTML(value)}" placeholder="/path/to/file.kml" />
      </div>
      <div class="modal-help">The path is resolved on the machine running the KML Viewer server.</div>`,
      `<button class="btn" data-close>Cancel</button><button class="btn btn-primary" id="modalConfirm">${escapeHTML(button)}</button>`
    );
    const input = el('modalPath');
    input.focus();
    input.select();
    const confirm = async () => {
      const p = input.value.trim();
      if (!p) return;
      el('modalConfirm').disabled = true;
      try {
        if (opts.onConfirm) await opts.onConfirm(p);
        else if (isLoad) await doLoadPath(p);
        else await doSave(p);
        closeModal();
      } catch (_) {
        el('modalConfirm').disabled = false;
      }
    };
    el('modalConfirm').addEventListener('click', confirm);
    input.addEventListener('keydown', (e) => { if (e.key === 'Enter') confirm(); });
    modalCleanup = () => {};
  }

  function showSettingsModal() {
    const t = state.tile;
    const presetOptions = Object.entries(TILE_PRESETS)
      .map(([k, v]) => `<option value="${k}" ${t.preset === k ? 'selected' : ''}>${escapeHTML(v.label)}</option>`)
      .join('') + `<option value="custom" ${t.preset === 'custom' ? 'selected' : ''}>Custom XYZ tile URL</option>`;

    openModal(
      'Map Settings',
      `<div class="modal-section">
        <label>Basemap source</label>
        <select class="input" id="setPreset">${presetOptions}</select>
      </div>
      <div class="modal-section">
        <label>Tile URL template</label>
        <input type="text" class="input" id="setUrl" value="${escapeHTML(t.url)}" />
        <div class="modal-help">Use <code>{z}</code>, <code>{x}</code>, <code>{y}</code> placeholders. For a <a href="https://github.com/skinnyrad/MapMyGo" target="_blank" rel="noopener">MapMyGo</a> server running on port 3857, use <code>http://127.0.0.1:3857/tiles/{z}/{x}/{y}.png</code>. MapMyGo serves raster PNG tiles from both MBTiles and vector MBTiles/PMTiles files, so no extra setup is needed.</div>
      </div>
      <div class="modal-row">
        <div class="modal-section" style="flex:1">
          <label>Attribution</label>
          <input type="text" class="input" id="setAttr" value="${escapeHTML(t.attribution || '')}" />
        </div>
        <div class="modal-section" style="width:110px">
          <label>Max zoom</label>
          <input type="number" class="input" id="setMaxZoom" value="${Number(t.maxZoom) || 19}" min="1" max="22" />
        </div>
      </div>
      <div class="modal-heading" style="font-weight:600;font-size:12px;color:var(--text-muted);text-transform:uppercase;letter-spacing:0.6px">Marker color palette</div>
      <div class="modal-help">New points use the icon and color selected in the map toolbar. Existing point styles can be changed in the Selected Point panel, including icon shape, color, scale, and label visibility.</div>`,
      `<button class="btn" data-close>Cancel</button><button class="btn btn-primary" id="modalConfirm">Apply</button>`
    );
    const preset = el('setPreset');
    preset.addEventListener('change', () => {
      const k = preset.value;
      if (TILE_PRESETS[k]) {
        el('setUrl').value = TILE_PRESETS[k].url;
        el('setAttr').value = TILE_PRESETS[k].attribution;
        el('setMaxZoom').value = TILE_PRESETS[k].maxZoom;
      }
    });
    el('modalConfirm').addEventListener('click', () => {
      state.tile = {
        preset: preset.value,
        url: el('setUrl').value.trim(),
        attribution: el('setAttr').value.trim(),
        maxZoom: Number(el('setMaxZoom').value) || 19,
      };
      applyTileConfig();
      closeModal();
    });
    modalCleanup = () => {};
  }

  function escapeHTML(s) {
    return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  // ---------- sidebar splitters (3 panels, 2 resizable seams) ----------
  function initSidebarSplitters() {
    const sidebar = document.querySelector('.sidebar');
    const splitters = Array.from(sidebar.querySelectorAll('.sidebar-splitter'));
    if (splitters.length !== 2) return;
    const KEY = 'kmlviewer.split';
    const DEFAULTS = [1 / 3, 1 / 3, 1 / 3];
    const MINS = [100, 100, 155]; // Points, Selected Point, Picked Points
    let dragging = -1;

    function seamsTotal() {
      return splitters.reduce((a, s) => a + s.offsetHeight, 0);
    }
    function usableHeight() {
      return Math.max(1, sidebar.clientHeight - seamsTotal());
    }
    function minFor(i, usable) {
      return Math.min(MINS[i], usable * 0.33);
    }
    function clamp(px, min, max) {
      return Math.max(min, Math.min(px, Math.max(min, max)));
    }
    function loadRatios() {
      try {
        const v = JSON.parse(localStorage.getItem(KEY));
        if (Array.isArray(v) && v.length === 3 && v.every((r) => Number.isFinite(r) && r > 0)) {
          const sum = v.reduce((a, b) => a + b, 0);
          return v.map((r) => r / sum);
        }
      } catch (_) {}
      return DEFAULTS.slice();
    }
    function saveRatios(r) {
      try { localStorage.setItem(KEY, JSON.stringify(r)); } catch (_) {}
    }
    function heightsFrom(ratios, usable) {
      const h = [0, 0, 0];
      h[0] = clamp(ratios[0] * usable, minFor(0, usable), usable - minFor(1, usable) - minFor(2, usable));
      h[1] = clamp(ratios[1] * usable, minFor(1, usable), usable - h[0] - minFor(2, usable));
      h[2] = Math.max(minFor(2, usable), usable - h[0] - h[1]);
      const total = h[0] + h[1] + h[2];
      if (total > usable) {
        const k = usable / total;
        h[0] *= k; h[1] *= k; h[2] *= k;
      }
      return h;
    }
    function applyRatios(ratios, persist) {
      const usable = usableHeight();
      const h = heightsFrom(ratios, usable);
      sidebar.style.setProperty('--points-height', h[0].toFixed(1) + 'px');
      sidebar.style.setProperty('--details-height', h[1].toFixed(1) + 'px');
      const eff = h.map((x) => x / usable);
      if (persist) saveRatios(eff);
      let cumulative = 0;
      splitters.forEach((s, i) => {
        cumulative += eff[i];
        s.setAttribute('aria-valuenow', String(Math.round(cumulative * 100)));
      });
      return eff;
    }
    function setSeam(i, firstPx) {
      const usable = usableHeight();
      const h = heightsFrom(loadRatios(), usable);
      const combined = h[i] + h[i + 1];
      const first = clamp(firstPx, minFor(i, usable), combined - minFor(i + 1, usable));
      const next = h.map((x) => x / usable);
      next[i] = first / usable;
      next[i + 1] = (combined - first) / usable;
      applyRatios(next, true);
    }
    function topOfPanel(i, h) {
      let top = sidebar.getBoundingClientRect().top;
      for (let k = 0; k < i; k++) top += h[k] + splitters[k].offsetHeight;
      return top;
    }

    splitters.forEach((splitter, i) => {
      splitter.addEventListener('pointerdown', (e) => {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        dragging = i;
        splitter.setPointerCapture(e.pointerId);
        splitter.classList.add('active');
        document.body.classList.add('resizing');
        e.preventDefault();
      });
      splitter.addEventListener('pointermove', (e) => {
        if (dragging !== i) return;
        const usable = usableHeight();
        const h = heightsFrom(loadRatios(), usable);
        setSeam(i, e.clientY - topOfPanel(i, h));
      });
      const endDrag = (e) => {
        if (dragging !== i) return;
        dragging = -1;
        splitter.classList.remove('active');
        document.body.classList.remove('resizing');
        if (splitter.hasPointerCapture(e.pointerId)) splitter.releasePointerCapture(e.pointerId);
      };
      splitter.addEventListener('pointerup', endDrag);
      splitter.addEventListener('pointercancel', endDrag);

      splitter.addEventListener('dblclick', () => {
        const usable = usableHeight();
        const h = heightsFrom(loadRatios(), usable);
        setSeam(i, (h[i] + h[i + 1]) / 2);
      });
      splitter.addEventListener('keydown', (e) => {
        const usable = usableHeight();
        const h = heightsFrom(loadRatios(), usable);
        let first = h[i];
        if (e.key === 'ArrowUp') first -= 20;
        else if (e.key === 'ArrowDown') first += 20;
        else if (e.key === 'Home') first = 0;
        else if (e.key === 'End') first = h[i] + h[i + 1];
        else return;
        e.preventDefault();
        setSeam(i, first);
      });
    });

    window.addEventListener('resize', () => applyRatios(loadRatios(), false));
    applyRatios(loadRatios(), false);
    requestAnimationFrame(() => applyRatios(loadRatios(), false));
  }

  // ---------- wire up ----------
  function wire() {
    el('btnNew').addEventListener('click', async () => {
      if (state.doc.features.length && !confirm('Start a new empty document? Unsaved changes will be lost.')) return;
      try {
        const res = await api('/api/new', { method: 'POST' });
        const j = await res.json();
        loadDocument(j.document, '');
      } catch (e) { status('New failed: ' + e.message, true); }
    });

    el('fileInput').addEventListener('change', async (e) => {
      const file = e.target.files[0];
      if (!file) return;
      const form = new FormData();
      form.append('file', file);
      try {
        const res = await api('/api/load', { method: 'POST', body: form });
        const j = await res.json();
        loadDocument(j.document, '');
      } catch (err) {
        status('Open failed: ' + err.message, true);
      }
      e.target.value = '';
    });

    el('btnLoadPath').addEventListener('click', () => showPathModal('load'));
    el('btnSaveAs').addEventListener('click', saveAsMain);
    el('btnSave').addEventListener('click', async () => {
      if (!state.source) return saveAsMain();
      try { await doSave(state.source); } catch (e) {}
    });
    el('btnExport').addEventListener('click', doExport);
    el('btnSettings').addEventListener('click', showSettingsModal);

    // Picked points auxiliary tool
    el('btnPick').addEventListener('click', () => pickFeature(getSelected()));
    el('btnPickFiltered').addEventListener('click', pickFiltered);
    el('btnClearPicked').addEventListener('click', clearPicked);
    el('btnExportPicked').addEventListener('click', doExportPicked);
    el('btnSavePickedAs').addEventListener('click', saveAsPicked);
    el('pickedName').addEventListener('input', (e) => {
      state.picked.name = e.target.value;
      persistPicked();
    });
    el('pickedName').addEventListener('change', () => {
      if (!state.picked.name.trim()) {
        state.picked.name = defaultPickedName();
        el('pickedName').value = state.picked.name;
        persistPicked();
      }
    });
    el('btnAddMode').addEventListener('click', () => setAddMode(!state.addMode));
    el('btnFit').addEventListener('click', fitAll);
    el('btnDelete').addEventListener('click', () => {
      const f = getSelected();
      if (!f) return;
      state.doc.features = state.doc.features.filter((x) => x.id !== f.id);
      state.selectedId = null;
      renderAll();
      scheduleAutosave();
      status('Deleted ' + (f.name || 'point'));
    });
    el('filterInput').addEventListener('input', (e) => {
      state.filter = e.target.value;
      renderList();
      renderMarkers();
    });
    el('modalClose').addEventListener('click', closeModal);
    el('modalOverlay').addEventListener('click', (e) => { if (e.target === el('modalOverlay')) closeModal(); });
    document.addEventListener('keydown', (e) => {
      if (e.key === 'Escape') {
        if (el('modalOverlay').style.display === 'flex') closeModal();
        else if (state.addMode) setAddMode(false);
      }
      if ((e.key === 'Delete' || e.key === 'Backspace') && state.selectedId &&
          !['INPUT', 'TEXTAREA', 'SELECT'].includes(document.activeElement.tagName)) {
        el('btnDelete').click();
      }
    });
    wireForm();
  }

  async function boot() {
    initMap();
    wire();
    initSidebarSplitters();
    try {
      const res = await api('/api/document');
      const j = await res.json();
      loadDocument(j.document, j.source);
    } catch (e) {
      status('Failed to load document: ' + e.message, true);
    }
  }

  boot();
})();
