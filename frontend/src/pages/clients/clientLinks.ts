export function clientLinks(links: string[], selection: Record<string, number>) {
  const groups = new Map<string, string[]>();
  const visible = new Set<string>();
  const unique = [...new Set(links)];
  for (const link of unique) {
    if (!/^(?:wg|wireguard|awg|amneziawg):\/\//i.test(link.trim())) {
      visible.add(link);
      continue;
    }
    const protocol = /^(?:awg|amneziawg):/i.test(link.trim()) ? 'AmneziaWG' : 'WireGuard';
    let endpoint = '';
    try {
      const url = new URL(link.trim());
      if (url.port) endpoint = url.host;
    } catch {
      /* Legacy device link without an endpoint */
    }
    const key = endpoint ? protocol + ' · ' + endpoint : protocol;
    const group = groups.get(key) ?? [];
    group.push(link);
    groups.set(key, group);
  }
  const devices = Array.from(groups, ([key, items]) => {
    const index = items[selection[key]] ? selection[key] : 0;
    visible.add(items[index]);
    return { key, index, count: items.length };
  });
  return { devices, visible: unique.filter((link) => visible.has(link)) };
}
