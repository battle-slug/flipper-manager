/** Finds an element that index.html has. */
export function find<T extends Element>(selector: string, type: new () => T): T {
  const found = document.querySelector(selector)
  if (found instanceof type) return found
  throw new Error(`index.html has no such element: ${selector}`)
}

/** Characters that can't be seen. Some of them turn the text around them. Line breaks stay. */
const invisible = /(?!\n)\p{C}/gu

/** Changes text only if it differs, so that a selection stays and nothing is read out twice. */
export function setText(element: Element, text: string): void {
  const visible = text.replace(invisible, '')
  if (element.textContent !== visible) element.textContent = visible
}

/** What leaves nothing to see: spaces, invisible characters and fillers, which only leave a gap. */
const empty = /[\s\p{C}\p{Default_Ignorable_Code_Point}\u2800]/gu

/** A name from the Flipper, or the stand-in if there is nothing to read in it. */
export function named(name: string, standIn: string): string {
  return name.replace(empty, '') ? name.replace(invisible, '').trim() : standIn
}

/**
 * Says whether a button does nothing now, or is still at work. The disabled
 * attribute would take the keyboard away from it.
 */
export function mark(button: HTMLButtonElement, what: 'aria-disabled' | 'aria-busy', on: boolean): void {
  if (button.getAttribute(what) !== String(on)) button.setAttribute(what, String(on))
}

/** Puts children in this order. Moves only what is out of place, because a moved element loses the keyboard. */
export function arrange(parent: Element, children: Element[]): void {
  for (const old of [...parent.children]) if (!children.includes(old)) old.remove()
  children.forEach((child, i) => {
    const there = parent.children[i]
    if (there !== child) parent.insertBefore(child, there ?? null)
  })
}

/** Makes an element with these attributes and children. */
export function make<K extends keyof HTMLElementTagNameMap>(
  tag: K, attributes: Record<string, string> = {}, ...children: (Element | string)[]
): HTMLElementTagNameMap[K] {
  const element = document.createElement(tag)
  for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value)
  element.append(...children.map((child) => (typeof child === 'string' ? child.replace(invisible, '') : child)))
  return element
}

/** Whether two nodes stand for the same thing, going by their data-key if they have one. */
const same = (a: Node, b: Node) =>
  a.nodeName === b.nodeName && (!(a instanceof Element) || a.getAttribute('data-key') === (b as Element).getAttribute('data-key'))

/**
 * Makes an element like another one that was built anew. Every part that is in both
 * stays, and with it the keyboard, a selection, and what a person has opened.
 */
export function become(element: Element, next: Element): void {
  for (const name of element.getAttributeNames()) if (name !== 'open' && !next.hasAttribute(name)) element.removeAttribute(name)
  for (const name of next.getAttributeNames()) {
    const value = next.getAttribute(name)!
    if (element.getAttribute(name) !== value) element.setAttribute(name, value)
  }
  const old = [...element.childNodes]
  const children = [...next.childNodes].map((child) => {
    const at = old.findIndex((node) => same(node, child))
    if (at < 0) return child
    const [kept] = old.splice(at, 1) as [ChildNode]
    if (kept instanceof Element) become(kept, child as Element)
    else if (kept.nodeValue !== child.nodeValue) kept.nodeValue = child.nodeValue
    return kept
  })
  for (const gone of old) gone.remove()
  children.forEach((child, i) => {
    const there = element.childNodes[i]
    if (there !== child) element.insertBefore(child, there ?? null)
  })
}
