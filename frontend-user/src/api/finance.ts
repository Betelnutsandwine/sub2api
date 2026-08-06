import apiClient from './client'

export interface PaymentPasswordStatus {
  is_set: boolean
  status?: 'active' | 'locked' | 'disabled'
  is_locked: boolean
  locked_until?: string
  allocation_cooldown_until?: string
  withdrawal_cooldown_until?: string
}

export interface WalletBalance { available: string; frozen: string; currency: string }
export interface WalletSummary {
  cash_wallet: WalletBalance
  token_wallet: WalletBalance
  withdrawable_amount: string
  withdrawal_enabled: boolean
  withdrawal_currency: 'CNY'
  withdrawal_exchange_rate: string
  withdrawal_min_amount: string
  withdrawal_max_amount: string
}
export interface WalletTransaction {
  journal_no: string
  business_type: string
  business_reference: string
  wallet_kind: string
  balance_bucket: string
  amount: string
  available_after: string
  frozen_after: string
  posted_at: string
}
export interface FinancePage<T> { items: T[]; total: number; page: number; page_size: number; pages: number }
export interface Withdrawal {
  id: number
  withdrawal_no: string
  amount: string
  fee_amount: string
  currency: 'CNY' | 'USD'
  wallet_amount: string
  wallet_currency: 'USD'
  exchange_rate: string
  status: string
  account_kind: string
  account_value_masked: string
  recipient_name_masked: string
  created_at: string
  updated_at: string
}

export async function getPaymentPasswordStatus(): Promise<PaymentPasswordStatus> {
  return (await apiClient.get('/payment-password/status')).data
}
export async function sendPaymentPasswordCode(purpose: 'set' | 'change' | 'reset'): Promise<{ sent: boolean; expires_in_seconds: number }> {
  return (await apiClient.post('/payment-password/email-code', { purpose })).data
}
export async function setPaymentPassword(payload: { email_code: string; new_payment_password: string; confirm_payment_password: string }): Promise<{ updated: boolean }> {
  return (await apiClient.post('/payment-password/set', payload)).data
}
export async function changePaymentPassword(payload: { old_payment_password: string; email_code: string; new_payment_password: string; confirm_payment_password: string }): Promise<{ updated: boolean }> {
  return (await apiClient.post('/payment-password/change', payload)).data
}
export async function resetPaymentPassword(payload: { email_code: string; new_payment_password: string; confirm_payment_password: string }): Promise<{ updated: boolean }> {
  return (await apiClient.post('/payment-password/reset', payload)).data
}
export async function getWalletSummary(): Promise<WalletSummary> { return (await apiClient.get('/wallets/summary')).data }
export async function getWalletTransactions(page = 1, pageSize = 20): Promise<FinancePage<WalletTransaction>> { return (await apiClient.get('/wallets/transactions', { params: { page, page_size: pageSize } })).data }
export async function allocateToToken(payload: { amount: string; payment_password: string; idempotency_key: string }): Promise<{ journal_no: string; amount: string; wallets: WalletSummary }> { return (await apiClient.post('/wallets/allocations', payload)).data }
export async function createWithdrawal(payload: { amount: string; account_kind: 'alipay_id' | 'mobile'; account_value: string; recipient_name: string; payment_password: string; idempotency_key: string }): Promise<Withdrawal> { return (await apiClient.post('/withdrawals', payload)).data }
export async function getWithdrawals(page = 1, pageSize = 20): Promise<FinancePage<Withdrawal>> { return (await apiClient.get('/withdrawals', { params: { page, page_size: pageSize } })).data }
export async function cancelWithdrawal(id: number): Promise<Withdrawal> { return (await apiClient.post(`/withdrawals/${id}/cancel`)).data }
