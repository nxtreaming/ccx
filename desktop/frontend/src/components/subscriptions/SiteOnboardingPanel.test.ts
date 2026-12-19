import { createApp, h, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import i18n from '@/i18n/vue-i18n'
import { AdminApiError } from '@/composables/useAdminApi'
import {
  useChannelPlacementPreference,
  useSiteOnboardingPlacementPreference
} from '@/composables/useChannelPlacementPreference'
import type {
  SiteAccount,
  SiteAccountInspection,
  SiteProvisionPreview
} from '../../../../../frontend/src/services/api-types'
import SiteOnboardingPanel from './SiteOnboardingPanel.vue'

const { get, post } = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('@/composables/useAdminApi', async importOriginal => ({
  ...(await importOriginal<typeof import('@/composables/useAdminApi')>()),
  useAdminApi: () => ({ get, post })
}))
vi.mock('@/composables/useStatus', () => ({ useStatus: () => ({ status: ref({ url: 'http://localhost:3910' }) }) }))
vi.mock('@bindings/github.com/BenedictKing/ccx/desktop/desktopservice', () => ({}))

const accountsPath = '/api/siteaccess/accounts'
const account: SiteAccount = {
  uid: 'account-a',
  baseUrl: 'https://relay.invalid',
  siteType: 'newapi',
  userId: '33',
  credentialMode: 'management',
  createdAt: '2026-12-01T00:00:00Z',
  updatedAt: '2026-12-01T00:00:00Z',
  syncIntervalSeconds: 3600,
  linkedChannels: [
    {
      uid: 'channel-a',
      name: 'Relay A',
      protocol: 'responses',
      group: 'vip',
      primary: true,
      multiplierManaged: true,
      groupMultiplier: 1,
      keys: [{ maskedKey: 'sk-123***789', name: 'Managed key', group: 'vip', remoteTokenId: 7 }]
    }
  ]
}
const inspected: SiteAccountInspection = {
  account,
  verified: false,
  error: 'Information endpoint not supported',
  groups: [{ name: 'vip', ratio: 0, models: ['model-a', 'model-b'] }],
  keys: []
}
const preview: SiteProvisionPreview = {
  protocol: 'responses',
  groups: [
    { group: 'vip', keyName: 'remote-key-vip', channelName: 'Relay A', keyAction: 'reuse', channelAction: 'update' }
  ],
  routing: {
    agent: 'codex',
    protocol: 'responses',
    before: [{ requestModel: 'sol', protocol: 'responses', models: ['old-model'], maxAttempts: 1, maxWaitSeconds: 10 }],
    after: [
      {
        agent: 'codex',
        requestModel: 'sol',
        protocol: 'responses',
        models: ['model-a', 'model-b'],
        maxAttempts: 6,
        maxWaitSeconds: 90
      }
    ]
  }
}
let cleanup: (() => void) | undefined

beforeEach(() => {
  i18n.global.locale.value = 'en'
  get.mockReset().mockResolvedValue({ accounts: [] })
  post.mockReset().mockImplementation((path: string) => {
    if (path === `${accountsPath}/inspect`) return Promise.resolve(inspected)
    if (path === `${accountsPath}/provision-preview`) return Promise.resolve(preview)
    if (path === accountsPath) return Promise.resolve({ account })
    if (path === `${accountsPath}/account-a/provision`) {
      return Promise.resolve({
        accountUID: account.uid,
        protocol: 'responses',
        groups: [
          {
            group: 'vip',
            keyName: 'remote-key-vip',
            channelName: 'Relay A',
            skipped: '',
            reused: true
          }
        ]
      })
    }
    throw new Error(`Unexpected POST ${path}`)
  })
})
afterEach(() => cleanup?.())

function mount() {
  const root = document.createElement('div')
  document.body.append(root)
  const configureAgent = vi.fn()
  const app = createApp(() => h(SiteOnboardingPanel, { onConfigureAgent: configureAgent }))
  app.use(i18n).mount(root)
  cleanup = () => {
    app.unmount()
    root.remove()
  }
  return { root, configureAgent }
}

function fill(input: HTMLInputElement, value: string) {
  input.value = value
  input.dispatchEvent(new Event('input', { bubbles: true }))
}

async function button(root: HTMLElement, text: string) {
  return await vi.waitFor(() => {
    const target = [...root.querySelectorAll('button')].find(item => item.textContent?.trim() === text)
    expect(target, `button not found: ${text}`).toBeDefined()
    return target!
  })
}

async function goToPreview(root: HTMLElement) {
  fill(root.querySelector('input[placeholder="https://relay.example.com"]')!, 'https://relay.invalid')
  fill(root.querySelector('input[type="password"]')!, 'fixture-token')
  ;(await button(root, 'Verify & Continue')).click()
  await vi.waitFor(() => expect(root.textContent).toContain('Information endpoint not supported'))
  fill(root.querySelector('input[list="site-models"]')!, 'model-a, model-b')
  await nextTick()
  expect(root.querySelector<HTMLInputElement>('input[type="checkbox"]')?.checked).toBe(true)
  ;(await button(root, 'Next')).click()
  ;(await button(root, 'Preview setup changes')).click()
  await button(root, 'Confirm setup')
}

describe('Desktop 站点接入', () => {
  it('临时验证和预览不保存，取消会清除凭据与草稿', async () => {
    const { root } = mount()
    await goToPreview(root)
    expect(root.textContent).toContain('remote-key-vip')
    expect(root.textContent).toContain('Update channel')
    expect(root.textContent).toContain('old-model')
    expect(root.textContent).toContain('model-a → model-b')
    expect(root.textContent).toContain('Up to 6 attempts within 90 s')
    expect(post.mock.calls.map(([path]) => path)).toEqual([
      `${accountsPath}/inspect`,
      `${accountsPath}/provision-preview`
    ])
    ;(await button(root, 'Cancel setup')).click()
    await nextTick()
    expect(root.querySelector<HTMLInputElement>('input[type="password"]')?.value).toBe('')
    expect(post).toHaveBeenCalledTimes(2)
  })

  it('确认时才保存账号，并将原预览提交给接入接口，保留 Agent 配置入口', async () => {
    const { root, configureAgent } = mount()
    await goToPreview(root)
    ;(await button(root, 'Confirm setup')).click()
    expect(post.mock.calls.map(([path]) => path)).toEqual([
      `${accountsPath}/inspect`,
      `${accountsPath}/provision-preview`,
      accountsPath
    ])
    const configure = await button(root, 'Preview and configure agent')
    expect(post).toHaveBeenLastCalledWith(
      `${accountsPath}/account-a/provision`,
      expect.objectContaining({ expectedPreview: preview, groups: ['vip'] })
    )
    expect(root.textContent).toContain('Account User ID: 33 is saved.')
    configure.click()
    expect(configureAgent).toHaveBeenCalledWith('codex')
  })

  it('已保存账号后发现计划冲突，展示部分成功且要求重新预览', async () => {
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path.endsWith('/provision')
        ? Promise.reject(new AdminApiError('Remote group changed', 409, { code: 'SITE_PROVISION_PREVIEW_CHANGED' }))
        : postRequest(path, data)
    )
    const { root } = mount()
    await goToPreview(root)
    ;(await button(root, 'Confirm setup')).click()
    await button(root, 'Preview setup changes')
    expect(root.textContent).toContain('Account User ID: 33 is saved. Generate a new preview')
    expect(root.textContent).toContain('Remote group changed')
    expect(root.textContent).not.toContain('Confirm setup')
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    expect(post).toHaveBeenLastCalledWith(
      `${accountsPath}/provision-preview`,
      expect.objectContaining({ account: expect.objectContaining({ uid: account.uid, accessToken: '' }) })
    )
  })

  it('按站点归集多个账号，并展示关联渠道、Key 与实际同步变化与部分失败', async () => {
    const second: SiteAccount = {
      ...account,
      uid: 'account-b',
      userId: undefined,
      maskedAccessToken: '***9912',
      credentialMode: 'key',
      linkedChannels: []
    }
    get.mockResolvedValue({ accounts: [account, second] })
    const changes = [
      {
        action: 'multiplier_updated',
        protocol: 'responses',
        channelUid: 'channel-a',
        channelName: 'Relay A',
        detail: '',
        group: 'vip',
        keyName: 'Managed key',
        previousMultiplier: null,
        groupMultiplier: 0,
        changedAt: '2026-12-13T08:00:00Z'
      }
    ]
    post.mockRejectedValue(new AdminApiError('Account sync state could not be saved', 400, { actions: changes }))
    const { root } = mount()
    await vi.waitFor(() => expect(root.querySelectorAll('h4')).toHaveLength(1))
    const accountRows = root.querySelectorAll<HTMLButtonElement>('button[aria-expanded]')
    expect(accountRows).toHaveLength(2)
    expect(accountRows[1].textContent).toContain('***9912')
    accountRows[0].click()
    await nextTick()
    expect(root.textContent).toContain('Managed key')
    expect(root.textContent).toContain('sk-123***789')
    expect(root.textContent).toContain('Syncs every 1 h')
    ;(await button(root, 'Sync now')).click()
    await vi.waitFor(() => expect(root.textContent).toContain('Relay A: Not set → 0×'))
    expect(root.textContent).toContain('Account sync state could not be saved')
    expect(get).toHaveBeenCalledTimes(2)
    expect(post).toHaveBeenCalledWith(`${accountsPath}/account-a/reconcile`)
  })

  it('管理令牌输入处列出新版 new-api 所需的四项令牌权限', async () => {
    const { root } = mount()
    await nextTick()
    for (const scope of ['profile:read', 'api_key:read', 'api_key:write', 'api_key:reveal']) {
      expect(root.textContent).toContain(scope)
    }
  })

  it('账号列表空态说明接入能力，有账号时标题显示站点与账号数量', async () => {
    const empty = mount()
    // 首次渲染先出空态再进入加载，等加载结束后的空态出现再断言。
    await vi.waitFor(() => expect(get).toHaveBeenCalled())
    await vi.waitFor(() => {
      expect(empty.root.textContent).not.toContain('Loading site accounts')
      expect(empty.root.textContent).toContain('Supports new-api and sub2api sites')
    })
    expect(empty.root.textContent).toContain('No relay accounts yet')
    expect(empty.root.textContent).not.toContain('wizard above')
    cleanup?.()
    get.mockResolvedValue({
      accounts: [account, { ...account, uid: 'account-b', baseUrl: 'https://other.invalid' }]
    })
    const { root } = mount()
    await vi.waitFor(() => expect(root.textContent).toContain('2 sites · 2 accounts'))
  })
})

