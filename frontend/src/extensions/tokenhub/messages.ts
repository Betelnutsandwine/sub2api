const shared = {
  columns: {
    id: 'ID',
  },
}

export const zhMessages = {
  nav: { organizations: '企业管理' },
  payment: {
    admin: {
      targetType: '适用主体', targetTypePersonal: '个人套餐', targetTypeOrganization: '企业套餐',
      targetTypeHint: '个人套餐只能由个人账户购买，企业套餐只能由企业所有者为企业购买。',
    },
  },
  admin: {
    organizations: {
      ...shared,
      title: '企业管理',
      description: '查看企业余额、成员规模并为企业账户充值',
      featureSettings: {
        title: '企业空间', description: '允许用户创建企业、邀请成员，并共享企业余额、订阅和 API 密钥。默认开启。',
        enabled: '启用企业空间', enabledHint: '关闭后用户端企业入口隐藏，企业空间管理接口不可用；已有企业数据会保留。',
        saved: '企业空间设置已更新', loadFailed: '加载企业空间设置失败', saveFailed: '更新企业空间设置失败',
      },
      searchPlaceholder: '搜索企业名称、负责人邮箱或 ID',
      allStatuses: '全部状态',
      columns: {
        ...shared.columns,
        name: '企业', balance: '可用余额', frozenBalance: '冻结余额', members: '成员数',
        status: '状态', createdAt: '创建时间', actions: '操作',
      },
      statuses: { active: '正常', suspended: '已暂停', closed: '已关闭' },
      editTitle: '编辑企业', name: '企业名称', namePlaceholder: '请输入企业名称',
      nameRequired: '请输入企业名称', seats: '席位上限',
      seatsHint: '当前已有 {count} 名成员，席位上限不能低于当前成员数。',
      seatsTooSmall: '席位上限不能低于当前成员数 {count}', updating: '更新中...',
      updateSuccess: '企业信息更新成功', updateFailed: '企业信息更新失败', recharge: '充值',
      refund: '退款', currentBalance: '当前余额', rechargeAmount: '充值金额', refundAmount: '退款金额',
      refundAll: '全部', notes: '备注', notesPlaceholder: '例如：线下收款、活动赠送或余额补偿',
      newBalance: '充值后余额', recharging: '充值中...', confirmRecharge: '确认充值',
      confirmRefund: '确认退款', amountRequired: '请输入有效的充值金额', insufficientBalance: '企业余额不足',
      rechargeSuccess: '企业充值成功', rechargeFailed: '企业充值失败', refundSuccess: '企业退款成功',
      refundFailed: '企业退款失败', balanceHistory: '充值记录', noBalanceHistory: '暂无余额变动记录',
      historyLoadFailed: '加载充值记录失败',
      historyColumns: { time: '时间', type: '类型', amount: '变动金额', balance: '操作后余额', notes: '备注' },
      transactionTypes: {
        admin_recharge: '管理员充值', admin_refund: '管理员退款', recharge: '在线充值',
        redeem: '兑换码充值', usage: '用量扣费', refund_deduct: '订单退款扣款', refund_rollback: '退款回滚',
      },
      platformQuota: {
        menuItem: '平台限额', title: '企业平台限额', subtitle: '为企业「{name}」配置各平台日、周、月 USD 用量上限。',
        platform: '平台', daily: '每日限额', weekly: '每周限额', monthly: '每月限额', usage: '已用（日 / 周 / 月）',
        unlimited: '不限', hint: '留空表示不限额，填写 0 表示立即禁用该平台；订阅计费不受此限额影响。',
        clearAll: '清空全部限额', reset: '重置当前窗口用量', invalidNumber: '限额必须是大于等于 0 的有效数字',
        loadFailed: '加载企业平台限额失败', updateSuccess: '企业平台限额更新成功',
        updateFailed: '企业平台限额更新失败', resetSuccess: '平台用量已重置', resetFailed: '重置平台用量失败',
      },
      loadFailed: '加载企业列表失败', empty: '暂无企业', emptyDescription: '用户创建的企业空间会显示在这里。',
    },
  },
}

