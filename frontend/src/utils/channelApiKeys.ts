import type { APIKeyConfig, DisabledGroupModelInfo } from '../services/api-types'

export function groupModelPolicyKey(record: Pick<DisabledGroupModelInfo, 'quotaGroup' | 'key' | 'model'>): string {
  const group = record.quotaGroup?.trim() || ''
  return JSON.stringify([group ? 'group' : 'key', group || record.key?.trim() || '', record.model.trim().toLowerCase()])
}

export type KeyRateLimitField = 'rateLimitRpm' | 'rateLimitMaxConcurrent'

/**
 * 设置单把 Key 的 RPM 或最大并发，返回新列表，不修改入参。
 * 非正整数（含空值）表示清除该字段；Key 原本没有配置且是清除操作时原样返回。
 */
export function setApiKeyRateLimit(
  configs: APIKeyConfig[] | undefined,
  key: string,
  field: KeyRateLimitField,
  raw: unknown
): APIKeyConfig[] | undefined {
  const value = Number(raw)
  const next = Number.isInteger(value) && value > 0 ? value : undefined
  const list = configs ?? []
  const index = list.findIndex(cfg => cfg.key === key)
  if (index < 0 && next === undefined) return configs

  const updated: APIKeyConfig = { ...(index >= 0 ? list[index] : { key }) }
  if (next === undefined) delete updated[field]
  else updated[field] = next

  const out = [...list]
  if (index >= 0) out[index] = updated
  else out.push(updated)
  return out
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
