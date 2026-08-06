import apiClient from './client'
import type { CreateOrderResult } from '@/types'

export interface TradingConfig {
  enabled: boolean
  seller_fee_rate: string
  usd_to_cny_rate?: string
  online_payment_enabled: boolean
  online_payment_methods: string[]
  gateway_fee_rate: number
}

export interface TradeListing {
  id: number
  listing_no: string
  seller_user_id?: number
  seller_display: string
  is_own?: boolean
  total_quantity: string
  available_quantity: string
  reserved_quantity: string
  sold_quantity: string
  released_quantity: string
  unit_price_usd: string
  seller_fee_rate?: string
  status: string
  close_reason?: string
  created_at: string
  updated_at: string
  closed_at?: string
}

export interface TradeOrder {
  id: number
  order_no: string
  listing_id: number
  buyer_user_id?: number
  seller_user_id?: number
  quantity: string
  unit_price_usd: string
  gross_amount_usd: string
  seller_fee_rate: string
  seller_fee_usd: string
  seller_net_usd: string
  payment_method: string
  payment_order_id?: number
  provider_currency?: string
  exchange_rate?: string
  gateway_base_amount?: string
  status: string
  reservation_expires_at?: string
  cancel_reason?: string
  completed_at?: string
  cancelled_at?: string
  created_at: string
  updated_at: string
}

export interface TradeEvent {
  id: number
  event_type: string
  actor_user_id?: number
  actor_role: string
  detail: Record<string, unknown>
  created_at: string
}

export interface TradeOrderDetail extends TradeOrder { events: TradeEvent[] }
export interface TradePage<T> { items: T[]; total: number; page: number; page_size: number; pages: number }
export interface PurchaseResult { trade_order: TradeOrder; payment?: CreateOrderResult }

export async function getConfig(): Promise<TradingConfig> {
  return (await apiClient.get('/trading/config')).data
}

export async function getMarket(page = 1, pageSize = 20, sort = 'price'): Promise<TradePage<TradeListing>> {
  return (await apiClient.get('/trading/listings', { params: { page, page_size: pageSize, sort } })).data
}

export async function getMyListings(page = 1, pageSize = 50, status = ''): Promise<TradePage<TradeListing>> {
  return (await apiClient.get('/trading/listings/mine', { params: { page, page_size: pageSize, status: status || undefined } })).data
}

export async function createListing(payload: { quantity: string; unit_price_usd: string; payment_password: string; idempotency_key: string }): Promise<TradeListing> {
  return (await apiClient.post('/trading/listings', payload)).data
}

export async function cancelListing(id: number): Promise<TradeListing> {
  return (await apiClient.post(`/trading/listings/${id}/cancel`)).data
}

export async function purchase(id: number, payload: { quantity: string; payment_method: string; payment_password?: string; idempotency_key: string; return_url?: string; is_mobile?: boolean }): Promise<PurchaseResult> {
  return (await apiClient.post(`/trading/listings/${id}/purchase`, payload)).data
}

export async function getOrders(role: 'buyer' | 'seller', page = 1, pageSize = 50, status = ''): Promise<TradePage<TradeOrder>> {
  return (await apiClient.get('/trading/orders', { params: { role, page, page_size: pageSize, status: status || undefined } })).data
}

export async function getOrder(id: number): Promise<TradeOrderDetail> {
  return (await apiClient.get(`/trading/orders/${id}`)).data
}

export async function cancelOrder(id: number): Promise<{ cancelled: boolean; release_pending?: boolean; already_paid?: boolean; trade_order?: TradeOrder }> {
  return (await apiClient.post(`/trading/orders/${id}/cancel`)).data
}
