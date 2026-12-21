// Match each saved row once. Reassign a broad match if a later expectation
// needs that specific row (e.g. two equal payments with different categories).
export function matchesRows(saved, expected) {
  if (saved.length !== expected.length) return false;
  const assigned = new Map();
  function place(row, seen) {
    const [type, amount, category, date, labels] = row;
    return saved.some(x => {
      if (seen.has(x) || x.type !== type || x.amount !== amount || (date && date !== x.date)) return false;
      if (category && !(category.includes('>') ? x.category === category :
          x.category.split(' > ').includes(category))) return false;
      if (labels && (x.need !== labels.need || x.trigger !== labels.trigger)) return false;
      seen.add(x);
      if (assigned.has(x) && !place(assigned.get(x), seen)) return false;
      assigned.set(x, row);
      return true;
    });
  }
  return expected.every(row => place(row, new Set()));
}

// Aggregate completed scenarios only; interrupted attempts may be replayed.
export function mergeSkills(total, scores = {}) {
  for (const [key,{correct,total:n}] of Object.entries(scores)) {
    if (!Number.isSafeInteger(n) || !Number.isSafeInteger(correct) || correct < 0 || correct > n)
      throw Error('Invalid skill score');
    const value = total[key] ??= {correct:0,total:0};
    value.correct += correct;
    value.total += n;
  }
}
