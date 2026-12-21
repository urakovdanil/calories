function showChartTooltip(tip, host, svg, x, y, text) {
  tip.textContent = text;
  tip.hidden = false;
  const scale = svg.getBoundingClientRect().width / svg.viewBox.baseVal.width;
  const left = Math.max(8, Math.min(x * scale + 12, host.clientWidth - tip.offsetWidth - 8));
  const above = y * scale - tip.offsetHeight - 12;
  const top = Math.max(8, Math.min(above >= 8 ? above : y * scale + 12, host.clientHeight - tip.offsetHeight - 8));
  tip.style.left = left + 'px'; tip.style.top = top + 'px';
}

/* Period slider under a chart (#<name>-range): returns the points between its two thumbs.
   The window is kept as dates, so it survives a save; an edge left at the first or last
   point stays pinned there when days are added. Averages come from all points, not the window. */
const chartWindows = {};
function chartWindow(name, points, redraw) {
  const host = document.getElementById(name + '-range');
  const from = host.querySelector('.range-from'), to = host.querySelector('.range-to');
  const state = chartWindows[name] || (chartWindows[name] = {from: null, to: null});
  const last = points.length - 1;
  host.hidden = last < 1;
  if (last < 1) return points;
  let a = state.from === null ? 0 : points.findIndex(p => p.date >= state.from);
  let b = state.to === null ? last : points.findLastIndex(p => p.date <= state.to);
  a = Math.min(Math.max(a, 0), last - 1);
  b = Math.min(Math.max(b, a + 1), last);
  const label = i => points[i].date.split('-').reverse().join('.');
  for (const input of [from, to]) input.max = last;
  from.value = a; to.value = b;
  from.setAttribute('aria-valuetext', label(a)); to.setAttribute('aria-valuetext', label(b));
  from.classList.toggle('on-top', a > last / 2);
  host.style.setProperty('--from', a / last); host.style.setProperty('--to', b / last);
  from.oninput = () => { const i = Math.min(Number(from.value), b - 1); state.from = i === 0 ? null : points[i].date; redraw(); };
  to.oninput = () => { const i = Math.max(Number(to.value), a + 1); state.to = i === last ? null : points[i].date; redraw(); };
  return points.slice(a, b + 1);
}

/* Weight trend: an exponentially smoothed average with 10% smoothing per day (The Hacker's Diet),
   T = T' + (1 − 0.9^Δ)(W − T'), Δ = days since the previous weigh-in, so a gap decays the old trend
   as if the missing days had been weighed at today's value. Starts at the first weight. */
