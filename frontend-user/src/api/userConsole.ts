import { apiClient } from './client'
import type { UserConsoleOverview } from '@/types'

export type UserConsoleRange = '1h' | '24h' | '7d' | '30d'

export async function getOverview(range: UserConsoleRange = '24h'): Promise<UserConsoleOverview> {
  const { data } = await apiClient.get<UserConsoleOverview>('/user-console/overview', {
    params: { range }
  })
  return data
}
