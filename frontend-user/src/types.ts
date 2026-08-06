export interface ApiResponse<T> {
  code: number
  message?: string
  data: T
  reason?: string
  metadata?: Record<string, unknown>
}

export interface PaginatedResponse<T> {
  items: T[]
  total: number
  page: number
  page_size: number
  pages: number
}

export type OrganizationRole = 'owner' | 'admin' | 'member'

export interface OrganizationLimitProgress {
  source: 'organization' | 'member' | 'key' | 'group' | 'platform' | string
  limit_usd: number | null
  used_usd: number
  remaining_usd: number | null
  percentage: number | null
  window_start: string
  resets_at: string | null
}

export interface Organization {
  id: number
  name: string
  status: 'active' | 'suspended' | 'closed'
  balance?: number
  frozen_balance?: number
  default_monthly_budget_usd: number
  default_rpm_limit: number
  max_members: number
  member_count: number
  role: OrganizationRole
  created_at: string
}

export interface OrganizationMember {
  id: number
  organization_id: number
  user_id: number
  email: string
  username: string
  role: OrganizationRole
  status: string
  monthly_budget_usd: number | null
  rpm_limit: number | null
  monthly_used_usd: number
  effective_monthly_budget_usd: number | null
  monthly_budget_source: 'organization' | 'member'
  monthly_budget_progress: OrganizationLimitProgress
  effective_rpm_limit: number | null
  rpm_limit_source: 'organization' | 'member'
  joined_at: string
}

export interface OrganizationInvitation {
  id: number
  organization_id: number
  organization_name?: string
  email: string
  role: 'admin' | 'member'
  status: 'pending' | 'accepted' | 'declined' | 'revoked' | 'expired'
  expires_at: string
  invited_by?: number
  inviter_name?: string
  declined_at?: string
  created_at?: string
  token?: string
}

export interface OrganizationInvitationResponse {
  invitation: OrganizationInvitation
  organization?: Organization
}

export interface OrganizationAPIKey {
  id: number
  user_id: number
  organization_id: number
  key: string
  name: string
  group_id?: number | null
  status: string
  quota: number
  quota_used: number
  quota_progress: OrganizationLimitProgress
  expires_at?: string | null
  created_at: string
  owner?: Pick<User, 'id' | 'email' | 'username'>
  group?: { id: number; name: string; platform?: string }
}

export interface CreateOrganizationAPIKeyPayload {
  name: string
  owner_id?: number
  group_id?: number | null
  quota: number
}

export interface UpdateOrganizationAPIKeyPayload {
  name?: string
  group_id?: number
  clear_group?: boolean
  status?: 'active' | 'disabled'
  quota?: number
  reset_quota?: boolean
}

export interface OrganizationGroup {
  id: number
  name: string
  platform: string
  subscription_type: string
}

export interface OrganizationUsageResponse {
  items: UsageLog[]
  summary: { organization_id: number; user_id?: number; total_cost_usd: number; request_count: number; month_start: string }
  total: number
  page: number
  page_size: number
  pages: number
}

export interface OrganizationListQuery {
  page?: number
  page_size?: number
  search?: string
  status?: string
  role?: string
  sort_by?: string
  sort_order?: 'asc' | 'desc'
}

export interface OrganizationMemberListQuery extends OrganizationListQuery {}

export interface OrganizationInvitationListQuery extends OrganizationListQuery {}

export interface OrganizationAPIKeyListQuery extends OrganizationListQuery {
  group_id?: number
  owner_id?: number
}

export interface OrganizationUsageListQuery extends Omit<OrganizationListQuery, 'status' | 'role'> {
  start?: string
  end?: string
  model?: string
  api_key_id?: number
  user_id?: number
}

export interface OrganizationTransactionListQuery extends Omit<OrganizationListQuery, 'search' | 'status' | 'role'> {
  type?: string
  start?: string
  end?: string
}