const catalog: SiteAccountInspection = {
  ...inspected,
  verified: true,
  error: undefined,
  groups: [
    { name: 'cheap', ratio: 0.5, models: ['model-a', 'model-b'] },
    { name: 'other', ratio: 0.8, models: ['model-a', 'model-c'] },
    { name: 'expensive', ratio: 2, models: ['model-a'] }
  ]
}

function setChecked(input: HTMLInputElement, checked: boolean) {
  input.checked = checked
  input.dispatchEvent(new Event('change', { bubbles: true }))
}

function groupRow(root: HTMLElement, name: string) {
  const row = [...root.querySelectorAll<HTMLElement>('div.rounded.border')].find(item =>
    item.textContent?.startsWith(name)
  )
  expect(row, `group row not found: ${name}`).toBeDefined()
  return row!
}

function groupCheckbox(root: HTMLElement, name: string) {
  return groupRow(root, name).querySelector<HTMLInputElement>('input[type="checkbox"]')!
}

function groupKeySelect(root: HTMLElement, name: string) {
  return groupRow(root, name).querySelector<HTMLSelectElement>('select')!
}

function placementInput(root: HTMLElement) {
  const label = [...root.querySelectorAll<HTMLElement>('label')].find(item =>
    item.textContent?.includes('Append to end')
  )
  expect(label, 'placement switch not found').toBeDefined()
  return label!.querySelector<HTMLInputElement>('input[type="checkbox"]')!
}

