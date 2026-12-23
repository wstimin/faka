// 只处理粘贴时产生的行尾转义和网址转义，保留路径中的反斜杠。
export function cleanProductText(value: string): string {
  return value.replace(/\r\n?/g, '\n')
    .replace(/(?<!\\)\\[ \t]*(?=\n|$)/g, '')
    .replace(/\b(https?)\\:\/\//gi, '$1://')
    .replace(/\\~/g, '~')
    .trim()
}

// 现有富文本不再经过 Markdown 解析，避免破坏表格、图片和链接。
function isProductHtml(value: string): boolean {
  return /<(?:p|div|br|img|a|span|strong|em|ul|ol|li|h[1-6]|blockquote|pre|code|table|section|figure|video|hr|b|i|u|s|font)(?:\s|\/?>)/i.test(value)
}

// 调用方在插入页面或编辑器前统一净化 HTML。
export function productMarkup(raw: string, rich: boolean, parse: (text: string) => string): string {
  if (!raw.trim()) return ''
  if (rich && isProductHtml(raw)) {
    // 单段纯文本有时被编辑器包在一个 p 中，换行仍是字面换行符。
    const plain = raw.trim().match(/^<p>((?:[^<]|<br\s*\/?>)*)<\/p>$/i)
    const body = plain?.[1]
    if (!body || !/[\r\n]|https?\\?:\/\/|\\<br/i.test(body)) return raw
    raw = body.replace(/<br\s*\/?>[ \t]*\r?\n?/gi, '\n')
  }
  const text = cleanProductText(raw).replace(/</g, '&lt;')
  return parse(text)
}
