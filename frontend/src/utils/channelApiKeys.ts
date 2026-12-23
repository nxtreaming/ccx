import type { DisabledGroupModelInfo, KeyRateLimitUpdate, KeyRateLimitView } from '../services/api-types'

export function groupModelPolicyKey(record: Pick<DisabledGroupModelInfo, 'quotaGroup' | 'key' | 'model'>): string {
  const group = record.quotaGroup?.trim() || ''
  return JSON.stringify([group ? 'group' : 'key', group || record.key?.trim() || '', record.model.trim().toLowerCase()])
}

export type KeyRateLimitField = 'rpm' | 'maxConcurrent'

const KEY_RATE_LIMIT_FIELDS: readonly KeyRateLimitField[] = ['rpm', 'maxConcurrent']

const positiveInt = (raw: unknown) => {
  const value = Number(raw)
  return Number.isInteger(value) && value > 0 ? value : undefined
}

/**
 * 在 Key 全局限速草稿中设置单把 Key 的 RPM 或最大并发，返回新列表，不修改入参。
 * 非正整数（含空值）表示清除该字段；Key 原本没有条目且是清除操作时原样返回。
 */
export function setKeyRateLimit(
  limits: KeyRateLimitView[] | undefined,
  key: string,
  field: KeyRateLimitField,
  raw: unknown
): KeyRateLimitView[] | undefined {
  const next = positiveInt(raw)
  const list = limits ?? []
  const index = list.findIndex(limit => limit.key === key)
  if (index < 0 && next === undefined) return limits

  const updated: KeyRateLimitView = { ...(index >= 0 ? list[index] : { key }) }
  if (next === undefined) delete updated[field]
  else updated[field] = next

  const out = [...list]
  if (index >= 0) out[index] = updated
  else out.push(updated)
  return out
}

/**
 * 对比打开编辑时的 Key 全局限速与草稿，只为提交后仍在渠道中的 Key 生成改动项：
 * 未改动的字段不提交（避免覆盖其他渠道同时写入的值），清除的字段提交 0。
 */
export function keyRateLimitUpdates(
  draft: KeyRateLimitView[] | undefined,
  opened: KeyRateLimitView[] | undefined,
  apiKeys: readonly string[]
): KeyRateLimitUpdate[] {
  const find = (list: KeyRateLimitView[] | undefined, key: string) => list?.find(limit => limit.key === key)
  const updates: KeyRateLimitUpdate[] = []
  for (const key of new Set(apiKeys)) {
    const before = find(opened, key)
    const after = find(draft, key)
    const update: KeyRateLimitUpdate = { key }
    for (const field of KEY_RATE_LIMIT_FIELDS) {
      const next = positiveInt(after?.[field]) ?? 0
      if (next !== (positiveInt(before?.[field]) ?? 0)) update[field] = next
    }
    if (Object.keys(update).length > 1) updates.push(update)
  }
  return updates
}

export {
  availableChannelApiKeyCount,
  channelKeySchedulability,
  disabledChannelApiKeyCount,
  disabledKeyReasonLabelKey,
  disabledKeyRecoverMessage,
  isAutoRecoverableDisabledReason,
  keyIssueMessage,
  pausedChannelApiKeyCount,
  uniqueDisabledApiKeys,
  type KeyIssue,
  type KeyIssueKind,
  type KeySchedulability,
  type KeyStatusItem
} from '../../../shared/channel-key-status'
