import { apiClient } from './client'
import type { CashWalletPlanPurchaseResult, CheckoutInfo, CreateOrderResult, PaginatedResponse, PaymentOrder } from '@/types'

export async function checkoutInfo(organizationId?: number): Promise<CheckoutInfo> {
  const { data } = await apiClient.get<CheckoutInfo>('/payment/checkout-info', {
    params: organizationId ? { organization_id: organizationId } : undefined
  })
  return data
}

export async function myOrders(params: Record<string, unknown> = {}): Promise<PaginatedResponse<PaymentOrder>> {
  const { data } = await apiClient.get<PaginatedResponse<PaymentOrder>>('/payment/orders/my', { params })
  return data
}

export async function getOrder(id: number): Promise<PaymentOrder> {
  const { data } = await apiClient.get<PaymentOrder>(`/payment/orders/${id}`)
  return data
}

export async function createOrder(payload: {
  amount: number
  payment_type: string
  order_type?: string
  plan_id?: number
  return_url?: string
  payment_source?: string
  organization_id?: number
}): Promise<CreateOrderResult> {
  const { data } = await apiClient.post<CreateOrderResult>('/payment/orders', payload)
  return data
}

export async function purchasePlanWithCashWallet(planId: number, idempotencyKey: string): Promise<CashWalletPlanPurchaseResult> {
  const { data } = await apiClient.post<CashWalletPlanPurchaseResult>(`/payment/plans/${planId}/purchase-with-cash-wallet`, {
    idempotency_key: idempotencyKey
  })
  return data
}