function setSelect(select: HTMLSelectElement, value: string) {
  select.value = value
  select.dispatchEvent(new Event('change', { bubbles: true }))
}

function modelSuggestions(root: HTMLElement) {
  return [...root.querySelectorAll<HTMLOptionElement>('#site-models option')].map(option => option.value)
}

async function inspectSite(root: HTMLElement) {
  fill(root.querySelector('input[placeholder="https://relay.example.com"]')!, 'https://relay.invalid')
  fill(root.querySelector('input[type="password"]')!, 'fixture-token')
  ;(await button(root, 'Verify & Continue')).click()
  await vi.waitFor(() => expect(root.textContent).toContain('Protocol (one protocol per onboarding)'))
}

function previewRequest() {
  const call = post.mock.calls.find(([path]) => path === `${accountsPath}/provision-preview`)
  expect(call, 'preview request not sent').toBeDefined()
  return call![1] as { provision: Record<string, unknown>; account: Record<string, unknown> }
}

describe('Desktop 站点接入：按分组接入', () => {
  beforeEach(() => {
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path === `${accountsPath}/inspect` ? Promise.resolve(catalog) : postRequest(path, data)
    )
  })

  it('未选模型时可直接勾选分组，之后选模型只保留已勾选分组', async () => {
    const { root } = mount()
    await inspectSite(root)
    expect(groupCheckbox(root, 'cheap').disabled).toBe(false)
    expect(groupCheckbox(root, 'expensive').disabled).toBe(true)
    expect((await button(root, 'Next')).disabled).toBe(true)

    setChecked(groupCheckbox(root, 'cheap'), true)
    await nextTick()
    // 候选与渠道模型列表同序：新模型优先。
    expect(modelSuggestions(root)).toEqual(['model-b', 'model-a'])

    fill(root.querySelector('input[list="site-models"]')!, 'model-a')
    await nextTick()
    expect(groupCheckbox(root, 'cheap').checked).toBe(true)
    expect(groupCheckbox(root, 'other').checked).toBe(false)
    ;(await button(root, 'Next')).click()
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    expect(previewRequest().provision).toEqual(
      expect.objectContaining({ groups: ['cheap'], models: ['model-a'], excludeGroups: ['other', 'expensive'] })
    )
  })

  it('只勾选分组即可使用该组的全部模型并直接预览', async () => {
    const { root } = mount()
    await inspectSite(root)
    setChecked(groupCheckbox(root, 'cheap'), true)
    await nextTick()
    expect(root.textContent).toContain('Leave blank to use all available models')
    ;(await button(root, 'Next')).click()
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    expect(previewRequest().provision).toEqual(
      expect.objectContaining({
        groups: ['cheap'],
        models: ['model-b', 'model-a'],
        excludeGroups: ['other', 'expensive'],
        allowModelFallback: false
      })
    )
  })

  it('未勾选分组就先选模型时自动勾选匹配分组', async () => {
    const { root } = mount()
    await inspectSite(root)
    expect(root.textContent).toContain('Select a group, or choose models to match groups automatically')
    fill(root.querySelector('input[list="site-models"]')!, 'model-a')
    await nextTick()
    expect(groupCheckbox(root, 'cheap').checked).toBe(true)
    expect(groupCheckbox(root, 'other').checked).toBe(true)
    expect(groupCheckbox(root, 'expensive').checked).toBe(false)
    expect(root.textContent).toContain('Groups to connect: 2')
    // 清空模型时保留当前勾选，来回切换不丢选择。
    fill(root.querySelector('input[list="site-models"]')!, '')
    await nextTick()
    expect(groupCheckbox(root, 'cheap').checked).toBe(true)
    expect(groupCheckbox(root, 'other').checked).toBe(true)
  })

  it('分组行说明倍率超限、倍率未知、查询失败和不含所选模型的原因', async () => {
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path === `${accountsPath}/inspect`
        ? Promise.resolve({
            ...catalog,
            groups: [
              ...catalog.groups,
              { name: 'unknown', ratio: null, models: ['model-a'] },
              { name: 'broken', ratio: 0.5, models: ['model-a'], error: 'upstream timeout' }
            ]
          })
        : postRequest(path, data)
    )
    const { root } = mount()
    await inspectSite(root)
    expect(groupCheckbox(root, 'expensive').closest('div.rounded.border')?.textContent).toContain(
      'Multiplier exceeds the limit'
    )
    expect(groupCheckbox(root, 'unknown').closest('div.rounded.border')?.textContent).toContain(
      'Multiplier unknown; cannot be added automatically'
    )
    expect(groupCheckbox(root, 'broken').closest('div.rounded.border')?.textContent).toContain(
      'Query failed: upstream timeout'
    )
    for (const name of ['expensive', 'unknown', 'broken']) expect(groupCheckbox(root, name).disabled).toBe(true)

    fill(root.querySelector('input[list="site-models"]')!, 'model-c')
    await nextTick()
    expect(groupCheckbox(root, 'cheap').disabled).toBe(true)
    expect(groupCheckbox(root, 'cheap').closest('div.rounded.border')?.textContent).toContain(
      'Does not include the selected models'
    )
    expect(groupCheckbox(root, 'other').disabled).toBe(false)
  })

  it('仅推理 Key 且模型留空时提示先选模型，不能进入下一步', async () => {
    const { root } = mount()
    const credentialMode = [...root.querySelectorAll<HTMLSelectElement>('select')].find(
      item => item.value === 'management'
    )!
    credentialMode.value = 'key'
    credentialMode.dispatchEvent(new Event('change', { bubbles: true }))
    await nextTick()
    await inspectSite(root)
    expect(root.textContent).toContain('Choose at least one target model')
    expect((await button(root, 'Next')).disabled).toBe(true)
    fill(root.querySelector('input[list="site-models"]')!, 'model-a')
    await nextTick()
    expect((await button(root, 'Next')).disabled).toBe(false)
  })
})

