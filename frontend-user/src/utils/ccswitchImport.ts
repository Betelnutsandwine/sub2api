export type CcSwitchClientType = 'claude' | 'gemini' | 'codex'

interface ImportInput {
  baseUrl: string
  platform?: string | null
  clientType: CcSwitchClientType
  providerName: string
  apiKey: string
  usageScript: string
}

function resolveCodexEndpoint(baseUrl: string): string {
  const normalizedBaseUrl = baseUrl.replace(/\/+$/, '')
  return /\/v1$/i.test(normalizedBaseUrl) ? normalizedBaseUrl : `${normalizedBaseUrl}/v1`
}

export function resolveCcSwitchUsageUrl(baseUrl: string): string {
  return `${baseUrl.replace(/\/+$/, '')}/v1/usage`
}

export function buildCcSwitchImportDeeplink(input: ImportInput): string {
  const platform = input.platform || 'anthropic'
  let app = 'claude'
  let endpoint = input.baseUrl
  let model: string | undefined

  if (platform === 'antigravity') {
    app = input.clientType === 'gemini' ? 'gemini' : 'claude'
    endpoint = `${input.baseUrl}/antigravity`
  } else if (platform === 'openai') {
    app = 'codex'
    endpoint = resolveCodexEndpoint(input.baseUrl)
    model = 'gpt-5.5'
  } else if (platform === 'gemini') {
    app = 'gemini'
  }

  const entries: [string, string][] = [
    ['resource', 'provider'],
    ['app', app],
    ['name', input.providerName],
    ['homepage', input.baseUrl],
    ['endpoint', endpoint],
    ['apiKey', input.apiKey],
    ['configFormat', 'json'],
    ['usageEnabled', 'true'],
    ['usageScript', btoa(input.usageScript)],
    ['usageAutoInterval', '30']
  ]
  if (model) entries.splice(2, 0, ['model', model])

  return `ccswitch://v1/import?${new URLSearchParams(entries).toString()}`
}
