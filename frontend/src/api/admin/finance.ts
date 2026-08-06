import { apiClient } from '../client'

export interface Withdrawal {
  id: number; withdrawal_no: string; user_id: number; amount: string; fee_amount: string; status: string
  currency: string; wallet_amount: string; wallet_currency: string; exchange_rate: string
  account_kind: string; account_value_masked: string; recipient_name_masked: string
  reviewed_by?: number; paid_by?: number; reviewed_at?: string; paid_at?: string; completed_at?: string
  created_at: string; updated_at: string
}
export interface WithdrawalEvent { id:number;from_status?:string;to_status:string;actor_user_id?:number;actor_role:string;note:string;created_at:string }
export interface PayoutAttempt { id:number;attempt_no:string;status:string;alipay_order_no?:string;transferred_at?:string;note:string;created_by:number;evidence_count:number;created_at:string;updated_at:string }
export interface WithdrawalDetail extends Withdrawal { events:WithdrawalEvent[];payout_attempts:PayoutAttempt[] }
export interface FinancePage<T>{items:T[];total:number;page:number;page_size:number;pages:number}
export interface Evidence { id:number;withdrawal_id:number;payout_attempt_id:number;original_name:string;media_type:string;byte_size:number;sha256:string;created_at:string }
export interface WithdrawalSettings { enabled:boolean;currency:string;wallet_currency:string;exchange_rate:string }

const financeAPI = {
  async getSettings() { return (await apiClient.get<WithdrawalSettings>('/admin/finance/withdrawal-settings')).data },
  async updateSettings(enabled:boolean, exchangeRate:number) { return (await apiClient.put<WithdrawalSettings>('/admin/finance/withdrawal-settings',{enabled,exchange_rate:exchangeRate})).data },
  async list(params:{page:number;page_size:number;status?:string}) { return (await apiClient.get<FinancePage<Withdrawal>>('/admin/finance/withdrawals',{params})).data },
  async get(id:number) { return (await apiClient.get<WithdrawalDetail>(`/admin/finance/withdrawals/${id}`)).data },
  async review(id:number,decision:'approve'|'reject',note:string) { return (await apiClient.post<WithdrawalDetail>(`/admin/finance/withdrawals/${id}/review`,{decision,note})).data },
  async reveal(id:number) { return (await apiClient.get<{account_kind:string;account_value:string;recipient_name:string}>(`/admin/finance/withdrawals/${id}/recipient`)).data },
  async startPayout(id:number) { return (await apiClient.post<PayoutAttempt>(`/admin/finance/withdrawals/${id}/payout-attempts`)).data },
  async listEvidence(withdrawalId:number,attemptId:number) { return (await apiClient.get<Evidence[]>(`/admin/finance/withdrawals/${withdrawalId}/payout-attempts/${attemptId}/evidence`)).data },
  async uploadEvidence(withdrawalId:number,attemptId:number,file:File) { const form=new FormData();form.append('file',file);return (await apiClient.post<Evidence>(`/admin/finance/withdrawals/${withdrawalId}/payout-attempts/${attemptId}/evidence`,form,{headers:{'Content-Type':'multipart/form-data'}})).data },
  async downloadEvidence(id:number) { return apiClient.get<Blob>(`/admin/finance/withdrawal-evidence/${id}/download`,{responseType:'blob'}) },
  async completePayout(withdrawalId:number,attemptId:number,payload:{status:'SUCCEEDED'|'FAILED'|'PAYMENT_UNCERTAIN';alipay_order_no?:string;transferred_at?:string;note?:string}){return (await apiClient.post<WithdrawalDetail>(`/admin/finance/withdrawals/${withdrawalId}/payout-attempts/${attemptId}/complete`,payload)).data}
}
export default financeAPI
