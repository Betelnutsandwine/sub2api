import { beforeEach, describe, expect, it, vi } from 'vitest'

const { post, put } = vi.hoisted(() => ({
  post: vi.fn(),
  put: vi.fn(),
}))

vi.mock('@/api/client', () => ({
  apiClient: { post, put },
}))

import financeAPI from '@/api/admin/finance'

describe('admin finance API', () => {
  beforeEach(() => {
    post.mockReset()
    put.mockReset()
  })

  it('以 multipart 表单上传转账凭证', async () => {
    post.mockResolvedValue({ data: { id: 1 } })
    const file = new File(['proof'], 'proof.png', { type: 'image/png' })

    await financeAPI.uploadEvidence(1, 2, file)

    expect(post).toHaveBeenCalledOnce()
    const [url, form, config] = post.mock.calls[0]
    expect(url).toBe('/admin/finance/withdrawals/1/payout-attempts/2/evidence')
    expect(form).toBeInstanceOf(FormData)
    expect((form as FormData).get('file')).toBe(file)
    expect(config).toEqual({ headers: { 'Content-Type': 'multipart/form-data' } })
  })

  it('更新人工提现开关和汇率', async () => {
    put.mockResolvedValue({ data: { enabled: true, exchange_rate: '7.15' } })

    await financeAPI.updateSettings(true, 7.15)

    expect(put).toHaveBeenCalledWith('/admin/finance/withdrawal-settings', {
      enabled: true,
      exchange_rate: 7.15,
    })
  })
})
