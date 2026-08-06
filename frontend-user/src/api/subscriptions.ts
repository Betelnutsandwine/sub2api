import apiClient from './client'
import type { UserSubscription } from '@/types'

export async function list(): Promise<UserSubscription[]> {
  const { data } = await apiClient.get<UserSubscription[]>('/subscriptions')
  return data
}