const usedKeyInspection: SiteAccountInspection = {
  ...catalog,
  groups: [{ name: 'cheap', ratio: 0.5, models: ['model-a'] }],
  keys: [
    {
      id: 7,
      name: 'manual',
      group: 'cheap',
      status: 1,
      model_limits_enabled: false,
      model_limits: '',
      localUses: [{ protocol: 'responses', channelUid: 'uid-1', channelName: 'zero-pro', enabled: true }]
    }
  ]
}

function lastPreviewRequest() {
  const call = [...post.mock.calls].reverse().find(([path]) => path === `${accountsPath}/provision-preview`)
  expect(call, 'preview request not sent').toBeDefined()
  return call![1] as { provision: Record<string, unknown>; account: Record<string, unknown> }
}

describe('Desktop 站点接入：绑定本地在用渠道与排队位置', () => {
  beforeEach(() => {
    // 排队偏好是模块级单例，逐例复位，避免上一例的开关状态带入。
    useSiteOnboardingPlacementPreference().setSiteOnboardingPlacement('top')
    localStorage.clear()
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path === `${accountsPath}/inspect` ? Promise.resolve(usedKeyInspection) : postRequest(path, data)
    )
  })

  it('分组 Key 被本地渠道在用时默认选中并绑定该渠道，排队位置偏好独立保存', async () => {
    const { root } = mount()
    await inspectSite(root)
    expect(root.textContent).toContain('Used by local channel zero-pro; it will be bound')
    expect(groupKeySelect(root, 'cheap').value).toBe('7')
    expect(groupKeySelect(root, 'cheap').textContent).toContain('manual (#7) · in use locally')

    // 在用渠道按当前协议识别，换协议后不再默认绑定。
    const protocol = [...root.querySelectorAll<HTMLSelectElement>('select')].find(item =>
      [...item.options].some(option => option.value === 'gemini')
    )!
    setSelect(protocol, 'chat')
    await nextTick()
    expect(root.textContent).not.toContain('it will be bound')
    expect(groupKeySelect(root, 'cheap').selectedIndex).toBe(0)
    setSelect(protocol, 'responses')
    await nextTick()
    expect(root.textContent).toContain('Used by local channel zero-pro; it will be bound')

    setChecked(groupCheckbox(root, 'cheap'), true)
    await nextTick()
    ;(await button(root, 'Next')).click()
    await nextTick()
    expect(root.textContent).toContain('New channels go to the front of the queue')
    setChecked(placementInput(root), true)
    await nextTick()
    expect(root.textContent).toContain('New channels go to the end of the queue')
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    expect(lastPreviewRequest().provision).toEqual(
      expect.objectContaining({
        existingTokenIds: { cheap: 7 },
        bindChannelUids: { cheap: 'uid-1' },
        placement: 'bottom'
      })
    )
    expect(localStorage.getItem('ccx-desktop-site-onboarding-placement')).toBe('bottom')
    // 与添加渠道的“添加到队列末尾”偏好互不影响。
    expect(localStorage.getItem('ccx-desktop-new-channel-placement')).toBeNull()
    expect(useChannelPlacementPreference().newChannelPlacement.value).toBe('top')
  })

  it('改选自动创建后不再绑定已有渠道，预览说明绑定范围与排队位置', async () => {
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path === `${accountsPath}/provision-preview`
        ? Promise.resolve({
            protocol: 'responses',
            groups: [
              {
                group: 'cheap',
                keyName: 'manual',
                remoteTokenId: 7,
                channelName: 'zero-pro',
                keyAction: 'selected',
                channelAction: 'bind'
              }
            ],
            placement: 'top'
          })
        : postRequest(path, data)
    )
    const { root } = mount()
    await inspectSite(root)
    setChecked(groupCheckbox(root, 'cheap'), true)
    await nextTick()
    ;(await button(root, 'Next')).click()
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    expect(root.textContent).toContain('Bind existing channel · zero-pro')
    expect(root.textContent).toContain('Only links the account, group and multiplier')
    expect(root.textContent).toContain('New channels will be placed first')
    expect(lastPreviewRequest().provision).toEqual(
      expect.objectContaining({ existingTokenIds: { cheap: 7 }, bindChannelUids: { cheap: 'uid-1' }, placement: 'top' })
    )

    ;(await button(root, 'Back to editing')).click()
    ;(await button(root, 'Back')).click()
    await vi.waitFor(() => expect(groupKeySelect(root, 'cheap')).toBeTruthy())
    setSelect(groupKeySelect(root, 'cheap'), '')
    await nextTick()
    expect(root.textContent).not.toContain('it will be bound')
    ;(await button(root, 'Next')).click()
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    const provision = lastPreviewRequest().provision
    expect(provision.existingTokenIds).toEqual({})
    expect(provision.bindChannelUids).toBeUndefined()
  })

  it('已保存计划用 0 表示自动创建时保持自动，不被本地在用 Key 覆盖', async () => {
    const saved: SiteAccount = {
      ...account,
      plans: [
        {
          protocol: 'responses',
          models: ['model-a'],
          groups: ['cheap'],
          excludeGroups: ['other', 'expensive'],
          existingTokenIds: { cheap: 0 }
        }
      ]
    }
    get.mockResolvedValue({ accounts: [saved] })
    const postRequest = post.getMockImplementation()!
    post.mockImplementation((path: string, data: unknown) =>
      path === `${accountsPath}/inspect`
        ? Promise.resolve({ ...usedKeyInspection, account: saved })
        : postRequest(path, data)
    )
    const { root } = mount()
    ;(await button(root, 'Continue setup')).click()
    await nextTick()
    await inspectSite(root)
    expect(groupKeySelect(root, 'cheap').selectedOptions[0]?.textContent).toContain('Create or reuse a CCX key')
    expect(groupCheckbox(root, 'cheap').checked).toBe(true)
    expect(root.textContent).not.toContain('it will be bound')
    ;(await button(root, 'Next')).click()
    ;(await button(root, 'Preview setup changes')).click()
    await button(root, 'Confirm setup')
    const provision = lastPreviewRequest().provision
    expect(provision.existingTokenIds).toEqual({})
    expect(provision.bindChannelUids).toBeUndefined()
  })
})