export interface OrganizationBillingOverview {
  organization_id: number
  balance: number
  frozen_balance: number
  subscriptions: Array<{
    id: number; group_id: number; group_name: string; status: string; starts_at: string; expires_at: string
    daily_usage_usd: number; weekly_usage_usd: number; monthly_usage_usd: number
    daily_progress: OrganizationLimitProgress; weekly_progress: OrganizationLimitProgress; monthly_progress: OrganizationLimitProgress
    days_until_expiry: number
  }>
  transactions: OrganizationBalanceTransaction[]
  analytics: OrganizationFinancialAnalytics
}

export interface OrganizationFinancialAnalytics {
  today_spend_usd: number
  month_spend_usd: number
  previous_comparable_usd: number
  average_daily_spend_7d_usd: number
  projected_month_end_usd: number
  balance_available_days: number | null
}

export interface OrganizationPeriodStats {
  successful_requests: number
  failed_requests: number
  total_requests: number
  success_rate: number
  quality_available: boolean
  input_tokens: number
  output_tokens: number
  cache_tokens: number
  total_tokens: number
  actual_cost_usd: number
  average_duration_ms: number
  p95_duration_ms: number
}

export interface OrganizationTrendPoint {
  bucket: string
  successful_requests: number
  failed_requests: number
  total_requests: number
  total_tokens: number
  actual_cost_usd: number
  average_duration_ms: number
}

export interface OrganizationRankingItem {
  id: number
  name: string
  successful_requests: number
  failed_requests: number
  total_requests: number
  total_tokens: number
  actual_cost_usd: number
  quality_available: boolean
}

export interface OrganizationAlert {
  id: string
  severity: 'warning' | 'critical'
  kind: string
  title: string
  message: string
  action: string
  target_type: string
  target_id?: number
}

export interface OrganizationPlatformQuota {
  platform: string
  daily: OrganizationLimitProgress
  weekly: OrganizationLimitProgress
  monthly: OrganizationLimitProgress
}

export interface OrganizationDashboard {
  organization: Organization
  role: OrganizationRole
  scope: 'organization' | 'self'
  range: '1h' | '24h' | '7d' | '30d'
  current: OrganizationPeriodStats
  previous: OrganizationPeriodStats
  trend: OrganizationTrendPoint[]
  top_models: OrganizationRankingItem[]
  top_api_keys: OrganizationRankingItem[]
  top_members: OrganizationRankingItem[]
  member_count: number
  api_key_count: number
  member_budget?: OrganizationLimitProgress
  financial?: OrganizationBillingOverview
  platform_quotas: OrganizationPlatformQuota[]
  alerts: OrganizationAlert[]
  collected_at: string
}

export interface OrganizationUsageAnalytics {
  start: string
  end: string
  stats: OrganizationPeriodStats
  trend: OrganizationTrendPoint[]
  top_models: OrganizationRankingItem[]
  top_api_keys: OrganizationRankingItem[]
  top_members: OrganizationRankingItem[]
  quality_available: boolean
}

export interface OrganizationUsageRecord {
  kind: 'success' | 'failed'
  id: number
  request_id: string
  api_key_id?: number
  api_key_name: string
  user_id?: number
  member_name: string
  model: string
  status: 'success' | 'failed'
  status_code?: number
  category?: string
  message?: string
  input_tokens: number
  output_tokens: number
  total_tokens: number
  cost_usd: number
  duration_ms?: number | null
  created_at: string
}

export interface OrganizationUsageRecordDetail extends OrganizationUsageRecord {
  error_body?: string
  upstream_status_code?: number
}

export interface OrganizationUsageRecordsResponse extends PaginatedResponse<OrganizationUsageRecord> {
  quality_available: boolean
}

export interface OrganizationAuditLog {
  id: number
  organization_id: number
  actor_user_id?: number
  actor_name: string
  actor_type: string
  category: string
  action: string
  target_type: string
  target_id: string
  changes: Record<string, unknown>
  summary: string
  created_at: string
}

export interface OrganizationOption {
  id: number
  name: string
  subtitle?: string
  status: string
}

export interface OrganizationBalanceTransaction {
  id: number
  actor_user_id?: number
  type: string
  reference_type?: string
  reference_id?: string
  amount: number
  balance_after: number
  notes?: string
  created_at: string
}

