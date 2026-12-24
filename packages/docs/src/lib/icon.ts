const templates = new Map<string, SVGElement>();

export function icon(source: string, className?: string): SVGElement {
  let template = templates.get(source);
  if (!template) {
    const document = new DOMParser().parseFromString(source, "image/svg+xml");
    template = document.documentElement as unknown as SVGElement;
    templates.set(source, template);
  }

  const element = document.importNode(template, true);
  if (className) element.setAttribute("class", `lucide ${className}`);
  element.setAttribute("aria-hidden", "true");
  return element;
}
