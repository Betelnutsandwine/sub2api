import { apiClient } from '../client'

export interface TradingSettings { enabled: boolean; seller_fee_rate: string; usd_to_cny_rate?: string; updated_at: string }
export interface TradingStats { active_listings: number; pending_orders: number; completed_today: number; completed_total: number; volume_today_usd: string; volume_total_usd: string; fees_total_usd: string }
export interface TradingListing { id:number;listing_no:string;seller_user_id:number;seller_display:string;total_quantity:string;available_quantity:string;reserved_quantity:string;sold_quantity:string;released_quantity:string;unit_price_usd:string;seller_fee_rate:string;status:string;close_reason?:string;created_at:string;updated_at:string;closed_at?:string }
export interface TradingOrder { id:number;order_no:string;listing_id:number;buyer_user_id:number;seller_user_id:number;quantity:string;unit_price_usd:string;gross_amount_usd:string;seller_fee_rate:string;seller_fee_usd:string;seller_net_usd:string;payment_method:string;payment_order_id?:number;provider_currency?:string;exchange_rate?:string;gateway_base_amount?:string;status:string;reservation_expires_at?:string;cancel_reason?:string;completed_at?:string;cancelled_at?:string;created_at:string;updated_at:string }
export interface TradingEvent { id:number;event_type:string;actor_user_id?:number;actor_role:string;detail:Record<string,unknown>;created_at:string }
export interface TradingOrderDetail extends TradingOrder { events:TradingEvent[] }
export interface TradingPage<T>{items:T[];total:number;page:number;page_size:number;pages:number}
export interface UpdateTradingSettingsPayload { enabled:boolean;seller_fee_rate:string|number;usd_to_cny_rate:string|number }

const tradingAPI = {
  async getSettings(){return (await apiClient.get<TradingSettings>('/admin/trading/settings')).data},
  async updateSettings(payload:UpdateTradingSettingsPayload){return (await apiClient.put<TradingSettings>('/admin/trading/settings',{...payload,seller_fee_rate:String(payload.seller_fee_rate),usd_to_cny_rate:String(payload.usd_to_cny_rate)})).data},
  async getStats(){return (await apiClient.get<TradingStats>('/admin/trading/stats')).data},
  async listListings(params:{page:number;page_size:number;status?:string}){return (await apiClient.get<TradingPage<TradingListing>>('/admin/trading/listings',{params})).data},
  async removeListing(id:number,reason:string){return (await apiClient.post<TradingListing>(`/admin/trading/listings/${id}/remove`,{reason})).data},
  async listOrders(params:{page:number;page_size:number;status?:string}){return (await apiClient.get<TradingPage<TradingOrder>>('/admin/trading/orders',{params})).data},
  async getOrder(id:number){return (await apiClient.get<TradingOrderDetail>(`/admin/trading/orders/${id}`)).data}
}
export default tradingAPI