export interface UsageRecord {
  kind: 'success' | 'failed'
  id: number
  request_id: string
  api_key_name: string
  model: string
  status: 'success' | 'failed'
  tokens: number
  cost: number
  duration_ms: number | null
  error_text: string
  created_at: string
}

export interface PublicSettings {
  registration_enabled?: boolean
  email_verify_enabled?: boolean
  invitation_code_enabled?: boolean
  promo_code_enabled?: boolean
  turnstile_enabled?: boolean
  turnstile_site_key?: string
  site_name?: string
  site_logo?: string
  site_subtitle?: string
  api_base_url?: string
  doc_url?: string
  contact_info?: string
  payment_enabled?: boolean
  channel_monitor_enabled?: boolean
  available_channels_enabled?: boolean
  backend_mode_enabled?: boolean
  hide_ccs_import_button?: boolean
}

export interface User {
  id: number
  email: string
  username: string
  phone?: string
  company?: string
  preferred_language?: string
  ui_theme?: 'system' | 'light' | 'dark' | string
  avatar_url?: string | null
  avatar_source?: UserProfileSourceContext | null
  username_source?: UserProfileSourceContext | null
  display_name_source?: UserProfileSourceContext | null
  nickname_source?: UserProfileSourceContext | null
  profile_sources?: Partial<Record<'avatar' | 'username' | 'display_name' | 'nickname', UserProfileSourceContext | null>>
  role: 'admin' | 'user' | string
  balance: number
  concurrency: number
  status: 'active' | 'disabled' | string
  rpm_limit?: number
  total_recharged?: number
  last_login_at?: string | null
  last_active_at?: string | null
  last_used_at?: string | null
  balance_notify_enabled?: boolean
  balance_notify_threshold?: number | null
  balance_notify_extra_emails?: NotifyEmailEntry[]
  call_anomaly_notify_enabled?: boolean
  recharge_notify_enabled?: boolean
  model_price_notify_enabled?: boolean
  system_maintenance_notify_enabled?: boolean
  api_security_notify_enabled?: boolean
  terms_confirmed_at?: string | null
  privacy_confirmed_at?: string | null
  platform_spec_confirmed_at?: string | null
  login_records?: UserLoginRecord[]
  identities?: UserAuthBindingMap
  auth_bindings?: UserAuthBindingMap
  identity_bindings?: UserAuthBindingMap
  email_bound?: boolean
  linuxdo_bound?: boolean
  oidc_bound?: boolean
  wechat_bound?: boolean
  dingtalk_bound?: boolean
  created_at?: string
  updated_at?: string
  run_mode?: 'standard' | 'simple'
}

export interface NotifyEmailEntry {
  email: string
  disabled: boolean
  verified: boolean
}

export interface UserLoginRecord {
  id: number
  user_id: number
  login_at: string
  device?: string
  region?: string
  ip_address?: string
  user_agent?: string
  status: string
  created_at?: string
}

export type UserAuthProvider = 'email' | 'linuxdo' | 'oidc' | 'wechat' | 'dingtalk'

export type UserAuthBindingMap = Partial<Record<UserAuthProvider, UserAuthBindingStatus>>

export interface UserProfileSourceContext {
  provider?: string
  source?: string
}

export interface UserAuthBindingStatus {
  provider: UserAuthProvider | string
  bound: boolean
  bound_count: number
  display_name?: string
  subject_hint?: string
  provider_key?: string
  verified_at?: string | null
  bind_start_path?: string
  can_bind: boolean
  can_unbind: boolean
  note_key?: string
  note?: string
}

export interface AuthResponse {
  access_token: string
  refresh_token?: string
  expires_in?: number
  token_type?: string
  user: User
}

export interface TotpStatus {
  enabled: boolean
  enabled_at?: number | null
  feature_enabled: boolean
}

export interface TotpSetupRequest {
  email_code?: string
  password?: string
}

export interface TotpSetupResponse {
  secret: string
  qr_code_url: string
  setup_token: string
  countdown: number
}

export interface TotpEnableRequest {
  totp_code: string
  setup_token: string
}

export interface TotpEnableResponse {
  success: boolean
}