export const enMessages = {
  nav: { organizations: 'Organizations' },
  payment: {
    admin: {
      targetType: 'Billing Subject', targetTypePersonal: 'Personal Plan', targetTypeOrganization: 'Organization Plan',
      targetTypeHint: 'Personal plans can only be purchased for users; organization plans can only be purchased by organization owners.',
    },
  },
  admin: {
    organizations: {
      ...shared,
      title: 'Organization Management',
      description: 'View organization balances, member capacity, and add account credit',
      featureSettings: {
        title: 'Enterprise Workspaces',
        description: 'Allow users to create enterprises, invite members, and share balances, subscriptions, and API keys. Enabled by default.',
        enabled: 'Enable Enterprise Workspaces',
        enabledHint: 'When off, the user entry and workspace management APIs are disabled; existing enterprise data is preserved.',
        saved: 'Enterprise workspace settings updated', loadFailed: 'Failed to load enterprise workspace settings',
        saveFailed: 'Failed to update enterprise workspace settings',
      },
      searchPlaceholder: 'Search by organization, owner email, or ID', allStatuses: 'All statuses',
      columns: {
        ...shared.columns,
        name: 'Organization', balance: 'Available Balance', frozenBalance: 'Frozen Balance', members: 'Members',
        status: 'Status', createdAt: 'Created At', actions: 'Actions',
      },
      statuses: { active: 'Active', suspended: 'Suspended', closed: 'Closed' },
      editTitle: 'Edit Organization', name: 'Organization Name', namePlaceholder: 'Enter organization name',
      nameRequired: 'Enter an organization name', seats: 'Seat Limit',
      seatsHint: 'There are currently {count} members. The seat limit cannot be lower than this count.',
      seatsTooSmall: 'The seat limit cannot be lower than the current member count of {count}', updating: 'Updating...',
      updateSuccess: 'Organization updated successfully', updateFailed: 'Failed to update organization', recharge: 'Recharge',
      refund: 'Refund', currentBalance: 'Current Balance', rechargeAmount: 'Recharge Amount', refundAmount: 'Refund Amount',
      refundAll: 'All', notes: 'Notes', notesPlaceholder: 'e.g. Offline payment, promotion, or balance compensation',
      newBalance: 'Balance after recharge', recharging: 'Recharging...', confirmRecharge: 'Confirm Recharge',
      confirmRefund: 'Confirm Refund', amountRequired: 'Enter a valid recharge amount',
      insufficientBalance: 'Insufficient organization balance', rechargeSuccess: 'Organization recharged successfully',
      rechargeFailed: 'Failed to recharge organization', refundSuccess: 'Organization refunded successfully',
      refundFailed: 'Failed to refund organization', balanceHistory: 'Balance History',
      noBalanceHistory: 'No balance transactions yet', historyLoadFailed: 'Failed to load balance history',
      historyColumns: { time: 'Time', type: 'Type', amount: 'Amount', balance: 'Balance After', notes: 'Notes' },
      transactionTypes: {
        admin_recharge: 'Admin Recharge', admin_refund: 'Admin Refund', recharge: 'Online Recharge',
        redeem: 'Redeem Code', usage: 'Usage Charge', refund_deduct: 'Order Refund Deduction', refund_rollback: 'Refund Rollback',
      },
      platformQuota: {
        menuItem: 'Platform Limits', title: 'Organization Platform Limits',
        subtitle: 'Configure daily, weekly, and monthly USD limits for each platform used by “{name}”.',
        platform: 'Platform', daily: 'Daily Limit', weekly: 'Weekly Limit', monthly: 'Monthly Limit', usage: 'Usage (D / W / M)',
        unlimited: 'Unlimited', hint: 'Leave blank for unlimited. Set 0 to disable the platform immediately. Subscription billing is exempt.',
        clearAll: 'Clear All Limits', reset: 'Reset current window usage',
        invalidNumber: 'Limits must be valid numbers greater than or equal to 0',
        loadFailed: 'Failed to load organization platform limits', updateSuccess: 'Organization platform limits updated',
        updateFailed: 'Failed to update organization platform limits', resetSuccess: 'Platform usage reset', resetFailed: 'Failed to reset platform usage',
      },
      loadFailed: 'Failed to load organizations', empty: 'No organizations yet',
      emptyDescription: 'Organizations created by users will appear here.',
    },
  },
}
