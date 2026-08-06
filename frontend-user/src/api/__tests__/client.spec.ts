// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { AxiosInstance } from 'axios'

describe('用户端接口响应提示', () => {
  let apiClient: AxiosInstance

  beforeEach(async () => {
    localStorage.clear()
    vi.resetModules()
    apiClient = (await import('@/api/client')).apiClient
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('固定请求中文响应', async () => {
    const adapter = vi.fn().mockResolvedValue({
      status: 200,
      data: { code: 0, data: {} },
      headers: {},
      config: {},
      statusText: 'OK'
    })
    apiClient.defaults.adapter = adapter

    await apiClient.get('/test')

    expect(adapter.mock.calls[0][0].headers.get('Accept-Language')).toBe('zh-CN')
  })

  it('业务响应中的纯英文错误使用中文兜底', async () => {
    const adapter = vi.fn().mockResolvedValue({
      status: 200,
      data: { code: 1001, message: 'Invalid request', data: null },
      headers: {},
      config: {},
      statusText: 'OK'
    })
    apiClient.defaults.adapter = adapter

    await expect(apiClient.get('/test')).rejects.toEqual(expect.objectContaining({
      code: 1001,
      message: '请求失败，请稍后重试。'
    }))
  })

  it('HTTP 错误中的纯英文消息按状态转换为中文', async () => {
    const adapter = vi.fn().mockRejectedValue({
      response: { status: 400, data: { code: 400, message: 'Invalid request' } },
      config: { url: '/test', headers: {} },
      code: 'ERR_BAD_REQUEST',
      message: 'Request failed with status code 400'
    })
    apiClient.defaults.adapter = adapter

    await expect(apiClient.get('/test')).rejects.toEqual(expect.objectContaining({
      status: 400,
      message: '请求参数有误，请检查后重试。'
    }))
  })
})
