import MarkdownIt from 'markdown-it'

/**
 * Renderar markdown till HTML.
 *
 * Mejlens brödtext kommer som ren text från IMAP (BODY[TEXT]) men innehåller
 * ofta markdown - rubriker, listor och länkar. Den här renderaren gör dem
 * klickbara och snygga i stället för att visa rå markup.
 *
 * Säkerhet: `html: false` gör att markdown-it escapar all rå HTML i brevet.
 * Det är viktigt - mejl kommer från okända avsändare, så HTML får aldrig
 * köras som kod. markdown-it blockerar dessutom `javascript:`-länkar.
 */
export function useMarkdown() {
  const md = new MarkdownIt({
    html: false,
    // Mejl bryter ner text över flera rader - utan det skulle varje rad
    // hamna i samma stycke.
    breaks: true,
    // Gör naked URLs (utan markdown-syntax) klickbara.
    linkify: true,
  })

  // Länkar öppnas i ny flik och skickar inte referrer till mottagaren.
  const defaultLinkOpen = md.renderer.rules.link_open
  md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
    const token = tokens[idx]
    if (token) {
      token.attrSet('target', '_blank')
      token.attrSet('rel', 'noopener noreferrer nofollow')
    }
    return defaultLinkOpen
      ? defaultLinkOpen(tokens, idx, options, env, self)
      : self.renderToken(tokens, idx, options)
  }

  function render(text: string): string {
    if (!text) return ''
    return md.render(text)
  }

  return { render }
}