export interface TotpDisableRequest {
  email_code?: string
  password?: string
}

export interface TotpVerificationMethod {
  method: 'email' | 'password'
}

export interface TotpLoginResponse {
  requires_2fa: true
  temp_token: string
  user_email_masked?: string
}

export type LoginResponse = AuthResponse | TotpLoginResponse

export interface LoginRequest {
  email: string
  password: string
  turnstile_token?: string
}

export interface RegisterRequest {
  email: string
  password: string
  username?: string
  verify_code?: string
  invitation_code?: string
  promo_code?: string
  turnstile_token?: string
}

export interface RefreshTokenResponse {
  access_token: string
  refresh_token: string
  expires_in: number
  token_type?: string
}

export interface DashboardStats {
  total_api_keys: number
  active_api_keys: number
  total_requests: number
  total_successful_requests?: number
  total_failed_requests?: number
  total_success_rate?: number
  total_input_tokens: number
  total_output_tokens: number
  total_cache_creation_tokens: number
  total_cache_read_tokens: number
  total_tokens: number
  total_cost: number
  total_actual_cost: number
  today_requests: number
  today_successful_requests?: number
  today_failed_requests?: number
  today_success_rate?: number
  today_input_tokens: number
  today_output_tokens: number
  today_cache_creation_tokens: number
  today_cache_read_tokens: number
  today_tokens: number
  today_cost: number
  today_actual_cost: number
  average_duration_ms: number
  rpm: number
  tpm: number
  by_platform?: PlatformDashboardStats[]
}

export interface PlatformDashboardStats {
  platform: string
  total_requests: number
  total_tokens: number
  total_actual_cost: number
  today_requests: number
  today_tokens: number
  today_actual_cost: number
}

export interface TrendDataPoint {
  date: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  cost: number
  actual_cost: number
}

export interface ModelStat {
  model: string
  requests: number
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  cost: number
  actual_cost: number
}

export interface Group {
  id: number
  name: string
  platform?: string
  subscription_type?: string
  rate_multiplier?: number
  peak_rate_enabled?: boolean
}

export interface ApiKey {
  id: number
  name: string
  key?: string
  key_prefix?: string
  status: 'active' | 'inactive' | string
  group_id?: number | null
  group_name?: string
  group?: Group | null
  ip_whitelist?: string[]
  ip_blacklist?: string[]
  quota?: number
  quota_used?: number
  used_quota?: number
  rate_limit_5h?: number
  rate_limit_1d?: number
  rate_limit_7d?: number
  usage_5h?: number
  usage_1d?: number
  usage_7d?: number
  last_used_at?: string | null
  expires_at?: string | null
  created_at?: string
  updated_at?: string
}

export interface CreateApiKeyRequest {
  name: string
  group_id?: number | null
  ip_whitelist?: string[]
  quota?: number
  expires_in_days?: number
  rate_limit_5h?: number
  rate_limit_1d?: number
  rate_limit_7d?: number
}

export interface UpdateApiKeyRequest {
  name?: string
  status?: string
  group_id?: number | null
  ip_whitelist?: string[]
  quota?: number
  rate_limit_5h?: number
  rate_limit_1d?: number
  rate_limit_7d?: number
}

export interface BatchApiKeyUsageStats {
  api_key_id: number
  today_actual_cost: number
  total_actual_cost: number
}

export interface UsageLog {
  id: number
  user_id?: number
  request_id?: string
  api_key_id?: number
  api_key?: ApiKey | null
  model?: string
  requested_model?: string
  upstream_model?: string | null
  group_id?: number | null
  group_name?: string
  group?: Group | null
  service_tier?: string | null
  reasoning_effort?: string | null
  inbound_endpoint?: string | null
  input_tokens?: number
  output_tokens?: number
  cache_creation_tokens?: number
  cache_read_tokens?: number
  total_tokens?: number
  total_cost?: number
  actual_cost?: number
  billing_mode?: string | null
  request_type?: string
  duration_ms?: number | null
  first_token_ms?: number | null
  user_agent?: string | null
  ip_address?: string | null
  created_at?: string
}

