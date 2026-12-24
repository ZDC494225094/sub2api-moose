import { describe, expect, it } from 'vitest'
import { renderMarkdown } from '../render'

describe('user guide Markdown rendering', () => {
  it('preserves explicit links while keeping automatic heading IDs for older guides', () => {
    const rendered = renderMarkdown('## Start here {#start}\n\n### Old heading')

    expect(rendered.toc).toEqual([
      { id: 'start', text: 'Start here', level: 2 },
      { id: 'guide-h-2', text: 'Old heading', level: 3 },
    ])
    expect(rendered.html).toContain('<h2 id="start">Start here</h2>')
    expect(rendered.html).toContain('<h3 id="guide-h-2">Old heading</h3>')
  })

  it('adds readable image captions, lazy loading, and image-button semantics', () => {
    const rendered = renderMarkdown('![A clear screenshot](/guide-images/example.webp "Official interface · Step one | 840x410")')

    expect(rendered.html).toContain('<figure class="guide-figure">')
    expect(rendered.html).toContain('loading="lazy"')
    expect(rendered.html).toContain('decoding="async"')
    expect(rendered.html).toContain('class="guide-zoom"')
    expect(rendered.html).toContain('width="840" height="410"')
    expect(rendered.html).toContain('<figcaption>Official interface · Step one</figcaption>')
  })

  it('scopes embedded steps to the selected chapter and limits circular references to one level', () => {
    const guide = renderMarkdown([
      '<!-- guide:chapters -->',
      '## 导航',
      '### 客户端 {#client}',
      '> [配置密钥](#key)',
      '发送问题',
      '### 密钥 {#key}',
      '[打开密钥列表](/keys)',
      '| 厂商 | 分组 |\n| --- | --- |\n| 其他 | Gemini 4 |',
      '> [回到应用](#client)',
      '<nav>独立章节的尾部导航</nav>',
      '### 另一个应用 {#client}',
      '其他内容',
    ].join('\n\n'))

    expect([...guide.chapters!.keys()]).toEqual(['client', 'key', 'guide-h-4'])
    const client = guide.chapters!.get('client')!
    expect(client).toContain('<details data-chapter="key"><summary>配置密钥</summary>')
    expect(client).toContain('data-label="分组">Gemini 4')
    expect(client).toContain('class="guide-resume"')
    expect(client).toContain('href="/keys" target="_blank" rel="noopener noreferrer"')
    expect(client).not.toContain('data-chapter="client"')
    expect(client).not.toContain('独立章节的尾部导航')
    expect(client).not.toContain('其他内容')
    expect(guide.chapters!.get('key')).toContain('独立章节的尾部导航')
  })

  it('keeps ordinary guides continuous and omits interactive controls from the admin preview', () => {
    const content = ['### 示例 {#example}', '![图](/example.webp)', '~~~text\nhello\n~~~'].join('\n\n')
    expect(renderMarkdown(content).chapters).toBeUndefined()

    const preview = renderMarkdown('<!-- guide:chapters -->\n\n' + content, false)
    expect(preview.chapters).toBeUndefined()
    expect(preview.html).toContain('<h3 id="example">示例</h3>')
    expect(preview.html).toContain('<img src="/example.webp"')
    expect(preview.html).not.toContain('<button')
  })

  it('adds a copy button to code blocks and removes executable HTML', () => {
    const rendered = renderMarkdown('~~~text\nhello\n~~~\n\n<script>alert(1)</script>')

    expect(rendered.html).toContain('class="guide-copy-code"')
    expect(rendered.html).not.toContain('<script')
    expect(rendered.html).not.toContain('alert(1)')
  })
})
