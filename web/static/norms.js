/* The trainer's БЖУ norms: which program version applies to a date, and how an
   actual value compares with its norm. Pure logic, no DOM. */
(function (root) {
  'use strict';
  const DAY = 86400000, ISO = /^(\d{4})-(\d{2})-(\d{2})$/;
  let versions = [];

  /* programs: the API's list ({start_date, days: [7 × {protein, fat, carbs}]}). */
  function set(programs) {
    versions = programs.slice().sort((a, b) => a.start_date < b.start_date ? -1 : a.start_date > b.start_date ? 1 : 0);
  }
  function list() {return versions.slice();}

  /* Days since 1970-01-01 of a calendar date, timezone-free; null if not YYYY-MM-DD. */
  function dayNumber(iso) {
    const m = ISO.exec(iso || '');
    return m ? Date.UTC(Number(m[1]), Number(m[2]) - 1, Number(m[3])) / DAY : null;
  }
  /* Monday = 0 … Sunday = 6, from the date's parts: never new Date(string) with local getters. */
  function weekday(iso) {
    const n = dayNumber(iso);
    return n === null ? null : (new Date(n * DAY).getUTCDay() + 6) % 7;
  }
  function isoOf(n) {return new Date(n * DAY).toISOString().slice(0, 10);}

  /* The latest version starting on or before date, or null. */
  function versionFor(date) {
    if (dayNumber(date) === null) return null;
    let found = null;
    for (const version of versions) {
      if (version.start_date > date) break;
      found = version;
    }
    return found;
  }
  /* The version after this one, or null. */
  function nextVersion(version) {return versions[versions.indexOf(version) + 1] || null;}
  /* {protein, fat, carbs, startDate} in force on date, or null. */
  function forDate(date) {
    const version = versionFor(date);
    if (!version) return null;
    const day = version.days[weekday(date)];
    return {protein: day.protein, fat: day.fat, carbs: day.carbs, startDate: version.start_date};
  }

  /* A non-negative decimal string as integer thousandths (exact), or null. */
  function thousandths(value) {
    const m = /^(\d+)(?:[.,](\d+))?$/.exec(String(value ?? '').trim());
    if (!m) return null;
    return Number(m[1]) * 1000 + Number(((m[2] || '') + '000').slice(0, 3));
  }
  /* {diff (grams, signed), state}: 'under' or 'over' when more than 10% off,
     i.e. |actual − target| × 10 > target, compared in thousandths; else 'ok'. */
  function judge(actual, target) {
    const a = thousandths(actual), t = thousandths(target);
    if (a === null || t === null || t <= 0) return null;
    const diff = a - t;
    return {diff: diff / 1000, state: Math.abs(diff) * 10 > t ? (diff < 0 ? 'under' : 'over') : 'ok'};
  }

  root.Norms = {set, list, forDate, versionFor, nextVersion, judge, thousandths, weekday, dayNumber, isoOf};
  if (typeof module !== 'undefined') module.exports.Norms = root.Norms;
})(globalThis);
