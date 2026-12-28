export function clientLinks(links: string[], index: number) {
  const unique = [...new Set(links)];
  const isWG = (url: string) => /^(?:wg|wireguard|awg|amneziawg):\/\//i.test(url.trim());
  const devices = unique.filter(isWG);
  const current = devices[index] ?? devices[0];
  return { devices, visible: unique.filter((link) => !isWG(link) || link === current) };
}