export interface UsageErrorRequest {
  id: number
  created_at: string
  request_id?: string
  client_request_id?: string
  model?: string
  inbound_endpoint?: string
  status_code?: number
  category?: string
  platform?: string
  message?: string
  key_name?: string
  key_deleted?: boolean
  client_ip?: string
  group_name?: string
  request_type?: number | null
  stream?: boolean
  user_agent?: string
}

export interface UsageErrorDetail extends UsageErrorRequest {
  error_body?: string
  upstream_status_code?: number | null
}

export interface UsageStatsResponse {
  total_requests: number
  total_input_tokens: number
  total_output_tokens: number
  total_cache_creation_tokens: number
  total_cache_read_tokens: number
  total_tokens: number
  total_cost: number
  total_actual_cost: number
  average_duration_ms: number
}

export interface UsageSnapshotResponse {
  generated_at: string
  start_date: string
  end_date: string
  granularity: string
  trend?: TrendDataPoint[]
  models?: ModelStat[]
}

export interface PricingInterval {
  min_tokens: number
  max_tokens?: number | null
  tier_label?: string
  input_price?: number | null
  output_price?: number | null
  cache_write_price?: number | null
  cache_read_price?: number | null
  per_request_price?: number | null
}

export interface SupportedModel {
  name: string
  platform: string
  pricing?: {
    billing_mode: string
    input_price?: number | null
    output_price?: number | null
    intervals?: PricingInterval[]
  } | null
}

export interface AvailableChannel {
  name: string
  description: string
  platforms: Array<{
    platform: string
    groups: Group[]
    supported_models: SupportedModel[]
  }>
}

export interface UserMonitorView {
  id: number
  name: string
  provider: string
  group_name: string
  primary_model: string
  primary_status: string
  primary_latency_ms?: number | null
  primary_ping_latency_ms?: number | null
  availability_7d: number
  extra_models?: Array<{ model: string; status: string; latency_ms?: number | null }>
  timeline?: Array<{ status: string; latency_ms?: number | null; checked_at: string }>
}

export interface ConsoleAnnouncement {
  id: number
  title: string
  content: string
  read_at?: string | null
  starts_at?: string | null
  ends_at?: string | null
  created_at: string
}

export type AnnouncementNotifyMode = 'silent' | 'popup'

export interface UserAnnouncement {
  id: number
  title: string
  content: string
  notify_mode: AnnouncementNotifyMode
  starts_at?: string | null
  ends_at?: string | null
  read_at?: string | null
  created_at: string
  updated_at: string
}

export interface MethodLimits {
  payment_type: string
  currency: string
  fee_rate: number
  daily_limit: number
  single_min: number
  single_max: number
}

export interface PaymentPlan {
  id: number
  group_id: number
  group_platform?: string
  group_name?: string
  name: string
  target_type?: 'personal' | 'organization'
  description?: string
  price: number
  currency?: string
  original_price?: number | null
  validity_days: number
  validity_unit: string
  features?: string[]
  product_name?: string
  rate_multiplier?: number
  daily_limit_usd?: number | null
  weekly_limit_usd?: number | null
  monthly_limit_usd?: number | null
  supported_model_scopes?: string[]
  sort_order?: number
}

export interface CashWalletPlanPurchaseResult {
  order_id: number
  plan_id: number
  plan_name: string
  amount: number
  currency: string
  balance_after: number
  subscription_id: number
  subscription_expires_at: string
  extended: boolean
}

export interface PaymentOrder {
  id: number
  amount: number
  pay_amount: number
  currency?: string
  fee_rate?: number
  payment_type: string
  order_type?: string
  status: string
  out_trade_no?: string
  plan_id?: number | null
  expires_at?: string
  paid_at?: string | null
  completed_at?: string | null
  created_at?: string
}

export interface PersonalRedemption {
  id: number
  type: string
  value: number
  used_at: string
  code_preview: string
  notes?: string
  group_id?: number
  group_name?: string
  validity_days: number
}

export interface PersonalRedemptionsResponse {
  items: PersonalRedemption[]
}

