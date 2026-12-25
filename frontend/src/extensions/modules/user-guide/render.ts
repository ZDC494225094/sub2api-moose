import { marked } from 'marked'
import DOMPurify from 'dompurify'

export interface GuideTocItem {
  id: string
  text: string
  level: number
}

export interface GuideContent {
  html: string
  toc: GuideTocItem[]
  chapters?: Map<string, string>
}

function buildToc(body: Element, chapterGuide: boolean): GuideTocItem[] {
  const toc: GuideTocItem[] = []
  const used = new Set(['guide-menu'])
  const headings = chapterGuide ? ':scope > h2, :scope > h3' : 'h2, h3'
  body.querySelectorAll(headings).forEach((heading, index) => {
    const tail = heading.lastChild
    const lastText = tail?.textContent || ''
    const anchor = lastText.match(/\s+\{#([a-z][a-z0-9_-]*)\}$/i)
    let id = 'guide-h-' + (index + 1)
    if (tail?.nodeType === Node.TEXT_NODE && anchor) {
      tail.textContent = lastText.slice(0, anchor.index)
      const candidate = anchor[1]
      if (!used.has(candidate) && !/^guide-h-\d+$/.test(candidate) && !(candidate in body.ownerDocument)) {
        id = candidate
      }
    }
    heading.id = id
    used.add(id)
    toc.push({ id, text: heading.textContent || '', level: heading.tagName === 'H2' ? 2 : 3 })
  })
  return toc
}

const screenshotPath = /^\/guide-images\/(?!icon-)[\w-]+\.webp$/i

// The upload directory can be unavailable even while the site is healthy.
// Retry once using the copy packaged with this release.
export function useLocalScreenshot(event: Event) {
  const img = event.target
  if (!(img instanceof HTMLImageElement)) return
  const local = img.dataset.localScreenshot
  if (!local || !screenshotPath.test(local)) return
  delete img.dataset.localScreenshot
  img.src = local
}

function formatScreenshots(body: Element, interactive: boolean, imageBaseURL: string) {
  const doc = body.ownerDocument
  body.querySelectorAll<HTMLImageElement>('img').forEach((img) => {
    delete img.dataset.localScreenshot
    const path = img.getAttribute('src') || ''
    if (imageBaseURL.startsWith('https://') && screenshotPath.test(path)) {
      img.dataset.localScreenshot = path
      img.src = imageBaseURL.replace(/\/+$/, '') + path.slice('/guide-images'.length)
    }
    img.setAttribute('loading', 'lazy')
    img.setAttribute('decoding', 'async')
    const paragraph = img.parentElement
    // Keep linked and inline images in their original context.
    if (paragraph?.tagName !== 'P' || paragraph.childNodes.length !== 1) return

    const figure = doc.createElement('figure')
    figure.className = 'guide-figure'
    paragraph.replaceWith(figure)
    if (interactive) {
      const button = doc.createElement('button')
      button.type = 'button'
      button.className = 'guide-zoom'
      button.setAttribute('aria-label', '放大图片：' + (img.alt || '文档截图'))
      figure.append(button)
      button.append(img)
    } else {
      figure.append(img)
    }

    // Optional pixel dimensions reserve the image's space while loading.
    const size = img.title.match(/\s*\|\s*(\d{1,4})x(\d{1,4})$/)
    if (size) {
      img.setAttribute('width', size[1])
      img.setAttribute('height', size[2])
    }
    const source = img.title.slice(0, size?.index).trim()
    img.removeAttribute('title')
    if (source) {
      const caption = doc.createElement('figcaption')
      caption.textContent = source
      figure.append(caption)
    }
  })
}

// In a chapter guide, h2 groups the menu and each h3 starts a page. A quoted
// link to another page expands its steps in place, keeping the reader's place.
function collectChapters(body: Element): Map<string, string> {
  const doc = body.ownerDocument
  const pages = new Map<string, HTMLElement>()
  let page: HTMLElement | undefined
  for (const element of Array.from(body.children)) {
    if (element.tagName === 'H2') {
      page = undefined
    } else if (element.tagName === 'H3') {
      page = doc.createElement('div')
      pages.set(element.id, page)
    } else {
      page?.append(element)
    }
  }

  const chapters = new Map<string, string>()
  for (const [id, content] of pages) {
    const chapter = content.cloneNode(true) as HTMLElement
    chapter.querySelectorAll<HTMLAnchorElement>('blockquote > p:only-child > a:only-child[href^="#"]').forEach((link) => {
      const otherId = link.getAttribute('href')!.slice(1)
      const steps = pages.get(otherId)
      if (!steps || otherId === id || link.parentElement?.childNodes.length !== 1) return
      const details = doc.createElement('details')
      details.dataset.chapter = otherId
      const summary = doc.createElement('summary')
      summary.textContent = link.textContent
      // Only expand one level. A standalone chapter's final navigation
      // would take the reader away from the client they're setting up.
      const copy = steps.cloneNode(true) as HTMLElement
      const nav = copy.querySelector(':scope > nav:last-child')
      if (nav) {
        const resume = doc.createElement('button')
        resume.type = 'button'
        resume.className = 'guide-resume'
        resume.textContent = '收起并继续下一步'
        nav.replaceWith(resume)
      }
      details.append(summary, copy)
      link.closest('blockquote')?.replaceWith(details)
    })
    chapters.set(id, chapter.innerHTML)
  }
  return chapters
}

/** Render the public manual or its continuous, non-interactive admin preview. */
export function renderMarkdown(md: string, interactive = true, imageBaseURL = ''): GuideContent {
  if (!md.trim()) return { html: '', toc: [] }
  const raw = marked.parse(md, { breaks: true, gfm: true, async: false })
  const body = DOMPurify.sanitize(raw, { RETURN_DOM: true, ADD_ATTR: ['target'] })
  if (!body) return { html: '', toc: [] }
  const chapterGuide = interactive && md.trimStart().startsWith('<!-- guide:chapters -->')
    && !!body.querySelector(':scope > h3')
  const toc = buildToc(body, chapterGuide)
  formatScreenshots(body, interactive, imageBaseURL)
  if (interactive) {
    body.querySelectorAll('pre > code').forEach((code) => {
      const button = body.ownerDocument.createElement('button')
      button.className = 'guide-copy-code'
      button.type = 'button'
      button.textContent = '复制'
      code.after(button)
    })
  }
  body.querySelectorAll('a[href^="http"], a[href^="/"]').forEach((link) => {
    link.setAttribute('target', '_blank')
    link.setAttribute('rel', 'noopener noreferrer')
  })
  const html = body.innerHTML
  if (chapterGuide) {
    // On narrow screens, repeat the column name beside each value.
    body.querySelectorAll('table').forEach((table) => {
      const headers = table.tHead?.rows[0]?.cells
      if (!headers?.length) return
      table.classList.add('guide-table')
      table.querySelectorAll<HTMLTableCellElement>('tbody td').forEach((cell) => {
        const label = headers[cell.cellIndex]?.textContent
        if (label) cell.dataset.label = label
      })
    })
    return { html, toc, chapters: collectChapters(body) }
  }
  return { html, toc }
}
