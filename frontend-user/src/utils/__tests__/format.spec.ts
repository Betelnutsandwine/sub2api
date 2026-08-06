import { describe, expect, it } from 'vitest'
import { errorMessage, toChineseErrorMessage, toChineseResponseMessage } from '@/utils/format'

describe('错误提示中文化', () => {
  it('保留中文业务提示', () => {
    expect(toChineseErrorMessage('兑换码不存在', 400)).toBe('兑换码不存在')
  })

  it('按响应状态替换英文错误', () => {
    expect(toChineseErrorMessage('Invalid request', 400)).toBe('请求参数有误，请检查后重试。')
    expect(errorMessage({ status: 503, message: 'Service unavailable' })).toBe('服务暂时不可用，请稍后重试。')
  })

  it('未知英文错误使用中文兜底', () => {
    expect(errorMessage(new Error('No message available'))).toBe('请求失败，请稍后重试。')
  })

  it('成功响应中的英文提示使用调用方提供的中文文案', () => {
    expect(toChineseResponseMessage('Verification code sent', '验证码已发送')).toBe('验证码已发送')
    expect(toChineseResponseMessage('验证码将在 5 分钟后失效', '验证码已发送')).toBe('验证码将在 5 分钟后失效')
  })
})
