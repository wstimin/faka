import assert from 'node:assert/strict'
import test from 'node:test'
import { marked } from 'marked'
import { cleanProductText, productMarkup } from '../../shared/productText.ts'

const render = (value: string, rich = false) =>
  productMarkup(value, rich, text => marked.parse(text, { async: false, gfm: true, breaks: true }))

test('preserves escaped paragraphs, line breaks and automatic links', () => {
  const raw = ['下单须知\\', '\\', '时间：13:00\\~24:00\\', '1: https\\://example.com/help/\\', '\\'].join('\r\n')
  const html = render(raw)
  assert.match(html, /<p>下单须知<\/p>/)
  assert.match(html, /13:00~24:00<br>/)
  assert.match(html, /href="https:\/\/example.com\/help\/"/)
  assert.ok(!html.includes('\\'))
  assert.equal(cleanProductText('C:\\docs\\item'), 'C:\\docs\\item')
})

test('supports Markdown and preserves rich text without reinterpreting it', () => {
  assert.match(render('## 说明\n\n- **第一项**\n- 第二项'), /<li><strong>第一项<\/strong><\/li>/)
  const html = '<p><a href="/help">说明</a></p><ul><li><img src="/uploads/a.png"></li></ul>'
  assert.equal(render(html, true), html)
  assert.match(render('<p>第一行\n第二行</p>', true), /第一行<br>第二行/)
  assert.match(render('<p>第一行\\<br>\\<br>https\\://example.com/</p>', true), /<\/p>\s*<p><a href="https:\/\/example.com\/"/)
  assert.doesNotMatch(render('<b>示例</b>'), /<b>/)
  assert.equal(render('  '), '')
})
