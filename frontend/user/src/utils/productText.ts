import { marked } from 'marked'
import { productMarkup } from '../../../shared/productText'
import { processHtmlForDisplay } from './content'

export function renderProductText(raw: string, rich = false): string {
  const html = productMarkup(raw, rich, text => marked.parse(text, { async: false, gfm: true, breaks: true }))
  return processHtmlForDisplay(html)
}