export interface CheckoutInfo {
  methods: Record<string, MethodLimits>
  global_min: number
  global_max: number
  plans: PaymentPlan[]
  balance_disabled: boolean
  balance_recharge_multiplier: number
  subscription_usd_to_cny_rate?: number
  recharge_fee_rate: number
  help_text: string
  help_image_url: string
  stripe_publishable_key?: string
  alipay_force_qrcode?: boolean
}

export interface CreateOrderResult {
  order_id: number
  amount: number
  pay_amount: number
  currency?: string
  fee_rate: number
  status: string
  result_type?: string
  payment_type: string
  out_trade_no?: string
  pay_url?: string
  qr_code?: string
  client_secret?: string
  expires_at: string
}

export interface UserConsoleOverview {
  user: User
  stats: DashboardStats
  trend: TrendDataPoint[]
  models: ModelStat[]
  recent_usage: UsageLog[]
  recent_records: UserConsoleRecentRecord[]
  period_stats: UserConsolePeriodStats
  previous_period_stats: UserConsolePeriodStats
  api_key_ranking: UserConsoleAPIKeyRankingItem[]
  subscription_summary: UserConsoleSubscriptionSummary
  channels: AvailableChannel[]
  monitors: UserMonitorView[]
  announcements: {
    items: ConsoleAnnouncement[]
    unread_count: number
  }
  payment: {
    enabled: boolean
    balance_disabled: boolean
    balance_recharge_multiplier: number
    recharge_fee_rate: number
    global_min: number
    global_max: number
    methods: Record<string, MethodLimits>
    plans: PaymentPlan[]
    recent_orders: PaymentOrder[]
    help_text: string
    help_image_url: string
    stripe_publishable_key?: string
    alipay_force_qrcode?: boolean
  }
  settings: {
    site_name: string
    site_logo: string
    site_subtitle: string
    api_base_url: string
    doc_url: string
    contact_info: string
    payment_enabled: boolean
    available_channels_enabled: boolean
    channel_monitor_enabled: boolean
    purchase_subscription_url: string
    purchase_subscription_enabled: boolean
  }
  warnings: string[]
  range?: '1h' | '24h' | '7d' | '30d' | string
  collected_at: string
}

export interface UserConsolePeriodStats {
  successful_requests: number
  failed_requests: number
  total_requests: number
  success_rate: number
  quality_available: boolean
  input_tokens: number
  output_tokens: number
  cache_creation_tokens: number
  cache_read_tokens: number
  total_tokens: number
  actual_cost: number
  average_duration_ms: number
  p95_duration_ms: number
}

export interface UserConsoleAPIKeyRankingItem {
  api_key_id: number
  api_key_name: string
  requests: number
  failed_requests: number
  total_tokens: number
  actual_cost: number
  quality_available: boolean
}

export interface UserConsoleSubscriptionSummary {
  active_count: number
  items: SubscriptionProgress[]
}

export interface SubscriptionUsageWindowProgress {
  limit_usd: number
  used_usd: number
  remaining_usd: number
  percentage: number
  window_start: string
  resets_at: string
  resets_in_seconds: number
}

export interface SubscriptionProgress {
  id: number
  group_name: string
  expires_at: string
  expires_in_days: number
  daily?: SubscriptionUsageWindowProgress
  weekly?: SubscriptionUsageWindowProgress
  monthly?: SubscriptionUsageWindowProgress
}

export interface UserSubscriptionGroup {
  id: number
  name: string
  description?: string
  daily_limit_usd?: number | null
  weekly_limit_usd?: number | null
  monthly_limit_usd?: number | null
}

export interface UserSubscription {
  id: number
  group_id: number
  starts_at: string
  expires_at: string
  status: string
  daily_usage_usd: number
  weekly_usage_usd: number
  monthly_usage_usd: number
  created_at: string
  revoked_at?: string | null
  group?: UserSubscriptionGroup | null
}

export interface UserConsoleRecentRecord {
  kind: 'success' | 'failed'
  id: number
  request_id: string
  api_key_name: string
  model: string
  status: 'success' | 'failed'
  tokens: number
  cost: number
  duration_ms?: number | null
  error_text?: string
  created_at: string
}