(function (root) {
  'use strict';
  const DAY = 86400000, KEEP = 0.9;
  function prepare(records) {
    const points = records.map(row => ({date: row.date, time: Date.parse(row.date + 'T12:00:00Z'), weight: Number(row.weight)}))
      .filter(p => Number.isFinite(p.time) && Number.isFinite(p.weight) && p.weight > 0)
      .sort((a, b) => a.time - b.time);
    let trend = null, previous = null;
    return points.map(point => {
      trend = trend === null ? point.weight : trend + (1 - KEEP ** Math.round((point.time - previous) / DAY)) * (point.weight - trend);
      previous = point.time;
      return {...point, trend};
    });
  }
  function draw(records) {
    const container = document.getElementById('weight-plot');
    if (!container || container.closest('[hidden]')) return;
    const points = chartWindow('weight', prepare(records), () => draw(records)), svg = document.getElementById('weight-svg');
    const empty = document.getElementById('weight-empty');
    const tip = document.getElementById('weight-detail'); tip.hidden = true;
    empty.hidden = points.length > 0;
    svg.toggleAttribute('hidden', points.length === 0);
    document.getElementById('weight-summary').textContent = '';
    svg.replaceChildren();
    if (!points.length) return;
    const width = Math.max(220, container.clientWidth), height = 340;
    const left = 52, right = width - 15, top = 24, bottom = height - 62;
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    const values = points.flatMap(p => [p.weight, p.trend]);
    const low = Math.min(...values), high = Math.max(...values), padding = Math.max(.3, (high - low) * .15);
    const ymin = Math.max(0, low - padding), ymax = high + padding;
    const tmin = points[0].time - (points.length === 1 ? DAY / 2 : 0);
    const tmax = points.at(-1).time + (points.length === 1 ? DAY / 2 : 0);
    const x = time => left + (time - tmin) / (tmax - tmin) * (right - left);
    const y = value => bottom - (value - ymin) / (ymax - ymin) * (bottom - top);
    const num = n => n.toLocaleString('ru-RU', {minimumFractionDigits: 2, maximumFractionDigits: 2});
    const date = value => value.split('-').reverse().join('.');
    function element(tag, attrs, text) {
      const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
      for (const [key, value] of Object.entries(attrs || {})) node.setAttribute(key, value);
      if (text !== undefined) node.textContent = text;
      svg.append(node);
      return node;
    }
    element('title', {}, 'Ежедневный вес и сглаженный тренд');
    element('desc', {}, `Период: ${date(points[0].date)} — ${date(points.at(-1).date)}. Выберите дату наведением, нажатием или стрелками клавиатуры на графике.`);
    element('text', {x: left, y: 15, class: 'axis-label'}, 'Вес, кг');
    for (let i = 0; i < 5; i++) {
      const value = ymin + (ymax - ymin) * i / 4;
      element('line', {x1: left, x2: right, y1: y(value), y2: y(value), class: 'chart-grid'});
      element('text', {x: left - 8, y: y(value) + 4, 'text-anchor': 'end', class: 'axis-label'}, value.toLocaleString('ru-RU', {maximumFractionDigits: 1}));
    }
    const ticks = Math.min(points.length, width < 450 ? 3 : 6);
    for (let i = 0; i < ticks; i++) {
      const point = points[Math.round(i * (points.length - 1) / Math.max(1, ticks - 1))];
      element('text', {x: x(point.time), y: bottom + 24, 'text-anchor': i === 0 ? 'start' : i === ticks - 1 ? 'end' : 'middle', class: 'axis-label'}, date(point.date).slice(0, 5));
    }
    element('text', {x: (left + right) / 2, y: height - 8, 'text-anchor': 'middle', class: 'axis-label'}, 'Дата');
    /* The daily line breaks at a missing day; the trend is defined across gaps, so it is drawn through them. */
    function pathFor(key, bridge) {
      let path = '', previous = null;
      for (const p of points) {
        path += `${previous && (bridge || p.time - previous.time === DAY) ? 'L' : 'M'}${x(p.time)},${y(p[key])} `;
        previous = p;
      }
      return path;
    }
    element('path', {d: pathFor('weight', false), class: 'weight-daily', fill: 'none'});
    element('path', {d: pathFor('trend', true), class: 'weight-average', fill: 'none'});
    for (const p of points) {
      element('circle', {cx: x(p.time), cy: y(p.weight), r: 3, class: 'weight-dot'});
      element('circle', {cx: x(p.time), cy: y(p.trend), r: 2.5, class: 'average-dot'});
    }
    const guide = element('line', {y1: top, y2: bottom, class: 'chart-guide'});
    const marker = element('circle', {r: 5, class: 'selected-weight'});
    const remembered = svg.dataset.date;
    let selected = remembered ? points.findIndex(p => p.date === remembered) : points.length - 1;
    if (selected < 0) selected = points.length - 1;
    function select(index, show = true) {
      const p = points[index];
      selected = index;
      svg.dataset.date = p.date;
      svg.setAttribute('aria-label', `${date(p.date)}: ${num(p.weight)} кг; тренд: ${num(p.trend)} кг`);
      const text = `${date(p.date)}\nВес: ${num(p.weight)} кг\nТренд: ${num(p.trend)} кг`;
      if (show) showChartTooltip(tip, container, svg, x(p.time), y(p.weight), text);
      guide.setAttribute('x1', x(p.time)); guide.setAttribute('x2', x(p.time));
      marker.setAttribute('cx', x(p.time)); marker.setAttribute('cy', y(p.weight));
    }
    const selectPointer = event => {
      const bounds = svg.getBoundingClientRect();
      const hit = (event.clientX - bounds.left) / bounds.width * width;
      let nearest = 0;
      points.forEach((p, i) => { if (Math.abs(x(p.time) - hit) < Math.abs(x(points[nearest].time) - hit)) nearest = i; });
      select(nearest);
    };
    svg.onpointerdown = selectPointer;
    svg.onpointermove = event => { if (event.pointerType !== 'touch') selectPointer(event); };
    svg.onpointerleave = event => { if (event.pointerType !== 'touch') tip.hidden = true; };
    svg.onfocus = () => select(selected);
    svg.onblur = () => { tip.hidden = true; };
    svg.onkeydown = event => {
      if (event.key === 'Escape') tip.hidden = true;
      if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
        event.preventDefault();
        select(event.key === 'Home' ? 0 : event.key === 'End' ? points.length - 1 : Math.max(0, Math.min(points.length - 1, selected + (event.key === 'ArrowRight' ? 1 : -1))));
      }
    };
    select(selected, false);
    const latest = points.at(-1);
    document.getElementById('weight-summary').textContent = `${date(points[0].date)} — ${date(latest.date)} · Измерений: ${points.length} · Последний вес: ${num(latest.weight)} кг`;
  }
  root.WeightChart = {prepare, draw};
  if (typeof module !== 'undefined') module.exports = {prepare};
})(globalThis);

