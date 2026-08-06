import { apiClient } from './client'
import type { AvailableChannel, UserMonitorView } from '@/types'

export async function availableChannels(): Promise<AvailableChannel[]> {
  const { data } = await apiClient.get<AvailableChannel[]>('/channels/available')
  return data
}

export async function channelMonitors(): Promise<UserMonitorView[]> {
  const { data } = await apiClient.get<{ items: UserMonitorView[] }>('/channel-monitors')
  return data.items || []
}
