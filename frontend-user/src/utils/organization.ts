import type { OrganizationRole } from '@/types'

export function roleLabel(role?: OrganizationRole | string) {
  return ({ owner: '所有者', admin: '管理员', member: '成员' } as Record<string, string>)[String(role || '')] || role || '未知'
}

export function invitationStatusLabel(status?: string) {
  return ({ pending: '待接受', accepted: '已接受', declined: '已拒绝', revoked: '已撤销', expired: '已过期' } as Record<string, string>)[String(status || '')] || status || '未知'
}

export function transactionTypeLabel(type?: string) {
  return ({ recharge: '充值', redeem: '兑换', consume: '消费', refund: '退款', adjustment: '余额调整' } as Record<string, string>)[String(type || '')] || type || '其他'
}

export function localStartOfDay(value: string) {
  return value ? new Date(`${value}T00:00:00`).toISOString() : undefined
}

export function localEndExclusive(value: string) {
  if (!value) return undefined
  const date = new Date(`${value}T00:00:00`)
  date.setDate(date.getDate() + 1)
  return date.toISOString()
}