(function (root) {
  'use strict';
  const DAY = 86400000;
  function prepare(records) {
    const rows = records.map(row => ({...row, time: Date.parse(row.date + 'T12:00:00Z'), steps: row.steps === '' || row.steps == null ? null : Number(row.steps)}))
      .filter(row => Number.isFinite(row.time)).sort((a, b) => a.time - b.time);
    const byDay = new Map(rows.filter(row => Number.isFinite(row.steps) && row.steps >= 0).map(row => [row.time, row.steps]));
    return rows.map(row => {
      const week = Array.from({length: 7}, (_, i) => byDay.get(row.time - i * DAY));
      return {...row, average: week.every(n => n !== undefined) ? week.reduce((a, b) => a + b, 0) / 7 : null};
    });
  }
  function category(training) {
    const text = (training || '').toLowerCase();
    if (text === 'без тренировки') return ['rest', 'Отдых'];
    if (text.includes('силов')) return ['strength', 'Силовая'];
    if (text.includes('дорожк') || text.includes('кардио')) return ['cardio', 'Кардио'];
    if (text.includes('ходьб')) return ['walking', 'Ходьба'];
    return ['other', 'Другое'];
  }
  const format = n => Math.round(n).toLocaleString('ru-RU');
  const fullDate = date => date.split('-').reverse().join('.');
  function drawSteps(rows) {
    const host = document.getElementById('steps-plot'), svg = document.getElementById('steps-svg');
    const tip = document.getElementById('steps-detail'); tip.hidden = true;
    const points = chartWindow('steps', rows.filter(row => Number.isFinite(row.steps) && row.steps >= 0), () => drawSteps(rows));
    svg.replaceChildren(); svg.toggleAttribute('hidden', !points.length);
    document.getElementById('steps-empty').hidden = points.length > 0;
    document.getElementById('steps-summary').textContent = '';
    if (!points.length) return;
    const w = Math.max(220, host.clientWidth), h = 310, left = 66, right = w - 14, top = 26, bottom = h - 56;
    const start = points[0].time - DAY / 2, end = points.at(-1).time + DAY / 2;
    const ymax = Math.max(1000, Math.ceil(Math.max(...points.map(p => p.steps)) / 5000) * 5000);
    const x = t => left + (t - start) / (end - start) * (right - left);
    const y = n => bottom - n / ymax * (bottom - top);
    svg.setAttribute('viewBox', `0 0 ${w} ${h}`);
    function add(tag, attrs, text) {
      const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
      for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
      if (text !== undefined) node.textContent = text;
      svg.append(node); return node;
    }
    add('title', {}, 'Количество шагов по дням и среднее за семь дней');
    add('desc', {}, 'Для просмотра точных значений наведите указатель, нажмите на график или используйте стрелки клавиатуры.');
    add('text', {x: left, y: 15}, 'Шаги');
    for (let i = 0; i <= 4; i++) {
      const value = ymax * i / 4;
      add('line', {x1: left, x2: right, y1: y(value), y2: y(value), class: 'chart-grid'});
      add('text', {x: left - 8, y: y(value) + 4, 'text-anchor': 'end'}, value ? (value / 1000).toLocaleString('ru-RU', {maximumFractionDigits: 2}) + ' тыс.' : '0');
    }
    const barWidth = Math.min(22, (right - left) / ((end - start) / DAY) * .7);
    for (const point of points) add('rect', {x: x(point.time) - barWidth / 2, y: y(point.steps), width: barWidth, height: bottom - y(point.steps), class: 'steps-bar'});
    let path = '', previous = null;
    for (const point of points) {
      if (point.average === null) { previous = null; continue; }
      path += `${previous && point.time - previous.time === DAY ? 'L' : 'M'}${x(point.time)},${y(point.average)} `;
      previous = point;
    }
    add('path', {d: path, fill: 'none', class: 'weight-average'});
    for (const point of points) if (point.average !== null) add('circle', {cx: x(point.time), cy: y(point.average), r: 2.5, class: 'average-dot'});
    const ticks = Math.min(points.length, w < 450 ? 3 : 6);
    for (let i = 0; i < ticks; i++) {
      const p = points[Math.round(i * (points.length - 1) / Math.max(1, ticks - 1))];
      add('text', {x: x(p.time), y: bottom + 23, 'text-anchor': i === 0 ? 'start' : i === ticks - 1 ? 'end' : 'middle'}, fullDate(p.date).slice(0, 5));
    }
    add('text', {x: (left + right) / 2, y: h - 7, 'text-anchor': 'middle'}, 'Дата');
    const guide = add('line', {y1: top, y2: bottom, class: 'chart-guide'});
    let selected = points.findIndex(p => p.date === svg.dataset.date);
    if (selected < 0) selected = points.length - 1;
    function select(index, show = true) {
      const p = points[index]; selected = index; svg.dataset.date = p.date;
      svg.setAttribute('aria-label', `${fullDate(p.date)}: ${format(p.steps)} шагов; среднее за 7 дней: ${p.average === null ? 'недостаточно данных' : format(p.average)}; ${p.training}`);
      const text = `${fullDate(p.date)}\nШаги: ${format(p.steps)}\nСреднее за 7 дней: ${p.average === null ? 'недостаточно данных' : format(p.average)}\n${p.training}`;
      if (show) showChartTooltip(tip, host, svg, x(p.time), y(p.steps), text);
      guide.setAttribute('x1', x(p.time)); guide.setAttribute('x2', x(p.time));
    }
    const selectPointer = event => {
      const bounds = svg.getBoundingClientRect(), hit = (event.clientX - bounds.left) / bounds.width * w;
      let index = 0;
      points.forEach((p, i) => { if (Math.abs(x(p.time) - hit) < Math.abs(x(points[index].time) - hit)) index = i; });
      select(index);
    };
    svg.onpointerdown = selectPointer;
    svg.onpointermove = event => { if (event.pointerType !== 'touch') selectPointer(event); };
    svg.onpointerleave = event => { if (event.pointerType !== 'touch') tip.hidden = true; };
    svg.onfocus = () => select(selected);
    svg.onblur = () => { tip.hidden = true; };
    svg.onkeydown = event => {
      if (event.key === 'Escape') tip.hidden = true;
      if (['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) {
        event.preventDefault();
        select(event.key === 'Home' ? 0 : event.key === 'End' ? points.length - 1 : Math.max(0, Math.min(points.length - 1, selected + (event.key === 'ArrowRight' ? 1 : -1))));
      }
    };
    select(selected, false);
    const total = points.reduce((sum, p) => sum + p.steps, 0);
    document.getElementById('steps-summary').textContent = `В среднем: ${format(total / points.length)} шагов/день · Всего: ${format(total)} · Дней с данными: ${points.length}`;
  }
  function drawTraining(rows) {
    const calendar = document.getElementById('training-calendar'), distribution = document.getElementById('training-distribution');
    calendar.replaceChildren(); distribution.replaceChildren();
    document.getElementById('training-empty').hidden = rows.length > 0;
    document.getElementById('training-summary').textContent = '';
    document.getElementById('training-detail').textContent = '';
    if (!rows.length) return;
    const counts = new Map();
    for (const row of rows) counts.set(row.training, (counts.get(row.training) || 0) + 1);
    const rest = rows.filter(row => category(row.training)[0] === 'rest').length;
    document.getElementById('training-summary').textContent = `Дней с тренировкой: ${rows.length - rest} · Без тренировки: ${rest} · ${fullDate(rows[0].date)} — ${fullDate(rows.at(-1).date)}`;
    for (const [training, count] of [...counts].sort((a, b) => b[1] - a[1])) {
      const line = document.createElement('div'); line.className = 'training-count-row';
      const label = document.createElement('span'); label.textContent = training;
      const track = document.createElement('div'); track.className = 'training-count-track';
      const bar = document.createElement('div'); bar.className = 'training-count-bar ' + category(training)[0]; bar.style.width = `${100 * count / rows.length}%`;track.append(bar);track.setAttribute('aria-hidden', 'true');
      const number = document.createElement('span'); number.textContent = `${count} дн.`;
      line.append(label, track, number);distribution.append(line);
    }
    for (const day of ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс']) { const label = document.createElement('span');label.className = 'calendar-heading';label.textContent = day;calendar.append(label); }
    const start = rows[0].time, end = rows.at(-1).time, byDate = new Map(rows.map(row => [row.time, row]));
    const offset = (new Date(start).getUTCDay() + 6) % 7;
    for (let i = 0; i < offset; i++) {const blank = document.createElement('span');blank.setAttribute('aria-hidden', 'true');calendar.append(blank);}
    let selected = calendar.dataset.date || rows.at(-1).date;
    function select(button, row) {
      for (const item of calendar.querySelectorAll('button')) item.setAttribute('aria-pressed', String(item === button));
      calendar.dataset.date = row.date;
      document.getElementById('training-detail').textContent = `${fullDate(row.date)} · ${row.training || 'Нет записи'}${row.steps !== null && row.steps !== undefined ? ' · ' + format(row.steps) + ' шагов' : ''}`;
    }
    for (let time = start; time <= end; time += DAY) {
      const date = new Date(time).toISOString().slice(0, 10), row = byDate.get(time);
      const cell = document.createElement('button');cell.type = 'button';
      const [kind, label] = row ? category(row.training) : ['missing', 'Нет записи'];
      cell.className = 'training-day ' + kind;cell.setAttribute('aria-pressed', 'false');
      const day = document.createElement('span'); day.textContent = fullDate(date).slice(0, 5);
      const type = document.createElement('span');type.className = 'day-kind';type.textContent = label;
      cell.append(day, type);cell.setAttribute('aria-label', `${fullDate(date)}: ${row ? row.training : 'Нет записи'}`);
      const value = row || {date, training: '', steps: null};
      cell.onclick = () => select(cell, value);calendar.append(cell);
      if (date === selected) select(cell, value);
    }
  }
  function draw(records) {
    const panel = document.getElementById('info-panel');
    if (!panel || panel.hidden) return;
    const rows = prepare(records);drawSteps(rows);drawTraining(rows);
  }
  root.ActivityCharts = {prepare, category, draw};
  if (typeof module !== 'undefined') module.exports.ActivityCharts = {prepare, category};
})(globalThis);

(function (root) {
  'use strict';
  const DAY = 86400000, GOAL = 97;
  const DEFAULT_ORDER = ['weight', 'tdee', 'deficit', 'macros', 'training', 'goal', 'pfc'];
  let order = DEFAULT_ORDER.slice(), layoutVersion = null, loaded = false, saving = false, dragged = null;
  function swapOrder(current, from, to) {
    const result = current.slice(), a = result.indexOf(from), b = result.indexOf(to);
    if (a >= 0 && b >= 0) [result[a], result[b]] = [result[b], result[a]];
    return result;
  }
  function layoutStatus(text, error = false) {
    const status = document.getElementById('layout-status');
    status.textContent = text;status.classList.toggle('layout-error', error);
    document.getElementById('layout-retry').hidden = !error;
  }
  function applyOrder() {
    const host = document.getElementById('metric-cards');
    const focused = host.contains(document.activeElement) ? document.activeElement : null;
    for (const id of order) {const card = [...host.children].find(item => item.dataset.metricId === id);if (card) host.append(card);}
    for (const card of host.children) {
      card.draggable = loaded && !saving;
      card.setAttribute('aria-disabled', String(!loaded || saving));
    }
    if (focused && !focused.disabled) focused.focus({preventScroll: true});
  }
  async function loadLayout() {
    if (saving) return;
    loaded = false; applyOrder();layoutStatus('Загрузка расположения…');
    try {
      const response = await fetch('/api/preferences');
      if (response.status === 401) {location.assign('/login?next=/');throw new Error('Сессия истекла. Войдите снова.');}
      const data = await response.json();
      if (!response.ok) throw new Error(data.message || 'Не удалось загрузить расположение.');
      if (!Array.isArray(data.metric_order) || data.metric_order.length !== DEFAULT_ORDER.length || new Set(data.metric_order).size !== DEFAULT_ORDER.length || data.metric_order.some(id => !DEFAULT_ORDER.includes(id))) throw new Error('Сохранённое расположение не удалось прочитать.');
      order = data.metric_order;layoutVersion = data.version;loaded = true;
      layoutStatus('');
    } catch (error) {layoutStatus(error.message || 'Нет связи с сервером.', true);}
    applyOrder();
  }
  async function rearrange(from, to) {
    if (!loaded || saving || from === to) return;
    const previous = order.slice();order = swapOrder(order, from, to);saving = true;applyOrder();layoutStatus('Сохранение расположения…');
    try {
      const response = await fetch('/api/preferences', {method: 'PUT', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({metric_order: order, version: layoutVersion})});
      if (response.status === 401) {location.assign('/login?next=/');throw new Error('Сессия истекла. Войдите снова.');}
      const data = await response.json();
      if (!response.ok) throw new Error(data.message || 'Не удалось сохранить расположение.');
      order = data.metric_order;layoutVersion = data.version;layoutStatus('Расположение сохранено.');
    } catch (error) {
      order = previous;loaded = false;layoutStatus('Изменение не сохранено. ' + (error.message || 'Нет связи с сервером.'), true);
    } finally {saving = false;applyOrder();}
  }
  function initLayout() {
    document.getElementById('layout-retry').onclick = loadLayout;
    return loadLayout();
  }

  const numeric = value => value !== '' && value != null && Number.isFinite(Number(value));
  const mean = (rows, field) => {
    const values = rows.filter(row => numeric(row[field])).map(row => Number(row[field]));
    return values.length ? values.reduce((a, b) => a + b, 0) / values.length : null;
  };
  const hasWeight = row => numeric(row.weight) && Number(row.weight) > 0;
  /* Least-squares line through points [{x: day, y: kg}] (gaps allowed): slope in kg/day and its
     ≈95% margin, 2 × standard error. Daily weights carry water from day to day, so the error is
     widened by the lag-1 autocorrelation r of the residuals, √((1 + r)/(1 − r)), r clamped to [0, 0.9]. */
  function fitLine(points) {
    const n = points.length;
    if (n < 3) return null;
    const mx = points.reduce((s, p) => s + p.x, 0) / n, my = points.reduce((s, p) => s + p.y, 0) / n;
    let sxy = 0, sxx = 0;
    for (const p of points) {sxy += (p.x - mx) * (p.y - my);sxx += (p.x - mx) ** 2;}
    if (!sxx) return null;
    const slope = sxy / sxx, residuals = points.map(p => p.y - my - slope * (p.x - mx));
    const sse = residuals.reduce((s, e) => s + e * e, 0);
    let lagged = 0;
    for (let i = 1; i < n; i++) lagged += residuals[i] * residuals[i - 1];
    const r = sse ? Math.min(0.9, Math.max(0, lagged / sse)) : 0;
    const margin = 2 * Math.sqrt(sse / (n - 2) / sxx) * Math.sqrt((1 + r) / (1 - r));
    return {slope, margin, n};
  }
  /* TDEE over the 56 calendar days ending at the latest entry. Gaps are allowed: calories are averaged
     over tracked days only (at least 45, and 4 in each 7-day block), the weight line uses every weigh-in. */
  const ENERGY_DAYS = 56, ENERGY_MIN_DAYS = 45, BLOCK_MIN_DAYS = 4, KCAL_PER_KG = 7700;
  function estimateEnergy(records) {
    const byDay = new Map(records.map(row => [Date.parse(row.date + 'T12:00:00Z'), row]).filter(([time]) => Number.isFinite(time)));
    if (!byDay.size) return null;
    const end = Math.max(...byDay.keys()), start = end - (ENERGY_DAYS - 1) * DAY;
    const window = Array.from({length: ENERGY_DAYS}, (_, index) => byDay.get(start + index * DAY) || null);
    const tracked = row => row && row.nutrition_status === 'tracked' && numeric(row.calories) && Number(row.calories) >= 0;
    const trackedDays = window.filter(tracked).length;
    const blocks = Array.from({length: ENERGY_DAYS / 7}, (_, b) => window.slice(b * 7, b * 7 + 7).filter(tracked).length);
    const thinBlocks = blocks.filter(count => count < BLOCK_MIN_DAYS).length;
    const missingStatusDays = window.filter(row => row && row.nutrition_status === 'missing').length;
    const missingDates = window.filter(row => row === null).length;
    const line = fitLine(window.flatMap((row, x) => row && hasWeight(row) ? [{x, y: Number(row.weight)}] : []));
    const ready = trackedDays >= ENERGY_MIN_DAYS && thinBlocks === 0 && line !== null;
    const result = {required: ENERGY_DAYS, minDays: ENERGY_MIN_DAYS, blockMin: BLOCK_MIN_DAYS, blocks: blocks.length, trackedDays, thinBlocks, missingStatusDays, missingDates,
      start, end, ready, review: false, calories: null, slope: null, tdee: null, deficit: null, margin: null};
    if (!ready) return result;
    const calories = window.filter(tracked).reduce((sum, row) => sum + Number(row.calories), 0) / trackedDays;
    // Short-period energy-balance approximation, not a dynamic physiology model.
    const deficit = -line.slope * KCAL_PER_KG || 0, tdee = calories + deficit;
    return {...result, calories, slope: line.slope, deficit, margin: line.margin * KCAL_PER_KG,
      tdee: Number.isFinite(tdee) && tdee > 0 ? tdee : null, review: !Number.isFinite(tdee) || tdee <= 0};
  }
  /* Weight pace: the least-squares slope over the 28 days ending at the latest weigh-in, given at
     least 10 weigh-ins spread over at least 14 days. */
  /* Recommended БЖУ from the TDEE estimate: protein 2.0 and fat 0.8 g per kg of trend weight, carbs the
     calories left (4/9/4 kcal per g), for maintenance and each weekly loss rate (share of body weight;
     deficit = rate × weight × 7700 / 7). Null until the TDEE is shown. */
  const PROTEIN_PER_KG = 2, FAT_PER_KG = 0.8, LOSS_RATES = [0, 0.005, 0.0075, 0.01];
  function recommendPfc(energy, weight) {
    if (!energy || !energy.ready || energy.tdee === null || !(weight > 0)) return null;
    const grams = n => Math.round(n / 5) * 5;
    const protein = grams(PROTEIN_PER_KG * weight), fat = grams(FAT_PER_KG * weight);
    const options = LOSS_RATES.map(rate => {
      const calories = energy.tdee - rate * weight * KCAL_PER_KG / 7, carbs = (calories - 4 * protein - 9 * fat) / 4;
      return {rate, perWeek: rate * weight, calories, carbs: carbs >= 0 ? grams(carbs) : null};
    });
    return {weight, protein, fat, options, carbsMargin: energy.margin / 4};
  }
  const PACE_DAYS = 28, PACE_MIN_WEIGHINS = 10, PACE_MIN_SPAN = 14;
  function estimatePace(rows) {
    const weighed = rows.filter(hasWeight);
    if (!weighed.length) return null;
    const end = weighed.at(-1).time, start = end - (PACE_DAYS - 1) * DAY;
    const points = weighed.filter(row => row.time >= start).map(row => ({x: (row.time - start) / DAY, y: Number(row.weight)}));
    const result = {start, end, days: PACE_DAYS, weighIns: points.length, minWeighIns: PACE_MIN_WEIGHINS, minSpan: PACE_MIN_SPAN, perWeek: null, margin: null};
    const line = points.length >= PACE_MIN_WEIGHINS && points.at(-1).x - points[0].x + 1 >= PACE_MIN_SPAN ? fitLine(points) : null;
    return line ? {...result, perWeek: line.slope * 7, margin: line.margin * 7} : result;
  }
  function calculate(records) {
    const rows = records.map(row => ({...row, time: Date.parse(row.date + 'T12:00:00Z')}))
      .filter(row => Number.isFinite(row.time)).sort((a, b) => a.time - b.time);
    if (!rows.length) return null;
    const first = rows[0], last = rows.at(-1);
    const span = Math.round((last.time - first.time) / DAY) + 1;
    const known = rows.filter(row => row.nutrition_status === 'tracked' && ['calories', 'protein', 'fat', 'carbs'].every(key => numeric(row[key])));
    const weighted = new Map(rows.filter(row => numeric(row.weight) && Number(row.weight) > 0).map(row => [row.time, row]));
    function week(end) {
      const days = Array.from({length: 7}, (_, i) => weighted.get(end - i * DAY)).filter(Boolean);
      return days.length === 7 ? mean(days, 'weight') : null;
    }
    const latestMean = week(last.time), previousMean = week(last.time - 7 * DAY);
    const counts = {};
    for (const row of rows) {const key = root.ActivityCharts.category(row.training)[0];counts[key] = (counts[key] || 0) + 1;}
    const weeks = new Map();
    for (const row of rows) {
      const monday = row.time - ((new Date(row.time).getUTCDay() + 6) % 7) * DAY;
      if (!weeks.has(monday)) weeks.set(monday, []);
      weeks.get(monday).push(row);
    }
    const energy = estimateEnergy(rows);
    return {energy, pfc: recommendPfc(energy, root.WeightChart.prepare(rows).at(-1)?.trend), pace: estimatePace(rows), rows, first, last, span, known, latestMean, previousMean, counts,
      weekDelta: latestMean !== null && previousMean !== null ? latestMean - previousMean : null,
      remaining: numeric(last.weight) ? Math.max(0, Number(last.weight) - GOAL) : null,
      calories: mean(known, 'calories'), protein: mean(known, 'protein'), fat: mean(known, 'fat'), carbs: mean(known, 'carbs'), steps: mean(rows, 'steps'),
      weeks: [...weeks].map(([monday, days]) => ({monday, days, known: days.filter(row => known.includes(row))}))};
  }
  function draw(records) {
    const panel = document.getElementById('metrics-panel');
    if (!panel || panel.hidden) return;
    const host = document.getElementById('metric-cards'), body = document.getElementById('metrics-weekly');
    host.replaceChildren(); body.replaceChildren();
    const data = calculate(records);
    document.getElementById('metrics-empty').hidden = Boolean(data);
    document.getElementById('metrics-content').hidden = !data;
    if (!data) return;
    const num = (n, digits = 1) => n === null ? '—' : n.toLocaleString('ru-RU', {minimumFractionDigits: digits, maximumFractionDigits: digits});
    const signed = n => n === null ? '—' : (n > 0 ? '+' : '') + num(n, 2);
    const date = value => value.split('-').reverse().join('.');
    const iso = time => new Date(time).toISOString().slice(0, 10);
    const percent = Math.round(data.known.length / data.span * 100);
    document.getElementById('metrics-period').textContent = `${date(data.first.date)} — ${date(data.last.date)} · ${data.rows.length} записей за ${data.span} календарных дней`;
    document.getElementById('metrics-coverage').textContent = `Питание учтено: ${data.known.length} из ${data.span} дней (${percent}%). Дней с отметкой «Нет данных»: ${data.rows.filter(r => r.nutrition_status === 'missing').length}. Дат без записи: ${data.span - data.rows.length}.`;
    const progress = document.getElementById('metrics-coverage-bar');progress.max = data.span;progress.value = data.known.length;
    function card(id, title, primary, items, note, pending = false) {
      const article = document.createElement('article');article.className = 'metric-card';article.dataset.metricId = id;
      const h = document.createElement('h3');h.textContent = title;
      const heading = document.createElement('div');heading.className = 'metric-heading';
      article.tabIndex = 0;
      article.setAttribute('aria-label', title);
      article.setAttribute('aria-keyshortcuts', 'Alt+ArrowLeft Alt+ArrowRight');
      article.ondragstart = event => {
        if (!loaded || saving) {event.preventDefault();return;}
        dragged = id;event.dataTransfer.setData('text/plain', id);event.dataTransfer.effectAllowed = 'move';article.classList.add('is-dragging');
      };
      article.ondragend = () => {dragged = null;for (const item of host.children) item.classList.remove('is-dragging', 'drop-target');};
      article.onkeydown = event => {
        if (event.altKey && ['ArrowLeft', 'ArrowRight'].includes(event.key)) {
          event.preventDefault();
          const target = order[order.indexOf(id) + (event.key === 'ArrowRight' ? 1 : -1)];
          if (target) rearrange(id, target);
        }
      };
      heading.append(h);
      article.ondragover = event => {if (dragged && dragged !== id && loaded && !saving) {event.preventDefault();event.dataTransfer.dropEffect = 'move';article.classList.add('drop-target');}};
      article.ondragleave = event => {if (!article.contains(event.relatedTarget)) article.classList.remove('drop-target');};
      article.ondrop = event => {event.preventDefault();const source = dragged;dragged = null;for (const item of host.children) item.classList.remove('is-dragging', 'drop-target');if (source) rearrange(source, id);};
      const value = document.createElement('p');value.className = 'metric-value' + (pending ? ' pending' : '');value.textContent = primary;
      article.append(heading, value);
      if (items.length) {
        const list = document.createElement('dl');
        for (const [label, text] of items) {const dt = document.createElement('dt'), dd = document.createElement('dd');dt.textContent = label;dd.textContent = text;list.append(dt, dd);}
        article.append(list);
      }
      if (note) {
        const details = document.createElement('details'), summary = document.createElement('summary'), detail = document.createElement('p');
        summary.textContent = 'Подробнее';detail.className = 'meta';detail.textContent = note;
        details.append(summary, detail);article.append(details);
      }
      host.append(article);
    }
    const pace = data.pace, margin = (n, digits) => n === null ? '' : ` ± ${num(n, digits)}`;
    card('weight', 'Темп изменения веса', `${signed(pace?.perWeek ?? null)}${margin(pace?.margin ?? null, 2)} кг/нед.`, [
      ['Окно расчёта', pace ? `${date(iso(pace.start))} — ${date(iso(pace.end))}` : '—'],
      ['Взвешиваний в окне', pace ? `${pace.weighIns} из ${pace.days}` : '—'],
      ['Средний вес последних 7 дней', `${num(data.latestMean, 2)} кг`],
      ['Последние 7 дней к предыдущим', `${signed(data.weekDelta)} кг`]
    ], 'Темп — наклон прямой по всем взвешиваниям за последние 28 дней; нужно не меньше 10 взвешиваний на отрезке от 14 дней, иначе показано «—». «±» — примерно 95% интервал с поправкой на колебания воды изо дня в день. «−» означает снижение; «+» — рост.');
    const energy = data.energy;
    const kcal = n => num(Math.round(n / 50) * 50, 0);
    const kcalMargin = n => margin(Math.ceil(n / 10) * 10, 0);
    const energyPeriod = `${date(iso(energy.start))} — ${date(iso(energy.end))}`;
    const missingItem = energy.missingStatusDays ? [['Дней «Нет данных»', `${energy.missingStatusDays} — оценка может быть занижена`]] : [];
    const readiness = [
      ['Дней с учтённым питанием', `${energy.trackedDays} из ${energy.required} (нужно ${energy.minDays})`],
      [`Недель, где учтено меньше ${energy.blockMin} дн.`, `${energy.thinBlocks} из ${energy.blocks}`],
      ['Дней «Нет данных»', String(energy.missingStatusDays)],
      ['Дат без записи', String(energy.missingDates)],
      ['Окно расчёта', energyPeriod]
    ];
    const waitingNote = `Нужно не меньше ${energy.minDays} из последних ${energy.required} календарных дней с известными калориями и не меньше ${energy.blockMin} таких дней в каждой неделе окна. Дополните прошлые даты или продолжайте дневник: оценка появится автоматически.`;
    card('tdee', 'Индивидуальный TDEE', energy.ready ? (energy.review ? 'Проверьте исходные данные' : `≈ ${kcal(energy.tdee)}${kcalMargin(energy.margin)} ккал/день`) : `Нужно больше данных: учтено ${energy.trackedDays} из ${energy.required} дн.`,
      energy.ready ? [
        ['Средние калории (учтённые дни)', `${num(energy.calories, 0)} ккал/день`],
        ['Тренд веса', `${signed(energy.slope * 7)} кг/нед.`],
        ['Учтённых дней', `${energy.trackedDays} из ${energy.required}`],
        ...missingItem,
        ['Окно расчёта', energyPeriod]
      ] : readiness,
      energy.ready ? (energy.review ? 'По записям получился неположительный расход энергии. Расчёт выполнен, но число скрыто: проверьте вес, даты и калории.' : 'Приблизительный средний расход за это окно по калориям и тренду веса. «±» — примерно 95% интервал от разброса веса вокруг тренда; ошибки учёта калорий, вода и состав потерянной массы в него не входят. Дни «Нет данных» и даты без записи не входят в средние калории: если в эти дни был перебор, оценка занижена. Значение обновляется при каждом сохранении.') : waitingNote, !energy.ready);
    const deficitTitle = energy.ready && energy.deficit < 0 ? 'Фактический профицит' : 'Дефицит калорий';
    // While the window fills, the TDEE tile carries the countdown; this tile only points to it.
    if (energy.ready) card('deficit', deficitTitle, energy.review ? 'Проверьте исходные данные' : `≈ ${kcal(Math.abs(energy.deficit))}${kcalMargin(energy.margin)} ккал/день`, [
      ['Оценка TDEE', energy.tdee === null ? '—' : `≈ ${kcal(energy.tdee)}${kcalMargin(energy.margin)} ккал/день`],
      ['Среднее потребление', `${num(energy.calories, 0)} ккал/день`],
      ['Баланс', Math.abs(energy.deficit) <= energy.margin ? 'Около равновесия (в пределах погрешности)' : energy.deficit > 0 ? 'Дефицит' : 'Профицит'],
      ...missingItem,
      ['Окно расчёта', energyPeriod]
    ], 'Оценка фактического энергетического баланса за 56 дней. При росте тренда веса показывается профицит; если интервал «±» захватывает ноль — равновесие. Это не рекомендуемое ограничение калорий; целевая калорийность не изменяется автоматически.');
    else card('deficit', deficitTitle, 'Появится вместе с оценкой TDEE', [], null, true);
    const pfc = data.pfc;
    if (pfc) card('pfc', 'Рекомендуемое БЖУ', `Б ${num(pfc.protein, 0)} · Ж ${num(pfc.fat, 0)} г`, [
      ...pfc.options.map(o => [o.rate ? `−${(o.rate * 100).toLocaleString('ru-RU', {maximumFractionDigits: 2})}% веса в нед. (−${num(o.perWeek, 2)} кг)` : 'Поддержание веса',
        `${kcal(o.calories)} ккал · У ${o.carbs === null ? '— (не хватает калорий)' : num(o.carbs, 0) + ' г'}`]),
      ['Погрешность TDEE', `± ${num(Math.ceil(energy.margin / 10) * 10, 0)} ккал → У ± ${num(Math.ceil(pfc.carbsMargin / 5) * 5, 0)} г`],
      ['Расчётный вес (тренд)', `${num(pfc.weight)} кг`]
    ], 'Белки — 2,0 г и жиры — 0,8 г на кг трендового веса, одинаковые при любом темпе; углеводы — оставшиеся калории (Б и У — 4 ккал/г, Ж — 9). Калории = TDEE − темп × вес × 7700 / 7. Ориентиры обзоров для снижения веса при силовых тренировках: белок 1,8–2,7 г/кг, темп 0,5–1% веса в неделю; при более медленном темпе лучше сохраняются мышцы. Это расчёт, а не назначение: программа тренера не меняется.');
    else card('pfc', 'Рекомендуемое БЖУ', 'Появится вместе с оценкой TDEE', [], null, true);
    card('macros', 'Фактическое БЖУ', `${num(data.protein, 0)} / ${num(data.fat, 0)} / ${num(data.carbs, 0)} г`, [
      ['Белки, среднее', `${num(data.protein)} г/день`],
      ['Жиры, среднее', `${num(data.fat)} г/день`],
      ['Углеводы, среднее', `${num(data.carbs)} г/день`]
    ], `Средние только за ${data.known.length} учтённых дней. Это описание записей; персональные целевые БЖУ и оценка их достаточности ещё не заданы.`);
    card('training', 'Тренировки и восстановление', `${data.rows.length - (data.counts.rest || 0)} дней с тренировкой`, [
      ['Силовые', `${data.counts.strength || 0} дн.`],
      ['Кардио / дорожка', `${data.counts.cardio || 0} дн.`],
      ['Другие занятия и ходьба', `${(data.counts.walking || 0) + (data.counts.other || 0)} дн.`],
      ['Без тренировки', `${data.counts.rest || 0} дн.`],
      ['Шаги в среднем', `${num(data.steps, 0)} в день`]
    ], 'Эффективность и восстановление пока не оценены: в дневнике нет замеров тела, рабочих весов, повторений, длительности кардио, сна и самочувствия. Число тренировок само по себе их не измеряет.');
    card('goal', 'Путь до 97 кг', `${num(data.remaining)} кг до цели`, [
      ['Целевой вес из анкеты', '97 кг'],
      ['Последний вес', `${num(numeric(data.last.weight) ? Number(data.last.weight) : null)} кг`],
      ['Дата последнего измерения', date(data.last.date)],
      ['Прогноз даты достижения', 'Пока не определён']
    ], 'Остаток рассчитан от последнего измерения. План калорий и БЖУ, критерии корректировки и прогноз требуют отдельной оценки; краткосрочный темп не продлевается автоматически.');
    applyOrder();
    for (const week of data.weeks) {
      const tr = document.createElement('tr');
      const values = [`${date(iso(week.monday))} — ${date(iso(week.monday + 6 * DAY))}`, `${week.days.length}/7`, num(mean(week.days, 'weight'), 2), `${week.known.length}/7`, num(mean(week.known, 'calories'), 0), num(mean(week.days, 'steps'), 0), String(week.days.filter(row => root.ActivityCharts.category(row.training)[0] !== 'rest').length)];
      for (const text of values) {const td = document.createElement('td');td.textContent = text;tr.append(td);}body.append(tr);
    }
  }
  root.KeyMetrics = {calculate, draw, initLayout};
  if (typeof module !== 'undefined') module.exports.KeyMetrics = {calculate, swapOrder, estimateEnergy, estimatePace, fitLine, recommendPfc};
})(globalThis);
